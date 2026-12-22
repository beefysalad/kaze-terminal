package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"gioui.org/io/input"
)

// Opt-in headless renders of Settings' motion, dialogs, editor and pinned close
// button. No native window and no injected input.
func TestSettingsMotionRenders(t *testing.T) {
	dir := os.Getenv("KAZE_SETTINGS_RENDER_DIR")
	if dir == "" {
		t.Skip("set KAZE_SETTINGS_RENDER_DIR for headless visual evidence")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	save := func(name string, img *image.RGBA) {
		f, err := os.Create(filepath.Join(dir, name+".png"))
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
	for _, key := range []string{"midnight", "washi"} {
		m := motionWindow(t, key)
		openIn(t, m.win, osPath("/code/kaze"))
		m.size = image.Pt(1200, 800)
		m.win.cfgPath = filepath.Join(t.TempDir(), "config.toml")
		m.settle(t)
		shot := func(name string) { save(key+"-"+name, m.shot(t)) }
		// stages renders a transition as it starts, part way and over.
		stages := func(name string, mid time.Duration) {
			m.frame(t, sms)
			shot(name + "-1-start")
			m.frame(t, mid)
			shot(name + "-2-middle")
			m.settle(t)
			shot(name + "-3-end")
		}
		m.win.openSettings()
		stages("fade-in", 35*sms)
		m.win.set.scroll = 4000
		m.settle(t)
		shot("motion-row")
		m.win.selectSection(2)
		stages("glide-menu", 45*sms)
		m.win.selectSection(0)
		m.settle(t)
		m.win.set.scroll = 4000
		m.settle(t)
		m.win.activate("sidemode", 2)
		stages("glide-segmented", 45*sms)
		m.win.activate("motion", 0)
		m.win.activate("animate", flipped(m.win.opt.Config.AnimateStatus))
		stages("glide-switch", 40*sms)
		m.win.set.scroll = 190
		m.settle(t)
		m.win.activate("cursor", 2)
		stages("glide-cursor", 45*sms)
		m.win.closeSettings()
		stages("fade-out", 30*sms)

		for _, size := range []image.Point{{X: 1200, Y: 800}, {X: 560, Y: 640}, {X: 1200, Y: 560}} {
			kind := map[image.Point]string{{X: 1200, Y: 800}: "wide", {X: 560, Y: 640}: "narrow", {X: 1200, Y: 560}: "short"}[size]
			at := func(win *window, name string, scroll int) {
				r := &input.Router{}
				win.set.scroll = 0
				sizedFrame(t, win, r, size.X, size.Y)
				win.set.scroll = scroll
				save(key+"-"+kind+"-"+name, frameShot(t, win, size, 1))
			}
			win := wsSheet(t, key)
			win.activate("ws.delete", 0)
			at(win, "delete-dialog", 0)
			win = wsSheet(t, key)
			editMagenta(win)
			for _, s := range []int{0, 20, 60, 300, 4000} {
				at(win, "editor-"+strconv.Itoa(s), s)
			}
			win.wsp.draft.name = "renamed"
			win.selectSection(0)
			at(win, "leave-dialog", 0)
			win = sheetWindow(t, key)
			for _, s := range []int{0, 12, 200, 4000} {
				at(win, "close-"+strconv.Itoa(s), s)
			}
		}
		win := wsSheet(t, key)
		for _, scale := range []float32{1.25} {
			frameShot(t, win, image.Pt(1600, 1200), scale)
			save(key+"-dots-125", frameShot(t, win, image.Pt(1600, 1200), scale))
		}
	}
}

// flipped is the arg a switch showing on would send.
func flipped(on bool) int {
	if on {
		return 0
	}
	return 1
}
