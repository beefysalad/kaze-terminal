package ui

import (
	"context"
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/pointer"

	ctl "github.com/beefysalad/kaze-terminal/internal/control"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/resources"
	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

// underRace picks what a layout sweep covers in a -race build. A sweep lays
// frames out on one goroutine, so the race detector learns nothing from its
// other sizes; the same CI job runs all of them without it.
func underRace[T any](all, raced T) T {
	if raceDetector {
		return raced
	}
	return all
}

// overlayScene is what is on screen together; an empty field is nothing.
type overlayScene struct {
	decision string // consent, wrapped, waiting, confirm or failed
	find     string // session or member
	panel    string // agent, report or member
	cards    int
	popover  string // workers, usage or resource
}

func (s overlayScene) String() string {
	var parts []string
	for _, x := range []string{s.decision, s.find, s.panel, s.popover} {
		if x != "" {
			parts = append(parts, x)
		}
	}
	if s.cards > 0 {
		parts = append(parts, fmt.Sprint(s.cards, " cards"))
	}
	return strings.Join(parts, " + ")
}

func (s overlayScene) launch() bool {
	return s.decision == "waiting" || s.decision == "confirm" || s.decision == "failed"
}

// overlayPairs are the pairs in which one side has a control to keep: a
// decision or a find bar against everything else. Cards, panels and popovers
// among themselves hold nothing that must stay reachable. Variants that place
// the same rects are paired once: the report panel and the other launch states
// differ from agent and confirm only in what is written on them, and the
// newest of three cards sits where a lone card would.
func overlayPairs() []overlayScene {
	var all []overlayScene
	for _, d := range []string{"consent", "wrapped", "confirm"} {
		for _, p := range []string{"agent", "member"} {
			all = append(all, overlayScene{decision: d, panel: p})
		}
		all = append(all, overlayScene{decision: d, find: "session"}, overlayScene{decision: d, find: "member", panel: "member"},
			overlayScene{decision: d, cards: 3}, overlayScene{decision: d, popover: "workers"})
	}
	all = append(all,
		overlayScene{decision: "wrapped", panel: "report"}, overlayScene{decision: "consent", cards: 1},
		overlayScene{decision: "waiting", panel: "member"}, overlayScene{decision: "failed", panel: "member"},
		overlayScene{decision: "wrapped", popover: "usage"}, overlayScene{decision: "wrapped", popover: "resource"})
	for _, p := range []string{"", "agent", "member"} {
		all = append(all, overlayScene{find: "session", panel: p, cards: 3})
	}
	all = append(all, overlayScene{find: "member", panel: "member", cards: 3}, overlayScene{find: "member", panel: "member", cards: 1})
	for _, o := range []string{"workers", "usage", "resource"} {
		all = append(all, overlayScene{find: "session", popover: o}, overlayScene{find: "member", panel: "member", popover: o})
	}
	return all
}

type overlayRig struct {
	t         *testing.T
	win       *window
	r         input.Router
	a, m1, m2 *tabs.Tab
	ks        map[tabs.TabID]subagents.Key
	toasts    []toast
	w, h      int
	req       *controlWorkerRequest
	heights   map[int]int // the newest card's height, by how many are listed
}

func newOverlayRig(t *testing.T, mode string) *overlayRig {
	win, _, _, a, b, m1, m2 := memberWindow(t)
	win.opt.Config.SidebarMode, win.opt.Config.Motion = mode, "off"
	g := &overlayRig{t: t, win: win, a: a, m1: m1, m2: m2, ks: map[tabs.TabID]subagents.Key{}}
	win.liveMgr.Store(win.mgr)
	for _, tab := range []*tabs.Tab{a, m1} {
		ks := dockAgents(t, win, tab.ID, 1, "look around the code")
		g.ks[tab.ID] = ks[0]
		win.closeDockTab(tab.ID, 0)
	}
	for i := range 5 {
		w, err := win.mgr.NewOpts(tabs.StartOpts{Role: "worker", Parent: b.ID, Background: true, Title: fmt.Sprint("worker ", i)})
		if err != nil {
			t.Fatal(err)
		}
		if win.workers == nil {
			win.workers = map[tabs.TabID]*worker{}
		}
		win.workers[w.ID] = &worker{parent: b.ID, started: time.Now()}
	}
	snap := resources.Snapshot{}
	for i := range 8 {
		snap.Rows = append(snap.Rows, resources.Row{ID: i + 1, Name: "session"})
	}
	win.resources = newResourceWork(func(time.Time, []resources.Root, bool) resources.Snapshot { return snap }, func() {})
	win.resources.snapshot = snap
	win.acct = notify.Usage{FiveHour: &notify.Window{Pct: 40, Resets: 1 << 40}, Week: &notify.Window{Pct: 80, Resets: 1 << 40}}
	other := openIn(t, win, osPath("/code/gamma/c"))
	win.mgr.SetActive(a.ID)
	for _, tab := range []*tabs.Tab{other, b, m2} {
		win.onNotify(notify.Msg{Tab: int(tab.ID), Kind: notify.KindNeeds, Reason: "approve"})
	}
	win.drainAlerts(time.Unix(1000, 0))
	g.toasts = append(g.toasts, win.alerts.toasts...)
	if len(g.toasts) != 3 {
		t.Fatalf("%d alerts", len(g.toasts))
	}
	return g
}

func (g *overlayRig) draw() { sizedFrame(g.t, g.win, &g.r, g.w, g.h) }

// tab is the session the scene shows: a launch banner belongs to a member.
func (g *overlayRig) tab(s overlayScene) *tabs.Tab {
	if s.launch() {
		return g.m1
	}
	return g.a
}

func (g *overlayRig) consent(tab tabs.TabID, wrapped bool) {
	title := "t1 wants a worker"
	if wrapped {
		title = "t1 (Claude Code) wants to start a Claude Code (reviewer) worker in a folder with a rather long name that wraps"
	}
	g.req = &controlWorkerRequest{ctx: context.Background(), req: ctl.Request{Op: "spawn", From: "t1", Agent: "claude", Task: "review"}, done: make(chan ctl.Reply, 1)}
	if g.win.consent.pending == nil {
		g.win.consent.pending = map[tabs.TabID]*workerConsent{}
	}
	g.win.consent.pending[tab] = &workerConsent{request: g.req, deadline: time.Now().Add(time.Hour), title: title,
		task: "Review the terminal", question: "Allow workers from t1 for this run?", allow: "Allow for this session"}
	g.win.consent.cache = consentDrawKey{}
}

func (g *overlayRig) launch(state string) {
	m := g.win.runs[1].members[0]
	m.hideBanner = false
	m.run = workspaces.TabRun{Line: "npm run dev -- --port 3000", Err: "The folder of this tab no longer exists on this computer"}
	switch state {
	case "waiting":
		m.run.State = workspaces.Waiting
	case "confirm":
		m.run.State, m.run.DepReady = workspaces.NeedsConfirmation, true
	case "failed":
		m.run.State = workspaces.Failed
	}
}

// set puts the window into the scene, from a clean one.
func (g *overlayRig) set(s overlayScene) {
	win := g.win
	win.closeFind(false)
	win.stat.workers.open, win.stat.hover = false, grpNone
	win.consent.pending = nil
	win.consent.hits = win.consent.hits[:0]
	g.launch("")
	win.dock.by = nil
	win.dropDockKeys()
	win.alerts.toasts = win.alerts.toasts[:0]
	tab := g.tab(s)
	win.mgr.SetActive(tab.ID)
	switch s.panel {
	case "agent", "report":
		win.openDock(tab.ID, g.ks[tab.ID])
		if s.panel == "report" {
			d := win.dockOf(tab.ID)
			d.tab, d.picked = dockReport, true
		}
	case "member":
		member := g.m2
		if tab == g.a {
			member = g.m1
		}
		win.openDockMember(tab.ID, member.ID)
	}
	g.draw()
	switch s.decision {
	case "consent", "wrapped":
		g.consent(tab.ID, s.decision == "wrapped")
	case "":
	default:
		g.launch(s.decision)
	}
	switch s.find {
	case "session":
		win.openFind()
	case "member":
		win.dockFocusMember(true)
		g.draw()
		win.openFind()
		if !win.find.member {
			g.t.Fatalf("%v: find is not the member's", s)
		}
	}
	// Newest last: what an earlier scene's visit cleared comes back.
	win.alerts.toasts = append(win.alerts.toasts[:0], g.toasts[:s.cards]...)
	switch s.popover {
	case "workers":
		win.stat.workers.open = true
	case "usage":
		win.stat.hover = grpUsage
	case "resource":
		win.stat.hover = grpMem
	}
	g.draw()
	g.draw()
}

func (g *overlayRig) pointer(kind pointer.Kind, p image.Point) {
	e := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: at(p)}
	if kind == pointer.Press {
		e.Buttons = pointer.ButtonPrimary
	}
	g.r.Queue(e)
	if kind == pointer.Press {
		g.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(p)})
	}
	g.draw()
}

func (g *overlayRig) decisionHits(s overlayScene) (body image.Rectangle, buttons []bannerHit) {
	var hits []bannerHit
	switch {
	case s.decision == "":
		return
	case s.launch():
		hits = g.win.wsr.hits
	default:
		hits = g.win.consent.hits
	}
	for _, h := range hits {
		if h.kind == bannerBody {
			body = h.rect
		} else {
			buttons = append(buttons, h)
		}
	}
	return body, append([]bannerHit(nil), buttons...)
}

// press presses a decision button and reports what answered: "" when the
// button's own action did.
func (g *overlayRig) press(s overlayScene, h bannerHit) string {
	win := g.win
	p := h.rect.Min.Add(h.rect.Size().Div(2))
	if win.stat.workers.open && !win.stat.workers.fade.blank {
		// The popover is a menu: a press outside it only closes it.
		if !p.In(win.stat.workers.box) {
			g.pointer(pointer.Press, p)
			if win.stat.workers.open {
				return "the popover stayed open"
			}
			g.draw()
		} else {
			win.stat.workers.open = false
			g.draw()
		}
	}
	if s.launch() {
		m := win.runs[1].members[0]
		was := m.run.State
		g.pointer(pointer.Press, p)
		reached := m.run.State != was || m.hideBanner
		g.launch(s.decision)
		win.mgr.SetActive(g.m1.ID)
		g.draw()
		if !reached {
			return "no action"
		}
		return ""
	}
	on := win.orchestratorEnabled
	win.orchestratorEnabled = false // Allow then answers without starting anything
	g.pointer(pointer.Press, p)
	win.orchestratorEnabled = on
	got := "no action"
	select {
	case reply := <-g.req.done:
		denied := reply.Error != nil && reply.Error.Code == "consent_denied"
		if denied == (h.kind == bannerShell) {
			got = ""
		} else {
			got = "the other button answered"
		}
	default:
	}
	win.consent.allowed = nil
	g.consent(g.tab(s).ID, s.decision == "wrapped")
	g.draw()
	return got
}

// cardHeight is the newest card's height at the rig's width, measured in a
// window tall enough for it; 0 in one too narrow for cards.
func (g *overlayRig) cardHeight(n int) int {
	if h, ok := g.heights[n]; ok {
		return h
	}
	hgt := g.h
	g.h = 720
	g.set(overlayScene{cards: n})
	h := 0
	if len(g.win.ui.toastHits) > 0 {
		h = g.win.ui.toastHits[0].rect.Dy()
	}
	g.h = hgt
	if g.heights == nil {
		g.heights = map[int]int{}
	}
	g.heights[n] = h
	return h
}

// roomFor is whether a card h high fits in the sheet clear of the decision and
// the find bar: under the strip, over the status bar, the panel's content
// included.
func (g *overlayRig) roomFor(h int, decision, bar image.Rectangle) bool {
	top, end := g.win.strip.rect.Max.Y, g.h-statusDp-cardMarginDp
	if !decision.Empty() {
		top = max(top, decision.Max.Y)
	}
	if bar.Empty() {
		return end-(top+8) >= h
	}
	above := bar.Min.Y - 8 - (top + 8)
	below := end - (max(top, bar.Max.Y-6) + 8)
	return max(above, below) >= h
}

func (g *overlayRig) check(p *problems, s overlayScene, at string) {
	win := g.win
	sheet := image.Rect(0, 0, g.w, g.h-statusDp)
	body, buttons := g.decisionHits(s)
	bar := win.find.hits.bar
	var cards []image.Rectangle
	for _, c := range win.ui.toastHits {
		cards = append(cards, c.rect)
	}
	if s.cards > 0 && len(cards) == 0 {
		// Measuring draws another scene, so set this one up again.
		if h, ok := g.heights[s.cards]; ok && h > 0 && g.roomFor(h, body, bar) {
			p.add(s.String()+": no card where one fits", "%s: %d high, decision %v, bar %v", at, h, body, bar)
		}
	}
	var menu image.Rectangle
	if win.stat.workers.open {
		menu = win.stat.workers.box
	}
	if s.decision != "" {
		want := 2
		if s.decision == "waiting" || s.decision == "failed" {
			want = 1
		}
		if len(buttons) != want {
			p.add(s.String()+": decision not drawn", "%s: %d buttons", at, len(buttons))
			return
		}
	}
	// A menu the user opened may lie over a decision or a find bar only
	// where it has no room for a row and Stop all workers below them.
	held := 0
	for _, r := range []image.Rectangle{body, bar} {
		if !r.Empty() && r.Min.X < menu.Max.X && menu.Min.X < r.Max.X {
			held = max(held, r.Max.Y)
		}
	}
	room := win.statusRect(grpWorkers).Min.Y - 2*8 - held
	menuFits := !menu.Empty() && held > 0 && room >= 2*12+42+32
	if menuFits && (menu.Overlaps(body) || menu.Overlaps(bar)) {
		p.add(s.String()+": popover over a decision or find bar", "%s: %v over %v / %v", at, menu, body, bar)
	}
	for _, c := range cards {
		if c.Overlaps(body) {
			p.add(s.String()+": card over the decision", "%s: %v and %v", at, c, body)
		}
		if c.Overlaps(bar) {
			p.add(s.String()+": card over the find bar", "%s: %v and %v", at, c, bar)
		}
		if !c.In(sheet) {
			p.add(s.String()+": card outside", "%s: %v", at, c)
		}
	}
	if s.find != "" {
		h := win.find.hits
		p.within(s.String()+": find bar", at, h.bar, sheet)
		if h.bar.Overlaps(body) {
			p.add(s.String()+": find bar and decision overlap", "%s: %v and %v", at, h.bar, body)
		}
		p.within(s.String()+": find field", at, h.field, sheet)
		for _, c := range []struct {
			r  image.Rectangle
			id int
		}{{h.caseBtn, findBtnCase}, {h.prev, findBtnPrev}, {h.next, findBtnNext}, {h.close, findBtnClose}} {
			if c.r.Empty() {
				if c.id == findBtnClose {
					p.add(s.String()+": no find close", "%s", at)
				}
				continue
			}
			p.within(s.String()+": find button", at, c.r, sheet)
			centre := c.r.Min.Add(c.r.Size().Div(2))
			if centre.In(menu) {
				continue // the menu has no room elsewhere; reported above if it had
			}
			win.find.hover = findBtnNone
			g.pointer(pointer.Move, centre)
			if !menu.Empty() {
				continue // the menu takes the pointer until it closes
			}
			if win.find.hover != c.id {
				p.add(s.String()+": find button not reached", "%s: %v", at, c.r)
			}
		}
		if s.popover == "workers" {
			win.stat.workers.open = false
			g.draw()
			g.draw()
			g.pointer(pointer.Move, h.close.Min.Add(h.close.Size().Div(2)))
			if win.find.hover != findBtnClose {
				p.add(s.String()+": find close not reached once the popover is gone", "%s", at)
			}
		}
	}
	for _, h := range buttons {
		if win.stat.workers.fade.blank || s.popover != "workers" {
		} else if !win.stat.workers.open {
			win.stat.workers.open = true
			g.draw()
			g.draw()
		}
		p.within(s.String()+": decision button", at, h.rect, sheet)
		for _, c := range cards {
			if c.Overlaps(h.rect) {
				p.add(s.String()+": decision button under a card", "%s", at)
			}
		}
		if h.rect.Overlaps(bar) {
			p.add(s.String()+": decision button under the find bar", "%s: %v and %v", at, h.rect, bar)
		}
		if got := g.press(s, h); got != "" {
			p.add(fmt.Sprintf("%s: press on button %d: %s", s, h.kind, got), "%s: %v", at, h.rect)
		}
	}
}

// Every pair of overlays that can be up together keeps each decision and find
// control in sight and in reach.
func TestOverlayPairs(t *testing.T) {
	var p problems
	// What the overlays can see is the sheet's width. These give one of each
	// kind: compact find bar (274), wrapped banner (400, 452), in between (514)
	// and wide (714, 972), over the full sidebar, the rail and no sidebar.
	type window struct {
		mode string
		w    int
	}
	windows := underRace(
		[]window{{"full", 560}, {"rail", 480}, {"hidden", 480}, {"full", 800}, {"full", 1000}, {"hidden", 1000}},
		[]window{{"full", 560}, {"hidden", 480}})
	heights := underRace([]int{320, 340, 370, 400, 480, 720}, []int{320, 480})
	for _, v := range windows {
		g := newOverlayRig(t, v.mode)
		for _, h := range heights {
			g.w, g.h = v.w, h
			g.heights = nil
			g.cardHeight(1)
			g.cardHeight(3)
			for _, s := range overlayPairs() {
				g.set(s)
				g.check(&p, s, fmt.Sprintf("%s %dx%d", v.mode, v.w, h))
			}
		}
	}
	p.report(t)
}

// A card left out for want of room shows once there is room again, and the
// window asks for no frames while it waits.
func TestCardLeftOutReturns(t *testing.T) {
	g := newOverlayRig(t, "full")
	g.w, g.h = 480, 320
	s := overlayScene{decision: "wrapped", find: "session", panel: "agent", cards: 1}
	g.set(s)
	if n := len(g.win.ui.toastHits); n != 0 {
		t.Fatalf("%d cards where none fits: %v", n, g.win.ui.toastHits[0].rect)
	}
	// With motion on and time passing, its fade never starts over. A second
	// apart, the only wakes left are timers ahead of the clock.
	g.win.opt.Config.Motion = "full"
	for i := range 4 {
		now := time.Unix(int64(1000+i), 0)
		gtx := pageContext(g.w, g.h)
		gtx.Source, gtx.Now = g.r.Source(), now
		g.r.WakeupTime() // reading it clears it
		if err := g.win.frame(gtx); err != nil {
			t.Fatal(err)
		}
		g.r.Frame(gtx.Ops)
		if at, ok := g.r.WakeupTime(); i > 0 && ok && !at.After(now) {
			t.Fatalf("frame %d with a card left out asks for another at once", i)
		}
	}
	g.win.opt.Config.Motion = "off"
	g.h = 720
	g.draw()
	g.draw()
	if len(g.win.ui.toastHits) != 1 {
		t.Fatalf("%d cards once there is room", len(g.win.ui.toastHits))
	}
}

// A member's find bar low in the window leaves room above it: the card goes
// there when that holds it, and both it and the bar answer their own presses.
func TestCardAroundMemberFind(t *testing.T) {
	var p problems
	s := overlayScene{panel: "member", find: "member", cards: 1}
	widths := underRace([]int{480, 560, 800, 1000}, []int{800})
	heights := underRace([]int{365, 370, 375, 380, 385, 390}, []int{370})
	g := newOverlayRig(t, "full")
	shown := 0
	for _, w := range widths {
		g.w = w
		g.heights = nil
		high := g.cardHeight(1)
		for _, h := range heights {
			g.h = h
			g.set(s)
			win := g.win
			at, bar := fmt.Sprintf("%dx%d", w, h), win.find.hits.bar
			if len(win.ui.toastHits) == 0 {
				if high > 0 && g.roomFor(high, image.Rectangle{}, bar) {
					p.add("no card where one fits", "%s: %d high, bar %v", at, high, bar)
				}
				continue
			}
			shown++
			card := win.ui.toastHits[0]
			if card.rect.Overlaps(bar) || !card.rect.In(image.Rect(0, 0, w, h-statusDp)) {
				p.add("card over the bar or outside", "%s: %v, bar %v", at, card.rect, bar)
			}
			var open image.Rectangle
			for _, x := range win.alerts.texts {
				if x.s == "Open session" {
					open = x.r
				}
			}
			g.pointer(pointer.Press, open.Min.Add(open.Size().Div(2)))
			if got := win.mgr.Active().ID; open.Empty() || got != card.id {
				p.add("Open session not reached", "%s: %v, shown tab %d", at, open, got)
			}
			g.set(s)
			card = win.ui.toastHits[0]
			g.pointer(pointer.Press, card.closeRect.Min.Add(card.closeRect.Size().Div(2)))
			if len(win.alerts.toasts) != 0 || win.mgr.Active().ID != g.a.ID {
				p.add("close not reached", "%s: %v", at, card.closeRect)
			}
			g.set(s)
			x := win.find.hits.close
			g.pointer(pointer.Press, x.Min.Add(x.Size().Div(2)))
			if win.find.open {
				p.add("find close not reached", "%s: %v", at, x)
			}
		}
	}
	p.report(t)
	if shown == 0 {
		t.Fatal("no card was shown beside the member's find bar")
	}
}
