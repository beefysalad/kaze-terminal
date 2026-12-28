package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/beefysalad/kaze-terminal/internal/notify"
)

// Kaze shows the account Claude really uses, which only Claude's own environment tells.
func TestHooksReportClaudesFolder(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "work")
	for _, tc := range []struct{ set, want string }{{"", "default"}, {abs, abs}, {"relative", ""}} {
		srv, got := startServer(t)
		base := envOf(srv, "4")
		env := func(k string) string {
			if k == "CLAUDE_CONFIG_DIR" {
				return tc.set
			}
			return base(k)
		}
		runNotify([]string{"session"}, strings.NewReader(`{}`), env)
		if m := wait(t, got); m.Kind != notify.KindSession || m.ConfigDir != tc.want {
			t.Errorf("notify with %q sent %q, want %q", tc.set, m.ConfigDir, tc.want)
		}
		runStatusline(strings.NewReader(fullSample), io.Discard, env, slNow)
		if m := wait(t, got); m.Kind != notify.KindUsage || m.ConfigDir != tc.want {
			t.Errorf("statusline with %q sent %q, want %q", tc.set, m.ConfigDir, tc.want)
		}
		runNotify([]string{"session", "--agent", "codex"}, strings.NewReader(`{}`), env)
		if m := wait(t, got); m.ConfigDir != "" {
			t.Errorf("codex sent %q", m.ConfigDir)
		}
	}
}
