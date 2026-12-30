package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/battery"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/resources"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Opt-in headless renders of the title and status bars in their states, for
// checking them against the mockup by eye. No native window or input.
func TestBarRenders(t *testing.T) {
	dir := os.Getenv("KAZE_BAR_RENDER_DIR")
	if dir == "" {
		t.Skip("set KAZE_BAR_RENDER_DIR for headless captures of the bars")
	}
	if e := os.MkdirAll(dir, 0o700); e != nil {
		t.Fatal(e)
	}
	wide := image.Pt(1440, 560)
	for _, key := range []string{"midnight", "washi"} {
		th, _ := theme.ByKey(key)
		for _, c := range []struct {
			name, side, mode, state, pop string
			mac, busy                    bool
			size                         image.Point
		}{
			{"full", "left", "full", "running", "", false, false, wide},
			{"mac-full", "left", "full", "running", "", true, false, wide},
			{"mac-rail", "left", "rail", "running", "", true, false, wide},
			{"mac-hidden", "left", "hidden", "needs", "", true, false, wide},
			{"right", "right", "full", "done", "", false, false, wide},
			{"right-rail", "right", "rail", "needs", "", false, false, wide},
			{"busy", "left", "full", "needs", "", false, true, wide},
			{"busy-1100", "left", "full", "done", "", false, true, image.Pt(1100, 420)},
			{"pop-usage", "left", "full", "running", "usage", false, false, wide},
			{"codex-usage", "left", "rail", "running", "codex", true, false, image.Pt(1100, 420)},
			{"codex-remaining", "left", "rail", "running", "remaining", true, false, image.Pt(1100, 420)},
			{"codex-other", "left", "rail", "running", "other", true, false, image.Pt(1100, 420)},
			{"pop-resource", "left", "full", "running", "resource", false, false, wide},
			{"pop-workers", "left", "full", "running", "workers", false, false, wide},
			{"hover-servers", "left", "full", "running", "hover", false, false, wide},
			{"narrow-900", "left", "rail", "running", "", true, false, image.Pt(900, 420)},
			{"narrow-700", "left", "full", "running", "", false, false, image.Pt(700, 420)},
			{"narrow-520", "left", "rail", "running", "", true, false, image.Pt(520, 420)},
			{"narrow-520-win", "left", "full", "needs", "", false, false, image.Pt(520, 420)},
			{"narrow-520-usage", "left", "full", "running", "usage", false, false, image.Pt(520, 520)},
		} {
			win, st := sideWindow(t, !c.mac)
			win.opt.Config.Theme, win.opt.Config.SidebarSide, win.opt.Config.SidebarMode = key, c.side, c.mode
			win.opt.Config.ShowUsage = true
			win.applyTheme(th)
			a := openIn(t, win, osPath("/code/todo-api/token-expiry"))
			b := openIn(t, win, osPath("/code/todo-api/reviewer"))
			w := openIn(t, win, osPath("/code/todo-api/tests"))
			w.Role, w.Parent = "worker", a.ID
			win.workers = map[tabs.TabID]*worker{w.ID: {parent: a.ID, agent: "codex", firstMessage: "delivered"}}
			win.mgr.SetActive(a.ID)
			if c.mac {
				win.lights = newBridge(&fakeLights{}, func(f func()) { f() })
				win.lights.viewEvent(1)
				win.lights.publish(win.lights.generation(), 72)
			}
			var r input.Router
			sizedFrame(t, win, &r, c.size.X, c.size.Y)
			emitTo(t, st, 0, a, "\x1b]7;file:///code/todo-api\x07Tests are green. Review is running.\r\n", func() bool { return strings.Contains(screenText(a), "green") })

			win.agents = map[tabs.TabID]agentState{a.ID: {agent: "claude", command: "/ship", running: c.state == "running", shellAt: shellSeq(a)}}
			switch c.state {
			case "needs":
				win.alerts.marks = map[tabs.TabID]mark{a.ID: markNeeds}
			case "done":
				win.alerts.marks = map[tabs.TabID]mark{a.ID: markDone}
			}
			win.names = map[tabs.TabID]string{a.ID: "token-expiry", b.ID: "reviewer", w.ID: "tests"}
			a.Session.Lock()
			cwd, seq := a.Session.Applier().Cwd(), a.Session.Applier().CwdSeq()
			a.Session.Unlock()
			win.locs[a.ID] = locEntry{cwd: cwd, seq: seq, branch: "feature/token-expiry", repo: "/code/todo-api/.git", repoName: "todo-api"}
			win.models = map[tabs.TabID]modelEntry{a.ID: {name: "Opus 5.6", cwdSeq: cwdSeq(a)}}
			win.acct = notify.Usage{FiveHour: &notify.Window{Pct: 23, Resets: time.Now().Add(2 * time.Hour).Unix()}, Week: &notify.Window{Pct: 84}}
			if c.pop == "codex" || c.pop == "other" || c.pop == "remaining" {
				win.opt.Config.Motion = "off"
				win.agents[a.ID] = agentState{agent: "codex", running: true, shellAt: shellSeq(a), session: "demo"}
				pct := 32.0
				win.agentUsage.plan.Usage = notify.Usage{FiveHour: &notify.Window{Pct: 16, Resets: time.Now().Add(2 * time.Hour).Unix()}, Week: &notify.Window{Pct: 8, Resets: time.Now().Add(96 * time.Hour).Unix()}}
				if c.pop == "remaining" {
					win.opt.Config.UsageDisplay = "remaining"
					win.agentUsage.plan.FiveHour.Pct = 40
					win.agentUsage.plan.Week.Pct = 6
					pct = 45
				}
				win.agentUsage.reads = map[tabs.TabID]*codexRead{a.ID: {session: "demo", ctx: &pct}}
			}
			snap := resources.Snapshot{At: time.Now(), Cores: 8, Interval: 2 * time.Second, Total: resources.Value{CPU: 3, CPUValid: true, Bytes: 300 << 20, RAMValid: true},
				Rows: []resources.Row{{ID: int(a.ID), Name: "token-expiry", Value: resources.Value{CPU: 2.4, CPUValid: true, Bytes: 200 << 20, RAMValid: true}},
					{ID: int(b.ID), Name: "reviewer", Value: resources.Value{CPU: 0.6, CPUValid: true, Bytes: 100 << 20, RAMValid: true}}}}
			win.resources = newResourceWork(func(time.Time, []resources.Root, bool) resources.Snapshot { return snap }, func() {})
			win.resources.snapshot = snap
			win.battery = newBatteryWork(&fakeBattery{st: battery.Status{Present: true, Percent: 41}, watchOK: true}, func() {})
			if c.busy {
				win.upd.newer, win.upd.rel.Version, win.opt.Config.CheckUpdates = true, "0.50", true
				startAgent(win, a.ID, "s", "a")
			}
			sizedFrame(t, win, &r, c.size.X, c.size.Y)
			// Looking at a tab clears its mark: unfocus and set it again for the shot.
			win.focused = c.state == "running"
			switch c.state {
			case "needs":
				win.alerts.marks = map[tabs.TabID]mark{a.ID: markNeeds}
			case "done":
				win.alerts.marks = map[tabs.TabID]mark{a.ID: markDone}
			}
			over := func(g statusGroup) {
				rect := win.statusRect(g)
				if rect.Empty() {
					t.Logf("%s: group %d not shown", c.name, g)
					return
				}
				win.statusPointer(pointer.Event{Kind: pointer.Move, Position: f32.Pt(float32(rect.Min.X+rect.Dx()/2), float32(rect.Min.Y+rect.Dy()/2))})
			}
			switch c.pop {
			case "other":
				over(grpOtherUsage)
			case "usage", "codex", "remaining":
				over(grpUsage)
			case "resource":
				over(grpMem)
			case "workers":
				win.statusClick(grpWorkers)
			case "hover":
				over(grpUsage)
				sizedFrame(t, win, &r, c.size.X, c.size.Y)
				win.stat.hover = grpWorkers
			}
			savePNG(t, shot(t, win, &r, c.size), filepath.Join(dir, key+"-"+c.name+".png"))
		}
	}
}
