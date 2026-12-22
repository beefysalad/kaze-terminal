package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

// Settings keeps its menu, rows, close button and dialogs in a short window.
func TestShortWindowSettings(t *testing.T) {
	var p problems
	win := sheetWindow(t, "midnight")
	section := func(title string) int {
		for i, s := range win.sections() {
			if s.title == title {
				return i
			}
		}
		t.Fatalf("no section %q", title)
		return 0
	}
	long := []string{"one line of the change", "another line of the change", "a third line of the change", "a fourth"}
	states := []struct {
		name string
		open func()
	}{}
	add := func(name string, open func()) {
		states = append(states, struct {
			name string
			open func()
		}{name, open})
	}
	saveWorkspaces(t, win, "ws_a", "ws_b", "ws_c")
	workspacesPage := func() {
		win.wsp.draft, win.wsp.dialog = nil, 0
		win.selectSection(section("Workspaces"))
	}
	for i, sec := range win.sections() {
		if !sec.later {
			add(sec.title, func() { win.selectSection(i) })
		}
	}
	add("workspace list", workspacesPage)
	add("workspace editor", func() { workspacesPage(); win.activate("ws.edit", 0) })
	add("delete dialog", func() { workspacesPage(); win.activate("ws.delete", 0) })
	add("shortcuts dialog", func() { win.selectSection(section("Shortcuts")); win.set.keysConfirm = true })
	add("fix dialog", func() {
		win.selectSection(section("Agents"))
		win.claude.dialog = &claudeDialog{title: "Fix the Claude Code setup", summary: long, diff: append(long, long...)}
	})

	var r input.Router
	for _, st := range states {
		win.set.keysConfirm, win.claude.dialog, win.wsp.draft, win.wsp.dialog = false, nil, nil, 0
		st.open()
		switch { // each state is the one it names
		case st.name == "workspace editor" && win.wsp.draft == nil,
			strings.HasSuffix(st.name, "dialog") && !win.dialogShown():
			t.Fatalf("%s did not open", st.name)
		}
		for _, hgt := range shortHeights {
			for _, w := range shortWidths {
				all := image.Rect(0, 0, w, hgt)
				at := fmt.Sprintf("%s %v", st.name, all.Max)
				win.set.scroll, win.set.focus = 0, -1
				draw := func() { sizedFrame(t, win, &r, w, hgt) }
				draw()
				draw()
				s := &win.set
				if win.dialogShown() {
					var buttons []namedRect
					for _, c := range s.controls {
						p.within("dialog: button", at, c.rect, all)
						buttons = append(buttons, namedRect{c.id, c.rect})
					}
					if len(buttons) != 2 || buttons[0].r.Overlaps(buttons[1].r) {
						p.add("dialog: buttons", "%s: %v", at, buttons)
					}
					continue
				}
				p.within(st.name+": close", at, s.closeBtn, all)
				if s.pane.Dy() < 40 {
					p.add(st.name+": no pane", "%s: %v", at, s.pane)
				}
				for i, c := range s.controls {
					// Where it is unscrolled, against how far the pane scrolls.
					q := c.rect.Add(image.Pt(0, s.scroll))
					if q.Min.X < s.pane.Min.X || q.Max.X > s.pane.Max.X || q.Min.Y < s.pane.Min.Y || q.Max.Y-s.scrollMax > s.pane.Max.Y || q.Dy() > s.pane.Dy() {
						p.add(st.name+": a control is out of reach", "%s: %s %v, pane %v scrolls %d", at, c.id, q, s.pane, s.scrollMax)
					}
					for _, d := range s.controls[i+1:] {
						// A card's own toggle covers the card, under its buttons.
						nested := c.id == "ws.toggle" && d.rect.In(c.rect) || d.id == "ws.toggle" && c.rect.In(d.rect)
						if c.rect.Overlaps(d.rect) && !nested {
							p.add(st.name+": controls overlap", "%s: %s %v and %s %v", at, c.id, c.rect, d.id, d.rect)
						}
					}
				}
				if st.name != states[0].name {
					continue // the menu is the same on every page
				}
				// Every menu entry shows whole at some scroll of the menu.
				seen := map[int]bool{}
				var menu image.Point
				if len(s.nav) > 0 {
					menu = image.Pt(s.nav[0].rect.Min.X+4, hgt/2)
				}
				scrollMenu := func(dy int) {
					r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(float32(menu.X), float32(menu.Y)), Scroll: f32.Pt(0, float32(dy))})
					draw()
					draw()
				}
				entries := 0
				for _, sec := range win.sections() {
					if !sec.later {
						entries++
					}
				}
				for step := 0; step < 30 && len(seen) < entries; step++ {
					for _, n := range s.nav {
						if n.rect.Dy() == 38 && n.rect.In(all) {
							seen[n.section] = true
						}
					}
					if len(seen) < entries {
						scrollMenu(24)
					}
				}
				if len(seen) != entries {
					p.add("menu: an entry never shows", "%s: %d of %d", at, len(seen), entries)
				}
				scrollMenu(-1 << 14)
			}
		}
	}
	p.report(t)
}

// The keys bring a cut-off menu entry into view, and a click there opens it.
func TestShortSettingsMenuFollowsTheKeys(t *testing.T) {
	win := sheetWindow(t, "midnight")
	var r input.Router
	draw := func() {
		sizedFrame(t, win, &r, 480, 320)
		sizedFrame(t, win, &r, 480, 320)
	}
	draw()
	n := len(win.set.nav)
	for _, i := range []int{n - 1, 0} {
		for win.set.navIndex != i || !win.set.navFocus {
			win.moveFocus(1)
		}
		draw()
		got := win.set.nav[i]
		if got.rect.Dy() != 38 || !got.rect.In(image.Rect(0, 0, 480, 320)) {
			t.Fatalf("entry %d is not in view: %v", i, got.rect)
		}
		win.settingsPointer(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(got.rect.Min.X+4), float32(got.rect.Min.Y+4))})
		if win.set.section != got.section {
			t.Fatalf("a click on entry %d did not open it", i)
		}
		draw()
	}
}

// saveWorkspaces writes a workspaces file with one two-tab workspace per id.
func saveWorkspaces(t *testing.T, win *window, ids ...string) {
	t.Helper()
	var doc workspaces.Document
	dir := t.TempDir()
	for _, id := range ids {
		doc.Workspaces = append(doc.Workspaces, workspaces.Workspace{ID: id, Name: id, Tabs: []workspaces.Tab{
			{ID: "t_1" + id, Title: "api", Folder: dir, Commands: []string{"go run ."}, Color: "cyan"},
			{ID: "t_2" + id, Title: "web", Folder: dir, Color: "green"},
		}})
	}
	if _, err := workspaces.Save(workspaces.Path(win.cfgPath), doc, workspaces.Revision{}); err != nil {
		t.Fatal(err)
	}
}
