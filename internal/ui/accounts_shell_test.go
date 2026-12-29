//go:build unix

package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/accounts"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/ptyx"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// A real shell in a real pty and a stand-in for Claude: the chat moves to the other
// account and back, and each Claude starts only after the last one is gone.
func TestSwitchInARealShell(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	f := accountsWindow(t)
	bin, log := filepath.Join(f.home, "bin"), filepath.Join(f.home, "log")
	os.MkdirAll(bin, 0o700)
	// It logs how it was started, then becomes a process named claude that Ctrl+C ends.
	script := "#!" + bash + "\necho \"${CLAUDE_CONFIG_DIR:-main} $*\" >> '" + log + "'\nexec -a claude sleep 30\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	f.opt.Shell = []string{bash}
	f.accts.front = nil // the real one
	f.probe = defaultProbe()
	f.mgr.CloseAll()
	f.mgr = tabs.NewManagerWithArgv(func(_, env []string, dir string) (ptyx.Session, error) {
		return ptyx.Start([]string{bash, "--norc", "--noprofile", "-i"}, 80, 24, append(env, "PATH="+bin+":"+os.Getenv("PATH")), f.home)
	}, 80, 24, nil)
	f.mgr.SetEnv(f.accountEnv)
	f.liveMgr.Store(f.mgr)
	t.Cleanup(f.mgr.CloseAll)
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(15 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s never happened; notice %q", what, f.notice)
			}
			f.now = time.Now().Add(time.Minute) // past every settling pause
			f.switchTick(f.now)
		}
	}
	started := func(n int) func() bool {
		return func() bool {
			b, _ := os.ReadFile(log)
			return strings.Count(string(b), "\n") == n
		}
	}
	tb, err := f.mgr.New()
	if err != nil {
		t.Fatal(err)
	}
	f.publishControl()
	until("the prompt", func() bool { return f.frontOf(tb) == frontShell })
	tb.Session.Submit([]byte("claude\r"))
	running := func() bool { return f.frontOf(tb) == frontClaude }
	until("the first Claude", started(1))
	until("the first Claude in front", running)
	f.hook(tb, notify.KindSession, accounts.DefaultDir)

	f.pickAccount(f.work)
	until("Claude on Work", started(2))
	until("Claude on Work in front", running)
	f.hook(tb, notify.KindSession, f.accts.store.Dir(f.work))
	f.pickAccount(accounts.Main)
	until("Claude back on Personal", started(3))

	b, _ := os.ReadFile(log)
	want := "main \n" + f.accts.store.Dir(f.work) + " --resume " + chatID + "\nmain --resume " + chatID + "\n"
	if string(b) != want {
		t.Fatalf("got\n%swant\n%s", b, want)
	}
}
