package ui

import (
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"github.com/beefysalad/kaze-terminal/internal/accounts"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/profiles"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/workspaces"
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProfileSwitchLine(t *testing.T) {
	dir := t.TempDir()
	s := accounts.New(dir, dir)
	s.Isolated = true
	line, err := accountLine(workspaces.ShellPOSIX, s, accounts.Main)
	if err != nil || !strings.Contains(line, filepath.Join(dir, ".claude")) {
		t.Fatal(line, err)
	}
}
func TestProfileVisibility(t *testing.T) {
	p := profileWindows{}
	if err := p.reserve(profiles.Personal); err != nil {
		t.Fatal(err)
	}
	if err := p.reserve(profiles.Personal); err == nil {
		t.Fatal("duplicate")
	}
	if err := p.reserve("work"); err != nil {
		t.Fatal(err)
	}
	if !p.show("work", profiles.Personal) || p.visible(profiles.Personal) {
		t.Fatal("source still visible")
	}
	if p.show("work", "other") {
		t.Fatal("existing window must be focused")
	}
	if !p.show(profiles.Personal, "") || !p.visible("work") {
		t.Fatal("expected two windows")
	}
}
func TestProfileSettings(t *testing.T) {
	root := t.TempDir()
	r, err := profiles.Open(filepath.Join(root, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	g := &profileWindows{registry: r}
	g.reserve(profiles.Personal)
	w := &window{opt: Options{profile: g.live[profiles.Personal]}, home: root}
	if w.profileName() != "" {
		t.Fatal("single profile should be hidden")
	}
	w.profileAct("profile.new", 0)
	if len(w.profileRows()) < 3 {
		t.Fatal("no editor")
	}
	w.profiles.draft.name = "Work"
	w.profiles.draft.dir = filepath.Join(root, "missing")
	w.profileAct("profile.save", 0)
	if w.profiles.draft.err == "" || len(r.List()) != 1 {
		t.Fatal("invalid directory persisted")
	}
	if _, err = r.Create("Work", 1, nil); err != nil {
		t.Fatal(err)
	}
	if w.profileName() != "Personal" {
		t.Fatal("missing switcher")
	}
	w.side.mode = sideFull
	if w.titleLabel() != titleWord {
		t.Fatal("title repeats the switcher name")
	}
	w.side.mode = sideHidden
	if w.titleLabel() != "Personal" {
		t.Fatal("hidden sidebar lost the profile name")
	}
}
func TestProfileProviderInheritance(t *testing.T) {
	root := t.TempDir()
	p, err := profiles.LoadProviders(root)
	if err != nil {
		t.Fatal(err)
	}
	w := &window{}
	w.profiles.accounts = p
	if err = p.Add("codex", "Second"); err != nil {
		t.Fatal(err)
	}
	env := w.accountEnv(1, tabs.StartOpts{}, nil)
	if err = p.Pick("codex", "main"); err != nil {
		t.Fatal(err)
	}
	worker := w.accountEnv(2, tabs.StartOpts{Parent: 1}, nil)
	if len(env) == 0 || strings.Join(env, " ") != strings.Join(worker, " ") {
		t.Fatal(env, worker)
	}
	if newEnv := w.accountEnv(3, tabs.StartOpts{}, nil); len(newEnv) != 0 {
		t.Fatal(newEnv)
	}
}
func TestProfileSidebarRoute(t *testing.T) {
	w, _ := sideWindow(t, false)
	openIn(t, w, "")
	r, err := profiles.Open(filepath.Join(t.TempDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	g := &profileWindows{registry: r}
	g.reserve(profiles.Personal)
	w.opt.profile = g.live[profiles.Personal]
	if _, err = r.Create("Work", 1, nil); err != nil {
		t.Fatal(err)
	}
	var router input.Router
	frame := func() { frameWith(t, w, &router, time.Now()) }
	frame()
	if w.profiles.anchor.Empty() {
		t.Fatal("missing switcher")
	}
	click := func(rect image.Rectangle) {
		pos := center(rect)
		router.Queue(pressAt(pos), pointer.Event{Kind: pointer.Release, Position: pos})
		frame()
		frame()
	}
	click(w.profiles.anchor)
	if len(w.profiles.rows) != 4 {
		t.Fatal("switcher did not open")
	}
	click(w.profiles.rows[2])
	if !w.set.shown || w.profiles.draft == nil || len(controlsOf(w, "profile.name")) == 0 {
		t.Fatal("missing create form")
	}
}
func TestProfileAlertPrivacy(t *testing.T) {
	w, f := notificationWindow(t)
	id := w.mgr.Tabs()[1].ID
	w.system.profileName = func() string { return "Work" }
	w.onNotify(notify.Msg{Tab: int(id), Kind: notify.KindNeeds, Reason: "private project"})
	w.system.flush()
	if len(f.posts) != 1 || f.posts[0].Title != "Work" || strings.Contains(f.posts[0].Body, "private") || f.posts[0].Context != "" {
		t.Fatal(f.posts)
	}
}
func TestProfileCloseVisibleWithHidden(t *testing.T) {
	g := &profileWindows{done: make(chan error, 1)}
	for _, id := range []string{"one", "two", "three"} {
		g.reserve(id)
		g.live[id].ready = true
	}
	g.live["one"].visible = true
	g.live["two"].visible = true
	g.closed(g.live["one"], nil)
	if g.live["three"].closing {
		t.Fatal("closing one of two visible windows stopped hidden work")
	}
	g.closed(g.live["two"], nil)
	if !g.live["three"].closing {
		t.Fatal("last visible window left an orphan")
	}
	g.closed(g.live["three"], nil)
	select {
	case <-g.done:
	default:
		t.Fatal("shutdown did not complete")
	}
}
func TestProfileGeometryHandoff(t *testing.T) {
	g := &profileWindows{}
	g.reserve("a")
	g.reserve("b")
	g.live["a"].visible = true
	g.live["a"].handle.Store(73)
	g.show("b", "a")
	if g.live["b"].match != 73 {
		t.Fatal("same-window switch lost the source frame")
	}
	g.show("a", "")
	if g.live["a"].match != 0 {
		t.Fatal("new window took the other frame")
	}
}
