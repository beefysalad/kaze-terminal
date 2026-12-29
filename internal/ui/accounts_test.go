package ui

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/accounts"
	ctl "github.com/beefysalad/kaze-terminal/internal/control"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/ptyx"
	"github.com/beefysalad/kaze-terminal/internal/sessionstate"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

const chatID = "01234567-89ab-cdef-0123-456789abcdef"

// acctFixture is a window with two Claude accounts, Personal and Work, in a
// temporary home. Every shell is a fake; front says what runs in each tab.
type acctFixture struct {
	*window
	t     *testing.T
	st    *recStarter
	envs  [][]string
	front map[tabs.TabID]tabFront
	now   time.Time
	work  string
	chat  string // the chat's file
	// frames counts the frames the tabs asked for.
	frames atomic.Int64
	// foreign says that a program in front, such as ssh, prints the prompt marks.
	foreign atomic.Bool
}

// shellPTY is a pty that can tell whether its own shell is in front.
type shellPTY struct {
	ptyx.Session
	foreign *atomic.Bool
}

func (p shellPTY) RootPID() int { return 1 << 30 }
func (p shellPTY) Foreground() int {
	if p.foreign.Load() {
		return 1<<30 + 1
	}
	return 1 << 30
}

func accountsWindow(t *testing.T) *acctFixture {
	t.Helper()
	if !accountsSupported {
		t.Skip("accounts are off on this system")
	}
	win, st := sideWindow(t, true)
	f := &acctFixture{window: win, t: t, st: st, front: map[tabs.TabID]tabFront{}, now: time.Now()}
	win.home = t.TempDir()
	win.cfgPath = filepath.Join(win.home, "cfg", "config.toml")
	win.opt.Shell = []string{"/bin/zsh"}
	win.initAccounts()
	if err := win.accts.store.Rename(accounts.Main, "Personal"); err != nil {
		t.Fatal(err)
	}
	f.work = f.add("Work")
	win.accts.front = func(t *tabs.Tab) tabFront {
		if v, ok := f.front[t.ID]; ok {
			return v
		}
		return frontShell
	}
	win.probe = agentProbe{fg: func(*tabs.Tab) int { return 0 }, out: func(*tabs.Tab) uint64 { return 0 }, name: func(int) string { return "" }}
	win.wsr.now = func() time.Time { return f.now }
	win.mgr.CloseAll()
	win.mgr = tabs.NewManagerWithArgv(func(_, env []string, dir string) (ptyx.Session, error) {
		f.envs = append(f.envs, env)
		p, err := st.start(env, dir)
		return shellPTY{p, &f.foreign}, err
	}, 80, 24, func() { f.frames.Add(1) })
	win.mgr.SetEnv(win.accountEnv)
	win.liveMgr.Store(win.mgr)
	t.Cleanup(win.mgr.CloseAll)
	f.chat = filepath.Join(win.home, ".claude", "projects", "p", chatID+".jsonl")
	os.MkdirAll(filepath.Dir(f.chat), 0o700)
	if err := os.WriteFile(f.chat, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *acctFixture) add(name string) string {
	f.t.Helper()
	a, err := f.accts.store.Add(name)
	if err != nil {
		f.t.Fatal(err)
	}
	return a.ID
}

func (f *acctFixture) open() (*tabs.Tab, *recPTY) {
	f.t.Helper()
	tb := openIn(f.t, f.window, "")
	f.publishControl()
	return tb, ptyOf(f.st, len(f.st.ptys)-1)
}

// hook delivers one hook message from the Claude in tb, on the account in dir.
func (f *acctFixture) hook(tb *tabs.Tab, kind notify.Kind, dir string) {
	f.t.Helper()
	f.onNotify(notify.Msg{Tab: int(tb.ID), Kind: kind, Session: chatID, Transcript: f.chat, ConfigDir: dir})
	f.drainAlerts(f.now)
	f.publishControl()
}

// claude is a tab whose Claude has been idle for a while.
func (f *acctFixture) claude() (*tabs.Tab, *recPTY) {
	f.t.Helper()
	tb, p := f.open()
	f.front[tb.ID] = frontClaude
	f.hook(tb, notify.KindSession, accounts.DefaultDir)
	f.now = f.now.Add(time.Minute)
	return tb, p
}

func (f *acctFixture) tick(d time.Duration) (time.Time, bool) {
	f.now = f.now.Add(d)
	return f.switchTick(f.now)
}

// prompt is the shell in tb showing its prompt, with Claude gone.
func (f *acctFixture) prompt(tb *tabs.Tab, p *recPTY) {
	f.t.Helper()
	f.front[tb.ID] = frontShell
	was := shellSeq(tb)
	go p.w.Write([]byte("\x1b]133;A\x07"))
	for end := time.Now().Add(3 * time.Second); shellSeq(tb) == was; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			f.t.Fatal("the prompt mark never arrived")
		}
	}
}

func (f *acctFixture) print(tb *tabs.Tab, p *recPTY, s string) {
	f.t.Helper()
	was := tb.Session.OutputSeq()
	go p.w.Write([]byte(s))
	for end := time.Now().Add(3 * time.Second); tb.Session.OutputSeq() == was; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			f.t.Fatal("output never arrived")
		}
	}
}

func (f *acctFixture) configDir(i int) string {
	dir := ""
	for _, e := range f.envs[i] {
		if v, ok := strings.CutPrefix(e, accounts.EnvVar+"="); ok {
			dir = v
		}
	}
	return dir
}

func (f *acctFixture) wantNotice(part string) {
	f.t.Helper()
	if !strings.Contains(f.notice, part) {
		f.t.Fatalf("notice %q, want it to say %q", f.notice, part)
	}
}

func (f *acctFixture) wantAccount(tb *tabs.Tab, id string) {
	f.t.Helper()
	if got := f.accts.of(tb); got != id {
		f.t.Fatalf("the tab is on %q, want %q", got, id)
	}
}

func TestSwitchIdleClaudeReopensTheChat(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.pickAccount(f.work)
	waitSent(t, p, "\x03\x03")
	if got := ctl.Handle(&f.control, ctl.Request{Op: "send", Tab: "t1", Text: "PEER"}); got.OK {
		t.Fatalf("a message went into a closing tab: %+v", got)
	}
	f.tick(time.Second)
	waitSent(t, p, "\x03\x03") // Claude is still there: nothing is typed
	f.prompt(tb, p)
	f.tick(100 * time.Millisecond)
	line := "export CLAUDE_CONFIG_DIR='" + f.accts.store.Dir(f.work) + "'; claude --resume '" + chatID + "'\r"
	waitSent(t, p, "\x03\x03"+line)
	f.wantAccount(tb, f.work)
	if len(f.accts.switches) != 0 {
		t.Fatal("still switching")
	}

	// And back.
	f.leaveAgents(f.mgr.Tabs())
	f.front[tb.ID] = frontClaude
	f.hook(tb, notify.KindSession, f.accts.store.Dir(f.work))
	f.now = f.now.Add(time.Minute)
	f.pickAccount(accounts.Main)
	f.prompt(tb, p)
	f.tick(100 * time.Millisecond)
	waitSent(t, p, "\x03\x03"+line+"\x03\x03unset CLAUDE_CONFIG_DIR; claude --resume '"+chatID+"'\r")
	f.wantAccount(tb, accounts.Main)
}

func TestSwitchWaitsForTheReply(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
	f.pickAccount(f.work)
	for range 5 { // Claude's timer keeps moving
		f.print(tb, p, ".")
		f.tick(switchQuiet - time.Second)
	}
	if p.sent() != "" {
		t.Fatalf("interrupted a reply with %q", p.sent())
	}
	f.wantNotice("when Claude is done")
	f.wantAccount(tb, accounts.Main)
	f.hook(tb, notify.KindNeeds, accounts.DefaultDir)
	f.tick(time.Hour)
	if p.sent() != "" {
		t.Fatalf("answered an approval with %q", p.sent())
	}
	f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
	f.hook(tb, notify.KindDone, accounts.DefaultDir)
	if at, ok := f.tick(0); !ok || !at.After(f.now) || p.sent() != "" {
		t.Fatalf("no pause after the reply: %v %v %q", at, ok, p.sent())
	}
	f.tick(time.Second)
	waitSent(t, p, "\x03\x03")
}

// Without the Interrupt and StopFailure hooks nothing says that the owner
// interrupted a reply, or that a limit ended it.
func TestSwitchAfterAnInterruptedReply(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
	f.pickAccount(f.work)
	if at, ok := f.tick(time.Second); !ok || at.Sub(f.now) > switchQuiet {
		t.Fatalf("no wake: %v %v", at, ok)
	}
	f.tick(switchQuiet)
	waitSent(t, p, "\x03\x03")
}

func TestPickingTheOldAccountCancelsAWait(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
	f.pickAccount(f.work)
	f.pickAccount(accounts.Main)
	f.wantNotice("cancelled")
	f.hook(tb, notify.KindDone, accounts.DefaultDir)
	f.tick(time.Hour)
	if p.sent() != "" || f.accts.store.Picked() != accounts.Main {
		t.Fatalf("%q %q", p.sent(), f.accts.store.Picked())
	}
}

func TestUnsentTextStopsASwitch(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.writeInput(tb, []byte("half a thought"))
	f.pickAccount(f.work)
	f.tick(time.Hour)
	waitSent(t, p, "half a thought")
	f.wantNotice("unsent text")
	if f.accts.store.Picked() != accounts.Main || len(f.accts.switches) != 0 {
		t.Fatal("something changed")
	}
}

// Text typed while the switch waits for the reply holds it back.
func TestTextTypedDuringTheWaitHoldsTheSwitch(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
	f.pickAccount(f.work)
	f.writeInput(tb, []byte("next"))
	f.hook(tb, notify.KindDone, accounts.DefaultDir)
	f.tick(time.Hour)
	waitSent(t, p, "next")
	f.writeInput(tb, []byte{3})
	f.tick(time.Second)
	waitSent(t, p, "next\x03\x03\x03")
}

func TestSwitchAtAShellPrompt(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.open()
	f.pickAccount(f.work)
	want := "export CLAUDE_CONFIG_DIR='" + f.accts.store.Dir(f.work) + "'\r"
	waitSent(t, p, want)
	f.wantAccount(tb, f.work)
	f.pickAccount(accounts.Main)
	waitSent(t, p, want+"unset CLAUDE_CONFIG_DIR\r")
}

func TestOtherProgramsAreLeftAlone(t *testing.T) {
	for name, set := range map[string]func(f *acctFixture, tb *tabs.Tab){
		"codex": func(f *acctFixture, tb *tabs.Tab) {
			f.front[tb.ID] = frontOther
			f.noteAgent(notify.Msg{Kind: notify.KindSession, Agent: "codex", Session: chatID}, tb.ID, 0)
		},
		"vim":                   func(f *acctFixture, tb *tabs.Tab) { f.front[tb.ID] = frontOther },
		"unknown":               func(f *acctFixture, tb *tabs.Tab) { f.front[tb.ID] = frontUnknown },
		"claude without a hook": func(f *acctFixture, tb *tabs.Tab) { f.front[tb.ID] = frontClaude },
		"fish":                  func(f *acctFixture, tb *tabs.Tab) { f.opt.Shell = []string{"/usr/bin/fish"} },
		"worker":                func(f *acctFixture, tb *tabs.Tab) { tb.Role = "worker" },
		"a folder of the owner's": func(f *acctFixture, tb *tabs.Tab) {
			f.front[tb.ID] = frontClaude
			f.hook(tb, notify.KindSession, "/somewhere/else")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := accountsWindow(t)
			tb, p := f.open()
			set(f, tb)
			f.now = f.now.Add(time.Minute)
			f.pickAccount(f.work)
			f.tick(time.Minute)
			time.Sleep(10 * time.Millisecond)
			if p.sent() != "" {
				t.Fatalf("typed %q", p.sent())
			}
			f.wantNotice("Only new tabs changed")
			f.open()
			if got := f.configDir(1); got != f.accts.store.Dir(f.work) {
				t.Fatalf("the next tab got %q", got)
			}
		})
	}
}

func TestSwitchGivesUpWhenClaudeStays(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.pickAccount(f.work)
	f.tick(switchQuitFor + time.Second)
	waitSent(t, p, "\x03\x03")
	f.wantNotice("did not close")
	f.wantAccount(tb, accounts.Main)
	if len(f.accts.switches) != 0 || f.control.snapshot.Load().sessions["t1"].switching.Load() {
		t.Fatal("still switching")
	}
}

func TestSwitchGivesUpWhenThePromptStaysAway(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.pickAccount(f.work)
	f.front[tb.ID] = frontOther
	f.tick(switchQuitFor + time.Second)
	waitSent(t, p, "\x03\x03")
	f.wantNotice("claude --resume")
}

func TestTypingStopsAClosingSwitch(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.pickAccount(f.work)
	f.writeInput(tb, []byte("\x1b[<0;3;3M")) // the mouse is not typing
	if len(f.accts.switches) != 1 {
		t.Fatal("the mouse stopped it")
	}
	f.writeInput(tb, []byte("ls"))
	f.prompt(tb, p)
	f.tick(time.Second)
	waitSent(t, p, "\x03\x03\x1b[<0;3;3Mls")
	f.wantNotice("You typed")
}

// Some shells mark no prompt: the shell in front for a moment is the sign.
func TestSwitchWithAShellThatMarksNoPrompt(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.pickAccount(f.work)
	f.front[tb.ID] = frontShell
	f.tick(100 * time.Millisecond)
	waitSent(t, p, "\x03\x03")
	f.tick(time.Second)
	sentSoon(t, p, "--resume '"+chatID+"'\r")
}

func TestSwitchingAChatWithoutMessagesStartsANewOne(t *testing.T) {
	f := accountsWindow(t)
	os.Remove(f.chat)
	tb, p := f.claude()
	f.pickAccount(f.work)
	f.prompt(tb, p)
	f.tick(time.Second)
	if got := sentSoon(t, p, "; claude"); !strings.HasSuffix(got, "'; claude\r") {
		t.Fatalf("%q", got)
	}
}

func TestAccountLinePerShell(t *testing.T) {
	f := accountsWindow(t)
	f.accts.store.Root = "/a b/it's"
	for _, tc := range []struct{ shell, on, off string }{
		{"/bin/zsh", `export CLAUDE_CONFIG_DIR='/a b/it'\''s/ID'; claude --resume '` + chatID + "'", "unset CLAUDE_CONFIG_DIR; claude --resume '" + chatID + "'"},
		{"/bin/bash", `export CLAUDE_CONFIG_DIR='/a b/it'\''s/ID'; claude --resume '` + chatID + "'", "unset CLAUDE_CONFIG_DIR; claude --resume '" + chatID + "'"},
		{"/bin/sh", `export CLAUDE_CONFIG_DIR='/a b/it'\''s/ID'; claude --resume '` + chatID + "'", "unset CLAUDE_CONFIG_DIR; claude --resume '" + chatID + "'"},
		{"pwsh", `$env:CLAUDE_CONFIG_DIR = '/a b/it''s/ID'; claude --resume '` + chatID + "'", "Remove-Item Env:CLAUDE_CONFIG_DIR -ErrorAction SilentlyContinue; claude --resume '" + chatID + "'"},
	} {
		f.opt.Shell = []string{tc.shell}
		for id, want := range map[string]string{f.work: strings.Replace(tc.on, "ID", f.work, 1), accounts.Main: tc.off} {
			line, err := accountLine(kindOf(f), f.accts.store, id)
			if err == nil {
				line, err = f.reopenLine(line, agentState{session: chatID})
			}
			if err != nil || line != want {
				t.Errorf("%s: %q %v, want %q", tc.shell, line, err, want)
			}
		}
	}
}

func TestNewTabsUseThePickedAccountAlsoAfterARestart(t *testing.T) {
	f := accountsWindow(t)
	f.open()
	f.pickAccount(f.work)
	f.open()
	if f.configDir(0) != "" || f.configDir(1) != f.accts.store.Dir(f.work) {
		t.Fatalf("%q %q", f.configDir(0), f.configDir(1))
	}
	f.initAccounts()
	f.open()
	if f.configDir(2) != f.accts.store.Dir(f.work) {
		t.Fatal("forgotten after a restart")
	}
}

func TestAWorkerUsesItsParentsAccount(t *testing.T) {
	f := accountsWindow(t)
	parent, _ := f.claude()
	f.hook(parent, notify.KindSession, f.accts.store.Dir(f.work)) // started by hand on Work
	if _, err := f.mgr.NewOpts(tabs.StartOpts{Parent: parent.ID, Role: "worker", Argv: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	if got := f.configDir(1); got != f.accts.store.Dir(f.work) {
		t.Fatalf("%q", got)
	}
}

func TestTheLabelFollowsTheRunningClaude(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.hook(tb, notify.KindSession, f.accts.store.Dir(f.work))
	f.wantAccount(tb, f.work)
	f.hook(tb, notify.KindSession, "/elsewhere")
	f.wantAccount(tb, accounts.Other)
	f.prompt(tb, p)
	f.wantAccount(tb, accounts.Main) // the shell itself never changed
}

func TestUsageIsKeptPerAccount(t *testing.T) {
	f := accountsWindow(t)
	a, _ := f.claude()
	b, _ := f.claude()
	send := func(tb *tabs.Tab, dir string, pct float64) {
		f.onNotify(notify.Msg{Tab: int(tb.ID), Kind: notify.KindUsage, ConfigDir: dir, Usage: &notify.Usage{FiveHour: &notify.Window{Pct: pct, Resets: 1 << 40}}})
	}
	send(a, accounts.DefaultDir, 80)
	send(b, f.accts.store.Dir(f.work), 10)
	f.drainUsage()
	send(b, "/elsewhere", 99)
	f.drainUsage()
	for id, want := range map[string]float64{accounts.Main: 80, f.work: 10} {
		if u := f.accountUsage(id).FiveHour; u == nil || u.Pct != want {
			t.Errorf("%s: %+v, want %v", id, u, want)
		}
	}
	f.hook(b, notify.KindSession, f.accts.store.Dir(f.work))
	f.mgr.SetActive(b.ID)
	if d := f.statusModel(f.now).Usage; len(d) == 0 || d[0].Pct != 10 {
		t.Errorf("the bar shows %+v for the Work tab", d)
	}
}

func TestRestoredTabsReturnToTheirAccount(t *testing.T) {
	f := accountsWindow(t)
	f.restorePath = filepath.Join(f.home, "cfg", "sessions.json")
	save := sessionstate.Snapshot{Version: 1, Entries: []sessionstate.Entry{
		{Cwd: f.home, Agent: "claude", Session: chatID, Account: f.work},
		{Cwd: f.home},
		{Cwd: f.home, Account: "0123456789abcdef"},
	}}
	if err := sessionstate.Save(f.restorePath, save); err != nil {
		t.Fatal(err)
	}
	f.accts.store.Pick(f.work)
	f.initRestore()
	defer f.closeRestore()
	if !f.restoreStartup() {
		t.Fatal("nothing restored")
	}
	for i, want := range []string{f.accts.store.Dir(f.work), "", ""} {
		if got := f.configDir(i); got != want {
			t.Errorf("tab %d got %q, want %q", i+1, got, want)
		}
	}
	if w := strings.Join(f.opt.Warnings, "\n"); !strings.Contains(w, "account was removed") {
		t.Error(w)
	}
	f.trackRestore()
	f.restore.Flush()
	got, err := sessionstate.Load(f.restorePath)
	if err != nil || len(got.Entries) != 3 || got.Entries[0].Account != f.work || got.Entries[1].Account != "" {
		t.Fatalf("%+v %v", got, err)
	}
}

// The transcript is saved by its place in ~/.claude, so it outlives the account.
func TestSavedChatPathDoesNotNameTheAccount(t *testing.T) {
	f := accountsWindow(t)
	tb, _ := f.claude()
	f.onNotify(notify.Msg{Tab: int(tb.ID), Kind: notify.KindDone, Session: chatID, ConfigDir: f.accts.store.Dir(f.work),
		Transcript: filepath.Join(f.accts.store.Dir(f.work), "projects", "p", chatID+".jsonl")})
	f.drainAlerts(f.now)
	if got := f.agentOf(tb.ID).transcript; got != f.chat {
		t.Fatal(got)
	}
}

func TestOneAccountChangesNothing(t *testing.T) {
	t.Setenv(accounts.EnvVar, "/my/own")
	f := accountsWindow(t)
	if _, err := f.accts.store.Delete(f.work); err != nil {
		t.Fatal(err)
	}
	tb, p := f.claude()
	if f.configDir(0) != "/my/own" {
		t.Fatalf("the owner's own setting became %q", f.configDir(0))
	}
	f.notice = ""
	f.flipAccount()
	f.pickAccount(accounts.Main)
	if f.notice != "" || p.sent() != "" {
		t.Fatalf("%q %q", f.notice, p.sent())
	}
	f.onNotify(notify.Msg{Tab: int(tb.ID), Kind: notify.KindUsage, ConfigDir: "/my/own", Usage: &notify.Usage{Week: &notify.Window{Pct: 7}}})
	f.drainUsage()
	if f.acct.Week == nil {
		t.Fatal("usage from the owner's own folder is lost")
	}
}

func TestTheShortcutFlipsAndFlipsBack(t *testing.T) {
	f := accountsWindow(t)
	tb, _ := f.claude()
	f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
	f.flipAccount()
	if sw := f.accts.switches[tb.ID]; sw == nil || sw.to != f.work {
		t.Fatalf("%+v", sw)
	}
	f.flipAccount()
	if len(f.accts.switches) != 0 || f.accts.store.Picked() != accounts.Main {
		t.Fatal("the second press did not go back")
	}
	f.add("Third")
	f.flipAccount()
	if !f.accts.pop.open || len(f.accts.switches) != 0 {
		t.Fatal("with three accounts the shortcut opens the list")
	}
}

func kindOf(f *acctFixture) workspaces.ShellKind { return workspaces.KindOf(f.opt.Shell) }
