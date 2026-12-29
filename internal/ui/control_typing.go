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

// ownerMessage is one message on its way into a tab. agent and prompts are what
// it was meant for: an agent, at that count of the shell's own prompts (a new
// one means the agent quit).
type ownerMessage struct {
	text    string
	agent   bool
	prompts uint64
	typed   bool // the text is in the prompt box and only the Enter is left
	told    bool // the owner knows that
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

	// opening is set while a Claude that Kaze reopened has not reported in: it may ask
	// about the account, and a number key answers that without Enter.
	opening bool

	// blocked holds messages back from an approval prompt until a hook says it is
	// over, or Escape or Ctrl+C ends it: an answer can bring up a second question.
	blocked bool

	sending bool     // a message is between its paste and its Enter
	keys    [][]byte // the owner's input meanwhile
	keySize int

	waiting    []ownerMessage // held for the draft or an approval, oldest first
	size       int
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
		// Arrows, Tab and a redraw leave it up; a letter, Enter or Escape answers.
		switch end := string(p) == "\x1b" || p[0] == 0x03; {
		case end:
			o.asking, o.blocked = false, false
		case p[0] == '\r' || p[0] >= ' ' && p[0] != 0x7f:
			o.asking = false
		}
		return
	}
	if quietReport(p) {
		return
	}
	if o.opening && len(p) == 1 && p[0] >= '0' && p[0] <= '9' && len(o.text) == 0 && !o.loose {
		o.recall = false
		return
	}
	if o.typedLocked() && string(p) != "\x1b" && p[0] != '\r' && p[0] != 0x03 {
		// The owner edits the box a message's text is in: it is their draft now.
		defer func() { o.loose = true }()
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
			// The Enter sends a message's text in the box too. Behind a prompt it may
			// have answered a second question instead: the next prompt hook tells.
			typed := o.typedLocked()
			maybe := typed && o.blocked && !o.draftLocked()
			o.clear()
			o.loose, o.unsure = maybe, maybe
			if typed {
				o.removeLocked(false)
			}
		}
	case 0x03: // Ctrl+C
		o.clear()
		o.blocked = false
		if o.typedLocked() {
			o.removeLocked(true)
		}
	case 0x1b:
		o.recall = false // left a menu
		o.blocked = false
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

// quietReport says whether p leaves the prompt box alone: the mouse, the window's
// focus, or Shift+Tab, which switches the agent's mode.
func quietReport(p []byte) bool {
	switch string(p) {
	case "\x1b[I", "\x1b[O", "\x1b[Z":
		return true
	}
	return bytes.HasPrefix(p, []byte("\x1b[<")) || bytes.HasPrefix(p, []byte("\x1b[M"))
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

func (o *ownerInput) asks() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.asking
}

func (o *ownerInput) approval() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.blocked
}

// busy says whether a note would have to wait.
func (o *ownerInput) busy() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.draftLocked() || o.blocked || len(o.waiting) > 0
}

func (o *ownerInput) typedLocked() bool { return len(o.waiting) > 0 && o.waiting[0].typed }

// begin claims the prompt box for a message, or says what is using it. A plain
// shell (agent false) takes input as it always did.
func (o *ownerInput) begin(agent bool) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if agent && o.draftLocked() {
		return errOwnerTyping
	}
	if agent && o.blocked {
		return errAsking
	}
	o.sending = true
	return nil
}

// take claims the prompt box for the oldest waiting message. When it cannot, the
// delivery ends here, in the same step, so what changes next starts a new one.
func (o *ownerInput) take() (m ownerMessage, ok bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.waiting) == 0 || o.draftLocked() || o.blocked {
		o.delivering = false
		return ownerMessage{}, false
	}
	o.sending = true
	return o.waiting[0], true
}

func (o *ownerInput) held() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.keys) > 0
}

// finish ends what begin or take claimed, in one step: it settles the message,
// then types what the owner pressed meanwhile. queued says m is the oldest
// waiting one; typed that its text is in the box; err why its Enter is not.
func (o *ownerInput) finish(s *term.Session, m ownerMessage, queued, typed bool, err error) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	refused := err == errAsking || errors.As(err, new(*ctl.Error))
	stranded := typed && err != nil
	switch {
	case queued && refused:
		o.waiting[0].typed = typed
	case queued:
		o.removeLocked(err != nil)
	case stranded && refused:
		m.typed = true
		o.queueLocked(m)
		err = ctl.ErrWaiting
	}
	for _, p := range o.keys {
		if stranded {
			o.lost = true // an Enter among them would send the text to the shell or answer the prompt
			break
		}
		if s.Write(p) == term.Accepted {
			o.noteLocked(p)
		} else {
			o.lost = true
		}
	}
	o.keys, o.keySize, o.sending = nil, 0, false
	return err
}

// wait queues a message when the owner has a draft, the agent shows an approval
// prompt or others already wait.
func (o *ownerInput) wait(m ownerMessage) (bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !m.agent || !o.draftLocked() && !o.blocked && len(o.waiting) == 0 {
		return false, nil
	}
	if len(o.waiting) >= controlWaitingLimit || o.size+len(m.text) > controlWaitingBytes {
		return false, errors.New("too many messages wait for that prompt box")
	}
	o.queueLocked(m)
	return true, nil
}

func (o *ownerInput) queueLocked(m ownerMessage) {
	o.waiting = append(o.waiting, m)
	o.size += len(m.text)
	o.count.Store(int32(len(o.waiting)))
}

// removeLocked forgets the oldest waiting message; lost says it never got there.
func (o *ownerInput) removeLocked(lost bool) {
	o.size -= len(o.waiting[0].text)
	o.waiting = slices.Delete(o.waiting, 0, 1)
	o.count.Store(int32(len(o.waiting)))
	o.lost = o.lost || lost
	o.announced = o.announced && len(o.waiting) > 0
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
	if len(o.waiting) == 0 || o.delivering || o.draftLocked() || o.blocked {
		return false
	}
	o.delivering = true
	return true
}

func (o *ownerInput) stop() {
	o.mu.Lock()
	o.delivering = false
	o.mu.Unlock()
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
		h.keyLocked(id, target, p)
	}
	return r
}

// keyLocked follows a key that went into the tab and what it does to the waiting
// messages. The caller holds owner.mu.
func (h *controlHost) keyLocked(id string, target *controlSession, p []byte) {
	o := &target.owner
	waited := len(o.waiting) > 0
	if o.typedLocked() && !o.asking && string(p) == "\r" && !o.enterEdits() {
		h.holdPending(target) // it sends that message: working until the prompt hook, as after any send
	}
	o.noteLocked(p)
	if waited && len(o.waiting) == 0 {
		go h.wakeWaiters() // not under mu
	}
	if o.readyLocked() {
		go h.deliverWaiting(id, target)
	}
}

// controlKey follows a key another agent sent. It goes in at once and is no draft
// of the owner's, but it can answer an approval prompt, end one, or send the
// message whose text is in the box.
func (h *controlHost) controlKey(id string, target *controlSession, p []byte) {
	o := &target.owner
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.asking || o.typedLocked() || o.blocked && (string(p) == "\x1b" || string(p) == "\x03") {
		h.keyLocked(id, target, p)
	}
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
	if kind == notify.KindSession || kind == notify.KindPrompt {
		o.opening = false
	}
	switch kind {
	case notify.KindNeeds:
		o.asking, o.blocked = true, true
	case notify.KindPrompt:
		o.asking, o.blocked = false, false
		if o.unsure {
			o.clear()
			if o.typedLocked() {
				o.removeLocked(false)
			}
		}
	case notify.KindDone, notify.KindInterrupt, notify.KindSession:
		o.asking, o.blocked = false, false
	}
}

// setOpening says whether a Claude that Kaze reopened may be asking about the account.
func (o *ownerInput) setOpening(v bool) {
	o.mu.Lock()
	o.opening = v
	o.mu.Unlock()
}

// ownerAgentLeft ends the approval prompt of an agent that quit.
func (h *controlHost) ownerAgentLeft(id tabs.TabID) {
	if target, err := h.session(workerID(id)); err == nil {
		target.owner.mu.Lock()
		target.owner.asking, target.owner.blocked = false, false
		target.owner.mu.Unlock()
	}
}

// shellPrompts counts the shell's own prompts as shellSeq does: a new one means
// the agent quit.
func shellPrompts(s *term.Session) uint64 {
	s.Lock()
	defer s.Unlock()
	return s.Applier().CwdSeq() + s.Applier().PromptSeq()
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

// gone says whether the agent m was meant for quit. A tab names an agent that
// quit until the next frame or process check, so the shell's prompts since the
// agent was last seen count too.
func (h *controlHost) gone(id string, s *term.Session, m ownerMessage) bool {
	if !m.agent {
		return false
	}
	now, snapshot := shellPrompts(s), h.snapshot.Load()
	return !h.agentIn(id) || now != m.prompts || now > snapshot.agentAt[id]
}

// deliverWaiting submits the waiting messages in order. The caller claimed it
// with ready. It stops at a new draft or an approval prompt; the owner's next
// input or the next status change starts it again. A message whose agent quit is
// dropped: it must never run as a shell command.
func (h *controlHost) deliverWaiting(id string, target *controlSession) {
	o := &target.owner
	time.Sleep(controlDraftSettle)
	for {
		target.send.Lock()
		m, ok := o.take()
		if !ok {
			target.send.Unlock()
			break
		}
		err := h.submitClaimed(id, m, target, true)
		target.send.Unlock()
		if errors.As(err, new(*ctl.Error)) {
			o.stop()
			if h.refusal(id) != nil || !o.ready() {
				break
			}
			// It was over before this stopped: nothing else would resume it.
		}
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
		typed := o.typedLocked() && !o.asking && !o.waiting[0].told
		if typed {
			o.waiting[0].told, o.announced = true, true
		}
		waits, lost := len(o.waiting) > 0 && !o.announced && o.draftLocked(), o.lost
		o.announced = o.announced || waits
		o.lost = false
		o.mu.Unlock()
		where := s.tabs[i].Name
		if where == "" {
			where = s.tabs[i].ID
		}
		if typed {
			win.note("A message from another agent is in the prompt box of " + where + ". Enter sends it, Ctrl+C clears it.")
		}
		if waits {
			win.note("A message from another agent waits in " + where + ". It goes in after you send or clear your text.")
		}
		if lost {
			win.note("Some input did not reach " + where + ": the agent or the terminal stopped taking it.")
		}
	}
}
