package ui

import (
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"github.com/beefysalad/kaze-terminal/internal/config"
	"github.com/beefysalad/kaze-terminal/internal/profiles"
	"image"
	"strconv"
	"strings"
)

var profileColors = []string{"magenta", "blue", "green", "yellow", "red", "cyan"}

type profileDraft struct {
	name, dir, id, err string
	color              int
}
type profileUI struct {
	providerState
	hidden, started, open bool
	button, menu          int
	selected              int
	anchor                image.Rectangle
	rows                  []image.Rectangle
	draft                 *profileDraft
}

func profileSection() settingsSection {
	return settingsSection{title: "Profiles", icon: "agents", hint: "Switch environments or open a profile in a separate window.", rows: (*window).profileRows, act: (*window).profileAct}
}
func (win *window) profileRows() []settingRow {
	rt := win.opt.profile
	if d := win.profiles.draft; d != nil {
		label := "Create profile"
		if d.id != "" {
			label = "Save changes"
		}
		var chips []ctrl
		for i, c := range profileColors {
			chips = append(chips, ctrl{kind: ctlColor, id: "profile.color", arg: i, text: c, on: d.color == i})
		}
		rows := []settingRow{{heading: label},
			{label: "Name", ctrls: []ctrl{{kind: ctlText, id: "profile.name", val: d.name, placeholder: "Work", width: 230, err: d.err, set: func(s string) { d.name = s; d.err = "" }}}},
			{label: "Profile color", ctrls: chips}}
		if d.id == "" {
			rows = append(rows, settingRow{label: "Default project directory", hint: "Optional. Leave empty to start in your home folder.", block: true, ctrls: []ctrl{{kind: ctlText, id: "profile.dir", val: d.dir, placeholder: "~/Documents/work", width: 260, set: func(s string) { d.dir = s; d.err = "" }}, {kind: ctlButton, id: "profile.pick", text: "Choose…", dead: win.wsp.picking}}},
				settingRow{label: "Start fresh", hint: "Separate settings, workspaces and agent folders. Project files and OS credentials may still be shared."})
		}
		return append(rows, settingRow{ctrls: []ctrl{{kind: ctlButton, id: "profile.cancel", text: "Cancel"}, {kind: ctlButton, id: "profile.save", text: label, strong: true, dead: strings.TrimSpace(d.name) == "" || win.wsp.picking}}})
	}
	rows := []settingRow{{heading: "On this computer"}}
	for i, p := range rt.group.registry.List() {
		r := settingRow{label: p.Name, ctrls: []ctrl{{kind: ctlButton, id: "profile.edit", arg: i, text: "Edit"}}}
		if p.ID == rt.id {
			r.pill, r.tone = "Active", "ok"
		} else {
			r.ctrls = append(r.ctrls, ctrl{kind: ctlButton, id: "profile.window", arg: i, text: "New window"}, ctrl{kind: ctlButton, id: "profile.switch", arg: i, text: "Switch", strong: true})
		}
		rows = append(rows, r)
	}
	return append(rows, settingRow{label: "New profile", hint: "Start with an empty workspace list.", ctrls: []ctrl{{kind: ctlButton, id: "profile.new", text: "New profile", strong: true}}},
		settingRow{heading: "Current profile"}, win.startDirRow(),
		settingRow{label: "Agent accounts", hint: "Manage Claude accounts and agent setup for this profile.", ctrls: []ctrl{{kind: ctlButton, id: "profile.agents", text: "Agents"}}})
}
func (win *window) profileAct(id string, arg int) {
	rt := win.opt.profile
	r := rt.group.registry
	ui := &win.profiles
	list := r.List()
	switch id {
	case "profile.new":
		ui.draft = &profileDraft{color: len(list) % len(profileColors)}
	case "profile.cancel":
		ui.draft = nil
	case "profile.edit", "profile.window", "profile.switch":
		if arg < 0 || arg >= len(list) {
			return
		}
		p := list[arg]
		if id == "profile.edit" {
			ui.draft = &profileDraft{name: p.Name, id: p.ID, color: p.Color}
		} else {
			win.switchProfile(p.ID, id == "profile.window")
		}
	case "profile.color":
		if ui.draft != nil {
			ui.draft.color = arg
		}
		return
	case "profile.pick":
		win.pickStartDir()
		return
	case "ws.start.pick":
		win.pickStartDir()
		return
	case "ws.start.home":
		win.setStartDir("")
		return
	case "profile.agents":
		win.openAgentSettings()
		return
	case "profile.save":
		d := ui.draft
		if d == nil {
			return
		}
		if d.id != "" {
			if err := r.Edit(d.id, d.name, d.color); err != nil {
				d.err = err.Error()
				return
			}
		} else {
			dir := strings.TrimSpace(d.dir)
			if _, err := config.ResolveStartDir(dir, win.home); err != nil {
				d.err = err.Error()
				return
			}
			p, err := r.Create(d.name, d.color, func(path string) error {
				if dir == "" {
					return nil
				}
				return config.Set(path, "start_dir", dir)
			})
			if err != nil {
				d.err = err.Error()
				return
			}
			win.switchProfile(p.ID, false)
		}
		ui.draft = nil
	}
	win.set.scroll = 0
	win.set.focus = -1
}
func (win *window) openProfiles(create bool) {
	win.openSettings()
	for i, s := range win.sections() {
		if s.title == "Profiles" {
			win.selectSection(i)
			if create && win.set.section == i {
				win.profileAct("profile.new", 0)
			}
			return
		}
	}
}
func (win *window) profileButton(gtx layout.Context, r image.Rectangle) image.Rectangle {
	rt := win.opt.profile
	if rt == nil || r.Empty() {
		return r
	}
	list := rt.group.registry.List()
	if len(list) < 2 {
		return r
	}
	for _, p := range list {
		if p.ID != rt.id {
			continue
		}
		h := gtx.Dp(48)
		a := image.Rect(r.Min.X+gtx.Dp(6), r.Min.Y, r.Max.X-gtx.Dp(6), r.Min.Y+h-gtx.Dp(5))
		win.profiles.anchor = a
		win.profileLabel(gtx, a, p, true, win.side.mode == sideRail)
		area := clip.Rect(a).Push(gtx.Ops)
		event.Op(gtx.Ops, &win.profiles.button)
		area.Pop()
		r.Min.Y += h
		break
	}
	return r
}
func (win *window) profileLabel(gtx layout.Context, r image.Rectangle, p profiles.Profile, button, rail bool) {
	c := win.ui
	ink := c.bars.popFG
	col := c.memberColor(profileColors[p.Color])
	if button {
		ink = c.bars.title
		paint.FillShape(gtx.Ops, mix(c.surf.Shell, col, .16), clip.UniformRRect(r, gtx.Dp(10)).Op(gtx.Ops))
	}
	tile := centred(r, gtx.Dp(26))
	if !rail {
		tile = tile.Add(image.Pt(r.Min.X+gtx.Dp(9)-tile.Min.X, 0))
	}
	paint.FillShape(gtx.Ops, col, clip.UniformRRect(tile, gtx.Dp(8)).Op(gtx.Ops))
	call, sz := c.labelW(gtx, strings.ToUpper(string([]rune(p.Name)[0])), 13, onFill(col), font.Bold)
	place(gtx.Ops, call, tile.Min.Add(tile.Size().Sub(sz).Div(2)))
	if rail {
		return
	}
	x := tile.Max.X + gtx.Dp(10)
	call, sz = c.fitSideWeight(gtx, p.Name, 13, r.Max.X-x-gtx.Dp(35), ink, font.SemiBold)
	place(gtx.Ops, call, image.Pt(x, r.Min.Y+(r.Dy()-sz.Y)/2))
	if button {
		c.icon(gtx, "down", centred(image.Rect(r.Max.X-gtx.Dp(40), r.Min.Y, r.Max.X, r.Max.Y), gtx.Dp(14)), ink)
	}
}
func (win *window) drawProfileMenu(gtx layout.Context) {
	u := &win.profiles
	if !u.open {
		return
	}
	rt := win.opt.profile
	g := rt.group
	list := g.registry.List()
	pad, h := gtx.Dp(7), gtx.Dp(40)
	size := gtx.Constraints.Max
	w := min(gtx.Dp(290), size.X-2*pad)
	x := min(u.anchor.Min.X, size.X-w-pad)
	y := u.anchor.Max.Y + pad
	n := max(1, min(len(list)+2, (size.Y-y-3*pad)/h))
	skip := max(0, u.selected-n+1)
	box := image.Rect(x, y, x+w, y+2*pad+n*h)
	c := win.ui
	c.popSurface(gtx, box)
	u.rows = make([]image.Rectangle, len(list)+2)
	for j := range n {
		i := skip + j
		if i >= len(u.rows) {
			break
		}
		row := image.Rect(x+pad, y+pad+j*h, x+w-pad, y+pad+(j+1)*h)
		u.rows[i] = row
		if u.selected == i {
			paint.FillShape(gtx.Ops, c.bars.raised, clip.UniformRRect(row, gtx.Dp(9)).Op(gtx.Ops))
		}
		label := "New profile"
		if i < len(list) {
			p := list[i]
			icon := "tabs"
			count := ""
			if p.ID == rt.id {
				icon = "check"
			} else {
				g.mu.Lock()
				if other := g.live[p.ID]; other != nil {
					if k := other.running.Load(); k > 0 {
						count = strconv.Itoa(int(k)) + " running"
					}
				}
				g.mu.Unlock()
			}
			a := row
			if count != "" {
				a.Max.X -= gtx.Dp(62)
			}
			win.profileLabel(gtx, a, p, false, false)
			c.icon(gtx, icon, centred(image.Rect(row.Max.X-gtx.Dp(40), row.Min.Y, row.Max.X, row.Max.Y), gtx.Dp(16)), c.bars.popFG)
			if count != "" {
				call, sz := c.labelW(gtx, count, 11, c.bars.popMuted, font.Medium)
				place(gtx.Ops, call, image.Pt(row.Max.X-gtx.Dp(37)-sz.X, row.Min.Y+(h-sz.Y)/2))
			}
			continue
		}
		if i > len(list) {
			label = "Manage profiles"
		}
		call, sz := c.labelW(gtx, label, 12.5, c.bars.popFG, font.Medium)
		place(gtx.Ops, call, image.Pt(row.Min.X+gtx.Dp(10), row.Min.Y+(h-sz.Y)/2))
	}
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.menu)
	area.Pop()
}
func (win *window) profileEvents(gtx layout.Context) {
	u := &win.profiles
	if win.opt.profile == nil {
		return
	}
	if !u.open {
		if _, ok := gtx.Event(pointer.Filter{Target: &u.button, Kinds: pointer.Press}); ok {
			u.open = true
			u.selected = 0
			win.redraw()
		}
		return
	}
	list := win.opt.profile.group.registry.List()
	for u.open {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.menu, Kinds: pointer.Press | pointer.Move}, key.Filter{Name: key.NameEscape}, key.Filter{Name: key.NameDownArrow}, key.Filter{Name: key.NameUpArrow}, key.Filter{Name: key.NameReturn, Optional: key.ModShift}, key.Filter{Name: key.NameEnter, Optional: key.ModShift})
		if !ok {
			return
		}
		pick, separate := -1, false
		switch e := ev.(type) {
		case key.Event:
			if e.State != key.Press {
				continue
			}
			switch e.Name {
			case key.NameEscape:
				u.open = false
			case key.NameDownArrow:
				u.selected = (u.selected + 1) % (len(list) + 2)
			case key.NameUpArrow:
				u.selected = (u.selected + len(list) + 1) % (len(list) + 2)
			default:
				pick = u.selected
				separate = e.Modifiers.Contain(key.ModShift)
			}
		case pointer.Event:
			at := e.Position.Round()
			if e.Kind == pointer.Press {
				u.open = false
			}
			for i, r := range u.rows {
				if at.In(r) {
					u.selected = i
					if e.Kind == pointer.Press {
						pick = i
						separate = e.Buttons.Contain(pointer.ButtonSecondary) || at.X >= r.Max.X-gtx.Dp(40)
					}
					break
				}
			}
		}
		if pick >= 0 {
			u.open = false
			if pick < len(list) {
				win.switchProfile(list[pick].ID, separate)
			} else {
				win.openProfiles(pick == len(list))
			}
		}
		win.redraw()
	}
}
