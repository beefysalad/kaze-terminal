package notify

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// Only a compaction's session message says why it was sent.
func TestSourceNamesOnlyACompaction(t *testing.T) {
	s, ch := start(t)
	for _, tc := range []struct {
		kind         Kind
		source, want string
	}{{KindSession, SourceCompact, SourceCompact}, {KindSession, "startup", ""}, {KindDone, SourceCompact, ""}} {
		if err := Send(s.Addr(), s.Token(), Msg{Tab: 1, Kind: tc.kind, Source: tc.source}, time.Second); err != nil {
			t.Fatal(err)
		}
		if m := recv(t, ch); m.Source != tc.want || m.Compaction() != (tc.want != "") {
			t.Errorf("%s from %q arrived as %+v", tc.kind, tc.source, m)
		}
	}
}

func TestClaudeReportsAnInterrupt(t *testing.T) {
	s, ch := start(t)
	for _, agent := range []string{"", "claude", "codex"} {
		if err := Send(s.Addr(), s.Token(), Msg{Tab: 1, Kind: KindInterrupt, Agent: agent, Reason: "stop"}, time.Second); err != nil {
			t.Fatal(err)
		}
		if m := recv(t, ch); m.Kind != KindInterrupt || m.Agent != agent {
			t.Errorf("%+v", m)
		}
	}
}
