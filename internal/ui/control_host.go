package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	ctl "github.com/beefysalad/kaze-terminal/internal/control"
	"github.com/beefysalad/kaze-terminal/internal/input"
	"github.com/beefysalad/kaze-terminal/internal/screen"
	"github.com/beefysalad/kaze-terminal/internal/term"
)

// controlPasteEnterDelay bounds the echo wait between a paste and its Enter.
const controlPasteEnterDelay = 100 * time.Millisecond

// controlPendingGrace is how long a tab reads as working after a send while
// its prompt hook has not arrived; without it a wait right after a send
// returns on the previous turn's idle state.
var controlPendingGrace = 10 * time.Second

type controlSession struct {
	session     *term.Session
	send        sync.Mutex   // keep control sequences and paste/Enter pairs together
	lastKey     atomic.Int64 // last owner key press, retained across publications
	noteSending atomic.Bool
	pending     atomic.Int64  // unix nanos of the last send still awaiting its prompt hook; 0 when none
	switching   atomic.Bool   // Kaze closes Claude here and reopens it on another account, until that one reports in
	entered     atomic.Uint64 // the shell's prompt marks when Enter was last pressed here
	owner       ownerInput    // the owner's unsent text, and sends waiting for it
}
type controlSnapshot struct {
	ownerKeys map[string]string // private immutable authentication data; never serialized
	tabs      []ctl.TabInfo
	sessions  map[string]*controlSession
	agentAt   map[string]uint64 // shellSeq when the agent in a tab was last seen, by a hook or its process
}

// enters returns what to call once p went in: it notes when p was an Enter.
func (c *controlSession) enters(p []byte) (sent func()) {
	if string(p) != "\r" {
		return func() {}
	}
	n := promptMarks(c.session) // before the write: its answer may be a prompt
	return func() { c.entered.Store(n) }
}

// runs says whether what the last Enter started still runs. Only a shell that
// marks its prompts tells; for any other this is false.
func (c *controlSession) runs() bool {
	n := promptMarks(c.session)
	return n > 0 && n == c.entered.Load()
}

func promptMarks(s *term.Session) uint64 {
	s.Lock()
	defer s.Unlock()
	return s.Applier().PromptSeq()
}

// controlHost keeps socket access on immutable snapshots and synchronized sessions.
// Renames cross a bounded inbox; its wake callback only invalidates the window.
type controlHost struct {
	noteQuiet      time.Duration // immutable after initialization; zero uses the default
	snapshot       atomic.Pointer[controlSnapshot]
	changesMu      sync.Mutex
	changes        chan struct{}
	spawnMu        sync.Mutex
	workerRequests []*controlWorkerRequest
	renameMu       sync.Mutex
	renames        []*controlRename
	wake           func() // immutable after initialization; only invalidates like onNotify
	labelsMu       sync.Mutex
	labels         map[string]map[string]string
	inbox          map[string]*controlInbox
}

var _ ctl.Host = (*controlHost)(nil)

// Tabs returns the published tabs. A hooked agent that was just sent input
// reads as working until its prompt hook lands or the grace passes.
func (h *controlHost) Tabs() []ctl.TabInfo {
	for {
		s := h.snapshot.Load()
		if s == nil {
			return nil
		}
		tabs := overlayPending(s, time.Now().UnixNano())
		// A prompt hook publishes before it clears pending, so a cleared hold
		// seen above means a newer snapshot exists: retry rather than report
		// the old idle state.
		if h.snapshot.Load() == s {
			return tabs
		}
	}
}

func overlayPending(s *controlSnapshot, now int64) []ctl.TabInfo {
	out, cloned := s.tabs, false
	for i, tab := range s.tabs {
		if tab.Status != "idle" && tab.Status != "needs" && tab.Status != "unknown" || (tab.Status == "needs" && tab.Role == "worker") {
			continue
		}
		target := s.sessions[tab.ID]
		if target.owner.count.Load() > 0 {
			if tab.Status == "needs" && target.owner.asks() {
				continue // the message waits for the owner's answer: say so
			}
		} else if at := target.pending.Load(); tab.Status == "unknown" || at == 0 || now-at >= int64(controlPendingGrace) {
			continue // without hooks nothing would end the hold but its grace
		}
		if !cloned {
			out, cloned = slices.Clone(s.tabs), true
		}
		out[i].Status = "working"
	}
	return out
}

// holdPending marks a send awaiting its prompt hook and wakes waiters when the
// grace ends, so a hook that never comes cannot leave a wait stuck.
func (h *controlHost) holdPending(target *controlSession) (release func()) {
	at := time.Now().UnixNano()
	target.pending.Store(at)
	time.AfterFunc(controlPendingGrace, h.wakeWaiters)
	return func() { target.pending.CompareAndSwap(at, 0) }
}

func (h *controlHost) clearPending(id string) {
	if s := h.snapshot.Load(); s != nil && s.sessions[id] != nil {
		s.sessions[id].pending.Store(0)
	}
}

// wakeWaiters closes the change channel without a new snapshot.
func (h *controlHost) wakeWaiters() {
	h.changesMu.Lock()
	if h.changes != nil {
		close(h.changes)
		h.changes = nil
	}
	h.changesMu.Unlock()
}
func (h *controlHost) session(id string) (*controlSession, error) {
	if s := h.snapshot.Load(); s != nil {
		if target := s.sessions[id]; target != nil {
			return target, nil
		}
	}
	return nil, fmt.Errorf("tab %s is closed or unknown", id)
}
func (h *controlHost) Screen(id string, lines int) (string, error) {
	target, err := h.session(id)
	if err != nil {
		return "", err
	}
	s := target.session
	s.Lock()
	defer s.Unlock()
	return screen.Text(s.Screen(), min(max(lines, 0), ctl.MaxLines)), nil
}
func (h *controlHost) Submit(id string, text []byte) error {
	target, err := h.session(id)
	if err != nil {
		return err
	}
	m := h.message(id, target, text) // before any wait: the agent may quit meanwhile
	target.send.Lock()
	defer target.send.Unlock()
	for {
		if err := h.refusal(id); err != nil {
			return err // a worker's prompt is the owner's: nothing is queued behind it
		}
		if !m.agent {
			m = h.message(id, target, text)
		}
		if h.gone(id, target.session, m) {
			return errAgentGone
		}
		held, err := target.owner.wait(m)
		if held || err != nil {
			if held && h.wake != nil {
				h.wake() // the owner is told that something waits
			}
			if held {
				err = ctl.ErrWaiting
			}
			return err
		}
		// The owner may start typing right here, or an approval prompt come up:
		// then it waits after all.
		if target.owner.begin(m.agent) != nil {
			continue
		}
		if err := h.submitClaimed(id, m, target, false); err != errAsking {
			return err
		}
	}
}

func (h *controlHost) message(id string, target *controlSession, text []byte) ownerMessage {
	return ownerMessage{text: string(text), agent: h.agentIn(id), prompts: shellPrompts(target.session)}
}

// submitClaimed types m into the prompt box that begin or take claimed, and lets
// go of it. The caller's send lock keeps the paste and Enter together. Keys the
// owner presses meanwhile are held back, so they land after the Enter. When only
// the Enter is refused, m waits for it: ErrWaiting for a message that was not
// waiting yet.
func (h *controlHost) submitClaimed(id string, m ownerMessage, target *controlSession, queued bool) error {
	typed, err := h.typeMessage(id, m, target)
	err = target.owner.finish(target.session, m, queued, typed, err)
	if err == ctl.ErrWaiting && target.owner.ready() { // the prompt is over already
		go h.deliverWaiting(id, target)
	}
	return err
}

// typeMessage checks what m was meant for again at each write. typed says its
// text is in the box, also when the Enter then failed.
func (h *controlHost) typeMessage(id string, m ownerMessage, target *controlSession) (typed bool, err error) {
	s := target.session
	s.Lock()
	modes := s.Applier().Modes()
	s.Unlock()
	// Hold before Enter is observable, so the prompt hook cannot clear first.
	release := h.holdPending(target)
	defer func() {
		if err != nil {
			release()
		}
	}()
	write := func(data []byte) error {
		return h.submitChecked(id, target, data, func() error {
			switch {
			case h.gone(id, s, m):
				return errAgentGone
			case m.agent && target.owner.approval():
				return errAsking
			}
			return nil
		})
	}
	if !m.typed {
		mark := s.EchoMark()
		if err := write(input.EncodePaste(m.text, modes)); err != nil {
			return false, err
		}
		s.WaitEcho(mark, controlPasteEnterDelay)
	}
	mark := s.EchoMark()
	if err := write([]byte{'\r'}); err != nil {
		return true, err
	}
	if target.owner.held() {
		s.WaitEcho(mark, controlPasteEnterDelay) // an Enter read together with text is only a new line
	}
	return true, nil
}

// refusal is why a tab takes no control input now, or nil.
func (h *controlHost) refusal(id string) error {
	if s := h.snapshot.Load(); s != nil {
		for _, tab := range s.tabs {
			if tab.ID == id {
				if err := ctl.WorkerInputGuard(tab); err != nil {
					return err
				}
				if s.sessions[id].switching.Load() {
					return errSwitching
				}
				return nil
			}
		}
	}
	return fmt.Errorf("tab %s is closed or unknown", id)
}

// publishControl runs only on the UI goroutine at existing state changes. It
// never invalidates a window or schedules work. Old snapshots stay immutable.
func (win *window) publishControl() {
	if win.mgr == nil {
		return
	}
	win.control.labelsMu.Lock()
	defer win.control.labelsMu.Unlock()
	old := win.control.snapshot.Load()
	list := win.mgr.Tabs()
	next := &controlSnapshot{ownerKeys: make(map[string]string, len(list)), tabs: make([]ctl.TabInfo, 0, len(list)), sessions: make(map[string]*controlSession, len(list)), agentAt: make(map[string]uint64, len(list))}
	for _, t := range list {
		id := "t" + strconv.Itoa(int(t.ID))
		if key := win.mgr.OwnerKey(t.ID); key != "" {
			next.ownerKeys[id] = key
		}
		// Discovery belongs to the existing UI model refresh. Publishing itself
		// must not start a worker whose completion could request a frame.
		loc := win.locs[t.ID]
		t.Session.Lock()
		cwd := t.Session.Applier().Cwd()
		t.Session.Unlock()
		// A repository still being looked up is not "no repository": until it resolves the
		// tab has a space of its own, so two tabs in different projects never share Shell.
		unresolved := loc.repo == "" && (loc.pending || loc.stale)
		if cwd != "" && cwd != loc.cwd {
			loc = locEntry{cwd: cwd}
			unresolved = true
		}
		spaceKey := loc.repo
		if unresolved {
			spaceKey = "unresolved:" + id
		}
		a := win.rowAgent(t.ID)
		if known := win.agentOf(t.ID); known.agentName() != "" {
			next.agentAt[id] = known.shellAt
		} else {
			next.agentAt[id] = win.detected[t.ID].shellAt
		}
		status := "shell"
		if a.agentName() != "" {
			status = "idle"
			if a.running {
				status = "working"
			}
			if win.agentOf(t.ID).agentName() == "" {
				status = "unknown" // found by process only: no hook says idle or working
			}
		}
		if win.alerts.markOf(t.ID) == markNeeds && t.Role != "worker" {
			status = "needs"
		}
		parent, firstMessage := "", ""
		if t.Parent != 0 {
			parent = workerID(t.Parent)
		}
		if w := win.workers[t.ID]; w != nil {
			firstMessage = w.firstMessage
			if w.firstMessage == "pending" {
				status = "starting"
			} else if w.firstMessage == "failed" || w.firstMessage == "unconfirmed" {
				status = "idle"
			}
			if w.needs {
				status = "needs"
			}
			if a.agentName() == "" {
				a.agent = w.agent
			}
		}
		if t.Exited {
			status = "exited"
		}
		name := win.names[t.ID]
		if name == "" {
			name = t.FixedTitle
		}
		folder := loc.cwd
		if folder == "" {
			folder = t.Dir
		}
		messages := win.control.inboxMessages(id)
		next.tabs = append(next.tabs, ctl.TabInfo{Unread: len(messages), Inbox: messages, Parent: parent, Role: t.Role, FirstMessage: firstMessage, ID: id, Name: name, Space: controlSpaceName(loc), SpaceKey: spaceKey, Folder: folder,
			Labels: cloneLabels(win.control.labels[id]), Agent: a.agentName(), Status: status, Since: a.since, Workspace: t.Group != nil})
		var target *controlSession
		if old != nil {
			target = old.sessions[id]
		}
		if target == nil || target.session != t.Session {
			target = &controlSession{session: t.Session}
		}
		next.sessions[id] = target
	}
	inheritWorkerSpaces(next.tabs)
	for id := range win.control.labels {
		if next.sessions[id] == nil {
			delete(win.control.labels, id)
		}
	}
	for id := range win.control.inbox {
		if next.sessions[id] == nil {
			delete(win.control.inbox, id)
		}
	}
	win.control.publish(next)
	for id, target := range next.sessions {
		if target.owner.ready() {
			go win.control.deliverWaiting(id, target)
		}
	}
}

func controlAdapter(host ctl.Host) func(json.RawMessage) any {
	return func(raw json.RawMessage) any { return controlContextAdapter(host)(context.Background(), raw) }
}

func controlContextAdapter(host ctl.Host, options ...ctl.Options) func(context.Context, json.RawMessage) any {
	return func(ctx context.Context, raw json.RawMessage) any {
		var req ctl.Request
		if err := json.Unmarshal(raw, &req); err != nil {
			return ctl.Reply{Error: &ctl.Error{Code: ctl.CodeInvalidRequest, Message: "invalid control request"}}
		}
		return ctl.HandleContext(ctx, host, req, options...)
	}
}

// publish stores the snapshot and broadcasts under the subscription lock, so a
// waiter cannot pair a stale snapshot with a newer notification channel.
func (h *controlHost) publish(next *controlSnapshot) {
	h.changesMu.Lock()
	h.snapshot.Store(next)
	if h.changes != nil {
		close(h.changes)
		h.changes = nil
	}
	h.changesMu.Unlock()
}
func (h *controlHost) StatusChanges() ([]ctl.TabInfo, <-chan struct{}) {
	h.changesMu.Lock()
	defer h.changesMu.Unlock()
	if h.changes == nil {
		h.changes = make(chan struct{})
	}
	return h.Tabs(), h.changes
}
func (h *controlHost) OutputChanges(id string) (<-chan struct{}, func(), time.Time, error) {
	target, err := h.session(id)
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	wake := make(chan struct{}, 1)
	remove := target.session.AddOutputObserver(func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	return wake, remove, target.session.LastOutputTime(), nil
}

// OwnerKey reads only the immutable published snapshot on socket goroutines.
func (h *controlHost) OwnerKey(id string) string {
	if s := h.snapshot.Load(); s != nil {
		return s.ownerKeys[id]
	}
	return ""
}

// submitInput pairs the latest immutable eligibility check with the bounded
// input enqueue. Publication uses the same lock, so a published refusal cannot
// be bypassed by a request waiting on send or echo. No UI state is read here.
func (h *controlHost) submitInput(id string, target *controlSession, data []byte) error {
	return h.submitChecked(id, target, data, func() error { return nil })
}

// submitChecked is submitInput with one more check, made right at the enqueue.
func (h *controlHost) submitChecked(id string, target *controlSession, data []byte, check func() error) error {
	h.changesMu.Lock()
	defer h.changesMu.Unlock()
	snapshot := h.snapshot.Load()
	if snapshot == nil || snapshot.sessions[id] != target {
		return fmt.Errorf("tab %s is closed or unknown", id)
	}
	for _, tab := range snapshot.tabs {
		if tab.ID == id {
			if err := ctl.WorkerInputGuard(tab); err != nil {
				return err
			}
			if target.switching.Load() {
				return errSwitching
			}
			if err := check(); err != nil {
				return err
			}
			sent := target.enters(data)
			if result := target.session.Submit(data); result != term.Accepted {
				return fmt.Errorf("input to %s: %s", id, result)
			}
			sent()
			return nil
		}
	}
	return fmt.Errorf("tab %s is closed or unknown", id)
}

// inheritWorkerSpaces gives every worker its parent's space, as the sidebar does. A
// worker's own location lags (a fresh one has none and would read as "Shell"), and
// parent and worker must always share a space or they could not reach each other.
func inheritWorkerSpaces(list []ctl.TabInfo) {
	index := make(map[string]int, len(list))
	for i, tab := range list {
		index[tab.ID] = i
	}
	for i := range list {
		root, hops := i, 0
		for list[root].Role == "worker" && list[root].Parent != "" && hops < 8 {
			parent, ok := index[list[root].Parent]
			if !ok {
				break
			}
			root, hops = parent, hops+1
		}
		list[i].Space, list[i].SpaceKey = list[root].Space, list[root].SpaceKey
	}
}
