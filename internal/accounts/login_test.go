//go:build unix

package accounts

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeClaude keeps "signed in" as a file in its folder, and is noisy like an rc file.
func fakeClaude(t *testing.T, s *Store, script string) []string {
	t.Helper()
	bin := filepath.Join(s.Home, "bin")
	write(t, filepath.Join(bin, "claude"), "#!/bin/sh\nd=${CLAUDE_CONFIG_DIR:-$HOME/.claude}\necho \"$2 $d\" >> \"$HOME/log\"\necho hello from rc\n"+script)
	os.Chmod(filepath.Join(bin, "claude"), 0o755)
	// A login shell may reset PATH; .profile puts it back, as the owner's does.
	write(t, filepath.Join(s.Home, ".profile"), "PATH="+bin+":/usr/bin:/bin\n")
	return []string{"HOME=" + s.Home, "PATH=" + bin + ":/usr/bin:/bin"}
}

const working = `case $2 in
status) if [ -f "$d/in" ]; then echo '{"loggedIn": true, "email": "a@b.c", "orgId": "o"}'; else echo '{"loggedIn": false}'; exit 1; fi;;
logout) rm "$d/in";;
esac
`

func TestSignOutAsksClaude(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	env := fakeClaude(t, s, working)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	sh := []string{"/bin/sh"}
	write(t, filepath.Join(s.Home, ".claude", "in"), "")
	write(t, filepath.Join(s.Dir(a.ID), "in"), "")
	l, err := s.Status(ctx, sh, env, a.ID)
	if err != nil || !l.SignedIn || l.Email != "a@b.c" {
		t.Fatalf("%+v %v", l, err)
	}
	if err := s.SignOut(ctx, sh, env, a.ID); err != nil {
		t.Fatal(err)
	}
	if l, err := s.Status(ctx, sh, env, a.ID); err != nil || l.SignedIn {
		t.Fatalf("%+v %v", l, err)
	}
	if l, err := s.Status(ctx, sh, env, Main); err != nil || !l.SignedIn {
		t.Fatalf("the main account: %+v %v", l, err)
	}
	if s.SignOut(ctx, sh, env, Main) == nil {
		t.Fatal("signed the main account out")
	}
	if log := read(t, filepath.Join(s.Home, "log")); strings.Contains(log, "logout "+s.Home+"/.claude\n") {
		t.Fatal(log)
	}
}

func TestSignOutThatFailsIsAnError(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for name, script := range map[string]string{
		"stays in": `[ $2 = status ] && echo '{"loggedIn": true}'`, "no answer": "exit 3",
	} {
		if err := s.SignOut(ctx, []string{"/bin/sh"}, fakeClaude(t, s, script), a.ID); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestSameLogin(t *testing.T) {
	a := Login{SignedIn: true, Email: "a", Org: "1"}
	if !a.Same(a) || a.Same(Login{SignedIn: true, Email: "a", Org: "2"}) || a.Same(Login{Email: "a", Org: "1"}) || (Login{SignedIn: true}).Same(Login{SignedIn: true}) {
		t.Fatal("wrong")
	}
}
