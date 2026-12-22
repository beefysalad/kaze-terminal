package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/bench"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Motion in Settings. The clock is gtx.Now; nothing sleeps.

const sms = time.Millisecond

func TestSettingsMotionRowSavesAndApplies(t *testing.T) {
	m := motionWindow(t, "midnight")
	m.win.cfgPath = filepath.Join(t.TempDir(), "config.toml")
	rows := appearanceRows(m.win)
	i := slices.IndexFunc(rows, func(r settingRow) bool { return r.label == "Animated status" })
	if i < 0 || i+1 >= len(rows) || rows[i+1].label != "Motion" {
		t.Fatal("no Motion row after Animated status")
	}
	row := rows[i+1]
	if row.hint != "Off makes every change instant." || len(row.ctrls) != 1 {
		t.Fatalf("row %+v", row)
	}
	if k := row.ctrls[0]; k.kind != ctlSegmented || k.id != "motion" || k.selected != 0 || !slices.Equal(k.options, []string{"Full", "Off"}) {
		t.Fatalf("control %+v", k)
	}
	m.win.openSettings()
	m.settle(t)
	for _, tc := range []struct {
		arg  int
		want string
	}{{1, "off"}, {0, "full"}} {
		m.win.activate("motion", tc.arg)
		if m.win.opt.Config.Motion != tc.want {
			t.Fatalf("config %q, want %q", m.win.opt.Config.Motion, tc.want)
		}
		file, err := os.ReadFile(m.win.cfgPath)
		if err != nil || !strings.Contains(string(file), `motion = "`+tc.want+`"`) {
			t.Fatalf("saved %q (%v), want %s", file, err, tc.want)
		}
		if tc.want == "off" && m.win.motion.on {
			t.Fatal("motion still on in the frame that turned it off")
		}
		if got := appearanceRows(m.win)[i+1].ctrls[0].selected; got != tc.arg {
			t.Fatalf("selected %d, want %d", got, tc.arg)
		}
	}
}

// motionKit is a settings sheet with a switch and a segmented control, a switch
// that can be taken away, enough rows to scroll, and a second page.
type motionKit struct {
	*motionRig
	on, extra bool
	pick      int
}

func kitSheet(t *testing.T, cfg string) *motionKit {
	t.Helper()
	k := &motionKit{motionRig: motionWindow(t, "midnight")}
	k.size = image.Pt(1200, 800)
	k.win.opt.Config.Motion = cfg
	rows := func(*window) []settingRow {
		out := []settingRow{
			{label: "Switch", ctrls: []ctrl{{kind: ctlToggle, id: "t", on: k.on}}},
			{label: "Pick", ctrls: []ctrl{{kind: ctlSegmented, id: "s", options: []string{"One", "Two", "Three"}, selected: k.pick}}},
			{label: "Shape", ctrls: []ctrl{{kind: ctlSegmented, id: "c", options: []string{"Block", "Bar", "Underline"}, selected: k.pick, cursorChips: true}}},
		}
		if k.extra {
			out = append(out, settingRow{label: "Extra", ctrls: []ctrl{{kind: ctlToggle, id: "x", on: k.on}}})
		}
		for range 12 {
			out = append(out, settingRow{label: "Filler"})
		}
		return out
	}
	act := func(_ *window, id string, arg int) {
		switch id {
		case "t":
			k.on = arg == 1
		case "s", "c":
			k.pick = arg
		}
	}
	k.win.set.sections = []settingsSection{{title: "Kit", rows: rows, act: act}, {title: "Other", rows: rows, act: act}}
	k.win.openSettings()
	k.settle(t)
	return k
}

// fill is where control id's selected cell or knob was last painted.
func (k *motionKit) fill(t *testing.T, id string) image.Rectangle {
	t.Helper()
	g := k.win.set.fills[animKey{id: id}]
	if g == nil {
		t.Fatalf("control %q has no glide", id)
	}
	return g.at
}

func (k *motionKit) click(t *testing.T, r image.Rectangle) {
	t.Helper()
	p := r.Min.Add(r.Size().Div(2))
	k.r.Queue(pressEv(p), releaseEv(p))
	k.frame(t, sms)
}

func strictlyBetween(v, a, b int) bool { return v > min(a, b) && v < max(a, b) }

func TestSettingsSwitchAndCellsGlide(t *testing.T) {
	k := kitSheet(t, "full")
	from := map[string]image.Rectangle{"t": k.fill(t, "t"), "s": k.fill(t, "s"), "c": k.fill(t, "c")}
	if k.asks() {
		t.Fatal("a settled sheet asks for frames")
	}
	k.on, k.pick = true, 2
	k.frame(t, sms)
	if !k.asks() {
		t.Fatal("no frame asked for while gliding")
	}
	k.frame(t, 40*sms)
	mid := map[string]image.Rectangle{"t": k.fill(t, "t"), "s": k.fill(t, "s"), "c": k.fill(t, "c")}
	k.settle(t)
	for id, a := range from {
		b := k.fill(t, id)
		if a == b || !strictlyBetween(mid[id].Min.X, a.Min.X, b.Min.X) {
			t.Errorf("%s went %v, %v, %v", id, a, mid[id], b)
		}
	}
	if k.asks() {
		t.Fatal("frames asked for after the glide")
	}
}

func TestSettingsClickDuringGlideHitsNewLayout(t *testing.T) {
	k := kitSheet(t, "full")
	cells := slices.Clone(controlsOf(k.win, "s"))
	k.click(t, cells[2].rect)
	k.frame(t, 40*sms)
	mid := k.fill(t, "s")
	k.click(t, cells[0].rect)
	if k.pick != 0 {
		t.Fatalf("a click mid-glide chose %d, want 0", k.pick)
	}
	if got := k.fill(t, "s"); strictlyBetween(got.Min.X, 0, 4) || got.Min.X > mid.Min.X+20 || !k.asks() {
		t.Fatalf("the fill did not carry on from %v: %v", mid, got)
	}
	// A menu click shows the new page at once: its controls answer mid-glide.
	k.click(t, k.win.set.nav[1].rect)
	if k.win.set.section != 1 {
		t.Fatal("menu click ignored")
	}
	k.click(t, controlsOf(k.win, "s")[1].rect)
	if k.pick != 1 || !k.asks() {
		t.Fatalf("pick %d, asks %v", k.pick, k.asks())
	}
}

func TestSettingsMenuFillGlides(t *testing.T) {
	m := motionWindow(t, "midnight")
	m.size = image.Pt(1200, 800)
	m.win.openSettings()
	m.settle(t)
	from, to := m.win.set.menuFill.at, m.win.set.nav[3].rect
	if from != m.win.set.nav[0].rect {
		t.Fatalf("fill %v, want %v", from, m.win.set.nav[0].rect)
	}
	p := to.Min.Add(to.Size().Div(2))
	m.r.Queue(pressEv(p), releaseEv(p))
	m.frame(t, sms)
	m.frame(t, 40*sms)
	if got := m.win.set.menuFill.at; !strictlyBetween(got.Min.Y, from.Min.Y, to.Min.Y) || !m.asks() {
		t.Fatalf("mid glide %v between %v and %v, asks %v", got, from, to, m.asks())
	}
	m.settle(t)
	if got := m.win.set.menuFill.at; got != to || m.asks() {
		t.Fatalf("ended at %v, want %v; asks %v", got, to, m.asks())
	}
}

func TestSettingsGlidesAreInstant(t *testing.T) {
	for name, setup := range map[string]func(*motionKit){
		"motion off": func(k *motionKit) { k.win.opt.Config.Motion = "off" },
		"unfocused":  func(k *motionKit) { k.win.focused = false },
		"bench":      func(k *motionKit) { k.win.bench = new(bench.Recorder) },
	} {
		t.Run(name, func(t *testing.T) {
			k := kitSheet(t, "full")
			setup(k)
			k.frame(t, time.Second)
			k.on, k.pick = true, 2
			k.win.selectSection(1)
			k.frame(t, sms)
			if got, want := k.fill(t, "s"), controlsOf(k.win, "s")[2].rect; got.Dx() != want.Dx() {
				t.Fatalf("cell %v, want %v", got, want)
			}
			if k.win.set.menuFill.at != k.win.set.nav[1].rect || k.asks() {
				t.Fatalf("menu %v want %v, asks %v", k.win.set.menuFill.at, k.win.set.nav[1].rect, k.asks())
			}
			at := k.fill(t, "s")
			k.frame(t, time.Second)
			if k.fill(t, "s") != at {
				t.Fatal("the cell was not there at once")
			}
		})
	}
}

func TestSettingsGlideEndsLikeMotionOff(t *testing.T) {
	var shots []*image.RGBA
	for _, cfg := range []string{"full", "off"} {
		k := kitSheet(t, cfg)
		k.on, k.pick = true, 2
		k.win.selectSection(1)
		k.settle(t)
		shots = append(shots, k.shot(t))
	}
	if n, at := redrawn(shots[0], shots[1]); n != 0 {
		t.Fatalf("%d pixels differ, first at %v", n, at)
	}
}

func TestSettingsGlideSnaps(t *testing.T) {
	for name, disturb := range map[string]func(*testing.T, *motionKit){
		"scroll":        func(_ *testing.T, k *motionKit) { k.win.set.scroll = 20 },
		"resize":        func(_ *testing.T, k *motionKit) { k.size.X -= 40 },
		"filter typing": func(_ *testing.T, k *motionKit) { k.win.set.cmdFilter = "a" },
		"search typing": func(_ *testing.T, k *motionKit) { k.win.wsp.query = "a" },
		"theme change":  func(_ *testing.T, k *motionKit) { th, _ := theme.ByKey("washi"); k.win.applyTheme(th) },
		"DPI change":    func(_ *testing.T, k *motionKit) { k.scale = 1.25 },
		"page change": func(t *testing.T, k *motionKit) {
			k.win.selectSection(1)
		},
		"page left and back": func(t *testing.T, k *motionKit) {
			k.win.selectSection(1)
			k.frame(t, sms)
			k.win.selectSection(0)
		},
		"reopened": func(t *testing.T, k *motionKit) {
			k.win.closeSettings()
			k.settle(t)
			k.win.openSettings()
		},
	} {
		t.Run(name, func(t *testing.T) {
			k := kitSheet(t, "full")
			disturb(t, k)
			k.on, k.pick = true, 2
			k.frame(t, sms)
			got := map[string]image.Rectangle{"t": k.fill(t, "t"), "s": k.fill(t, "s"), "c": k.fill(t, "c")}
			k.settle(t)
			for id, r := range got {
				if at := k.fill(t, id); at != r {
					t.Errorf("%s was at %v on its way to %v", id, r, at)
				}
			}
		})
	}
}

func TestSettingsGlideSnapsAsControlComesAndGoes(t *testing.T) {
	k := kitSheet(t, "full")
	k.extra = true
	k.settle(t)
	off := k.fill(t, "x")
	k.extra = false
	k.frame(t, sms)
	k.extra, k.on = true, true
	k.frame(t, sms)
	got := k.fill(t, "x")
	k.settle(t)
	if at := k.fill(t, "x"); at != got || at == off {
		t.Fatalf("switch was at %v on its way to %v (off %v)", got, at, off)
	}
}

func TestSettingsGlideAddsNoAllocations(t *testing.T) {
	count := func(cfg string) float64 {
		k := kitSheet(t, cfg)
		k.frame(t, sms)
		return testing.AllocsPerRun(20, func() { k.frame(t, 16*sms) })
	}
	if full, off := count("full"), count("off"); full > off {
		t.Fatalf("%v allocations on an unchanged frame with motion, %v without", full, off)
	}
}

// redrawn is samePixels for text laid over a dim: the headless GPU antialiases
// the same ops a few levels apart from one render to the next, so only a pixel
// further off than that counts. A fade or glide left part way is far further.
func redrawn(a, b *image.RGBA) (int, image.Point) {
	n, first := 0, image.Point{}
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y-statusDp; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			d := func(u, v uint8) int { return max(int(u)-int(v), int(v)-int(u)) }
			if max(d(p.R, q.R), d(p.G, q.G), d(p.B, q.B)) > 8 {
				if n == 0 {
					first = image.Pt(x, y)
				}
				n++
			}
		}
	}
	return n, first
}
