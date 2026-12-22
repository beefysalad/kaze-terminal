package ui

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/io/input"

	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

var overlaySizes = []image.Point{
	{1000, 700}, {820, 700}, {675, 700}, {600, 500}, {560, 700}, {480, 420}, {400, 420}, {330, 300}, {300, 300},
}

// overlaySweep draws every size at three scales and checks what now shows.
func overlaySweep(t *testing.T, win *window, r *input.Router, state string, now func(size image.Point) []surface) {
	t.Helper()
	for _, scale := range underRace([]float32{1, 1.125, 1.5}, []float32{1.125}) {
		for _, s := range overlaySizes {
			at := fmt.Sprintf("%s %v at %v", state, s, scale)
			scaledFrame(t, win, r, s.X, s.Y, scale)
			scaledFrame(t, win, r, s.X, s.Y, scale)
			for _, sf := range now(image.Pt(int(float32(s.X)*scale), int(float32(s.Y)*scale))) {
				checkSurface(t, at, sf)
			}
			if t.Failed() {
				t.FailNow()
			}
		}
	}
}

func TestPaletteControlsNeverOverlap(t *testing.T) {
	win, _, r, _ := palWindow(t)
	win.openPalette()
	check := func(size image.Point) []surface {
		h := win.palette.hits
		s := surface{name: "palette", in: h.box.Intersect(image.Rectangle{Max: size})}
		for _, x := range h.rows {
			s.add(fmt.Sprintf("row %d", x.index), x.rect)
		}
		s.add("sessions", h.switchSessions)
		s.add("skills", h.switchSkills)
		s.add("query", h.editor)
		s.add("chip", h.chip)
		if h.box.Empty() {
			t.Fatal("the palette is not drawn")
		}
		return []surface{s}
	}
	overlaySweep(t, win, r, "sessions", check)
	win.setPaletteScope(true)
	overlaySweep(t, win, r, "skills", check)
}

func TestSettingsControlsNeverOverlap(t *testing.T) {
	win := sheetWindow(t, "midnight")
	win.openSettings()
	var r input.Router
	for i, sec := range win.sections() {
		if sec.later {
			continue
		}
		win.selectSection(i)
		overlaySweep(t, win, &r, sec.title, func(size image.Point) []surface {
			st := &win.set
			all := surface{name: "settings", in: st.sheet.Intersect(image.Rectangle{Max: size})}
			for j, c := range st.controls {
				all.add(fmt.Sprintf("%s %d #%d", c.id, c.arg, j), c.rect.Intersect(st.pane))
			}
			for _, n := range st.nav {
				// A very short sheet scrolls the menu: what shows stays inside it.
				all.add(fmt.Sprintf("section %d", n.section), n.rect.Intersect(image.Rectangle{Max: image.Pt(size.X, size.Y)}))
			}
			all.add("close", st.closeBtn)
			return []surface{all}
		})
	}
}

func TestTourControlsNeverOverlap(t *testing.T) {
	win, _, r, _, _, _, _ := memberWindow(t)
	win.opt.Config.Motion = "off"
	win.tour.open = true
	for step := range tourSteps() {
		win.tour.step = step
		overlaySweep(t, win, r, fmt.Sprintf("step %d", step), func(size image.Point) []surface {
			s := surface{name: "tour card", in: win.tour.card.Intersect(image.Rectangle{Max: size})}
			if len(win.tour.hits) == 0 && size.X >= 1000 {
				t.Fatal("the tour card has no buttons")
			}
			for _, h := range win.tour.hits {
				s.add(fmt.Sprintf("action %d", h.action), h.r)
			}
			return []surface{s}
		})
	}
}

func TestBannerButtonsNeverOverlap(t *testing.T) {
	f := newRunFixture(t)
	f.win.opt.Config.Motion = "off"
	f.win.runWorkspace("ws_samurai")
	var r input.Router
	sizedFrame(t, f.win, &r, 1000, 600)
	f.theRun().members[0].run.State = workspaces.NeedsConfirmation
	overlaySweep(t, f.win, &r, "banner", func(size image.Point) []surface {
		s := surface{name: "banner", in: f.win.wsr.rect}
		body := image.Rectangle{}
		for _, h := range f.win.wsr.hits {
			if h.kind == bannerBody {
				body = h.rect
			}
		}
		for i, h := range f.win.wsr.hits {
			if h.kind != bannerBody {
				s.add(fmt.Sprintf("button %d", i), h.rect)
				s.nest("button", h.rect, body)
			}
		}
		if len(s.rects) == 0 && size.X >= 1000 {
			t.Fatal("the banner is not drawn")
		}
		return []surface{s}
	})
}

// The find bar's controls, over the session and over a docked member.
func TestFindBarControlsNeverOverlap(t *testing.T) {
	win, _, r, _, _, m1, _ := memberWindow(t)
	win.opt.Config.Motion = "off"
	check := func(size image.Point) []surface {
		h := win.find.hits
		if h.bar.Empty() && size.X >= 1000 {
			t.Fatal("the find bar is not drawn")
		}
		s := surface{name: "find bar", in: h.bar.Intersect(image.Rectangle{Max: size})}
		s.add("field", h.field)
		s.add("case", h.caseBtn)
		s.add("previous", h.prev)
		s.add("next", h.next)
		s.add("close", h.close)
		return []surface{s}
	}
	win.openFind()
	overlaySweep(t, win, r, "session", check)
	win.openDockMember(win.mgr.Active().ID, m1.ID)
	sideFrame(t, win, r)
	win.dockFocusMember(true)
	win.openFind()
	overlaySweep(t, win, r, "member", check)
}
