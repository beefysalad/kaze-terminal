package ui

import (
	"image"
	"reflect"
	"testing"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/op"

	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

func idleRowsN(n int) []agentRow {
	rows := []agentRow{{ID: 100, State: agentWorking, Running: true}}
	for i := 1; i <= n; i++ {
		rows = append(rows, agentRow{ID: tabs.TabID(i), State: agentIdle})
	}
	return rows
}

func shownIDs(v agentsView) (ids []tabs.TabID) {
	for _, r := range v.Rows {
		ids = append(ids, r.ID)
	}
	return ids
}

func TestIdleTimeStartsWhenTheTurnEnds(t *testing.T) {
	win, _ := sideWindow(t, true)
	id := openIn(t, win, osPath("/code/alpha/one")).ID
	at := func(k notify.Kind, sec int64) time.Time {
		win.noteAgent(notify.Msg{Kind: k}, id, 0)
		win.noteTurn(id, k, time.Unix(sec, 0))
		return win.agents[id].idled
	}
	for _, s := range []struct {
		k    notify.Kind
		sec  int64
		want int64 // 0 for none
	}{
		{notify.KindSession, 10, 10},
		{notify.KindPrompt, 20, 0},
		{notify.KindNeeds, 30, 30},
		{notify.KindDone, 40, 40},
		{notify.KindNeeds, 50, 40}, // the reminder after a finished turn does not restart the clock
		{notify.KindPrompt, 60, 0},
		{notify.KindInterrupt, 70, 70},
	} {
		got := at(s.k, s.sec)
		if s.want == 0 && !got.IsZero() || s.want != 0 && !got.Equal(time.Unix(s.want, 0)) {
			t.Fatalf("after %v at %d: idle since %v, want %d", s.k, s.sec, got, s.want)
		}
	}
}

func TestIdleAgentsNewestFirst(t *testing.T) {
	row := func(id tabs.TabID, title string, at int64) sideRow {
		r := sideRow{ID: id, Agent: "claude", Title: title, Command: "/go"}
		if at > 0 {
			r.Idled = time.Unix(at, 0)
		}
		return r
	}
	side := sideModel{Groups: []sideGroup{
		{Key: "a", Name: "alpha", Rows: []sideRow{row(1, "old", 10), row(2, "found by process", 0)}},
		{Key: "b", Name: "beta", Rows: []sideRow{row(3, "new", 30), row(4, "mid", 20)}},
	}}
	rows := buildAgents(side).Rows
	if got := shownIDs(agentsView{Rows: rows}); !reflect.DeepEqual(got, []tabs.TabID{3, 4, 1, 2}) {
		t.Fatalf("idle order %v, want newest first and no time last", got)
	}
	if r := rows[0]; r.Subtitle != "new" || r.Space != "beta" || !r.Since.Equal(time.Unix(30, 0)) {
		t.Fatalf("idle row %+v, want its title, its space and when it went idle", r)
	}
}

func TestIdleListShowsThreeThenTheRest(t *testing.T) {
	for _, tc := range []struct {
		name   string
		n      int
		st     sideState
		edit   func([]agentRow)
		want   []tabs.TabID // idle ones
		hidden int
		toggle bool
	}{
		{name: "three", n: 3, want: []tabs.TabID{1, 2, 3}},
		{name: "never one more", n: 4, want: []tabs.TabID{1, 2, 3, 4}},
		{name: "seven", n: 7, want: []tabs.TabID{1, 2, 3}, hidden: 4, toggle: true},
		{name: "all open", n: 7, st: sideState{idleAll: true}, want: []tabs.TabID{1, 2, 3, 4, 5, 6, 7}, toggle: true},
		{name: "filter", n: 7, st: sideState{filter: "x", idleFolded: true}, want: []tabs.TabID{1, 2, 3, 4, 5, 6, 7}},
		{name: "shown stays", n: 7, st: sideState{shown: 6}, want: []tabs.TabID{1, 2, 3, 6}, hidden: 3, toggle: true},
		{name: "finished, documents and running subagents stay", n: 8, edit: func(r []agentRow) {
			r[5].Mark = markDone
			r[6].Docs = []sideDoc{{ID: 1}}
			r[7].Agents = []sideAgent{{State: subagents.Running}}
			r[8].Agents = []sideAgent{{State: subagents.Done}}
		}, want: []tabs.TabID{1, 2, 3, 5, 6, 7}, hidden: 2, toggle: true},
		{name: "folded", n: 7, st: sideState{idleFolded: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := idleRowsN(tc.n)
			if tc.edit != nil {
				tc.edit(rows)
			}
			v := shownAgents(rows, tc.st)
			if got := shownIDs(v)[1:]; !(len(got) == 0 && len(tc.want) == 0) && !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("idle rows %v, want %v", got, tc.want)
			}
			if v.Hidden != tc.hidden || v.Toggle != tc.toggle || v.Counts[agentIdle] != tc.n {
				t.Fatalf("hidden %d toggle %v count %d, want %d %v %d", v.Hidden, v.Toggle, v.Counts[agentIdle], tc.hidden, tc.toggle, tc.n)
			}
		})
	}
}

func TestFoldedIdleKeepsLiveWorkersAndSaysWhatFinished(t *testing.T) {
	rows := []agentRow{
		{ID: 1, State: agentIdle, Mark: markDone},
		{ID: 2, State: agentIdle}, {ID: 20, Parent: 2, Worker: true, State: agentNeeds, Mark: markNeeds},
		{ID: 3, State: agentIdle}, {ID: 30, Parent: 3, Worker: true, State: agentIdle},
	}
	v := shownAgents(rows, sideState{idleFolded: true})
	if got := shownIDs(v); !reflect.DeepEqual(got, []tabs.TabID{2, 20}) {
		t.Fatalf("folded rows %v, want the parent whose worker needs the owner", got)
	}
	if !v.Unseen {
		t.Fatal("the folded heading does not say a finished agent is hidden")
	}
	if shownAgents(rows, sideState{}).Unseen {
		t.Fatal("an open group needs no dot on its heading")
	}
}

func TestIdleGroupSpanMatchesWhatIsDrawn(t *testing.T) {
	g := pageContext(sidebarW, 900)
	m := sideModel{Spaces: []spaceEntry{{Key: "a", Name: "alpha"}}, Agents: idleRowsN(7)}
	base := sideAgentHeadH + sideAgentPad + sideAgentLabelH + sideAgentRowH + sideIdleHeadH
	for _, tc := range []struct {
		st   sideState
		want int
	}{
		{sideState{}, base + 4*sideIdleRowH},
		{sideState{idleAll: true}, base + 8*sideIdleRowH},
		{sideState{idleFolded: true}, base},
	} {
		if got := agentsSpanState(g, m.Agents, tc.st); got != tc.want {
			t.Fatalf("%+v: span %d, want %d", tc.st, got, tc.want)
		}
		h := newChrome().layoutSidebar(g, m, tc.st, image.Pt(sidebarW, 900))
		low := h.idleHead.Max.Y
		for _, r := range h.rows {
			low = max(low, r.rect.Max.Y)
		}
		low = max(low, h.idleMore.Max.Y)
		if want := h.list.Max.Y - sideAgentPad; low != want {
			t.Fatalf("%+v: the last line ends at %d, want %d", tc.st, low, want)
		}
	}
}

func TestIdleGroupClicks(t *testing.T) {
	win, r, ts := spacesWindow(t)
	for i := range 6 {
		tab := openIn(t, win, osPath("/code/alpha/more"))
		setAgent(win, tab.ID, agentState{claude: true, idled: time.Unix(int64(900-i), 0)})
	}
	win.mgr.SetActive(ts["a1"].ID) // the shown session would always show its row
	sideFrame(t, win, r)
	if n := len(win.side.hits.rows); n != 3 {
		t.Fatalf("%d idle rows, want 3", n)
	}
	click := func(rect image.Rectangle, want int) {
		t.Helper()
		if rect.Empty() {
			t.Fatal("nothing to click")
		}
		sideClick(win, r, rect, pointer.ButtonPrimary)
		sideFrame(t, win, r)
		sideFrame(t, win, r)
		if n := len(win.side.hits.rows); n != want {
			t.Fatalf("%d idle rows, want %d", n, want)
		}
	}
	click(win.side.hits.idleMore, 6)
	click(win.side.hits.idleMore, 3)
	click(win.side.hits.idleHead, 0)
	click(win.side.hits.idleHead, 3)
}

func TestIdleGroupStillFrameAllocatesNothing(t *testing.T) {
	win, r, _ := spacesWindow(t)
	for i := range 7 {
		setAgent(win, openIn(t, win, osPath("/code/beta/more")).ID, agentState{claude: true, idled: time.Unix(int64(900-i), 0)})
	}
	sideFrame(t, win, r)
	var ops op.Ops
	g := pageContext(1000, 900)
	g.Ops = &ops
	draw := func() { ops.Reset(); win.drawSide(g, image.Rect(0, 42, 260, 868)) }
	for range 10 {
		draw()
	}
	if n := testing.AllocsPerRun(100, draw); n != 0 {
		t.Fatalf("an unchanged idle list allocates %g", n)
	}
}

func TestAgentAgeInDays(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	for d, want := range map[time.Duration]string{47 * time.Hour: "47h", 48 * time.Hour: "2d", 200 * time.Hour: "8d"} {
		if got := agentAge(now, now.Add(-d)); got != want {
			t.Fatalf("%v is %q, want %q", d, got, want)
		}
	}
}

func TestFoldedIdleMarksAFinishedWorker(t *testing.T) {
	rows := []agentRow{{ID: 1, State: agentIdle}, {ID: 2, Worker: true, Parent: 1, State: agentIdle, Mark: markDone}}
	if !shownAgents(rows, sideState{idleFolded: true}).Unseen {
		t.Fatal("a worker finished behind the folded heading without a mark on it")
	}
}

// Only the ages that are drawn, as they read, rebuild the sidebar.
func TestAgesFollowWhatIsDrawn(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	at := func(ages ...time.Duration) (rows []agentRow) {
		for i, d := range ages {
			rows = append(rows, agentRow{ID: tabs.TabID(i + 1), State: agentIdle, Since: now.Add(-d)})
		}
		return rows
	}
	m := time.Minute
	many := at(5*m, 6*m, 7*m, 8*m, 9*m)
	hours := at(3*time.Hour, 72*time.Hour)
	young := at(80*time.Hour, 80*time.Hour, 80*time.Hour, 8*m, 9*m) // only the last two change, and they are hidden
	for _, tc := range []struct {
		name    string
		rows    []agentRow
		st      sideState
		after   time.Duration
		changes bool
	}{
		{"minutes", many, sideState{}, m, true},
		{"folded", many, sideState{idleFolded: true}, m, false},
		{"hours and days", hours, sideState{}, m, false},
		{"an hour on", hours, sideState{}, time.Hour, true},
		{"behind N more", young, sideState{}, m, false},
		{"all shown", young, sideState{idleAll: true}, m, true},
		{"filtered", young, sideState{filter: "a"}, m, true},
		{"one past the first few is drawn", young[:4], sideState{}, m, true},
	} {
		if got := agentAges(now, tc.rows, tc.st) != agentAges(now.Add(tc.after), tc.rows, tc.st); got != tc.changes {
			t.Errorf("%s: changed %v, want %v", tc.name, got, tc.changes)
		}
	}
	if n := testing.AllocsPerRun(20, func() { agentAges(now, many, sideState{}) }); n != 0 {
		t.Errorf("the key allocates %g", n)
	}
}

// The rail draws no ages, so a minute passing does not redraw it.
func TestTheRailIgnoresAges(t *testing.T) {
	for _, mode := range []sideMode{sideFull, sideRail} {
		win, r, ts := spacesWindow(t)
		now := time.Unix(1000, 0)
		setAgent(win, ts["a1"].ID, agentState{claude: true, idled: now})
		win.setSideMode(mode)
		sideFrame(t, win, r)
		w := 260
		if mode == sideRail {
			w = railW
		}
		var ops op.Ops
		g := pageContext(1000, 900)
		g.Ops = &ops
		draw := func(at time.Time) uint64 {
			ops.Reset()
			g.Now = at
			win.drawSide(g, image.Rect(0, 42, w, 868))
			return win.side.cache.draws
		}
		draw(now.Add(50 * time.Second))
		before := draw(now.Add(50 * time.Second))
		if redrew := draw(now.Add(70*time.Second)) != before; redrew != (mode == sideFull) {
			t.Errorf("mode %v: redrew %v across a minute", mode, redrew)
		}
	}
}
