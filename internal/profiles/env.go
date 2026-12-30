package profiles

import (
	"path/filepath"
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
		case "PATH", "SHELL", "USER", "LOGNAME", "USERNAME", "LANG", "LANGUAGE", "TZ", "TMPDIR", "TEMP", "TMP",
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
