package ui

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/pointer"

	ctl "github.com/beefysalad/kaze-terminal/internal/control"
	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

// The longest title admission lets through (a 32 character template and a 160
// rune folder name) never pushes Allow and Deny out of a short window.
func TestLongConsentTitleKeepsItsButtons(t *testing.T) {
	var p problems
	template := strings.Repeat("w", 32)
	for _, mode := range underRace(sideModes, sideModes[:1]) {
		win, _, _, a, _, _, _ := memberWindow(t)
		win.opt.Config.SidebarMode, win.opt.Config.Motion = mode, "off"
		win.orchestratorEnabled = true
		win.opt.Config.Orchestrator.Confirm = "always"
		win.cfgPath = filepath.Join(t.TempDir(), "config.toml")
		os.MkdirAll(win.templateFolder(), 0o700)
		if err := os.WriteFile(filepath.Join(win.templateFolder(), template+".md"), []byte("---\nagent: claude\n---\nReview.\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		ks := dockAgents(t, win, a.ID, 1, "look around the code")
		win.mgr.SetActive(a.ID)
		var r input.Router
		for _, w := range []int{480, 800} {
			for _, panel := range []bool{false, true} {
				for _, hit := range []bannerKind{bannerRun, bannerShell} {
					where := fmt.Sprintf("%s %dx320 panel %v", mode, w, panel)
					win.consent.pending = nil
					if panel {
						win.openDock(a.ID, ks[0])
					} else {
						win.closeDock(a.ID)
					}
					req := &controlWorkerRequest{ctx: context.Background(), done: make(chan ctl.Reply, 1), req: ctl.Request{
						Op: "spawn", From: fmt.Sprintf("t%d", a.ID), Agent: template, Task: strings.Repeat("review everything ", 40),
						CWD: filepath.Join(t.TempDir(), strings.Repeat("WWWW ", 32))}}
					if !win.holdWorkerConsent(req) || win.consent.pending[a.ID] == nil {
						t.Fatalf("the request was not held: %+v", <-req.done)
					}
					c := win.consent.pending[a.ID]
					if c.deadline = time.Now().Add(time.Hour); !strings.Contains(c.title, template) || len(c.title) < 220 {
						t.Fatalf("not the longest title: %q", c.title)
					}
					win.alerts.toasts = nil
					sizedFrame(t, win, &r, w, 320)
					sizedFrame(t, win, &r, w, 320)
					// An open find bar still has its room under the banner.
					win.openFind()
					sizedFrame(t, win, &r, w, 320)
					sizedFrame(t, win, &r, w, 320)
					if bar := win.find.hits.bar; bar.Empty() || !bar.In(image.Rect(0, 0, w, 320-statusDp)) || bar.Overlaps(win.consent.hits[0].rect) {
						p.add("find bar under a long title", "%s: %v, banner %v", where, bar, win.consent.hits[0].rect)
					}
					if hit == bannerRun {
						win.closeFind(false) // Deny is pressed with the bar still open
						sizedFrame(t, win, &r, w, 320)
						sizedFrame(t, win, &r, w, 320)
					}
					var button image.Rectangle
					buttons := 0
					for _, h := range win.consent.hits {
						if h.kind == bannerBody {
							continue
						}
						buttons++
						p.within("button", where, h.rect, image.Rect(0, 0, w, 320-statusDp))
						if h.kind == hit {
							button = h.rect
						}
					}
					if buttons != 2 {
						t.Fatalf("%s: %d buttons", where, buttons)
					}
					on := win.orchestratorEnabled
					win.orchestratorEnabled = false // Allow then answers without starting anything
					r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(centre(button))},
						pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(centre(button))})
					sizedFrame(t, win, &r, w, 320)
					win.orchestratorEnabled = on
					select {
					case reply := <-req.done:
						if denied := reply.Error != nil && reply.Error.Code == "consent_denied"; denied != (hit == bannerShell) {
							p.add("the other button answered", "%s: %+v", where, reply)
						}
					default:
						p.add("press not answered", "%s: %v", where, button)
					}
					win.closeFind(false)
				}
			}
		}
	}
	p.report(t)
}

// The launch banner's text is one elided line each, so no command or error is
// long enough to push its buttons out.
func TestLongLaunchBannerKeepsItsButtons(t *testing.T) {
	var p problems
	long := strings.Repeat("a very long command line\n", 400)
	win, _, r, _, _, m1, _ := memberWindow(t)
	win.opt.Config.Motion = "off"
	win.mgr.SetActive(m1.ID)
	for _, state := range []workspaces.TabState{workspaces.Waiting, workspaces.NeedsConfirmation, workspaces.Failed} {
		win.runs[1].members[0].run = workspaces.TabRun{State: state, Line: long, Err: long}
		for _, size := range []image.Point{{480, 320}, {560, 320}, {800, 320}} {
			sizedFrame(t, win, r, size.X, size.Y)
			sizedFrame(t, win, r, size.X, size.Y)
			if len(win.wsr.hits) < 2 {
				t.Fatalf("%v %v: no buttons", state, size)
			}
			for _, h := range win.wsr.hits {
				p.within(fmt.Sprint(state), fmt.Sprint(size), h.rect, image.Rect(0, 0, size.X, size.Y-statusDp))
			}
		}
	}
	p.report(t)
}
