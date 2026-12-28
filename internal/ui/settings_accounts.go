package ui

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/accounts"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

// accountAskFor bounds one question to Claude about a login.
const accountAskFor = 20 * time.Second

// accountsPage is the Claude accounts part of Settings, Agents. UI goroutine only.
type accountsPage struct {
	names  map[string]string       // the name fields as typed
	logins map[string]accountLogin // the last answers, by account
	bad    map[string][]string     // shared items that are not links
	asked  int                     // which round of questions is current
	add    string                  // the new account's name as typed
	remove string                  // the account the open dialog would remove
	keeps  []string                // what the dialog's account has that is not shared
	busy   string                  // the account being removed
	ask    accountAsker            // tests replace it
}

type accountLogin struct {
	accounts.Login
	err string
}

// accountAsker runs Claude for the page.
type accountAsker interface {
	Status(ctx context.Context, shell, env []string, id string) (accounts.Login, error)
	SignOut(ctx context.Context, shell, env []string, id string) error
}

func (win *window) accountAsker() accountAsker {
	if win.accts.page.ask != nil {
		return win.accts.page.ask
	}
	return win.accts.store
}

// accountShell is the shell that the page asks Claude through.
func (win *window) accountShell() []string {
	if workspaces.KindOf(win.opt.Shell) == workspaces.ShellPOSIX && filepath.IsAbs(win.opt.Shell[0]) {
		return win.opt.Shell
	}
	return []string{"/bin/sh"}
}

// loadAccounts asks Claude, off the UI goroutine, who is signed in on each account.
// It runs when the section comes into view and after a change, never per frame.
func (win *window) loadAccounts() {
	p := &win.accts.page
	p.names, p.logins, p.remove = map[string]string{}, map[string]accountLogin{}, ""
	p.bad = map[string][]string{}
	p.asked++
	if !win.accts.several() {
		return
	}
	round, ask, shell, env := p.asked, win.accountAsker(), win.accountShell(), os.Environ()
	for _, a := range win.accts.store.List() {
		p.names[a.ID], p.bad[a.ID] = a.Name, win.accts.store.Check(a.ID)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), accountAskFor)
			defer cancel()
			l, err := ask.Status(ctx, shell, env, a.ID)
			win.post(func(win *window) {
				if win.accts.page.asked != round {
					return
				}
				got := accountLogin{Login: l}
				if err != nil {
					got.err = err.Error()
				}
				win.accts.page.logins[a.ID] = got
			})
		}()
	}
}

// accountRows is the section's rows; with one account only the way to add another.
func (win *window) accountRows() []settingRow {
	st := win.accts.store
	if st == nil {
		return nil
	}
	p := &win.accts.page
	rows := []settingRow{{heading: "Claude accounts"}}
	if win.accts.several() {
		for i, a := range st.List() {
			rows = append(rows, win.accountRow(i, a))
		}
	}
	return append(rows, settingRow{icon: "plus", label: "Add a Claude account",
		hint: "It gets its own login. Chats, settings, skills and plugins are shared with " + st.Name(accounts.Main) + ".",
		ctrls: []ctrl{
			{kind: ctlText, id: "account_add_name", val: p.add, placeholder: "Name", width: 150, set: func(s string) { p.add = s }},
			{kind: ctlButton, id: "account_add", text: "Add", strong: true, dead: strings.TrimSpace(p.add) == ""},
		}})
}

func (win *window) accountRow(i int, a accounts.Account) settingRow {
	p := &win.accts.page
	name, ok := p.names[a.ID]
	if !ok {
		name = a.Name
	}
	r := settingRow{icon: "user", label: a.Name, hint: "Your existing login", pill: "Checking", tone: "off"}
	if a.ID != accounts.Main {
		r.hint = "Added in Kaze"
	}
	r.ctrls = []ctrl{{kind: ctlText, id: "account_name_" + a.ID, val: name, placeholder: "Name", width: 150, set: func(s string) {
		p.names[a.ID] = s
		if strings.TrimSpace(s) == "" {
			return // the old name stays until there is a new one
		}
		failed := func(err error) { win.note("Name not saved: " + err.Error()) }
		if err := win.accts.store.RenameSoon(a.ID, s, func(err error) {
			if err != nil {
				win.post(func(*window) { failed(err) })
			}
		}); err != nil {
			failed(err)
		}
	}}}
	l, known := p.logins[a.ID]
	signIn := ctrl{kind: ctlButton, id: "account_sign_in", arg: i, text: "Sign in", strong: true}
	switch {
	case p.busy == a.ID:
		r.pill = "Removing"
	case !known:
	case l.err != "":
		r.pill, r.tone, r.hint = "Unknown", "warn", cleanText(l.err)
	case !l.SignedIn:
		r.pill, r.tone = "Signed out", "warn"
		r.ctrls = append(r.ctrls, signIn)
	default:
		r.pill, r.tone = "Signed in", "ok"
		if l.Email != "" {
			r.hint = cleanText(l.Email)
		}
		for _, o := range win.accts.store.List()[:i] {
			if l.Same(p.logins[o.ID].Login) {
				r.pill, r.tone = "Same login", "warn"
				r.hint = "This is the same Claude account as " + cleanText(o.Name) + ". Sign in again and choose the other one."
				signIn.text = "Sign in again"
				r.ctrls = append(r.ctrls, signIn)
				break
			}
		}
	}
	if a.ID != accounts.Main && p.busy != a.ID {
		if bad := p.bad[a.ID]; len(bad) > 0 {
			r.hint = "Not shared: " + strings.Join(bad, ", ") + ". This account has its own, and Kaze left it as it is."
		}
		r.ctrls = append(r.ctrls, ctrl{kind: ctlButton, id: "account_remove", arg: i, text: "Remove", danger: true})
	}
	return r
}

// accountsAct runs the section's controls; arg is an index into List.
func (win *window) accountsAct(id string, arg int) bool {
	st, p := win.accts.store, &win.accts.page
	if st == nil {
		return false
	}
	list := st.List()
	switch id {
	case "account_add":
		a, err := st.Add(p.add)
		if err != nil {
			win.note("Account not added: " + err.Error())
			return true
		}
		p.add = ""
		win.accountsChanged()
		win.signIn(a)
	case "account_sign_in":
		if arg >= 0 && arg < len(list) {
			win.signIn(list[arg])
		}
	case "account_remove":
		if arg <= 0 || arg >= len(list) || p.busy != "" {
			return true
		}
		if n := win.tabsOn(list[arg].ID); n != "" {
			win.note(list[arg].Name + " is in use in " + n + ". Close that tab or switch it first.")
			return true
		}
		p.remove, p.keeps = list[arg].ID, st.Unshared(list[arg].ID)
	case "dialog_cancel":
		if p.remove == "" {
			return false
		}
		p.remove = ""
	case "account_remove_yes":
		win.removeAccount()
	default:
		return false
	}
	return true
}

// accountsChanged follows an account added or removed.
func (win *window) accountsChanged() {
	win.applyKeys(win.opt.Config.Keys) // the shortcut exists only with two
	win.loadAccounts()
	win.redraw()
}

// tabsOn names a tab whose shell or Claude is on account id, "" for none: its next
// `claude` would make the removed folder again.
func (win *window) tabsOn(id string) string {
	for _, t := range win.mgr.Tabs() {
		win.accts.mu.Lock()
		shell := win.accts.shell[t.ID]
		win.accts.mu.Unlock()
		sw := win.accts.switches[t.ID]
		if !t.Exited && (shell == id || win.accts.of(t) == id || sw != nil && (sw.to == id || sw.from == id)) {
			return cmp.Or(win.titleOf(t), "an open tab")
		}
	}
	return ""
}

func (win *window) accountsDialog() *dialogBox {
	id := win.accts.page.remove
	if id == "" || !win.accts.store.Has(id) {
		return nil
	}
	name := win.accts.store.Name(id)
	lines := []string{
		"Claude signs out of " + name + ", and its folder in Kaze is deleted. Its login, prompt history and any MCP servers you added only there go with it.",
		"What it shares stays in ~/.claude: chats, settings, skills, plugins and your other personal files.",
	}
	if keeps := win.accts.page.keeps; len(keeps) > 0 {
		const most = 8
		text := strings.Join(keeps[:min(len(keeps), most)], ", ")
		if n := len(keeps) - most; n > 0 {
			text += fmt.Sprintf(" and %d more", n)
		}
		lines = append(lines, "Not shared, so moved to "+tildeHome(win.accts.store.Kept(), win.home)+" first: "+cleanText(text)+".")
	}
	return &dialogBox{title: "Remove " + name + "?", lines: lines, buttons: []ctrl{
		{kind: ctlButton, id: "dialog_cancel", text: "Cancel"},
		{kind: ctlButton, id: "account_remove_yes", text: "Remove", danger: true},
	}}
}

// removeAccount signs the account out first; if that fails nothing is deleted, so no
// login is left behind without a folder.
func (win *window) removeAccount() {
	p, st := &win.accts.page, win.accts.store
	id := p.remove
	p.remove = ""
	if id == "" || p.busy != "" || win.tabsOn(id) != "" {
		return
	}
	p.busy = id
	name, ask, shell, env := st.Name(id), win.accountAsker(), win.accountShell(), os.Environ()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*accountAskFor)
		defer cancel()
		err := ask.SignOut(ctx, shell, env, id)
		win.post(func(win *window) {
			win.accts.page.busy = ""
			if err == nil && win.tabsOn(id) != "" {
				win.note(name + " is signed out but still used by a tab, so its folder stays.")
				return
			}
			kept := ""
			if err == nil {
				kept, err = st.Delete(id)
			}
			if err != nil {
				win.note(name + " was not removed: " + err.Error())
				return
			}
			delete(win.accts.usage, id)
			win.accountsChanged()
			if kept != "" {
				win.note(name + " is removed. What it did not share is in " + tildeHome(kept, win.home) + ".")
				return
			}
			win.note(name + " is removed.")
		})
	}()
}

// signIn opens Claude's own login in a new tab on account a.
func (win *window) signIn(a accounts.Account) {
	if workspaces.KindOf(win.opt.Shell) == workspaces.ShellUnknown {
		win.note("Kaze can't type into this shell. Open a tab on " + a.Name + " and run claude auth login.")
		return
	}
	t, err := win.mgr.NewOpts(tabs.StartOpts{Account: a.ID, Title: "Sign in to " + a.Name})
	if err != nil {
		win.note("new tab failed: " + err.Error())
		return
	}
	win.hideSettings()
	win.selectSession(t.ID)
	win.launchLine(t, "Sign in", "claude auth login")
	win.note("Sign in to " + a.Name + " in this tab. In the browser, choose the account you want.")
	win.wantFocus = true
}
