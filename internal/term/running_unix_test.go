//go:build unix

package term_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/ptyx"
	"github.com/beefysalad/kaze-terminal/internal/term"
)

// Real shells in a real pty: one that marks its prompts, and one that does not but
// runs a nested shell that does.
func TestRunningInARealShell(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	dir := t.TempDir()
	for name, text := range map[string]string{
		"rc":     `PS1='\[\e]133;A\a\]$ '` + "\n",
		"ask.sh": "read -r answer\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// TERM is set as in a tab: without one, the bash of macOS prints its prompt twice.
	start := func(args ...string) *term.Session {
		t.Helper()
		p, err := ptyx.Start(append([]string{bash}, args...), 80, 24, append(os.Environ(), "HISTFILE=", "TERM=xterm-256color"), dir)
		if err != nil {
			t.Fatal(err)
		}
		s := term.NewSession(p, 80, 24, nil)
		t.Cleanup(s.Close)
		return s
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s never happened", what)
			}
		}
	}
	marks := func(s *term.Session, n uint64) func() bool {
		return func() bool { return s.Applier().PromptSeq() == n }
	}

	s := start("--rcfile", "rc", "-i")
	until("the prompt", marks(s, 1))
	s.Submit([]byte("source ./ask.sh\r"))
	time.Sleep(100 * time.Millisecond)
	if !s.Running() {
		t.Fatal("a script that waits for an answer looks like a prompt")
	}
	s.Submit([]byte("yes\r"))
	until("the next prompt", marks(s, 2))
	if s.Running() {
		t.Fatal("a prompt looks like a running command")
	}

	s = start("--norc", "--noprofile", "-i")
	s.Submit([]byte("'" + bash + "' --rcfile rc -i\r"))
	until("the nested prompt", marks(s, 1))
	s.Submit([]byte{4}) // Ctrl+D
	until("the outer shell", func() bool { return s.Foreground() == s.RootPID() })
	s.Submit([]byte("true\r"))
	time.Sleep(100 * time.Millisecond)
	if s.Running() {
		t.Fatal("a nested shell's mark counted for the shell that marks nothing")
	}
}
