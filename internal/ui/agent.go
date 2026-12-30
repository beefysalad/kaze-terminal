package ui

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

const maxAgentArg = 40

// agentState is what the hook messages say about the agent in one tab.
type agentState struct {
	claude, running bool
	agent           string
	command, arg    string // last submitted command and its first argument
	shellAt         uint64 // shellSeq(t) when the last hook message arrived
	// The Claude session the latest message came from (issue #23 Part 1).
	session, transcript, cwd string
	// since is when the current turn's prompt arrived; zero once the turn ended.
	since time.Time
	// idled is when the last turn ended, or the session began with none yet;
	// zero while a turn runs and for an agent known only by its process.
	idled time.Time
}

// agentName keeps old in-memory/test states compatible with Claude-only rows.
func (a agentState) agentName() string {
	if a.agent != "" {
		return a.agent
	}
	if a.claude {
		return "claude"
	}
	return ""
}

// agentOf is the zero value for an unknown tab.
func (win *window) agentOf(id tabs.TabID) agentState { return win.agents[id] }

// shellSeq counts the shell's prompt reports, OSC 7 and OSC 133 A alike. A sum,
// not a max, so a move in either counts even when the other is ahead.
func shellSeq(t *tabs.Tab) uint64 {
	s := t.Session
	s.Lock()
	defer s.Unlock()
	a := s.Applier()
	return a.CwdSeq() + a.PromptSeq()
}

// noteAgent folds one hook message into the tab's state; UI goroutine only.
// seq is shellSeq when the message arrived, not when a frame applies it.
func (win *window) noteAgent(m notify.Msg, id tabs.TabID, seq uint64) {
	compaction := m.Compaction() // the same session goes on, mid-reply or not
	if !compaction {
		win.workerHook(id, m.Kind)
	}
	a := win.agents[id]
	agent := m.Agent
	if agent == "" {
		agent = "claude"
	}
	if m.Kind == notify.KindUsage && a.agentName() == "codex" {
		return
	}
	if old := a.agentName(); old != "" && old != agent {
		a.command, a.arg = "", ""
	}
	switch m.Kind {
	case notify.KindPrompt:
		a.claude, a.running = agent == "claude", true
		if m.Command != "" {
			a.command = m.Command
			a.arg = firstWord(m.Args, maxAgentArg)
		}
		win.alerts.visited(id) // a new prompt answers whatever the tab was waiting on
	case notify.KindDone, notify.KindNeeds, notify.KindInterrupt:
		a.claude, a.running = agent == "claude", false
	case notify.KindSession:
		// A new session (or /clear): the agent is here, idle, with no command yet.
		a.claude = agent == "claude"
		if !compaction {
			a.running, a.command, a.arg = false, "", ""
		}
	case notify.KindUsage:
		a.claude = true
	default:
		return
	}
	// Codex may omit the transcript on a later hook. Never carry it
	// across agent or session boundaries.
	if agent == "codex" {
		if a.agentName() != "codex" || m.Kind == notify.KindSession && m.Session == "" {
			a.session, a.transcript, a.cwd = "", "", ""
		}
		if m.Session == a.session && m.Transcript == "" {
			m.Transcript = a.transcript
		}
	}
	a.agent = agent
	if m.Session != "" {
		a.session, a.transcript, a.cwd = m.Session, m.Transcript, m.Cwd
	}
	if agent == "codex" {
		if r := win.agentUsage.reads[id]; r != nil {
			r.next = time.Time{}
		}
		delete(win.ctx, id)
		delete(win.models, id)
	}
	a.shellAt = seq
	if win.agents == nil {
		win.agents = map[tabs.TabID]agentState{}
	}
	win.agents[id] = a
	if !compaction {
		win.control.ownerHook(id, m.Kind)
		if m.Kind == notify.KindSession || m.Kind == notify.KindPrompt {
			win.reopened(id, seq)
		}
	}
	win.publishControl()
	if m.Kind == notify.KindPrompt {
		// After the publish: a reader that sees the hold cleared sees working.
		win.control.clearPending("t" + strconv.Itoa(int(id)))
	}
}

// firstWord is the first whitespace-separated word of s, cut to n runes.
func firstWord(s string, n int) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return ""
	}
	if r := []rune(f[0]); len(r) > n {
		return string(r[:n])
	}
	return f[0]
}

// leaveAgents ends the agent in tabs whose shell reported a prompt since the last
// hook message: the prompt is back. The arg stays as the row's title.
func (win *window) leaveAgents(list []*tabs.Tab) {
	for _, t := range list {
		a, ok := win.agents[t.ID]
		if !ok || a.agentName() == "" || shellSeq(t) <= a.shellAt {
			continue
		}
		a.claude, a.running, a.command, a.agent = false, false, "", ""
		win.agents[t.ID] = a
		win.control.ownerAgentLeft(t.ID)
		win.publishControl()
		win.subs.EndTab(int(t.ID), time.Now()) // Claude left: no SubagentStop will come
	}
}

// pruneAgents forgets closed tabs, their docs list, and the names the owner gave their rows.
func (win *window) pruneAgents(list []*tabs.Tab) {
	win.terms.prune(list)
	win.seen.prune(list)
	for id := range win.agents {
		if !tabIn(list, id) {
			delete(win.agents, id)
		}
	}
	win.pruneSubs(list)
	for id := range win.names {
		if !tabIn(list, id) {
			delete(win.names, id)
		}
	}
}

func tabIn(list []*tabs.Tab, id tabs.TabID) bool {
	for _, t := range list {
		if t.ID == id {
			return true
		}
	}
	return false
}

// termAgents is which agent each terminal runs, by the tab its hooks ran in;
// input such as a screenshot paste uses it to pick the agent's paste key.
// Written on notify goroutines, read on the UI goroutine.
type termAgents struct {
	mu sync.Mutex
	m  map[tabs.TabID]termAgent
}

type termAgent struct {
	agent   string // "claude" or "codex"
	shellAt uint64 // the terminal's own shellSeq when its last hook arrived
}

// note records that a hook from agent ran in terminal id, at shell seq.
func (ta *termAgents) note(id tabs.TabID, agent string, seq uint64) {
	if agent == "" {
		agent = "claude"
	}
	ta.mu.Lock()
	defer ta.mu.Unlock()
	if ta.m == nil {
		ta.m = map[tabs.TabID]termAgent{}
	}
	ta.m[id] = termAgent{agent, seq}
}

// in is the agent t runs now: one was seen there and its shell prompt has not
// come back since.
func (ta *termAgents) in(t *tabs.Tab) string {
	ta.mu.Lock()
	a, ok := ta.m[t.ID]
	ta.mu.Unlock()
	if !ok || shellSeq(t) > a.shellAt {
		return ""
	}
	return a.agent
}

// prune forgets closed tabs.
func (ta *termAgents) prune(list []*tabs.Tab) {
	ta.mu.Lock()
	defer ta.mu.Unlock()
	for id := range ta.m {
		if !tabIn(list, id) {
			delete(ta.m, id)
		}
	}
}
