package ui

import (
	"bytes"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	ctl "github.com/beefysalad/kaze-terminal/internal/control"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/term"
)

// Limits on what waits for one tab: messages while the owner has unsent text,
// and the owner's keys while a message goes in.
const (
	controlWaitingLimit = 16
	controlWaitingBytes = 128 << 10
	ownerHeldBytes      = 2 * maxPaste
	ownerDraftRunes     = 4096 // a longer draft is only known to be there
)

// controlDraftSettle is how long a message still waits after the owner's Enter,
// so their prompt is on its way (or the agent they quit is gone) first.
var controlDraftSettle = time.Second

var (
	errOwnerTyping = errors.New("the owner has unsent text")
	errAsking      = errors.New("the agent shows an approval prompt")
	errAgentGone   = errors.New("the agent in that tab quit")
)

// ownerMessage is one message on its way to an agent. typed says its text is in
// the prompt box already and only the Enter is left, so it is never typed twice.
type ownerMessage struct {
	text  string
	typed bool
}

// ownerInput follows what the owner has typed into one tab and not sent. An
// agent's prompt box is not readable from outside, so this goes by the keys. When
// it cannot tell it says there is a draft: a late message beats a mixed-up one.
// mu is a leaf lock: nothing else is locked under it but the session's queue.
type ownerInput struct {
	mu     sync.Mutex
	text   []rune // the draft, while every key so far edited its end
	loose  bool   // there is a draft, but text may not match it
	recall bool   // a key that can fill an empty box (Up, Right, Tab) was the start
	unsure bool   // the last Enter may have sent the draft or only edited it
	asking bool   // an approval prompt is up: the next answer is not a draft

	sending bool     // a message is between its paste and its Enter
	keys    [][]byte // the owner's input meanwhile
	keySize int

	waiting    []ownerMessage // held for the draft or an approval, oldest first
	size       int
	prompts    uint64 // the shell's prompt count when the first of them came
	delivering bool
	announced  bool
	lost       bool         // something held could not be delivered; the owner is told
	count      atomic.Int32 // len(waiting), for the status readers
}

func (o *ownerInput) draftLocked() bool { return len(o.text) > 0 || o.loose || o.recall }

func (o *ownerInput) typing() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.draftLocked()
}

func (o *ownerInput) clear() {
	clear(o.text) // no prompt text is kept around
	o.text, o.loose, o.recall, o.unsure = o.text[:0], false, false, false
}

func (o *ownerInput) add(p []byte) {
	o.unsure = false
	for len(p) > 0 {
		r, n := utf8.DecodeRune(p)
		p = p[n:]
		if len(o.text) >= ownerDraftRunes {
			o.loose = true
			return
		}
		o.text = append(o.text, r)
	}
}

// eraseWord removes no more than any agent's word delete does.
func (o *ownerInput) eraseWord() {
	n := len(o.text)
	for n > 0 && unicode.IsSpace(o.text[n-1]) {
		n--
	}
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	if n > 0 {
		for kind := word(o.text[n-1]); n > 0 && !unicode.IsSpace(o.text[n-1]) && word(o.text[n-1]) == kind; {
			n--
		}
	}
	o.text = o.text[:n]
}

// enterEdits says whether Enter may edit the draft instead of sending it: after
// a backslash it adds a line, and on an @file word it picks the file.
func (o *ownerInput) enterEdits() bool {
	n := len(o.text)
	if n == 0 {
		return false
	}
	if o.text[n-1] == '\\' {
		return true
	}
	for n > 0 && !unicode.IsSpace(o.text[n-1]) {
		n--
	}
	return n < len(o.text) && o.text[n] == '@'
}

// note takes one piece of input as writeInput sends it: a key, typed text, a
// paste or a mouse report.
func (o *ownerInput) note(p []byte) {
	o.mu.Lock()
	o.noteLocked(p)
	o.mu.Unlock()
}

func (o *ownerInput) noteLocked(p []byte) {
	if len(p) == 0 {
		return
	}
	if o.asking {
		// Arrows move through the choices; a letter, Enter or Escape answers.
		if !(len(p) > 1 && p[0] == 0x1b) {
			o.asking = false
		}
		return
	}
	if p[0] == 0x1b && len(p) > 1 {
		o.noteEscape(p)
		return
	}
	if len(p) > 1 || p[0] >= ' ' && p[0] != 0x7f {
		o.add(p)
		return
	}
	switch p[0] {
	case '\r':
		if o.enterEdits() {
			o.loose, o.unsure = true, true
		} else {
			o.clear()
		}
	case 0x03: // Ctrl+C
		o.clear()
	case 0x1b:
		o.recall = false // left a menu
	case 0x7f:
		if n := len(o.text); n > 0 {
			o.text = o.text[:n-1]
		}
	case 0x08, 0x17: // Ctrl+Backspace, Ctrl+W
		o.eraseWord()
	case 0x15: // Ctrl+U: this line only
		if !o.loose && !slices.Contains(o.text, '\n') {
			o.clear()
		}
	case '\t':
		o.recall = o.recall || !o.draftLocked()
		o.moved()
	case '\n', 0x16, 0x19: // a new line, an image paste, a yank
		o.loose, o.unsure = true, false
	default:
		o.moved()
	}
}

// moved is for keys that may leave the cursor or the text elsewhere.
func (o *ownerInput) moved() {
	if len(o.text) > 0 {
		o.loose, o.unsure = true, false
	}
}

func (o *ownerInput) noteEscape(p []byte) {
	const open, shut = "\x1b[200~", "\x1b[201~"
	switch {
	case bytes.HasPrefix(p, []byte(open)):
		if p = bytes.TrimSuffix(p[len(open):], []byte(shut)); len(p) > 0 {
			o.add(p)
			o.loose = true // an agent may fold it into a label
		}
	case bytes.HasPrefix(p, []byte("\x1b[<")), bytes.HasPrefix(p, []byte("\x1b[M")), string(p) == "\x1b[Z":
		// the mouse; Shift+Tab, which switches the agent's mode
	case string(p) == "\x1b\r":
		o.loose, o.unsure = true, false
	case string(p) == "\x1b\x7f", string(p) == "\x1b\x08":
		o.eraseWord()
	case string(p) == "\x1b[A", string(p) == "\x1bOA", string(p) == "\x1b[C", string(p) == "\x1bOC":
		o.recall = o.recall || !o.draftLocked()
		o.moved()
	default:
		o.moved()
	}
}

// answered notes a key another agent sent: it can answer an approval prompt.
func (o *ownerInput) answered(p []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.asking {
		o.noteLocked(p)
	}
}

func (o *ownerInput) asks() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.asking
}

// begin claims the prompt box for a message, or says what is using it. A plain
// shell (agent false) takes input as it always did.
func (o *ownerInput) begin(agent bool) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if agent && o.draftLocked() {
		return errOwnerTyping
	}
	if agent && o.asking {
		return errAsking
	}
	o.sending = true
	return nil
}

func (o *ownerInput) held() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.keys) > 0
}

// end types what the owner pressed since begin.
func (o *ownerInput) end(s *term.Session) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, p := range o.keys {
		if s.Write(p) == term.Accepted {
			o.noteLocked(p)
		} else {
			o.lost = true
		}
	}
	o.keys, o.keySize, o.sending = nil, 0, false
}

// wait queues a message when the owner has a draft, the agent shows an approval
// prompt or others already wait.
func (o *ownerInput) wait(text string, agent bool, prompts uint64) (bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !agent || !o.draftLocked() && !o.asking && len(o.waiting) == 0 {
		return false, nil
	}
	if len(o.waiting) >= controlWaitingLimit || o.size+len(text) > controlWaitingBytes {
		return false, errors.New("too many messages wait for the owner's unsent text")
	}
	o.queueLocked(ownerMessage{text: text}, prompts)
	return true, nil
}

func (o *ownerInput) queueLocked(m ownerMessage, prompts uint64) {
	if len(o.waiting) == 0 {
		o.prompts = prompts
	}
	o.waiting = append(o.waiting, m)
	o.size += len(m.text)
	o.count.Store(int32(len(o.waiting)))
}

// hold keeps a message whose Enter was refused. The caller has the send lock and
// found nothing waiting, so nothing is ahead of it.
func (o *ownerInput) hold(text string, prompts uint64) {
	o.mu.Lock()
	o.queueLocked(ownerMessage{text: text, typed: true}, prompts)
	o.mu.Unlock()
}

// ready claims the delivery of the waiting messages for one goroutine.
func (o *ownerInput) ready() bool {
	if o.count.Load() == 0 {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.readyLocked()
}

func (o *ownerInput) readyLocked() bool {
	if len(o.waiting) == 0 || o.delivering || o.draftLocked() || o.asking {
		return false
	}
	o.delivering = true
	return true
}

// next is the message to deliver now; ok is false when delivery stops here.
func (o *ownerInput) next() (m ownerMessage, ok bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.waiting) == 0 || o.draftLocked() || o.asking {
		o.delivering = false
		return ownerMessage{}, false
	}
	return o.waiting[0], true
}

// typedNext records that the oldest waiting message only needs its Enter.
func (o *ownerInput) typedNext() {
	o.mu.Lock()
	o.waiting[0].typed = true
	o.mu.Unlock()
}

func (o *ownerInput) promptsAt() uint64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.prompts
}

func (o *ownerInput) stop() {
	o.mu.Lock()
	o.delivering = false
	o.mu.Unlock()
}

// drop removes the first n waiting messages; lost says they never got there.
func (o *ownerInput) drop(n int, lost bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, m := range o.waiting[:n] {
		o.size -= len(m.text)
	}
	o.waiting = slices.Delete(o.waiting, 0, n)
	o.count.Store(int32(len(o.waiting)))
	o.lost = o.lost || lost
	o.announced = o.announced && len(o.waiting) > 0
}

// ownerWrite sends the owner's input to t and follows their draft. During a
// message it keeps the input for after; it never waits.
func (h *controlHost) ownerWrite(t *tabs.Tab, p []byte) term.SubmitResult {
	id := workerID(t.ID)
	target, err := h.session(id)
	if err != nil || target.session != t.Session {
		return t.Session.Write(p) // not published yet, so nothing can be sent to it either
	}
	o := &target.owner
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.sending {
		if o.keySize+len(p) > ownerHeldBytes {
			return term.QueueFull
		}
		o.keys = append(o.keys, bytes.Clone(p))
		o.keySize += len(p)
		return term.Accepted
	}
	r := t.Session.Write(p)
	if r == term.Accepted {
		o.noteLocked(p)
		if o.readyLocked() {
			go h.deliverWaiting(id, target)
		}
	}
	return r
}

// ownerHook folds what an agent's hook says about its prompt box.
func (h *controlHost) ownerHook(id tabs.TabID, kind notify.Kind) {
	target, err := h.session(workerID(id))
	if err != nil {
		return
	}
	o := &target.owner
	o.mu.Lock()
	defer o.mu.Unlock()
	switch kind {
	case notify.KindNeeds:
		o.asking = true
	case notify.KindPrompt:
		o.asking = false
		if o.unsure {
			o.clear()
		}
	case notify.KindDone, notify.KindInterrupt, notify.KindSession:
		o.asking = false
	}
}

// shellPrompts counts the shell's own prompts: a new one means the agent quit.
func shellPrompts(s *term.Session) uint64 {
	s.Lock()
	defer s.Unlock()
	return s.Applier().PromptSeq()
}

func (h *controlHost) agentIn(id string) bool {
	if s := h.snapshot.Load(); s != nil {
		for i := range s.tabs {
			if s.tabs[i].ID == id {
				return s.tabs[i].Agent != ""
			}
		}
	}
	return false
}

// deliverWaiting submits the waiting messages in order. The caller claimed it
// with ready. It stops at a new draft or an approval prompt; the owner's next
// input or the next status change starts it again.
func (h *controlHost) deliverWaiting(id string, target *controlSession) {
	o := &target.owner
	time.Sleep(controlDraftSettle)
	for {
		m, ok := o.next()
		if !ok {
			break
		}
		target.send.Lock()
		typed, err := h.submitLocked(id, m, target, true, o.promptsAt())
		target.send.Unlock()
		if err == errAgentGone {
			// A message must never run as a shell command.
			o.drop(int(o.count.Load()), true)
			continue
		}
		if err != nil && typed {
			o.typedNext()
		}
		if err == errOwnerTyping || err == errAsking {
			// next stops here, unless the draft is gone again already: then no
			// later input would start the delivery.
			time.Sleep(controlDraftSettle)
			continue
		}
		if errors.As(err, new(*ctl.Error)) {
			o.stop()
			if h.refusal(id) == nil && o.ready() {
				continue // it was over before this stopped: nothing else would resume it
			}
			break
		}
		o.drop(1, err != nil)
	}
	h.wakeWaiters()
	if h.wake != nil {
		h.wake()
	}
}

// waitingTick tells the owner, once, that messages wait for their draft, and
// that one was lost. UI goroutine only.
func (win *window) waitingTick() {
	s := win.control.snapshot.Load()
	if s == nil {
		return
	}
	for i := range s.tabs {
		o := &s.sessions[s.tabs[i].ID].owner
		o.mu.Lock()
		waits, lost := len(o.waiting) > 0 && !o.announced && o.draftLocked(), o.lost
		o.announced = o.announced || waits
		o.lost = false
		o.mu.Unlock()
		where := s.tabs[i].Name
		if where == "" {
			where = s.tabs[i].ID
		}
		if waits {
			win.note("A message from another agent waits in " + where + ". It goes in after you send or clear your text.")
		}
		if lost {
			win.note("Some input did not reach " + where + ": the agent or the terminal stopped taking it.")
		}
	}
}
