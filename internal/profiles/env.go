package profiles

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Environment applies only to children. The real home still resolves project paths in Kaze.
func Environment(root string, env []string) []string {
	out := make([]string, 0, len(env)+12)
	for _, entry := range env {
		k, _, _ := strings.Cut(entry, "=")
		k = strings.ToUpper(k)
		// Only carry OS launch requirements, locale, terminal identity and
		// metadata supplied by the tab manager. Arbitrary secrets stay behind.
		switch k {
		case "PATH":
			if runtime.GOOS == "darwin" {
				_, path, _ := strings.Cut(entry, "=")
				entry = "PATH=" + macToolPath(path)
			}
			out = append(out, entry)
		case "SHELL", "USER", "LOGNAME", "USERNAME", "LANG", "LANGUAGE", "TZ", "TMPDIR", "TEMP", "TMP",
			"SYSTEMROOT", "WINDIR", "COMSPEC", "SYSTEMDRIVE", "PATHEXT", "PROGRAMFILES", "PROGRAMFILES(X86)", "PROGRAMDATA", "PROCESSOR_ARCHITECTURE", "NUMBER_OF_PROCESSORS", "COMPUTERNAME",
			"TERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "COLORTERM", "KAZE_BIN", "KAZE_TAB_ID", "KAZE_TASK", "KAZE_PARENT", "KAZE_ROLE":
			out = append(out, entry)
		default:
			if strings.HasPrefix(k, "LC_") {
				out = append(out, entry)
			}
		}
	}
	for _, kv := range [][2]string{{"HOME", ""}, {"USERPROFILE", ""}, {"APPDATA", ".config"}, {"LOCALAPPDATA", ".local"}, {"XDG_CONFIG_HOME", ".config"}, {"XDG_DATA_HOME", ".local"}, {"XDG_CACHE_HOME", ".cache"}, {"GIT_CONFIG_GLOBAL", ".gitconfig"}, {"GH_CONFIG_DIR", "gh"}, {"CLAUDE_CONFIG_DIR", ".claude"}, {"CODEX_HOME", ".codex"}} {
		out = append(out, kv[0]+"="+filepath.Join(root, kv[1]))
	}
	return out
}

// A Dock launch has a minimal PATH. Find installed binaries without evaluating
// the owner's startup scripts, which can export personal tokens and config.
func macToolPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return path
	}
	dirs := filepath.SplitList(path)
	add := func(dir string) {
		if strings.Contains(dir, ":") || slices.Contains(dirs, dir) {
			return
		}
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			dirs = append(dirs, dir)
		}
	}
	add(filepath.Join(home, ".local", "bin"))
	// Only follow an exact nvm default. Never guess between installed versions.
	nvm := filepath.Join(home, ".nvm")
	alias := filepath.Join(nvm, "alias", "default")
	if st, err := os.Stat(alias); err == nil && st.Mode().IsRegular() && st.Size() <= 64 {
		b, err := os.ReadFile(alias)
		v := strings.TrimPrefix(strings.TrimSpace(string(b)), "v")
		if err == nil && exactNodeVersion.MatchString(v) {
			add(filepath.Join(nvm, "versions", "node", "v"+v, "bin"))
		}
	}
	add("/opt/homebrew/bin")
	add("/usr/local/bin")
	return strings.Join(dirs, ":")
}

var exactNodeVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
