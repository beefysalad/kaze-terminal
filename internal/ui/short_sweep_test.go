package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"

	ctl "github.com/beefysalad/kaze-terminal/internal/control"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/resources"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

var (
	shortHeights = []int{320, 340, 360, 400, 480, 600}
	shortWidths  = []int{480, 560, 675, 800, 1000}
	sideModes    = []string{"full", "rail", "hidden"}
)

// problems gathers a sweep's failures, one line per kind with where it was
// first seen and how often, so a whole sweep reads at once.
type problems struct {
	first map[string]string
	n     map[string]int
}

func (p *problems) add(kind, format string, args ...any) {
	if p.first == nil {
		p.first, p.n = map[string]string{}, map[string]int{}
	}
	if p.n[kind]++; p.n[kind] == 1 {
		p.first[kind] = fmt.Sprintf(format, args...)
	}
}

func (p *problems) report(t *testing.T) {
	t.Helper()
	var kinds []string
	for k := range p.n {
		kinds = append(kinds, k)
	}
	slices.Sort(kinds)
	for _, k := range kinds {
		t.Errorf("%s (%d times): first %s", k, p.n[k], p.first[k])
	}
}

// within checks that r is drawn and wholly inside clip.
func (p *problems) within(kind, at string, r, clip image.Rectangle) {
	if r.Empty() || !r.In(clip) {
		p.add(kind, "%s: %v is not inside %v", at, r, clip)
	}
}

// Every surface of the main window keeps its content in a short window.
func TestShortWindowSurfaces(t *testing.T) {
	var p problems
	for _, mode := range sideModes {
		win, _, r, a, b, m1, _ := memberWindow(t)
		win.opt.Config.SidebarMode, win.opt.Config.Motion = mode, "off"
		ks := dockAgents(t, win, a.ID, 4, "look around the code")
		win.onNotify(notify.Msg{Tab: int(a.ID), Kind: notify.KindAgentStop, Session: "s", AgentID: ks[3].ID, Report: "done"})
		win.onNotify(notify.Msg{Tab: int(b.ID), Kind: notify.KindNeeds, Reason: "approve"})
		win.openReportDoc(a.ID, "report", "# Report\n\n"+strings.Repeat("a line of the report\n\n", 30))
		win.hideDoc()
		for _, hgt := range shortHeights {
			for _, w := range shortWidths {
				size := image.Pt(w, hgt)
				at := fmt.Sprintf("%s %v", mode, size)
				draw := func() { sizedFrame(t, win, r, w, hgt); sizedFrame(t, win, r, w, hgt) }
				shown := func(state string) {
					at := at + " " + state
					if x := win.strip.lay; len(x.Tabs) == 0 || x.ViewW <= 0 {
						p.add("strip: no tab", "%s", at)
					}
					side := image.Rectangle{Min: win.side.at, Max: image.Pt(win.side.at.X+win.side.w, win.stat.y)}
					h := &win.side.hits
					move := func(r image.Rectangle) image.Rectangle { return r.Add(win.side.at) }
					switch {
					case win.side.w == 0:
					case !h.plus.Empty() || len(h.spaces) > 0: // the full sidebar; a narrow window has the rail
						list := move(h.list)
						n := 0
						for _, x := range h.spaces {
							if q := move(x.rect); q.Dy() == sideSpaceH && q.In(list) {
								n++
							}
						}
						for _, x := range h.agents {
							if q := move(x.rect); q.Dy() >= sideAgentRowH && q.In(list) {
								n++
							}
						}
						if n == 0 {
							p.add("sidebar: no whole row in the list", "%s: list %v", at, list)
						}
						p.within("sidebar: list", at, list, side)
						p.within("sidebar: plus", at, move(h.plus), side)
						p.within("sidebar: search", at, move(h.search), side)
						if len(h.runs) == 0 {
							p.add("sidebar: no workspace run", "%s", at)
						}
						for _, x := range h.runs {
							p.within("sidebar: run", at, move(x.rect), side)
						}
						for _, x := range h.members {
							p.within("sidebar: member", at, move(x.rect), side)
						}
					default:
						list := move(h.list)
						n := 0
						for _, x := range h.rows {
							if q := move(x.rect); q.Dy() == railTile && q.In(list) {
								n++
							}
						}
						if n == 0 {
							p.add("rail: no whole tile", "%s: list %v", at, list)
						}
						for _, x := range h.members {
							p.within("rail: member", at, move(x.rect), side)
						}
					}
				}
				rows := func(state string, least int) {
					s := win.mgr.Active().Session
					s.Lock()
					_, n := s.Screen().Size()
					s.Unlock()
					if n < least {
						p.add("terminal: "+state+": too few rows", "%s: %d", at, n)
					}
				}

				// The terminal alone.
				win.closeBoard()
				win.hideDoc()
				win.mgr.SetActive(a.ID)
				win.closeDock(a.ID)
				draw()
				shown("terminal")
				rows("closed", dockMinRows)

				// The panel on a finished agent, a running one and a member.
				for _, state := range []string{"report", "activity", "member"} {
					switch state {
					case "report":
						win.openDock(a.ID, ks[3])
					case "activity":
						win.openDock(a.ID, ks[0])
					case "member":
						win.openDockMember(a.ID, m1.ID)
					}
					draw()
					d := &win.dock.hits
					if d.panel.Empty() {
						p.add("dock: hidden", "%s %s", at, state)
						continue
					}
					if len(win.ui.toastHits) == 0 {
						p.add("alerts: no card with the panel open", "%s %s", at, state)
					}
					shown("dock " + state)
					rows("dock", dockShortRows)
					kind := "dock " + state + ": "
					if len(d.tabs) == 0 {
						p.add(kind+"no tab", "%s", at)
					}
					for _, x := range d.tabs {
						p.within(kind+"tab", at, x.rect, d.row)
					}
					p.within(kind+"tab row", at, d.row, d.panel)
					p.within(kind+"hide", at, d.hide, d.row)
					if state == "member" {
						if win.dock.rows < 2 {
							p.add(kind+"no member terminal", "%s: %d rows", at, win.dock.rows)
						}
						continue
					}
					p.within(kind+"sub-header", at, d.header, d.panel)
					p.within(kind+"body", at, d.body, d.panel)
					if d.body.Dy() < 24 {
						p.add(kind+"body under a line", "%s: %v", at, d.body)
					}
					for _, c := range []image.Rectangle{d.actTab, d.repTab, d.copy, d.modeRead, d.modeEvery, d.reader, d.expand} {
						if !c.Empty() {
							p.within(kind+"button", at, c, d.panel)
						}
					}
				}
				win.closeDock(a.ID)

				// The board: its list and, when wide, the preview.
				win.openBoard(a.ID)
				win.boardSelect(ks[0])
				draw()
				sheet := boardClipAt(win, hgt)
				if len(wholeRows(win, sheet)) == 0 {
					p.add("board: no whole row", "%s", at)
				}
				if bd := &win.board; bd.wide {
					p.within("board preview: card", at, bd.preview, sheet)
					p.within("board preview: open in session", at, bd.openIn, bd.preview)
					if h := bd.prevHits; h.body.Empty() || h.body.Dy() < 24 || !h.body.In(bd.preview) {
						p.add("board preview: body", "%s: %v in %v", at, h.body, bd.preview)
					}
				}
				win.closeBoard()

				// The document view.
				win.openReportDoc(a.ID, "report", "# Report\n\n"+strings.Repeat("a line of the report\n\n", 30))
				draw()
				if v := win.docs.hits.view; v.Dy() < 40 || !v.In(sheet) {
					p.add("document: no line", "%s: %v", at, v)
				}
				win.hideDoc()

				// The find bar.
				win.openFind()
				draw()
				if h := win.find.hits; true {
					for _, c := range []image.Rectangle{h.bar, h.field, h.caseBtn, h.prev, h.next, h.close} {
						p.within("find bar", at, c, sheet)
					}
				}
				for _, x := range win.ui.toastHits {
					if x.rect.Overlaps(win.find.hits.bar) {
						p.add("find bar under an alert card", "%s: %v and %v", at, win.find.hits.bar, x.rect)
					}
				}
				win.closeFind(false)

				// Alert cards.
				if len(win.ui.toastHits) == 0 {
					p.add("alerts: no card", "%s", at)
				}
				for _, x := range win.ui.toastHits {
					p.within("alerts: card", at, x.rect, sheet)
					p.within("alerts: close", at, x.closeRect, x.rect)
				}
			}
		}
	}
	p.report(t)
}

// The palette, the tour and the status bar's popovers fit a short window.
func TestShortWindowOverlays(t *testing.T) {
	var p problems
	for _, mode := range sideModes {
		win, _, r, _, _, _, _ := memberWindow(t)
		win.opt.Config.SidebarMode, win.opt.Config.Motion = mode, "off"
		snap := resources.Snapshot{}
		for i := range 8 {
			snap.Rows = append(snap.Rows, resources.Row{ID: i + 1, Name: "session"})
		}
		win.resources = newResourceWork(func(time.Time, []resources.Root, bool) resources.Snapshot { return snap }, func() {})
		win.resources.snapshot = snap
		for _, hgt := range shortHeights {
			for _, w := range shortWidths {
				all := image.Rect(0, 0, w, hgt)
				at := fmt.Sprintf("%s %v", mode, all.Max)
				draw := func() { sizedFrame(t, win, r, w, hgt); sizedFrame(t, win, r, w, hgt) }

				for _, skills := range []bool{false, true} {
					win.openPalette()
					win.setPaletteScope(skills)
					draw()
					h := win.palette.hits
					p.within("palette: box", at, h.box, all)
					p.within("palette: field", at, h.field, h.box)
					p.within("palette: list", at, h.list, h.box)
					whole := 0
					for _, x := range h.rows {
						if x.rect.Dy() >= 30 && x.rect.In(h.list) {
							whole++
						}
					}
					if whole == 0 && !skills {
						p.add("palette: no whole row", "%s: list %v rows %v", at, h.list, h.rows)
					}
					if h.box.Max.Y-h.list.Max.Y < palFootH {
						p.add("palette: no footer", "%s: box %v list %v", at, h.box, h.list)
					}
					win.closePalette()
				}

				// The tour and the popovers hang from the window, not the sidebar.
				if mode != "full" {
					continue
				}

				win.tour.open = true
				win.tour.hooks = []tourHook{{Agent: "Claude Code", State: hookNeedsFix}, {Agent: "Codex", State: hookNeedsFix}}
				for step, s := range tourSteps() {
					win.tour.step, win.tour.scroll = step, 0
					draw()
					card := win.tour.card
					p.within("tour: card", at, card, all)
					want := []int{-1, 0}
					if step > 0 {
						want = append(want, -2)
					}
					if card.Dy() < 160 {
						p.add("tour: no room for text", "%s step %d: %v", at, step, card)
					}
					// The buttons in the body, reached by scrolling to the end.
					if s.Hooks {
						for i, hook := range win.tour.hooks {
							if hook.State != hookNeedsFix {
								continue
							}
							found := false
							for sc := 0; sc <= win.tour.scrollMax+16 && !found; sc += 16 {
								win.tour.scroll = min(sc, win.tour.scrollMax)
								draw()
								for _, x := range win.tour.hits {
									found = found || x.action == i+1 && x.r.Dy() == btnHDp
								}
							}
							if !found {
								p.add("tour: a Fix button never shows", "%s step %d hook %d", at, step, i)
							}
						}
						draw()
					}
					for _, action := range want {
						i := slices.IndexFunc(win.tour.hits, func(x tourHit) bool { return x.action == action })
						if i < 0 {
							p.add("tour: a footer button is missing", "%s step %d action %d", at, step, action)
							continue
						}
						p.within("tour: button", at, win.tour.hits[i].r, card.Intersect(all))
					}
				}
				win.tour.open = false

				win.stat.hover = grpUsage
				win.acct = notify.Usage{FiveHour: &notify.Window{Pct: 40, Resets: 1 << 40}, Week: &notify.Window{Pct: 80, Resets: 1 << 40}}
				draw()
				if !win.statusRect(grpUsage).Empty() {
					p.within("usage card", at, win.stat.usageBox, all)
				}
				win.stat.hover = grpMem
				draw()
				if !win.statusRect(grpMem).Empty() {
					if c := win.stat.card; !c.box.Empty() {
						p.within("resource card", at, c.box, all)
						p.within("resource card: rows", at, c.viewport.Intersect(c.box), c.box)
					} else {
						p.add("resource card: not shown", "%s", at)
					}
				}
				win.stat.hover = grpNone
			}
		}
	}
	p.report(t)
}

// The consent and workspace banners keep their buttons in a short window.
func TestShortWindowBanners(t *testing.T) {
	var p problems
	f := newRunFixture(t)
	f.win.opt.Config.Motion = "off"
	f.win.runWorkspace("ws_samurai")
	var r input.Router
	sizedFrame(t, f.win, &r, 1000, 600)
	f.theRun().members[0].run.State = workspaces.NeedsConfirmation
	win, _ := workerWindow(t)
	win.opt.Config.Orchestrator.Confirm, win.opt.Config.Motion = "first", "off"
	win.agents = map[tabs.TabID]agentState{1: {claude: true, running: true, shellAt: shellSeq(win.mgr.Active())}}
	req := consentRequest("t1")
	req.req.CWD = win.opt.Dir
	win.holdWorkerConsent(req)
	var r2 input.Router
	// An alert card from another tab never covers a banner.
	f.win.liveMgr.Store(f.win.mgr)
	win.liveMgr.Store(win.mgr)
	f.win.onNotify(notify.Msg{Tab: int(openIn(t, f.win, osPath("/code/other")).ID), Kind: notify.KindNeeds, Reason: "approve"})
	f.win.selectTab(f.win.mgr.Tabs()[0].ID)
	other := openIn(t, win, osPath("/code/other"))
	win.mgr.SetActive(1)
	win.onNotify(notify.Msg{Tab: int(other.ID), Kind: notify.KindNeeds, Reason: "approve"})
	cards := 0
	clear := func(at string, w *window, banner []bannerHit) {
		for _, c := range w.ui.toastHits {
			cards++
			for _, h := range banner {
				if c.rect.Overlaps(h.rect) {
					p.add("a banner under an alert card", "%s: %v and %v", at, h.rect, c.rect)
				}
			}
		}
	}
	for _, hgt := range shortHeights {
		for _, w := range shortWidths {
			at := fmt.Sprintf("%dx%d", w, hgt)
			all := image.Rect(0, 0, w, hgt-statusDp)
			sizedFrame(t, f.win, &r, w, hgt)
			sizedFrame(t, f.win, &r, w, hgt)
			if len(f.win.wsr.hits) < 2 {
				p.add("workspace banner: not drawn", "%s", at)
			}
			for _, h := range f.win.wsr.hits {
				p.within("workspace banner", at, h.rect, all)
			}
			clear(at, f.win, f.win.wsr.hits)
			sizedFrame(t, win, &r2, w, hgt)
			sizedFrame(t, win, &r2, w, hgt)
			clear(at, win, win.consent.hits)
			if len(win.consent.hits) != 3 {
				p.add("consent banner: not drawn", "%s", at)
			}
			for _, h := range win.consent.hits {
				p.within("consent banner", at, h.rect, all)
			}
		}
	}
	if cards == 0 {
		t.Fatal("no alert card was drawn beside a banner")
	}
	p.report(t)
}

// The workers popover keeps its rows and Stop all workers in the window.
func TestShortWindowWorkersPopover(t *testing.T) {
	var p problems
	win, _ := workerWindow(t)
	win.opt.Config.Motion = "off"
	for range 8 { // as many as the limit lets through
		if !win.applyWorker(ctl.Request{Op: "spawn", From: "t1", Agent: "claude", Task: "review"}).OK {
			break
		}
	}
	// A second session's workers: more rows than a short window holds.
	tab, err := win.mgr.NewOpts(tabs.StartOpts{Dir: win.opt.Dir})
	if err != nil {
		t.Fatal(err)
	}
	win.publishControl()
	for range 4 {
		if !win.applyWorker(ctl.Request{Op: "spawn", From: fmt.Sprintf("t%d", tab.ID), Agent: "claude", Task: "review"}).OK {
			break
		}
	}
	if len(win.workers) < 6 {
		t.Fatalf("only %d workers", len(win.workers))
	}
	var r input.Router
	for _, hgt := range shortHeights {
		for _, w := range shortWidths {
			all := image.Rect(0, 0, w, hgt)
			at := fmt.Sprint(all.Max)
			win.stat.workers.open = false
			sizedFrame(t, win, &r, w, hgt)
			if win.statusRect(grpWorkers).Empty() {
				continue
			}
			win.statusClick(grpWorkers)
			sizedFrame(t, win, &r, w, hgt)
			sizedFrame(t, win, &r, w, hgt)
			s := &win.stat.workers
			p.within("box", at, s.box, all)
			p.within("stop", at, s.stop, s.box.Intersect(all))
			n := 0
			for _, x := range s.rows {
				if !x.rect.Empty() && x.rect.In(s.box.Intersect(all)) {
					n++
				}
			}
			if n == 0 {
				p.add("no row", "%s: box %v", at, s.box)
			}
		}
	}
	p.report(t)
}
