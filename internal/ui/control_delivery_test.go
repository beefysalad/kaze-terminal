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
	win.writeInput(tb, []byte("1"))
	sentSoon(t, p, "PEER\r")
}

// Keys another agent sends answer a prompt too, so messages do not wait on.
func TestControlKeysAnswerAnApprovalPrompt(t *testing.T) {
	win, tb, p := typingWindow(t)
	win.noteAgent(notify.Msg{Kind: notify.KindNeeds, Agent: "claude"}, tb.ID, 0)
	if err := win.control.Submit("t1", []byte("PEER")); err != ctl.ErrWaiting {
		t.Fatal(err)
	}
	if err := win.control.Keys("t1", []string{"down"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * controlDraftSettle)
	if got := p.sent(); strings.Contains(got, "PEER") {
		t.Fatalf("an arrow is no answer: %q", got)
	}
	if err := win.control.Keys("t1", []string{"enter"}); err != nil {
		t.Fatal(err)
	}
	sentSoon(t, p, "PEER\r")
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
		target.owner.asking = tc.asking
		if held, err := target.owner.wait("PEER", true, 0); !held || err != nil {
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
