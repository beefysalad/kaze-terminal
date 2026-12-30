package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/beefysalad/kaze-terminal/internal/render"
	"github.com/beefysalad/kaze-terminal/internal/theme"
	"github.com/beefysalad/kaze-terminal/internal/usage"
)

// grpNone is no status group: nothing hovered.
const grpNone statusGroup = -1

// statusState is the status bar as last drawn, for input.
type statusState struct {
	tag     *int
	l       statusLayout
	m       statusModel
	y       int         // the bar's top in window px
	hover   statusGroup // grpNone when the pointer is elsewhere
	workers workerPopover
	card    resourceCardState
	cache   statusLayoutCache
	locale  system.Locale
	bat     batteryInkCache

	usageBox  image.Rectangle // where the usage card was last drawn
	usageFade fader
}

func statusDimsFor(gtx layout.Context) statusDims {
	// 20 from the window's edge to the first group, 18 between groups.
	return statusDims{H: gtx.Dp(statusDp), Pad: gtx.Dp(11), ItemPad: gtx.Dp(9), Icon: gtx.Dp(14),
		Gap: gtx.Dp(6), Tie: gtx.Dp(5), Meter: gtx.Dp(38), PillPad: gtx.Dp(8), Dot: gtx.Dp(6), Battery: gtx.Dp(22)}
}

// clickable reports whether a status group does something when clicked (spec 6.2).
func clickable(g statusGroup) bool {
	return g == grpAccount || g == grpWorkers || g == grpUpdate || g == grpAgents || g == grpServers || g == grpUsage || g == grpOtherUsage
}

// statusRect is a group's rectangle in window px, empty when not shown.
func (win *window) statusRect(g statusGroup) image.Rectangle {
	r, ok := win.stat.l.Groups[g]
	if !ok {
		return image.Rectangle{}
	}
	return r.Add(image.Pt(0, win.stat.y))
}

// statusText measures text the way the status bar draws it.
func (c *chrome) statusMeasure(gtx layout.Context) func(string, bool) int {
	return func(s string, mono bool) int {
		face := font.Font{Typeface: chromeFace, Weight: font.SemiBold}
		if mono {
			face = font.Font{Typeface: monoFace}
		}
		return c.textWidth(gtx, s, 11.5, face)
	}
}

// drawStatus lays out and draws the status bar at y, and takes its input.
func (win *window) drawStatus(gtx layout.Context, y int, now time.Time) {
	c, ops, th := win.ui, gtx.Ops, win.ui.th
	d := statusDimsFor(gtx)
	width := gtx.Constraints.Max.X
	m := win.statusModel(now)
	// Locale affects shaping as well as fonts and scale.
	if win.stat.locale != gtx.Locale {
		win.stat.cache.valid = false
		win.stat.locale = gtx.Locale
	}
	l := win.stat.cache.layout(m, width, d, gtx.Metric, c.shaper, c.statusMeasure(gtx))
	win.stat.cache.font = c.shaper // measuring can discover a fallback font
	if _, ok := l.Groups[win.stat.hover]; !ok {
		win.stat.hover = grpNone
	}
	win.stat.l, win.stat.m, win.stat.y = l, m, y

	off := op.Offset(image.Pt(0, y)).Push(ops)
	paint.FillShape(ops, c.surf.Shell, clip.Rect{Max: image.Pt(width, d.H)}.Op())
	mid := d.H / 2
	ip, gap, tie := d.ItemPad, d.Gap, d.Tie
	if l.Tight {
		ip, gap, tie = d.ItemPad/2, d.Gap/2, d.Tie/2
	}
	k := &c.bars
	text := func(x int, s string, mono bool, col color.NRGBA) int {
		var call op.CallOp
		var sz image.Point
		if mono {
			call, sz = c.labelMono(gtx, s, 11.5, col)
		} else {
			call, sz = c.labelW(gtx, s, 11.5, col, font.SemiBold)
		}
		place(ops, call, image.Pt(x, mid-sz.Y/2))
		return x + sz.X
	}
	icon := func(x int, name string, col color.NRGBA) int {
		c.icon(gtx, name, image.Rect(x, mid-d.Icon/2, x+d.Icon, mid-d.Icon/2+d.Icon), col)
		return x + d.Icon
	}
	pill := func(r image.Rectangle, ink pillInk) image.Rectangle {
		h := gtx.Dp(20)
		box := image.Rect(r.Min.X+ip, mid-h/2, r.Max.X-ip, mid-h/2+h)
		paint.FillShape(ops, ink.fill, clip.UniformRRect(box, h/2).Op(ops))
		return box
	}
	for g, r := range l.Groups {
		if g == win.stat.hover && (clickable(g) || g == grpMem) {
			in := gtx.Dp(1)
			if l.Tight {
				in = 0
			}
			hr := image.Rect(r.Min.X+in, mid-gtx.Dp(13), r.Max.X-in, mid+gtx.Dp(13))
			paint.FillShape(ops, c.surf.Hover, clip.UniformRRect(hr, gtx.Dp(9)).Op(ops))
		}
		x := r.Min.X + ip
		switch g {
		case grpFolder:
			x = icon(x, "folder", k.muted) + gap
			text(x, l.FolderText, true, k.folder)
		case grpBranch:
			x = icon(x, "branch", k.branch) + gap
			x = text(x, l.BranchText, true, k.branch)
			if !l.Compact.BranchCounts {
				if m.Add > 0 {
					x = text(x+gap, "+"+strconv.Itoa(m.Add), true, k.done)
				}
				if m.Del > 0 {
					text(x+gap/2, "−"+strconv.Itoa(m.Del), true, k.high)
				}
			}
		case grpUpdate:
			box := pill(r, k.run)
			x = icon(box.Min.X+d.PillPad, "up", k.run.text)
			if !l.Compact.Update {
				text(x+tie, "Update "+m.Update, false, k.run.text)
			}
		case grpAgents:
			ink := k.run
			if m.Waiting > 0 {
				ink = k.wait
			}
			box := pill(r, ink)
			dot := image.Rect(box.Min.X+d.PillPad, mid-d.Dot/2, box.Min.X+d.PillPad+d.Dot, mid-d.Dot/2+d.Dot)
			if m.Waiting > 0 {
				paint.FillShape(ops, th.Needs, clip.Ellipse(dot).Op(ops))
			} else {
				c.runningMark(gtx, centeredMarkBox(dot, gtx.Dp(12)))
			}
			text(dot.Max.X+gap, agentsPill(m, l.Compact.Agents), false, ink.text)
		case grpServers:
			dots := m.Servers
			if l.Compact.AggregateServers {
				agg := serverDot{Up: true}
				for _, s := range m.Servers {
					agg.Down = agg.Down || s.Down
					agg.Up = agg.Up && s.Up
				}
				dots = []serverDot{agg}
			}
			for _, s := range dots {
				col := k.muted
				switch {
				case s.Down:
					col = th.UsageHigh
				case s.Up:
					col = th.Done
				}
				paint.FillShape(ops, col, clip.Ellipse(image.Rect(x, mid-d.Dot/2, x+d.Dot, mid-d.Dot/2+d.Dot)).Op(ops))
				x += d.Dot + d.Dot*2/3
			}
			if !l.Compact.ServersLabel {
				x = text(x-d.Dot*2/3+gap, serversCount(m.Servers), true, k.value)
				c.statusLabel(gtx, x+gap, mid, "UP")
			}
		case grpAccount:
			text(icon(x, "user", k.muted)+gap, l.AccountText, false, k.value)
		case grpModel:
			text(x, l.ModelText, true, k.value)
		case grpOtherUsage:
			c.railLogo(gtx, otherUsageAgent(m.UsageAgent), r, k.muted)
		case grpUsage:
			if m.UsageAgent != "" {
				c.railLogo(gtx, m.UsageAgent, image.Rect(x, 0, x+d.Icon, d.H), k.value)
				x += d.Icon + gap
			}
			for i, key := range l.UsageKeys {
				u := usageByKey(m.Usage, key)
				if i > 0 {
					x += 2 * gap
				}
				if !l.Compact.UsageLabels {
					x = c.statusLabel(gtx, x, mid, strings.ToUpper(u.Key)) + tie
				}
				if !l.Compact.UsageMeters {
					x = c.meter(gtx, x, mid, d.Meter, u.Pct, c.levelColor(u.Level)) + tie
				}
				pc := k.value
				switch u.Level {
				case usage.Warn:
					pc = k.needs
				case usage.High:
					pc = k.high
				}
				x = text(x, strconv.Itoa(u.Pct)+"%", true, pc)
			}
		case grpMem:
			cpu, ram := resourceValues(m.Resources.Total, m.Resources.Partial)
			col := c.resourceColor(m.Resources.Level)
			ink := k.goInk
			switch m.Resources.Level {
			case 1:
				ink = k.needs
			case 2:
				ink = k.high
			}
			if !l.Compact.ResourcesLabel {
				x = c.statusLabel(gtx, x, mid, "CPU") + tie
			}
			if !l.Compact.ResourcesMeter {
				if m.Resources.Total.CPUValid {
					x = c.meter(gtx, x, mid, d.Meter, int(m.Resources.Total.CPU), col) + tie
				} else {
					x = c.meter(gtx, x, mid, d.Meter, 0, col) + tie
				}
			}
			x = text(x, cpu, true, ink)
			if l.Compact.ResourcesLabel {
				x = text(x+gap, "·", false, k.muted)
				x += gap
			} else {
				x = c.statusLabel(gtx, x+2*gap, mid, "RAM") + tie
			}
			text(x, ram, true, k.value)
		case grpWorkers:
			c.workerMark(gtx, image.Rect(x, mid-d.Icon/2, x+d.Icon, mid+d.Icon/2), k.goInk)
			text(x+d.Icon+gap, workerCounter(m.Workers), true, k.value)
		case grpTabs:
			x = icon(x, "tabs", k.muted) + gap
			unit := " tabs"
			if m.Tabs == 1 {
				unit = " tab"
			}
			text(x, strconv.Itoa(m.Tabs)+unit, true, k.value)
		case grpNotice:
			text(x, l.NoticeText, true, k.value)
		case grpBattery:
			ink := win.stat.bat.get(c, m.Battery.Percent, m.Battery.Charging)
			c.batteryGlyph(gtx, x, mid, m.Battery.Percent, ink)
			text(x+d.Battery+gap, batteryText(m.Battery.Percent), true, ink.text)
		}
	}
	off.Pop()

	if win.stat.tag == nil {
		win.stat.tag = new(int)
	}
	area := clip.Rect(image.Rect(0, y, width, y+d.H)).Push(ops)
	if clickable(win.stat.hover) {
		pointer.CursorPointer.Add(ops)
	}
	event.Op(ops, win.stat.tag)
	area.Pop()
}

// statusLabel draws a small uppercase label and returns its right edge.
func (c *chrome) statusLabel(gtx layout.Context, x, mid int, s string) int {
	call, sz := c.labelW(gtx, s, 10.5, c.statusLabelColor(), font.SemiBold)
	place(gtx.Ops, call, image.Pt(x, mid-sz.Y/2))
	return x + sz.X
}

// meter draws a w px usage meter at pct on the shell and returns its right edge.
func (c *chrome) meter(gtx layout.Context, x, mid, w, pct int, col color.NRGBA) int {
	return c.meterOn(gtx, x, mid, w, pct, col, c.surf.Side)
}

// meterOn is meter with the track's colour, for other surfaces.
func (c *chrome) meterOn(gtx layout.Context, x, mid, w, pct int, col, trackCol color.NRGBA) int {
	h := max(gtx.Dp(4), 2)
	track := image.Rect(x, mid-h/2, x+w, mid-h/2+h)
	paint.FillShape(gtx.Ops, trackCol, clip.UniformRRect(track, h/2).Op(gtx.Ops))
	if fill := w * min(max(pct, 0), 100) / 100; fill > 0 {
		paint.FillShape(gtx.Ops, col, clip.UniformRRect(image.Rect(x, track.Min.Y, x+fill, track.Max.Y), h/2).Op(gtx.Ops))
	}
	return x + w
}

// levelColor is a usage level's colour: accent, amber or red.
func (c *chrome) levelColor(l usage.Level) color.NRGBA {
	switch l {
	case usage.Warn:
		return c.th.Needs
	case usage.High:
		return c.th.UsageHigh
	}
	return c.th.Accent
}

func usageByKey(ds []usage.Detail, k string) usage.Detail {
	for _, d := range ds {
		if d.Key == k {
			return d
		}
	}
	return usage.Detail{Key: k}
}

// statusEvents handles hover and clicks on the status bar (spec 6.2).
func (win *window) statusEvents(gtx layout.Context) {
	win.workerPopoverEvents(gtx)
	win.accountPopoverEvents(gtx)
	win.resourceCardEvents(gtx)
	if win.stat.tag == nil {
		win.stat.tag = new(int) // before the first draw, so its filter is up when the first click comes
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: win.stat.tag, Kinds: pointer.Press | pointer.Move | pointer.Enter | pointer.Leave})
		if !ok {
			return
		}
		if e, ok := ev.(pointer.Event); ok && !win.bench.IgnoreInput() {
			win.statusPointer(e)
		}
	}
}

// statusPointer applies one pointer event in window px.
func (win *window) statusPointer(e pointer.Event) {
	p := e.Position.Round()
	at := grpNone
	for g := range win.stat.l.Groups {
		if p.In(win.statusRect(g)) {
			at = g
		}
	}
	switch e.Kind {
	case pointer.Leave:
		if win.stat.card.hovered || p.In(win.stat.card.bridge) {
			return
		}
		at = grpNone
	case pointer.Press:
		if e.Buttons.Contain(pointer.ButtonPrimary) {
			win.statusClick(at)
		}
	}
	if at != win.stat.hover {
		win.stat.hover = at
		if win.w != nil {
			win.w.Invalidate() // one frame for the hover fill or the card, never a loop
		}
	}
}

func (win *window) statusClick(g statusGroup) {
	switch g {
	case grpAccount:
		win.toggleAccountPopover()
	case grpWorkers:
		win.stat.workers.open = !win.stat.workers.open
		if win.w != nil {
			win.w.Invalidate()
		}
	case grpUpdate:
		win.updClick()
	case grpAgents:
		win.toggleBoard()
	case grpServers:
		win.showServer()
	case grpUsage, grpOtherUsage:
		win.openAgentSettings()
	}
}

// drawUsageCard is the card above the usage group while it is hovered (spec 6.2).
func (win *window) drawUsageCard(gtx layout.Context) {
	win.drawWorkerPopover(gtx)
	win.drawAccountPopover(gtx)
	shown := win.stat.hover == grpOtherUsage || win.stat.hover == grpUsage && (len(win.stat.m.Usage) > 0 || win.stat.m.UsageAgent != "")
	if f := &win.stat.usageFade; shown {
		win.recordUsageCard(f.record(gtx))
		f.keep()
	}
	win.motion.paint(gtx, &win.stat.usageFade, shown)
}

// recordUsageCard paints the usage card above its group.
func (win *window) recordUsageCard(gtx layout.Context) {
	c, ops := win.ui, gtx.Ops
	agent, details := win.stat.m.UsageAgent, win.stat.m.Usage
	if win.stat.hover == grpOtherUsage {
		agent, details = otherUsageAgent(agent), win.stat.m.OtherUsage
	}
	r := win.statusRect(win.stat.hover)
	w := gtx.Dp(290)
	pad, lh := gtx.Dp(14), gtx.Dp(22)
	rows := len(details)
	h := pad + gtx.Dp(22) + rows*(lh+gtx.Dp(14)) + gtx.Dp(30)
	edge := gtx.Dp(popEdgeDp)
	x := max(min(max(r.Max.X-w, edge), gtx.Constraints.Max.X-w-edge), 0)
	box := image.Rect(x, r.Min.Y-gtx.Dp(8)-h, x+w, r.Min.Y-gtx.Dp(8))
	win.stat.usageBox = box
	k := &c.bars
	c.popSurface(gtx, box)
	y := box.Min.Y + pad
	suffix := " usage"
	if win.opt.Config.UsageDisplay == "remaining" {
		suffix = " · Remaining"
	}
	title, source := "Claude"+suffix, "From Claude Code's status line."
	if agent == "codex" {
		title, source = "Codex"+suffix, "From the local Codex session."
	} else if win.accts.several() {
		t := win.mgr.Active()
		if win.stat.hover == grpOtherUsage {
			t = win.mgr.Lookup(win.agentUsage.lastClaude)
		}
		title += " on " + win.accts.store.Name(win.shownAccount(t))
	}
	call, sz := c.labelW(gtx, title, 12.5, k.popFG, font.SemiBold)
	place(ops, call, image.Pt(box.Min.X+pad, y))
	y += sz.Y + gtx.Dp(8)
	for _, u := range details {
		mid := y + lh/2
		call, sz := c.labelW(gtx, u.Name, 11.5, k.popMuted, font.Medium)
		place(ops, call, image.Pt(box.Min.X+pad, mid-sz.Y/2))
		mx := box.Min.X + pad + gtx.Dp(72)
		c.meterOn(gtx, mx, mid, box.Max.X-pad-gtx.Dp(48)-mx, u.Pct, c.levelColor(u.Level), k.raised)
		pc := k.popFG
		switch u.Level {
		case usage.Warn:
			pc = k.popNeeds
		case usage.High:
			pc = k.popHigh
		}
		pcall, psz := c.labelMono(gtx, strconv.Itoa(u.Pct)+"%", 11, pc)
		place(ops, pcall, image.Pt(box.Max.X-pad-psz.X, mid-psz.Y/2))
		y += lh
		if u.Reset != "" {
			rc, _ := c.labelW(gtx, u.Reset, 10.5, k.popMuted, font.Normal)
			place(ops, rc, image.Pt(mx, y-gtx.Dp(4)))
		}
		y += gtx.Dp(14)
	}
	paint.FillShape(ops, k.line, clip.Rect(image.Rect(box.Min.X+pad, y, box.Max.X-pad, y+1)).Op())
	if rows == 0 {
		source = "No usage yet. Check Settings, Agents."
	}
	fc, fs := c.labelW(gtx, source, 10.5, k.popMuted, font.Normal)
	place(ops, fc, image.Pt(box.Min.X+pad, y+(box.Max.Y-y-fs.Y)/2))
}

// statusLabelColor is the small uppercase labels' colour (5H, SERVERS).
func (c *chrome) statusLabelColor() color.NRGBA { return c.bars.muted }

// statusValueColor is the plain readouts' colour (memory, tabs, the notice).
func (c *chrome) statusValueColor() color.NRGBA { return c.bars.value }

// batteryTexts are "0%" to "100%", made once so a frame never builds one.
var batteryTexts = func() (t [101]string) {
	for i := range t {
		t[i] = strconv.Itoa(i) + "%"
	}
	return t
}()

// batteryText is the battery group's percent.
func batteryText(pct int) string { return batteryTexts[min(max(pct, 0), 100)] }

// batteryInk is the battery group's colours: the status colours normally,
// amber at 20 % or less, red at 10 % or less, a green bolt while charging,
// each kept readable on the bar.
type batteryInk struct {
	outline, fill, text, boltFill, boltEdge color.NRGBA
	bolt                                    bool
}

func (c *chrome) batteryInk(pct int, charging bool) batteryInk {
	th := c.th
	val, outline := c.statusValueColor(), th.StatusFG
	switch {
	case pct <= 10:
		val, outline = th.UsageHigh, th.UsageHigh
	case pct <= 20:
		val, outline = th.Needs, th.Needs
	}
	bg := c.surf.Shell // the status bar's background
	r := func(fg color.NRGBA) color.NRGBA { return render.Readable(fg, bg) }
	v := r(val)
	return batteryInk{outline: r(outline), fill: v, text: v, boltFill: r(th.Done), boltEdge: bg, bolt: charging}
}

// batteryInkCache keeps the last ink, so an unchanged frame does no colour math.
type batteryInkCache struct {
	valid    bool
	band     int // 0 normal, 1 low, 2 very low
	charging bool
	th       theme.Chrome // the whole theme the ink was worked out for
	ink      batteryInk
}

func (k *batteryInkCache) get(c *chrome, pct int, charging bool) batteryInk {
	band := 0
	switch {
	case pct <= 10:
		band = 2
	case pct <= 20:
		band = 1
	}
	if !k.valid || k.band != band || k.charging != charging || k.th != c.th {
		k.valid, k.band, k.charging, k.th = true, band, charging, c.th
		k.ink = c.batteryInk(pct, charging)
	}
	return k.ink
}

// batteryGlyph draws the mockup's 22x12 dp battery at x, centred on mid: an
// outline, a tip, a fill to pct and, while charging, a bolt. Every path is
// built from fixed points into the frame's ops.
func (c *chrome) batteryGlyph(gtx layout.Context, x, mid, pct int, ink batteryInk) {
	ops := gtx.Ops
	s := gtx.Metric.PxPerDp
	ox, oy := float32(x), float32(mid)-6*s
	pt := func(px, py float32) f32.Point { return f32.Pt(ox+px*s, oy+py*s) }
	rrect := func(x0, y0, w, h, r float32) clip.PathSpec {
		const k = 0.5523 // cubic approximation of a quarter circle
		r = min(r, w/2, h/2)
		x1, y1 := x0+w, y0+h
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(pt(x0+r, y0))
		p.LineTo(pt(x1-r, y0))
		p.CubeTo(pt(x1-r+r*k, y0), pt(x1, y0+r-r*k), pt(x1, y0+r))
		p.LineTo(pt(x1, y1-r))
		p.CubeTo(pt(x1, y1-r+r*k), pt(x1-r+r*k, y1), pt(x1-r, y1))
		p.LineTo(pt(x0+r, y1))
		p.CubeTo(pt(x0+r-r*k, y1), pt(x0, y1-r+r*k), pt(x0, y1-r))
		p.LineTo(pt(x0, y0+r))
		p.CubeTo(pt(x0, y0+r-r*k), pt(x0+r-r*k, y0), pt(x0+r, y0))
		p.Close()
		return p.End()
	}
	paint.FillShape(ops, ink.outline, clip.Stroke{Path: rrect(0.75, 0.75, 18, 10.5, 2.6), Width: 1.3 * s}.Op())
	paint.FillShape(ops, ink.outline, clip.Outline{Path: rrect(19.6, 3.8, 1.8, 4.4, 0.9)}.Op())
	fill := max(1.5, 15*float32(min(max(pct, 0), 100))/100)
	paint.FillShape(ops, ink.fill, clip.Outline{Path: rrect(2.4, 2.4, fill, 7.2, 1.4)}.Op())
	if !ink.bolt {
		return
	}
	bolt := func() clip.PathSpec {
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(pt(10.6, 1.6))
		p.LineTo(pt(7.4, 6.6))
		p.LineTo(pt(9.9, 6.6))
		p.LineTo(pt(8.9, 10.4))
		p.LineTo(pt(12.4, 5.2))
		p.LineTo(pt(9.9, 5.2))
		p.Close()
		return p.End()
	}
	paint.FillShape(ops, ink.boltEdge, clip.Stroke{Path: bolt(), Width: 1.2 * s}.Op())
	paint.FillShape(ops, ink.boltEdge, clip.Outline{Path: bolt()}.Op())
	paint.FillShape(ops, ink.boltFill, clip.Outline{Path: bolt()}.Op())
}
