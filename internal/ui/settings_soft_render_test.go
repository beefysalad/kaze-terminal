package ui

import (
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/key"

	"github.com/beefysalad/kaze-terminal/internal/update"
	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

// Opt-in headless GPU renders of every Settings page and state. No native
// window and no injected input.
func TestSettingsSoftRenders(t *testing.T) {
	dir := os.Getenv("KAZE_SETTINGS_SHOT_DIR")
	if dir == "" {
		t.Skip("set KAZE_SETTINGS_SHOT_DIR for headless visual evidence")
	}
	if e := os.MkdirAll(dir, 0o700); e != nil {
		t.Fatal(e)
	}
	section := func(title string) int {
		i := slices.IndexFunc(defaultSections(), func(s settingsSection) bool { return s.title == title })
		if i < 0 {
			t.Fatalf("no section %q", title)
		}
		return i
	}
	src := newWSPage(t).win
	doc := src.wsp.doc
	saved, err := os.ReadFile(workspaces.Path(src.cfgPath))
	if err != nil {
		t.Fatal(err)
	}
	type scene struct {
		name, section string
		size          image.Point
		setup         func(*window)
		after         func(*window) // once the page has been laid out
	}
	wide := image.Pt(1200, 800)
	scroll := func(n int) func(*window) { return func(w *window) { w.set.scroll = n } }
	ws := func(win *window) {
		p := workspaces.Path(win.cfgPath)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, saved, 0o600); err != nil {
			t.Fatal(err)
		}
		win.loadWorkspaces()
	}
	acts := func(ids ...string) func(*window) {
		return func(win *window) {
			for _, id := range ids {
				win.activate(id, 0)
			}
		}
	}
	agents := func(win *window) {
		root := filepath.Dir(win.cfgPath)
		win.home = root
		win.claudePath = filepath.Join(root, ".claude", "settings.json")
		win.codexDir = filepath.Join(root, ".codex")
		for _, p := range []string{win.claudePath, filepath.Join(win.codexDir, "hooks.json")} {
			if e := os.MkdirAll(filepath.Dir(p), 0o700); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(p, []byte("{}"), 0o600); e != nil {
				t.Fatal(e)
			}
		}
		win.loadAgents()
	}
	release := func(win *window) {
		win.upd.newer = true
		win.upd.rel.Version, win.upd.rel.Page = "0.50.0", "page"
		win.upd.goos, win.upd.goarch = "darwin", "arm64"
		win.upd.rel.Assets = map[string]string{update.AssetName("darwin", "arm64"): "x", update.SumsName: "x"}
		win.upd.targetErr = nil
		win.upd.target.Path = "/Applications/Kaze.app"
	}
	scenes := []scene{
		{name: "appearance", section: "Appearance"},
		{name: "appearance-mid", section: "Appearance", after: scroll(360)},
		{name: "appearance-end", section: "Appearance", after: scroll(2000)},
		{name: "appearance-focus", section: "Appearance", after: func(w *window) { w.set.focus, w.set.pointerFocus, w.set.scroll = 11, false, 420 }},
		{name: "workspaces", section: "Workspaces", setup: ws},
		{name: "workspaces-open", section: "Workspaces", setup: ws, after: acts("ws.toggle", "ws.menu")},
		{name: "workspaces-many", section: "Workspaces", setup: func(win *window) {
			ws(win)
			one := doc.Workspaces[0]
			for i := range 6 {
				c := one
				c.ID, c.Name = "extra"+strconv.Itoa(i), "Workspace "+strconv.Itoa(i)
				win.wsp.doc.Workspaces = append(slices.Clone(win.wsp.doc.Workspaces), c)
			}
		}},
		{name: "workspaces-empty", section: "Workspaces"},
		{name: "editor", section: "Workspaces", setup: ws, after: acts("ws.edit")},
		{name: "editor-end", section: "Workspaces", setup: ws, after: func(w *window) { w.activate("ws.edit", 0); w.set.scroll = 2000 }},
		{name: "editor-errors", section: "Workspaces", setup: ws, after: func(w *window) {
			w.activate("ws.new", 0)
			w.wsp.draft.name = "bad/name"
		}},
		{name: "delete-dialog", section: "Workspaces", setup: ws, after: acts("ws.delete")},
		{name: "leave-dialog", section: "Workspaces", setup: ws, after: func(w *window) {
			w.activate("ws.edit", 0)
			w.wsp.draft.name = "renamed"
			w.selectSection(0)
		}},
		{name: "agents", section: "Agents", setup: agents},
		{name: "agents-2", section: "Agents", setup: agents, after: scroll(440)},
		{name: "agents-3", section: "Agents", setup: agents, after: scroll(1000)},
		{name: "agents-4", section: "Agents", setup: agents, after: scroll(1600)},
		{name: "agents-end", section: "Agents", setup: agents, after: scroll(9000)},
		{name: "claude-dialog", section: "Agents", setup: agents, after: acts("claude_fix")},
		{name: "codex-dialog", section: "Agents", setup: agents, after: acts("codex_fix")},
		{name: "shortcuts", section: "Shortcuts"},
		{name: "shortcuts-end", section: "Shortcuts", after: scroll(9000)},
		{name: "shortcuts-recording", section: "Shortcuts", after: func(w *window) { w.startRecording("new_tab") }},
		{name: "shortcuts-clash", section: "Shortcuts", after: func(w *window) {
			w.startRecording("new_tab")
			mods := key.ModCtrl | key.ModShift
			if runtime.GOOS == "darwin" {
				mods = key.ModCommand
			}
			w.settingsKey(pageContext(1200, 800), key.Event{Name: "W", Modifiers: mods, State: key.Press})
		}},
		{name: "shortcuts-none", section: "Shortcuts", after: func(w *window) { w.set.cmdFilter = "zzz"; w.editField("cmd_filter") }},
		{name: "shortcuts-reset", section: "Shortcuts", after: acts("key_reset_all")},
		{name: "updates", section: "Updates"},
		{name: "updates-off", section: "Updates", setup: func(w *window) { w.opt.Config.CheckUpdates = false }},
		{name: "updates-checking", section: "Updates", setup: func(w *window) { w.opt.Config.CheckUpdates = true }, after: func(w *window) { w.upd.checking = true }},
		{name: "updates-error", section: "Updates", setup: func(w *window) { w.opt.Config.CheckUpdates, w.upd.err = true, "no network" }},
		{name: "updates-available", section: "Updates", setup: func(w *window) { w.opt.Config.CheckUpdates = true; release(w) }},
		{name: "updates-confirm", section: "Updates", setup: func(w *window) { w.opt.Config.CheckUpdates = true; release(w); w.upd.confirm = true }},
		{name: "updates-downloading", section: "Updates", setup: func(w *window) { w.opt.Config.CheckUpdates = true; w.upd.busy, w.upd.pct = "Downloading 40%", 40 }},
		{name: "updates-manual", section: "Updates", setup: func(w *window) {
			w.opt.Config.CheckUpdates = true
			release(w)
			w.upd.targetErr = errors.New("the app folder is read only")
		}},
		{name: "about", section: "About"},
		{name: "about-end", section: "About", after: scroll(2000)},
	}
	for _, size := range []image.Point{image.Pt(560, 640), image.Pt(1200, 560)} {
		kind := "narrow"
		if size.X > 900 {
			kind = "short"
		}
		for _, sc := range []scene{
			{name: "appearance", section: "Appearance"}, {name: "appearance-mid", section: "Appearance", after: scroll(520)},
			{name: "workspaces", section: "Workspaces", setup: ws}, {name: "editor", section: "Workspaces", setup: ws, after: acts("ws.edit")},
			{name: "agents", section: "Agents", setup: agents}, {name: "shortcuts", section: "Shortcuts"},
			{name: "updates", section: "Updates", setup: func(w *window) { w.opt.Config.CheckUpdates = true; release(w); w.upd.confirm = true }},
			{name: "about", section: "About"},
		} {
			sc.name, sc.size = kind+"-"+sc.name, size
			scenes = append(scenes, sc)
		}
	}
	for _, k := range []string{"midnight", "washi"} {
		for _, sc := range scenes {
			size := sc.size
			if size == (image.Point{}) {
				size = wide
			}
			win := sheetWindow(t, k)
			win.opt.Config.CheckUpdates = true
			win.selectSection(section(sc.section))
			if sc.setup != nil {
				sc.setup(win) // after the section's show, which reads files
			}
			var r input.Router
			sizedFrame(t, win, &r, size.X, size.Y)
			if sc.after != nil {
				sc.after(win)
			}
			sizedFrame(t, win, &r, size.X, size.Y)
			img := softSettingsShot(t, win, size.X, size.Y)
			f, err := os.Create(filepath.Join(dir, k+"-"+sc.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, img)
			if c := f.Close(); err == nil {
				err = c
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}
