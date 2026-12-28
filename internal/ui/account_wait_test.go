package ui

import (
	"testing"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/accounts"
	"github.com/beefysalad/kaze-terminal/internal/notify"
)

// compacts delivers the session hook of a Claude that compacted its chat.
func (f *acctFixture) compacts(id int, source string) {
	f.t.Helper()
	f.onNotify(notify.Msg{Tab: id, Kind: notify.KindSession, Source: source, Session: chatID, Transcript: f.chat, ConfigDir: accounts.DefaultDir})
	f.drainAlerts(f.now)
	f.publishControl()
}

// Claude compacts during long replies, which is when a switch waits. An older kaze
// in the hook does not say that it was a compaction.
func TestCompactionMidReplyDoesNotLookIdle(t *testing.T) {
	for _, source := range []string{notify.SourceCompact, ""} {
		t.Run("source "+source, func(t *testing.T) {
			f := accountsWindow(t)
			tb, p := f.claude()
			f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
			f.pickAccount(f.work)
			f.compacts(int(tb.ID), source)
			for range 5 {
				f.print(tb, p, ".") // Claude is still working
				f.tick(time.Second)
			}
			if p.sent() != "" {
				t.Fatalf("interrupted a reply with %q", p.sent())
			}
			f.hook(tb, notify.KindDone, accounts.DefaultDir)
			f.tick(switchStill)
			waitSent(t, p, "\x03\x03")
		})
	}
}

func TestCompactionKeepsTheTurnAndItsCommand(t *testing.T) {
	f := accountsWindow(t)
	tb, _ := f.claude()
	f.onNotify(notify.Msg{Tab: int(tb.ID), Kind: notify.KindPrompt, Command: "/review", Args: "auth", Session: chatID})
	f.drainAlerts(f.now)
	was := f.agentOf(tb.ID)
	f.now = f.now.Add(time.Minute)
	f.compacts(int(tb.ID), notify.SourceCompact)
	if a := f.agentOf(tb.ID); !a.running || a.command != "/review" || a.arg != "auth" || !a.since.Equal(was.since) || !a.idled.IsZero() {
		t.Fatalf("%+v, was %+v", a, was)
	}
	// Idle before (a /compact the owner typed, which has no prompt hook): idle after.
	f.hook(tb, notify.KindDone, accounts.DefaultDir)
	f.compacts(int(tb.ID), notify.SourceCompact)
	if f.agentOf(tb.ID).running {
		t.Fatal("an idle Claude reads as working")
	}
}

// A Stop hook, a goal or a finished background command sends Claude on without a
// new prompt: only its output shows it.
func TestSwitchWaitsWhileAnIdleClaudePrints(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.print(tb, p, ".")
	f.now = time.Now() // it printed just now
	f.pickAccount(f.work)
	f.wantNotice("when Claude is done")
	for range 5 {
		f.print(tb, p, ".")
		if at, ok := f.tick(time.Second); !ok || at.Sub(f.now) > switchStill {
			t.Fatalf("no wake: %v %v", at, ok)
		}
	}
	if p.sent() != "" {
		t.Fatalf("interrupted a reply with %q", p.sent())
	}
	f.tick(switchStill)
	waitSent(t, p, "\x03\x03")
}

// A status line with a clock never stops printing. Kaze cannot tell that from work,
// so it says so once and never acts.
func TestSwitchSaysOnceThatTheTabKeepsPrinting(t *testing.T) {
	for name, running := range map[string]bool{"idle": false, "interrupted without the hooks": true} {
		t.Run(name, func(t *testing.T) {
			f := accountsWindow(t)
			tb, p := f.claude()
			if running {
				f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
			}
			f.print(tb, p, ".")
			f.now = time.Now() // it printed just now
			f.pickAccount(f.work)
			f.notice = ""
			said := 0
			for range 3 * switchNoise / time.Second {
				f.print(tb, p, ".")
				f.tick(time.Second)
				if f.notice != "" {
					f.wantNotice("keeps printing")
					f.notice = ""
					said++
				}
			}
			if said != 1 || p.sent() != "" || len(f.accts.switches) != 1 {
				t.Fatalf("said it %d times, sent %q, %d switches", said, p.sent(), len(f.accts.switches))
			}
			f.wantAccount(tb, accounts.Main)
			// What printed that long may be work: a short pause is not the end of it.
			f.tick(2 * switchStill)
			if p.sent() != "" {
				t.Fatalf("a short pause got %q", p.sent())
			}
			// The owner closes Claude, as the notice says.
			f.prompt(tb, p)
			f.tick(time.Second)
			sentSoon(t, p, "'\r")
			f.wantAccount(tb, f.work)
		})
	}
}

// Only time in which nothing but the output holds the switch back counts.
func TestTypingDoesNotCountAsPrinting(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.print(tb, p, ".")
	f.now = time.Now()
	f.pickAccount(f.work)
	f.print(tb, p, ".")
	f.tick(time.Second)
	f.notice = ""
	f.writeInput(tb, []byte("a long message"))
	f.tick(switchNoise + time.Second) // the owner composes
	f.writeInput(tb, []byte("\r"))    // the prompt hook is on its way
	f.print(tb, p, ".")
	f.tick(10 * time.Millisecond)
	if len(f.accts.switches) != 1 || f.notice != "" {
		t.Fatalf("%d switches, notice %q", len(f.accts.switches), f.notice)
	}
}

// Claude is gone a moment before the shell draws its prompt, and prompt hooks such
// as git are in front for a moment too.
func TestQuittingClaudeByHandLetsTheSwitchGoOn(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.open()
	f.prompt(tb, p)
	f.writeInput(tb, []byte("\r"))
	f.front[tb.ID] = frontClaude
	f.hook(tb, notify.KindSession, accounts.DefaultDir)
	f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
	f.now = f.now.Add(time.Minute)
	f.pickAccount(f.work)
	f.writeInput(tb, []byte("/exit"))
	f.writeInput(tb, []byte("\r"))
	for _, front := range []tabFront{frontShell, frontOther, frontShell} {
		f.front[tb.ID] = front
		if at, ok := f.tick(20 * time.Millisecond); !ok || at.Sub(f.now) > time.Second {
			t.Fatalf("no wake: %v %v", at, ok)
		}
	}
	waitSent(t, p, "\r/exit\r")
	f.prompt(tb, p)
	f.tick(20 * time.Millisecond)
	waitSent(t, p, "\r/exit\rexport CLAUDE_CONFIG_DIR='"+f.accts.store.Dir(f.work)+"'\r")
	f.wantAccount(tb, f.work)
}

// The wait for the prompt ends: the owner started something else.
func TestASwitchEndsWhenAnotherProgramTakesTheTab(t *testing.T) {
	for _, front := range []tabFront{frontShell, frontOther} {
		f := accountsWindow(t)
		tb, p := f.open()
		f.prompt(tb, p)
		f.writeInput(tb, []byte("\r"))
		f.front[tb.ID] = frontClaude
		f.hook(tb, notify.KindSession, accounts.DefaultDir)
		f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
		f.pickAccount(f.work)
		f.front[tb.ID] = front // the shell itself is in front of a sourced script
		for range 2 * switchQuitFor / time.Second {
			f.tick(time.Second)
		}
		waitSent(t, p, "\r")
		if len(f.accts.switches) != 0 {
			t.Fatalf("front %d: still waiting", front)
		}
		f.wantNotice("stays on Personal")
	}
}

// Without prompt marks the shell must be in front for a moment: with
// `claude; other` the next program is about to start.
func TestQuittingClaudeByHandWithoutPromptMarks(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
	f.pickAccount(f.work)
	f.front[tb.ID] = frontShell
	f.tick(20 * time.Millisecond)
	f.front[tb.ID] = frontOther
	f.tick(time.Second)
	f.front[tb.ID] = frontShell
	f.tick(20 * time.Millisecond)
	time.Sleep(10 * time.Millisecond)
	if p.sent() != "" {
		t.Fatalf("typed %q too early", p.sent())
	}
	f.tick(switchSettle)
	sentSoon(t, p, "'\r")
	f.wantAccount(tb, f.work)
}

// Cancelling must also stop the frames a busy background tab asks for.
func TestCancelledSwitchStopsWatchingTheTab(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
	f.pickAccount(f.work)
	f.open() // tb is in the background now
	drew := func() bool {
		was := f.frames.Load()
		f.print(tb, p, ".")
		for end := time.Now().Add(200 * time.Millisecond); time.Now().Before(end); time.Sleep(time.Millisecond) {
			if f.frames.Load() != was {
				return true
			}
		}
		return false
	}
	if !drew() {
		t.Fatal("a waiting switch does not watch its tab")
	}
	f.mgr.SetActive(tb.ID)
	f.pickAccount(accounts.Main)
	f.wantNotice("cancelled")
	f.open()
	if drew() {
		t.Fatal("still watched after the switch was cancelled")
	}
}

// With the Interrupt and StopFailure hooks there is no 20 second guess.
func TestSwitchGoesOnRightAfterAReportedInterrupt(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
	f.print(tb, p, ".")
	f.pickAccount(f.work)
	f.notice = ""
	f.hook(tb, notify.KindInterrupt, accounts.DefaultDir)
	if f.agentOf(tb.ID).running || len(f.alerts.toasts) != 0 {
		t.Fatalf("%+v, %d toasts", f.agentOf(tb.ID), len(f.alerts.toasts))
	}
	f.tick(switchStill)
	waitSent(t, p, "\x03\x03")
}
