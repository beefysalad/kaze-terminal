package ui

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/beefysalad/kaze-terminal/internal/config"
	"github.com/beefysalad/kaze-terminal/internal/profiles"
)

var profileColors = []string{"magenta", "blue", "green", "yellow", "red", "cyan"}

type profileDraft struct {
	name, dir, id, err string
	color              int
}
type profileUI struct {
	providerState
	hidden, started, open bool
	button, menu, dialog  int
	confirm, cancel       image.Rectangle
	pending               *profileClose
	closes, blockers      []profileClose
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
func (c *chrome) profileDot(gtx layout.Context, r image.Rectangle, p profiles.Profile) {
	dot := centred(r, gtx.Dp(9))
	paint.FillShape(gtx.Ops, c.memberColor(profileColors[p.Color]), clip.Ellipse(dot).Op(gtx.Ops))
}
func (win *window) profileButton(gtx layout.Context, r image.Rectangle, p profiles.Profile) {
	c := win.ui
	if win.profiles.open {
		paint.FillShape(gtx.Ops, c.bars.iconHover, clip.UniformRRect(r, gtx.Dp(9)).Op(gtx.Ops))
	}
	c.profileDot(gtx, image.Rect(r.Min.X, r.Min.Y, r.Min.X+gtx.Dp(24), r.Max.Y), p)
	call, sz := c.fitSideWeight(gtx, p.Name, 12.5, r.Dx()-gtx.Dp(48), c.bars.title, font.SemiBold)
	place(gtx.Ops, call, image.Pt(r.Min.X+gtx.Dp(24), r.Min.Y+(r.Dy()-sz.Y)/2))
	c.icon(gtx, "down", centred(image.Rect(r.Max.X-gtx.Dp(25), r.Min.Y, r.Max.X, r.Max.Y), gtx.Dp(14)), c.bars.muted)
	area := clip.Rect(r).Push(gtx.Ops)
	event.Op(gtx.Ops, &win.profiles.button)
	area.Pop()
}
func (win *window) drawProfileMenu(gtx layout.Context) {
	u := &win.profiles
	if !u.open {
		return
	}
	rt := win.opt.profile
	g := rt.group
	list := g.registry.List()
	pad, h := gtx.Dp(7), gtx.Dp(50)
	size := gtx.Constraints.Max
	w := min(gtx.Dp(336), size.X-2*pad)
	x := min(u.anchor.Min.X, size.X-w-pad)
	y := u.anchor.Max.Y + pad
	n := max(1, min(len(list)+2, (size.Y-y-3*pad)/h))
	skip := max(0, u.selected-n+1)
	box := image.Rect(x, y, x+w, y+2*pad+n*h)
	c := win.ui
	c.popSurface(gtx, box)
	u.rows = make([]image.Rectangle, len(list)+2)
	u.closes = make([]profileClose, len(list))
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
			status := rt.status(p.ID)
			right := row.Max.X
			if target := status.closeTarget; target != nil {
				btn, sz := c.softButton(gtx, "Close", c.bars.soft)
				at := image.Pt(right-sz.X-gtx.Dp(5), row.Min.Y+(h-sz.Y)/2)
				place(gtx.Ops, btn, at)
				u.closes[i] = profileClose{target, p.Name, image.Rectangle{Min: at, Max: at.Add(sz)}}
				right = at.X
			}
			icon := "tabs"
			if p.ID == rt.id {
				icon = "check"
			}
			c.icon(gtx, icon, centred(image.Rect(right-gtx.Dp(40), row.Min.Y, right, row.Max.Y), gtx.Dp(16)), c.bars.popFG)
			c.profileDot(gtx, image.Rect(row.Min.X, row.Min.Y, row.Min.X+gtx.Dp(32), row.Max.Y), p)
			left := row.Min.X + gtx.Dp(32)
			room := right - left - gtx.Dp(40)
			name, sz := c.fitSideWeight(gtx, p.Name, 13, room, c.bars.popFG, font.SemiBold)
			sub, ss := c.fitSideWeight(gtx, status.label, 11.5, room, c.bars.popMuted, font.Normal)
			top := row.Min.Y + (h-sz.Y-ss.Y-gtx.Dp(2))/2
			place(gtx.Ops, name, image.Pt(left, top))
			place(gtx.Ops, sub, image.Pt(left, top+sz.Y+gtx.Dp(2)))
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
						if i < len(u.closes) && u.closes[i].target != nil {
							hit := &u.closes[i]
							if at.In(hit.rect) && e.Buttons.Contain(pointer.ButtonPrimary) {
								u.pending = hit
								win.wantFocus = true
								break
							}
							if at.X >= hit.rect.Min.X {
								break
							}
							r.Max.X = hit.rect.Min.X
						}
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
