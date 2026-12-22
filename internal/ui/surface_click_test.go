package ui

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// paintedShift is how many px below its place box is painted in mid, against
// full, the same surface arrived: the offset at which their vertical edges match.
func paintedShift(t *testing.T, mid, full *image.RGBA, box image.Rectangle) int {
	t.Helper()
	lum := func(img *image.RGBA, x, y int) float64 {
		c := img.RGBAAt(x, y)
		return float64(c.R) + float64(c.G) + float64(c.B)
	}
	in := box.Inset(14)
	best, shift := -2.0, 0
	for dy := -12; dy <= 12; dy++ {
		var mf, mm, ff float64
		for y := in.Min.Y; y < in.Max.Y; y++ {
			for x := in.Min.X; x < in.Max.X; x++ {
				m, f := lum(mid, x, y+dy)-lum(mid, x, y+dy-1), lum(full, x, y)-lum(full, x, y-1)
				mf, mm, ff = mf+m*f, mm+m*m, ff+f*f
			}
		}
		if mm > 0 && ff > 0 {
			if r := mf / math.Sqrt(mm*ff); r > best {
				best, shift = r, dy
			}
		}
	}
	if best < 0.5 {
		t.Fatalf("no match between the arriving and arrived surface in %v (best %.2f at %d)", box, best, shift)
	}
	return shift
}

func (m *motionRig) press(p image.Point) { m.r.Queue(pressEv(p), releaseEv(p)) }

// workerRig has two workers of the shown tab and their popover closed.
func workerRig(t *testing.T) (*motionRig, []*tabs.Tab) {
	t.Helper()
	m, parent := fadeRig(t)
	m.win.workers = map[tabs.TabID]*worker{}
	var ws []*tabs.Tab
	for range 2 {
		w := openIn(t, m.win, "")
		w.Role, w.Parent = "worker", parent.ID
		m.win.workers[w.ID] = &worker{parent: parent.ID, agent: "codex", firstMessage: "delivered"}
		ws = append(ws, w)
	}
	m.win.selectTab(parent.ID)
	m.settle(t)
	return m, ws
}

// A click on the last row while the popover arrives lands on that row, never on
// Stop all workers under it.
func TestWorkerPopoverIsClickedWhereItIsPainted(t *testing.T) {
	m, ws := workerRig(t)
	m.win.stat.workers.open = true
	m.settle(t)
	full, box := m.shot(t), m.win.stat.workers.box
	m.win.stat.workers.open = false
	m.settle(t)

	m.win.stat.workers.open = true
	m.frame(t, time.Second)
	m.frame(t, 16*ms)
	shift := paintedShift(t, m.shot(t), full, box)
	if shift != 0 {
		t.Errorf("painted %d px from where it is clicked", shift)
	}
	last := m.win.stat.workers.rows[len(m.win.stat.workers.rows)-1]
	m.press(image.Pt(last.rect.Min.X+40, last.rect.Max.Y-1+shift))
	m.frame(t, ms)
	if len(m.win.workers) != len(ws) {
		t.Fatalf("a click on the painted last row left %d workers", len(m.win.workers))
	}
	if a := m.win.mgr.Active(); a == nil || a.ID != last.id {
		t.Errorf("active %v, want the clicked worker %d", a, last.id)
	}
}

func TestPaletteRowIsClickedWhereItIsPainted(t *testing.T) {
	m, _ := fadeRig(t)
	b := openIn(t, m.win, "")
	openIn(t, m.win, "")
	m.win.selectTab(b.ID)
	m.settle(t)
	m.win.openPalette()
	m.settle(t)
	full, box := m.shot(t), m.win.palette.hits.box
	m.win.closePalette()
	m.settle(t)

	m.win.openPalette()
	m.frame(t, time.Second)
	m.frame(t, 16*ms)
	shift := paintedShift(t, m.shot(t), full, box)
	if shift != 0 {
		t.Errorf("painted %d px from where it is clicked", shift)
	}
	first := m.win.palette.hits.rows[0]
	want := m.win.palette.items[first.index]
	if want.Kind != palSession {
		t.Fatalf("first row is %+v, want a session", want)
	}
	m.press(image.Pt(first.rect.Min.X+80, first.rect.Max.Y-2+shift))
	m.frame(t, ms)
	if a := m.win.mgr.Active(); m.win.palette.open || a == nil || a.ID != want.Tab {
		t.Errorf("palette open %v, active %v, want the painted row's session %d", m.win.palette.open, a, want.Tab)
	}
}

func TestAlertCloseBoxDismissesWhereItIsPainted(t *testing.T) {
	m, b := cardRig(t)
	shown := m.win.mgr.Active().ID
	m.alert(b)
	m.settle(t)
	full, card := m.shot(t), m.win.ui.toastHits[0].rect
	m.win.alerts.dismiss(b.ID, 0)
	m.settle(t)

	m.alert(b)
	m.frame(t, time.Second)
	m.frame(t, 16*ms)
	shift := paintedShift(t, m.shot(t), full, card)
	if shift != 0 {
		t.Errorf("painted %d px from where it is clicked", shift)
	}
	x := m.win.ui.toastHits[0].closeRect
	m.press(image.Pt((x.Min.X+x.Max.X)/2, x.Max.Y-1+shift))
	m.frame(t, ms)
	if a := m.win.mgr.Active(); len(m.win.alerts.toasts) != 0 || a.ID != shown {
		t.Errorf("%d cards, active %d, want the card gone and %d still shown", len(m.win.alerts.toasts), a.ID, shown)
	}
}

// On the frame where a surface is still wholly transparent, a press does
// nothing: no row, button or outside click of it, and nothing under it either.
func TestUnpaintedSurfacesTakeNoPress(t *testing.T) {
	quiet := func(t *testing.T, m *motionRig, what string, p image.Point) {
		t.Helper()
		pty := ptyOf(m.st, 0)
		before := pty.sent()
		m.press(p)
		m.frame(t, 16*ms)
		m.frame(t, 0)
		if got := pty.sent()[len(before):]; got != "" {
			t.Errorf("%s: the shell got %q", what, got)
		}
	}
	for name, at := range map[string]func(*window) image.Point{
		"stop all": func(w *window) image.Point { return centre(w.stat.workers.stop) },
		"row":      func(w *window) image.Point { return centre(w.stat.workers.rows[0].rect) },
		"outside":  func(*window) image.Point { return image.Pt(600, 200) },
	} {
		m, ws := workerRig(t)
		shown := m.win.mgr.Active().ID
		m.win.stat.workers.open = true
		m.frame(t, time.Second)
		quiet(t, m, "workers "+name, at(m.win))
		if !m.win.stat.workers.open || len(m.win.workers) != len(ws) || m.win.mgr.Active().ID != shown {
			t.Errorf("workers %s: open %v, %d workers, active %d", name, m.win.stat.workers.open, len(m.win.workers), m.win.mgr.Active().ID)
		}
	}
	for name, at := range map[string]func(*window) image.Point{
		"row":     func(w *window) image.Point { return centre(w.palette.hits.rows[1].rect) },
		"scope":   func(w *window) image.Point { return centre(w.palette.hits.switchSkills) },
		"outside": func(*window) image.Point { return image.Pt(20, 600) },
	} {
		m, a := fadeRig(t)
		openIn(t, m.win, "")
		m.win.selectTab(a.ID)
		m.settle(t)
		m.win.openPalette()
		m.frame(t, time.Second)
		quiet(t, m, "palette "+name, at(m.win))
		if !m.win.palette.open || m.win.palette.ed.Text() != "" || m.win.mgr.Active().ID != a.ID {
			t.Errorf("palette %s: open %v, text %q, active %d", name, m.win.palette.open, m.win.palette.ed.Text(), m.win.mgr.Active().ID)
		}
	}
	for name, at := range map[string]func(*window) image.Point{
		"close":   func(w *window) image.Point { return centre(w.set.closeBtn) },
		"menu":    func(w *window) image.Point { return centre(w.set.nav[1].rect) },
		"outside": func(*window) image.Point { return image.Pt(20, 300) },
	} {
		m, _ := fadeRig(t)
		m.win.openSettings()
		m.frame(t, time.Second)
		section := m.win.set.section
		quiet(t, m, "settings "+name, at(m.win))
		if !m.win.set.shown || m.win.set.section != section {
			t.Errorf("settings %s: shown %v, section %d", name, m.win.set.shown, m.win.set.section)
		}
	}
}

// The resource card is a hover surface: it takes no pointer before it shows.
func TestUnpaintedResourceCardTakesNoPointer(t *testing.T) {
	m, _ := fadeRig(t)
	m.win.stat.hover = grpMem
	m.frame(t, time.Second)
	box := m.win.stat.card.box
	if box.Empty() {
		t.Fatal("no card")
	}
	m.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at(centre(box))})
	m.frame(t, 16*ms)
	if m.win.stat.card.hovered {
		t.Error("the card was hovered before it showed")
	}
}

func TestSurfacesTakeInputFromTheFirstFrameWithoutMotion(t *testing.T) {
	m, ws := workerRig(t)
	m.win.opt.Config.Motion = "off"
	m.win.stat.workers.open = true
	m.frame(t, time.Second)
	row := m.win.stat.workers.rows[0]
	m.press(centre(row.rect))
	m.frame(t, ms)
	if a := m.win.mgr.Active(); a.ID != row.id || len(m.win.workers) != len(ws) {
		t.Errorf("workers: active %d, want %d", a.ID, row.id)
	}
	m, _ = fadeRig(t) // a fresh pointer for each surface
	m.win.opt.Config.Motion = "off"
	m.win.openPalette()
	m.frame(t, time.Second)
	m.press(image.Pt(20, 600))
	m.frame(t, ms)
	if m.win.palette.open {
		t.Error("palette: the outside press was lost")
	}
	m, _ = fadeRig(t)
	m.win.opt.Config.Motion = "off"
	m.win.openSettings()
	m.frame(t, time.Second)
	m.press(centre(m.win.set.closeBtn))
	m.frame(t, ms)
	if m.win.set.shown {
		t.Error("settings: the close press was lost")
	}
}

func TestPaletteTakesKeysFromTheFirstFrame(t *testing.T) {
	m, _ := fadeRig(t)
	m.win.openPalette()
	m.frame(t, time.Second)
	m.r.Queue(key.EditEvent{Text: "z"})
	m.frame(t, 16*ms)
	m.frame(t, 0)
	if got := m.win.palette.ed.Text(); got != "z" {
		t.Errorf("typed text %q", got)
	}
}
