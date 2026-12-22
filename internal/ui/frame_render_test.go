package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/input"

	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Opt-in headless renders of whole window frames for checking the frame's
// geometry and surfaces by eye. No native window, no injected input.
func TestFrameRenders(t *testing.T) {
	dir := os.Getenv("KAZE_FRAME_RENDER_DIR")
	if dir == "" {
		t.Skip("set KAZE_FRAME_RENDER_DIR for headless visual evidence")
	}
	if e := os.MkdirAll(dir, 0o700); e != nil {
		t.Fatal(e)
	}
	wide, narrow := image.Pt(1384, 820), image.Pt(520, 560)
	for _, key := range []string{"midnight", "washi"} {
		th, _ := theme.ByKey(key)
		for _, c := range []struct {
			name, side, mode, view string
			mac                    bool
			size                   image.Point
		}{
			{"full", "left", "full", "", false, wide},
			{"rail", "left", "rail", "", true, wide},
			{"hidden", "left", "hidden", "", true, wide},
			{"right", "right", "full", "", false, wide},
			{"dock", "left", "full", "dock", false, wide},
			{"board", "left", "full", "board", false, wide},
			{"empty", "left", "full", "empty", false, wide},
			{"palette", "left", "full", "palette", false, wide},
			{"narrow", "left", "full", "", false, narrow},
		} {
			win, st := sideWindow(t, !c.mac)
			win.opt.Config.Theme, win.opt.Config.SidebarSide, win.opt.Config.SidebarMode = key, c.side, c.mode
			win.applyTheme(th)
			a := openIn(t, win, osPath("/code/todo-api/token-expiry"))
			b := openIn(t, win, osPath("/code/todo-api/reviewer"))
			openIn(t, win, osPath("/code/web-app/dark-mode"))
			win.agents = map[tabs.TabID]agentState{
				a.ID: {agent: "claude", running: true, shellAt: shellSeq(a)},
				b.ID: {agent: "codex", shellAt: shellSeq(b)},
			}
			win.alerts.marks = map[tabs.TabID]mark{b.ID: markNeeds}
			win.mgr.SetActive(a.ID)
			var r input.Router
			sizedFrame(t, win, &r, c.size.X, c.size.Y)
			var out strings.Builder
			out.WriteString("\x1b[31;1mClaude Code\x1b[0m   todo-api\r\nToken expiry and refresh handling\r\n\r\n")
			for range 50 {
				out.WriteString("$ kaze wait --children all --timeout 5\r\nt4  \x1b[35mworking\x1b[0m  reviewer\r\n")
			}
			out.WriteString("Tests are green. ")
			emitTo(t, st, 0, a, out.String(), func() bool { return strings.Contains(screenText(a), "green") })
			switch c.view {
			case "dock":
				win.openDock(a.ID, startAgent(win, a.ID, "s", "a"))
			case "board":
				startAgent(win, a.ID, "s", "a")
				win.openBoard(0)
			case "empty":
				for _, t := range win.mgr.Tabs() {
					win.closeTab(t.ID)
				}
			case "palette":
				win.openPalette()
			}
			sizedFrame(t, win, &r, c.size.X, c.size.Y)
			writePNG := shot(t, win, &r, c.size)
			savePNG(t, writePNG, filepath.Join(dir, key+"-"+c.name+".png"))
		}
	}
}
