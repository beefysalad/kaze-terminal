package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Opt-in headless GPU renders of the sidebar and rail in whole window frames.
// No native window and no injected input.
func TestSidebarSoftRenders(t *testing.T) {
	dir := os.Getenv("KAZE_SIDEBAR_RENDER_DIR")
	if dir == "" {
		t.Skip("set KAZE_SIDEBAR_RENDER_DIR for headless visual evidence")
	}
	if e := os.MkdirAll(dir, 0o700); e != nil {
		t.Fatal(e)
	}
	docs := t.TempDir()
	for _, key := range []string{"midnight", "washi"} {
		th, ok := theme.ByKey(key)
		if !ok {
			t.Fatalf("no theme %q", key)
		}
		for _, sc := range []string{"full", "rail", "right", "right-rail", "hover", "rail-hover", "docs", "runs", "filter",
			"filter-none", "rename", "scrolled", "short", "rail-short", "folded", "idle", "idle-all", "idle-folded"} {
			win, _ := sideWindow(t, true)
			win.opt.Config.Theme = key
			win.applyTheme(th)
			switch sc {
			case "right":
				win.opt.Config.SidebarSide = "right"
			case "rail", "rail-hover", "rail-short":
				win.opt.Config.SidebarMode = "rail"
			case "right-rail":
				win.opt.Config.SidebarMode, win.opt.Config.SidebarSide = "rail", "right"
			}
			open := func(dir, agent string, a agentState) *tabs.Tab {
				tab := openIn(t, win, dir)
				if agent != "" {
					a.agent, a.shellAt = agent, shellSeq(tab)
					if win.agents == nil {
						win.agents = map[tabs.TabID]agentState{}
					}
					win.agents[tab.ID] = a
				}
				return tab
			}
			lead := open(osPath("/code/todo-api/token-expiry"), "claude", agentState{running: true, arg: "token-expiry", since: time.Unix(640, 0)})
			worker := func(name, agent string, a agentState) *tabs.Tab {
				w := open("", agent, a)
				w.Role, w.Parent = "worker", lead.ID
				if win.names == nil {
					win.names = map[tabs.TabID]string{}
				}
				win.names[w.ID] = name
				return w
			}
			rev := worker("reviewer", "codex", agentState{running: true, since: time.Unix(760, 0)})
			tests := worker("tests", "claude", agentState{})
			dw := worker("docs", "codex", agentState{since: time.Unix(940, 0)})
			web := open(osPath("/code/web-app/dark-mode"), "claude", agentState{})
			open(osPath("/code/web-app/x"), "", agentState{})
			notes := open(osPath("/code/notes-cli/search-index"), "claude", agentState{})
			win.alerts.marks = map[tabs.TabID]mark{dw.ID: markNeeds, tests.ID: markDone, web.ID: markDone, notes.ID: markDone}
			_ = rev
			switch sc {
			case "full", "rail", "rail-hover":
			case "docs":
				for i := range 2 {
					startAgent(win, lead.ID, "s", string(rune('a'+i)))
				}
				stepAgent(win, web.ID, "w")
				win.openDoc(lead.ID, writeDoc(t, docs, "plan.md", "# plan"))
				win.openDoc(web.ID, writeDoc(t, docs, "notes.md", "# notes"))
				win.openDoc(win.mgr.Tabs()[5].ID, writeDoc(t, docs, "README.md", "# r"))
			case "folded":
				for i := range 5 {
					startAgent(win, lead.ID, "s", string(rune('a'+i)))
				}
				openMember(t, win, "api")
				win.side.st.runFolded = map[uint64]bool{1: true}
			case "runs":
				openMember(t, win, "api")
				openMember(t, win, "web")
				openMember(t, win, "worker-queue")
			case "scrolled":
				for i := range 14 {
					open(osPath(fmt.Sprintf("/code/repo-%02d/x", i)), "claude", agentState{})
				}
			case "idle", "idle-all", "idle-folded":
				for i, x := range []struct{ dir, agent string }{{"todo-api/fix-login-redirect", "claude"}, {"notes-cli/index", "claude"}, {"web-app/button-styles", "codex"},
					{"todo-api/rate-limits", "claude"}, {"web-app/image-upload-with-a-long-name", "claude"}, {"notes-cli/release-notes", "codex"}} {
					_, task, _ := strings.Cut(x.dir, "/")
					tab := open(osPath("/code/"+x.dir), x.agent, agentState{arg: strings.ReplaceAll(task, "-", " "), idled: time.Unix(1000-int64(240*(i*i*3+1)), 0)})
					if i == 0 {
						win.alerts.marks[tab.ID] = markDone
					}
				}
				delete(win.alerts.marks, web.ID)
				delete(win.alerts.marks, notes.ID)
				delete(win.alerts.marks, dw.ID)
				win.side.st.idleAll, win.side.st.idleFolded = sc == "idle-all", sc == "idle-folded"
			case "short", "rail-short":
				openMember(t, win, "api")
				openMember(t, win, "web")
			}
			win.mgr.SetActive(lead.ID)
			size := image.Pt(1100, 800)
			if sc == "short" || sc == "rail-short" {
				size.Y = 420
			}
			var r input.Router
			frame := func() { sizedFrame(t, win, &r, size.X, size.Y) }
			frame()
			frame()
			switch sc {
			case "hover":
				sideMove(win, &r, pointer.Move, centre(spaceRect(t, win, "key-web-app").rect))
				frame()
				sideShot(t, win, &r, size, filepath.Join(dir, key+"-hover-space.png"))
				sideMove(win, &r, pointer.Move, centre(rowHit(t, win, notes.ID).rect))
			case "rail-hover", "right-rail":
				sideMove(win, &r, pointer.Move, centre(rowHit(t, win, dw.ID).rect))
			case "filter", "filter-none":
				win.side.filtering = true
				text := "docs"
				if sc == "filter-none" {
					text = "zzz"
				}
				win.side.ed.SetText(text)
			case "rename":
				win.startRename(lead.ID)
			case "scrolled":
				win.side.st.scroll = 260
			case "docs":
				win.showDoc(win.docs.list[0].id)
				frame()
				sideMove(win, &r, pointer.Move, centre(win.side.hits.docs[1].rect))
			case "runs":
				frame()
				sideMove(win, &r, pointer.Move, centre(win.side.hits.members[1].rect))
			}
			frame()
			frame()
			sideShot(t, win, &r, size, filepath.Join(dir, key+"-"+sc+".png"))
		}
	}
}

func sideShot(t *testing.T, win *window, r *input.Router, size image.Point, path string) {
	t.Helper()
	gtx := pageContext(size.X, size.Y)
	gtx.Source = r.Source()
	gtx.Now = time.Unix(1000, 0)
	if err := win.frame(gtx); err != nil {
		t.Fatal(err)
	}
	r.Frame(gtx.Ops)
	writeRender(t, gtx.Ops, size, path)
}
