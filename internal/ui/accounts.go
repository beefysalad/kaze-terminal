package ui

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/beefysalad/kaze-terminal/internal/accounts"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// accountsSupported is off on Windows: linking the shared parts needs Developer
// Mode or an administrator there.
var accountsSupported = runtime.GOOS != "windows"

// accountState is which Claude account each tab uses (KT-9).
type accountState struct {
	store *accounts.Store // nil while the feature is off

	mu    sync.Mutex                 // guards shell and live: hooks and session saving run off the UI goroutine
	shell map[tabs.TabID]string      // what the tab's shell starts Claude on
	live  map[tabs.TabID]liveAccount // what a running Claude said it uses

	// UI goroutine only from here.
	usage     map[string]*notify.Usage // plan limits of the added accounts; window.acct has the main one's
	switches  map[tabs.TabID]*accountSwitch
	reopening map[tabs.TabID]*reopening
	front     func(*tabs.Tab) tabFront // what is in front of a tab's pty; tests replace it
	warned    map[string]bool          // link problems the owner was told about
	pop       accountPopover
	page      accountsPage
}

type liveAccount struct {
	id      string
	shellAt uint64 // shellSeq when it was reported: a later prompt means that Claude quit
}

// several says whether there is more than one account, so whether any of this shows.
func (a *accountState) several() bool { return a.store.Several() }

// initAccounts runs before the first tab.
func (win *window) initAccounts() {
	if !accountsSupported || win.cfgPath == "" || win.home == "" || win.bench != nil {
		return
	}
	home := win.home
	if win.isolated() {
		home = filepath.Dir(win.cfgPath)
	}
	win.accts.store = accounts.New(filepath.Dir(win.cfgPath), home)
	win.accts.store.Isolated = win.isolated()
	if err := win.accts.store.Load(); err != nil {
		win.opt.Warnings = append(win.opt.Warnings, "Claude accounts are unavailable: "+err.Error())
	}
}

// of is the account t's Claude uses, or would use if it started now.
func (a *accountState) of(t *tabs.Tab) string {
	if t == nil || !a.several() {
		return accounts.Main
	}
	seq := shellSeq(t)
	a.mu.Lock()
	defer a.mu.Unlock()
	if l, ok := a.live[t.ID]; ok && seq <= l.shellAt {
		return l.id
	}
	if id := a.shell[t.ID]; id != "" && a.store.Has(id) {
		return id
	}
	return accounts.Main
}

// report keeps the folder a hook or the status line said Claude uses.
func (a *accountState) report(tab tabs.TabID, dir string, seq uint64) {
	if !a.several() {
		return
	}
	id := a.store.ByDir(dir)
	if id == accounts.Unknown {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.live == nil {
		a.live = map[tabs.TabID]liveAccount{}
	}
	a.live[tab] = liveAccount{id, seq}
}

// setShell records the account of tab's shell, and that no Claude runs there.
func (a *accountState) setShell(tab tabs.TabID, id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.shell == nil {
		a.shell = map[tabs.TabID]string{}
	}
	a.shell[tab] = id
	delete(a.live, tab)
}

// transcript is a chat's path by its one place in ~/.claude.
func (a *accountState) transcript(path string) string {
	if !a.several() {
		return path
	}
	return a.store.Transcript(path)
}

// prune forgets closed tabs.
func (a *accountState) prune(list []*tabs.Tab) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for id := range a.shell {
		if !tabIn(list, id) {
			delete(a.shell, id)
			delete(a.live, id)
		}
	}
	for id := range a.live {
		if !tabIn(list, id) {
			delete(a.live, id)
		}
	}
	for id := range a.switches {
		if !tabIn(list, id) {
			delete(a.switches, id)
		}
	}
}

// accountEnv gives a new tab its account: the one it names, its parent's, or the
// one picked last. It runs on the UI goroutine, as every new tab does.
func (win *window) accountEnv(tab tabs.TabID, o tabs.StartOpts, env []string) []string {
	env = win.profiles.env(tab, o, win.profileEnv(env))
	st := win.accts.store
	if st == nil {
		return env
	}
	id := o.Account
	if id == "" && o.Parent != 0 {
		id = win.accts.of(win.mgr.Lookup(o.Parent))
	} else if id == "" {
		id = st.Picked()
	}
	if !st.Has(id) {
		id = accounts.Main
	}
	win.readyAccount(id)
	win.accts.setShell(tab, id)
	return st.Env(env, id)
}

// readyAccount brings an added account's links and copied settings up to date
// before a Claude starts on it.
func (win *window) readyAccount(id string) {
	st := win.accts.store
	if id == accounts.Main || !st.Has(id) {
		return
	}
	if bad := st.Check(id); len(bad) > 0 {
		win.accountWarn(st.Name(id) + " does not share " + strings.Join(bad, ", ") + " with " + st.Name(accounts.Main) + ". Kaze left it as it is.")
	}
	if win.claudeOn(id) {
		return // that Claude rewrites the same file
	}
	if err := st.Sync(id); err != nil {
		win.accountWarn("Could not copy MCP servers and trusted folders to " + st.Name(id) + ": " + err.Error())
	}
}

// accountWarn says a problem once per run of Kaze.
func (win *window) accountWarn(msg string) {
	if win.accts.warned[msg] {
		return
	}
	if win.accts.warned == nil {
		win.accts.warned = map[string]bool{}
	}
	win.accts.warned[msg] = true
	win.note(msg)
}

// claudeOn says whether a Claude runs on account id in any tab.
func (win *window) claudeOn(id string) bool {
	if win.mgr == nil {
		return false
	}
	return slices.ContainsFunc(win.mgr.Tabs(), func(t *tabs.Tab) bool {
		if t.Exited || win.accts.of(t) != id {
			return false
		}
		w := win.workers[t.ID]
		return win.rowAgent(t.ID).agentName() == "claude" || w != nil && w.agent == "claude"
	})
}

// shownAccount is the account the status bar is about: the tab's, or with no tab
// the one the next will use.
func (win *window) shownAccount(t *tabs.Tab) string {
	if t == nil && win.accts.several() {
		return win.accts.store.Picked()
	}
	return win.accts.of(t)
}

// usageFor is where account id's plan limits are kept; nil for a folder Kaze does
// not know, whose numbers belong to no account here.
func (win *window) usageFor(id string) *notify.Usage {
	switch {
	case id == accounts.Main:
		return &win.acct
	case id == accounts.Other || !win.accts.several() || !win.accts.store.Has(id):
		return nil
	}
	u := win.accts.usage[id]
	if u == nil {
		if win.accts.usage == nil {
			win.accts.usage = map[string]*notify.Usage{}
		}
		u = &notify.Usage{}
		win.accts.usage[id] = u
	}
	return u
}

func (win *window) accountUsage(id string) notify.Usage {
	if u := win.usageFor(id); u != nil {
		return *u
	}
	return notify.Usage{}
}

// savedAccount is the account to reopen tab on. Safe on notifier goroutines.
func (win *window) savedAccount(id tabs.TabID) string {
	if a := win.accts.of(win.mgr.Lookup(id)); a != accounts.Other {
		return a
	}
	return accounts.Main
}

// lostAccount says that a saved session's account is gone.
func (win *window) lostAccount(id string) []string {
	if id == "" || win.accts.store != nil && win.accts.store.Has(id) {
		return nil
	}
	return []string{"its Claude account was removed; reopened on the main one"}
}
