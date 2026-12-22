package ui

import (
	"fmt"
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/unit"
)

// scaleFrame runs one frame of a 1000x700 dp window at scale and returns its ops.
func scaleFrame(t *testing.T, win *window, r *input.Router, scale float32) (*op.Ops, image.Point) {
	t.Helper()
	size := image.Pt(int(1000*scale), int(700*scale))
	gtx := pageContext(size.X, size.Y)
	gtx.Metric = unit.Metric{PxPerDp: scale, PxPerSp: scale}
	gtx.Source, gtx.Now = r.Source(), time.Unix(1000, 0)
	if err := win.frame(gtx); err != nil {
		t.Fatal(err)
	}
	r.Frame(gtx.Ops)
	return gtx.Ops, size
}

// pixelBox bounds the pixels of col in img.
func pixelBox(img *image.RGBA, col color.RGBA) image.Rectangle {
	var box image.Rectangle
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			if flatPixel(img.RGBAAt(x, y), col) {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

// A terminal's cells are reported to the mouse where they are painted, and the
// shell is sized by the same grid, at whole and fractional scales: the main
// view and a docked member's, both axes.
func TestMouseCellsAreThePaintedCellsAtEveryScale(t *testing.T) {
	// Column 3, row 2 (1-based) is painted magenta; SGR mouse reports are on.
	const out = "\x1b[?1000h\x1b[?1006h\x1b[2;3H\x1b[48;2;255;0;255m \x1b[0m\x1b[6;1Hready"
	mark := color.RGBA{R: 255, B: 255, A: 255}
	for _, scale := range []float32{1, 1.125, 1.25, 1.5, 2} {
		for _, member := range []bool{false, true} {
			t.Run(fmt.Sprintf("%v/member=%v", scale, member), func(t *testing.T) {
				win, st, r, a, _, m1, _ := memberWindow(t)
				win.opt.Config.CursorBlink = false
				tab, i := a, 0
				if member {
					tab, i = m1, 2
					clickMember(t, win, r, m1.ID)
				}
				scaleFrame(t, win, r, scale)
				emitTo(t, st, i, tab, out, func() bool { return modes(tab.Session).MouseButton || modes(tab.Session).MouseX10 })
				scaleFrame(t, win, r, scale)
				ops, size := scaleFrame(t, win, r, scale)
				cell := pixelBox(renderImage(t, ops, size), mark)
				if cell.Empty() {
					t.Fatal("the marked cell is not painted")
				}
				cw, ch := win.rend.CellSize()
				grid := image.Rectangle{Min: cell.Min.Sub(image.Pt(2*cw, ch))}
				if cell.Size() != image.Pt(cw, ch) {
					t.Fatalf("marked cell %v, cell size %dx%d", cell, cw, ch)
				}
				want := win.mainView(a).grid
				if member {
					v, _ := win.dockMemberView()
					want = v.grid
				}
				if grid.Min != want.Min {
					t.Errorf("painted at %v, input grid at %v", grid.Min, want.Min)
				}
				cols, rows := gridSize(want.Dx(), want.Dy(), cw, ch)
				if got := ptyOf(st, i).lastSize(); got != [2]int{cols, rows} {
					t.Errorf("shell is %v, its grid holds %dx%d", got, cols, rows)
				}
				pty := ptyOf(st, i)
				for _, p := range []struct {
					at       image.Point
					col, row int
				}{
					{cell.Min, 3, 2},
					{cell.Max.Sub(image.Pt(1, 1)), 3, 2},
					{cell.Min.Sub(image.Pt(1, 1)), 2, 1},
					{cell.Max, 4, 3},
				} {
					pty.mu.Lock()
					pty.got.Reset()
					pty.mu.Unlock()
					r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(p.at)},
						pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(p.at)})
					scaleFrame(t, win, r, scale)
					waitSent(t, pty, fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", p.col, p.row, p.col, p.row))
				}
			})
		}
	}
}

// A click in the slack under the last whole row is reported on that row, also
// when a panel has made the session's grid smaller than the window's.
func TestMouseRowStaysInTheShellsGridAboveThePanel(t *testing.T) {
	for h := 600; h < 640; h += 3 {
		win, st, r, a, _, m1, _ := memberWindow(t)
		clickMember(t, win, r, m1.ID)
		sizedFrame(t, win, r, 1000, h)
		emitTo(t, st, 0, a, "\x1b[?1000h\x1b[?1006h", func() bool { return modes(a.Session).MouseButton || modes(a.Session).MouseX10 })
		sizedFrame(t, win, r, 1000, h)
		sizedFrame(t, win, r, 1000, h)
		pty := ptyOf(st, 0)
		g := win.gridRect
		p := image.Pt(g.Min.X+1, g.Max.Y-1)
		pty.mu.Lock()
		pty.got.Reset()
		pty.mu.Unlock()
		r.Queue(pressEv(p), releaseEv(p))
		sizedFrame(t, win, r, 1000, h)
		row := pty.lastSize()[1]
		waitSent(t, pty, fmt.Sprintf("\x1b[<0;1;%dM\x1b[<0;1;%dm", row, row))
	}
}

// rigFrame runs one frame of a w x h window at scale 1 and returns its ops.
func rigFrame(t *testing.T, win *window, r *input.Router, w, h int) (*op.Ops, image.Point) {
	t.Helper()
	gtx := pageContext(w, h)
	gtx.Source, gtx.Now = r.Source(), time.Unix(1000, 0)
	if err := win.frame(gtx); err != nil {
		t.Fatal(err)
	}
	r.Frame(gtx.Ops)
	return gtx.Ops, image.Pt(w, h)
}
