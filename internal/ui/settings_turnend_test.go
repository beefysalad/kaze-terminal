package ui

import (
	"strings"
	"testing"

	"github.com/beefysalad/kaze-terminal/internal/claudesetup"
)

// People with the hooks they have now are not told that something is missing.
func TestTurnEndHooksAreOfferedNotMissing(t *testing.T) {
	f := newClaudeFixture(t, "", false)
	before := readFile(t, f.settings)
	win := claudeWindow(t, f, 800, 900)
	for _, want := range []string{"Interrupt and StopFailure hooks", "Claude Code 2.1.335", "Optional"} {
		if !strings.Contains(strings.Join(win.set.texts, " "), want) {
			t.Errorf("no %q in %q", want, win.set.texts)
		}
	}
	for _, row := range win.setupRows() {
		if row.tone == "warn" || row.tone == "err" {
			t.Errorf("a working setup reads as broken: %q is %s", row.label, row.pill)
		}
	}
	if len(controlsOf(win, "claude_fix")) != 0 {
		t.Fatal("Fix shown with a working setup")
	}
	pressAny(t, win, "claude_turnend", 0)
	d := win.claude.dialog
	if d == nil || !strings.Contains(strings.Join(d.summary, " "), "warning at every start") {
		t.Fatalf("the dialog does not say what an older Claude does: %+v", d)
	}
	if readFile(t, f.settings) != before {
		t.Fatal("written before it was confirmed")
	}
	pressAny(t, win, "dialog_write", 0)
	if win.claude.report.TurnEnd() != claudesetup.OK || len(controlsOf(win, "claude_turnend")) != 0 {
		t.Fatalf("%+v", win.claude.report)
	}
}

func TestBrokenTurnEndHooksGetFix(t *testing.T) {
	f := newClaudeFixture(t, "", false)
	win := claudeWindow(t, f, 800, 900)
	win.exePath = f.exe + "-gone/kaze.exe"
	pressAny(t, win, "claude_turnend", 0)
	pressAny(t, win, "dialog_write", 0)
	win.exePath = f.exe
	win.loadClaude()
	pressAny(t, win, "claude_fix", 0)
	pressAny(t, win, "dialog_write", 0)
	if win.claude.report.TurnEnd() != claudesetup.OK {
		t.Fatalf("%+v", win.claude.report)
	}
}
