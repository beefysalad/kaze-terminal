package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/accounts"
	ctl "github.com/beefysalad/kaze-terminal/internal/control"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/sessionstate"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// reopen moves an idle Claude to Work up to the typed resume line. That Claude is
// in front and may be asking about the account; its hook has not arrived.
func (f *acctFixture) reopen() (*tabs.Tab, *recPTY) {
	f.t.Helper()
	tb, p := f.claude()
	f.pickAccount(f.work)
	f.prompt(tb, p)
	f.leaveAgents(f.mgr.Tabs())
	f.tick(100 * time.Millisecond)
	sentSoon(f.t, p, "--resume '"+chatID+"'\r")
	f.front[tb.ID] = frontClaude
	f.publishControl()
	return tb, p
}

// refused says whether a message from another tab is held back as mid-switch.
func (f *acctFixture) refused() bool {
	f.t.Helper()
	got := ctl.Handle(&f.control, ctl.Request{Op: "send", Tab: "t1", Text: "PEER"})
	return !got.OK && got.Error != nil && got.Error.Code == ctl.CodeBusy
}

func TestMessagesWaitUntilTheReopenedClaudeReports(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.reopen()
	was := p.sent()
	for range 5 {
		f.tick(10 * time.Second) // the owner reads the question
		if !f.refused() {
			t.Fatal("a message went into a Claude that may be asking about the account")
		}
		if err := ctl.Handle(&f.control, ctl.Request{Op: "keys", Tab: "t1", Args: []string{"enter"}}); err.OK {
			t.Fatal("a key went in")
		}
	}
	f.writeInput(tb, []byte("\x1b[B")) // the owner answers: no draft for a message to wait behind
	f.detected = map[tabs.TabID]detection{tb.ID: {agent: "claude"}}
	f.publishControl()
	if !f.refused() || f.control.snapshot.Load().sessions["t1"].owner.count.Load() != 0 {
		t.Fatal("a message was queued")
	}
	was += "\x1b[B"
	waitSent(t, p, was)
	f.compacts(int(tb.ID), notify.SourceCompact) // not a start
	if !f.refused() {
		t.Fatal("a compaction ended the wait")
	}
	if p.sent() != was {
		t.Fatalf("typed %q", p.sent()[len(was):])
	}
	f.hook(tb, notify.KindSession, f.accts.store.Dir(f.work))
	if f.refused() {
		t.Fatal("still refused after Claude reported in")
	}
}

// The hook may never come: hooks off, or a question nobody answers.
func TestTheWaitForTheReopenedClaudeEnds(t *testing.T) {
	f := accountsWindow(t)
	f.reopen()
	at, ok := f.tick(time.Second)
	if !ok || at.Sub(f.now) > switchReopenFor {
		t.Fatalf("no wake: %v %v", at, ok)
	}
	f.tick(switchReopenFor)
	if f.refused() || len(f.accts.reopening) != 0 {
		t.Fatal("still refused after the time limit")
	}
}

// Claude did not start, or the owner left at the question.
func TestTheWaitEndsWhenTheShellIsBack(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.reopen()
	f.tick(5 * time.Second)
	f.prompt(tb, p)
	f.tick(time.Second)
	if f.refused() || len(f.accts.reopening) != 0 {
		t.Fatal("still refused at a shell prompt")
	}

	f = accountsWindow(t) // a shell that marks no prompt
	tb, _ = f.reopen()
	f.front[tb.ID] = frontShell
	f.tick(time.Second)
	if !f.refused() {
		t.Fatal("Claude had no time to start")
	}
	f.tick(switchQuitFor)
	if f.refused() {
		t.Fatal("still refused at a shell")
	}
}

func TestNoNewSwitchWhileClaudeReopens(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.reopen()
	was := p.sent()
	for _, front := range []tabFront{frontClaude, frontShell} { // it takes a moment to start
		f.front[tb.ID] = front
		f.pickAccount(accounts.Main)
		f.tick(time.Millisecond)
		if p.sent() != was || len(f.accts.switches) != 0 {
			t.Fatalf("typed %q into it", p.sent()[len(was):])
		}
		f.wantNotice("still opening")
	}
}

func TestAClosedTabLeavesNoWait(t *testing.T) {
	f := accountsWindow(t)
	tb, _ := f.reopen()
	f.mgr.Close(tb.ID)
	f.tick(time.Second)
	if len(f.accts.reopening) != 0 {
		t.Fatal("still waiting for a closed tab")
	}
}

// Quitting Kaze at any moment of a switch must bring the chat back.
func TestTheChatStaysRestorableDuringASwitch(t *testing.T) {
	f := accountsWindow(t)
	f.restorePath = filepath.Join(f.home, "cfg", "sessions.json")
	f.initRestore()
	defer f.closeRestore()
	f.trackRestore()
	saved := func(when, account string) {
		t.Helper()
		f.captureRestore()
		f.restore.Flush()
		got, err := sessionstate.Load(f.restorePath)
		if err != nil || len(got.Entries) != 1 || got.Entries[0].Session != chatID || got.Entries[0].Account != account {
			t.Fatalf("%s: %+v %v", when, got, err)
		}
	}
	// The process check sees what is in front, and output each time it looks.
	pg, out := 0, uint64(0)
	f.probe = agentProbe{
		fg:  func(tb *tabs.Tab) int { pg++; return pg },
		out: func(*tabs.Tab) uint64 { out++; return out },
		name: func(int) string {
			if f.front[f.mgr.Active().ID] == frontClaude {
				return "claude"
			}
			return ""
		},
	}
	look := func() { f.now = f.now.Add(detectEvery); f.detectAgents(f.now) }

	tb, p := f.claude()
	look()
	saved("before", "")
	f.pickAccount(f.work)
	f.prompt(tb, p)
	look()
	saved("the shell is in front", "")
	f.tick(100 * time.Millisecond)
	sentSoon(t, p, "--resume '"+chatID+"'\r")
	f.prompt(tb, p) // the second mark of the same prompt, and Claude is not up yet
	look()
	saved("the line is typed", f.work)
	f.front[tb.ID] = frontClaude
	look()
	f.tick(time.Second)
	saved("Claude asks", f.work)
	f.hook(tb, notify.KindSession, f.accts.store.Dir(f.work))
	look()
	saved("reopened", f.work)
	f.prompt(tb, p)
	look()
	f.captureRestore()
	f.restore.Flush()
	if got, _ := sessionstate.Load(f.restorePath); len(got.Entries) != 1 || got.Entries[0].Session != "" {
		t.Fatalf("a chat the owner left is still saved: %+v", got)
	}
}

// Claude's question about the account takes a number key, without Enter. That is no
// unsent text; what the owner types into the prompt box is.
func TestAnsweringTheAccountQuestionLeavesNoDraft(t *testing.T) {
	for typed, draft := range map[string]bool{"1": false, "\x1b[A2": false, "1fix it": true, "2 bugs": true, "hello": true} {
		for _, late := range []bool{false, true} { // answered after Kaze stopped waiting
			f := accountsWindow(t)
			tb, _ := f.reopen()
			if late {
				f.tick(switchReopenFor)
			}
			if rest, ok := strings.CutPrefix(typed, "\x1b[A"); ok {
				f.writeInput(tb, []byte("\x1b[A"))
				f.writeInput(tb, []byte(rest))
			} else {
				for _, r := range typed {
					f.writeInput(tb, []byte(string(r)))
				}
			}
			f.hook(tb, notify.KindSession, f.accts.store.Dir(f.work))
			if f.draftIn(tb) != draft {
				t.Errorf("late %v: %q counts as unsent text: %v", late, typed, !draft)
			}
		}
	}
	f := accountsWindow(t) // the question is over: a number is text again
	tb, _ := f.reopen()
	f.hook(tb, notify.KindSession, f.accts.store.Dir(f.work))
	f.writeInput(tb, []byte("1"))
	if !f.draftIn(tb) {
		t.Error("lost track of text in the prompt box")
	}
}
