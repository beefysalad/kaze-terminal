package usage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexTail(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "sessions")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rollout-2025-01-01T10-00-00-abc.jsonl")
	const event = `{"timestamp":"2025-01-01T10:00:00.000Z","type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"total_tokens":32000},"model_context_window":100000},"rate_limits":{"limit_id":"codex","primary":{"used_percent":26,"window_minutes":300,"resets_at":1735743600},"secondary":{"used_percent":18,"window_minutes":10080,"resets_at":1736330400}}}}`
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, strings.Repeat("x", 600000)+"\n"+event+"\n"+strings.Replace(event, `"codex"`, `"review"`, 1)+"\n"+strings.Replace(event, "32000", "99999", 1))
	got := ReadCodex(home, path, "abc")
	if got.At.IsZero() || got.FiveHour == nil || got.FiveHour.Pct != 26 || got.Week == nil || got.Week.Resets != 1736330400 || got.Ctx == nil || int(*got.Ctx) != 32 {
		t.Fatalf("snapshot %+v", got)
	}
	outside := filepath.Join(home, filepath.Base(path))
	write(outside, event+"\n")
	if ReadCodex(home, outside, "abc").Ctx != nil || ReadCodex(home, path, "wrong").Ctx != nil {
		t.Fatal("unrelated session")
	}
	write(path, strings.NewReplacer("100000", "0", "300,", "90,", `"used_percent":1`, `"other":1`).Replace(event)+"\n")
	got = ReadCodex(home, path, "abc")
	if got.Ctx != nil || got.FiveHour != nil || got.Week != nil {
		t.Fatalf("invalid readings %+v", got)
	}
}
