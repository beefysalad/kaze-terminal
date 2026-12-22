package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/config"
	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

// Opt-in headless GPU renders of the floating surfaces, the board, documents,
// the empty view and the focused pane, in whole window frames. No native
// window and no injected input. Run with KAZE_FLOAT_RENDER_DIR=<dir>.
func TestFloatRenders(t *testing.T) {
	dir := os.Getenv("KAZE_FLOAT_RENDER_DIR")
	if dir == "" {
		t.Skip("set KAZE_FLOAT_RENDER_DIR for headless visual evidence")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	full, narrow := image.Pt(1100, 700), image.Pt(520, 360)
	sizes := map[string]image.Point{"": full, "-narrow": narrow}
	for _, key := range []string{"midnight", "washi"} {
		th := softTheme(t, key)
		for suffix, size := range sizes {
			save := func(win *window, r *input.Router, name string) {
				sizedFrame(t, win, r, size.X, size.Y)
				sizedFrame(t, win, r, size.X, size.Y)
				sideShot(t, win, r, size, filepath.Join(dir, key+"-"+name+suffix+".png"))
			}
			for step := range 6 {
				win, _ := sideWindow(t, true)
				win.applyTheme(th)
				openIn(t, win, osPath("/code/alpha/token-expiry"))
				var r input.Router
				sizedFrame(t, win, &r, size.X, size.Y)
				win.openTour(true)
				win.tourMove(step)
				save(win, &r, fmt.Sprintf("tour-%d", step))
			}
			for _, state := range []workspaces.TabState{workspaces.Waiting, workspaces.NeedsConfirmation, workspaces.Failed} {
				f := newRunFixture(t)
				f.win.opt.Config = config.Default()
				f.win.applyTheme(th)
				f.win.runWorkspace("ws_samurai")
				var r input.Router
				sizedFrame(t, f.win, &r, size.X, size.Y)
				run := &f.theRun().members[0].run
				run.State, run.Err = state, "docker is not running"
				save(f.win, &r, fmt.Sprintf("banner-%d", state))
			}
		}
	}
	for _, key := range []string{"midnight", "washi"} {
		for _, state := range []string{"list", "preview", "report", "done", "empty", "token", "narrow"} {
			x := "running"
			if state == "report" {
				x = "report"
			}
			win, r := softBoard(t, key, x)
			size := boardSize
			switch state {
			case "list":
				win.board.sel = subagents.Key{}
			case "done":
				win.board.filter = boardDone
			case "empty":
				win.board.ed.SetText("zzz")
			case "token":
				win.board.tab = win.mgr.Active().ID
				win.board.searching = true
			case "narrow":
				size = image.Pt(620, 520)
			}
			sizedFrame(t, win, r, size.X, size.Y)
			sizedFrame(t, win, r, size.X, size.Y)
			sideShot(t, win, r, size, filepath.Join(dir, key+"-board-"+state+".png"))
		}
	}
	for _, key := range []string{"midnight", "washi"} {
		for _, state := range []string{"doc", "doc-narrow", "doc-scrolled", "empty", "empty-narrow"} {
			size := image.Pt(1100, 700)
			if strings.HasSuffix(state, "narrow") {
				size = image.Pt(520, 420)
			}
			var (
				win *window
				r   *input.Router
			)
			if strings.HasPrefix(state, "empty") {
				win, _ = sideWindow(t, true)
				win.applyTheme(softTheme(t, key))
				r = new(input.Router)
			} else {
				var d *docView
				win, r, d = softDoc(t, key)
				if state == "doc-scrolled" {
					d.scroll = 140
				}
			}
			sizedFrame(t, win, r, size.X, size.Y)
			sizedFrame(t, win, r, size.X, size.Y)
			sideShot(t, win, r, size, filepath.Join(dir, key+"-"+state+".png"))
		}
	}
	for _, key := range []string{"midnight", "washi", "kiri", "hai"} {
		for _, state := range []string{"focus-member", "focus-main"} {
			win, r, a := softDock(t, key, "running")
			m := openMember(t, win, "api")
			win.mgr.SetActive(a.ID)
			twoFrames(t, win, r)
			win.dockMember(m.ID, false)
			win.dockFocusMember(state == "focus-member")
			sizedFrame(t, win, r, softSize.X, softSize.Y)
			x := win.dock.hits.tabs[len(win.dock.hits.tabs)-1].close
			r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at(centre(x))})
			sizedFrame(t, win, r, softSize.X, softSize.Y)
			sizedFrame(t, win, r, softSize.X, softSize.Y)
			sideShot(t, win, r, softSize, filepath.Join(dir, key+"-"+state+".png"))
		}
	}
}
