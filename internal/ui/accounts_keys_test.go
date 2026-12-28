package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/beefysalad/kaze-terminal/internal/input"
)

// keysAccounts is a window with one account, its config.toml holding body and
// its shortcuts loaded from it, as at start-up.
func keysAccounts(t *testing.T, body string) (*acctFixture, []string) {
	t.Helper()
	t.Cleanup(func() {
		km, _ := buildKeymap(runtime.GOOS, nil)
		input.SetReserved(runtime.GOOS, km.shortcuts())
	})
	f := accountsWindow(t)
	if _, err := f.accts.store.Delete(f.work); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(f.cfgPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	warns, err := f.loadKeys()
	if err != nil {
		t.Fatal(err)
	}
	return f, warns
}

// wantKeys checks what sc runs and which keys the palette and Settings show for
// the switch ("" for none).
func (f *acctFixture) wantKeys(when string, sc input.Shortcut, a action, shown string) {
	f.t.Helper()
	if got := f.km[sc]; got != a {
		f.t.Errorf("%s: %v runs %v, want %v", when, sc, got, a)
	}
	if got := f.keyText("switch_account"); got != shown {
		f.t.Errorf("%s: the switch shows %q, want %q", when, got, shown)
	}
	if got, want := input.IsReserved(sc.Name, sc.Mods, runtime.GOOS), a != actNone; got != want {
		f.t.Errorf("%s: %v reserved %v, want %v", when, sc, got, want)
	}
	for _, p := range f.palActions() {
		if p.Act == actSwitchAccount && strings.Join(p.Keys, "+") != shown {
			f.t.Errorf("%s: the palette shows %q, want %q", when, p.Keys, shown)
		}
	}
}

func TestSwitchKeysComeAndGoWithTheSecondAccount(t *testing.T) {
	f, warns := keysAccounts(t, "")
	def := defaultOf("switch_account")
	if len(warns) != 0 {
		t.Fatalf("warns %q", warns)
	}
	f.wantKeys("one account", def, actNone, "")
	id := f.add("Work")
	f.accountsChanged()
	f.wantKeys("two accounts", def, actSwitchAccount, formatShortcut(runtime.GOOS, def))
	if _, err := f.accts.store.Delete(id); err != nil {
		t.Fatal(err)
	}
	f.accountsChanged()
	f.wantKeys("removed again", def, actNone, "")
}

func TestASecondAccountLeavesTheOwnersKeysAlone(t *testing.T) {
	def := defaultOf("switch_account")
	u, _ := shortcutText(def)
	f, warns := keysAccounts(t, "[keys]\nfind = \""+u+"\"\n")
	if len(warns) != 0 {
		t.Fatalf("warned about a feature that is off: %q", warns)
	}
	f.wantKeys("one account", def, actFind, "")
	id := f.add("Work")
	f.accountsChanged()
	f.wantKeys("two accounts", def, actFind, "")
	if warns, err := f.loadKeys(); err != nil || len(warns) != 0 { // a restart or a save
		t.Fatalf("%v %q", err, warns)
	}
	f.wantKeys("reloaded", def, actFind, "")
	if !hasWorkerAction(f.palActions(), "Switch Claude account") {
		t.Error("the palette lost the switch")
	}

	// Its row in Settings asks before it takes the keys back.
	f.resetKey("switch_account")
	if m := f.set.keyMsg; m.kind != msgClash || m.other != "find" {
		t.Fatalf("no question: %+v", m)
	}
	f.set.keyMsg = keyMessage{}
	if _, err := f.accts.store.Delete(id); err != nil {
		t.Fatal(err)
	}
	f.accountsChanged()
	f.wantKeys("removed again", def, actFind, "")
}

func TestTheOwnersSwitchKeysWaitForASecondAccount(t *testing.T) {
	f, warns := keysAccounts(t, "[keys]\nswitch_account = \"ctrl+alt+s\"\n")
	own, _ := parseShortcut("ctrl+alt+s")
	if len(warns) != 0 {
		t.Fatalf("warns %q", warns)
	}
	f.wantKeys("one account", own, actNone, "")
	// While the switch is off its keys are free on the Shortcuts page.
	f.keyPressed("find", own)
	if m := f.set.keyMsg; m.kind != msgNone {
		t.Fatalf("a question about a hidden action: %+v", m)
	}
	f.wantKeys("find took them", own, actFind, "")
	f.add("Work")
	f.accountsChanged()
	f.wantKeys("two accounts", own, actFind, formatShortcut(runtime.GOOS, defaultOf("switch_account")))
	f.keyPressed("find", defaultOf("find"))
	f.wantKeys("find gave them back", own, actSwitchAccount, formatShortcut(runtime.GOOS, own))
}

// Windows, and any system where the feature is off: no store at all.
func TestTheSwitchKeysAreFreeWithoutTheFeature(t *testing.T) {
	win := keysWindow(t, "")
	if win.accts.store != nil {
		t.Fatal("this window has accounts")
	}
	def := defaultOf("switch_account")
	if warns, err := win.loadKeys(); err != nil || len(warns) != 0 || win.km[def] != actNone || win.keyText("switch_account") != "" {
		t.Fatalf("%v %q %v %q", err, warns, win.km[def], win.keyText("switch_account"))
	}
	win.keyPressed("find", def)
	if m := win.set.keyMsg; m.kind != msgNone || win.km[def] != actFind {
		t.Fatalf("%+v, the keys run %v", m, win.km[def])
	}
	if warns, err := win.loadKeys(); err != nil || len(warns) != 0 || win.km[def] != actFind {
		t.Fatalf("reloaded: %v %q %v", err, warns, win.km[def])
	}
}
