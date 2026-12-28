package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/usage"
)

// statuslineTotal bounds a run: Claude Code reruns the command on every update
// and cancels one still running, so it has to be quick. Reading gets most of
// it, but sending always keeps the rest.
const (
	statuslineTotal = 300 * time.Millisecond
	statuslineRead  = 200 * time.Millisecond
)

type statusInput struct {
	Model struct {
		ID      string `json:"id"`
		Display string `json:"display_name"`
	} `json:"model"`
	Context struct {
		Used *float64 `json:"used_percentage"`
	} `json:"context_window"`
	Limits struct {
		FiveHour *limitWindow `json:"five_hour"`
		Week     *limitWindow `json:"seven_day"`
	} `json:"rate_limits"`
}

type limitWindow struct {
	Used   *float64 `json:"used_percentage"`
	Resets float64  `json:"resets_at"` // seconds; float so a "1738425600.0" still parses
}

func (w *limitWindow) window() *notify.Window {
	if w == nil || w.Used == nil {
		return nil
	}
	return &notify.Window{Pct: *w.Used, Resets: int64(w.Resets)}
}

// runStatusline is `kaze statusline`, Claude Code's status line command. It
// prints the usage line for Claude's own status row and, inside a kaze tab,
// sends the numbers to kaze. It always returns 0.
func runStatusline(stdin io.Reader, stdout io.Writer, env func(string) string, now time.Time) (code int) {
	defer func() {
		if recover() != nil {
			code = 0
		}
	}()
	if stdin == nil {
		return 0
	}
	start := time.Now()
	var in statusInput
	raw := bytes.TrimPrefix(readStdinLimited(stdin, statuslineRead), []byte("\xef\xbb\xbf")) // PowerShell may add a BOM
	if json.Unmarshal(raw, &in) != nil {
		return 0
	}
	u := notify.Usage{FiveHour: in.Limits.FiveHour.window(), Week: in.Limits.Week.window(), Ctx: in.Context.Used, Model: usage.ModelName(in.Model.ID, in.Model.Display)}
	if line := usage.Line(u, now); line != "" {
		fmt.Fprintln(stdout, line)
	}
	addr, token, tab, ok := kazeTab(env)
	if !ok {
		return 0
	}
	if left := statuslineTotal - time.Since(start); left > 0 {
		_ = notify.Send(addr, token, notify.Msg{Tab: tab, Kind: notify.KindUsage, Usage: &u, ConfigDir: claudeDir(env)}, left)
	}
	return 0
}
