package notify

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigDirIsCleaned(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "work")
	for _, tc := range []struct{ in, want string }{
		{"default", "default"}, {abs, abs}, {"x/y", ""}, {abs + "\x1b[31m", ""}, {"/" + strings.Repeat("a", MaxPath+1), ""}, {"", ""},
	} {
		s, ch := start(t)
		docSend(t, s, Msg{Tab: 1, Kind: KindSession, ConfigDir: tc.in})
		if got := recv(t, ch).ConfigDir; got != tc.want {
			t.Errorf("%q became %q, want %q", tc.in, got, tc.want)
		}
	}
	s, ch := start(t)
	docSend(t, s, Msg{Tab: 1, Kind: KindSession, Agent: "codex", ConfigDir: "default"})
	if got := recv(t, ch).ConfigDir; got != "" {
		t.Errorf("codex kept %q", got)
	}
}
