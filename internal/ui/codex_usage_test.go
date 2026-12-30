package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/usage"
)

func TestCodexUsageTabs(t *testing.T) {
	win, _, _ := liveWindow(t, 2)
	win.opt.Config.ShowUsage = true
	win.codexDir = t.TempDir()
	path := filepath.Join(win.codexDir, "sessions", "rollout-test-abc.jsonl")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"timestamp":"2026-01-01T00:00:00Z","type":"event_msg","payload":{"type":"token_count","info":{"model_context_window":112000,"last_token_usage":{"total_tokens":38000}},"rate_limits":{"primary":{"window_minutes":300,"used_percent":13,"resets_at":2000000000}}}}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a, b := win.mgr.Tabs()[0], win.mgr.Tabs()[1]
	win.mgr.SetActive(a.ID)
	pct := 38.0
	win.onNotify(notify.Msg{Kind: notify.KindUsage, Tab: int(a.ID), Usage: &notify.Usage{Ctx: &pct, FiveHour: &notify.Window{Pct: 80}}})
	win.drainUsage()
	now := time.Unix(1900000000, 0)
	win.statusModel(now)
	hook := notify.Msg{Kind: notify.KindDone, Tab: int(b.ID), Agent: "codex", Session: "abc", Transcript: path}
	win.onNotify(hook)
	win.drainAlerts(now)
	win.mgr.SetActive(b.ID)
	if wake := win.tickCodex(now); wake.IsZero() || wake.After(now.Add(3*time.Second)) {
		t.Fatal("missing final read after Stop")
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(win.statusModel(now).Usage) < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		win.tickCodex(now)
	}
	m := win.statusModel(now)
	if m.UsageAgent != "codex" || usageByKey(m.Usage, "5h").Pct != 13 || usageByKey(m.Usage, "ctx").Pct != 26 || usageByKey(m.OtherUsage, "ctx").Pct != 38 {
		t.Fatalf("codex %+v", m)
	}
	if at, ok := win.usageWake(now); !ok || at.Unix() != 2000000000 {
		t.Fatal("missing reset")
	}
	win.mgr.SetActive(a.ID)
	m = win.statusModel(now)
	if m.UsageAgent != "claude" || usageByKey(m.Usage, "5h").Pct != 80 || usageByKey(m.OtherUsage, "ctx").Pct != 26 {
		t.Fatalf("claude %+v", m)
	}
	win.mgr.SetActive(b.ID)
	// A completion from the old session must not attach to its replacement.
	old := win.agentUsage.reads[b.ID]
	old.pending = make(chan usage.CodexSnapshot, 1)
	old.pending <- usage.CodexSnapshot{Usage: notify.Usage{Ctx: &pct}}
	hook.Session = "new"
	win.onNotify(hook)
	win.drainAlerts(now)
	win.tickCodex(now.Add(4 * time.Second))
	if usageByKey(win.statusModel(now).Usage, "ctx").Pct != 0 {
		t.Fatal("old session context survived")
	}
	win.opt.Config.ShowUsage = false
	if !win.tickCodex(now).IsZero() || win.statusModel(now).UsageAgent != "" {
		t.Fatal("usage still on")
	}
}

func TestAgentUsageLayout(t *testing.T) {
	m := busyModel()
	m.UsageAgent = "codex"
	l := statusAt(m, 1600)
	if !shown(l, grpOtherUsage) || l.Groups[grpOtherUsage].Min.X != l.Groups[grpUsage].Max.X {
		t.Fatal("missing adjacent logo")
	}
	for width := 1; width <= 1600; width++ {
		l = statusAt(m, width)
		if shown(l, grpOtherUsage) && !shown(l, grpUsage) {
			t.Fatal("orphan icon")
		}
		for _, r := range l.Groups {
			if r.Min.X < 0 || r.Max.X > width {
				t.Fatalf("%d %v", width, r)
			}
		}
	}
}

func TestUsageBothHoverTargets(t *testing.T) {
	win := busyWindow(t)
	tab := win.mgr.Active()
	win.noteAgent(notify.Msg{Kind: notify.KindPrompt, Agent: "codex"}, tab.ID, shellSeq(tab))
	gtx := pageContext(1600, 600)
	win.drawStatus(gtx, 560, t0)
	for _, g := range []statusGroup{grpUsage, grpOtherUsage} {
		r := win.statusRect(g)
		if r.Empty() {
			t.Fatalf("missing group %v", g)
		}
		pos := f32.Pt(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
		win.statusPointer(pointer.Event{Kind: pointer.Move, Position: pos})
		win.drawUsageCard(gtx)
		if win.stat.hover != g || win.stat.usageBox.Max.X != r.Max.X {
			t.Fatalf("wrong card for %v", g)
		}
	}
	win.statusClick(grpOtherUsage)
	if !win.set.shown {
		t.Fatal("second icon did not open settings")
	}
}

func TestCodexHookKeepsPathOnlyForSameSession(t *testing.T) {
	win, _ := alertWindow(t, 1)
	id := win.mgr.Active().ID
	m := notify.Msg{Kind: notify.KindPrompt, Agent: "codex", Session: "s", Transcript: "rollout-test-s.jsonl"}
	win.noteAgent(m, id, 0)
	m.Kind, m.Transcript = notify.KindDone, ""
	win.noteAgent(m, id, 0)
	if win.agentOf(id).transcript == "" {
		t.Fatal("lost path on stop")
	}
	m.Kind, m.Session = notify.KindSession, ""
	win.noteAgent(m, id, 0)
	if win.agentOf(id).transcript != "" {
		t.Fatal("reused path after new session")
	}
}
