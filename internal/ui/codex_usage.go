package ui

import (
	"time"

	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/usage"
)

type codexRead struct {
	session, path string
	pending       chan usage.CodexSnapshot
	next          time.Time
	ctx           *float64
	finalRead     bool
}

type agentUsage struct {
	reads                 map[tabs.TabID]*codexRead
	plan                  usage.CodexSnapshot
	lastClaude, lastCodex tabs.TabID
}

// tickCodex runs after hook delivery. Each tab has at most one read in
// flight. Replacing the session also discards its result channel.
func (win *window) tickCodex(now time.Time) (wake time.Time) {
	s := &win.agentUsage
	if !win.opt.Config.ShowUsage {
		*s = agentUsage{}
		return
	}
	for id, r := range s.reads {
		a := win.agentOf(id)
		if a.agentName() != "codex" || a.session != r.session || a.transcript != r.path {
			delete(s.reads, id)
		}
	}
	for id, a := range win.agents {
		if a.agentName() != "codex" || a.session == "" || a.transcript == "" {
			continue
		}
		r := s.reads[id]
		if r == nil {
			if s.reads == nil {
				s.reads = make(map[tabs.TabID]*codexRead)
			}
			r = &codexRead{session: a.session, path: a.transcript}
			s.reads[id] = r
		}
		if r.pending != nil {
			select {
			case result := <-r.pending:
				r.pending = nil
				if result.Ctx != nil {
					r.ctx = result.Ctx
				}
				if result.At.After(s.plan.At) {
					s.plan = result
					s.plan.Ctx = nil
				}
			default:
				continue
			}
		}
		// A stop hook may beat the final write. Check once more after
		// the hook, then leave an idle terminal asleep.
		if r.next.IsZero() || (a.running || r.finalRead) && !now.Before(r.next) {
			r.finalRead = !a.running && r.next.IsZero()
			ch := make(chan usage.CodexSnapshot, 1)
			r.pending = ch
			r.next = now.Add(2 * time.Second)
			home := win.codexDocsDir
			if home == "" {
				home = win.codexDir
			}
			if s := &win.profiles.providerState; s.accounts != nil {
				home = s.codexDocs
				if home == "" {
					home = s.codexMain
				}
				if account := s.selection(id).Codex; account != "" && account != "main" {
					home = s.accounts.Dir("codex", account)
				}
			}
			go func() {
				ch <- usage.ReadCodex(home, a.transcript, a.session)
				win.invalidate()
			}()
		}
		if (a.running || r.finalRead) && (wake.IsZero() || r.next.Before(wake)) {
			wake = r.next
		}
	}
	return
}

func otherUsageAgent(agent string) string {
	if agent == "codex" {
		return "claude"
	}
	return "codex"
}

// Convert only the displayed percentages. Alerts and meter colours still
// reflect usage, and the original reports stay available for merging.
func (win *window) usageDetails(u notify.Usage, now time.Time) []usage.Detail {
	rows := usage.Details(u, now)
	if win.opt.Config.UsageDisplay == "remaining" {
		for i := range rows {
			rows[i].Pct = 100 - rows[i].Pct
		}
	}
	return rows
}

func (win *window) fillUsage(m *statusModel, t *tabs.Tab, now time.Time) {
	s := &win.agentUsage
	claudeTab, codexTab := t, win.mgr.Lookup(s.lastCodex)
	if t != nil {
		switch agent := win.rowAgent(t.ID).agentName(); agent { // Grok reports no usage
		case "codex":
			m.UsageAgent = agent
			s.lastCodex = t.ID
			codexTab = t
			claudeTab = win.mgr.Lookup(s.lastClaude)
		case "claude":
			m.UsageAgent = agent
			s.lastClaude = t.ID
		}
	}
	claude := win.accountUsage(win.shownAccount(claudeTab))
	if claudeTab != nil {
		if e, ok := win.ctx[claudeTab.ID]; ok && e.cwdSeq == cwdSeq(claudeTab) {
			claude.Ctx = &e.pct
		}
		if e, ok := win.models[claudeTab.ID]; ok && claudeTab == t && e.cwdSeq == cwdSeq(t) {
			m.Model = e.name
		}
	}
	m.Usage = win.usageDetails(claude, now)
	if m.UsageAgent == "" {
		return
	}
	codex := s.plan.Usage
	if codexTab != nil {
		if r := s.reads[codexTab.ID]; r != nil && r.session == win.agentOf(codexTab.ID).session {
			codex.Ctx = r.ctx
		}
	}
	m.OtherUsage = win.usageDetails(codex, now)
	if m.UsageAgent == "codex" {
		m.Usage, m.OtherUsage = m.OtherUsage, m.Usage
	}
	for i, d := range m.OtherUsage {
		if d.Key == "ctx" {
			m.OtherUsage[i].Reset = "last active tab"
		}
	}
}
