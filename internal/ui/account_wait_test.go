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

// A status line with a clock never stops printing.
func TestSwitchGivesUpOnATabThatNeverStopsPrinting(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.print(tb, p, ".")
	f.now = time.Now() // it printed just now
	f.pickAccount(f.work)
	for range switchNoise/time.Second + 2 {
		f.print(tb, p, ".")
		f.tick(time.Second)
	}
	if p.sent() != "" || len(f.accts.switches) != 0 {
		t.Fatalf("still waiting; sent %q", p.sent())
	}
	f.wantNotice("keeps printing")
	f.wantAccount(tb, accounts.Main)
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
