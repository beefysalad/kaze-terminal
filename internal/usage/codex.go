package usage

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/notify"
)

// CodexSnapshot separates the time of the plan report from the session's
// context. Codex may send either without the other.
type CodexSnapshot struct {
	notify.Usage
	At time.Time
}

type codexLimit struct {
	Used    *float64 `json:"used_percent"`
	Minutes int      `json:"window_minutes"`
	Reset   int64    `json:"resets_at"`
}

type codexEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
	Payload   struct {
		Type string `json:"type"`
		Info struct {
			Last struct {
				Total *int64 `json:"total_tokens"`
			} `json:"last_token_usage"`
			Window int64 `json:"model_context_window"`
		} `json:"info"`
		Limits struct {
			ID                 string `json:"limit_id"`
			Primary, Secondary codexLimit
		} `json:"rate_limits"`
	} `json:"payload"`
}

// Match TokenUsage::percent_of_context_window_remaining in Codex CLI
// 0.177.3. Exclude the fixed prompt/tool budget and round remaining first.
func codexContextUsed(tokens, window int64) float64 {
	const baseline = 12000
	if window <= baseline {
		return 100
	}
	effective := window - baseline
	left := max(0, effective-max(0, tokens-baseline))
	return 100 - math.Round(float64(left)/float64(effective)*100)
}

// ReadCodex reads only the hooked rollout. Never follow a hook-supplied path
// outside sessions or retain any conversation text. Call off the UI thread.
func ReadCodex(home, path, session string) (out CodexSnapshot) {
	base := filepath.Base(path)
	if home == "" || session == "" || !strings.HasPrefix(base, "rollout-") || !strings.HasSuffix(base, "-"+session+".jsonl") {
		return
	}
	dir := filepath.Join(home, "sessions")
	rel, err := filepath.Rel(dir, path)
	if err != nil || !filepath.IsLocal(rel) {
		return
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer root.Close()
	st, err := root.Stat(rel)
	if err != nil || !st.Mode().IsRegular() {
		return
	}
	f, err := root.Open(rel)
	if err != nil {
		return
	}
	defer f.Close()
	start := max(int64(0), st.Size()-(512<<10))
	buf := make([]byte, st.Size()-start)
	if _, err = f.ReadAt(buf, start); err != nil {
		return
	}
	if start > 0 {
		_, buf, _ = bytes.Cut(buf, []byte{'\n'})
	}
	// Ignore a record still being written. Check the type before decoding,
	// since tool results and messages can be large.
	for {
		line, rest, ok := bytes.Cut(buf, []byte{'\n'})
		if !ok {
			break
		}
		buf = rest
		if !bytes.Contains(line, []byte(`"token_count"`)) {
			continue
		}
		var e codexEvent
		if json.Unmarshal(line, &e) != nil || e.Type != "event_msg" || e.Payload.Type != "token_count" {
			continue
		}
		info, l := e.Payload.Info, e.Payload.Limits
		if n := info.Last.Total; n != nil && *n >= 0 && info.Window > 0 {
			pct := codexContextUsed(*n, info.Window)
			out.Ctx = &pct
		}
		if l.ID != "" && l.ID != "codex" || e.Timestamp.IsZero() {
			continue
		}
		for _, limit := range []codexLimit{l.Primary, l.Secondary} {
			if limit.Used == nil || *limit.Used < 0 || limit.Reset <= 0 {
				continue
			}
			w := &notify.Window{Pct: *limit.Used, Resets: limit.Reset}
			switch limit.Minutes {
			case 300:
				out.FiveHour = w
			case 10080:
				out.Week = w
			default:
				continue
			}
			out.At = e.Timestamp
		}
	}
	return
}
