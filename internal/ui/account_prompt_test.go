package ui

import (
	"testing"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/accounts"
	ctl "github.com/beefysalad/kaze-terminal/internal/control"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// A sourced script that asks something leaves the shell itself in front. The shell
// marks its prompts, and none came since the last Enter: this is not one.
func TestSwitchTypesNothingIntoAWaitingScript(t *testing.T) {
	for name, enter := range map[string]func(f *acctFixture){
		"owner": func(f *acctFixture) { f.writeInput(f.mgr.Active(), []byte("\r")) },
		"another tab": func(f *acctFixture) {
			ctl.Handle(&f.control, ctl.Request{Op: "keys", Tab: "t1", Args: []string{"enter"}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := accountsWindow(t)
			tb, p := f.open()
			f.prompt(tb, p)
			enter(f)
			f.pickAccount(f.work)
			waitSent(t, p, "\r")
			f.wantNotice("Only new tabs changed")
			f.prompt(tb, p)
			f.pickAccount(f.work)
			waitSent(t, p, "\rexport CLAUDE_CONFIG_DIR='"+f.accts.store.Dir(f.work)+"'\r")
		})
	}
}

// The same when that script ran Claude and goes on once it quit.
func TestSwitchTypesNothingIntoAScriptThatRanClaude(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.open()
	f.prompt(tb, p)
	f.writeInput(tb, []byte("\r"))
	f.front[tb.ID] = frontClaude
	f.hook(tb, "session", "default")
	f.now = f.now.Add(time.Minute)
	f.pickAccount(f.work)
	f.front[tb.ID] = frontShell
	for range 2 * switchQuitFor / time.Second {
		f.tick(time.Second)
	}
	waitSent(t, p, "\r\x03\x03")
	f.wantNotice("claude --resume")
}

// Many shells mark no prompt at all. They must not be refused.
func TestSwitchAtAPromptThatIsNeverMarked(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.open()
	f.writeInput(tb, []byte("\r"))
	f.pickAccount(f.work)
	sentSoon(t, p, "'\r")
	f.wantAccount(tb, f.work)
}

// Marks from ssh or a nested shell say nothing about the tab's own shell.
func TestPromptMarksFromElsewhereAreNotTheShells(t *testing.T) {
	remote := func(f *acctFixture) (*tabs.Tab, *recPTY) {
		tb, p := f.open()
		f.writeInput(tb, []byte("\r")) // ssh host
		f.foreign.Store(true)
		f.prompt(tb, p)
		f.foreign.Store(false) // Ctrl+D: back at a prompt without a mark
		f.writeInput(tb, []byte("\r"))
		return tb, p
	}
	t.Run("at a prompt", func(t *testing.T) {
		f := accountsWindow(t)
		tb, p := remote(f)
		f.pickAccount(f.work)
		sentSoon(t, p, "'\r")
		f.wantAccount(tb, f.work)
	})
	t.Run("in Claude", func(t *testing.T) {
		f := accountsWindow(t)
		tb, p := remote(f)
		f.front[tb.ID] = frontClaude
		f.hook(tb, notify.KindSession, accounts.DefaultDir)
		f.now = f.now.Add(time.Minute)
		f.pickAccount(f.work)
		sentSoon(t, p, "\x03\x03")
		f.front[tb.ID] = frontShell
		for range 3 {
			f.tick(time.Second)
		}
		sentSoon(t, p, "--resume '"+chatID+"'\r")
		f.wantAccount(tb, f.work)
	})
}

// A script can also be started by a line that Kaze typed, by a paste with a line
// break in it, or by a key held back while a message went in.
func TestSwitchTypesNothingIntoAScriptHoweverItStarted(t *testing.T) {
	for name, start := range map[string]func(f *acctFixture, tb *tabs.Tab){
		"a line of Kaze's": func(f *acctFixture, tb *tabs.Tab) {
			f.launchLine(tb, "x", "source ./ask.sh")
			f.launchTick(f.now)
			f.launchTick(f.now)
		},
		"a paste": func(f *acctFixture, tb *tabs.Tab) { f.writeInput(tb, []byte("source ./ask.sh\r")) },
		"a held key": func(f *acctFixture, tb *tabs.Tab) {
			target, err := f.control.session(workerID(tb.ID))
			if err != nil {
				t.Fatal(err)
			}
			target.owner.begin(false)
			f.writeInput(tb, []byte("source ./ask.sh"))
			f.writeInput(tb, []byte("\r"))
			target.owner.finish(target.session, ownerMessage{}, false, false, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := accountsWindow(t)
			tb, p := f.open()
			f.prompt(tb, p)
			start(f, tb)
			sentSoon(t, p, "ask.sh\r")
			f.now = f.now.Add(time.Minute)
			f.pickAccount(f.work)
			waitSent(t, p, "source ./ask.sh\r")
			f.wantNotice("waiting for an answer")
		})
	}
}
