package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/config"
	"github.com/beefysalad/kaze-terminal/internal/profiles"
	"github.com/beefysalad/kaze-terminal/internal/ptyx"
)

// Each runtime keeps the same event loop, PTYs, listener and native surface
// throughout its life. Switching hides the old surface after the first frame.
type profileRuntime struct {
	handle                  atomic.Uintptr
	match                   uintptr // source window when switching in place, guarded by group.mu
	group                   *profileWindows
	id, path, from          string
	wake, refresh           chan struct{}
	ready, visible, closing bool // guarded by group.mu
	running                 atomic.Int32
	message                 string
}
type profileWindows struct {
	mu         sync.Mutex
	registry   *profiles.Registry
	live       map[string]*profileRuntime
	base       Options
	done       chan error
	unreleased atomic.Bool
}

func (g *profileWindows) reserve(id string) error {
	if g.live == nil {
		g.live = map[string]*profileRuntime{}
	}
	if g.live[id] != nil {
		return errors.New("profile already open")
	}
	g.live[id] = &profileRuntime{id: id, group: g, wake: make(chan struct{}, 1), refresh: make(chan struct{}, 1)}
	return nil
}
func (g *profileWindows) visible(id string) bool { return g.live[id] != nil && g.live[id].visible }
func (rt *profileRuntime) signal() {
	select {
	case rt.wake <- struct{}{}:
	default:
	}
}

// show runs under mu. Returning to an already visible profile only focuses it.
func (g *profileWindows) show(id, from string) bool {
	rt := g.live[id]
	if rt == nil || rt.closing {
		return false
	}
	changed := !rt.visible
	rt.visible = true
	if changed && from != id && g.visible(from) {
		old := g.live[from]
		rt.match = old.handle.Load()
		old.visible = false
		old.signal()
	}
	rt.signal()
	g.refreshPeers(rt)
	return changed
}
func (g *profileWindows) multiple() bool { g.mu.Lock(); defer g.mu.Unlock(); return len(g.live) > 1 }
func (g *profileWindows) activate(id, from string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if rt := g.live[id]; rt != nil && rt.ready {
		g.show(id, from)
	}
}
func (g *profileWindows) open(id, from string, first bool) error {
	if err := g.registry.Check(id); err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if rt := g.live[id]; rt != nil {
		if !rt.ready || rt.closing {
			return errors.New("profile is opening or closing")
		}
		g.show(id, from)
		return nil
	}
	if err := g.reserve(id); err != nil {
		return err
	}
	rt := g.live[id]
	rt.path = g.registry.Path(id)
	rt.from = from
	opt := g.base
	opt.profile = rt
	opt.ShellsClosed = func(ok bool) {
		if !ok {
			g.unreleased.Store(true)
		}
	}
	if !first {
		opt.Workspace = ""
		cfg, warns, err := config.Load(rt.path)
		if err != nil {
			delete(g.live, id)
			return err
		}
		opt.Config, opt.Warnings = cfg, warns
		opt.Shell = cfg.Shell
		if len(opt.Shell) == 0 {
			opt.Shell = ptyx.DefaultShell()
		}
		opt.Shell = ptyx.Resolve(opt.Shell)
	}
	go func() {
		w := new(app.Window)
		w.Option(app.Title("kaze"), app.Size(unit.Dp(1100), unit.Dp(720)), app.MinSize(unit.Dp(480), unit.Dp(320)), app.Decorated(false))
		err := Run(w, opt)
		g.closed(rt, err)
	}()
	return nil
}
func (g *profileWindows) closed(rt *profileRuntime, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.live, rt.id)
	g.refreshPeers(rt)
	if len(g.live) == 0 {
		g.done <- err
		return
	}
	visible := false
	for _, other := range g.live {
		if err != nil {
			other.message = "Profile closed: " + err.Error()
			other.signal()
		}
		if other.visible || !other.ready {
			visible = true
		}
	}
	if !visible {
		for _, other := range g.live {
			other.closing = true
			other.signal()
		}
	}
}

// RunProfiles owns the process lifetime, including any hidden terminals.
func RunProfiles(registry *profiles.Registry, opt Options) error {
	g := &profileWindows{registry: registry, base: opt, done: make(chan error, 1)}
	if err := g.open(registry.Last(), "", true); err != nil {
		return err
	}
	err := <-g.done
	if opt.ShellsClosed != nil {
		opt.ShellsClosed(!g.unreleased.Load())
	}
	return err
}
func (win *window) profileWake() <-chan struct{} {
	if rt := win.opt.profile; rt != nil {
		return rt.wake
	}
	return nil
}
func (win *window) profileReady() {
	rt := win.opt.profile
	if rt == nil {
		return
	}
	var n int32
	for _, a := range win.agents {
		if a.running {
			n++
		}
	}
	rt.running.Store(n)
	if !win.profiles.started {
		win.profiles.started = true
		rt.group.mu.Lock()
		rt.ready = true
		rt.group.show(rt.id, rt.from)
		rt.group.mu.Unlock()
		win.rememberProfile()
	}
}
func (win *window) rememberProfile() {
	if rt := win.opt.profile; rt != nil && win.profiles.started {
		if err := rt.group.registry.Focus(rt.id); err != nil {
			win.note(err.Error())
		}
	}
}
func (win *window) applyProfileVisibility() {
	rt := win.opt.profile
	rt.group.mu.Lock()
	show, closeIt, msg, match := rt.visible, rt.closing, rt.message, rt.match
	rt.match = 0
	rt.message = ""
	rt.group.mu.Unlock()
	if closeIt {
		// The close request synchronously delivers a ClosingEvent on macOS.
		// Let the event pump accept it while the driver waits.
		go win.w.Perform(system.ActionClose)
		return
	}
	if msg != "" {
		win.note(msg)
		win.w.Invalidate()
	}
	if !show {
		win.setFocused(false)
		win.updatePresence()
	}
	win.profiles.hidden = !show
	win.presentProfile(show, match)
	if show {
		win.w.Invalidate()
	}
}
func (win *window) isolated() bool {
	return win.opt.profile != nil && win.opt.profile.id != profiles.Personal
}
func (win *window) profileEnv(env []string) []string {
	if !win.isolated() {
		return env
	}
	return profiles.Environment(filepath.Dir(win.cfgPath), env)
}
func (win *window) profileName() string { p, _ := win.currentProfile(); return p.Name }
func (win *window) currentProfile() (profiles.Profile, bool) {
	if rt := win.opt.profile; rt != nil {
		list := rt.group.registry.List()
		if len(list) > 1 {
			for _, p := range list {
				if p.ID == rt.id {
					return p, true
				}
			}
		}
	}
	return profiles.Profile{}, false
}
func (win *window) switchProfile(id string, separate bool) {
	rt := win.opt.profile
	if rt == nil || rt.id == id {
		return
	}
	from := rt.id
	if separate {
		from = ""
	}
	if win.upd.busy != "" {
		win.note("Wait for the update to finish")
		return
	}
	if err := rt.group.open(id, from, false); err != nil {
		win.note(fmt.Sprintf("Could not open profile: %v", err))
		return
	}
	win.hideSettings()
}

// A hidden native surface can stop delivering frames. Keep the non-rendering
// queues moving without waiting for it to become visible again.
func (win *window) backgroundProfile(now time.Time) {
	if win.mgr == nil || win.restartBusy {
		return
	}
	win.drainControl()
	win.drainAlerts(now)
	win.drainUpdates()
	win.drainSubs(now)
	win.drainUsage()
	win.workerTick(win.wsNow())
	win.consentTick(win.wsNow())
	win.wsTick(win.wsNow())
	win.launchTick(win.wsNow())
	win.switchTick(win.wsNow())
	win.profileReady()
}

// Refresh without presenting a window or taking focus. Caller holds g.mu.
func (g *profileWindows) refreshPeers(source *profileRuntime) {
	for _, rt := range g.live {
		if rt != source {
			select {
			case rt.refresh <- struct{}{}:
			default:
			}
		}
	}
}
func (win *window) profileRefresh() <-chan struct{} {
	if rt := win.opt.profile; rt != nil {
		return rt.refresh
	}
	return nil
}

// A confirmation belongs to one particular window, even after a reopen.
func (rt *profileRuntime) closeOther(target *profileRuntime) bool {
	g := rt.group
	g.mu.Lock()
	defer g.mu.Unlock()
	if target == nil || target == rt || g.live[target.id] != target || !target.ready || target.closing || rt.closing {
		return false
	}
	target.closing = true
	target.signal()
	g.refreshPeers(target)
	return true
}

type profileStatus struct {
	label       string
	open        bool
	closeTarget *profileRuntime
}

func (rt *profileRuntime) status(id string) profileStatus {
	g := rt.group
	g.mu.Lock()
	defer g.mu.Unlock()
	other := g.live[id]
	switch {
	case other == rt:
		return profileStatus{label: "Current profile", open: true}
	case other == nil:
		return profileStatus{label: "Closed"}
	case other.closing:
		return profileStatus{label: "Closing…", open: true}
	case !other.ready:
		return profileStatus{label: "Opening…", open: true}
	}
	label := "Open in background"
	if other.visible {
		label = "Open in another window"
	}
	if n := other.running.Load(); n > 0 {
		label += fmt.Sprintf(" · %d running", n)
	}
	return profileStatus{label: label, open: true, closeTarget: other}
}
