package profiles

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDockProfileFindsToolsWithoutPersonalStartup(t *testing.T) {
	home, work := t.TempDir(), filepath.Join(t.TempDir(), "Work profile")
	t.Setenv("HOME", home)
	for name, body := range map[string]string{
		".local/bin/claude":                     "#!/bin/sh\necho claude",
		".nvm/alias/default":                    "22.20.0\n",
		".nvm/versions/node/v22.20.0/bin/codex": "#!/bin/sh\necho codex",
		".zshrc":                                "export PERSONAL_SECRET=leaked",
	} {
		p := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(work, 0700); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"-ic", "-lic"} {
		cmd := exec.Command("/bin/zsh", mode, `whence -pa claude codex
print -r -- "$HOME|$CLAUDE_CONFIG_DIR|$CODEX_HOME|${PERSONAL_SECRET-unset}"`)
		cmd.Env = Environment(work, []string{"HOME=" + home, "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "PERSONAL_SECRET=leaked"})
		got, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("zsh %s: %v: %s", mode, err, got)
		}
		lines := strings.Split(string(got), "\n")
		for _, want := range []string{
			home + "/.local/bin/claude",
			home + "/.nvm/versions/node/v22.20.0/bin/codex",
			work + "|" + work + "/.claude|" + work + "/.codex|unset",
		} {
			if !slices.Contains(lines, want) {
				t.Errorf("zsh %s: missing %q in %s", mode, want, got)
			}
		}
	}
}
