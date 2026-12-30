package ui

import (
	"gioui.org/font"
	"image"
	"image/color"
	"math"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/input"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/version"
)

// settingsState is the modal Settings sheet.
// open keeps its sidebar entry; shown places the sheet over the terminal.
type settingsState struct {
	templates   templateSettings
	aboutCopy   string     // pending clipboard content, consumed by the About layout
	cmdCopy     string     // the same for the Shortcuts section
	cmdFilter   string     // the Shortcuts section's search text
	keyRec      string     // the shortcut row waiting for keys; "" none
	keyRecHeld  key.Name   // the key that started recording, until it is let go; "" none
	keyMsg      keyMessage // the strip under one shortcut row; zero value none
	keysErr     string     // why shortcuts can't be changed; "" when they can
	keysConfirm bool       // the Reset all question is up

	open, shown       bool
	section           int             // index into the sections; never a later one
	focus             int             // index into controls; -1 when no control has focus
	navFocus          bool            // focus is on a sidebar entry instead of a control
	pointerFocus      bool            // focus came from a click, so no keyboard ring is drawn
	navIndex          int             // index into selectable nav entries
	scroll, scrollMax int             // vertical pane position, clamped after each layout
	navScroll, navMax int             // the menu's, when a short sheet cuts it off
	navSeen           int             // navIndex+1 of the entry last brought into view; 0 none
	scrollFocus       int             // last control revealed by keyboard focus
	pane              image.Rectangle // visible content area for pointer hits
	sheet             image.Rectangle // modal bounds; empty for direct page layouts
	tag               int             // its address is the page's event tag

	// Laid out each frame.
	controls   []control
	nav        []navHit
	texts      []string          // every string drawn, so tests can read the page
	cards      []image.Rectangle // every card drawn this frame, for tests
	updateHero updHeroGeom
	about      aboutGeom       // the About page's layout this frame, for tests
	footMark   image.Rectangle // where the sidebar footer drew the K, for tests
	closeBtn   image.Rectangle // the sheet's close button; empty when not shown
	keyRows    []keyRowGeom    // the Shortcuts page's rows this frame, for tests
	keyStrip   keyStripGeom    // its message strip this frame, for tests
	// memberFolderX is where each list member's folder starts, so tests can check the columns.
	memberFolderX []int

	build    string            // the build line, read when the page opens
	sections []settingsSection // nil means defaultSections; tests swap in their own

	fade     fader               // the sheet and its dim arriving and leaving
	live     bool                // fade's picture has the open sheet's event areas
	still    bool                // the layout under way is paint only, for a leaving sheet
	menuFill glider              // the selected menu item's fill
	fills    map[animKey]*glider // each switch's knob and segmented cell

	fields  map[string]*textField // text field editors by control id, kept across frames
	editing string                // the field that has the keyboard; "" when the page has it
}

type navHit struct {
	rect    image.Rectangle
	section int
}

// settingRow is one line of a section: label and dim hint on the left, controls on the right.
// A row with heading set is a small section label instead: the rows after it, up to the
// next heading, sit together in one card.
type settingRow struct {
	heading     string
	label, hint string
	monoHint    bool     // the hint is a path or command, drawn in the terminal font
	icon        string   // a line icon in a tile left of the label (see chrome.icon)
	pill, tone  string   // a status pill left of the controls, and its kind (ok, warn, off, run, err)
	preview     bool     // a terminal preview in the current theme, font size and cursor
	newCard     bool     // starts a card of its own even without a heading (one workspace each)
	lines       []string // extra lines between the label and the hint (the setup check)
	ctrls       []ctrl
	block       bool        // the controls sit under the label across the pane (theme swatches)
	members     []rowMember // a workspace's tabs, drawn as a table under the label; controls go below
}

// rowMember is one workspace tab in the list: its color, title, folder, commands
// in order, and what it waits for ("" for nothing).
type rowMember struct {
	color, title, folder string
	cmds                 []string
	tag                  string
}

// settingsSection is one entry of the page's menu. rows builds its content each
// frame from the window's state; act runs one of its controls (see activate);
// show runs each time the section comes into view; dialog, when it returns one,
// covers the page and takes every click. leave, when set, runs before the page
// leaves the section: false keeps it (the section asks first, then runs then).
type settingsSection struct {
	title, hint string
	icon        string                   // the menu's line icon (see chrome.icon)
	group       string                   // a menu group heading above it; "" for the first group
	badge       func(win *window) string // a count or word in a pill beside it in the menu, "" for none
	actions     func(win *window) []ctrl // buttons on the right of the section's heading
	later       bool                     // greyed with "coming next" and not selectable
	draw        func(*page, image.Rectangle, *window) int
	rows        func(win *window) []settingRow
	act         func(win *window, id string, arg int)
	show        func(win *window)
	dialog      func(win *window) *dialogBox
	leave       func(win *window, then func()) bool
}

// dialogBox is a confirm box over the page: a title, plain lines, code lines and buttons.
type dialogBox struct {
	title       string
	lines, code []string
	buttons     []ctrl
}

// defaultSections are the page's menu; each section fills in its own rows and act.
func defaultSections() []settingsSection {
	secs := []settingsSection{
		appearanceSection(),
		workspacesSection(),
		claudeSection(),
		commandsSection(),
		updatesSection(),
		aboutSection(),
	}
	icons := []string{"appearance", "workspaces", "claude", "shortcuts", "updates", "about"}
	for i := range secs {
		secs[i].icon = icons[i]
	}
	secs[4].group, secs[5].group = "Kaze", "Kaze"
	return secs
}

// readBuild is debug.ReadBuildInfo unless a test replaces it.
var readBuild = debug.ReadBuildInfo

func (win *window) sections() []settingsSection {
	if win.set.sections != nil {
		return win.set.sections
	}
	secs := defaultSections()
	if win.opt.profile != nil {
		secs = slices.Insert(secs, 1, profileSection())
	}
	return secs
}

// openSettings opens the Settings tab, or shows it when it is already open.
func (win *window) openSettings() {
	win.hideDoc()
	win.dropSideEdit()
	win.board.open = false
	s := &win.set
	if !s.open {
		s.open, s.focus = true, -1
		s.navFocus = false
		s.section = 0
		for i, sec := range win.sections() {
			if !sec.later {
				s.section = i
				break
			}
		}
		info, ok := readBuild()
		s.build = version.Read(info, ok).Line()
	}
	if !s.shown {
		s.shown = true
		win.showSection()
		win.endGesture() // a held terminal drag must not stay stuck under the page
		win.wantFocus = true
	}
	win.w.Invalidate()
}

// hideSettings puts the terminal back in front; the Settings tab stays open.
func (win *window) hideSettings() {
	win.dropKeyEdit()
	if win.set.shown {
		win.set.shown = false
		win.wantFocus = true
		win.w.Invalidate()
	}
}

// dialogShown reports whether a confirm dialog is up on the shown page.
func (win *window) dialogShown() bool {
	s := &win.set
	if !s.shown {
		return false
	}
	secs := win.sections()
	if s.section >= len(secs) || secs[s.section].dialog == nil {
		return false
	}
	return secs[s.section].dialog(win) != nil
}

// mayLeave asks the shown section whether the page may leave it; when it may
// not, the section has put up its question and runs then once answered.
func (win *window) mayLeave(then func()) bool {
	secs := win.sections()
	if !win.set.open || win.set.section >= len(secs) || secs[win.set.section].leave == nil {
		return true
	}
	return secs[win.set.section].leave(win, then)
}

// closeSettings closes the Settings tab, unless the shown section asks first;
// then the page comes to the front so the question is seen.
func (win *window) closeSettings() {
	if !win.mayLeave(win.closeSettings) {
		win.openSettings()
		return
	}
	win.hideSettings()
	s := &win.set
	s.open = false
	s.controls, s.nav = s.controls[:0], s.nav[:0]
	s.fields, s.editing = nil, ""
	win.w.Invalidate()
}

// cycleTab steps through the sessions in sidebar order, wrapping, with the open
// Settings row at the start. Workspace members are skipped; from a shown member
// next goes to the first session and prev to the last.
func (win *window) cycleTab(d int) {
	order := win.sessionIDs()
	if len(order) == 0 {
		return
	}
	// The tab strip's tabs are the selected space's: cycle among them. A space
	// of one tab would trap the keyboard, so there the key goes to the
	// neighbouring space's last used tab.
	if a := win.mgr.Active(); a != nil {
		win.cachedSide(time.Now())
		if sp := win.side.cache.spaces.Spaces; spaceIndex(sp, a.ID) >= 0 {
			i := spaceIndex(sp, a.ID)
			switch {
			case len(sp[i].Tabs) > 1:
				order = sp[i].Tabs
			case len(sp) > 1 && !win.set.open:
				win.selectSession(win.spaceTarget(sp[(i+d+len(sp))%len(sp)]))
				return
			}
		}
	}
	edge := func() tabs.TabID {
		if d < 0 {
			return order[len(order)-1]
		}
		return order[0]
	}
	if win.set.shown {
		win.selectSession(edge())
		return
	}
	i := -1
	if a := win.mgr.Active(); a != nil {
		i = slices.Index(order, a.ID)
	}
	switch {
	case i < 0:
		win.selectSession(edge())
	case win.set.open && (d > 0 && i == len(order)-1 || d < 0 && i == 0):
		win.openSettings()
	default:
		win.selectSession(order[(i+d+len(order))%len(order)])
	}
}

// activate runs a control: the shown section decides what id and arg mean.
func (win *window) activate(id string, arg int) {
	secs := win.sections()
	if win.set.section < len(secs) {
		if act := secs[win.set.section].act; act != nil {
			act(win, id, arg)
		}
	}
	win.w.Invalidate()
}

func (win *window) selectSection(i int) {
	secs := win.sections()
	if i < 0 || i >= len(secs) || secs[i].later || i == win.set.section {
		return
	}
	if !win.mayLeave(func() { win.selectSection(i) }) {
		win.w.Invalidate()
		return
	}
	win.dropKeyEdit()
	win.set.section, win.set.focus = i, -1
	if win.set.editing != "" {
		win.editField("")
	}
	win.set.scroll, win.set.scrollFocus = 0, -1
	win.showSection()
	win.w.Invalidate()
}

// showSection tells the shown section it came into view.
func (win *window) showSection() {
	if secs := win.sections(); win.set.section < len(secs) && secs[win.set.section].show != nil {
		secs[win.set.section].show(win)
	}
}

// settingsEvents takes the page's clicks and keys; the terminal gets none of them.
func (win *window) settingsEvents(gtx layout.Context) {
	tag := &win.set.tag
	edited := false
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: tag},
			key.Filter{Focus: tag, Optional: allMods},
			key.Filter{Focus: tag, Name: key.NameTab, Optional: allMods},
			pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
		)
		if !ok {
			break
		}
		if win.bench.IgnoreInput() {
			continue
		}
		switch e := ev.(type) {
		case key.Event:
			win.settingsKey(gtx, e)
		case key.EditEvent:
			edited = true
		case key.FocusEvent:
			if !e.Focus {
				win.stopRecording() // the keyboard went elsewhere: the sidebar, a field
			}
		case pointer.Event:
			if !win.set.fade.blank {
				win.settingsPointer(e)
			}
		}
	}
	win.fieldEvents(gtx)
	if !win.set.shown {
		// Register the returning keyboard target before the focus command.
		// Gio otherwise drops it because the sheet owned this frame's filters.
		for {
			if _, ok := gtx.Event(key.FocusFilter{Target: win.focusTarget()}); !ok {
				break
			}
		}
	}
	if edited {
		// Typed text has nowhere to go here; drop Gio's copy so it cannot pile up.
		gtx.Execute(key.SnippetCmd{Tag: tag})
		gtx.Execute(key.SelectionCmd{Tag: tag})
	}
}

// settingsPointer handles a press on the page: a menu entry or a control.
func (win *window) settingsPointer(e pointer.Event) {
	if e.Kind == pointer.Scroll {
		// The header over a scrolled page, beside the close button, scrolls it too.
		over := win.set.pane
		over.Min.Y = win.set.sheet.Min.Y
		if !win.dialogShown() && (win.set.sheet.Empty() || e.Position.Round().In(over)) {
			win.set.scroll = min(max(win.set.scroll+int(e.Scroll.Y), 0), win.set.scrollMax)
			win.w.Invalidate()
		} else if !win.dialogShown() && e.Position.Round().X < win.set.pane.Min.X {
			win.set.navScroll = min(max(win.set.navScroll+int(e.Scroll.Y), 0), win.set.navMax)
			win.w.Invalidate()
		}
		return
	}
	if e.Kind != pointer.Press || !e.Buttons.Contain(pointer.ButtonPrimary) {
		return
	}
	win.wantFocus = true
	win.dropSideEdit()
	win.stopRecording()  // a click anywhere cancels; one on a shortcut starts it again
	win.set.editing = "" // a press the page gets is off every field's editor
	p := e.Position.Round()
	if !win.set.sheet.Empty() && !p.In(win.set.sheet) {
		win.closeSettings()
		return
	}
	if p.In(win.set.closeBtn) {
		win.closeSettings()
		return
	}
	for i, n := range win.set.nav {
		if p.In(n.rect) {
			win.set.navFocus, win.set.navIndex = true, i
			win.set.focus = -1
			win.selectSection(n.section)
			return
		}
	}
	if !win.dialogShown() && !p.In(win.set.pane) {
		return
	}
	for i, c := range win.set.controls {
		if p.In(c.rect) {
			win.set.focus, win.set.navFocus, win.set.pointerFocus = i, false, true
			if c.kind == ctlText {
				win.editField(c.id) // its padding, around the editor
			} else if !c.dead {
				win.activate(c.id, c.arg)
			}
			return
		}
	}
}

// settingsKey handles a key on the page: kaze's own shortcuts, Tab / Shift+Tab
// between controls, and Enter / Space to press the focused one.
func (win *window) settingsKey(gtx layout.Context, e key.Event) {
	s := &win.set
	if s.keyRec != "" {
		win.recordKey(e) // before the keymap: the press is the row's new keys
		return
	}
	if e.State != key.Press {
		return
	}
	if e.Name == key.NameEscape && e.Modifiers == 0 {
		win.closeSettings()
		return
	}
	if a, ok := win.km[input.Shortcut{Name: e.Name, Mods: e.Modifiers}]; ok {
		win.runShortcut(gtx, a)
		return
	}
	n := len(s.controls)
	if s.focus >= n {
		s.focus = -1 // the section changed under it
	}
	switch e.Name {
	case key.NameTab:
		switch e.Modifiers {
		case key.ModShift:
			win.moveFocus(-1)
		case 0:
			win.moveFocus(1)
		}
		return
	case key.NameReturn, key.NameEnter, key.NameSpace:
		if s.navFocus && s.navIndex < len(s.nav) {
			win.selectSection(s.nav[s.navIndex].section)
		} else if s.focus >= 0 && s.controls[s.focus].kind == ctlText {
			win.editField(s.controls[s.focus].id)
		} else if s.focus >= 0 && !s.controls[s.focus].dead {
			c := s.controls[s.focus]
			win.activate(c.id, c.arg)
			if s.keyRec != "" {
				s.keyRecHeld = e.Name // its auto-repeats are not the row's new keys
			}
		}
	default:
		return
	}
	win.w.Invalidate()
}

// moveFocus steps the page focus d places through the controls, then the menu,
// wrapping. A text field it lands on gets the keyboard; leaving one gives it back.
func (win *window) moveFocus(d int) {
	s := &win.set
	n := len(s.controls)
	total := n + len(s.nav)
	if s.focus >= n {
		s.focus = -1 // the section changed under it
	}
	if total == 0 {
		return
	}
	at := s.focus
	if s.navFocus {
		at = n + s.navIndex
	}
	if d < 0 && at < 0 {
		at = total
	}
	at = ((at+d)%total + total) % total
	s.navFocus = at >= n
	s.pointerFocus = false
	if s.navFocus {
		s.navIndex, s.focus = at-n, -1
	} else {
		s.focus = at
	}
	switch {
	case !s.navFocus && s.controls[at].kind == ctlText:
		win.editField(s.controls[at].id)
	case s.editing != "":
		win.editField("")
	}
	win.w.Invalidate()
}

// pageColors are the colours a page draws with, part of the sheet's setInk.
type pageColors struct {
	bg, nav, fg, title, dim, muted, line, accent, err color.NRGBA
	card, raised, line2, needs, done                  color.NRGBA
}

func (c *chrome) pageColors() pageColors { return c.setInk().col }

// tint is col at the given alpha, for selected fills.
func tint(col color.NRGBA, a uint8) color.NRGBA {
	col.A = a
	return col
}

// drawSettings lays out the page in r: the section menu on the left, the shown section on the right.
func (win *window) drawSettings(gtx layout.Context, r image.Rectangle) {
	s := &win.set
	s.controls, s.nav, s.texts, s.cards = s.controls[:0], s.nav[:0], s.texts[:0], s.cards[:0]
	s.memberFolderX = s.memberFolderX[:0]
	s.keyRows, s.keyStrip = s.keyRows[:0], keyStripGeom{}
	s.closeBtn = image.Rectangle{}
	ink := win.ui.setInk()
	p := &page{gtx: gtx, c: win.ui, win: win, st: s, col: ink.col, ink: ink}
	ops := gtx.Ops
	cl := clip.Rect(r).Push(ops)
	defer cl.Pop()
	paint.FillShape(ops, p.col.bg, clip.Rect(r).Op())
	if !s.still {
		area := clip.Rect(r).Push(ops)
		event.Op(ops, &s.tag)
		area.Pop()
	}

	secs := win.sections()
	navW := min(gtx.Dp(setMenuDp), r.Dx())
	if r.Dx() < gtx.Dp(480) {
		navW = r.Dx() / 3
	}
	p.nav(image.Rect(r.Min.X, r.Min.Y, r.Min.X+navW, r.Max.Y), secs)
	// The content is a column up to 760 dp wide, centered in what the menu leaves.
	content := image.Rect(r.Min.X+navW, r.Min.Y, r.Max.X, r.Max.Y)
	pad := gtx.Dp(28)
	if r.Dx() < gtx.Dp(480) {
		pad = min(pad, content.Dx()/12)
	}
	colW := max(min(content.Dx()-2*pad, gtx.Dp(760)), 0)
	x := content.Min.X + (content.Dx()-colW)/2
	pane := image.Rect(x, r.Min.Y+gtx.Dp(22), x+colW, r.Max.Y)
	s.pane = image.Rect(content.Min.X, pane.Min.Y, content.Max.X, content.Max.Y)
	if pane.Dx() > 0 && s.section < len(secs) {
		from := len(s.controls)
		rec := op.Record(ops)
		bottom := p.pane(pane, secs[s.section], win)
		call := rec.Stop()
		// The sheet's close button stays put, so a scrolled page is cut below
		// it: the cut comes down with the scroll until it clears the button.
		room := 0
		if !s.sheet.Empty() {
			room = gtx.Dp(closeDp + 4)
		}
		s.scrollMax = max(0, bottom+gtx.Dp(16)-pane.Max.Y)
		s.scroll = min(max(s.scroll, 0), s.scrollMax)
		if s.focus != s.scrollFocus && s.focus >= from && s.focus < len(s.controls) {
			focus := s.controls[s.focus].rect
			if focus.Max.Y-s.scroll > pane.Max.Y {
				s.scroll = min(s.scrollMax, focus.Max.Y-pane.Max.Y)
			}
			if below := focus.Min.Y - pane.Min.Y; below-s.scroll < min(s.scroll, room) {
				s.scroll = max(0, below-room, min(below/2, room))
			}
		}
		s.scrollFocus = s.focus
		s.shift(from, len(s.controls), image.Pt(0, -s.scroll))
		s.pane.Min.Y += min(s.scroll, room)
		win.pruneFields()
		paneClip := clip.Rect(s.pane).Push(ops)
		off := op.Offset(image.Pt(0, -s.scroll)).Push(ops)
		call.Add(ops)
		off.Pop()
		paneClip.Pop()
		if !s.sheet.Empty() {
			s.closeBtn = p.closeButton(pane)
		}
		if dlg := secs[s.section].dialog; dlg != nil {
			if d := dlg(win); d != nil {
				// Only the dialog's buttons answer while it is open.
				s.controls, s.nav = s.controls[:0], s.nav[:0]
				s.closeBtn = image.Rectangle{}
				if s.editing != "" {
					win.editField("")
				}
				p.dialog(r, d)
				if !s.still {
					// Over the fields' editors, so the page takes every click.
					area := clip.Rect(r).Push(ops)
					event.Op(ops, &s.tag)
					area.Pop()
				}
			}
		}
	}
}

// pruneFields drops the editors of fields this frame's rows no longer have.
func (win *window) pruneFields() {
	s := &win.set
	if s.still {
		return // no field was laid out as an editor
	}
	for id, f := range s.fields {
		if !f.seen {
			delete(s.fields, id)
			if s.editing == id {
				win.editField("")
			}
		}
		f.seen = false
	}
}

// truncateMiddle keeps both ends of a long line, so a command keeps its arguments.
func truncateMiddle(s string, max int) string {
	r := []rune(s)
	if len(r) <= max || max < 3 {
		return s
	}
	head := (max - 1) / 2
	return string(r[:head]) + "…" + string(r[len(r)-(max-1-head):])
}

// dialog dims the page and draws d centered in r, its buttons bottom right.
func (p *page) dialog(r image.Rectangle, d *dialogBox) {
	gtx, ops, col := p.gtx, p.gtx.Ops, p.col
	// The floating surfaces' scrim, so a light theme darkens rather than washes
	// out; the sheet's rounded clip holds it inside the corners.
	paint.FillShape(ops, p.c.scrim(), clip.Rect(r).Op())
	p.onPop = true
	defer func() { p.onPop = false }()
	pad, gap := gtx.Dp(20), gtx.Dp(8)
	w := min(gtx.Dp(640), r.Dx()-gtx.Dp(32))
	if w <= 2*pad {
		return
	}
	inner := w - 2*pad
	type line struct {
		call op.CallOp
		size image.Point
	}
	var body []line
	add := func(s string, size unit.Sp, c color.NRGBA) {
		call, sz := p.text(s, size, c)
		body = append(body, line{call, sz})
	}
	add(d.title, 14, col.title)
	for _, l := range d.lines {
		for _, wl := range p.wrap(l, 12, inner) {
			add(wl, 12, col.fg)
		}
	}
	codeAt := len(body)
	for _, l := range d.code {
		call, sz := p.mono(truncateMiddle(l, 110), 11, col.muted)
		body = append(body, line{call, sz})
	}
	var btns []line
	var from []int
	bw := 0
	for i, k := range d.buttons {
		call, size, f := p.ctrl(k, 0)
		btns, from = append(btns, line{call, size}), append(from, f)
		if i > 0 {
			bw += gap
		}
		bw += size.X
	}
	h := pad
	for i, l := range body {
		if i == 1 || i == codeAt && codeAt < len(body) {
			h += gap
		}
		h += l.size.Y
	}
	bh := 0
	for _, b := range btns {
		bh = max(bh, b.size.Y)
	}
	h += pad + bh + pad
	h = min(h, r.Dy()-gtx.Dp(16))
	// Not image.Rect: it swaps corners when min > max, which put the box at the origin.
	at := image.Pt(r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/2)
	box := image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}
	rad := gtx.Dp(popRadiusDp)
	p.c.softShadow(gtx, box, rad)
	outlined(gtx, box, rad, p.c.th.ToastBG, p.c.bars.line)

	// Buttons first, so a long change never pushes them off the box.
	x, by := box.Max.X-pad-bw, box.Max.Y-pad-bh
	for i, b := range btns {
		at := image.Pt(x, by+(bh-b.size.Y)/2)
		end := len(p.st.controls)
		if i+1 < len(from) {
			end = from[i+1]
		}
		p.st.shift(from[i], end, at)
		place(ops, b.call, at)
		x += b.size.X + gap
	}
	cl := clip.Rect(image.Rect(box.Min.X+pad, box.Min.Y+pad, box.Max.X-pad, by-gap)).Push(ops)
	y := box.Min.Y + pad
	for i, l := range body {
		if i == 1 || i == codeAt && codeAt < len(body) {
			y += gap
		}
		place(ops, l.call, image.Pt(box.Min.X+pad, y))
		y += l.size.Y
	}
	cl.Pop()
}

// page draws one frame of the settings page and records its hit areas and text.
type page struct {
	gtx    layout.Context
	c      *chrome
	win    *window
	st     *settingsState
	col    pageColors
	fieldH int // a text field's line height, measured once a frame
	ink    *setInk
	onPop  bool // drawing on a popover (a confirm dialog)
	room   int  // the width a row has for its controls; 0 when unknown
}

func (p *page) text(s string, size unit.Sp, col color.NRGBA) (op.CallOp, image.Point) {
	p.st.texts = append(p.st.texts, s)
	return p.c.labelW(p.gtx, s, size, col, font.Normal)
}

// wrap breaks copy at spaces, splitting long paths at rune boundaries.
// Each iteration consumes at least one rune, even below a single glyph's width.
func (p *page) wrap(s string, size unit.Sp, w int) []string {
	return p.wrapAt(s, size, w, font.Normal)
}

// wrapAt is wrap for copy drawn at weight.
func (p *page) wrapAt(s string, size unit.Sp, w int, weight font.Weight) []string {
	var lines []string
	cur := ""
	for _, word := range strings.Fields(s) {
		if _, sz := p.c.labelW(p.gtx, word, size, p.col.dim, weight); sz.X > w && w > 0 {
			if cur != "" {
				lines = append(lines, cur)
				cur = ""
			}
			runes := []rune(word)
			for len(runes) > 0 {
				lo, hi := 1, len(runes)
				for lo < hi {
					mid := (lo + hi + 1) / 2
					_, sz := p.c.labelW(p.gtx, string(runes[:mid]), size, p.col.dim, weight)
					if sz.X <= w {
						lo = mid
					} else {
						hi = mid - 1
					}
				}
				part := string(runes[:lo])
				runes = runes[lo:]
				if len(runes) > 0 {
					lines = append(lines, part)
				} else {
					cur = part
				}
			}
			continue
		}
		try := word
		if cur != "" {
			try = cur + " " + word
		}
		if _, sz := p.c.labelW(p.gtx, try, size, p.col.dim, weight); sz.X > w && cur != "" {
			lines = append(lines, cur)
			try = word
		}
		cur = try
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// setMenuDp is the menu's width.
const setMenuDp = 212

// nav draws the menu on the shell shade: the page's title, the sections with
// their icons under their group headings, and the version and update state at
// the bottom. The selected page is a neutral fill with an accent icon.
func (p *page) nav(r image.Rectangle, secs []settingsSection) {
	gtx, ops, col := p.gtx, p.gtx.Ops, p.col
	paint.FillShape(ops, col.nav, clip.Rect(r).Op())
	pad, inner := gtx.Dp(10), gtx.Dp(12)
	x0, x1 := r.Min.X+pad, r.Max.X-pad
	y := r.Min.Y + gtx.Dp(20)
	call, size := p.textW("Settings", 18, col.title, font.SemiBold)
	place(ops, call, image.Pt(x0+inner, y))
	y += size.Y + gtx.Dp(1)
	call, size = p.text("Saved to config.toml", 11.5, col.muted)
	place(ops, call, image.Pt(x0+inner, y))
	y += size.Y + gtx.Dp(14)
	top := y // the title stays; a menu too long for a short sheet scrolls under it
	// The items are recorded, so the selected fill can be painted under them
	// all while it is on its way between two.
	var sel image.Rectangle
	items := op.Record(ops)
	group := ""
	for i, sec := range secs {
		if sec.later {
			continue
		}
		if sec.group != group {
			group = sec.group
			call, size := p.textW(group, 11, col.muted, font.SemiBold)
			place(ops, call, image.Pt(x0+inner, y+gtx.Dp(12)))
			y += max(gtx.Dp(32), gtx.Dp(12)+size.Y)
		}
		item := image.Rect(x0, y, x1, y+gtx.Dp(38))
		rad := gtx.Dp(10)
		fg, ic := col.muted, col.muted
		if i == p.st.section {
			sel = item
			fg, ic = col.title, col.accent
		}
		mid := item.Min.Y + item.Dy()/2
		is := gtx.Dp(16)
		p.c.icon(gtx, sec.icon, image.Rect(x0+inner, mid-is/2, x0+inner+is, mid-is/2+is), ic)
		call, size := p.textW(sec.title, 13, fg, font.Medium)
		place(ops, call, image.Pt(x0+inner+is+gtx.Dp(11), mid-size.Y/2))
		if sec.badge != nil {
			if b := sec.badge(p.win); b != "" {
				ink := p.k().primary
				bc, bs := p.textW(b, 10, ink.text, font.SemiBold)
				h := bs.Y + gtx.Dp(2)
				box := image.Rect(x1-inner-bs.X-gtx.Dp(12), mid-h/2, x1-inner, mid-h/2+h)
				paint.FillShape(ops, ink.fill, clip.UniformRRect(box, h/2).Op(ops))
				place(ops, bc, image.Pt(box.Min.X+gtx.Dp(6), mid-bs.Y/2))
			}
		}
		if p.st.navFocus && p.st.navIndex == len(p.st.nav) {
			stroke(ops, item.Inset(-gtx.Dp(2)), rad+gtx.Dp(2), col.accent)
		}
		p.st.nav = append(p.st.nav, navHit{rect: item, section: i})
		y = item.Max.Y + gtx.Dp(2)
	}

	// Version block, kept at the bottom unless the menu needs the room.
	vc, vs := p.textW("kaze "+version.Number, 12.5, col.title, font.SemiBold)
	state := p.win.updFoot()
	var sc op.CallOp
	var ss image.Point
	if state != "" {
		sc, ss = p.text(state, 11, col.muted)
	}
	blockH := max(gtx.Dp(22), vs.Y+ss.Y)
	y = max(r.Max.Y-gtx.Dp(14)-blockH, y+gtx.Dp(14))
	tx := x0 + inner
	// The approved folded K, drawn from the lockup's vector mark.
	mark := gtx.Dp(22)
	markW := int(math.Ceil(float64(float32(mark) * lockupShapes().markBounds.Dx() / lockupShapes().markBounds.Dy())))
	box := image.Rect(tx, y+(vs.Y+ss.Y-mark)/2, tx+markW, y+(vs.Y+ss.Y-mark)/2+mark)
	lockupShapes().drawMark(ops, box, mark, logoInkOn(col.nav))
	p.st.footMark = box
	tx += markW + gtx.Dp(10)
	place(ops, vc, image.Pt(tx, y))
	if state != "" {
		place(ops, sc, image.Pt(tx, y+vs.Y))
	}
	drawn := items.Stop()

	s := p.st
	s.navMax = max(y+blockH+gtx.Dp(14)-r.Max.Y, 0)
	focus := 0
	if s.navFocus && s.navIndex < len(s.nav) {
		focus = s.navIndex + 1
		if focus != s.navSeen { // the keys moved to it: bring it into view
			at := s.nav[s.navIndex].rect
			s.navScroll = min(max(s.navScroll, at.Max.Y-r.Max.Y), at.Min.Y-top)
		}
	}
	s.navSeen = focus
	s.navScroll = min(max(s.navScroll, 0), s.navMax)
	view := r
	if s.navMax > 0 {
		view.Min.Y = min(top, r.Max.Y)
		for i := range s.nav {
			s.nav[i].rect = s.nav[i].rect.Sub(image.Pt(0, s.navScroll)).Intersect(view)
		}
		if !sel.Empty() {
			sel = sel.Sub(image.Pt(0, s.navScroll))
		}
		s.footMark = s.footMark.Sub(image.Pt(0, s.navScroll))
	}
	cl := clip.Rect(view).Push(ops)
	defer cl.Pop()
	var sig sigHash
	sig.rect(r)
	sig.add(len(s.nav), s.navScroll)
	if at := p.win.motion.glide(&s.menuFill, sel, uint64(s.section), sig); !at.Empty() {
		paint.FillShape(ops, p.k().sel, clip.UniformRRect(at, gtx.Dp(10)).Op(ops))
	}
	shift := op.Offset(image.Pt(0, -s.navScroll)).Push(ops)
	drawn.Add(ops)
	shift.Pop()
}

// closeDp is the close button's side; the heading keeps that much room for it.
const closeDp = 32

// closeButton draws the sheet's close button at the top right of the pane r.
// It is for the pointer only: the keyboard closes the sheet with Escape, and
// the focus order stays as it was.
func (p *page) closeButton(r image.Rectangle) image.Rectangle {
	gtx := p.gtx
	s := gtx.Dp(closeDp)
	b := image.Rect(r.Max.X-s, r.Min.Y, r.Max.X, r.Min.Y+s)
	p.c.icon(gtx, "close", b.Inset(gtx.Dp(7)), p.col.muted)
	return b
}

// closeRoom is the width the heading leaves for the close button.
func (p *page) closeRoom() int {
	if p.st.sheet.Empty() {
		return 0
	}
	return p.gtx.Dp(closeDp + 8)
}

// pane draws the shown section: title, hint and its rows.
func (p *page) pane(r image.Rectangle, sec settingsSection, win *window) int {
	if sec.draw != nil {
		return sec.draw(p, r, win)
	}
	y := p.heading(r, sec.title, sec.hint)
	if sec.actions != nil {
		y = p.headerActions(r, sec.actions(win), y)
	}
	if sec.rows == nil {
		return y
	}
	return p.rows(r, y, sec.rows(win))
}

// textBlock lays out wrapped copy and reports its actual bounds.
func (p *page) textBlock(text string, size unit.Sp, col color.NRGBA, weight font.Weight, width int) (op.CallOp, image.Point) {
	if _, sz := p.c.labelW(p.gtx, text, size, col, weight); sz.X <= width {
		return p.textW(text, size, col, weight)
	}
	rec := op.Record(p.gtx.Ops)
	var bounds image.Point
	for _, line := range p.wrap(text, size, max(width, 1)) {
		call, sz := p.textW(line, size, col, weight)
		place(p.gtx.Ops, call, image.Pt(0, bounds.Y))
		bounds.X = max(bounds.X, sz.X)
		bounds.Y += sz.Y
	}
	return rec.Stop(), bounds
}

// heading draws a section's title and hint and returns where its rows start.
func (p *page) heading(r image.Rectangle, title, hint string) int {
	gtx, ops, col := p.gtx, p.gtx.Ops, p.col
	y := r.Min.Y
	call, size := p.textW(title, 18, col.title, font.SemiBold)
	place(ops, call, image.Pt(r.Min.X, y))
	y += size.Y + gtx.Dp(1)
	if hint != "" {
		call, size = p.textBlock(hint, 13, col.muted, font.Normal, r.Dx()-p.closeRoom())
		place(ops, call, image.Pt(r.Min.X, y))
		y += size.Y
	}
	return y + gtx.Dp(18)
}

// headerActions draws buttons at the right of a section's heading.
func (p *page) headerActions(r image.Rectangle, cs []ctrl, contentY int) int {
	gtx, ops := p.gtx, p.gtx.Ops
	x := r.Max.X - p.closeRoom()
	stacked := r.Dx() < gtx.Dp(480)
	height := 0
	for i := len(cs) - 1; i >= 0; i-- {
		call, size, from := p.ctrl(cs[i], 0)
		x -= size.X
		at := image.Pt(x, r.Min.Y)
		if stacked {
			at = image.Pt(r.Min.X, contentY)
			height = max(height, size.Y)
		}
		p.st.shift(from, len(p.st.controls), at)
		place(ops, call, at)
		x -= gtx.Dp(8)
	}
	if stacked && height > 0 {
		return contentY + height + gtx.Dp(16)
	}
	return contentY
}

// rows draws rows from y in r and returns where the next would start: each
// heading as a small label, and the rows between headings together in a card.
func (p *page) rows(r image.Rectangle, y int, rows []settingRow) int {
	drawn := false
	for i := 0; i < len(rows); {
		if rows[i].heading != "" {
			if drawn {
				y += p.gtx.Dp(18)
			}
			y = p.sectionLabel(r, y, rows[i].heading)
			i++
			continue
		}
		j := i + 1
		for j < len(rows) && rows[j].heading == "" && !rows[j].newCard {
			j++
		}
		if drawn && (i == 0 || rows[i-1].heading == "") {
			y += p.gtx.Dp(12)
		}
		y = p.card(r, y, rows[i:j])
		drawn = true
		i = j
	}
	return y
}

// row draws one row from y and returns where the next starts.
func (p *page) row(r image.Rectangle, y int, row settingRow) int {
	if len(row.members) > 0 {
		return p.memberRow(r, y, row)
	}
	gtx, ops, col := p.gtx, p.gtx.Ops, p.col
	lx := r.Min.X
	var tc op.CallOp
	var tsz image.Point
	if row.icon != "" {
		tc, tsz = p.iconTile(row.icon)
		lx += tsz.X + gtx.Dp(14)
	}
	lc, ls := p.textBlock(row.label, 13.5, col.title, font.SemiBold, max(r.Max.X-lx, 1))
	var hc op.CallOp
	var hs image.Point
	type text struct {
		call op.CallOp
		size image.Point
	}
	var extra []text
	extraH := 0
	for _, l := range row.lines {
		for _, w := range p.wrap(l, 12, max(r.Max.X-lx, 1)) {
			call, size := p.text(w, 12, col.muted)
			extra = append(extra, text{call, size})
			extraH += size.Y
		}
	}
	gap := gtx.Dp(8)
	type laid struct {
		call     op.CallOp
		size     image.Point
		from, to int // its hit areas, at the macro's origin until placed
	}
	var cs []laid
	w, h := 0, 0
	if row.pill != "" {
		call, size := p.pill(row.pill, row.tone)
		cs = append(cs, laid{call, size, len(p.st.controls), len(p.st.controls)})
		w, h = size.X, size.Y
	}
	for _, k := range row.ctrls {
		if k.kind == ctlText {
			width := k.width
			if width <= 0 {
				width = fieldWidth
			}
			scale := gtx.Metric.PxPerDp
			if scale == 0 {
				scale = 1
			}
			k.width = min(width, max(int(float32(r.Max.X-lx)/scale), 1))
		}
		p.room = r.Max.X - lx
		call, size, from := p.ctrl(k, 0)
		p.room = 0
		cs = append(cs, laid{call, size, from, len(p.st.controls)})
		if w > 0 {
			w += gap
		}
		w += size.X
		h = max(h, size.Y)
	}
	r.Min.X = lx
	// Controls that cannot share the row flow vertically at narrow widths.
	wrapControls := w > r.Dx() && len(cs) > 1
	if wrapControls {
		w, h = 0, 0
		for i, c := range cs {
			w = max(w, c.size.X)
			h += c.size.Y
			if i > 0 {
				h += gap
			}
		}
	}
	// The hint goes last: a long one wraps in the room the controls leave.
	switch {
	case row.hint != "" && row.monoHint:
		hc, hs = p.fitMonoHint(row.hint, max(r.Dx(), 0))
	case row.hint != "":
		room := r.Dx()
		if w > 0 && room-w-2*gap > gtx.Dp(160) {
			room -= w + 2*gap
		}
		hc, hs = p.textBlock(row.hint, 12, col.muted, font.Normal, room)
	}
	labelH := ls.Y + extraH + hs.Y
	labelW := max(ls.X, hs.X)
	for _, e := range extra {
		labelW = max(labelW, e.size.X)
	}
	stacked := wrapControls || labelW+gap+w > r.Dx()
	rowH := max(max(labelH, h, tsz.Y)+gtx.Dp(22), gtx.Dp(rowDp))
	if stacked {
		rowH = labelH + gap + h + gtx.Dp(22)
	}
	ty := y + (rowH-labelH)/2
	if stacked {
		ty = y + gtx.Dp(11)
	}
	if row.icon != "" {
		place(ops, tc, image.Pt(r.Min.X-tsz.X-gtx.Dp(14), y+(rowH-tsz.Y)/2))
	}
	place(ops, lc, image.Pt(r.Min.X, ty))
	ty += ls.Y
	for _, e := range extra {
		place(ops, e.call, image.Pt(r.Min.X, ty))
		ty += e.size.Y
	}
	if hs.Y > 0 {
		place(ops, hc, image.Pt(r.Min.X, ty))
	}
	x := r.Max.X - w
	cy := y + (rowH-h)/2
	if stacked {
		x, cy = r.Min.X, y+gtx.Dp(11)+labelH+gap
	}
	for _, c := range cs {
		at := image.Pt(x, cy+(h-c.size.Y)/2)
		if wrapControls {
			at = image.Pt(x, cy)
		}
		p.st.shift(c.from, c.to, at)
		place(ops, c.call, at)
		if wrapControls {
			cy += c.size.Y + gap
		} else {
			x += c.size.X + gap
		}
	}
	return y + rowH
}

// rowDp is a settings row's least height.
const rowDp = 60

// blockRow draws a small heading and its controls side by side across the pane.
func (p *page) blockRow(r image.Rectangle, y int, row settingRow) int {
	gtx, ops := p.gtx, p.gtx.Ops
	call, size := p.textW(row.label, 13.5, p.col.title, font.SemiBold)
	place(ops, call, image.Pt(r.Min.X, y))
	y += size.Y + gtx.Dp(2)
	for _, line := range p.wrap(row.hint, 12, r.Dx()) {
		hc, hs := p.text(line, 12, p.col.muted)
		place(ops, hc, image.Pt(r.Min.X, y))
		y += hs.Y
	}
	y += gtx.Dp(12)
	n := len(row.ctrls)
	if n == 0 {
		return y
	}
	gap := gtx.Dp(10)
	fit := max((r.Dx()+gap)/(gtx.Dp(swatchMinW)+gap), 1)
	cols := min(n, blockPerRow, fit)
	w := max((r.Dx()-(cols-1)*gap)/cols, 1)
	h := 0
	for i, k := range row.ctrls {
		if i > 0 && i%cols == 0 {
			y += h + gap
			h = 0
		}
		c, size, from := p.ctrl(k, w)
		at := image.Pt(r.Min.X+(i%cols)*(w+gap), y)
		p.st.shift(from, len(p.st.controls), at)
		place(ops, c, at)
		h = max(h, size.Y)
	}
	return y + h + gtx.Dp(5)
}

// blockPerRow is how many controls a block row puts side by side before it
// wraps: ten theme swatches show as two rows of five. A narrow pane puts fewer
// in a row so none gets narrower than swatchMinW.
const (
	blockPerRow = 5
	swatchMinW  = unit.Dp(108)
)
