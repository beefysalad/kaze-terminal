package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// TestMotionRenders saves the start, middle and end of every glide and fade,
// the accent buttons in all themes and the tour's steps:
// KAZE_MOTION_RENDER_DIR=<dir> go test -run TestMotionRenders ./internal/ui
func TestMotionRenders(t *testing.T) {
	dir := os.Getenv("KAZE_MOTION_RENDER_DIR")
	if dir == "" {
		t.Skip("KAZE_MOTION_RENDER_DIR is not set")
	}
	save := func(m *motionRig, name string) { writeRender(t, m.ops, m.size, filepath.Join(dir, name+".png")) }
	// three frames of a change: just after it, on the way and when it is over
	three := func(m *motionRig, name string, mid time.Duration, change func()) {
		change()
		m.frame(t, 10*ms)
		save(m, name+"-1start")
		m.frame(t, mid)
		save(m, name+"-2middle")
		m.frame(t, time.Second)
		save(m, name+"-3end")
		m.settle(t)
	}
	for _, look := range []string{"midnight", "washi"} {
		scene := func() (*motionRig, *tabPair) {
			m := motionWindow(t, look)
			m.size = image.Pt(1100, 700)
			a := openIn(t, m.win, osPath("/code/alpha/api"))
			b := openIn(t, m.win, osPath("/code/alpha/web"))
			c := openIn(t, m.win, osPath("/code/beta/docs"))
			setAgent(m.win, a.ID, agentState{claude: true})
			setAgent(m.win, c.ID, agentState{agent: "codex"})
			m.win.mgr.SetActive(a.ID)
			m.win.wantFocus = true
			m.settle(t)
			return m, &tabPair{a.ID, b.ID}
		}
		n := func(s string) string { return look + "-" + s }

		m, p := scene()
		three(m, n("glide-strip"), 40*ms, func() { m.win.selectTab(p.b) })
		m.win.selectTab(p.a)
		m.settle(t)
		c := m.win.mgr.Tabs()[2].ID
		three(m, n("glide-sidebar"), 40*ms, func() { m.win.selectTab(c) })
		m.win.setSideMode(sideRail)
		m.settle(t)
		three(m, n("glide-rail"), 40*ms, func() { m.win.selectTab(p.a) })

		m, _ = scene()
		three(m, n("fade-palette-in"), 30*ms, func() { m.win.openPalette() })
		three(m, n("glide-palette-row"), 40*ms, func() { m.r.Queue(key.Event{Name: key.NameDownArrow, State: key.Press}) })
		three(m, n("glide-palette-scope"), 40*ms, func() { m.win.togglePaletteScope() })
		m.win.togglePaletteScope()
		m.settle(t)
		three(m, n("fade-palette-out"), 30*ms, func() { m.win.closePalette() })

		m, p = scene()
		three(m, n("fade-card-in"), 30*ms, func() {
			m.win.alerts.apply(notify.Msg{Kind: notify.KindNeeds, Tab: int(p.b)}, 0, false, func(tabs.TabID) bool { return true }, m.now)
		})
		three(m, n("fade-card-out"), 30*ms, func() { m.win.alerts.dismiss(p.b, 0) })

		m, _ = scene()
		m.win.acct = notify.Usage{FiveHour: &notify.Window{Pct: 23}, Week: &notify.Window{Pct: 84}}
		m.settle(t)
		three(m, n("fade-usage-in"), 30*ms, func() { m.win.stat.hover = grpUsage })
		three(m, n("fade-usage-out"), 30*ms, func() { m.win.stat.hover = grpNone })

		m = motionWindow(t, look)
		openIn(t, m.win, "")
		m.size = image.Pt(1200, 760)
		m.settle(t)
		m.win.openBoard(0)
		m.settle(t)
		three(m, n("glide-board"), 40*ms, func() { m.win.board.filter = boardRunning })

		win, r, a := softDock(t, look, "running")
		win.opt.Config.CursorBlink, win.opt.Config.AnimateStatus = false, false
		m = &motionRig{win: win, r: r, size: softSize, now: motionT0}
		m.settle(t)
		three(m, n("glide-dock-view"), 40*ms, func() { win.dockOf(a.ID).tab = dockReport })
		win.dockOf(a.ID).tab = dockActivity
		m.settle(t)
		three(m, n("glide-dock-mode"), 40*ms, func() { win.actEvery = true })

		for _, sz := range []struct {
			suffix string
			size   image.Point
		}{{"", image.Pt(1100, 700)}, {"-narrow", image.Pt(420, 600)}, {"-tiny", image.Pt(300, 420)}} {
			m, _ = scene()
			m.size = sz.size
			m.win.openTour(true)
			for step := range tourSteps() {
				if step > 0 {
					m.win.tourMove(step)
				}
				m.win.tour.hooks = []tourHook{{"Claude Code", hookNeedsFix}, {"Codex", hookReady}}
				m.frame(t, time.Second)
				m.frame(t, time.Second)
				save(m, n(fmt.Sprintf("tour-%d%s", step, sz.suffix)))
			}
		}
	}

	// The accent buttons and count badges, one row per theme.
	size := image.Pt(620, 56*len(theme.All()))
	var ops op.Ops
	c := newChrome()
	for i, th := range theme.All() {
		c.setTheme(th)
		g := pageContext(size.X, 56)
		g.Ops = &ops
		row := op.Offset(image.Pt(0, 56*i)).Push(&ops)
		paint.FillShape(&ops, th.UI.ToastBG, clip.Rect{Max: image.Pt(size.X, 56)}.Op())
		x := 16
		name, _ := c.labelW(g, th.Key, 13, c.bars.popFG, font.Medium)
		place(&ops, name, image.Pt(x, 18))
		x += 90
		for _, label := range []string{"Next", "Allow worker", "Open in session", "New session"} {
			call, sz := c.softButton(g, label, c.bars.primary)
			place(&ops, call, image.Pt(x, 13))
			x += sz.X + 12
		}
		for _, b := range [...]pillInk{{c.th.Accent, c.bars.badge}, {c.th.Needs, c.bars.badgeNeeds}} {
			paint.FillShape(&ops, b.fill, clip.Ellipse(image.Rect(x, 19, x+18, 37)).Op(&ops))
			num, sz := c.labelW(g, "4", 10, b.text, font.Bold)
			place(&ops, num, image.Pt(x+9-sz.X/2, 28-sz.Y/2))
			x += 26
		}
		row.Pop()
	}
	writeRender(t, &ops, size, filepath.Join(dir, "primary-buttons-all-themes.png"))
}
