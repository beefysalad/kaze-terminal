package ui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// sideRow is one session in the sidebar. Folder is already ~-shortened.
type sideRow struct {
	Docs                  []sideDoc
	ID                    tabs.TabID
	Parent                tabs.TabID
	Worker                bool
	Title, Folder, Branch string
	Detail                string
	Agent                 string // agent name while a hook-driven session is active
	Command               string // the last command while an agent runs in the tab
	Running               bool
	Claude                bool // Claude Code has reported from this tab
	Add, Del              int  // lines added and removed in the folder's repo
	Mark                  mark
	Since                 time.Time            // when the agent's current turn began; zero when idle
	Idled                 time.Time            // when it went idle; zero when unknown or working
	Agents                []sideAgent          // its tray's lines; empty while folded
	Hidden                subagents.TrayCounts // tray agents past the lines, by state
	AgentCount            int                  // running and waiting, for the group chip
	TrayTotal             int                  // every agent in its tray, finished ones included
	TrayWaiting           int                  // tray agents waiting for the owner
}

// sideGroup is one repo's sessions. Rows is filtered; Count is not.
type sideGroup struct {
	Key, Name  string
	Rows       []sideRow
	Count      int  // all members, before the filter
	Waiting    int  // members with markNeeds
	AgentCount int  // running and waiting subagents of every member
	Folded     bool // as drawn: false while a filter is active
}

// sideMember is one workspace run member.
type sideMember struct {
	ID           tabs.TabID // 0 when its shell never started
	Title, Color string
	Status       string // memberStatus text, "Finished" shown as "Ready", a closed or exited shell as "stopped"
	Down         bool   // stopped, failed or its shell exited
	Mark         mark
}

// sideRun is one workspace run's section.
type sideRun struct {
	Run        uint64
	Name       string
	Down       int
	Ready      int  // members whose commands finished and whose shell is still open
	NotStarted int  // restored members whose commands wait for Run
	Mark       mark // the strongest member mark, needs over done
	Members    []sideMember
}

type sideModel struct {
	Groups []sideGroup
	Loose  []sideRow
	// AfterLoose is how many of the Groups come after Loose: 0 unless the owner moved Shell.
	AfterLoose int
	Runs       []sideRun
	Spaces     []spaceEntry // the spaces as drawn: one per group, then Shell; filtered like the groups
	Agents     []agentRow   // the Agents section's rows, filtered like the groups
}

type sideInput struct {
	Worker   func(tabs.TabID) (agent, first string, needs bool)
	Docs     func(tabs.TabID) []sideDoc
	Tabs     []*tabs.Tab
	Loc      func(*tabs.Tab) locEntry
	Mark     func(tabs.TabID) mark
	Member   func(*tabs.Tab) (run uint64, ok bool) // is t a workspace run member
	Runs     []sideRun                             // built by the window from win.runs
	Folded   map[string]bool                       // by group Key
	Filter   string
	Home     string
	DefTitle string
	Clean    func(string) string             // drops runes the fonts lack before a title is shortened; nil keeps them
	Agent    func(tabs.TabID) agentState     // nil: no tab runs an agent
	Name     func(tabs.TabID) string         // the owner's name for a row; nil or "" for none
	Lines    func(tabs.TabID) (add, del int) // nil: no counts
	Agents   func(tabs.TabID) sideTray       // nil: no subagents

	ShellPlaced bool // Shell sits where its first tab is, not last
}

// branchPrefixes are the leading segments dropped from a branch name.
var branchPrefixes = []string{"feature/", "bugfix/", "fix/", "feat/", "chore/", "docs/"}

func shortBranch(b string) string {
	for _, p := range branchPrefixes {
		if strings.HasPrefix(b, p) {
			return b[len(p):]
		}
	}
	return b
}

func (r sideRow) matches(lowerFilter string) bool {
	if lowerFilter == "" {
		return true
	}
	for _, s := range []string{r.Title, r.Command, r.Folder, r.Branch, r.Agent} {
		if strings.Contains(strings.ToLower(s), lowerFilter) {
			return true
		}
	}
	for _, d := range r.Docs {
		if strings.Contains(strings.ToLower(d.Name), lowerFilter) {
			return true
		}
	}
	for _, a := range r.Agents {
		if strings.Contains(strings.ToLower(a.Type), lowerFilter) || strings.Contains(strings.ToLower(a.Task), lowerFilter) {
			return true
		}
	}
	return false
}

// buildSide groups the sessions by repo in tab order; run members are not sessions.
func buildSide(in sideInput) sideModel {
	m := sideModel{Runs: in.Runs}
	filter := strings.ToLower(strings.TrimSpace(in.Filter))
	byKey := map[string]int{} // group Key to index in all
	var all []sideGroup
	var members [][]sideRow // every row per group, unfiltered
	var loose []sideRow
	looseAt := 0 // how many groups came before the first loose tab
	for _, t := range workerTabOrder(in.Tabs) {
		if _, ok := in.Member(t); ok {
			continue // members are not sessions
		}
		loc := in.Loc(t)
		var parent *tabs.Tab
		if t.Role == "worker" {
			for _, candidate := range in.Tabs {
				if candidate.ID == t.Parent {
					parent = candidate
					loc = in.Loc(parent)
					break
				}
			}
		}
		var a agentState
		if in.Agent != nil {
			a = in.Agent(t.ID)
		}
		row := sideRow{
			ID:      t.ID,
			Title:   in.label(t, loc, a),
			Folder:  tildeHome(loc.cwd, in.Home),
			Branch:  shortBranch(loc.branch),
			Command: a.command,
			Agent:   a.agentName(),
			Running: a.running,
			Claude:  a.claude,
			Mark:    in.Mark(t.ID),
			Since:   a.since,
			Idled:   a.idled,
		}
		row.Worker, row.Parent = t.Role == "worker", t.Parent
		row.Detail = row.Branch
		if loc.repo == "" {
			row.Detail = row.Folder
		} else if loc.worktree != "" && !strings.HasSuffix(folderName(loc.worktree), branchSlug(loc.branch)) {
			row.Detail = "worktree " + folderName(loc.worktree) + " · " + loc.branch
		}
		if row.Worker {
			name := "t" + strconv.Itoa(int(t.Parent))
			if parent != nil {
				if title := strings.TrimSpace(in.clean(parent.Title)); title != "" {
					name = title
				}
				if in.Name != nil && in.Name(parent.ID) != "" {
					name = in.Name(parent.ID)
				}
			}
			row.Detail = "worker of " + name
			if in.Worker != nil {
				agent, first, needs := in.Worker(t.ID)
				if row.Agent == "" {
					row.Agent = agent
				}
				if needs || first == "failed" || first == "unconfirmed" {
					row.Mark = markNeeds
				}
				if first == "failed" || first == "unconfirmed" {
					row.Detail = "waiting for you in this tab"
				}
			}
		}
		if in.Docs != nil {
			row.Docs = in.Docs(t.ID)
		}
		if in.Lines != nil {
			row.Add, row.Del = in.Lines(t.ID)
		}
		if in.Agents != nil {
			tr := in.Agents(t.ID)
			row.Agents, row.Hidden, row.AgentCount = tr.Shown, tr.Hidden, tr.Active
			row.TrayTotal, row.TrayWaiting = tr.Total, tr.Waiting
		}
		if loc.cwd == "" || loc.repo == "" {
			if len(loose) == 0 {
				looseAt = len(all)
			}
			loose = append(loose, row)
			continue
		}
		i, ok := byKey[loc.repo]
		if !ok {
			i = len(all)
			byKey[loc.repo] = i
			all = append(all, sideGroup{Key: loc.repo, Name: loc.repoName})
			members = append(members, nil)
		}
		members[i] = append(members[i], row)
	}
	for i, g := range all {
		nameHit := filter != "" && strings.Contains(strings.ToLower(g.Name), filter) // a space's name shows all its sessions
		g.Count = len(members[i])
		for _, r := range members[i] {
			if r.Mark == markNeeds {
				g.Waiting++
			}
			g.AgentCount += r.AgentCount
			if nameHit || workerRowMatches(r, members[i], filter) {
				g.Rows = append(g.Rows, r)
			}
		}
		if len(g.Rows) == 0 {
			continue
		}
		g.Folded = in.Folded[g.Key] && filter == ""
		m.Groups = append(m.Groups, g)
		if in.ShellPlaced && len(loose) > 0 && i >= looseAt {
			m.AfterLoose++
		}
	}
	shellHit := filter != "" && strings.Contains("shell", filter)
	for _, r := range loose {
		if shellHit || workerRowMatches(r, loose, filter) {
			m.Loose = append(m.Loose, r)
		}
	}
	m.Spaces = buildSpaces(m, 0).Spaces
	m.Agents = buildAgents(m).Rows
	return m
}

// sessionRows is every row in display order, ignoring fold; build the model
// with an empty Filter.
func sessionRows(m sideModel) []sideRow {
	var rows []sideRow
	for _, s := range m.ordered() {
		rows = append(rows, s.Rows...)
	}
	return rows
}

// sessionOrder is every row in display order, ignoring fold and filter; build
// the model with an empty Filter.
func sessionOrder(m sideModel) []tabs.TabID {
	var ids []tabs.TabID
	for _, s := range m.ordered() {
		for _, r := range s.Rows {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

// ordered is the groups with rows, in display order. The Shell group, with
// shellSpaceKey, is last unless the owner put it before some of the others.
func (m sideModel) ordered() []sideGroup {
	out := make([]sideGroup, 0, len(m.Groups)+1)
	at := max(len(m.Groups)-m.AfterLoose, 0)
	out = append(out, m.Groups[:at]...)
	if len(m.Loose) > 0 {
		out = append(out, sideGroup{Key: shellSpaceKey, Name: "Shell", Rows: m.Loose})
	}
	return append(out, m.Groups[at:]...)
}

// curRuns is this frame's runs while it is drawn, else a fresh sideRuns.
func (win *window) curRuns() []sideRun {
	if win.frameRuns != nil {
		return *win.frameRuns
	}
	return win.reuseSideRuns()
}

// sideRuns lists the open workspace runs by id; a run with no member tab open is left out.
func (win *window) sideRuns() []sideRun { return win.buildSideRuns(nil, nil) }

func (win *window) reuseSideRuns() []sideRun {
	s := &win.side
	s.runIDs = s.runIDs[:0]
	for id := range win.runs {
		s.runIDs = append(s.runIDs, id)
	}
	s.runScratch = win.buildSideRuns(s.runScratch, s.runIDs)
	return s.runScratch
}

func (win *window) buildSideRuns(out []sideRun, ids []uint64) []sideRun {
	if len(win.runs) == 0 {
		return nil
	}
	if ids == nil {
		for id := range win.runs {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	old := out
	out = out[:0]
	for _, id := range ids {
		r := win.runs[id]
		sr := sideRun{Run: r.id, Name: r.name}
		if len(out) < len(old) {
			sr.Members = old[len(out)].Members[:0]
		}
		open := false
		for _, wm := range r.members {
			var t *tabs.Tab
			if wm.tab != 0 {
				t = win.mgr.Lookup(wm.tab)
			}
			open = open || t != nil
			text, _, failed := win.memberStatus(wm, t)
			mem := sideMember{ID: wm.tab, Title: wm.title, Status: text}
			if t != nil {
				mem.Color = t.Color
				mem.Mark = win.alerts.markOf(t.ID)
			}
			exited := t != nil && t.Exited
			closed := wm.tab != 0 && t == nil
			switch {
			case (exited || closed) && !failed:
				mem.Status = "stopped" // a closed or exited shell is not starting or waiting
			case text == "Not started":
				sr.NotStarted++
			case text == "Finished":
				// The commands returned and the shell is still open, such as after
				// activating a venv. kaze sees no exit code, so it is not called down (#118).
				mem.Status = "Ready"
				sr.Ready++
			}
			mem.Down = failed || exited || closed
			if mem.Down {
				sr.Down++
			}
			if mem.Mark == markNeeds || mem.Mark == markDone && sr.Mark == markNone {
				sr.Mark = mem.Mark
			}
			sr.Members = append(sr.Members, mem)
		}
		if open {
			out = append(out, sr)
		}
	}
	return out
}

// label is t's row title by the title rule, cleaned first so dropped runes never eat
// the length budget.
func (in sideInput) label(t *tabs.Tab, loc locEntry, a agentState) string {
	if s := in.ruled(t, loc, a); s != "" {
		lt := *t
		lt.Title = s
		return tabLabelWith(&lt, in.DefTitle, in.clean)
	}
	return tabLabelWith(t, in.DefTitle, in.clean)
}

// renameText is the text a rename starts from: the title uncut and without the exit mark.
func (in sideInput) renameText(t *tabs.Tab, loc locEntry, a agentState) string {
	if s := in.ruled(t, loc, a); s != "" {
		return strings.TrimSpace(in.clean(s))
	}
	lt := *t
	lt.Exited = false
	return tabLabelWith(&lt, in.DefTitle, in.clean)
}

func (in sideInput) clean(s string) string {
	if in.Clean == nil {
		return s
	}
	return in.Clean(s)
}

// ruled picks a name, command argument, active agent summary, distinct folder,
// then program name. Workspace members keep their fixed title unless renamed.
func (in sideInput) ruled(t *tabs.Tab, loc locEntry, a agentState) string {
	if in.Name != nil {
		if n := in.Name(t.ID); n != "" {
			return n
		}
	}
	if t.FixedTitle != "" {
		return ""
	}
	if a.arg != "" {
		return a.arg
	}
	if a.agentName() != "" {
		title := dropStatusMark(t.Title)
		if !onlyStatus(title) && !looksLikePath(title) {
			return title
		}
	}
	if folder := folderName(loc.cwd); folder != "" && folder != loc.repoName && loc.worktree == "" {
		return folder
	}
	if a.agentName() != "" {
		return a.agentName()
	}
	// With no cwd yet, keep the terminal title until the shell reports its folder.
	if loc.cwd == "" && t.Title != "" {
		return t.Title
	}
	return in.DefTitle
}

// folderName is dir's last part for either separator; "" for a root or no folder.
func folderName(dir string) string {
	dir = strings.TrimRight(dir, `\/`)
	if i := strings.LastIndexAny(dir, `\/`); i >= 0 {
		dir = dir[i+1:]
	}
	if strings.HasSuffix(dir, ":") {
		return "" // a drive root
	}
	return dir
}

// branchSlug is branch as a folder name: anything but letters, digits, - and _
// becomes -. A worktree folder ending in it needs no "worktree folder" line.
func branchSlug(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, s)
}

// workerTabOrder keeps launch order among siblings without changing manager order.
func workerTabOrder(ts []*tabs.Tab) []*tabs.Tab {
	if !slices.ContainsFunc(ts, func(t *tabs.Tab) bool { return t.Role == "worker" }) {
		return ts
	}
	var out []*tabs.Tab
	for _, t := range ts {
		if t.Role == "worker" && slices.ContainsFunc(ts, func(p *tabs.Tab) bool { return p.ID == t.Parent }) {
			continue
		}
		out = append(out, t)
		for _, w := range ts {
			if w.Role == "worker" && w.Parent == t.ID {
				out = append(out, w)
			}
		}
	}
	return out
}

// Filtering retains the matching worker's parent and a matching parent's children.
func workerRowMatches(r sideRow, rows []sideRow, filter string) bool {
	if r.matches(filter) {
		return true
	}
	for _, other := range rows {
		if (r.Worker && r.Parent == other.ID || other.Worker && other.Parent == r.ID) && other.matches(filter) {
			return true
		}
	}
	return false
}
