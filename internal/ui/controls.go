package ui

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	kinput "github.com/beefysalad/kaze-terminal/internal/input"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// ctrlKind is one of the settings page's control types.
type ctrlKind int

const (
	ctlButton ctrlKind = iota
	ctlToggle
	ctlSegmented
	ctlStepper
	ctlSwatch
	ctlText
	ctlColor // one recipe color, a filled square
)

// ctrl is a control a section asks for. activate gets its id and an arg that
// depends on the kind: a button or swatch passes arg, a toggle its new value
// (1 on, 0 off), a segmented control the chosen option, a stepper the new value.
type ctrl struct {
	kind            ctrlKind
	id              string
	text            string // button label
	strong          bool   // button filled with the accent
	on              bool   // toggle
	options         []string
	selected        int // segmented
	min, max, value int // stepper
	theme           theme.Theme
	current         bool   // swatch: the theme in use, ringed
	arg             int    // button, swatch, color
	dead            bool   // button: drawn dim and does nothing (Save while the draft is invalid)
	ghost           bool   // button: a quiet action
	icon            string // button: a drawn icon instead of words (see chrome.icon)
	solid           bool   // button: filled with the title colour, for the one main action
	danger          bool   // button: removes or discards something
	cursorChips     bool   // segmented: options drawn as cursor-shape chips instead of words

	// Text field: val is its value, placed in the editor when the field first shows
	// and again whenever the row passes a different one; set gets every edit.
	val, placeholder string
	err              string // a red line under the field; "" for none
	width            int    // in dp; 0 is fieldWidth
	set              func(string)
}

// control is one clickable area laid out this frame, in window pixels.
type control struct {
	kind ctrlKind
	rect image.Rectangle
	id   string
	arg  int
	dead bool // a stepper end at its limit or a disabled button: drawn dim, does nothing
}

// shift moves the hit areas [from, to) from a macro's origin to where it was placed.
func (s *settingsState) shift(from, to int, at image.Point) {
	for i := from; i < to; i++ {
		s.controls[i].rect = s.controls[i].rect.Add(at)
	}
}

// ctrl records k drawn at the origin, w wide for a swatch, and returns it with its
// size and the index of its first hit area.
func (p *page) ctrl(k ctrl, w int) (op.CallOp, image.Point, int) {
	from := len(p.st.controls)
	m := op.Record(p.gtx.Ops)
	var size image.Point
	switch k.kind {
	case ctlButton:
		size = p.button(k, w)
	case ctlToggle:
		size = p.toggle(k)
	case ctlSegmented:
		size = p.segmented(k)
	case ctlStepper:
		size = p.stepper(k)
	case ctlSwatch:
		size = p.swatch(k, w)
	case ctlText:
		size = p.textField(k)
	case ctlColor:
		size = p.colorChip(k)
	}
	return m.Stop(), size, from
}

// hit records a clickable area; the focused one gets an accent ring.
func (p *page) hit(kind ctrlKind, r image.Rectangle, id string, arg int, dead bool) {
	// A field with the keyboard shows it with its own accent border instead.
	if len(p.st.controls) == p.st.focus && !p.st.pointerFocus && (kind != ctlText || id != p.st.editing) {
		g := p.gtx.Dp(2)
		rad := p.gtx.Dp(12)
		if kind == ctlToggle {
			rad = r.Dy()/2 + g
		}
		stroke(p.gtx.Ops, r.Inset(-g), rad, p.col.accent)
	}
	p.st.controls = append(p.st.controls, control{kind: kind, rect: r, id: id, arg: arg, dead: dead})
}

// stroke draws a 1px rounded outline.
func stroke(ops *op.Ops, r image.Rectangle, radius int, col color.NRGBA) {
	paint.FillShape(ops, col, clip.Stroke{Path: clip.UniformRRect(r, radius).Path(ops), Width: 1}.Op())
}

const btnHeightDp = 32

// buttonInk is k's fill and label colours.
func (p *page) buttonInk(k ctrl) pillInk {
	ink := p.k()
	switch {
	case k.dead && k.strong:
		return ink.deadPrimary
	case k.dead:
		return ink.dead
	case k.danger:
		return ink.danger
	case k.strong:
		return ink.primary
	case k.solid:
		return ink.solid
	case p.onPop:
		return ink.onPop
	}
	return ink.plain
}

// button draws k at least w pixels wide (0 for its natural width): words, or a
// drawn icon in a square.
func (p *page) button(k ctrl, w int) image.Point {
	gtx, ops := p.gtx, p.gtx.Ops
	ink := p.buttonInk(k)
	var call op.CallOp
	var size image.Point
	h := gtx.Dp(btnHeightDp)
	natural := h
	if k.icon == "" {
		call, size = p.textW(k.text, 12.5, ink.text, font.SemiBold)
		natural = size.X + 2*gtx.Dp(14)
	}
	r := image.Rect(0, 0, max(natural, w), h)
	paint.FillShape(ops, ink.fill, clip.UniformRRect(r, gtx.Dp(btnRadiusDp)).Op(ops))
	if k.icon == "" {
		place(ops, call, image.Pt((r.Dx()-size.X)/2, (r.Dy()-size.Y)/2))
	} else {
		p.c.icon(gtx, k.icon, centred(r, gtx.Dp(14)), ink.text)
	}
	p.hit(ctlButton, r, k.id, k.arg, k.dead)
	return r.Size()
}

// centred is a square of side s in the middle of r.
func centred(r image.Rectangle, s int) image.Rectangle {
	at := r.Min.Add(r.Size().Sub(image.Pt(s, s)).Div(2))
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(s, s))}
}

// colorChip is one recipe color in the current theme; the chosen one is ringed.
func (p *page) colorChip(k ctrl) image.Point {
	gtx, ops := p.gtx, p.gtx.Ops
	s, g := gtx.Dp(18), gtx.Dp(3)
	r := image.Rect(g, g, g+s, g+s)
	paint.FillShape(ops, p.c.memberColor(k.text), clip.UniformRRect(r, gtx.Dp(6)).Op(ops))
	outer := r.Inset(-g)
	if k.on {
		paint.FillShape(ops, p.col.title, clip.Stroke{Path: clip.UniformRRect(outer, gtx.Dp(8)).Path(ops), Width: float32(gtx.Dp(2))}.Op())
	}
	p.hit(ctlColor, outer, k.id, k.arg, false)
	return outer.Max
}

func (p *page) toggle(k ctrl) image.Point {
	gtx, ops := p.gtx, p.gtx.Ops
	w, h, d, in := gtx.Dp(40), gtx.Dp(24), gtx.Dp(18), gtx.Dp(3)
	r := image.Rect(0, 0, w, h)
	white := color.NRGBA{R: 0xf2, G: 0xf3, B: 0xf7, A: 0xff}
	x, choice, arg := in, 0, 1
	if k.on {
		x, choice, arg = w-in-d, 1, 0
	}
	y := (h - d) / 2
	knob := p.glideFill(k, r, image.Rect(x, y, x+d, y+d), choice)
	// The track changes colour as the knob crosses it.
	track, off := p.col.accent, p.k().toggleOff
	switch at := knob.Min.X; {
	case at <= in:
		track = off
	case at < w-in-d:
		track = mix(off, track, float32(at-in)/float32(w-in-d-in))
	}
	paint.FillShape(ops, track, clip.UniformRRect(r, h/2).Op(ops))
	paint.FillShape(ops, white, clip.Ellipse(knob).Op(ops))
	p.hit(ctlToggle, r, k.id, arg, false)
	return r.Size()
}

const segPadDp, segCellDp = 3, 28

// segment fills a segmented control's trough and its selected cell, which
// glides to on when the choice changes.
func (p *page) segment(k ctrl, outer, on image.Rectangle) {
	p.c.segmented(p.gtx, outer, p.glideFill(k, outer, on, k.selected))
}

func (p *page) segmented(k ctrl) image.Point {
	if k.cursorChips {
		return p.cursorChips(k)
	}
	gtx, ops := p.gtx, p.gtx.Ops
	padX, in, h := gtx.Dp(12), gtx.Dp(segPadDp), gtx.Dp(segCellDp)
	type opt struct {
		call op.CallOp
		size image.Point
		r    image.Rectangle
	}
	opts := make([]opt, 0, len(k.options))
	widest := gtx.Dp(64)
	for i, o := range k.options {
		fg := p.k().segOff
		if i == k.selected {
			fg = p.k().segOn
		}
		call, size := p.textW(o, 12, fg, font.Medium)
		opts = append(opts, opt{call: call, size: size})
		widest = max(widest, size.X+2*padX)
	}
	// Cells are of one width, unless the row is too narrow for that.
	even := p.room == 0 || widest*len(opts)+2*in <= p.room
	x := in
	var on image.Rectangle
	for i := range opts {
		w := widest
		if !even {
			w = opts[i].size.X + 2*padX
		}
		opts[i].r = image.Rect(x, in, x+w, in+h)
		if i == k.selected {
			on = opts[i].r
		}
		x += w
	}
	outer := image.Rect(0, 0, x+in, h+2*in)
	p.segment(k, outer, on)
	for i, o := range opts {
		place(ops, o.call, o.r.Min.Add(o.r.Size().Sub(o.size).Div(2)))
		p.hit(ctlSegmented, o.r, k.id, i, false)
	}
	return outer.Size()
}

func (p *page) stepper(k ctrl) image.Point {
	gtx, ops := p.gtx, p.gtx.Ops
	cell := gtx.Dp(34)
	vc, vs := p.mono(strconv.Itoa(k.value), 12.5, p.k().fieldInk)
	valW := max(gtx.Dp(30), vs.X+gtx.Dp(8))
	outer := image.Rect(0, 0, 2*cell+valW, cell)
	paint.FillShape(ops, p.k().track, clip.UniformRRect(outer, gtx.Dp(segRadiusDp)).Op(ops))
	place(ops, vc, image.Pt(cell+(valW-vs.X)/2, (cell-vs.Y)/2))
	ends := []struct {
		icon string
		r    image.Rectangle
		to   int
		dead bool
	}{
		{"minus", image.Rect(0, 0, cell, cell), k.value - 1, k.value <= k.min},
		{"plus", image.Rect(cell+valW, 0, outer.Max.X, cell), k.value + 1, k.value >= k.max},
	}
	for _, e := range ends {
		fg := p.k().fieldInk
		if e.dead {
			fg = mix(p.k().track, p.k().segOff, 0.5)
		}
		p.c.icon(gtx, e.icon, centred(e.r, gtx.Dp(14)), fg)
		p.hit(ctlStepper, e.r, k.id, e.to, e.dead)
	}
	return outer.Size()
}

// swatch draws a theme as a card: a small terminal in its own colors, then its
// name; the theme in use gets the accent ring.
func (p *page) swatch(k ctrl, w int) image.Point {
	gtx, ops, t, col := p.gtx, p.gtx.Ops, k.theme, p.col
	pad := gtx.Dp(6)
	shot := image.Rect(pad, pad, w-pad, pad+gtx.Dp(50))
	nc, ns := p.textW(t.Name, 12.5, col.title, font.SemiBold)
	nameY := shot.Max.Y + gtx.Dp(6)
	r := image.Rect(0, 0, w, nameY+ns.Y+gtx.Dp(8))
	rad := gtx.Dp(12)
	ring, width := col.line2, max(gtx.Dp(1), 1)
	if k.current {
		ring, width = col.accent, gtx.Dp(2)
	}
	paint.FillShape(ops, ring, clip.UniformRRect(r, rad).Op(ops))
	paint.FillShape(ops, col.bg, clip.UniformRRect(r.Inset(width), rad-width).Op(ops))
	paint.FillShape(ops, t.Term.BG, clip.UniformRRect(shot, gtx.Dp(8)).Op(ops))
	lines := [][]any{
		{t.UI.Accent, "~/todo-api ", t.Term.ANSI[2], "main"},
		{t.Term.FG, "> make"},
		{t.Term.ANSI[3], "warn ", t.Term.FG, "1 left"},
	}
	ly := shot.Min.Y + gtx.Dp(6)
	for _, l := range lines {
		x, h := shot.Min.X+gtx.Dp(7), 0
		for i := 0; i+1 < len(l); i += 2 {
			call, sz := p.c.labelMono(gtx, l[i+1].(string), 8, l[i].(color.NRGBA))
			if x+sz.X <= shot.Max.X-gtx.Dp(4) {
				place(ops, call, image.Pt(x, ly))
			}
			x += sz.X
			h = max(h, sz.Y)
		}
		ly += h
	}
	place(ops, nc, image.Pt(pad+gtx.Dp(4), nameY))
	p.hit(ctlSwatch, r, k.id, k.arg, false)
	return r.Size()
}

// fieldWidth is a text field's width in dp when its row does not set one.
const fieldWidth = 240

// textField is one text control's editor. It lives in settingsState.fields by id,
// so its text, caret and scroll survive frames and theme switches.
type textField struct {
	ed      widget.Editor
	given   string // the val the row passed last
	set     func(string)
	had     bool // had the keyboard last frame, to notice a click giving it
	seen    bool // laid out this frame; fields not seen are dropped
	filters []event.Filter
}

// textField draws a field: a filled box with a single-line editor that scrolls
// sideways, and its error line under it.
func (p *page) textField(k ctrl) image.Point {
	if p.st.still {
		return p.stillField(k)
	}
	gtx, ops, col, s := p.gtx, p.gtx.Ops, p.col, p.st
	f := s.fields[k.id]
	if f == nil {
		if s.fields == nil {
			s.fields = map[string]*textField{}
		}
		f = &textField{given: k.val}
		f.ed.SingleLine, f.ed.Submit = true, true
		f.ed.SetText(k.val)
		p.c.fit(k.val)
		s.fields[k.id] = f
	} else if k.val != f.given {
		if k.val != f.ed.Text() {
			f.ed.SetText(k.val)
			p.c.fit(k.val)
		}
		f.given = k.val
	}
	f.set, f.seen = k.set, true
	// Clicking the editor gives it the keyboard directly; follow it with the page focus.
	if on := gtx.Focused(&f.ed); on != f.had {
		f.had = on
		if on && s.editing != k.id {
			s.editing, s.focus, s.navFocus = k.id, len(s.controls), false
		}
		if on {
			p.win.stopRecording() // a field has the keyboard, so no row waits for keys
		}
	}

	w := k.width
	if w <= 0 {
		w = fieldWidth
	}
	pad, h, radius := gtx.Dp(10), gtx.Dp(btnHeightDp), gtx.Dp(btnRadiusDp)
	box := image.Rect(0, 0, gtx.Dp(unit.Dp(w)), h)
	if s.editing == k.id {
		ring := gtx.Dp(2)
		paint.FillShape(ops, col.accent, clip.UniformRRect(box, radius).Op(ops))
		paint.FillShape(ops, p.k().track, clip.UniformRRect(box.Inset(ring), radius-ring).Op(ops))
	} else {
		paint.FillShape(ops, p.k().track, clip.UniformRRect(box, radius).Op(ops))
	}

	if p.fieldH == 0 {
		_, line := p.c.label(gtx, "Ag", 12, p.k().fieldInk)
		p.fieldH = line.Y
	}
	at := image.Pt(pad, (h-p.fieldH)/2)
	if f.ed.Len() == 0 && k.placeholder != "" {
		call, _ := p.text(k.placeholder, 12, p.k().placeholder)
		place(ops, call, at)
	}
	eg := gtx
	eg.Constraints = layout.Exact(image.Pt(max(box.Dx()-2*pad, 1), p.fieldH))
	fg := op.Record(ops)
	paint.ColorOp{Color: p.k().fieldInk}.Add(ops)
	fgc := fg.Stop()
	sel := op.Record(ops)
	paint.ColorOp{Color: tint(col.accent, 0x55)}.Add(ops)
	selc := sel.Stop()
	// Layout drains Update itself and would drop a change still queued; take it first.
	p.win.drainField(gtx, k.id, f)
	t := op.Offset(at).Push(ops)
	face := font.Typeface(monoFace)
	if k.id == "ws.search" {
		face = chromeFace
	}
	f.ed.Layout(eg, p.c.shaper, font.Font{Typeface: face}, 12, fgc, selc)
	t.Pop()
	p.hit(ctlText, box, k.id, 0, false)

	return p.fieldError(k, box)
}

// fieldError draws k's error line under box and returns the size of both.
func (p *page) fieldError(k ctrl, box image.Rectangle) image.Point {
	size := box.Size()
	if k.err != "" {
		y := box.Max.Y + p.gtx.Dp(3)
		for _, line := range p.wrap(k.err, 11, box.Dx()) {
			call, es := p.text(line, 11, p.k().err)
			place(p.gtx.Ops, call, image.Pt(0, y))
			y += es.Y
		}
		size.Y = y
	}
	return size
}

// stillField is a field as a leaving sheet shows it: its box and text, with no
// editor and so no event area or cursor.
func (p *page) stillField(k ctrl) image.Point {
	gtx, ops := p.gtx, p.gtx.Ops
	w := k.width
	if w <= 0 {
		w = fieldWidth
	}
	box := image.Rect(0, 0, gtx.Dp(unit.Dp(w)), gtx.Dp(btnHeightDp))
	paint.FillShape(ops, p.k().track, clip.UniformRRect(box, gtx.Dp(btnRadiusDp)).Op(ops))
	// As in textField: a value is in the terminal's font, a placeholder is not.
	s, col, draw := k.val, p.k().fieldInk, p.mono
	if k.id == "ws.search" {
		draw = p.text
	}
	if s == "" {
		s, col, draw = k.placeholder, p.k().placeholder, p.text
	}
	call, size := draw(s, 12, col)
	pad := gtx.Dp(10)
	cl := clip.Rect(image.Rect(pad, 0, box.Dx()-pad, box.Dy())).Push(ops)
	place(ops, call, image.Pt(pad, (box.Dy()-size.Y)/2))
	cl.Pop()
	return p.fieldError(k, box)
}

// fieldText is the text in field id, or "" when no such field is shown.
func (win *window) fieldText(id string) string {
	if f := win.set.fields[id]; f != nil {
		return f.ed.Text()
	}
	return ""
}

// editField gives field id the keyboard, from the end of the frame.
func (win *window) editField(id string) {
	win.set.editing = id
	if id != "" {
		win.dropSideEdit()
	}
	win.wantFocus = true
	win.w.Invalidate()
}

// fieldEvents runs the text fields' own keys before their editors see them: Esc
// and Tab leave a field, so does Enter (its submit), and kaze's Ctrl / Cmd shortcuts still
// work. Everything else goes to the editor, never to the page or the terminal.
func (win *window) fieldEvents(gtx layout.Context) {
	for id, f := range win.set.fields {
		if f.filters == nil {
			f.filters = []event.Filter{
				key.Filter{Focus: &f.ed, Name: key.NameEscape, Optional: allMods},
				key.Filter{Focus: &f.ed, Name: key.NameTab, Optional: allMods},
			}
			for sc := range win.km {
				if sc.Mods&(key.ModCtrl|key.ModCommand) != 0 {
					f.filters = append(f.filters, key.Filter{Focus: &f.ed, Name: sc.Name, Required: sc.Mods})
				}
			}
		}
		for {
			ev, ok := gtx.Event(f.filters...)
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press && win.fieldKey(gtx, f, e) {
				return // a shortcut may have closed the page; the layout drains what is left
			}
		}
		win.drainField(gtx, id, f)
	}
}

// drainField runs field id's editor events: an edit goes to set, a submit
// (Enter) gives the keyboard back to the page.
func (win *window) drainField(gtx layout.Context, id string, f *textField) {
	for {
		ev, ok := f.ed.Update(gtx)
		if !ok {
			return
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			text := f.ed.Text()
			win.ui.fit(text) // loads a fallback font for any rune the bundled ones lack
			if f.set != nil {
				f.set(text)
			}
		case widget.SubmitEvent:
			if win.set.editing == id {
				win.editField("")
			}
		}
	}
}

// fieldKey handles one key fieldEvents caught; it reports whether a kaze
// shortcut ran.
func (win *window) fieldKey(gtx layout.Context, f *textField, e key.Event) bool {
	if a, ok := win.km[kinput.Shortcut{Name: e.Name, Mods: e.Modifiers}]; ok {
		switch a {
		case actPaste:
			gtx.Execute(clipboard.ReadCmd{Tag: &f.ed})
		case actCopy:
			win.writeClipboard(gtx, f.ed.SelectedText())
		default:
			win.runShortcut(gtx, a)
			return true
		}
		return false
	}
	switch {
	case e.Name == key.NameEscape:
		if !win.set.sheet.Empty() && e.Modifiers == 0 {
			win.closeSettings()
			return true
		}
		win.editField("")
	case e.Name == key.NameTab && e.Modifiers == 0:
		win.moveFocus(1)
	case e.Name == key.NameTab && e.Modifiers == key.ModShift:
		win.moveFocus(-1)
	}
	return false
}

// cursorChips draws a segmented choice of cursor shapes, each cell an "a" with
// the shape after it.
func (p *page) cursorChips(k ctrl) image.Point {
	gtx, ops, col := p.gtx, p.gtx.Ops, p.col
	w, h, in := gtx.Dp(46), gtx.Dp(segCellDp), gtx.Dp(segPadDp)
	cell := func(i int) image.Rectangle { return image.Rect(in+i*w, in, in+(i+1)*w, in+h) }
	outer := image.Rect(0, 0, 2*in+len(k.options)*w, h+2*in)
	var on image.Rectangle
	if k.selected >= 0 && k.selected < len(k.options) {
		on = cell(k.selected)
	}
	p.segment(k, outer, on)
	for i, o := range k.options {
		r := cell(i)
		fg := p.k().segOff
		if i == k.selected {
			fg = p.k().segOn
		}
		ac, as := p.mono("a", 12, fg)
		p.st.texts = append(p.st.texts, o)
		cw, ch := gtx.Dp(7), gtx.Dp(14)
		ax := r.Min.X + (w-(as.X+gtx.Dp(1)+cw))/2
		place(ops, ac, image.Pt(ax, r.Min.Y+(h-as.Y)/2))
		cx, cy := ax+as.X+gtx.Dp(1), r.Min.Y+(h-ch)/2
		cur := image.Rect(cx, cy, cx+cw, cy+ch)
		switch i {
		case 1:
			cur.Max.X = cx + max(gtx.Dp(2), 1)
		case 2:
			cur.Min.Y = cur.Max.Y - max(gtx.Dp(2), 1)
		}
		paint.FillShape(ops, col.accent, clip.Rect(cur).Op())
		p.hit(ctlSegmented, r, k.id, i, false)
	}
	return outer.Size()
}
