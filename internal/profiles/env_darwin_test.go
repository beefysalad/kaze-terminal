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

func TestSharedPrompt(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Pat's Home")
	work := t.TempDir()
	t.Setenv("HOME", home)
	write := func(name, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(home, ".zshrc"), "export PERSONAL_SECRET=leaked\n")
	write(filepath.Join(home, ".oh-my-zsh/oh-my-zsh.sh"), `omz_custom=$ZSH_CUSTOM`)
	write(filepath.Join(home, ".oh-my-zsh/custom/themes/powerlevel10k/powerlevel10k.zsh-theme"), "theme=p10k")
	settings := filepath.Join(home, ".p10k.zsh")
	write(settings, "style=first")
	target := filepath.Join(work, ".zshrc")
	ensure := func() {
		t.Helper()
		if err := EnsurePrompt(work); err != nil {
			t.Fatal(err)
		}
	}
	ensure()
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("inactive theme installed")
	}
	write(filepath.Join(home, ".zshrc"), "ZSH_THEME=\"powerlevel10k/powerlevel10k\"\nexport PERSONAL_SECRET=leaked\n")
	ensure()
	for _, style := range []string{"first", "second"} {
		write(settings, "style="+style)
		cmd := exec.Command("/bin/zsh", "-lic", `print -r -- "$theme|$style|$omz_custom|$HISTFILE|$ZSH_CACHE_DIR|${PERSONAL_SECRET-unset}"`)
		cmd.Env = Environment(work, []string{"PATH=/usr/bin:/bin"})
		got, err := cmd.CombinedOutput()
		want := "p10k|" + style + "|" + work + "/.oh-my-zsh/custom|" + work + "/.zsh_history|" + work + "/.cache/oh-my-zsh|unset"
		if err != nil || !strings.Contains(string(got), want) {
			t.Fatalf("%v: %s", err, got)
		}
	}
	write(target, "# my own prompt")
	ensure()
	if got, err := os.ReadFile(target); err != nil || string(got) != "# my own prompt" {
		t.Fatal("custom prompt overwritten")
	}
}
