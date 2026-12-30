package profiles

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Only recognize a literal theme selection. Never run the OS user's .zshrc
// in another profile, even to ask it which theme is active.
var powerlevelTheme = regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?ZSH_THEME=(?:"powerlevel10k/powerlevel10k"|'powerlevel10k/powerlevel10k'|powerlevel10k/powerlevel10k)[ \t]*(?:#.*)?$`)

// EnsurePrompt supplies a default for new and existing isolated homes.
// A profile-owned startup file, including an empty one, takes precedence.
func EnsurePrompt(root string) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) || root == home {
		return nil
	}
	target := filepath.Join(root, ".zshrc")
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		return nil
	}
	for _, name := range []string{".zshrc", ".p10k.zsh", ".oh-my-zsh/oh-my-zsh.sh", ".oh-my-zsh/custom/themes/powerlevel10k/powerlevel10k.zsh-theme"} {
		st, err := os.Stat(filepath.Join(home, name))
		if err != nil || !st.Mode().IsRegular() || (name == ".zshrc" && st.Size() > 1<<20) {
			return nil
		}
	}
	rc, err := os.ReadFile(filepath.Join(home, ".zshrc"))
	if err != nil || !powerlevelTheme.Match(rc) {
		return nil
	}
	// Publish a complete file without replacing a concurrent user edit.
	f, err := os.CreateTemp(root, ".zshrc-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = fmt.Fprintf(f, profilePrompt, strings.ReplaceAll(home, "'", "'\\''"))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Link(f.Name(), target); os.IsExist(err) {
		return nil
	}
	return err
}

const profilePrompt = `# Kaze profile default. Edit this file to customize this profile independently.
# Share the prompt, keeping startup files, custom plugins and history separate.
__kaze_theme_home='%s'
if [[ -r "$__kaze_theme_home/.oh-my-zsh/oh-my-zsh.sh" &&
      -r "$__kaze_theme_home/.oh-my-zsh/custom/themes/powerlevel10k/powerlevel10k.zsh-theme" &&
      -r "$__kaze_theme_home/.p10k.zsh" ]]; then
  ZSH="$__kaze_theme_home/.oh-my-zsh"
  ZSH_CUSTOM="$HOME/.oh-my-zsh/custom"
  ZSH_CACHE_DIR="$HOME/.cache/oh-my-zsh"
  HISTFILE="$HOME/.zsh_history"
  zstyle ':omz:update' mode disabled
  ZSH_THEME=""
  plugins=()
  source "$ZSH/oh-my-zsh.sh"
  source "$ZSH/custom/themes/powerlevel10k/powerlevel10k.zsh-theme"
  source "$__kaze_theme_home/.p10k.zsh"
fi
unset __kaze_theme_home
`
