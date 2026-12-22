package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/motion"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// motionEvery is the gap between the frames of a running transition.
const motionEvery = 16 * time.Millisecond

// motionGate is the window's one say on motion. frame opens it at the top of a
// frame (beginMotion) and closes it at the end (end), which asks for the next
// frame only while something drawn this frame is still moving. Anything that
// animates, the settings sheet included, goes through it:
//
//	at := win.motion.glide(&g, target, key, sig)  // a selection fill
//	v := win.motion.value(&f, target)             // a number, such as a knob
//	a := win.motion.fade(&p, shown)               // a surface's alpha
//
// Hit rects and state change at once; only what is painted follows these.
type motionGate struct {
	now     time.Time
	on      bool
	running bool
	frame   uint64
	// epoch counts theme, DPI and window size changes; a glide snaps across one.
	epoch  uint64
	theme  theme.Chrome
	metric unit.Metric
	size   image.Point
}

// beginMotion opens the gate for this frame. Motion is off when the setting
// says so, when the window is not focused, in bench mode, and with no clock.
func (win *window) beginMotion(gtx layout.Context) {
	m := &win.motion
	m.frame++
	m.now, m.running = gtx.Now, false
	m.on = win.opt.Config.Motion != "off" && win.focused && win.bench == nil && !gtx.Now.IsZero()
	if th, size := win.ui.th, gtx.Constraints.Max; th != m.theme || gtx.Metric != m.metric || size != m.size {
		m.theme, m.metric, m.size = th, gtx.Metric, size
		m.epoch++
	}
}

// dur is d while motion is on, else zero, which makes a transition immediate.
func (m *motionGate) dur(d time.Duration) time.Duration {
	if !m.on {
		return 0
	}
	return d
}

// more notes that something is still moving.
func (m *motionGate) more(running bool) { m.running = m.running || running }

// end asks for the next frame while something moves; nothing moving asks nothing.
func (m *motionGate) end(gtx layout.Context) {
	if m.running {
		gtx.Execute(op.InvalidateCmd{At: m.now.Add(motionEvery)})
	}
}

// value glides f towards target and returns where it is now.
func (m *motionGate) value(f *motion.Float, target float32) float32 {
	f.Set(target, m.now, m.dur(motion.Glide))
	v, running := f.Value(m.now)
	m.more(running)
	return v
}

// glider is one selection fill. The zero value is ready.
type glider struct {
	rect     motion.Rect
	to, at   image.Rectangle // the target, and what was last painted
	key, sig uint64
	seen     uint64 // the frame it was last painted
}

// glide is where to paint a selection fill this frame, on its way to to. key
// names what is selected and sig everything else that places it. It glides only
// when the selection moves in an unchanged list: it snaps on the first frame,
// after a frame without a visible selection (an empty to), when sig, the theme,
// the DPI or the window size changed, and when the same selection moved.
func (m *motionGate) glide(g *glider, to image.Rectangle, key uint64, sig sigHash) image.Rectangle {
	if to.Empty() {
		g.seen, g.at = 0, image.Rectangle{}
		return g.at
	}
	sig.add(int(m.epoch))
	if g.seen == 0 || g.seen+1 < m.frame || uint64(sig) != g.sig || (key == g.key && to != g.to) {
		g.rect.Snap(to)
	} else {
		g.rect.Set(to, m.now, m.dur(motion.Glide))
	}
	g.to, g.key, g.sig, g.seen = to, key, uint64(sig), m.frame
	at, running := g.rect.Value(m.now)
	m.more(running)
	g.at = at
	return at
}

// segment is c.segmented with the chosen cell on its way to on. cell names the
// choice; cells are all the control's cells, so a relayout snaps.
func (win *window) segment(gtx layout.Context, g *glider, track, on image.Rectangle, cell int, cells ...image.Rectangle) {
	var sig sigHash
	sig.rect(track)
	for _, r := range cells {
		sig.rect(r)
	}
	win.ui.segmented(gtx, track, win.motion.glide(g, on, uint64(cell), sig))
}

// sigHash is an FNV-1a hash of what places a selection, built without
// allocating. The zero value is ready.
type sigHash uint64

func (h *sigHash) add(vs ...int) {
	x := uint64(*h)
	if x == 0 {
		x = 14695981039346656037
	}
	for _, v := range vs {
		x = (x ^ uint64(v)) * 1099511628211
	}
	*h = sigHash(x)
}

func (h *sigHash) rect(r image.Rectangle) { h.add(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y) }

func (h *sigHash) float(f float32) { h.add(int(math.Float32bits(f))) }

func (h *sigHash) str(s string) {
	h.add(len(s))
	for i := range len(s) {
		h.add(int(s[i]))
	}
}
