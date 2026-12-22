package ui

import (
	"image"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Opt-in headless GPU renders of the tab strip and the docked panel in whole
// window frames at 2x. No native window and no injected input.
// Run with KAZE_STRIP_RENDER_DIR=<dir>.
func TestStripAndDockRenders(t *testing.T) {
	dir := os.Getenv("KAZE_STRIP_RENDER_DIR")
	if dir == "" {
		t.Skip("set KAZE_STRIP_RENDER_DIR for headless visual evidence")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	editLine := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"e1","name":"Edit","input":{"file_path":"internal/auth/token.go","old_string":"func expiry() time.Duration {\n\treturn time.Hour\n}","new_string":"func expiry() time.Duration {\n\treturn 15 * time.Minute // short lived\n}"}}]}}`
	long := "Refresh token rotation and expiry handling across every client"
	for _, key := range []string{"midnight", "washi"} {
		th, _ := theme.ByKey(key)
		for _, sc := range []string{"few", "many", "hover-tab", "hover-close", "hover-plus", "rename", "rename-worker", "long", "narrow",
			"activity", "waiting", "report", "diff", "every", "dock-tabs", "member", "short"} {
			win, _, _, a, _, m1, _ := memberWindow(t)
			win.km, _ = buildKeymap(runtime.GOOS, nil)
			win.binds, _ = resolveBindings(runtime.GOOS, nil)
			win.applyTheme(th)
			var r input.Router
			size := image.Pt(1100, 700)
			switch sc {
			case "narrow":
				size = image.Pt(620, 560)
			case "short":
				size = image.Pt(900, 360)
			}
			now := time.Unix(1000, 0)
			var ops *op.Ops
			frame := func() {
				g := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Constraints: layout.Exact(size.Mul(2)), Source: r.Source(), Now: now}
				if err := win.frame(g); err != nil {
					t.Fatal(err)
				}
				r.Frame(g.Ops)
				ops = g.Ops
			}
			frame()
			move := func(p image.Point) {
				p = p.Add(win.strip.rect.Min)
				r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))})
			}
			lead := openIn(t, win, osPath("/code/alpha/token-expiry"))
			worker := openIn(t, win, osPath("/code/alpha/token-expiry"))
			worker.Role, worker.Parent = "worker", lead.ID
			win.names = map[tabs.TabID]string{lead.ID: "token-expiry", worker.ID: "reviewer", a.ID: "tests"}
			win.mgr.SetActive(lead.ID)
			win.alerts.apply(notify.Msg{Tab: int(worker.ID), Kind: notify.KindNeeds}, lead.ID, true, only(3), t0)
			setAgent(win, lead.ID, agentState{claude: true, running: true, since: now})
			switch sc {
			case "many":
				for range 10 {
					openIn(t, win, osPath("/code/alpha/token-expiry"))
				}
			case "long", "narrow":
				win.names[lead.ID] = long
				win.names[a.ID] = long
			}
			frame()
			switch sc {
			case "many":
				frame()
				win.strip.scroll = 250
				win.strip.layOK = true
				win.strip.layKey.scroll = -1
			case "hover-tab":
				move(centre(win.strip.lay.Tabs[2].Rect))
			case "hover-close":
				move(centre(win.strip.lay.Tabs[1].Close))
			case "hover-plus":
				move(centre(win.strip.lay.Plus))
			case "rename":
				win.startRename(lead.ID)
			case "rename-worker":
				win.startRename(worker.ID)
			case "activity", "waiting", "report", "diff", "every", "dock-tabs", "short":
				state := map[string]string{"waiting": "waiting", "report": "report"}[sc]
				if state == "" {
					state = "running"
				}
				k := dockScene(t, win, int(lead.ID), state)
				if sc == "diff" {
					frame()
					// An edit in the transcript gives the step its diff.
					path := subagents.TranscriptPath(win.subs.Get(k).Transcript, "x")
					f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
					if err != nil {
						t.Fatal(err)
					}
					f.WriteString(editLine + "\n")
					f.Close()
				}
				win.openDock(lead.ID, k)
				if sc == "dock-tabs" {
					for _, id := range []string{"y", "z"} {
						win.onNotify(notify.Msg{Tab: int(lead.ID), Session: "s", Kind: notify.KindTool, Tool: "Agent", AgentType: "Plan", Description: "Dock tabs plan"})
						win.onNotify(notify.Msg{Tab: int(lead.ID), Session: "s", Kind: notify.KindAgentStart, AgentID: id, AgentType: "Plan"})
						win.openDock(lead.ID, subagents.Key{Session: "s", ID: id})
					}
					win.openDockMember(lead.ID, m1.ID)
					win.openDock(lead.ID, k)
				}
				s := win.dockOf(lead.ID)
				s.promptOpen = sc == "report"
				win.actEvery = sc == "every"
				if sc == "diff" {
					frame()
					s.open = map[string]bool{}
					for _, it := range s.readable(win.subs.Get(k)) {
						s.open[it.id] = true
					}
				}
			case "member":
				win.openDockMember(lead.ID, m1.ID)
			}
			for range 3 {
				frame()
			}
			if sc == "dock-tabs" {
				p := centre(win.dock.hits.tabs[1].rect)
				r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))})
				frame()
				frame()
			}
			if _, err := writeShot(t, ops, size.Mul(2), filepath.Join(dir, key+"-"+sc+".png")); err != nil {
				t.Fatal(err)
			}
		}
	}
}
