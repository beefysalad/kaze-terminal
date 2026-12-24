package ui

import (
	"strings"
	"testing"
	"time"

	ctl "github.com/beefysalad/kaze-terminal/internal/control"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/ptyx"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

func sentSoon(t *testing.T, p *recPTY, want string) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(p.sent(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("never sent %q; got %q", want, p.sent())
		}
		time.Sleep(2 * time.Millisecond)
	}
	return p.sent()
}

// typingWindow is a window with one idle Claude tab and what its PTY was sent.
func typingWindow(t *testing.T) (*window, *tabs.Tab, *recPTY) {
	t.Helper()
	old := controlDraftSettle
	controlDraftSettle = 20 * time.Millisecond
	t.Cleanup(func() { controlDraftSettle = old })
	win, _ := sideWindow(t, true)
	p := newRecPTY()
	win.mgr = tabs.NewManager(func([]string, string) (ptyx.Session, error) { return p, nil }, 80, 24, nil)
	t.Cleanup(win.mgr.CloseAll)
	tb := openIn(t, win, "")
	win.noteAgent(notify.Msg{Kind: notify.KindSession, Agent: "claude"}, tb.ID, 0)
	return win, tb, p
}

// Issue #233: a message sent while the owner has a half-typed prompt must not
// join it. It waits, and goes in once the owner's own prompt is on its way.
func TestSendWaitsForOwnersDraft(t *testing.T) {
	win, tb, p := typingWindow(t)
	win.writeInput(tb, []byte("my half typed"))
	r := ctl.Handle(&win.control, ctl.Request{Op: "send", Tab: "t1", Text: "PEER"})
	if !r.OK || r.Reason != ctl.ReasonWaiting || r.Warning == "" {
		t.Fatalf("%+v", r)
	}
	if got := win.control.Tabs()[0].Status; got != "working" {
		t.Fatalf("a wait would return before the message is in: %s", got)
	}
	time.Sleep(3 * controlDraftSettle)
	win.writeInput(tb, []byte(" thought"))
	win.writeInput(tb, []byte{'\r'})
	got := sentSoon(t, p, "PEER")
	if !strings.HasPrefix(got, "my half typed thought\r") {
		t.Fatalf("message joined the draft: %q", got)
	}
}

func TestDraftHoldsNotesPastTheQuietWindow(t *testing.T) {
	win, tb, _ := typingWindow(t)
	win.writeInput(tb, []byte("thinking"))
	if err := win.control.EnqueueInbox("t1", "report", "REPORT"); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if at, ok := win.noteTick(later, nil); ok {
		t.Fatalf("a report would be typed over the draft at %v", at)
	}
	if err := win.control.submitNote("t1", []byte("REPORT")); err != errNoteDeferred {
		t.Fatal("submitNote ignored the draft", err)
	}
	win.writeInput(tb, []byte{3})
	if _, ok := win.noteTick(later, nil); !ok {
		t.Fatal("a cleared draft still holds the report")
	}
}

// Keys pressed between a message and its Enter must come after both.
func TestOwnerKeysDuringSendGoAfterIt(t *testing.T) {
	win, tb, p := typingWindow(t)
	target := win.control.snapshot.Load().sessions["t1"]
	if err := target.owner.begin(true); err != nil {
		t.Fatal(err)
	}
	if !win.writeInput(tb, []byte("abc")) {
		t.Fatal("input refused")
	}
	time.Sleep(20 * time.Millisecond)
	if got := p.sent(); got != "" {
		t.Fatalf("typed into the message: %q", got)
	}
	if err := target.owner.finish(tb.Session, ownerMessage{}, false, true, nil); err != nil {
		t.Fatal(err)
	}
	sentSoon(t, p, "abc")
	if !target.owner.typing() {
		t.Fatal("the held keys are a draft now")
	}
}

func TestDraftTracking(t *testing.T) {
	const paste = "\x1b[200~two\nlines\x1b[201~"
	for _, tc := range []struct {
		name  string
		in    []string
		draft bool
	}{
		{"nothing", nil, false},
		{"text", []string{"hi"}, true},
		{"sent", []string{"hi", "\r"}, false},
		{"erased", []string{"hé", "\x7f", "\x7f"}, false},
		{"partly erased", []string{"hey", "\x7f"}, true},
		{"words erased", []string{"one two", "\x17", "\x1b\x7f"}, false},
		{"punctuated word", []string{"foo.bar", "\x17"}, true},
		{"line killed", []string{"one two", "\x15"}, false},
		{"line killed after moving", []string{"one", "\x1b[D", "\x15"}, true},
		{"cancelled", []string{"one", "\x1b[D", "\x03"}, false},
		{"new line", []string{"one", "\x1b\r"}, true},
		{"backslash new line", []string{`one\`, "\r"}, true},
		{"file pick", []string{"see @src/ma", "\r"}, true},
		{"address is no pick", []string{"mail a@b", "\r"}, false},
		{"paste", []string{paste}, true},
		{"paste sent", []string{paste, "\r"}, false},
		{"image", []string{"\x16"}, true},
		{"recalled prompt", []string{"\x1b[A"}, true},
		{"recalled, app keys", []string{"\x1bOA"}, true},
		{"menu left", []string{"\x1b[A", "\x1b"}, false},
		{"mode switch", []string{"\x1b[Z"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var o ownerInput
			for _, p := range tc.in {
				o.note([]byte(p))
			}
			if got := o.typing(); got != tc.draft {
				t.Fatalf("draft %v, want %v", got, tc.draft)
			}
		})
	}
}

// An answer to an approval prompt is neither a draft nor the end of one.
func TestApprovalAnswerLeavesDraftAlone(t *testing.T) {
	win, tb, _ := typingWindow(t)
	target := win.control.snapshot.Load().sessions["t1"]
	ask := func() { win.noteAgent(notify.Msg{Kind: notify.KindNeeds, Agent: "claude"}, tb.ID, 0) }
	ask()
	win.writeInput(tb, []byte("1"))
	if target.owner.typing() {
		t.Fatal("an answer reads as a draft")
	}
	win.writeInput(tb, []byte("next"))
	ask()
	win.writeInput(tb, []byte("\x1b[B"))
	win.writeInput(tb, []byte{'\r'})
	if !target.owner.typing() {
		t.Fatal("an answer cleared the draft behind the prompt")
	}
}

// Enter on a file pick may have sent the prompt after all: its hook says so.
func TestPromptHookSettlesAnUnsureEnter(t *testing.T) {
	win, tb, _ := typingWindow(t)
	target := win.control.snapshot.Load().sessions["t1"]
	prompt := func() { win.noteAgent(notify.Msg{Kind: notify.KindPrompt, Agent: "claude"}, tb.ID, 0) }
	win.writeInput(tb, []byte("read @main.go"))
	win.writeInput(tb, []byte{'\r'})
	prompt()
	if target.owner.typing() {
		t.Fatal("the prompt was sent, yet its draft stays")
	}
	win.writeInput(tb, []byte("already the next one"))
	prompt() // a late hook for the earlier prompt
	if !target.owner.typing() {
		t.Fatal("a late hook cleared a new draft")
	}
}

// The agent can quit while a message waits. Its shell must not run the message.
func TestWaitingMessageNeverReachesTheShell(t *testing.T) {
	win, tb, p := typingWindow(t)
	win.writeInput(tb, []byte("/exit"))
	if err := win.control.Submit("t1", []byte("PEER")); err != ctl.ErrWaiting {
		t.Fatal(err)
	}
	win.writeInput(tb, []byte{'\r'})
	if _, err := p.w.Write([]byte("\x1b]133;A\x07")); err != nil {
		t.Fatal(err)
	}
	target := win.control.snapshot.Load().sessions["t1"]
	deadline := time.Now().Add(2 * time.Second)
	for target.owner.count.Load() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the message still waits")
		}
		time.Sleep(2 * time.Millisecond)
	}
	if got := p.sent(); strings.Contains(got, "PEER") {
		t.Fatalf("typed into the shell: %q", got)
	}
}

func TestShellTabsTakeSendsAsBefore(t *testing.T) {
	win, tb := pendingWindow(t)
	win.publishControl()
	win.writeInput(tb, []byte("ls"))
	if err := win.control.Submit("t1", []byte("x")); err != nil {
		t.Fatal(err)
	}
}

func TestWaitingMessagesAreBoundedAndOrdered(t *testing.T) {
	win, tb, p := typingWindow(t)
	win.writeInput(tb, []byte("draft"))
	for i := range controlWaitingLimit {
		if err := win.control.Submit("t1", []byte("M"+string(rune('a'+i)))); err != ctl.ErrWaiting {
			t.Fatal(i, err)
		}
	}
	if err := win.control.Submit("t1", []byte("over")); err == nil || err == ctl.ErrWaiting {
		t.Fatal("no limit", err)
	}
	win.writeInput(tb, []byte{'\r'})
	got := sentSoon(t, p, "M"+string(rune('a'+controlWaitingLimit-1)))
	at := -1
	for i := range controlWaitingLimit {
		next := strings.Index(got, "M"+string(rune('a'+i)))
		if next <= at {
			t.Fatalf("order: %q", got)
		}
		at = next
	}
}

// A waiting message must not answer an approval prompt with its Enter.
func TestWaitingMessageStaysOutOfApprovals(t *testing.T) {
	win, tb, p := typingWindow(t)
	win.writeInput(tb, []byte("go"))
	if err := win.control.Submit("t1", []byte("PEER")); err != ctl.ErrWaiting {
		t.Fatal(err)
	}
	win.writeInput(tb, []byte{'\r'})
	win.noteAgent(notify.Msg{Kind: notify.KindNeeds, Agent: "claude"}, tb.ID, 0)
	time.Sleep(5 * controlDraftSettle)
	if got := p.sent(); strings.Contains(got, "PEER") {
		t.Fatalf("typed into the approval prompt: %q", got)
	}
	win.writeInput(tb, []byte("1"))
	win.noteAgent(notify.Msg{Kind: notify.KindDone, Agent: "claude"}, tb.ID, 0)
	sentSoon(t, p, "PEER")
}
