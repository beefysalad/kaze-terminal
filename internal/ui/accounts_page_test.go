package ui

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"

	"github.com/beefysalad/kaze-terminal/internal/accounts"
	"github.com/beefysalad/kaze-terminal/internal/notify"
)

type fakeAsker struct {
	mu     sync.Mutex
	logins map[string]accounts.Login
	fail   error
	out    []string
}

func (a *fakeAsker) Status(_ context.Context, _, _ []string, id string) (accounts.Login, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.logins[id], nil
}

func (a *fakeAsker) SignOut(_ context.Context, _, _ []string, id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.out = append(a.out, id)
	return a.fail
}

// posted applies what the page's goroutines posted until done.
func (f *acctFixture) posted(done func() bool) {
	f.t.Helper()
	for end := time.Now().Add(3 * time.Second); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			f.t.Fatal("no answer")
		}
		f.drainUpdates()
	}
}

func (f *acctFixture) rowOf(label string) settingRow {
	f.t.Helper()
	for _, r := range f.accountRows() {
		if r.label == label {
			return r
		}
	}
	f.t.Fatalf("no row %q", label)
	return settingRow{}
}

func hasCtrl(r settingRow, id string) bool {
	return slices.ContainsFunc(r.ctrls, func(c ctrl) bool { return c.id == id })
}

func TestAccountRowsShowTheLogins(t *testing.T) {
	f := accountsWindow(t)
	ask := &fakeAsker{logins: map[string]accounts.Login{accounts.Main: {SignedIn: true, Email: "me@x", Org: "1"}}}
	f.accts.page.ask = ask
	load := func() {
		f.loadAccounts()
		f.posted(func() bool { return len(f.accts.page.logins) == 2 })
	}
	load()
	for _, r := range f.accountRows() {
		if r.icon != "" && !iconNames[r.icon] {
			t.Errorf("icon %q is never drawn", r.icon)
		}
	}
	if !iconNames[palActionIcons["switch_account"]] {
		t.Error("the palette's icon is never drawn")
	}
	if r := f.rowOf("Personal"); r.pill != "Signed in" || r.hint != "me@x" || hasCtrl(r, "account_remove") {
		t.Errorf("%+v", r)
	}
	if r := f.rowOf("Work"); r.pill != "Signed out" || !hasCtrl(r, "account_sign_in") || !hasCtrl(r, "account_remove") {
		t.Errorf("%+v", r)
	}
	ask.logins[f.work] = ask.logins[accounts.Main]
	load()
	if r := f.rowOf("Work"); r.pill != "Same login" || !strings.Contains(r.hint, "same Claude account as Personal") || !hasCtrl(r, "account_sign_in") {
		t.Errorf("%+v", r)
	}
}

func TestAddingAnAccountOpensItsSignIn(t *testing.T) {
	f := accountsWindow(t)
	f.accts.page.ask = &fakeAsker{}
	f.accts.page.add = "Client"
	f.accountsAct("account_add", 0)
	list := f.accts.store.List()
	if len(list) != 3 || list[2].Name != "Client" || f.accts.page.add != "" {
		t.Fatalf("%+v", list)
	}
	tb := f.mgr.Active()
	if f.configDir(0) != f.accts.store.Dir(list[2].ID) {
		t.Fatalf("the sign-in tab got %q", f.configDir(0))
	}
	p := ptyOf(f.st, 0)
	f.prompt(tb, p)
	f.launchTick(f.wsNow())
	waitSent(t, p, "claude auth login\r")
	if f.accts.store.Picked() != accounts.Main {
		t.Fatal("adding is not picking")
	}
}

func TestRemovingAnAccountSignsOutFirst(t *testing.T) {
	f := accountsWindow(t)
	ask := &fakeAsker{fail: errors.New("offline")}
	f.accts.page.ask = ask
	dir := f.accts.store.Dir(f.work)
	remove := func() {
		f.accountsAct("account_remove", 1)
		if f.accountsDialog() == nil {
			t.Fatal("no question first")
		}
		f.accountsAct("account_remove_yes", 0)
		f.posted(func() bool { return f.accts.page.busy == "" })
	}
	remove()
	if _, err := os.Stat(dir); err != nil || !f.accts.several() {
		t.Fatal("removed without signing out")
	}
	f.wantNotice("offline")
	ask.fail = nil
	remove()
	if _, err := os.Stat(dir); !os.IsNotExist(err) || f.accts.several() || !slices.Equal(ask.out, []string{f.work, f.work}) {
		t.Fatalf("%v %v", err, ask.out)
	}
	if _, err := os.Stat(f.chat); err != nil {
		t.Fatal("the chat is gone")
	}
	for _, a := range f.km {
		if a == actSwitchAccount {
			t.Fatal("the shortcut stayed with one account")
		}
	}
}

// Typing a name shows at once, is not written for each letter on the UI goroutine,
// and is not lost when Kaze closes right after.
func TestRenamingAnAccountIsSavedByTheTimeKazeCloses(t *testing.T) {
	f := accountsWindow(t)
	f.accts.page.ask = &fakeAsker{}
	f.loadAccounts()
	was, err := os.ReadFile(f.accts.store.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"C", "Cl", "Client"} {
		for _, r := range f.accountRows() {
			for _, c := range r.ctrls {
				if c.id == "account_name_"+f.work {
					c.set(name)
				}
			}
		}
	}
	if f.accts.store.Name(f.work) != "Client" {
		t.Fatal("the name does not show")
	}
	if now, _ := os.ReadFile(f.accts.store.Path); string(now) != string(was) {
		t.Fatal("written while typing")
	}
	f.shutdown()
	if now, _ := os.ReadFile(f.accts.store.Path); !strings.Contains(string(now), `"Client"`) {
		t.Fatal("the name is lost")
	}
}

// The question must be true: what is not shared is named, kept, and its place said.
func TestRemovingSaysWhatIsKeptAndWhere(t *testing.T) {
	f := accountsWindow(t)
	f.accts.page.ask = &fakeAsker{}
	f.accountsAct("account_remove", 1)
	if text := strings.Join(f.accountsDialog().lines, " "); !strings.Contains(text, "prompt history") || strings.Contains(text, "Not shared") || !strings.Contains(text, "login") {
		t.Fatal(text)
	}
	f.accountsAct("dialog_cancel", 0)

	link := filepath.Join(f.accts.store.Dir(f.work), "projects")
	os.Remove(link)
	os.MkdirAll(filepath.Join(link, "p"), 0o700)
	if err := os.WriteFile(filepath.Join(link, "p", "x.jsonl"), []byte("only here"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.loadAccounts()
	if r := f.rowOf("Work"); !strings.Contains(r.hint, "Not shared: projects") {
		t.Fatal(r.hint)
	}
	f.accountsAct("account_remove", 1)
	text := strings.Join(f.accountsDialog().lines, " ")
	if !strings.Contains(text, "Not shared, so moved") || !strings.Contains(text, "projects") || !strings.Contains(text, "claude-accounts-kept") {
		t.Fatal(text)
	}
	f.accountsAct("account_remove_yes", 0)
	f.posted(func() bool { return f.accts.page.busy == "" })
	f.wantNotice("claude-accounts-kept")
	got, _ := filepath.Glob(filepath.Join(f.accts.store.Kept(), "Work-*", "projects", "p", "x.jsonl"))
	if len(got) != 1 {
		t.Fatal("the chat is gone")
	}
}

func TestAnAccountInUseIsNotRemoved(t *testing.T) {
	f := accountsWindow(t)
	f.accts.page.ask = &fakeAsker{}
	f.pickAccount(f.work)
	f.open()
	f.accountsAct("account_remove", 1)
	if f.accountsDialog() != nil {
		t.Fatal("offered to remove an account in use")
	}
	f.wantNotice("in use")
}

func TestWithOneAccountOnlyTheSetupShows(t *testing.T) {
	f := accountsWindow(t)
	f.accts.store.Delete(f.work)
	f.accountsChanged()
	f.open()
	if rows := f.accountRows(); len(rows) != 2 || !hasCtrl(rows[1], "account_add") {
		t.Fatalf("%+v", rows)
	}
	if m := f.statusModel(f.now); m.Account != "" || shown(statusAt(m, 1600), grpAccount) {
		t.Fatal("the bar shows an account")
	}
	if hasWorkerAction(f.palActions(), "Switch Claude account") {
		t.Fatal("the palette offers a switch")
	}
	f.accts.store = nil // as on Windows
	if f.accountRows() != nil {
		t.Fatal("rows without the feature")
	}
}

func TestStatusBarNamesTheAccount(t *testing.T) {
	f := accountsWindow(t)
	tb, _ := f.claude()
	if got := f.statusModel(f.now).Account; got != "Personal" {
		t.Fatal(got)
	}
	f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
	f.pickAccount(f.work)
	if got := f.statusModel(f.now).Account; got != "Personal, then Work" {
		t.Fatal(got)
	}
	f.hook(tb, notify.KindDone, accounts.DefaultDir)
	f.tick(time.Minute)
	if got := f.statusModel(f.now).Account; got != "Changing to Work" {
		t.Fatal(got)
	}
	m := busyModel()
	m.Account = "A rather long account name"
	m.AccountShort = shortName(m.Account)
	if l := statusAt(m, 1700); l.AccountText != m.Account {
		t.Fatal(l.AccountText)
	}
	short := false
	for w := 1700; w >= 400; w -= 10 {
		l := statusAt(m, w)
		short = short || l.AccountText == "A rather l…"
		for g, r := range l.Groups {
			if r.Min.X < 0 || r.Max.X > w {
				t.Fatalf("%dpx: %v outside the bar at %v", w, g, r)
			}
		}
	}
	if !short {
		t.Fatal("never shortened")
	}
}

func TestAccountPopover(t *testing.T) {
	f := accountsWindow(t)
	f.opt.Config.Motion = "off"
	f.usageFor(f.work).FiveHour = &notify.Window{Pct: 12, Resets: 1 << 40}
	if got := f.accountUsageText(f.work, f.now); !strings.Contains(got, "12%") {
		t.Fatal(got)
	}
	_, p := f.open()
	var r input.Router
	draw := func() { sideFrame(t, f.window, &r); sideFrame(t, f.window, &r) }
	draw()
	clickAt(t, f.window, &r, centre(f.statusRect(grpAccount)))
	pop := &f.accts.pop
	if !pop.open || len(pop.rows) != 2 {
		t.Fatalf("%+v", pop)
	}
	clickAt(t, f.window, &r, centre(pop.rows[1]))
	if pop.open || f.accts.store.Picked() != f.work {
		t.Fatal("a click did not pick")
	}
	sentSoon(t, p, "export CLAUDE_CONFIG_DIR=")

	f.toggleAccountPopover()
	draw()
	if pop.sel != 1 {
		t.Fatal("the list does not start on the tab's account")
	}
	r.Queue(key.Event{Name: key.NameUpArrow, State: key.Press}, key.Event{Name: key.NameReturn, State: key.Press})
	draw()
	if pop.open || f.accts.store.Picked() != accounts.Main {
		t.Fatalf("the keyboard did not pick: %+v", pop)
	}
	sentSoon(t, p, "unset CLAUDE_CONFIG_DIR\r")
	if strings.Contains(p.sent(), "\r\r") || strings.Contains(p.sent(), "\x1b[A") {
		t.Fatalf("the list's keys reached the shell: %q", p.sent())
	}

	f.toggleAccountPopover()
	draw()
	clickAt(t, f.window, &r, image.Pt(300, 200))
	if pop.open {
		t.Fatal("a click outside did not close it")
	}
	f.accts.page.ask = &fakeAsker{}
	f.toggleAccountPopover()
	draw()
	clickAt(t, f.window, &r, centre(pop.manage))
	if !f.set.shown || pop.open {
		t.Fatal("Manage accounts did not open Settings")
	}
}
