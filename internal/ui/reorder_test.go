package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/sessionstate"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

func spans(size ...int) (out []dragSpan[int]) {
	at := 0
	for i, s := range size {
		out = append(out, dragSpan[int]{key: i + 1, start: at, size: s})
		at += s
	}
	return out
}

func TestReorderPicksThePlaceUnderTheHeldItem(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sizes []int
		held  int
		by    int
		want  []int
	}{
		{"not yet half way", []int{100, 100, 100}, 1, 49, []int{1, 2, 3}},
		{"past half way", []int{100, 100, 100}, 1, 51, []int{2, 1, 3}},
		{"to the end and beyond", []int{100, 100, 100}, 1, 900, []int{2, 3, 1}},
		{"back past half way", []int{100, 100, 100}, 3, -51, []int{1, 3, 2}},
		{"to the start and beyond", []int{100, 100, 100}, 3, -900, []int{3, 1, 2}},
		{"past a wide one", []int{100, 300, 100}, 1, 151, []int{2, 1, 3}},
		{"a wide one", []int{300, 100, 100}, 1, 51, []int{2, 1, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var r reorder[int]
			var m motionGate
			r.arm(&m, spans(tc.sizes...), tc.held, 10, 0)
			r.move(10+tc.by, 5)
			r.frame(&m, spans(tc.sizes...), 0)
			got, changed := r.release()
			if !reflect.DeepEqual(got, tc.want) || changed != (tc.name != "not yet half way") {
				t.Fatalf("order %v changed %v, want %v", got, changed, tc.want)
			}
		})
	}
}

func TestReorderMovesSmoothlyThenStops(t *testing.T) {
	var r reorder[int]
	now := time.Unix(1000, 0)
	m := motionGate{now: now, on: true}
	items := spans(100, 100, 100)
	r.arm(&m, items, 1, 10, 0)
	if r.move(13, 5) || r.frame(&m, items, 0) {
		t.Fatal("three pixels started a drag")
	}
	if !r.move(80, 5) || !r.frame(&m, items, 0) {
		t.Fatal("seventy pixels did not start a drag")
	}
	if r.shift(&m, 1) != 70 || r.shift(&m, 2) != 0 || !m.running {
		t.Fatalf("first frame: held at %d, neighbour at %d, moving %v; want 70, 0 and moving", r.shift(&m, 1), r.shift(&m, 2), m.running)
	}
	m.now = now.Add(80 * time.Millisecond)
	r.frame(&m, items, 0)
	if s := r.shift(&m, 2); s >= 0 || s <= -100 {
		t.Fatalf("the neighbour is at %d part way, want between 0 and -100", s)
	}
	m.now, m.running = now.Add(time.Second), false
	r.frame(&m, items, 0)
	if r.shift(&m, 2) != -100 || m.running {
		t.Fatalf("the neighbour rests at %d, moving %v; want -100 and still", r.shift(&m, 2), m.running)
	}
	order, changed := r.release()
	if !changed || !reflect.DeepEqual(order, []int{2, 1, 3}) {
		t.Fatalf("released as %v", order)
	}
	after := []dragSpan[int]{{2, 0, 100}, {1, 100, 100}, {3, 200, 100}}
	if !r.frame(&m, after, 0) || r.shift(&m, 1) != -30 || r.shift(&m, 2) != 0 {
		t.Fatalf("just released: held %d, neighbour %d; want -30 (where it was let go) and 0", r.shift(&m, 1), r.shift(&m, 2))
	}
	m.now = m.now.Add(time.Second)
	if r.frame(&m, after, 0) || r.shift(&m, 1) != 0 {
		t.Fatal("the drag did not settle")
	}
}

func TestReorderWithMotionOffJumps(t *testing.T) {
	var r reorder[int]
	m := motionGate{now: time.Unix(1000, 0)}
	items := spans(100, 100)
	r.arm(&m, items, 1, 0, 0)
	r.move(80, 5)
	r.frame(&m, items, 0)
	if r.shift(&m, 2) != -100 || m.running {
		t.Fatalf("neighbour at %d, moving %v; want -100 at once", r.shift(&m, 2), m.running)
	}
}

func TestReorderGivesUpWhenTheListChanges(t *testing.T) {
	var r reorder[int]
	var m motionGate
	r.arm(&m, spans(100, 100, 100), 1, 0, 0)
	r.move(150, 5)
	if r.frame(&m, spans(100, 100), 0) {
		t.Fatal("a drag went on after an item went away")
	}
	if _, changed := r.release(); changed {
		t.Fatal("a dropped drag still moved something")
	}
}

func TestReorderScrollsAtTheEdge(t *testing.T) {
	var r reorder[int]
	m := motionGate{now: time.Unix(1000, 0)}
	items := spans(100, 100, 100, 100)
	r.arm(&m, items, 1, 50, 0)
	r.move(195, 5)
	r.frame(&m, items, 0)
	scroll := r.edge(&m, 0, 200, 0, 200, 1)
	m.now = m.now.Add(100 * time.Millisecond)
	scroll = r.edge(&m, 0, 200, scroll, 200, 1)
	if scroll <= 0 || scroll > 200 || !m.running {
		t.Fatalf("scroll %d, moving %v; want it to have scrolled and to go on", scroll, m.running)
	}
	m.now, m.running = m.now.Add(100*time.Millisecond), false
	r.move(100, 5)
	if got := r.edge(&m, 0, 200, scroll, 200, 1); got != scroll || m.running {
		t.Fatalf("away from the edge it scrolled from %d to %d", scroll, got)
	}
}

// drag presses at from, moves in steps to to and, when drop is set, lets go;
// both are window pixels.
func dragBetween(t *testing.T, win *window, r *input.Router, from, to image.Point, drop bool) {
	t.Helper()
	ev := func(k pointer.Kind, p image.Point) {
		b := pointer.ButtonPrimary
		if k == pointer.Release {
			b = 0
		}
		k2 := k
		if k == pointer.Drag {
			k2 = pointer.Move // the router turns a move with a button held into a drag
		}
		r.Queue(pointer.Event{Kind: k2, Source: pointer.Mouse, Buttons: b, Position: atPoint(p)})
		sideFrame(t, win, r)
	}
	ev(pointer.Press, from)
	for i := 1; i <= 4; i++ {
		ev(pointer.Drag, from.Add(to.Sub(from).Mul(i).Div(4)))
	}
	if drop {
		ev(pointer.Release, to)
		sideFrame(t, win, r)
	}
}

func stripCentre(t *testing.T, win *window, id tabs.TabID) image.Point {
	t.Helper()
	for _, tab := range win.strip.lay.Tabs {
		if tab.ID == id {
			return win.strip.rect.Min.Add(image.Pt(tab.Rect.Min.X+40, tab.Rect.Dy()/2))
		}
	}
	t.Fatalf("tab %d is not in the strip", id)
	return image.Point{}
}

func stripOrder(win *window) (ids []tabs.TabID) {
	for _, tab := range win.strip.lay.Tabs {
		ids = append(ids, tab.ID)
	}
	return ids
}

func spaceKeys(win *window) (keys []string) {
	for _, s := range win.spaces() {
		keys = append(keys, s.Key)
	}
	return keys
}

func TestDraggingATabReordersItsSpace(t *testing.T) {
	win, r, ts := spacesWindow(t)
	a3 := openIn(t, win, osPath("/code/alpha/three"))
	win.mgr.SetActive(ts["a1"].ID)
	sideFrame(t, win, r)
	a1, a2 := ts["a1"].ID, ts["a2"].ID
	from := stripCentre(t, win, a1)
	dragBetween(t, win, r, from, from.Add(image.Pt(900, 0)), true)
	if got := stripOrder(win); !reflect.DeepEqual(got, []tabs.TabID{a2, a3.ID, a1}) {
		t.Fatalf("strip order %v, want a1 last", got)
	}
	if activeID(win) != a1 {
		t.Fatal("the dragged tab is not the shown one")
	}
	if got := spaceKeys(win); !reflect.DeepEqual(got, []string{"key-alpha", "key-beta", shellSpaceKey}) {
		t.Fatalf("spaces moved with a tab: %q", got)
	}
}

func TestClickingATabNeverReorders(t *testing.T) {
	win, r, ts := spacesWindow(t)
	before := stripOrder(win)
	from := stripCentre(t, win, ts["a2"].ID)
	dragBetween(t, win, r, from, from.Add(image.Pt(-4, 2)), true)
	if got := stripOrder(win); !reflect.DeepEqual(got, before) || activeID(win) != ts["a2"].ID {
		t.Fatalf("a click gave order %v and showed %d", got, activeID(win))
	}
}

func TestDraggingASpaceAndShell(t *testing.T) {
	win, r, ts := spacesWindow(t)
	at := func(key string) image.Point { return centre(spaceRect(t, win, key).rect).Add(win.side.at) }
	dragBetween(t, win, r, at("key-beta"), at("key-alpha").Sub(image.Pt(0, 30)), true)
	if got := spaceKeys(win); !reflect.DeepEqual(got, []string{"key-beta", "key-alpha", shellSpaceKey}) {
		t.Fatalf("spaces %q, want beta first", got)
	}
	dragBetween(t, win, r, at(shellSpaceKey), at("key-beta").Sub(image.Pt(0, 30)), true)
	if got := spaceKeys(win); !reflect.DeepEqual(got, []string{shellSpaceKey, "key-beta", "key-alpha"}) {
		t.Fatalf("spaces %q, want Shell first", got)
	}
	if got := win.sessionIDs(); !reflect.DeepEqual(got, []tabs.TabID{ts["s1"].ID, ts["b1"].ID, ts["a1"].ID, ts["a2"].ID}) {
		t.Fatalf("session order %v does not follow the spaces", got)
	}
	openIn(t, win, osPath("/code/gamma/x"))
	dragBetween(t, win, r, at(shellSpaceKey), at("key-alpha").Add(image.Pt(0, 200)), true)
	openIn(t, win, osPath("/code/delta/x"))
	if got := spaceKeys(win); got[len(got)-1] != shellSpaceKey {
		t.Fatalf("spaces %q: Shell put back at the end does not stay there", got)
	}
}

func TestDraggingAnAgentTakesItsWorkers(t *testing.T) {
	win, r, ts := spacesWindow(t)
	w := openIn(t, win, "")
	w.Role, w.Parent = "worker", ts["a1"].ID
	win.mgr.SetActive(ts["a1"].ID)
	sideFrame(t, win, r)
	a1, a2 := ts["a1"].ID, ts["a2"].ID
	if got := stripOrder(win); !reflect.DeepEqual(got, []tabs.TabID{a1, w.ID, a2}) {
		t.Fatalf("strip starts as %v", got)
	}
	p := stripCentre(t, win, w.ID)
	dragBetween(t, win, r, p, p.Add(image.Pt(600, 0)), true)
	if got := stripOrder(win); !reflect.DeepEqual(got, []tabs.TabID{a1, w.ID, a2}) {
		t.Fatalf("a worker was dragged on its own: %v", got)
	}
	p = stripCentre(t, win, a1)
	dragBetween(t, win, r, p, p.Add(image.Pt(600, 0)), true)
	if got := stripOrder(win); !reflect.DeepEqual(got, []tabs.TabID{a2, a1, w.ID}) {
		t.Fatalf("order %v, want the agent and its worker last", got)
	}
}

func TestEscapePutsADragBack(t *testing.T) {
	win, st, r, _, _, _ := spacesFixture(t)
	before := stripOrder(win)
	from := stripCentre(t, win, before[0])
	dragBetween(t, win, r, from, from.Add(image.Pt(400, 0)), false)
	if !win.strip.drag.dragging() {
		t.Fatal("no drag to cancel")
	}
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	sideFrame(t, win, r)
	r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: atPoint(from.Add(image.Pt(400, 0)))})
	sideFrame(t, win, r)
	if got := stripOrder(win); !reflect.DeepEqual(got, before) {
		t.Fatalf("Escape left the order %v, want %v", got, before)
	}
	for _, p := range st.ptys {
		if strings.Contains(p.sent(), "\x1b") {
			t.Fatalf("the shell got the Escape too: %q", p.sent())
		}
	}
}

func TestLosingThePointerPutsADragBack(t *testing.T) {
	win, r, _ := spacesWindow(t)
	before := stripOrder(win)
	from := stripCentre(t, win, before[0])
	dragBetween(t, win, r, from, from.Add(image.Pt(400, 0)), false)
	r.Queue(pointer.Event{Kind: pointer.Cancel})
	sideFrame(t, win, r)
	if win.strip.drag.dragging() || !reflect.DeepEqual(stripOrder(win), before) {
		t.Fatalf("still held %v, order %v, want %v", win.strip.drag.dragging(), stripOrder(win), before)
	}
}

func TestFilteredSpacesDoNotDrag(t *testing.T) {
	win, r, _ := spacesWindow(t)
	focusFilter(t, win, r)
	typeFilter(t, win, r, "a") // alpha and beta
	at := func(key string) image.Point { return centre(spaceRect(t, win, key).rect).Add(win.side.at) }
	dragBetween(t, win, r, at("key-beta"), at("key-alpha").Sub(image.Pt(0, 30)), true)
	if got := spaceKeys(win); got[0] != "key-alpha" {
		t.Fatalf("a filtered list was reordered: %q", got)
	}
}

func TestShellPlaceSurvivesARestart(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sessions.json")
	store, err := sessionstate.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	win, r, _ := spacesWindow(t)
	win.restore = store
	win.moveSpaces([]string{shellSpaceKey, "key-beta", "key-alpha"})
	sideFrame(t, win, r)
	win.captureRestore()
	if err := store.Flush(); err != nil {
		t.Fatal(err)
	}
	win.restore = nil
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	saved, err := sessionstate.Load(p)
	if err != nil || !saved.ShellPlaced || len(saved.Entries) != 4 {
		t.Fatalf("saved %+v, %v", saved, err)
	}

	f, path := restoreFixture(t)
	for i := range saved.Entries {
		saved.Entries[i].Cwd = f.dirs[0] // a folder that exists
	}
	if err := sessionstate.Save(path, saved); err != nil {
		t.Fatal(err)
	}
	f.win.initRestore()
	t.Cleanup(f.win.closeRestore)
	if err := f.win.openStartup(nil); err != nil {
		t.Fatal(err)
	}
	if !f.win.shellPlaced {
		t.Fatal("the restart forgot Shell's place")
	}
	if err := f.win.restore.Flush(); err != nil {
		t.Fatal(err)
	}
	if again, err := sessionstate.Load(path); err != nil || !again.ShellPlaced {
		t.Fatalf("the next save lost it: %+v %v", again, err)
	}
}

// send queues one mouse event at p and draws a frame d later.
func (m *motionRig) send(t *testing.T, k pointer.Kind, p image.Point, d time.Duration) {
	t.Helper()
	b := pointer.ButtonPrimary
	if k == pointer.Release {
		b = 0
	}
	m.r.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: b, Position: atPoint(p)})
	m.frame(t, d)
}

// A drag of a tab and of a space, at two scales: it moves while held, glides
// home when let go, ends on the still picture and then asks for no more frames.
func TestADragSettlesOnTheStillPicture(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		for _, what := range []string{"tab", "space"} {
			t.Run(fmt.Sprintf("%s at %gx", what, scale), func(t *testing.T) {
				m := motionWindow(t, "midnight")
				m.scale = scale
				m.size = m.size.Mul(int(scale))
				a := openIn(t, m.win, osPath("/code/alpha/a"))
				openIn(t, m.win, osPath("/code/alpha/b"))
				openIn(t, m.win, osPath("/code/beta/c"))
				m.win.mgr.SetActive(a.ID)
				m.settle(t)
				px := func(n int) int { return n * int(scale) }
				from, by := stripCentre(t, m.win, a.ID), image.Pt(px(180), 0)
				if what == "space" {
					from = centre(spaceRect(t, m.win, "key-alpha").rect).Add(m.win.side.at)
					by = image.Pt(0, px(30))
				}
				m.send(t, pointer.Press, from, 10*ms)
				m.send(t, pointer.Move, from.Add(by.Div(2)), 10*ms)
				m.send(t, pointer.Move, from.Add(by), 10*ms)
				if !m.asks() {
					t.Fatal("the others do not slide")
				}
				m.settle(t)
				if m.asks() {
					t.Fatal("a drag held still keeps drawing")
				}
				m.send(t, pointer.Release, from.Add(by), 0)
				m.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: atPoint(image.Pt(m.size.X-5, m.size.Y/2))})
				m.frame(t, 60*ms)
				if !m.asks() {
					t.Fatal("it does not glide home")
				}
				m.settle(t)
				if m.asks() {
					t.Fatal("it never comes to rest")
				}
				first := stripOrder(m.win)[0] != a.ID
				if what == "space" {
					first = spaceKeys(m.win)[0] == "key-beta"
				}
				if !first {
					t.Fatal("the order did not change")
				}
				end := m.shot(t)
				m.win.strip.keyOK, m.win.side.cache.drawValid = false, false
				m.win.opt.Config.Motion = "off"
				m.frame(t, time.Second)
				if n, at := samePixels(end, m.shot(t)); n != 0 {
					t.Fatalf("the end differs from the still picture in %d pixels, first at %v", n, at)
				}
			})
		}
	}
}

func mouse(k pointer.Kind, b pointer.Buttons, p image.Point) pointer.Event {
	return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: b, Position: atPoint(p)}
}

// Another button while a tab or space is held puts it back and clicks nothing.
func TestASecondButtonOnlyCancelsADrag(t *testing.T) {
	for i, b := range []pointer.Buttons{pointer.ButtonSecondary, pointer.ButtonTertiary, pointer.ButtonSecondary} {
		escape := i == 2 // Escape first, with the first button still down
		win, r, ts := spacesWindow(t)
		before := stripOrder(win)
		from := stripCentre(t, win, ts["a1"].ID)
		var over image.Point
		for _, tab := range win.strip.lay.Tabs {
			if tab.ID == ts["a2"].ID {
				over = centre(tab.Close).Add(win.strip.rect.Min)
			}
		}
		dragBetween(t, win, r, from, over, false)
		if escape {
			r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
			sideFrame(t, win, r)
		}
		r.Queue(mouse(pointer.Press, pointer.ButtonPrimary|b, over))
		sideFrame(t, win, r)
		r.Queue(mouse(pointer.Release, pointer.ButtonPrimary, over), mouse(pointer.Release, 0, over))
		sideFrame(t, win, r)
		if got := stripOrder(win); !reflect.DeepEqual(got, before) || win.strip.drag.dragging() {
			t.Fatalf("button %v: tabs %v, still held %v; want %v", b, got, win.strip.drag.dragging(), before)
		}

		at := func(key string) image.Point { return centre(spaceRect(t, win, key).rect).Add(win.side.at) }
		spaces, to := spaceKeys(win), at("key-beta").Add(image.Pt(0, 10))
		dragBetween(t, win, r, at("key-alpha"), to, false)
		r.Queue(mouse(pointer.Press, pointer.ButtonPrimary|b, to))
		sideFrame(t, win, r)
		r.Queue(mouse(pointer.Release, pointer.ButtonPrimary, to), mouse(pointer.Release, 0, to))
		sideFrame(t, win, r)
		if got := spaceKeys(win); !reflect.DeepEqual(got, spaces) || activeID(win) != ts["a1"].ID || win.side.drag.dragging() {
			t.Fatalf("button %v: spaces %v, shown %d", b, got, activeID(win))
		}
	}
}

// Two fingers: lifting one never drops what the other holds.
func TestTwoPointersNeverMixUpADrag(t *testing.T) {
	win, r, ts := spacesWindow(t)
	openIn(t, win, osPath("/code/alpha/three"))
	win.mgr.SetActive(ts["a1"].ID)
	sideFrame(t, win, r)
	touch := func(k pointer.Kind, id pointer.ID, p image.Point) {
		e := mouse(k, pointer.ButtonPrimary, p)
		if e.PointerID, e.Source = id, pointer.Touch; k == pointer.Release {
			e.Buttons = 0
		}
		r.Queue(e)
		sideFrame(t, win, r)
	}
	tabs, spaces := stripOrder(win), spaceKeys(win)
	a, b := stripCentre(t, win, tabs[0]), stripCentre(t, win, tabs[1])
	touch(pointer.Press, 1, a)
	touch(pointer.Press, 2, b)
	touch(pointer.Release, 1, a)
	touch(pointer.Release, 2, b)
	if got := stripOrder(win); !reflect.DeepEqual(got, tabs) {
		t.Errorf("tabs %v, want %v", got, tabs)
	}
	at := func(key string) image.Point { return centre(spaceRect(t, win, key).rect).Add(win.side.at) }
	a, b = at("key-alpha"), at("key-beta")
	touch(pointer.Press, 3, a)
	touch(pointer.Press, 4, b)
	touch(pointer.Release, 3, a)
	touch(pointer.Release, 4, b)
	if got := spaceKeys(win); !reflect.DeepEqual(got, spaces) {
		t.Errorf("spaces %q, want %q", got, spaces)
	}
	// One finger alone still drags.
	a = stripCentre(t, win, stripOrder(win)[1]) // not the tab just clicked: that is a double click
	before := stripOrder(win)
	touch(pointer.Press, 5, a)
	touch(pointer.Move, 5, a.Add(image.Pt(600, 0)))
	touch(pointer.Release, 5, a.Add(image.Pt(600, 0)))
	if got := stripOrder(win); reflect.DeepEqual(got, before) {
		t.Error("a finger cannot drag a tab")
	}
}

// The tour ends a drag at once, and the sidebar is not left painted mid-drag.
func TestTheTourLeavesNoHeldPicture(t *testing.T) {
	win, r, _ := spacesWindow(t)
	from := centre(spaceRect(t, win, "key-alpha").rect).Add(win.side.at)
	dragBetween(t, win, r, from, from.Add(image.Pt(0, 90)), false)
	draws := win.side.cache.draws
	win.openTour(true)
	sideFrame(t, win, r)
	if win.side.cache.draws == draws {
		t.Fatal("the sidebar kept the picture of the held space")
	}
}

// A press whose release never came does not eat the next click.
func TestALostReleaseDoesNotEatTheNextClick(t *testing.T) {
	win, r, ts := spacesWindow(t)
	from := stripCentre(t, win, ts["a1"].ID)
	dragBetween(t, win, r, from, from.Add(image.Pt(20, 0)), false)
	r.Queue(mouse(pointer.Press, pointer.ButtonPrimary, stripCentre(t, win, ts["a2"].ID)))
	sideFrame(t, win, r)
	if activeID(win) != ts["a2"].ID {
		t.Fatal("the click was lost")
	}
}

// All in one frame: the move that starts a drag, Escape, and letting go.
func TestEscapeInTheSameFrameAsTheMove(t *testing.T) {
	for _, what := range []string{"tab", "space"} {
		win, st, r, a1, _, _ := spacesFixture(t)
		from, to := stripCentre(t, win, a1.ID), image.Point{}
		to = from.Add(image.Pt(400, 0))
		if what == "space" {
			from = centre(spaceRect(t, win, win.spaceKeyOf(a1.ID)).rect).Add(win.side.at)
			to = from.Add(image.Pt(0, 90))
		}
		tabs, spaces := stripOrder(win), spaceKeys(win)
		r.Queue(mouse(pointer.Press, pointer.ButtonPrimary, from))
		sideFrame(t, win, r)
		r.Queue(mouse(pointer.Move, pointer.ButtonPrimary, to), key.Event{Name: key.NameEscape, State: key.Press}, mouse(pointer.Release, 0, to))
		sideFrame(t, win, r)
		sideFrame(t, win, r)
		if !reflect.DeepEqual(stripOrder(win), tabs) || !reflect.DeepEqual(spaceKeys(win), spaces) {
			t.Errorf("%s: Escape did not put it back: %v %v", what, stripOrder(win), spaceKeys(win))
		}
		for _, p := range st.ptys {
			if strings.Contains(p.sent(), "\x1b") {
				t.Errorf("%s: the shell got the Escape", what)
			}
		}
	}
}

// The place it is let go at counts, not the last move before it.
func TestTheReleaseDecidesThePlace(t *testing.T) {
	for _, tc := range []struct {
		space    bool
		last, up int // from the press, in percent of an item
		moves    bool
	}{{false, 45, 60, true}, {false, 60, 45, false}, {true, 45, 60, true}, {true, 60, 45, false}} {
		win, r, ts := spacesWindow(t)
		by := func(pc int) image.Point { return image.Pt(win.strip.lay.Tabs[0].Rect.Dx()*pc/100, 0) }
		from := stripCentre(t, win, ts["a1"].ID)
		if tc.space {
			from = centre(spaceRect(t, win, "key-alpha").rect).Add(win.side.at)
			by = func(pc int) image.Point { return image.Pt(0, 42*pc/100) }
		}
		r.Queue(mouse(pointer.Press, pointer.ButtonPrimary, from))
		sideFrame(t, win, r)
		r.Queue(mouse(pointer.Move, pointer.ButtonPrimary, from.Add(by(tc.last))))
		sideFrame(t, win, r)
		r.Queue(mouse(pointer.Release, 0, from.Add(by(tc.up))))
		sideFrame(t, win, r)
		moved := stripOrder(win)[0] != ts["a1"].ID
		if tc.space {
			moved = spaceKeys(win)[0] != "key-alpha"
		}
		if moved != tc.moves {
			t.Errorf("%+v: moved %v", tc, moved)
		}
	}
}

// Few spaces over many agents: the edge scrolls no further than the spaces go.
func TestADraggedSpaceStaysInView(t *testing.T) {
	m := motionWindow(t, "midnight")
	a := openIn(t, m.win, osPath("/code/alpha/a"))
	for range 25 {
		setAgent(m.win, openIn(t, m.win, osPath("/code/beta/b")).ID, agentState{claude: true, running: true})
	}
	m.win.mgr.SetActive(a.ID)
	m.settle(t)
	if m.win.side.hits.scrollMax == 0 {
		t.Fatal("the list does not scroll")
	}
	from := centre(spaceRect(t, m.win, "key-alpha").rect).Add(m.win.side.at)
	bottom := image.Pt(from.X, m.win.side.at.Y+m.win.side.hits.list.Max.Y-5)
	m.send(t, pointer.Press, from, 10*ms)
	m.send(t, pointer.Move, bottom, 10*ms)
	for range 40 {
		m.frame(t, 50*ms)
	}
	if m.win.side.st.scroll != 0 || m.asks() {
		t.Fatalf("scrolled to %d and still drawing %v; every space was in view", m.win.side.st.scroll, m.asks())
	}
}

func TestSwitchingAwayDropsADrag(t *testing.T) {
	for name, away := range map[string]func(*window){
		"rail": func(w *window) { w.setSideMode(sideRail) },
		"tour": func(w *window) { w.openTour(true) },
	} {
		win, r, ts := spacesWindow(t)
		spaces := spaceKeys(win)
		from := centre(spaceRect(t, win, "key-alpha").rect).Add(win.side.at)
		to := from.Add(image.Pt(0, 90))
		dragBetween(t, win, r, from, to, false)
		away(win)
		sideFrame(t, win, r)
		r.Queue(mouse(pointer.Release, 0, to))
		sideFrame(t, win, r)
		if win.side.drag.moving() || !reflect.DeepEqual(spaceKeys(win), spaces) {
			t.Errorf("%s: still held %v, spaces %v", name, win.side.drag.moving(), spaceKeys(win))
		}
		if name == "tour" {
			win.closeTour()
			sideFrame(t, win, r)
			from = stripCentre(t, win, ts["a1"].ID)
			dragBetween(t, win, r, from, from.Add(image.Pt(300, 0)), false)
			away(win)
			sideFrame(t, win, r)
			if win.strip.drag.moving() {
				t.Error("tour: the tab is still held")
			}
		}
	}
}

// Pictures of a held tab, a held space and an agent held with its worker.
func TestRenderDragging(t *testing.T) {
	dir := os.Getenv("KAZE_DRAG_RENDER_DIR")
	if dir == "" {
		t.Skip("set KAZE_DRAG_RENDER_DIR to write the pictures")
	}
	size := image.Pt(1000, 600+stripHeightDp)
	win, r, ts := spacesWindow(t)
	openIn(t, win, osPath("/code/alpha/three"))
	win.mgr.SetActive(ts["a1"].ID)
	sideFrame(t, win, r)
	from := stripCentre(t, win, ts["a1"].ID)
	dragBetween(t, win, r, from, from.Add(image.Pt(170, 0)), false)
	sideShot(t, win, r, size, filepath.Join(dir, "tab.png"))

	win, r, _ = spacesWindow(t)
	from = centre(spaceRect(t, win, "key-alpha").rect).Add(win.side.at)
	dragBetween(t, win, r, from, from.Add(image.Pt(0, 34)), false)
	sideShot(t, win, r, size, filepath.Join(dir, "space.png"))

	win, r, ts = spacesWindow(t)
	w := openIn(t, win, "")
	w.Role, w.Parent = "worker", ts["a1"].ID
	win.mgr.SetActive(ts["a1"].ID)
	sideFrame(t, win, r)
	from = stripCentre(t, win, ts["a1"].ID)
	dragBetween(t, win, r, from, from.Add(image.Pt(90, 0)), false)
	sideShot(t, win, r, size, filepath.Join(dir, "worker.png"))
}
