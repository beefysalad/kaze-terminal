// Package ui is kaze's main window: the title bar, the sidebar, the active tab's
// terminal and the status bar, plus keyboard, mouse, clipboard and focus handling.
package ui

import (
	"fmt"
	"image"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/agentdocs"
	"github.com/beefysalad/kaze-terminal/internal/bench"
	"github.com/beefysalad/kaze-terminal/internal/config"
	ctl "github.com/beefysalad/kaze-terminal/internal/control"
	"github.com/beefysalad/kaze-terminal/internal/discord"
	"github.com/beefysalad/kaze-terminal/internal/input"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/ptyx"
	"github.com/beefysalad/kaze-terminal/internal/render"
	"github.com/beefysalad/kaze-terminal/internal/screen"
	"github.com/beefysalad/kaze-terminal/internal/sessionstate"
	"github.com/beefysalad/kaze-terminal/internal/skills"
	"github.com/beefysalad/kaze-terminal/internal/sound"
	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/sysnotify"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/term"
	"github.com/beefysalad/kaze-terminal/internal/theme"
	"github.com/beefysalad/kaze-terminal/internal/usage"
)

// Options are what main resolved at startup.
type Options struct {
	profile  *profileRuntime
	Config   config.Config
	Warnings []string        // shown in the first tab
	Shell    []string        // argv, already resolved to the platform default when the config has none
	Dir      string          // working directory for new shells
	Bench    *bench.Recorder // nil unless KAZE_BENCH is set
	// Workspace is the name from --workspace; it wins over the startup_workspace setting.
	Workspace string
	// ShellEnv scopes launch helpers to child shells, preserving each tab's identity.
	ShellEnv func([]string) []string
	// ShellsClosed reports whether every PTY released before the shutdown limit.
	ShellsClosed func(released bool)
}

const (
	allMods = key.ModCtrl | key.ModShift | key.ModAlt | key.ModSuper | key.ModCommand
	// maxPaste bounds a clipboard read so a giant clipboard can't exhaust memory.
	maxPaste = 64 << 20
	// memEvery limits resource scans requested by existing frames; it is not a timer.
	memEvery = 2 * time.Second
	// noticeFor is how long an error stays in the status bar.
	noticeFor = 15 * time.Second
	// shutdownWait bounds quitting, as tabs.CloseAll does for the shells.
	shutdownWait = 2 * time.Second
	// blinkEvery is one blink phase, shown or hidden.
	blinkEvery = 530 * time.Millisecond
	// statusAnimPeriod is one turn of the working mark; statusAnimEvery is the gap
	// between its frames (about 30 a second), only while one is on screen.
	statusAnimPeriod = 1200 * time.Millisecond
	statusAnimEvery  = 33 * time.Millisecond
)

type window struct {
	profiles            profileUI
	agentDocsNotice     <-chan string
	control             controlHost
	orchestratorEnabled bool
	noteQuiet           time.Duration
	consent             workerConsentState
	workers             map[tabs.TabID]*worker
	workerStarts        map[tabs.TabID][]time.Time
	w                   *app.Window
	opt                 Options
	pal                 render.Palette
	km                  keymap
	// binds is each [keys] action's shortcut, overrides included, for display.
	binds map[string]input.Shortcut

	mgr  *tabs.Manager
	rend *render.Renderer

	// shellPlaced is that the owner dragged the Shell space off the end.
	shellPlaced bool
	metric      unit.Metric // this frame's, for the pointer code
	upd         updater     // the update check and install; idle unless Run set its URL
	updIn       updInbox    // results from the updater's goroutines
	rendPx      float32
	rendStale   bool // a setting changed: rebuild before the next layout, never mid-frame
	ui          *chrome
	termTag     *int
	defTitle    string
	winTitle    string
	lastTab     *tabs.Tab
	focused     bool
	wantFocus   bool

	blinkFrom    time.Time // start of the shown phase; zero restarts it
	cursorHidden bool

	wheel     wheel
	gate      textGate
	composing bool
	gridMin   image.Point     // top-left of the grid in window pixels
	gridRect  image.Rectangle // the main grid in window pixels

	home      string                              // for "~" in the status bar
	branchFn  func(dir string) string             // gitinfo.Branch unless a test replaces it
	repoFn    func(dir string) (key, name string) // gitinfo.Repo unless a test replaces it
	locs      map[tabs.TabID]locEntry
	locations locationWork

	docs      docsState
	topFn     func(string) string
	resources *resourceWork
	battery   *batteryWork

	discord         presenceSink      // the Discord card; nil in bench mode
	startedAt       time.Time         // when this Kaze started, for the card's timer
	presenceSent    *discord.Activity // the card last handed to the client
	presenceCleared bool              // the client was told to show nothing

	memMB   float64
	memRead time.Time

	notice      string // a recent error for the status bar
	noticeUntil time.Time

	sels       map[tabs.TabID]*tabSel
	clicks     clicks
	held       pointer.Buttons    // buttons down, to tell which one a press or release changed
	toApp      bool               // the current mouse gesture is reported to the app, not selecting
	gestureTab *tabs.Tab          // the tab the held gesture started in
	linkClick  bool               // the held gesture opened a link: the rest of it is ignored
	links      render.Links       // link finder, reused every frame
	openLink   func(string) error // opens a clicked link; nil uses the system browser
	clipImage  func() bool        // reports an image on the clipboard; nil asks the system
	terms      termAgents         // the agent each terminal runs, by the tab its hooks ran in
	gestureCol int                // last cell reported to the app, for a release sent by endGesture
	gestureRow int
	dragPos    image.Point // last drag position relative to the grid, for auto-scroll
	scrolledAt time.Time

	toClipboard func(string) // replaces the Gio clipboard write in tests

	bench *bench.Recorder // nil unless KAZE_BENCH is set; every hook checks it first
	bf    benchFrame

	// Title bar: kaze draws its own caption buttons where custom is set (Windows).
	custom     bool        // Kaze draws the window buttons (Windows); false: the native traffic lights (macOS)
	lights     *macBridge  // the native traffic lights on a frameless Mac window; nil elsewhere
	bar        titleLayout // where the last frame put the title bar's parts
	titleCache titleLayoutCache
	crumbGeom  crumbGeom // where the crumb's parts were last drawn
	caption    captionState
	capTag     *int
	maximized  bool                // from the last ConfigEvent, so the button shows the real state
	performFn  func(system.Action) // replaces win.w.Perform in tests

	// Alerts from Claude Code hooks (kaze notify).
	srv         *notify.Server  // nil when the listener could not start
	inbox       inbox           // notify goroutines -> UI goroutine
	alerts      alerts          // UI goroutine only
	alertMu     sync.Mutex      // guards chime and the alert settings onNotify reads
	chime       func(time.Time) // sound.Player.Play; nil until a chime is on or tested
	flash       func()          // flashes the taskbar button
	toastTag    *int
	system      *systemNotifications
	systemTabs  []*tabs.Tab // retained scratch for publishing notification metadata
	models      map[tabs.TabID]modelEntry
	liveMgr     atomic.Pointer[tabs.Manager] // win.mgr, for onNotify
	snapActive  atomic.Int64                 // active TabID, mirrored for onNotify
	snapFocused atomic.Bool
	hwnd        atomic.Uintptr // native window handle, 0 until known

	agentUsage agentUsage
	// Claude usage from `kaze statusline`.
	usageIn  usageBox                  // notify goroutines -> UI goroutine
	acct     notify.Usage              // the main account's plan limits (no Ctx); UI goroutine only
	accts    accountState              // Claude accounts: which tab uses which
	ctx      map[tabs.TabID]ctxEntry   // per-tab context use; UI goroutine only
	agents   map[tabs.TabID]agentState // per-tab Claude state; UI goroutine only
	seen     docSeen                   // per-tab docs the agent touched; any goroutine
	probe    agentProbe                // what runs in a tab; tests replace it
	detected map[tabs.TabID]detection  // the agent found in front of each tab; UI goroutine only
	subs     subagents.Tracker         // every subagent the hooks reported; UI goroutine only
	subIn    subInbox                  // subagent events on their way to subs
	subTabs  map[int]bool              // tabs subs has seen, so closing one forgets its subagents
	board    boardState                // the agents board; UI goroutine only
	empty    emptyState                // no-session message and New session control
	stat     statusState               // the status bar as last drawn
	names    map[tabs.TabID]string     // row names the owner gave; UI goroutine only
	lc       lineCounter               // git lines added and removed per tab; UI goroutine only

	restore            *sessionstate.Store
	restoreSaved       sessionstate.Snapshot
	restorePlans       []restorePlan
	restorePath        string
	restoreWait        bool
	restoreWaitFor     time.Duration // the updater handoff bound; 0 is restoreWaitDefault
	restoreStarted     bool
	restartBusy        bool
	restoreCaptureMu   sync.Mutex
	restoreFatal       error
	restoreLastWarning string
	set                settingsState // the Settings page; UI goroutine only
	tour               tourState
	cfgPath            string // where the page saves; "" applies changes without saving

	claudeDocs, codexDocs peerDocsState
	codexDocsDir          string // CODEX_HOME override for the global instructions
	claudePath            string // Claude Code's settings.json; "" checks nothing
	exePath               string // this kaze, which a Claude setup fix points the entries at
	codexDir              string // Codex user settings directory
	codex                 codexState
	claude                claudeState // the Claude section's setup check and dialog

	runs map[uint64]*wsRun // workspace runs with a tab still open; UI goroutine only
	// frameRuns is sideRuns built once for the frame being drawn, so the sidebar
	// and the status bar share it; nil outside drawing, where callers build fresh.
	frameRuns *[]sideRun

	// decision is the pending consent or launch banner and findBar the open
	// find bar, as drawn this frame: cards and popovers keep clear of them.
	decision, findBar image.Rectangle
	wsr               wsRunner
	// launches are new sessions waiting for their prompt to type `claude`; UI goroutine only.
	launches map[tabs.TabID]*wsMember
	palette  paletteUI  // the palette; UI goroutine only
	motion   motionGate // this frame's say on transitions; UI goroutine only
	// skillCache keeps parsed skill files between palette opens; only the scan goroutine uses it.
	skillCache *skills.Cache
	skillsFn   func(skills.Sources) []skills.Skill // nil reads through skillCache; tests fake it
	dock       dockState                           // the docked agent panel; UI goroutine only
	find       findState                           // the find bar; UI goroutine only
	side       sideUI                              // the sidebar; UI goroutine only
	strip      stripState                          // the tab strip over the terminal; UI goroutine only
	wsp        wsPage                              // the Workspaces section: its list and the open draft; UI goroutine only
	actEvery   bool                                // agent Activity shows every step, not the readable view (dock and board); UI goroutine only
}

// Run drives the window until it closes. It returns after every shell is closed.
func Run(w *app.Window, opt Options) error {
	win := &window{
		w: w, opt: opt,
		ui:       newChrome(),
		termTag:  new(int),
		defTitle: shellName(opt.Shell),
		focused:  true, wantFocus: true,
		home:   userHome(),
		sels:   map[tabs.TabID]*tabSel{},
		bench:  opt.Bench,
		custom: customTitleBar,
		capTag: new(int),

		toastTag: new(int),

		startedAt: time.Now(),
	}
	if opt.profile != nil {
		win.cfgPath = opt.profile.path
	} else {
		win.cfgPath = config.Path()
	}
	win.initOrchestratorConfig()
	win.initAccounts() // before the shortcuts, and before the saved sessions name one
	win.opt.Warnings = append(win.opt.Warnings, win.applyKeys(opt.Config.Keys)...)
	win.applyTheme(startTheme(opt.Config))
	win.snapFocused.Store(true)
	win.flash = func() { flashTaskbar(win.hwnd.Load()) }
	if home := win.home; home != "" {
		win.claudePath = filepath.Join(home, ".claude", "settings.json")
		win.codexDir = filepath.Join(home, ".codex")

	}
	if docsPath, err := agentdocs.CodexPath(); err == nil {
		win.codexDocsDir = filepath.Dir(docsPath)
	}
	if win.isolated() {
		root := filepath.Dir(win.cfgPath)
		win.claudePath = filepath.Join(root, ".claude", "settings.json")
		win.codexDir = filepath.Join(root, ".codex")
		win.codexDocsDir = win.codexDir
	}
	if exe, err := os.Executable(); err == nil {
		win.exePath = exe
	}
	for _, arg := range os.Args[1:] {
		if arg == "--restore-wait" {
			win.restoreWait = true
		}
	}
	if !win.isolated() {
		win.prepareTour()
	}
	if err := win.initProviders(); err != nil {
		return fmt.Errorf("cannot load profile accounts: %w", err)
	}
	win.initRestore()
	if win.restoreFatal != nil {
		return win.restoreFatal
	}
	win.initUpdates()
	win.initResources()
	win.initBattery()
	win.initSystemNotifications(sysnotify.New)
	win.initDiscord()
	if !win.custom {
		win.lights = newMacBridge(win.nativeRunner(), win.w.Invalidate) // nil off macOS
	}
	if c := opt.Config; c.ChimeNeeds || c.ChimeDone {
		if warn := win.ensureChime(); warn != "" {
			win.opt.Warnings = append(win.opt.Warnings, warn)
		}
	}
	win.initControl()
	// Last: onNotify may run as soon as this returns.
	if srv, err := notify.Listen(win.onNotify); err != nil {
		win.opt.Warnings = append(win.opt.Warnings, "alerts are off: "+err.Error())
	} else {
		win.srv = srv
		srv.SetControlContext(controlContextAdapter(&win.control, ctl.Options{Enabled: opt.Config.Control.Enabled, AgentTag: opt.Config.AgentTag, CrossSpace: opt.Config.Control.CrossSpace}))
	}
	win.agentDocsNotice = agentInstructionsNotice(win.agentDocsPaths())
	return win.loop()
}

// initOrchestratorConfig runs once before control starts. Worker spawning also
// requires control, even when Config was constructed without the loader.
func (win *window) initOrchestratorConfig() {
	c := win.opt.Config
	win.orchestratorEnabled = c.Orchestrator.Enabled && c.Control.Enabled
	win.noteQuiet = controlNoteQuiet
	if seconds := c.Orchestrator.NoteQuiet; seconds >= 1 && seconds <= 60 {
		win.noteQuiet = time.Duration(seconds) * time.Second
	}
	win.control.noteQuiet = win.noteQuiet
}

// newChime builds the chime player; tests replace it.
var newChime = func(file string) (func(time.Time), string) {
	p, warn := sound.New(file)
	return p.Play, warn
}

// ensureChime builds the player the first time a chime is needed, so turning a
// chime on (or pressing Test) works when both were off at startup.
// The player is built outside alertMu: reading a WAV file must not hold up onNotify.
func (win *window) ensureChime() (warn string) {
	win.alertMu.Lock()
	have := win.chime != nil
	win.alertMu.Unlock()
	if have {
		return ""
	}
	play, warn := newChime(win.opt.Config.ChimeFile) // ChimeFile only changes on the UI goroutine
	win.alertMu.Lock()
	if win.chime == nil {
		win.chime = play
	}
	win.alertMu.Unlock()
	return warn
}

func shellName(argv []string) string {
	if len(argv) == 0 {
		return "shell"
	}
	b := filepath.Base(argv[0])
	return strings.TrimSuffix(b, filepath.Ext(b))
}

func (win *window) loop() error {
	var ops op.Ops
	// A minimized Gio window has no frames. Pump one native event at a time
	// so notification activation can reach the UI goroutine independently.
	events := make(chan event.Event)
	processed := make(chan struct{})
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			e := win.w.Event()
			select {
			case events <- e:
			case <-stop:
				return
			}
			select {
			case <-processed:
			case <-stop:
				// On macOS AppKit waits for the next Event call to acknowledge
				// ClosingEvent. Other windows still need that same AppKit thread.
				if _, closing := e.(*app.ClosingEvent); closing && exitOnClosing {
					for {
						if _, done := win.w.Event().(app.DestroyEvent); done {
							return
						}
					}
				}
				return
			}
		}
	}()
	var hidden <-chan time.Time
	var pump *time.Ticker
	defer func() {
		if pump != nil {
			pump.Stop()
		}
	}()
	var activation <-chan string
	if win.system != nil {
		activation = win.system.activations
	}
	for {
		var next event.Event
		select {
		case message := <-win.agentDocsNotice:
			win.agentDocsNotice = nil
			if message != "" {
				win.note(message)
				win.w.Invalidate()
			}
			continue
		case id := <-activation:
			win.systemActivation(id)
			continue
		case <-win.profileRefresh():
			win.redraw()
			continue
		case <-win.profileWake():
			win.applyProfileVisibility()
			if win.profiles.hidden && pump == nil {
				pump = time.NewTicker(250 * time.Millisecond)
				hidden = pump.C
			}
			if !win.profiles.hidden && pump != nil {
				pump.Stop()
				pump = nil
				hidden = nil
			}
			continue
		case now := <-hidden:
			win.backgroundProfile(now)
			continue
		case next = <-events:
		}
		switch e := next.(type) {
		case app.DestroyEvent:
			win.finish()
			return e.Err
		case *app.ClosingEvent:
			if win.closing() {
				return nil
			}
		case app.ConfigEvent:
			win.onConfig(e)
		case app.FrameEvent:
			start := time.Now()
			gtx := app.NewContext(&ops, e)
			if err := win.frameOrShutdown(gtx); err != nil {
				return err
			}
			e.Frame(gtx.Ops)
			win.profileReady()
			if win.bench != nil {
				win.bench.FrameDone(start, time.Now(), win.bf.frame)
				win.bf = benchFrame{}
			}
			if win.shouldClose() {
				win.perform(system.ActionClose)
			}
		default:
			if h, ok := viewHandle(e); ok {
				win.hwnd.Store(h)
				if rt := win.opt.profile; rt != nil {
					rt.handle.Store(h)
				}
				if win.system != nil && win.custom {
					win.system.backend.SetWindow(h)
					if win.opt.Config.SystemNotifications {
						win.system.backend.CheckPermission()
					}
				}
			}
			if v, ok := macView(e); ok {
				win.lights.viewEvent(v)
				if rt := win.opt.profile; rt != nil {
					rt.handle.Store(v)
				}
				if win.system != nil {
					win.system.backend.SetWindow(v)
					if win.opt.Config.SystemNotifications {
						win.system.backend.CheckPermission()
					}
				}
			}
		}
		processed <- struct{}{}
	}
}

// exitOnClosing ends kaze when its window closes rather than when Gio destroys
// it. On macOS DestroyEvent waits for AppKit to free the view, which may never
// happen, so a closed window would leave kaze and its shells running.
var exitOnClosing = runtime.GOOS == "darwin"

// closing handles a window close: where exitOnClosing, it shuts kaze down and
// reports true, so the loop returns.
func (win *window) closing() bool {
	if !exitOnClosing {
		return false
	}
	win.finish()
	return true
}

// finish writes the bench summary, if any, and closes the listener and every shell.
func (win *window) finish() {
	win.lights.close()
	if win.bench != nil {
		win.benchScreen()
		win.bench.Close(privateMB())
	}
	win.shutdown()
}

// frameOrShutdown is frame, closing the listener and the shells when it fails.
func (win *window) frameOrShutdown(gtx layout.Context) error {
	err := win.frame(gtx)
	if err != nil {
		win.shutdown()
	}
	return err
}

// shutdown closes the alert listener and every shell, together within shutdownWait.
func (win *window) shutdown() {
	win.system.close()
	win.resources.close()
	win.battery.close()
	win.closeDiscord()
	start := time.Now()
	if win.restore != nil {
		win.freezeRestore()
		win.restore.Flush()
	}
	_ = win.accts.store.Flush() // an account name typed just before
	win.cancelRuns()
	var done chan struct{}
	if win.srv != nil {
		done = make(chan struct{})
		go func() { win.srv.Close(); close(done) }()
	}
	released := true
	if win.mgr != nil {
		released = win.mgr.CloseAllReleased()
	}
	if win.opt.ShellsClosed != nil {
		win.opt.ShellsClosed(released)
	}
	win.finishRestore(released)
	if done != nil {
		select {
		case <-done:
		case <-time.After(max(shutdownWait-time.Since(start), 0)):
		}
	}
}

func (win *window) onConfig(e app.ConfigEvent) {
	win.resources.pause(e.Config.Mode == app.Minimized)
	win.battery.pause(e.Config.Mode == app.Minimized)
	if e.Config.Focused && !win.focused {
		win.rememberProfile()
	}
	win.setFocused(e.Config.Focused)
	if m := e.Config.Mode == app.Maximized; m != win.maximized {
		win.maximized = m
		win.w.Invalidate() // the maximize button swaps to restore
	}
}

// perform asks the window for a system action (minimize, maximize, close...).
func (win *window) perform(a system.Action) {
	if win.performFn != nil {
		win.performFn(a)
		return
	}
	win.w.Perform(a)
}

func (win *window) setFocused(f bool) {
	if f == win.focused {
		return
	}
	win.focused = f
	if f {
		if d := win.shownDoc(); d != nil {
			win.docs.checked = time.Now()
			win.refreshDoc(d, win.docs.checked)
		}
	}
	win.snapFocused.Store(f)
	win.system.focus(f)
	if f && win.system != nil && win.opt.Config.SystemNotifications {
		win.system.backend.CheckPermission()
	}
	if !f {
		win.dropKeyEdit()
		// Windows may never send Leave once another window takes the pointer.
		win.caption.hover = capNone
		win.side.st.hover = 0
	}
	if win.rend != nil {
		win.rend.SetFocused(f)
	}
	if win.mgr != nil {
		if t := win.keyTab(); t != nil {
			sendFocus(t, f)
			if f {
				win.staleBranch(t)
			}
		}
	}
	win.w.Invalidate()
}

func sendFocus(t *tabs.Tab, focused bool) {
	if b := input.EncodeFocus(focused, modes(t.Session)); b != nil {
		t.Session.Write(b)
	}
}

func modes(s *term.Session) term.Modes {
	s.Lock()
	defer s.Unlock()
	return s.Applier().Modes()
}

// start launches a tab's shell in dir, or the configured start folder when empty.
func (win *window) start(env []string, dir string) (ptyx.Session, error) {
	return win.startArgv(nil, env, dir)
}
func (win *window) startArgv(argv, env []string, dir string) (ptyx.Session, error) {
	if dir == "" {
		dir = win.plainStartDir()
	}
	cols, rows := win.mgr.Size()
	if win.opt.ShellEnv != nil {
		env = win.opt.ShellEnv(env)
	}
	if len(argv) == 0 {
		argv = win.opt.Shell
	}
	return ptyx.Start(argv, cols, rows, env, dir)
}

// newTab opens a session in the space being looked at, so Ctrl+T and the + in
// the sidebar start where you are; with no space, or the shell space, it uses
// the start folder.
func (win *window) newTab() { win.newTabInSpace() }

// newTabIn opens a tab whose shell starts in dir.
func (win *window) newTabIn(dir string) {
	defer win.publishControl()
	win.hideDoc()
	win.dropSideEdit()
	win.hideSettings() // the new tab is shown
	win.closeBoard()
	win.wantFocus = true
	if _, err := win.mgr.NewOpts(tabs.StartOpts{Dir: dir, Prefeed: seedCwd(dir)}); err != nil {
		log.Printf("kaze: new tab: %v", err)
		// A windowsgui build has no console, so the status bar is where this can be seen.
		win.notice = "new tab failed: " + err.Error()
		win.noticeUntil = time.Now().Add(noticeFor)
		win.w.Invalidate()
	}
}

// startTheme is the theme named in the config; Load already warned about unknown names.
func startTheme(c config.Config) theme.Theme {
	if t, ok := theme.ByKey(c.Theme); ok {
		return t
	}
	return theme.Default()
}

// applyTheme repaints the terminal and chrome; [colors] overrides still win over the theme.
func (win *window) applyTheme(t theme.Theme) {
	win.pal = applyColors(t.Term, win.opt.Config.Colors)
	// The chrome sees the terminal's colors, [colors] overrides included: the
	// sheet is that background and workspace members use those ANSI colors.
	t.Term = win.pal
	win.ui.setTheme(t)
	win.rendStale = true // rebuilt next frame with the new palette
	win.w.Invalidate()
}

// rendOptions maps the look settings to the renderer; Load already validated them.
func rendOptions(c config.Config) render.Options {
	o := render.Options{LineScale: 1, Cursor: render.CursorBlock}
	switch c.LineSpacing {
	case "tight":
		o.LineScale = 0.92
	case "roomy":
		o.LineScale = 1.2
	}
	switch c.CursorStyle {
	case "bar":
		o.Cursor = render.CursorBar
	case "underline":
		o.Cursor = render.CursorUnderline
	}
	return o
}

// blinks reports whether the cursor blinks: only while the terminal is in front of the user.
func (win *window) blinks() bool {
	return win.opt.Config.CursorBlink && win.focused && !win.set.shown && !win.board.open && win.docs.shown == 0 && win.mgr != nil && !win.mgr.Empty()
}

// beginStatusFrame decides whether this frame draws the working mark animated:
// only when the setting is on and the window is in front of the user.
func (win *window) beginStatusFrame() {
	win.ui.animate = win.opt.Config.AnimateStatus && win.focused
	win.ui.animDrawn = false
}

// statusWake returns when the next animation frame is due. ok is false unless an
// animated mark was drawn this frame, so a window with nothing running never wakes.
func (win *window) statusWake(now time.Time) (next time.Time, ok bool) {
	drew := win.ui.animDrawn
	win.ui.animDrawn = false
	if !drew || !win.opt.Config.AnimateStatus || !win.focused {
		return time.Time{}, false
	}
	return now.Add(statusAnimEvery), true
}

// blink sets the cursor's phase for now and returns when the next phase starts;
// ok is false when the cursor is steady, so an idle window never wakes for it.
func (win *window) blink(now time.Time) (next time.Time, ok bool) {
	if !win.blinks() {
		win.blinkFrom = time.Time{}
		win.setCursorHidden(false)
		return time.Time{}, false
	}
	if win.blinkFrom.IsZero() || now.Before(win.blinkFrom) {
		win.blinkFrom = now
	}
	n := now.Sub(win.blinkFrom) / blinkEvery
	win.setCursorHidden(n%2 == 1)
	return win.blinkFrom.Add((n + 1) * blinkEvery), true
}

func (win *window) setCursorHidden(h bool) {
	win.cursorHidden = h
	if win.rend != nil {
		win.rend.SetCursorShown(!h)
	}
}

// echoWait caps how long a frame that sent input waits for the shell's echo.
// Small next to a 16.7ms frame, and only paid when nothing answers (a password
// prompt), so idle windows and output-only frames never wait.
const echoWait = 3 * time.Millisecond

func (win *window) frame(gtx layout.Context) error {
	if win.restartBusy {
		win.drainUpdates()
		return nil
	}
	if win.restore != nil {
		if err := win.restore.Err(); err != nil {
			if err.Error() != win.restoreLastWarning {
				win.restoreLastWarning = err.Error()
				win.note("Could not save sessions: " + err.Error())
			}
		} else {
			win.restoreLastWarning = ""
		}
	}
	win.updatePresence()
	win.beginStatusFrame()
	win.beginMotion(gtx)
	win.metric = gtx.Metric
	pad := 2 * gtx.Dp(termPadYDp) // the grid's padding above and below, together
	px := gtx.Metric.PxPerSp * win.opt.Config.FontSize
	if win.rend == nil || win.rendStale || px != win.rendPx {
		// A DPI change (another monitor) needs glyphs at the new size.
		win.rend = render.NewRenderer(px, win.pal, rendOptions(win.opt.Config))
		win.rend.SetFocused(win.focused)
		win.rendPx, win.rendStale = px, false
		win.dock.rend = nil // the docked member's renderer follows the main one
	}
	cw, ch := win.rend.CellSize()
	size := gtx.Constraints.Max
	fr := layoutFrame(gtx.Dp, size, win.sideWidth(gtx, size.X), win.sideRight())
	barH, statusH := fr.BarH, fr.StatusH
	sideRect, sheet := fr.Side, fr.Sheet
	termRect := sheet
	win.side.w = sideRect.Dx() // the title bar's lead strip follows this, even if a toggle lands mid-frame
	// The tab strip takes the top of the terminal area, before the grid and the dock panel are fitted.
	stripRect := image.Rectangle{}
	if win.mgr == nil || !win.mgr.Empty() {
		h := newStripMetrics(gtx.Metric.PxPerDp).Height
		if band := stripBand(sheet, gtx.Dp, h); !band.Empty() {
			stripRect = band
		}
		termRect.Min.Y += max(min(h, termRect.Dy()), 0)
	}
	win.strip.rect = stripRect
	grid := termGrid(termRect, gtx.Dp)
	win.gridMin, win.gridRect = grid.Min, grid
	cols, rows := gridSize(grid.Dx(), grid.Dy(), cw, ch)

	if win.mgr == nil {
		// The first shell starts at the real window size, not a guess.
		notify := win.w.Invalidate
		if win.bench != nil {
			notify = func() { win.bench.Output(time.Now()); win.w.Invalidate() }
		}
		win.mgr = tabs.NewManagerWithArgv(win.startArgv, cols, rows, notify)
		win.liveMgr.Store(win.mgr)
		win.mgr.SetScrollback(win.opt.Config.ScrollbackLines)
		win.mgr.SetEnv(win.accountEnv)
		if win.srv != nil {
			win.mgr.SetNotify(win.srv.Addr(), win.srv.Token()) // before any tab, so every shell gets it
		}
		var def []string
		if len(win.opt.Config.Shell) > 0 {
			def = ptyx.Resolve(ptyx.DefaultShell())
		}
		if err := win.openStartup(def); err != nil {
			return fmt.Errorf("start %q: %w", win.opt.Shell, err)
		}
		if win.bench != nil {
			for range win.bench.ExtraTabs() {
				win.newTab()
			}
			win.bench.Start(win.w.Invalidate, privateMB)
		}
	}
	win.startTour()
	win.mgr.ResizeAll(cols, rows)
	// The docked agent panel takes the bottom of the terminal area; only its
	// session's PTY gets the smaller grid (spec 2026-11-03 agent dock).
	if top := win.dockFit(gtx, termRect, cw, ch, pad); top != termRect {
		termRect = top
		grid = termGrid(termRect, gtx.Dp)
		win.gridMin, win.gridRect = grid.Min, grid
	}
	win.closeExitedFinalSession()

	var active *tabs.Tab
	{
		if win.tour.open {
			win.tourEvents(gtx)
		} else if win.profiles.pending != nil {
			win.closeProfileEvents(gtx)
		} else {
			win.profileEvents(gtx)
			win.paletteEvents(gtx) // first: while open it takes every click
			win.barEvents(gtx)
			win.statusEvents(gtx)
			win.sideEvents(gtx)
			win.stripEvents(gtx)
			win.filterEvents(gtx)
			win.renameEvents(gtx)
			win.toastEvents(gtx)
			win.bannerEvents(gtx)
			win.consentEvents(gtx)
			win.findEvents(gtx) // before the panel and the terminal
			active = win.mgr.Active()
			if win.set.shown {
				win.settingsEvents(gtx) // the terminal gets no input; its shell keeps running
			} else if win.board.open {
				win.boardEvents(gtx) // likewise
			} else if win.docs.shown != 0 {
				win.docEvents(gtx)
			} else if active != nil {
				win.dockEvents(gtx, cw, ch)
				if win.docs.shown == 0 {
					win.termEvents(gtx, win.mainView(active), cw, ch)
				}
			} else {
				win.emptyEvents(gtx, cw, ch)
			}
		}
	}
	active = win.mgr.Active()
	win.switchedTo(active)
	win.findCheck()
	list := win.mgr.Tabs()
	win.pruneDocs(list)
	win.pruneDock(list)
	win.pruneSels(list)
	win.pruneLocs(list)
	win.drainLocations()
	win.pruneAgents(list)
	win.accts.prune(list)
	if win.profiles.accounts != nil {
		win.profiles.tabs.Range(func(k, v any) bool {
			if !tabIn(list, k.(tabs.TabID)) {
				win.profiles.tabs.Delete(k)
			}
			return true
		})
	}
	win.pruneCounts(list)
	win.checkCounts(list)
	win.drainCounts()
	win.alerts.prune(func(id tabs.TabID) bool {
		return slices.ContainsFunc(list, func(t *tabs.Tab) bool { return t.ID == id })
	})
	win.publish(win.shownTab(), win.focused)
	win.drainControl()
	win.drainAlerts(gtx.Now)
	if at, ok := win.consentTick(win.wsNow()); ok {
		gtx.Execute(op.InvalidateCmd{At: at})
	}
	if at, ok := win.workerTick(win.wsNow()); ok {
		gtx.Execute(op.InvalidateCmd{At: at})
	}
	win.drainSubs(gtx.Now)
	win.dropGoneAgents() // after the drain, so a panel never closes on an agent not applied yet
	if at, ok := win.subTimer(gtx.Now); ok {
		gtx.Execute(op.InvalidateCmd{At: at}) // the elapsed minutes, only while a subagent runs
	}
	win.drainUsage()
	win.leaveAgents(list) // after the drains, so a report in the same batch still ends Claude
	if wake := win.detectAgents(gtx.Now); !wake.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: wake}) // a tab printed during the last check's second
	}
	if at := win.tickCodex(gtx.Now); !at.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: at})
	}
	win.publishSystemMetadata() // reflect this frame's hook and detected-agent updates
	win.visit(win.shownTab())
	if v, ok := win.keyView(); ok && v.tag != win.termTag {
		win.visit(v.tab) // the docked member being typed into is seen too
	}
	win.autoScrollSelection(gtx, active, cw, ch)
	win.findTick(gtx) // nothing while the bar is closed
	win.drainUpdates()
	if at, ok := win.updTick(gtx.Now); ok {
		gtx.Execute(op.InvalidateCmd{At: at}) // one wake per update check, a day apart
	}
	if !win.restartBusy {
		if at, ok := win.wsTick(win.wsNow()); ok {
			gtx.Execute(op.InvalidateCmd{At: at}) // one wake for the next prompt timeout
		}
		if at, ok := win.launchTick(win.wsNow()); ok {
			gtx.Execute(op.InvalidateCmd{At: at}) // one wake to ask about a new session's prompt
		}
		if at, ok := win.switchTick(win.wsNow()); ok {
			gtx.Execute(op.InvalidateCmd{At: at}) // only while a tab waits to change account
		}
	}
	var sel render.Selection
	if active != nil {
		sel = win.checkSel(active)
	}
	// After input, so a key typed this frame shows the cursor in it.
	if next, ok := win.blink(gtx.Now); ok {
		gtx.Execute(op.InvalidateCmd{At: next}) // one wake per phase, only while blinking
	}

	ops := gtx.Ops
	paint.FillShape(ops, win.ui.surf.Shell, clip.Rect{Max: size}.Op())

	// Title bar (kaze's own only): toggle, mark, the empty space that moves the window, gear and caption buttons.
	bar := gtx
	bar.Constraints = layout.Exact(image.Pt(size.X, barH))
	win.drawBar(bar, barH)
	for _, r := range win.bar.Drag {
		if r.Empty() {
			continue
		}
		// Windows answers hit tests here with HTCAPTION: drag, double-click and snap are native.
		area := clip.Rect(r).Push(ops)
		system.ActionInputOp(system.ActionMove).Add(ops)
		area.Pop()
	}
	b := win.bar
	for _, r := range []image.Rectangle{b.Toggle, b.Search, b.Agents, b.Gear, b.Buttons[0], b.Buttons[1], b.Buttons[2]} {
		if r.Empty() {
			continue
		}
		area := clip.Rect(r).Push(ops)
		event.Op(ops, win.capTag)
		area.Pop()
	}

	runs := win.reuseSideRuns()
	win.frameRuns = &runs
	win.drawSide(gtx, sideRect)
	win.tour.targets[tourSidebar] = sideRect
	win.tour.targets[tourWorkspaces] = image.Rectangle{}
	if len(win.side.hits.runs) > 0 {
		win.tour.targets[tourWorkspaces] = image.Rect(sideRect.Min.X, sideRect.Min.Y+win.side.hits.list.Max.Y, sideRect.Max.X, sideRect.Max.Y)
	}
	// Everything the sheet holds is clipped to its rounded corners.
	sheetClip := clip.UniformRRect(sheet, sheetRadius(sheet, gtx.Dp)).Push(ops)
	paint.FillShape(ops, win.pal.BG, clip.Rect(sheet).Op())
	win.drawStrip(gtx, stripRect)

	if at, ok := win.docTick(gtx.Now); ok {
		gtx.Execute(op.InvalidateCmd{At: at})
	}
	if win.set.shown || win.board.open || win.docs.shown != 0 || active != nil {
		win.empty.shown = false
	}
	// What alert cards and popovers must leave clear this frame.
	win.decision, win.findBar = image.Rectangle{}, image.Rectangle{}
	if win.board.open {
		win.drawBoard(gtx, termRect)
		win.wsr.hits = win.wsr.hits[:0]
	} else if d := win.shownDoc(); d != nil {
		win.drawDoc(gtx, d, termRect)
		win.wsr.hits = win.wsr.hits[:0]
	} else if active == nil {
		win.drawEmpty(gtx, termRect)
		win.wsr.hits = win.wsr.hits[:0]
	} else {
		win.rend.SetFocused(win.focused && !win.set.shown && !win.dockMemberKeys())
		win.drawTerminal(gtx, active, termRect, grid, &sel)
		win.drawShownDock(gtx, sheet)
		// A pending decision comes first: painted after the panel, it may cover
		// the panel's top in a short window and takes the clicks there.
		if !win.drawWorkerConsent(gtx, active, termRect) {
			win.drawWsBanner(gtx, active, termRect)
			if len(win.wsr.hits) > 0 {
				win.decision = win.wsr.rect
			}
		} else {
			win.wsr.hits = win.wsr.hits[:0]
			if len(win.consent.hits) > 0 {
				win.decision = win.consent.hits[0].rect
			}
		}
		win.drawFind(gtx, win.findPane(termRect)) // over its pane, so it takes the clicks it covers
		win.findBar = win.find.hits.bar
	}
	sheetClip.Pop()
	win.syncDockMember()
	win.drawSideTip(gtx) // the rail's tooltip sits over the terminal, so after it

	// Status bar.
	sg := gtx
	sg.Constraints = layout.Exact(image.Pt(size.X, statusH))
	win.drawStatus(sg, size.Y-statusH, time.Now())
	win.frameRuns = nil
	if at, ok := win.usageWake(gtx.Now); ok {
		gtx.Execute(op.InvalidateCmd{At: at}) // so a reset window leaves an idle bar
	}
	if at, ok := win.noticeWake(time.Now()); ok {
		gtx.Execute(op.InvalidateCmd{At: at}) // so the notice goes away on an idle window
	}

	// Toasts float over the terminal, above the status bar; drawn last so they take clicks first.
	if next, _ := win.alerts.expire(gtx.Now); !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next}) // one wake for the next done toast, no ticker
	}
	if win.dialogShown() {
		win.ui.toastHits = win.ui.toastHits[:0] // the confirm dialog answers every click; toasts wait
	} else {
		// A pane too narrow for a card lends it the sheet's gutter.
		cards := termRect
		if cards.Dx() < gtx.Dp(cardMinDp+2*cardMarginDp) {
			cards.Min.X, cards.Max.X = cards.Min.X-gtx.Dp(stripInsetDp), cards.Max.X+gtx.Dp(stripInsetDp)
		}
		win.drawToasts(gtx, cards)
	}
	for _, h := range win.ui.toastHits {
		area := clip.Rect(h.rect).Push(ops)
		event.Op(ops, win.toastTag)
		area.Pop()
	}
	win.drawProfileMenu(gtx)
	win.drawUsageCard(gtx) // over the terminal and toasts; takes no input
	win.drawResourceCard(gtx)
	win.drawSettingsSheet(gtx, image.Rectangle{Max: size}) // every frame, so it can fade out
	win.drawProfileClose(gtx)
	if win.set.shown {
		win.wsr.hits = win.wsr.hits[:0]
	}
	if at, ok := win.statusWake(gtx.Now); ok {
		gtx.Execute(op.InvalidateCmd{At: at}) // the next phase of a working mark; none when nothing runs on screen
	}
	win.drawPalette(gtx) // last: it sits over everything, toasts included

	win.drawTour(gtx)
	win.motion.end(gtx)
	if win.wantFocus {
		gtx.Execute(key.FocusCmd{Tag: win.focusTarget()})
		win.wantFocus = false
	}
	return nil
}

// usageWake is when the status bar's usage next changes on its own.
func (win *window) usageWake(now time.Time) (time.Time, bool) {
	if !win.opt.Config.ShowUsage {
		return time.Time{}, false // nothing shown, nothing to clear at a reset
	}
	t := win.mgr.Active()
	if t != nil && win.rowAgent(t.ID).agentName() == "codex" {
		t = win.mgr.Lookup(win.agentUsage.lastClaude)
	}
	at := usage.NextReset(win.accountUsage(win.shownAccount(t)), now)
	if next := usage.NextReset(win.agentUsage.plan.Usage, now); !next.IsZero() && (at.IsZero() || next.Before(at)) {
		at = next
	}
	return at, !at.IsZero()
}

// drawTerminal draws the active tab, the only one drawn, and takes the terminal's input.
func (win *window) drawTerminal(gtx layout.Context, active *tabs.Tab, termRect, grid image.Rectangle, sel *render.Selection) {
	ops := gtx.Ops
	paint.FillShape(ops, win.pal.BG, clip.Rect(termRect).Op())
	area := clip.Rect(termRect).Push(ops)
	event.Op(ops, win.termTag)
	if win.rend != nil {
		cw, ch := win.rend.CellSize()
		win.linkCursors(ops, active.Session, grid, cw, ch)
	}
	area.Pop()
	g := clip.Rect(grid).Push(ops)
	off := op.Offset(grid.Min).Push(ops)
	tg := gtx
	tg.Constraints = layout.Exact(grid.Size())
	if win.bench != nil {
		win.benchBeforeDraw(active)
	}
	if win.rend != nil { // frame builds it first; a nil here must not take the window down
		win.rend.SetMarks(win.findMarksFor(active.ID, false))
		win.rend.Layout(tg, active.Session, sel)
	}
	if win.bench != nil {
		win.benchAfterDraw(active)
	}
	off.Pop()
	g.Pop()
	if win.rend != nil {
		win.rend.DrawScrollMarks(gtx, findTrack(gtx, grid, termRect)) // nothing without marks
	}
}

// shownTab is the terminal tab in front of the user, or nil while settings is shown.
func (win *window) shownTab() *tabs.Tab {
	if win.set.shown || win.board.open || win.docs.shown != 0 {
		return nil
	}
	return win.mgr.Active()
}

// switchedTo redraws a newly shown tab in full and moves focus reports to it.
func (win *window) switchedTo(t *tabs.Tab) {
	if t == win.lastTab {
		win.updateTitle(t)
		return
	}
	defer win.publishControl()
	// A panel's keyboard never follows a tab switch. A docked member that had
	// it gets the focus-out; the old session already had one then.
	memberKeys := win.dock.keysMember != 0
	win.dropDockKeys()
	if !memberKeys && win.lastTab != nil && win.focused {
		sendFocus(win.lastTab, false) // a no-op once that tab is closed
	}
	if t != nil {
		if win.focused {
			sendFocus(t, true)
		}
		win.staleBranch(t)
	}
	win.lastTab = t
	win.wantFocus = true
	win.endGesture()
	// One renderer serves every tab: dropping its strips frees the hidden tab's
	// buffers and makes the shown tab draw in full.
	if win.rend != nil {
		win.rend.Release()
	}
	win.updateTitle(t)
}

func (win *window) updateTitle(t *tabs.Tab) {
	title := "kaze"
	if t != nil {
		title += " · " + tabLabel(t, win.defTitle)
	}
	if d := win.shownDoc(); d != nil {
		title = "kaze · " + d.name
	}
	if win.set.shown {
		title = "kaze · Settings"
	}
	if name := win.profileName(); name != "" {
		title += " · " + name
	}
	if title != win.winTitle {
		win.winTitle = title
		if win.opt.profile != nil && win.profileTitle(title) {
			return
		}
		win.w.Option(app.Title(title))
		win.lights.reapply() // Gio hides the traffic lights again on every option
	}
}

// privateMB is the process's private memory, or the Go runtime's own count where the OS number is unavailable.
func privateMB() float64 {
	if mb, ok := processMB(); ok {
		return mb
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return float64(ms.Sys-ms.HeapReleased) / (1 << 20)
}

func (win *window) statusText(n int) string {
	if now := time.Now(); now.Sub(win.memRead) > memEvery {
		win.memMB = privateMB()
		win.memRead = now
	}
	unit := "tabs"
	if n == 1 {
		unit = "tab"
	}
	s := fmt.Sprintf("kaze %.0fMB · %d %s", win.memMB, n, unit)
	if _, ok := win.noticeWake(time.Now()); ok {
		s += " · " + win.notice
	}
	return s
}

// drawBar draws kaze's own top bar: the sidebar toggle, the K mark, the move area,
// the gear and the caption buttons. With the native title bar there is none.
// captionEvent feeds one pointer event on the caption buttons and performs a completed click.
func (win *window) captionEvent(e pointer.Event) {
	if win.bench.IgnoreInput() {
		return
	}
	// Only the primary button clicks a caption button.
	if e.Kind == pointer.Press && !e.Buttons.Contain(pointer.ButtonPrimary) ||
		e.Kind == pointer.Release && e.Buttons.Contain(pointer.ButtonPrimary) {
		return
	}
	before := win.caption
	switch c := win.caption.pointer(e.Kind, e.Position.Round(), win.bar); c {
	case capNone:
	case capGear:
		win.openSettings()
	case capToggle:
		win.toggleSidebar()
	case capSearch:
		win.openPalette()
	case capAgents:
		win.toggleBoard()
	default:
		win.perform(actionFor(c, win.maximized))
	}
	if win.caption != before {
		win.w.Invalidate() // one frame for the hover or press color, never a loop
	}
}

func (win *window) barEvents(gtx layout.Context) {
	kinds := pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Enter | pointer.Leave | pointer.Cancel
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: win.capTag, Kinds: kinds})
		if !ok {
			return
		}
		if e, ok := ev.(pointer.Event); ok {
			win.captionEvent(e)
		}
	}
}

// focusTarget is who gets the keyboard: the sidebar's rename or filter field, a settings
// text field, the settings page or the terminal.
func (win *window) focusTarget() event.Tag {
	if win.profiles.pending != nil {
		return &win.profiles.dialog
	}
	if win.tour.open {
		return &win.tour.tag
	}
	if win.palette.open {
		return &win.palette.ed
	}
	if win.side.renaming != 0 {
		return &win.side.ren
	}
	if win.side.filtering && !win.side.hidden {
		return &win.side.ed
	}
	if win.set.shown {
		if f := win.set.fields[win.set.editing]; f != nil && win.set.editing != "" {
			return &f.ed
		}
		return &win.set.tag
	}
	if win.board.open && win.board.searching {
		return &win.board.ed
	}
	if win.board.open {
		return &win.board.tag
	}
	if win.docs.shown != 0 {
		return &win.docs.tag
	}
	if win.find.open && win.find.keys {
		return &win.find.ed
	}
	if win.dock.keys && !win.dock.hits.panel.Empty() {
		if win.dockMemberKeys() {
			return &win.dock.term
		}
		return &win.dock.body
	}
	if win.mgr != nil && win.mgr.Empty() {
		return &win.empty.newSession
	}
	return win.termTag
}

func (win *window) toastEvents(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: win.toastTag, Kinds: pointer.Press})
		if !ok {
			return
		}
		if e, ok := ev.(pointer.Event); ok {
			win.toastEvent(e)
		}
	}
}

// termView is one terminal on screen: the shown session or a docked member.
type termView struct {
	tab        *tabs.Tab
	tag        event.Tag       // keys, paste and pointer input
	grid       image.Rectangle // window px
	cols, rows int
}

// mainView is the shown session's terminal: termTag, the main grid, its own size.
func (win *window) mainView(t *tabs.Tab) termView {
	// The session's own grid: a docked panel makes it smaller than the shared one.
	t.Session.Lock()
	cols, rows := t.Session.Screen().Size()
	t.Session.Unlock()
	grid := win.gridRect
	if grid.Empty() {
		grid = image.Rectangle{Min: win.gridMin, Max: win.gridMin}
	}
	return termView{tab: t, tag: win.termTag, grid: grid, cols: cols, rows: rows}
}

// keyView is the view with the keyboard; ok is false while none is shown.
func (win *window) keyView() (termView, bool) {
	if win.dockMemberKeys() {
		if v, ok := win.dockMemberView(); ok {
			return v, true
		}
	}
	t := win.shownTab()
	if t == nil {
		return termView{}, false
	}
	return win.mainView(t), true
}

func (win *window) termEvents(gtx layout.Context, v termView, cw, ch int) {
	t := v.tab
	m := modes(t.Session)
	kinds := pointer.Press | pointer.Release | pointer.Scroll | pointer.Drag | pointer.Cancel
	if m.MouseAny {
		kinds |= pointer.Move // only then, so hovering never wakes the idle window
	}
	var batch []event.Event
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: v.tag},
			key.Filter{Focus: v.tag, Optional: allMods},
			// Tab is a focus key in Gio and is only delivered to filters that name it.
			key.Filter{Focus: v.tag, Name: key.NameTab, Optional: allMods},
			transfer.TargetFilter{Target: v.tag, Type: "application/text"},
			pointer.Filter{Target: v.tag, Kinds: kinds, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
		)
		if !ok {
			break
		}
		batch = append(batch, ev)
		if e, ok := ev.(key.Event); ok && e.State == key.Press &&
			takesKeys(win.km[input.Shortcut{Name: e.Name, Mods: e.Modifiers}]) {
			// Leave subsequent events in Gio's queue. The palette's (or the
			// find bar's) focus command replays them to its editor, preserving
			// fast typing and IME edits that arrived with the opening shortcut.
			break
		}
	}
	if win.bench != nil {
		batch = win.benchBatch(gtx, t, batch, ch)
	}
	for _, ev := range batch {
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press && !win.bench.IgnoreInput() {
			// A press in a terminal takes the keyboard from the find bar, which
			// stays open with its highlights (Ruling 10).
			if win.find.keys {
				win.find.keys, win.wantFocus = false, true
			}
			// A press in a docked member takes the keyboard there; one in the session takes it back.
			switch v.tag {
			case win.termTag:
				win.dropDockKeys() // the terminal takes the keyboard back from the panel
			case &win.dock.term:
				win.dockFocusMember(true)
			}
			break
		}
	}
	win.routeAndWait(gtx, v, batch, cw, ch)
}

// routeAndWait routes the frame's input to t and, when that wrote to the shell,
// waits up to echoWait for its echo. A shell answers a key well under a
// millisecond later; without the wait this frame is drawn first and the echo
// waits a whole screen refresh (16.7ms at 60Hz) for the next one.
func (win *window) routeAndWait(gtx layout.Context, v termView, batch []event.Event, cw, ch int) {
	mark := v.tab.Session.EchoMark()
	win.routeView(gtx, v, batch, cw, ch)
	v.tab.Session.WaitEcho(mark, echoWait)
}

// route delivers one frame's terminal input to the active tab.
func (win *window) route(gtx layout.Context, batch []event.Event, cw, ch int) {
	t := win.mgr.Active()
	if t == nil {
		return
	}
	win.routeView(gtx, win.mainView(t), batch, cw, ch)
}

// routeView delivers one frame's input to the view's tab. For the main view a
// key that switches tabs sends the rest of the batch to the new active tab;
// any other view stops there, or when its own tab closed.
func (win *window) routeView(gtx layout.Context, v termView, batch []event.Event, cw, ch int) {
	main := v.tag == win.termTag
	t := v.tab
	if main {
		t = win.mgr.Active()
		if t == nil {
			return
		}
		v.tab = t
	}
	m := modes(t.Session)
	edited := false
	for i, ev := range batch {
		switch e := ev.(type) {
		case key.Event:
			if e.State == key.Press {
				win.control.recordOwnerKey(t.ID, win.wsNow())
				win.blinkFrom = time.Time{} // typing shows the cursor and restarts the blink
			}
			before := win.mgr.Active()
			win.onKey(gtx, t, e, m)
			if win.set.shown {
				return // the key showed settings; the rest of the frame's input is not the terminal's
			}
			if !main {
				if win.mgr.Lookup(t.ID) == nil || win.mgr.Active() != before {
					win.endGesture()
					return
				}
				continue
			}
			if a := win.mgr.Active(); a != t {
				// The key opened, closed or switched tabs; the rest of the frame's input goes to the new one.
				win.endGesture()
				if a == nil {
					return
				}
				t, m = a, modes(a.Session)
				v.tab = t
			}
		case key.CompositionEvent:
			win.composing = compositionActive(e)
		case key.EditEvent:
			win.control.recordOwnerKey(t.ID, win.wsNow())
			edited = true
			win.blinkFrom = time.Time{}
			if win.gate.allow() && editCommits(batch, i, win.composing) && e.Text != "" {
				win.takeOver(t)
				win.benchKey(t)
				win.dropSelOnInput(t)
				win.writeInput(t, input.EncodeText(e.Text))
				win.snapToBottom(t.Session)
			}
		case transfer.DataEvent:
			win.paste(t, e, m)
		case pointer.Event:
			win.pointerView(gtx, v, e, m, cw, ch)
			if win.docs.shown != 0 {
				win.endGesture()
				return
			}
		}
	}
	if edited && !win.composing {
		// Gio keeps typed text as editor state; clear it so it doesn't grow forever.
		gtx.Execute(key.SnippetCmd{Tag: v.tag})
		gtx.Execute(key.SelectionCmd{Tag: v.tag})
	}
}

func (win *window) onKey(gtx layout.Context, t *tabs.Tab, e key.Event, m term.Modes) {
	if e.State != key.Press {
		win.gate.onKey(false, keyOut{})
		return
	}
	out := routeKey(runtime.GOOS, win.km, e.Name, e.Modifiers, m)
	if out.act == actNone {
		switch warpClipKey(runtime.GOOS, e.Name, e.Modifiers, e.Name == "C" && win.hasSel(t)) {
		case actCopy:
			// Clear the selection so the next Ctrl+C interrupts again.
			win.gate.onKey(true, keyOut{act: actCopy})
			win.copySel(gtx, t)
			win.selOf(t.ID).clear()
			win.w.Invalidate()
			return
		case actPaste:
			out = keyOut{act: actPaste}
		}
	}
	win.gate.onKey(true, out)
	switch {
	case out.act != actNone:
		win.runShortcut(gtx, out.act)
	case out.data != nil:
		win.takeOver(t)
		win.benchKey(t)
		win.dropSelOnInput(t)
		win.writeInput(t, out.data)
		win.snapToBottom(t.Session)
	}
}

// runShortcut does one of kaze's own actions. The terminal and the settings page
// both use it, so a shortcut does the same wherever the keyboard is.
func (win *window) runShortcut(gtx layout.Context, a action) {
	switch a {
	case actNewTab:
		win.newTab()
	case actCloseTab:
		if win.board.open {
			win.closeBoard() // like Settings: never the session hidden behind it
		} else if win.set.shown {
			win.closeSettings()
		} else if d := win.shownDoc(); d != nil {
			win.closeDoc(d.id)
		} else if t := win.mgr.Active(); t != nil {
			win.closeTab(t.ID)
		}
	case actNextTab:
		win.cycleTab(1)
	case actPrevTab:
		win.cycleTab(-1)
	case actOpenSettings:
		win.openSettings()
	case actToggleSidebar:
		win.toggleSidebar()
	case actSidebarLeft:
		win.setSideRight(false)
	case actSidebarRight:
		win.setSideRight(true)
	case actNextWaiting:
		win.nextWaiting()
	case actPalette:
		win.togglePalette()
	case actTour:
		win.hideSettings()
		win.openTour(true)
	case actAgentsBoard:
		win.toggleBoard()
	case actSwitchAccount:
		win.flipAccount()
	case actFind:
		win.openFind()
	case actPaste:
		if v, ok := win.keyView(); ok {
			gtx.Execute(clipboard.ReadCmd{Tag: v.tag})
		}
	case actCopy:
		if win.copyDocSel(gtx) {
			return
		}
		if v, ok := win.keyView(); ok {
			win.copySel(gtx, v.tab)
		}
	}
}

// hasClipImage reports whether the clipboard holds an image.
func (win *window) hasClipImage() bool {
	if win.clipImage != nil {
		return win.clipImage()
	}
	return systemClipImage()
}

// emptyPasteKey is what the paste shortcut sends to agent when the clipboard
// has an image and no text: the agent's own image-paste key. On macOS that is
// Ctrl+V, since Cmd+V is kaze's paste. On Windows, Ctrl+V is kaze's paste too;
// Claude Code pastes an image with Alt+V there and Codex with Ctrl+V.
func emptyPasteKey(goos, agent string) string {
	switch goos {
	case "darwin":
		return "\x16"
	case "windows":
		if agent == "claude" {
			return "\x1bv"
		}
		return "\x16"
	}
	return ""
}

func (win *window) paste(t *tabs.Tab, e transfer.DataEvent, m term.Modes) {
	r := e.Open()
	b, err := io.ReadAll(io.LimitReader(r, maxPaste))
	r.Close()
	if err != nil {
		return
	}
	if len(b) == 0 {
		// No text: the clipboard may hold an image, such as a screenshot. Let
		// an agent read it with its own image-paste key. Only an agent: in a
		// plain shell, Ctrl+V makes the next key literal.
		agent := win.terms.in(t)
		if k := emptyPasteKey(runtime.GOOS, agent); k != "" && agent != "" && win.hasClipImage() {
			win.takeOver(t)
			win.writeInput(t, []byte(k))
			win.snapToBottom(t.Session)
		}
		return
	}
	win.takeOver(t)
	win.writeInput(t, input.EncodePaste(string(b), m))
	win.snapToBottom(t.Session)
}

func mouseOn(m term.Modes) bool { return m.MouseX10 || m.MouseButton || m.MouseAny }

// onPointer is pointerView for the main view.
func (win *window) onPointer(gtx layout.Context, t *tabs.Tab, e pointer.Event, m term.Modes, cw, ch int) {
	win.pointerView(gtx, win.mainView(t), e, m, cw, ch)
}

func (win *window) pointerView(gtx layout.Context, v termView, e pointer.Event, m term.Modes, cw, ch int) {
	t := v.tab
	p := e.Position.Round().Sub(v.grid.Min)
	col, row := gridCell(p, cw, ch, v.cols, v.rows)
	switch e.Kind {
	case pointer.Press:
		win.wantFocus = true
		win.dropSideEdit() // the filter keeps its text, a rename is saved
		win.w.Invalidate()
		btn := pressedButton(win.held, e.Buttons)
		first := win.held == 0
		if first && e.Buttons == pointer.ButtonPrimary && e.Modifiers.Contain(key.ModShortcut) {
			// Cmd+click (Ctrl+click on Windows) opens a link, even when the app has the mouse.
			if refs, ok := win.linkUnder(t, p, cw, ch); ok {
				win.held, win.linkClick, win.toApp, win.gestureTab = e.Buttons, true, false, t
				if render.IsWebLink(refs[0]) {
					win.open(refs[0])
				} else {
					win.openDocRefs(t, v.tag != win.termTag, refs)
				}
				return
			}
		}
		win.held = e.Buttons
		if first {
			// Shift lets the user select even when the app has the mouse.
			win.toApp = mouseOn(m) && e.Modifiers&key.ModShift == 0
			win.gestureTab = t
		}
		win.gestureCol, win.gestureRow = col, row
		if win.toApp {
			win.takeOver(t) // the app sees the click: the owner is using this shell
			win.writeInput(t, input.EncodeMouse(btn, true, e.Modifiers, col, row, false, m))
			return
		}
		if btn == 0 {
			win.selectPress(t, p, e.Time, cw, ch)
		}
	case pointer.Release:
		btn := releasedButton(win.held, e.Buttons)
		win.held = e.Buttons
		if win.held == 0 {
			win.gestureTab = nil
		}
		if win.linkClick {
			win.linkClick = win.held != 0
			return
		}
		if win.toApp {
			if mouseOn(m) {
				win.takeOver(t)
				win.writeInput(t, input.EncodeMouse(btn, false, e.Modifiers, col, row, false, m))
			}
			return
		}
		if btn == 0 {
			win.selectRelease(gtx, t)
		}
	case pointer.Cancel:
		win.held, win.toApp, win.gestureTab, win.linkClick = 0, false, nil, false
		if ts := win.sels[t.ID]; ts != nil {
			ts.end()
		}
	case pointer.Drag, pointer.Move:
		if win.linkClick {
			return
		}
		if win.toApp || e.Kind == pointer.Move {
			win.gestureCol, win.gestureRow = col, row
			if b := input.EncodeMouse(xtermButton(e.Buttons), true, e.Modifiers, col, row, true, m); b != nil {
				if e.Buttons != 0 {
					win.takeOver(t) // a drag the app sees is the owner using it; a hover is not
				}
				win.writeInput(t, b)
			}
			return
		}
		win.selectDrag(t, p, cw, ch)
	case pointer.Scroll:
		unit, perNotch := float32(120), 3 // Windows reports 120 per wheel notch
		if runtime.GOOS == "darwin" {
			unit, perNotch = float32(ch), 1 // macOS reports pixels
		}
		n := win.wheel.notches(e.Scroll.Y, unit)
		if n == 0 {
			return
		}
		if b := input.EncodeWheel(n, col, row, m); b != nil {
			win.takeOver(t) // the app is reading the wheel, so the owner is using it
			win.writeInput(t, b)
			return
		}
		if m.AltScreen {
			return // full-screen apps have no history to scroll
		}
		s := t.Session
		s.Lock()
		s.Screen().SetViewOffset(s.Screen().ViewOffset() + n*perNotch)
		s.Unlock()
		win.w.Invalidate()
	}
}

// snapToBottom returns a scrolled-back view to the live screen when the user types.
func (win *window) snapToBottom(s *term.Session) {
	s.Lock()
	moved := s.Screen().ViewOffset() > 0
	if moved {
		s.Screen().SetViewOffset(0)
	}
	s.Unlock()
	if moved {
		win.w.Invalidate()
	}
}

func (win *window) selOf(id tabs.TabID) *tabSel {
	ts := win.sels[id]
	if ts == nil {
		ts = &tabSel{}
		win.sels[id] = ts
	}
	return ts
}

// pruneSels forgets the selections of closed tabs.
func (win *window) pruneSels(list []*tabs.Tab) {
	if len(win.sels) <= len(list) {
		return
	}
	keep := make(map[tabs.TabID]*tabSel, len(list))
	for _, t := range list {
		if ts := win.sels[t.ID]; ts != nil {
			keep[t.ID] = ts
		}
	}
	win.sels = keep
}

// pointAt maps a grid pixel to an absolute point; call with the session locked.
func (win *window) pointAt(scr *screen.Screen, p image.Point, cw, ch int) render.Point {
	cols, rows := scr.Size()
	return absPoint(p, cw, ch, cols, rows, scr.ScrollbackLen()-scr.ViewOffset())
}

func (win *window) selectPress(t *tabs.Tab, p image.Point, at time.Duration, cw, ch int) {
	s := t.Session
	s.Lock()
	scr := s.Screen()
	ap := win.pointAt(scr, p, cw, ch)
	win.selOf(t.ID).begin(scr, ap, win.clicks.press(at, ap))
	s.Unlock()
	win.dragPos = p
	win.w.Invalidate()
}

func (win *window) selectDrag(t *tabs.Tab, p image.Point, cw, ch int) {
	ts := win.sels[t.ID]
	if ts == nil || !ts.dragging {
		return
	}
	s := t.Session
	s.Lock()
	ts.extend(s.Screen(), win.pointAt(s.Screen(), p, cw, ch))
	s.Unlock()
	win.dragPos = p
	win.w.Invalidate()
}

func (win *window) selectRelease(gtx layout.Context, t *tabs.Tab) {
	ts := win.sels[t.ID]
	if ts == nil || !ts.dragging {
		return
	}
	ts.end()
	if win.opt.Config.CopyOnSelect && ts.sel.Active {
		win.copySel(gtx, t)
	}
}

// autoScroll scrolls the view while a selection drag is held above or below the
// grid. It reports whether it asked for another frame.
func (win *window) autoScroll(gtx layout.Context, t *tabs.Tab, cw, ch int) bool {
	return win.autoScrollView(gtx, win.mainView(t), cw, ch)
}

func (win *window) autoScrollView(gtx layout.Context, v termView, cw, ch int) bool {
	t, rows := v.tab, v.rows
	ts := win.sels[t.ID]
	if ts == nil || !ts.dragging || win.toApp || ch <= 0 {
		return false
	}
	dir := edgeDir(win.dragPos.Y, rows*ch)
	if dir == 0 {
		return false
	}
	if gtx.Now.Sub(win.scrolledAt) >= autoScrollEvery {
		win.scrolledAt = gtx.Now
		s := t.Session
		s.Lock()
		scr := s.Screen()
		if !scr.OnAltScreen() { // full-screen apps have no history to scroll
			scr.SetViewOffset(scr.ViewOffset() - dir)
			ts.extend(scr, win.pointAt(scr, win.dragPos, cw, ch))
		}
		s.Unlock()
	}
	gtx.Execute(op.InvalidateCmd{At: win.scrolledAt.Add(autoScrollEvery)})
	return true
}

// checkSel drops or shifts the active tab's selection when the screen moved
// under it, and returns what to draw.
func (win *window) checkSel(t *tabs.Tab) render.Selection {
	ts := win.sels[t.ID]
	if ts == nil {
		return render.Selection{}
	}
	t.Session.Lock()
	ts.check(t.Session.Screen())
	t.Session.Unlock()
	return ts.sel
}

func (win *window) copySel(gtx layout.Context, t *tabs.Tab) {
	ts := win.sels[t.ID]
	if ts == nil || !ts.sel.Active {
		return
	}
	t.Session.Lock()
	text := render.SelectedText(t.Session.Screen(), ts.sel)
	t.Session.Unlock()
	win.writeClipboard(gtx, text)
}

// writeClipboard copies text, unless it is empty.
func (win *window) writeClipboard(gtx layout.Context, text string) {
	if text == "" {
		return
	}
	if win.toClipboard != nil {
		win.toClipboard(text)
		return
	}
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
}

// openFirst opens the first tab with the warnings written in before the shell
// starts. When the configured shell fails and def is set, it retries with def
// and adds a warning that says so.
func openFirst(m *tabs.Manager, shell *[]string, def, warns []string, dir string) (*tabs.Tab, string, error) {
	prefeed := func(w []string) func(*term.Session) {
		return func(s *term.Session) { injectWarnings(s, w) }
	}
	t, err := m.NewOpts(tabs.StartOpts{Dir: dir, Prefeed: prefeed(warns)})
	if err == nil || len(def) == 0 || slices.Equal(*shell, def) {
		return t, "", err
	}
	warn := fmt.Sprintf("shell %q failed: %v; using the default shell", strings.Join(*shell, " "), err)
	*shell = def
	t, err = m.NewOpts(tabs.StartOpts{Dir: dir, Prefeed: prefeed(append(slices.Clip(warns), warn))})
	if err != nil {
		err = fmt.Errorf("%s; the default shell failed too: %w", warn, err)
	}
	return t, warn, err
}

// noticeWake is when the status-bar notice expires, if one is showing; an expired one is dropped.
func (win *window) noticeWake(now time.Time) (time.Time, bool) {
	if win.notice != "" && !now.Before(win.noticeUntil) {
		win.notice = ""
	}
	return win.noticeUntil, win.notice != ""
}

// endGesture ends a held mouse gesture when the tab changes under it: an app
// that saw the press gets its release, and a selection drag stops, so the
// release landing on another tab can't leave either one stuck.
func (win *window) endGesture() {
	if g := win.gestureTab; g != nil {
		if win.toApp {
			m := modes(g.Session)
			for _, b := range []pointer.Buttons{pointer.ButtonPrimary, pointer.ButtonTertiary, pointer.ButtonSecondary} {
				if win.held.Contain(b) {
					g.Session.Write(input.EncodeMouse(xtermButton(b), false, 0, win.gestureCol, win.gestureRow, false, m))
				}
			}
		}
		if ts := win.sels[g.ID]; ts != nil {
			ts.end()
		}
	}
	win.held, win.toApp, win.gestureTab, win.linkClick = 0, false, nil, false
}

// keyTab is the tab that has the keyboard: the docked member with it, else
// the shown tab.
func (win *window) keyTab() *tabs.Tab {
	if win.dockMemberKeys() {
		if v, ok := win.dockMemberView(); ok {
			return v.tab
		}
	}
	return win.shownTab()
}
