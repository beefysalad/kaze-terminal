package ui

import (
	"cmp"
	"path/filepath"
	"strings"
	"sync"

	"github.com/beefysalad/kaze-terminal/internal/profiles"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

type providerState struct {
	accounts             *profiles.Providers
	codexMain, codexDocs string
	names                map[string]string
	tabs                 sync.Map // tab ID to immutable selection, also read by restore callbacks
}

func (win *window) initProviders() error {
	if win.opt.profile == nil {
		return nil
	}
	root := filepath.Dir(win.cfgPath)
	if win.isolated() {
		if err := profiles.EnsurePrompt(root); err != nil {
			win.opt.Warnings = append(win.opt.Warnings, "Could not set up the profile prompt: "+err.Error())
		}
	}
	s := &win.profiles.providerState
	a, err := profiles.LoadProviders(root)
	if err != nil {
		return err
	}
	s.accounts = a
	s.names = make(map[string]string)
	s.codexMain, s.codexDocs = win.codexDir, win.codexDocsDir
	win.useCodexHome()
	return nil
}
func (win *window) useCodexHome() {
	s := &win.profiles.providerState
	win.codexDir, win.codexDocsDir = s.codexMain, s.codexDocs
	if id := s.accounts.Current().Codex; id != "main" {
		win.codexDir = s.accounts.Dir("codex", id)
		win.codexDocsDir = win.codexDir
	}
}
func (s *providerState) selection(id tabs.TabID) profiles.Selection {
	v, _ := s.tabs.Load(id)
	sel, _ := v.(profiles.Selection)
	return sel
}
func (s *providerState) env(tab tabs.TabID, o tabs.StartOpts, env []string) []string {
	if s.accounts == nil {
		return env
	}
	sel := s.accounts.Current()
	if o.Parent != 0 {
		sel = s.selection(o.Parent)
	}
	if o.CodexAccount != "" {
		sel.Codex = o.CodexAccount
	}
	if o.GitHubAccount != "" {
		sel.GitHub = o.GitHubAccount
	}
	s.tabs.Store(tab, sel)
	return s.accounts.Env(env, sel)
}
func (win *window) providerRows() []settingRow {
	s := &win.profiles.providerState
	if s.accounts == nil {
		return nil
	}
	var rows []settingRow
	sel := s.accounts.Current()
	for _, k := range []string{"codex", "github"} {
		name, login, current := "Codex", "codex login", sel.Codex
		if k == "github" {
			name, login, current = "GitHub CLI", "gh auth login", sel.GitHub
		}
		rows = append(rows, settingRow{heading: name + " accounts"}, settingRow{label: "Default for new tabs", hint: "Use " + login + " in a new tab after adding an account. Existing tabs keep their account."})
		for i, a := range s.accounts.List(k) {
			r := settingRow{label: a.Name}
			if a.ID == current {
				r.pill, r.tone = "New tabs", "ok"
			} else {
				r.ctrls = []ctrl{{kind: ctlButton, text: "Use for new tabs", id: "provider." + k + ".pick", arg: i}}
			}
			rows = append(rows, r)
		}
		rows = append(rows, settingRow{label: "Add account", ctrls: []ctrl{{kind: ctlText, id: "provider." + k + ".name", val: s.names[k], placeholder: "Name", width: 150, set: func(name string) { s.names[k] = name }}, {kind: ctlButton, id: "provider." + k + ".add", text: "Add", dead: strings.TrimSpace(s.names[k]) == ""}}})
	}
	return rows
}
func (win *window) providerAct(id string, arg int) bool {
	s := &win.profiles.providerState
	if s.accounts == nil || !strings.HasPrefix(id, "provider.") {
		return false
	}
	parts := strings.Split(id, ".")
	if len(parts) != 3 {
		return false
	}
	k := parts[1]
	var err error
	switch parts[2] {
	case "pick":
		list := s.accounts.List(k)
		if arg < 0 || arg >= len(list) {
			return true
		}
		err = s.accounts.Pick(k, list[arg].ID)
	case "add":
		err = s.accounts.Add(k, s.names[k])
		if err == nil {
			s.names[k] = ""
		}
	default:
		return false
	}
	if err != nil {
		win.note(err.Error())
		return true
	}
	if k == "codex" {
		win.useCodexHome()
		win.loadCodex()
		win.loadPeerDocs()
	}
	win.note("The selected account will be used in new tabs.")
	return true
}
func (win *window) restoreProviderIDs(codex, gh string) (profiles.Selection, bool) {
	p := win.profiles.accounts
	if p == nil {
		return profiles.Selection{}, true
	}
	s := profiles.Selection{Codex: cmp.Or(codex, "main"), GitHub: cmp.Or(gh, "main")}
	return s, p.Valid(s)
}
