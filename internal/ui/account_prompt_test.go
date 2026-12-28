package ui

import (
	"testing"
	"time"

	ctl "github.com/beefysalad/kaze-terminal/internal/control"
)

// A sourced script that asks something leaves the shell itself in front. The shell
// marks its prompts, and none came since the last Enter: this is not one.
func TestSwitchTypesNothingIntoAWaitingScript(t *testing.T) {
	for name, enter := range map[string]func(f *acctFixture){
		"owner":       func(f *acctFixture) { f.writeInput(f.mgr.Active(), []byte("\r")) },
		"another tab": func(f *acctFixture) { ctl.Handle(&f.control, ctl.Request{Op: "keys", Tab: "t1", Args: []string{"enter"}}) },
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
