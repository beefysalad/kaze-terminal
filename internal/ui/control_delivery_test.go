package ui

import (
	"strings"
	"sync"
	"testing"
	"time"

	ctl "github.com/beefysalad/kaze-terminal/internal/control"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/ptyx"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// midPTY runs mid once, right after the message's text reached the program and
// before its Enter does.
type midPTY struct {
	*recPTY
	once sync.Once
	mid  func()
}

func (p *midPTY) Write(b []byte) (int, error) {
	n, err := p.recPTY.Write(b)
	if strings.Contains(string(b), "PEER") {
		p.once.Do(p.mid)
	}
	return n, err
}

func midWindow(t *testing.T) (*window, *tabs.Tab, *midPTY) {
	t.Helper()
	win, _, _ := typingWindow(t)
	p := &midPTY{recPTY: newRecPTY(), mid: func() {}}
	win.mgr = tabs.NewManager(func([]string, string) (ptyx.Session, error) { return p, nil }, 80, 24, nil)
	t.Cleanup(win.mgr.CloseAll)
	tb := openIn(t, win, "")
	win.noteAgent(notify.Msg{Kind: notify.KindSession, Agent: "claude"}, tb.ID, 0)
	return win, tb, p
}

func noneWaiting(t *testing.T, target *controlSession) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); target.owner.count.Load() != 0; time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the message still waits")
		}
	}
}

// The agent can quit while the delivery waits for its turn to type.
func TestQueuedMessageRechecksTheAgentUnderTheSendLock(t *testing.T) {
	win, tb, p := typingWindow(t)
	target := win.control.snapshot.Load().sessions["t1"]
	win.writeInput(tb, []byte("draft"))
	if err := win.control.Submit("t1", []byte("PEER")); err != ctl.ErrWaiting {
		t.Fatal(err)
	}
	target.send.Lock()
	win.writeInput(tb, []byte{'\r'})
	time.Sleep(5 * controlDraftSettle) // the delivery is at the lock now
	_, err := p.w.Write([]byte("\x1b]133;A\x07"))
	for deadline := time.Now().Add(2 * time.Second); shellPrompts(tb.Session) == 0 && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	target.send.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	noneWaiting(t, target)
	time.Sleep(20 * time.Millisecond)
	if got := p.sent(); strings.Contains(got, "PEER") {
		t.Fatalf("typed into the shell: %q", got)
	}
}

// It can also quit between the text and its Enter: the shell must not run it.
func TestNoEnterOnceTheShellIsBack(t *testing.T) {
	for _, queued := range []bool{false, true} {
		win, tb, p := midWindow(t)
		target := win.control.snapshot.Load().sessions["t1"]
		p.mid = func() { _, _ = p.w.Write([]byte("\x1b]133;A\x07")) }
		if queued {
			win.writeInput(tb, []byte("draft"))
		}
		err := win.control.Submit("t1", []byte("PEER"))
		if queued {
			win.writeInput(tb, []byte{'\r'})
			sentSoon(t, p.recPTY, "PEER")
			noneWaiting(t, target)
		} else if err == nil || err == ctl.ErrWaiting {
			t.Errorf("the sender was told %v", err)
		}
		time.Sleep(20 * time.Millisecond)
		if got := p.sent(); !strings.HasSuffix(got, "PEER") {
			t.Errorf("queued %v: the shell ran it: %q", queued, got)
		}
	}
}

// A send must not answer the approval prompt an agent shows.
func TestSendWaitsForAnApprovalPrompt(t *testing.T) {
	win, tb, p := typingWindow(t)
	win.noteAgent(notify.Msg{Kind: notify.KindNeeds, Agent: "claude"}, tb.ID, 0)
	r := ctl.Handle(&win.control, ctl.Request{Op: "send", Tab: "t1", Text: "PEER"})
	if !r.OK || r.Reason != ctl.ReasonWaiting || !strings.Contains(r.Warning, "approval") {
		t.Errorf("%+v", r)
	}
	time.Sleep(3 * controlDraftSettle)
	if got := p.sent(); got != "" {
		t.Fatalf("typed into the approval prompt: %q", got)
	}
	win.writeInput(tb, []byte("1")) // the agent may ask a second question right after
	time.Sleep(3 * controlDraftSettle)
	if got := p.sent(); got != "1" {
		t.Fatalf("an answer is not yet the end of the prompt: %q", got)
	}
	win.noteAgent(notify.Msg{Kind: notify.KindDone, Agent: "claude"}, tb.ID, 0)
	sentSoon(t, p, "PEER\r")
}

// Escape and Ctrl+C end an approval prompt, and Claude has no hook for that. A
// redraw or an arrow does not, whoever sends it.
func TestWhatEndsAnApprovalPrompt(t *testing.T) {
	for _, tc := range []struct {
		key  string
		ends bool
	}{{"down", false}, {"ctrl+l", false}, {"tab", false}, {"enter", false}, {"esc", true}, {"ctrl+c", true}} {
		win, tb, p := typingWindow(t)
		win.noteAgent(notify.Msg{Kind: notify.KindNeeds, Agent: "claude"}, tb.ID, 0)
		if err := win.control.Submit("t1", []byte("PEER")); err != ctl.ErrWaiting {
			t.Fatal(err)
		}
		if err := win.control.Keys("t1", []string{tc.key}); err != nil {
			t.Fatal(err)
		}
		if tc.ends {
			sentSoon(t, p, "PEER\r")
			continue
		}
		time.Sleep(4 * controlDraftSettle)
		if got := p.sent(); strings.Contains(got, "PEER") {
			t.Errorf("%s ended the prompt: %q", tc.key, got)
		}
	}
}

// An approval prompt that comes up between a message and its Enter holds the
// Enter back, and the text is not typed a second time afterwards.
func TestHeldEnterDoesNotRepeatTheMessage(t *testing.T) {
	needs := map[string]func(*window, tabs.TabID){
		"tab": func(win *window, id tabs.TabID) { win.control.ownerHook(id, notify.KindNeeds) },
		"worker": func(win *window, _ tabs.TabID) {
			next := *win.control.snapshot.Load()
			next.tabs = append([]ctl.TabInfo(nil), next.tabs...)
			next.tabs[0].Role, next.tabs[0].FirstMessage, next.tabs[0].Status = "worker", "delivered", "needs"
			win.control.publish(&next)
		},
	}
	for name, ask := range needs {
		for _, queued := range []bool{false, true} {
			win, tb, p := midWindow(t)
			target := win.control.snapshot.Load().sessions["t1"]
			p.mid = func() { ask(win, tb.ID) }
			want := "PEER"
			if queued {
				want = "draft\rPEER"
				win.writeInput(tb, []byte("draft"))
			}
			if err := win.control.Submit("t1", []byte("PEER")); err != ctl.ErrWaiting {
				t.Errorf("%s, queued %v: the sender was told %v", name, queued, err)
			}
			if queued {
				win.writeInput(tb, []byte{'\r'})
			}
			sentSoon(t, p.recPTY, "PEER")
			time.Sleep(controlPasteEnterDelay + 5*controlDraftSettle)
			if got := p.sent(); got != want {
				t.Errorf("%s, queued %v: answered the prompt: %q", name, queued, got)
			}
			win.noteAgent(notify.Msg{Kind: notify.KindDone, Agent: "claude"}, tb.ID, 0)
			noneWaiting(t, target)
			time.Sleep(20 * time.Millisecond)
			if got := p.sent(); got != want+"\r" {
				t.Errorf("%s, queued %v: sent %q, want %q", name, queued, got, want+"\r")
			}
		}
	}
}

// A note whose text is in already is delivered, not deferred and typed again.
func TestNoteWithAHeldEnterIsNotDeferred(t *testing.T) {
	win, tb, p := midWindow(t)
	p.mid = func() { win.control.ownerHook(tb.ID, notify.KindNeeds) }
	if err := win.control.submitNote("t1", []byte("PEER")); err != nil {
		t.Fatal(err)
	}
	win.noteAgent(notify.Msg{Kind: notify.KindDone, Agent: "claude"}, tb.ID, 0)
	sentSoon(t, p.recPTY, "PEER\r")
}

// Putting a note back must not bring back the ones delivered before it.
func TestDeferredNoteLeavesDeliveredOnesAlone(t *testing.T) {
	win, _, _ := typingWindow(t)
	h := &win.control
	target := h.snapshot.Load().sessions["t1"]
	settled := func() {
		for deadline := time.Now().Add(2 * time.Second); target.noteSending.Load(); time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("the note never settled")
			}
		}
	}
	tick := func(answer error) (text string) {
		win.noteTick(time.Now().Add(time.Hour), func(_ string, b []byte) error { text = string(b); return answer })
		settled()
		return text
	}
	for _, step := range []struct {
		text, want string
		answer     error
	}{{"FIRST", "FIRST", nil}, {"SECOND", "SECOND", errNoteDeferred}, {"", "SECOND", nil}} {
		if step.text != "" {
			if err := h.EnqueueInbox("t1", "report", step.text); err != nil {
				t.Fatal(err)
			}
		}
		if got := tick(step.answer); got != step.want {
			t.Fatalf("typed %q, want %q", got, step.want)
		}
	}
}

// An agent found by its process has no idle state; a wait must still see that a
// message for it is not in yet. One waiting on an approval keeps saying so.
func TestWaitingMessageShowsInTheStatus(t *testing.T) {
	for _, tc := range []struct {
		status, want string
		asking       bool
	}{{"unknown", "working", false}, {"idle", "working", false}, {"needs", "needs", true}} {
		target := &controlSession{}
		target.owner.text = []rune("draft")
		target.owner.asking, target.owner.blocked = tc.asking, tc.asking
		if held, err := target.owner.wait(ownerMessage{text: "PEER", agent: true}); !held || err != nil {
			t.Fatal(held, err)
		}
		s := &controlSnapshot{tabs: []ctl.TabInfo{{ID: "t1", Agent: "codex", Status: tc.status}}, sessions: map[string]*controlSession{"t1": target}}
		if got := overlayPending(s, time.Now().UnixNano())[0].Status; got != tc.want {
			t.Errorf("%s reads %s, want %s", tc.status, got, tc.want)
		}
	}
}

// A delivery refused by a worker's prompt starts again once that is answered.
func TestDeliveryResumesAfterAWorkerRefusal(t *testing.T) {
	win, tb, p := typingWindow(t)
	target := win.control.snapshot.Load().sessions["t1"]
	win.writeInput(tb, []byte("draft"))
	if err := win.control.Submit("t1", []byte("PEER")); err != ctl.ErrWaiting {
		t.Fatal(err)
	}
	refused := *win.control.snapshot.Load()
	refused.tabs = append([]ctl.TabInfo(nil), refused.tabs...)
	refused.tabs[0].Role, refused.tabs[0].FirstMessage, refused.tabs[0].Status = "worker", "delivered", "needs"
	win.control.publish(&refused)
	win.writeInput(tb, []byte{'\r'})
	time.Sleep(5 * controlDraftSettle)
	if got := p.sent(); strings.Contains(got, "PEER") {
		t.Fatalf("typed into the worker's prompt: %q", got)
	}
	win.publishControl()
	noneWaiting(t, target)
	if got := sentSoon(t, p, "PEER\r"); got != "draft\rPEER\r" {
		t.Fatalf("%q", got)
	}
}

func shellIsBack(t *testing.T, win *window, tb *tabs.Tab, p *recPTY) {
	t.Helper()
	before := shellPrompts(tb.Session)
	if _, err := p.w.Write([]byte("\x1b]133;A\x07")); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(2 * time.Second); shellPrompts(tb.Session) == before; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no shell prompt")
		}
	}
	win.leaveAgents(win.mgr.Tabs())
}

// A send meant for an agent is not one for the shell it left while the send waited.
func TestDirectSendKeepsItsRecipient(t *testing.T) {
	win, tb, p := typingWindow(t)
	target := win.control.snapshot.Load().sessions["t1"]
	target.send.Lock()
	done := make(chan ctl.Reply, 1)
	go func() { done <- ctl.Handle(&win.control, ctl.Request{Op: "send", Tab: "t1", Text: "PEER"}) }()
	time.Sleep(30 * time.Millisecond) // it is at the lock now
	shellIsBack(t, win, tb, p)
	target.send.Unlock()
	if r := <-done; r.OK {
		t.Errorf("%+v", r)
	}
	time.Sleep(20 * time.Millisecond)
	if got := p.sent(); got != "" {
		t.Fatalf("typed into the shell: %q", got)
	}
}

// The owner's own Enter, held while a message went in, must not run it either.
func TestHeldKeysDoNotRunTheMessage(t *testing.T) {
	win, tb, p := midWindow(t)
	p.mid = func() {
		win.control.ownerWrite(tb, []byte{'\r'})
		_, _ = p.w.Write([]byte("\x1b]133;A\x07"))
	}
	if err := win.control.Submit("t1", []byte("PEER")); err == nil || err == ctl.ErrWaiting {
		t.Errorf("the sender was told %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	if got := p.sent(); got != "PEER" {
		t.Fatalf("the shell ran it: %q", got)
	}
}

// Text left in the box by an approval prompt becomes the owner's once they type
// there: their Enter sends it, and Kaze adds none.
func TestOwnerTakesOverAMessageLeftInTheBox(t *testing.T) {
	for end, want := range map[string]string{"\r": "PEER1MINE\r", "\x03": "PEER1MINE\x03"} {
		win, tb, p := midWindow(t)
		target := win.control.snapshot.Load().sessions["t1"]
		p.mid = func() { win.control.ownerHook(tb.ID, notify.KindNeeds) }
		if err := win.control.Submit("t1", []byte("PEER")); err != ctl.ErrWaiting {
			t.Fatal(err)
		}
		win.writeInput(tb, []byte("1"))
		win.waitingTick()
		if !strings.Contains(win.notice, "Enter") {
			t.Errorf("the owner is not told what is in the box: %q", win.notice)
		}
		win.writeInput(tb, []byte("MINE"))
		win.noteAgent(notify.Msg{Kind: notify.KindDone, Agent: "claude"}, tb.ID, 0)
		time.Sleep(3 * controlDraftSettle)
		win.writeInput(tb, []byte(end))
		noneWaiting(t, target)
		time.Sleep(4 * controlDraftSettle)
		if got := p.sent(); got != want {
			t.Errorf("sent %q, want %q", got, want)
		}
	}
}

// Messages for an agent that quit go; the ones for the next agent stay.
func TestOnlyTheOldAgentsMessagesAreDropped(t *testing.T) {
	win, tb, p := typingWindow(t)
	win.noteAgent(notify.Msg{Kind: notify.KindNeeds, Agent: "claude"}, tb.ID, 0)
	if err := win.control.Submit("t1", []byte("OLD")); err != ctl.ErrWaiting {
		t.Fatal(err)
	}
	shellIsBack(t, win, tb, p)
	win.noteAgent(notify.Msg{Kind: notify.KindSession, Agent: "codex"}, tb.ID, shellSeq(tb))
	win.writeInput(tb, []byte("draft"))
	if err := win.control.Submit("t1", []byte("NEW")); err != ctl.ErrWaiting {
		t.Fatal(err)
	}
	win.writeInput(tb, []byte{'\r'})
	sentSoon(t, p, "NEW\r")
	if got := p.sent(); got != "draft\rNEW\r" {
		t.Fatalf("%q", got)
	}
}

// Nothing waits on an approval prompt of an agent that is gone.
func TestLeavingAgentEndsItsPrompt(t *testing.T) {
	win, tb, p := typingWindow(t)
	target := win.control.snapshot.Load().sessions["t1"]
	win.noteAgent(notify.Msg{Kind: notify.KindNeeds, Agent: "claude"}, tb.ID, 0)
	if err := win.control.Submit("t1", []byte("OLD")); err != ctl.ErrWaiting {
		t.Fatal(err)
	}
	shellIsBack(t, win, tb, p)
	noneWaiting(t, target)
	if got := p.sent(); got != "" {
		t.Fatalf("typed into the shell: %q", got)
	}
}

// A report behind an approval prompt waits without drawing frame after frame.
func TestNoteBehindAnApprovalAsksForNoFrame(t *testing.T) {
	win, tb, _ := typingWindow(t)
	win.control.ownerHook(tb.ID, notify.KindNeeds)
	if err := win.control.EnqueueInbox("t1", "report", "REPORT"); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if at, ok := win.noteTick(later, nil); ok {
		t.Fatalf("a frame at %v", at)
	}
	win.control.ownerHook(tb.ID, notify.KindDone)
	if _, ok := win.noteTick(later, nil); !ok {
		t.Fatal("the report still waits")
	}
}

// Kaze notices a quit agent on its next frame, which a hidden window may draw
// late. A message sent before that must not run in the shell.
func TestSendBeforeTheQuitIsNoticed(t *testing.T) {
	win, tb, p := typingWindow(t)
	if r := ctl.Handle(&win.control, ctl.Request{Op: "label", Tab: "t1", Key: "k", Value: "v"}); !r.OK {
		t.Fatalf("%+v", r) // a label republishes the tabs
	}
	if _, err := p.w.Write([]byte("\x1b]133;A\x07")); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(2 * time.Second); shellPrompts(tb.Session) == 0 && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	if err := win.control.Submit("t1", []byte("PEER")); err == nil || err == ctl.ErrWaiting {
		t.Errorf("the sender was told %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	if got := p.sent(); got != "" {
		t.Fatalf("typed into the shell: %q", got)
	}
}

// The program last seen in front of a tab is checked once a second. Until then a
// quit agent still looks present, and a message must not run in its shell. The
// next agent, known by its process alone, takes messages again.
func TestSendAfterADetectedAgentQuit(t *testing.T) {
	win, tb, p := typingWindow(t)
	probe := newProbe()
	probe.install(win)
	probe.fg[tb.ID], probe.out[tb.ID], probe.names[100], probe.names[200] = 100, 1, "claude", "claude"
	win.detectAgents(t0)
	shellIsBack(t, win, tb, p)
	probe.out[tb.ID] = 2
	win.detectAgents(t0.Add(300 * time.Millisecond))
	win.publishControl()
	if err := win.control.Submit("t1", []byte("PEER")); err == nil || err == ctl.ErrWaiting {
		t.Errorf("the sender was told %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	if got := p.sent(); got != "" {
		t.Fatalf("typed into the shell: %q", got)
	}
	probe.fg[tb.ID] = 200
	win.detectAgents(t0.Add(2 * time.Second))
	if err := win.control.Submit("t1", []byte("NEW")); err != nil {
		t.Fatal("the next agent is refused:", err)
	}
	sentSoon(t, p, "NEW\r")
}

// leftInTheBox is a tab whose approval prompt came up between PEER and its Enter,
// and was answered with 1.
func leftInTheBox(t *testing.T) (*window, *tabs.Tab, *midPTY, *controlSession) {
	t.Helper()
	win, tb, p := midWindow(t)
	p.mid = func() { win.control.ownerHook(tb.ID, notify.KindNeeds) }
	if err := win.control.Submit("t1", []byte("PEER")); err != ctl.ErrWaiting {
		t.Fatal(err)
	}
	win.writeInput(tb, []byte("1"))
	return win, tb, p, win.control.snapshot.Load().sessions["t1"]
}

// The notice says Enter sends the text in the box: then Kaze must not add one.
func TestOwnersEnterSendsTheMessageInTheBox(t *testing.T) {
	win, tb, p, target := leftInTheBox(t)
	win.writeInput(tb, []byte{'\r'})
	if !target.owner.typing() {
		t.Error("it may have answered a second question: the box is not known to be empty")
	}
	win.noteAgent(notify.Msg{Kind: notify.KindPrompt, Agent: "claude"}, tb.ID, 0)
	if target.owner.typing() || target.owner.count.Load() != 0 {
		t.Error("its prompt hook says it was sent")
	}
	win.noteAgent(notify.Msg{Kind: notify.KindDone, Agent: "claude"}, tb.ID, 0)
	time.Sleep(5 * controlDraftSettle)
	if got := p.sent(); got != "PEER1\r" {
		t.Fatalf("%q", got)
	}
}

// Any edit makes the text in the box the owner's; the mouse and focus do not.
func TestEditingTheMessageInTheBoxTakesItOver(t *testing.T) {
	for key, takes := range map[string]bool{"\x1b\x7f": true, "\x1b[3~": true, "\x1b[D": true, "\x7f": true, "\x15": true,
		"\x1b[O": false, "\x1b[I": false, "\x1b[<0;1;1M": false} {
		win, tb, p, _ := leftInTheBox(t)
		win.writeInput(tb, []byte(key))
		win.noteAgent(notify.Msg{Kind: notify.KindDone, Agent: "claude"}, tb.ID, 0)
		time.Sleep(5 * controlDraftSettle)
		want := "PEER1" + key
		if !takes {
			want += "\r"
		}
		if got := p.sent(); got != want {
			t.Errorf("after %q: %q, want %q", key, got, want)
		}
	}
}

// A wait under way ends when the owner clears the last waiting message.
func TestClearingTheMessageEndsAWait(t *testing.T) {
	win, tb, _, target := leftInTheBox(t)
	done := make(chan ctl.Reply, 1)
	go func() { done <- ctl.Handle(&win.control, ctl.Request{Op: "wait", Tab: "t1", Timeout: 2}) }()
	time.Sleep(50 * time.Millisecond)
	win.writeInput(tb, []byte{3})
	noneWaiting(t, target)
	if r := <-done; !r.OK {
		t.Fatalf("%+v", r)
	}
}

// A report behind a waiting message draws no frames until that one is in.
func TestNoteBehindAWaitingMessageAsksForNoFrame(t *testing.T) {
	win, tb, _ := typingWindow(t)
	target := win.control.snapshot.Load().sessions["t1"]
	win.control.ownerHook(tb.ID, notify.KindNeeds)
	if err := win.control.Submit("t1", []byte("PEER")); err != ctl.ErrWaiting {
		t.Fatal(err)
	}
	if err := win.control.EnqueueInbox("t1", "report", "REPORT"); err != nil {
		t.Fatal(err)
	}
	win.control.ownerHook(tb.ID, notify.KindDone)
	later := time.Now().Add(time.Hour)
	if at, ok := win.noteTick(later, nil); ok {
		t.Fatalf("a frame at %v", at)
	}
	win.publishControl()
	noneWaiting(t, target)
	if _, ok := win.noteTick(later, nil); !ok {
		t.Fatal("the report still waits")
	}
}

// Whoever presses the Enter for the text in the box, it is the only one, and a
// wait under way goes on until the agent has taken the turn.
func TestTheEnterForTheMessageInTheBoxStartsATurn(t *testing.T) {
	for _, by := range []string{"owner", "keys"} {
		win, tb, p, target := leftInTheBox(t)
		done := make(chan ctl.Reply, 1)
		go func() { done <- ctl.Handle(&win.control, ctl.Request{Op: "wait", Tab: "t1", Timeout: 5}) }()
		time.Sleep(30 * time.Millisecond)
		if by == "owner" {
			win.writeInput(tb, []byte{'\r'})
		} else if err := win.control.Keys("t1", []string{"enter"}); err != nil {
			t.Fatal(err)
		}
		if n := target.owner.count.Load(); n != 0 {
			t.Errorf("%s: %d still waiting", by, n)
		}
		select {
		case r := <-done:
			t.Errorf("%s: the wait ended before the turn began: %+v", by, r)
			done <- r
		case <-time.After(50 * time.Millisecond):
		}
		win.noteAgent(notify.Msg{Kind: notify.KindPrompt, Agent: "claude"}, tb.ID, 0)
		if got := win.control.Tabs()[0].Status; got != "working" {
			t.Errorf("%s: %s", by, got)
		}
		win.noteAgent(notify.Msg{Kind: notify.KindDone, Agent: "claude"}, tb.ID, 0)
		if r := <-done; !r.OK {
			t.Errorf("%s: %+v", by, r)
		}
		time.Sleep(5 * controlDraftSettle)
		if got := p.sent(); got != "PEER1\r" {
			t.Errorf("%s: %q", by, got)
		}
	}
}

// An Enter that only picks a file sends nothing, so a cancel after it leaves the
// tab idle at once.
func TestAFilePickInTheBoxIsNoSend(t *testing.T) {
	win, tb, _, _ := leftInTheBox(t)
	win.writeInput(tb, []byte(" @file"))
	win.writeInput(tb, []byte{'\r'})
	if got := win.control.Tabs()[0].Status; got != "working" {
		t.Errorf("the message still waits, yet the tab reads %s", got)
	}
	win.writeInput(tb, []byte{3})
	if got := win.control.Tabs()[0].Status; got != "idle" {
		t.Errorf("cancelled, yet the tab reads %s", got)
	}
}
