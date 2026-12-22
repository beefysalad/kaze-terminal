package ui

import (
	"image"
	"image/color"
	"os"
	"strings"
	"unicode"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/image/math/fixed"

	"github.com/beefysalad/kaze-terminal/assets/fonts"
	"github.com/beefysalad/kaze-terminal/internal/render"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

const chromeFace = "Geist"
const monoFace = "JetBrains Mono"

// chrome draws the title bar, sidebar and status bar with Gio's shaper over the bundled fonts.
type chrome struct {
	shaper    *text.Shaper
	toastHits []toastHit
	th        theme.Chrome
	surf      surfaces        // the current theme's shades, derived once per theme
	bars      barInks         // the bars' and popovers' colours, likewise
	inks      fillInks        // the strip's and dock's text on each fill, likewise
	ansi      [16]color.NRGBA // the terminal's ANSI colors, for workspace members

	faces     []font.FontFace
	ink       sideInk           // sideInk for inkFor and inkMag
	inkFor    theme.Chrome      // the theme ink was worked out for
	inkMag    color.NRGBA       // and its magenta
	inkSurf   surfaces          // and the shades it was nudged against
	palK      *palInk           // the palette's colours for th; nil until drawn
	setK      inkCache          // setInk's colours for th
	palBadges []image.Rectangle // the palette's badge rects, reused across frames
	covered   map[rune]bool     // rune -> some face has it
	loaded    map[string]bool   // system font files already added

	animate   bool // this frame draws the running mark spinning (set by beginStatusFrame)
	animDrawn bool // an animated mark was drawn this frame, so the next phase needs a frame
}

func newChrome() *chrome {
	var faces []font.FontFace
	for _, src := range []struct {
		data   []byte
		name   string
		weight font.Weight
	}{
		{fonts.SansRegular, chromeFace, font.Normal}, {fonts.SansSemiBold, chromeFace, font.SemiBold}, {fonts.SansBold, chromeFace, font.Bold}, {fonts.MonoRegular, monoFace, font.Normal}, {fonts.MonoBold, monoFace, font.Bold}, {fonts.CJK, "Noto Sans JP", font.Normal},
	} {
		f, err := opentype.Parse(src.data)
		if err != nil {
			panic("ui: bundled font does not parse: " + err.Error()) // embedded at build time
		}
		ff := font.FontFace{Font: font.Font{Typeface: font.Typeface(src.name), Weight: src.weight}, Face: f}
		if src.name != "Noto Sans JP" {
			faces = append(faces, ff)
		} else {
			faces = append(faces, atChromeWeights(ff)...)
		}
	}
	def := theme.Default()
	c := &chrome{
		shaper:  text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces)),
		faces:   faces,
		covered: map[rune]bool{},
		loaded:  map[string]bool{},
		th:      def.UI,
		surf:    surfacesFor(def),
		bars:    barInksFor(def.UI, surfacesFor(def)),
		ansi:    def.Term.ANSI,
	}
	c.inks = fillInksFor(c)
	return c
}

// setTheme switches the colors the next frame draws with.
func (c *chrome) setTheme(t theme.Theme) {
	c.th, c.ansi = t.UI, t.Term.ANSI
	c.surf = surfacesFor(t)
	c.bars = barInksFor(t.UI, c.surf)
	c.inks = fillInksFor(c)
	c.palK = nil
}

// fit makes s drawable: for each rune the bundled fonts lack, it adds the system font
// the terminal grid would use (once, only now), and drops runes no font has so a title never shows a box.
func (c *chrome) fit(s string) string {
	added := false
	var out *strings.Builder // nil until a rune is changed or dropped
	for i, r := range s {
		keep, w := true, r
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			w = ' '
		case !c.usable(r, &added):
			keep = false
		}
		if out == nil && (!keep || w != r) {
			out = &strings.Builder{}
			out.WriteString(s[:i])
		}
		if out != nil && keep {
			out.WriteRune(w)
		}
	}
	if added {
		c.shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(c.faces))
	}
	if out == nil {
		return s
	}
	return out.String()
}

// maxCovered bounds the rune cache; a hostile title stream cannot grow it forever.
const maxCovered = 4096

// maxFontFile keeps big collections and emoji fonts out of memory; their runes are trimmed.
var maxFontFile int64 = 8 << 20

// usable reports whether r can be drawn, loading its system font on first need.
func (c *chrome) usable(r rune, added *bool) bool {
	if ok, seen := c.covered[r]; seen {
		return ok
	}
	ok := false
	// Cf covers bidi overrides and zero-width marks; Zl/Zp would break the one-line label.
	if !unicode.IsControl(r) && !unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
		ok = render.BundledCovers(r)
		if !ok {
			if p := render.SystemFontFor(r); p != "" {
				var fresh bool
				ok, fresh = c.addFont(p)
				*added = *added || fresh
			}
		}
	}
	if len(c.covered) >= maxCovered {
		clear(c.covered)
	}
	c.covered[r] = ok
	return ok
}

// addFont parses a system font file into the collection. fresh is true only when this call
// added faces; a bad or oversized file adds nothing and is not retried.
func (c *chrome) addFont(path string) (ok, fresh bool) {
	if done, seen := c.loaded[path]; seen {
		return done, false
	}
	defer func() {
		if recover() != nil {
			ok, fresh = false, false
		}
		c.loaded[path] = ok
	}()
	if st, err := os.Stat(path); err != nil || st.Size() > maxFontFile {
		return false, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, false
	}
	ff, err := opentype.ParseCollection(data)
	if err != nil || len(ff) == 0 {
		return false, false
	}
	for _, f := range ff {
		c.faces = append(c.faces, atChromeWeights(f)...)
	}
	return true, true
}

// chromeWeights are the weights chrome text is drawn at besides Normal.
var chromeWeights = [...]font.Weight{font.Medium, font.SemiBold, font.Bold}

// atChromeWeights lists a fallback face again under each chrome weight. The font
// matcher only falls back to a face of the asked weight, so a rune only a fallback
// font has (◐, ⎇, Japanese) drew as an empty box in Medium or SemiBold text (#124).
func atChromeWeights(f font.FontFace) []font.FontFace {
	out := []font.FontFace{f}
	for _, w := range chromeWeights {
		if w != f.Font.Weight {
			a := f
			a.Font.Weight = w
			out = append(out, a)
		}
	}
	return out
}

// label records one line of text so its size is known before it is placed.
func (c *chrome) label(gtx layout.Context, s string, size unit.Sp, col color.NRGBA) (op.CallOp, image.Point) {
	return c.labelW(gtx, s, size, col, font.Normal)
}

// labelW is label at weight w.
func (c *chrome) labelW(gtx layout.Context, s string, size unit.Sp, col color.NRGBA, w font.Weight) (op.CallOp, image.Point) {
	call, d := c.labelDims(gtx, s, size, col, w)
	return call, d.Size
}

// labelDims is labelW with the full dimensions, baseline included.
func (c *chrome) labelDims(gtx layout.Context, s string, size unit.Sp, col color.NRGBA, w font.Weight) (op.CallOp, layout.Dimensions) {
	return c.labelFaceDims(gtx, s, size, col, w, chromeFace)
}

func (c *chrome) labelFaceDims(gtx layout.Context, s string, size unit.Sp, col color.NRGBA, w font.Weight, face font.Typeface) (op.CallOp, layout.Dimensions) {
	s = c.fit(s)
	m := op.Record(gtx.Ops)
	mat := op.Record(gtx.Ops)
	paint.ColorOp{Color: col}.Add(gtx.Ops)
	matc := mat.Stop()
	lg := gtx
	lg.Constraints = layout.Constraints{Max: image.Pt(1<<16, 1<<16)}
	d := widget.Label{MaxLines: 1}.Layout(lg, c.shaper, font.Font{Typeface: face, Weight: w}, size, s, matc)
	return m.Stop(), d
}

func place(ops *op.Ops, call op.CallOp, at image.Point) {
	t := op.Offset(at).Push(ops)
	call.Add(ops)
	t.Pop()
}

// captionBG is a button's background: pressed while held over it, hover when only hovered.
func (c *chrome) captionBG(btn captionButton, st captionState) (color.NRGBA, bool) {
	hover, press := c.th.CapHover, c.th.CapPress
	if btn == capClose {
		hover, press = c.th.CloseHover, c.th.ClosePress
	}
	switch {
	case st.pressed == btn && st.hover == btn:
		return press, true
	case st.pressed == capNone && st.hover == btn:
		return hover, true
	}
	return color.NRGBA{}, false
}

// captionGlyph is the 10dp line drawing for a button, centred in r. Lines sit half a
// stroke inside their box so a 1px stroke lands on whole pixels.
func captionGlyph(gtx layout.Context, btn captionButton, r image.Rectangle, maximized bool) clip.Op {
	sw := float32(max(gtx.Dp(1), 1))
	n := gtx.Dp(10)
	x0 := float32(r.Min.X + (r.Dx()-n)/2)
	y0 := float32(r.Min.Y + (r.Dy()-n)/2)
	s, h, d := float32(n), sw/2, float32(gtx.Dp(2))
	var p clip.Path
	p.Begin(gtx.Ops)
	box := func(x1, y1, x2, y2 float32) {
		p.MoveTo(f32.Pt(x1+h, y1+h))
		p.LineTo(f32.Pt(x2-h, y1+h))
		p.LineTo(f32.Pt(x2-h, y2-h))
		p.LineTo(f32.Pt(x1+h, y2-h))
		p.Close()
	}
	switch {
	case btn == capMinimize:
		y := y0 + float32(n/2) + h
		p.MoveTo(f32.Pt(x0, y))
		p.LineTo(f32.Pt(x0+s, y))
	case btn == capMaximize && !maximized:
		box(x0, y0, x0+s, y0+s)
	case btn == capMaximize:
		box(x0, y0+d, x0+s-d, y0+s) // front window
		// Back window: only its top and right edges show.
		p.MoveTo(f32.Pt(x0+d+h, y0+d))
		p.LineTo(f32.Pt(x0+d+h, y0+h))
		p.LineTo(f32.Pt(x0+s-h, y0+h))
		p.LineTo(f32.Pt(x0+s-h, y0+s-d-h))
		p.LineTo(f32.Pt(x0+s-d, y0+s-d-h))
	case btn == capClose:
		p.MoveTo(f32.Pt(x0, y0))
		p.LineTo(f32.Pt(x0+s, y0+s))
		p.MoveTo(f32.Pt(x0+s, y0))
		p.LineTo(f32.Pt(x0, y0+s))
	}
	return clip.Stroke{Path: p.End(), Width: sw}.Op()
}

// textWidth follows Label's logical glyph bounds without recording semantic,
// path or paint operations. The shaper still handles kerning and fallback.
func (c *chrome) textWidth(gtx layout.Context, s string, size unit.Sp, face font.Font) int {
	s = c.fit(s)
	c.shaper.LayoutString(text.Parameters{Font: face, PxPerEm: fixed.I(gtx.Sp(size)),
		MaxLines: 1, MaxWidth: 1 << 16, Locale: gtx.Locale}, s)
	first, lo, hi := true, 0, 0
	for g, ok := c.shaper.NextGlyph(); ok; g, ok = c.shaper.NextGlyph() {
		if g.Flags&text.FlagLineBreak != 0 && g.Flags&text.FlagParagraphBreak != 0 {
			break
		}
		left, right := g.X.Floor(), (g.X + g.Advance).Ceil()
		if first {
			lo, hi, first = left, right, false
		}
		lo, hi = min(lo, left), max(hi, right)
	}
	return hi - lo
}

// faceText draws pre-fitted document text using its cached face.
func (c *chrome) faceText(gtx layout.Context, s string, size unit.Sp, f font.Font, col color.NRGBA) (op.CallOp, image.Point) {
	m := op.Record(gtx.Ops)
	mat := op.Record(gtx.Ops)
	paint.ColorOp{Color: col}.Add(gtx.Ops)
	mc := mat.Stop()
	lg := gtx
	lg.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	d := widget.Label{MaxLines: 1}.Layout(lg, c.shaper, f, size, s, mc)
	return m.Stop(), d.Size
}

func (c *chrome) labelMono(g layout.Context, s string, z unit.Sp, col color.NRGBA) (op.CallOp, image.Point) {
	return c.labelMonoW(g, s, z, col, font.Normal)
}
func (c *chrome) labelMonoW(g layout.Context, s string, z unit.Sp, col color.NRGBA, w font.Weight) (op.CallOp, image.Point) {
	a, d := c.labelFaceDims(g, s, z, col, w, monoFace)
	return a, d.Size
}
