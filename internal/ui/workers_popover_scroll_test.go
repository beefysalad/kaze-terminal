package ui

import (
	"fmt"
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

type popoverRig struct {
	t    *testing.T
	win  *window
	r    input.Router
	own  tabs.TabID
	ids  []tabs.TabID
	w, h int
}

func newPopoverRig(t *testing.T, n, w, h int) *popoverRig {
	win, _, _, a, b, _, _ := memberWindow(t)
	win.opt.Config.Motion = "off"
	g := &popoverRig{t: t, win: win, own: a.ID, w: w, h: h}
	win.workers = map[tabs.TabID]*worker{}
	for i := range n {
		x, err := win.mgr.NewOpts(tabs.StartOpts{Role: "worker", Parent: b.ID, Background: true, Title: fmt.Sprint("worker ", i)})
		if err != nil {
			t.Fatal(err)
		}
		win.workers[x.ID] = &worker{parent: b.ID, started: time.Now()}
		g.ids = append(g.ids, x.ID)
	}
	return g
}

func (g *popoverRig) draw() { sizedFrame(g.t, g.win, &g.r, g.w, g.h) }

// open shows the popover afresh over the first session.
func (g *popoverRig) open() {
	g.win.mgr.SetActive(g.own)
	g.win.stat.workers.open = false
	g.draw()
	g.win.statusClick(grpWorkers)
	g.draw()
	g.draw()
}

func (g *popoverRig) wheel(dy int) {
	s := &g.win.stat.workers
	g.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at(s.box.Min.Add(s.box.Size().Div(2))), Scroll: f32.Pt(0, float32(dy))})
	g.draw()
	g.draw()
}

func (g *popoverRig) click(p image.Point) {
	g.r.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(p)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(p)})
	g.draw()
}

// rows checks that every row shown lies in the popover, over Stop all workers.
func (g *popoverRig) rows() {
	g.t.Helper()
	s := &g.win.stat.workers
	for _, x := range s.rows {
		if x.rect.Empty() || !x.rect.In(s.box) || x.rect.Max.Y > s.stop.Min.Y {
			g.t.Fatalf("%dx%d: row %v, box %v, stop %v", g.w, g.h, x.rect, s.box, s.stop)
		}
	}
	if !s.stop.In(s.box) || !s.box.In(image.Rect(0, 0, g.w, g.h-statusDp)) {
		g.t.Fatalf("%dx%d: stop %v, box %v", g.w, g.h, s.stop, s.box)
	}
}

func whole(rows []workerPopoverRow) (n int) {
	for _, x := range rows {
		if x.rect.Dy() == 42 {
			n++
		}
	}
	return n
}

// Five workers fit a 320 dp window, as they did before the redesign, and a
// tall window keeps the popover's size.
func TestWorkersPopoverFitsFive(t *testing.T) {
	g := newPopoverRig(t, 5, 800, 320)
	g.open()
	g.rows()
	if n := whole(g.win.stat.workers.rows); n != 5 {
		t.Fatalf("%d whole rows of 5", n)
	}
	g.h = 720
	g.open()
	if s := &g.win.stat.workers; s.box.Dy() != 2*12+5*42+36 || whole(s.rows) != 5 {
		t.Fatalf("tall: box %v, %d rows", s.box, whole(s.rows))
	}
}

// Workers that do not fit scroll with the wheel under a fixed Stop all
// workers, and every one can be selected.
func TestWorkersPopoverScrollsToEveryWorker(t *testing.T) {
	for _, size := range []image.Point{{800, 320}, {480, 320}} {
		g := newPopoverRig(t, 9, size.X, size.Y)
		g.open()
		s := &g.win.stat.workers
		stop := s.stop
		for i, id := range g.ids {
			g.open()
			found := false
			for step := 0; step < 40 && !found; step++ {
				g.rows()
				if s.stop != stop {
					t.Fatalf("%v: Stop all moved from %v to %v", size, stop, s.stop)
				}
				for _, x := range s.rows {
					if x.id == id && x.rect.Dy() == 42 {
						found = true
						g.click(x.rect.Min.Add(x.rect.Size().Div(2)))
						break
					}
				}
				if !found {
					g.wheel(20)
				}
			}
			if !found {
				t.Fatalf("%v: worker %d never shows", size, i)
			}
			if got := g.win.mgr.Active().ID; got != id {
				t.Fatalf("%v: worker %d selected tab %d", size, i, got)
			}
		}
		// A row cut by the list's end answers only above Stop all.
		g.open()
		g.wheel(20)
		g.rows()
		var last workerPopoverRow
		for _, x := range s.rows {
			last = x
		}
		g.click(image.Pt(last.rect.Min.X+4, stop.Min.Y-1))
		if got := g.win.mgr.Active().ID; got != last.id || len(g.win.workers) != 9 {
			t.Fatalf("%v: a press over Stop all selected %d, %d workers", size, got, len(g.win.workers))
		}
		g.open()
		g.wheel(1000)
		g.click(stop.Min.Add(stop.Size().Div(2)))
		if s.open || len(g.win.mgr.Tabs()) >= 9 {
			t.Fatalf("%v: Stop all left the workers running", size)
		}
	}
}

// The wheel does nothing while the popover is still fully transparent, as a
// press does nothing.
func TestWorkersPopoverIgnoresWheelUntilSeen(t *testing.T) {
	g := newPopoverRig(t, 9, 800, 320)
	g.open()
	s := &g.win.stat.workers
	s.fade.blank = true
	g.wheel(20)
	if s.scroll != 0 {
		t.Fatalf("scrolled %d unseen", s.scroll)
	}
	s.fade.blank = false
	g.wheel(20)
	if s.scroll == 0 {
		t.Fatal("the wheel does nothing once it is seen")
	}
}
