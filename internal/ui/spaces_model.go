package ui

import (
	"hash/fnv"
	"image/color"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// shellSpaceKey is the key of the one space that holds tabs with no repo.
const shellSpaceKey = "\x00shell"

// spacePalette is the badge colours; a space's colour is picked from its name.
var spacePalette = [...]color.NRGBA{
	{0xA7, 0x8B, 0xFA, 0xFF}, {0x60, 0xA5, 0xFA, 0xFF}, {0x34, 0xD3, 0x99, 0xFF}, {0xF4, 0x72, 0xB6, 0xFF},
	{0xFB, 0xBF, 0x24, 0xFF}, {0x2D, 0xD4, 0xBF, 0xFF}, {0xFB, 0x92, 0x3C, 0xFF}, {0x81, 0x8C, 0xF8, 0xFF},
}

// spaceEntry is one space: a repo's sessions, or the Shell space.
type spaceEntry struct {
	Key, Name string
	Badge     rune // upper-cased first letter of Name
	Color     color.NRGBA
	Tabs      []tabs.TabID // its sessions in tab order, run members excluded
	Count     int          // sessions
	Waiting   int          // sessions with markNeeds
	Selected  bool         // holds the active tab
	Docs      []sideDoc    // documents opened from its sessions, listed under its line
}

// spaceTabs is the tab strip's contents for s, as a copy.
func (s spaceEntry) spaceTabs() []tabs.TabID { return append([]tabs.TabID(nil), s.Tabs...) }

type spaceModel struct{ Spaces []spaceEntry }

// selectedSpace is the space holding the active tab, if any.
func (m spaceModel) selectedSpace() (spaceEntry, bool) {
	for _, s := range m.Spaces {
		if s.Selected {
			return s, true
		}
	}
	return spaceEntry{}, false
}

func spaceBadge(name string) rune {
	r, _ := utf8.DecodeRuneInString(name)
	if r == utf8.RuneError {
		return '?'
	}
	return unicode.ToUpper(r)
}

func spaceColor(name string) color.NRGBA {
	h := fnv.New32a()
	h.Write([]byte(name))
	return spacePalette[h.Sum32()%uint32(len(spacePalette))]
}

func newSpace(key, name string, rows []sideRow, active tabs.TabID) spaceEntry {
	s := spaceEntry{Key: key, Name: name, Badge: spaceBadge(name), Color: spaceColor(name), Count: len(rows)}
	for _, r := range rows {
		s.Tabs = append(s.Tabs, r.ID)
		if r.Agent == "" && !r.Worker {
			s.Docs = append(s.Docs, r.Docs...)
		}
		if r.Mark == markNeeds {
			s.Waiting++
		}
		if r.ID == active {
			s.Selected = true
		}
	}
	return s
}

// buildSpaces derives the spaces from a side model built with an empty Filter:
// repo groups in tab order, then Shell for the repo-less tabs. A space with no
// session does not exist.
func buildSpaces(side sideModel, active tabs.TabID) spaceModel {
	var m spaceModel
	for _, g := range side.Groups {
		entry := newSpace(g.Key, g.Name, g.Rows, active)
		entry.Docs = agentlessDocs(side, g.Rows)
		m.Spaces = append(m.Spaces, entry)
	}
	if len(side.Loose) > 0 {
		entry := newSpace(shellSpaceKey, "Shell", side.Loose, active)
		entry.Docs = agentlessDocs(side, side.Loose)
		m.Spaces = append(m.Spaces, entry)
	}
	return m
}

// agentGroup is an agent row's section, in display order.
type agentGroup int

const (
	agentNeeds agentGroup = iota
	agentWorking
	agentIdle
)

// agentRow is one session that has a known agent.
type agentRow struct {
	Docs      []sideDoc
	Agents    []sideAgent
	Hidden    subagents.TrayCounts
	TrayTotal int

	ID       tabs.TabID
	Parent   tabs.TabID
	Worker   bool
	Name     string    // agent name, also the logo key
	Subtitle string    // the running command, else the branch or folder
	Since    time.Time // when its turn began, or when it went idle
	State    agentGroup
	Space    string // the name of the space holding its session
	Mark     mark   // the session's alert mark, for the state dot
	Running  bool
}

type agentsModel struct{ Rows []agentRow }

// buildAgents lists every session with a known agent: Needs you, then Working,
// each in space then tab order, then Idle, the newest first. Build side with an empty Filter.
func buildAgents(side sideModel) agentsModel {
	var by [3][]agentRow
	add := func(space string, rows []sideRow) {
		for _, r := range rows {
			if r.Worker {
				continue
			}
			if r.Agent == "" && !hasWorkerRows(side, r.ID) {
				continue
			}
			st := agentIdle
			switch {
			case r.Mark == markNeeds:
				st = agentNeeds
			case r.Running:
				st = agentWorking
			}
			sub, since := r.Command, r.Since
			if st == agentIdle && r.Title != r.Agent {
				sub = r.Title // the task says more than the last command once it is over
			}
			if st == agentIdle {
				since = r.Idled
			}
			if sub == "" && r.Title != r.Agent {
				sub = r.Title
			}
			if sub == "" {
				sub = r.Detail
			}
			label := space
			if hasWorkerRows(side, r.ID) {
				label = r.Title
				if sub == label {
					sub = ""
				}
			}
			by[st] = append(by[st], agentRow{Docs: r.Docs, Agents: r.Agents, Hidden: r.Hidden, TrayTotal: r.TrayTotal, ID: r.ID, Name: r.Agent, Subtitle: sub, Since: since, State: st,
				Space: label, Mark: r.Mark, Running: r.Running})
		}
	}
	for _, g := range side.Groups {
		add(g.Name, g.Rows)
	}
	add("Shell", side.Loose)
	slices.SortStableFunc(by[agentIdle], func(a, b agentRow) int { return b.Since.Compare(a.Since) }) // no time sorts last
	var children []sideRow
	for _, g := range side.Groups {
		for _, r := range g.Rows {
			if r.Worker {
				children = append(children, r)
			}
		}
	}
	for _, r := range side.Loose {
		if r.Worker {
			children = append(children, r)
		}
	}
	var m agentsModel
	for _, rows := range by {
		if len(children) == 0 {
			m.Rows = append(m.Rows, rows...)
			continue
		}
		for _, r := range rows {
			m.Rows = append(m.Rows, r)
			for _, child := range children {
				if !child.Worker || child.Parent != r.ID {
					continue
				}
				st := agentIdle
				if child.Mark == markNeeds {
					st = agentNeeds
				} else if child.Running {
					st = agentWorking
				}
				m.Rows = append(m.Rows, agentRow{Docs: child.Docs, Agents: child.Agents, Hidden: child.Hidden, TrayTotal: child.TrayTotal, ID: child.ID, Parent: child.Parent, Worker: true, Name: child.Agent, Subtitle: child.Detail, Space: child.Title, State: st, Mark: child.Mark, Running: child.Running, Since: child.Since})
			}
		}
	}
	return m
}

// controlSpaceName uses the same repo membership rule as buildSide/buildSpaces.
// Workspace members also get a space name, although the tab strip excludes them.
func controlSpaceName(loc locEntry) string {
	if loc.cwd == "" || loc.repo == "" {
		return "Shell"
	}
	return loc.repoName
}

func hasWorkerRows(side sideModel, parent tabs.TabID) bool {
	for _, g := range side.Groups {
		for _, r := range g.Rows {
			if r.Worker && r.Parent == parent {
				return true
			}
		}
	}
	for _, r := range side.Loose {
		if r.Worker && r.Parent == parent {
			return true
		}
	}
	return false
}

func agentlessDocs(side sideModel, rows []sideRow) (docs []sideDoc) {
	for _, r := range rows {
		if r.Agent == "" && !r.Worker && !hasWorkerRows(side, r.ID) {
			docs = append(docs, r.Docs...)
		}
	}
	return
}
