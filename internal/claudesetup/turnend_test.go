package claudesetup

import (
	"bytes"
	"strings"
	"testing"
)

func turnEndHooks(exe string) string {
	h := `"hooks": [{"type": "command", "command": ` + jsonString(q(exe)+" notify interrupt") + `, "timeout": 3}]`
	return `"Interrupt": [{` + h + `}], "StopFailure": [{` + h + `}], `
}

// Claude Code before 2.1.335 warns about an Interrupt hook at every start, and
// before 2.1.101 it ignores the whole file: only the owner can decide to add them.
func TestTurnEndHooksAreOptional(t *testing.T) {
	in := []byte(ownerSettings(stopCmd, needsCmd, statusCmd))
	r := Inspect(in, onlyKaze)
	if r.Interrupt.State != Missing || r.StopFailure.State != Missing || r.TurnEnd() != Missing {
		t.Fatalf("%+v", r)
	}
	out, summary, err := Fix(in, r, kazeExe)
	if err != nil || len(summary) != 0 || !bytes.Equal(out, in) {
		t.Fatalf("Fix wants them: %v %v", summary, err)
	}
	r.Stop = Entry{State: Missing}
	if out, summary, err = Fix(in, r, kazeExe); err != nil || len(summary) != 1 || strings.Contains(string(out), "notify interrupt") {
		t.Fatalf("Fix added them along: %v %v", summary, err)
	}
}

func TestAddTurnEnd(t *testing.T) {
	in := []byte(ownerSettings("", needsCmd, statusCmd)) // no Stop hook: not its business
	out, summary, err := AddTurnEnd(in, Inspect(in, onlyKaze), newExe)
	if err != nil || len(summary) != 2 {
		t.Fatalf("%v %v", summary, err)
	}
	r := Inspect(out, onlyKaze)
	if r.TurnEnd() != OK || r.Interrupt.Exe != newExe || r.StopFailure.Exe != newExe || r.Stop.State != Missing {
		t.Fatalf("%+v", r)
	}
	for _, event := range []string{"Interrupt", "StopFailure"} {
		if g := hooksOf(t, out, event); len(g) != 1 || g[0].(map[string]any)["matcher"] != nil {
			t.Errorf("%s: %v", event, g)
		}
	}
	if again, summary, _ := AddTurnEnd(out, r, newExe); len(summary) != 0 || !bytes.Equal(again, out) {
		t.Fatalf("added twice: %v", summary)
	}
}

// Once there, they follow a kaze that moved, like the others.
func TestFixRepointsBrokenTurnEndHooks(t *testing.T) {
	in := []byte(strings.Replace(ownerSettings(stopCmd, needsCmd, statusCmd), `"SessionEnd"`, turnEndHooks(`C:\old\kaze.exe`)+`"SessionEnd"`, 1))
	r := Inspect(in, onlyKaze)
	if r.TurnEnd() != Broken {
		t.Fatalf("%+v", r)
	}
	out, summary, err := Fix(in, r, newExe)
	if err != nil || len(summary) != 2 || Inspect(out, onlyKaze).TurnEnd() != OK {
		t.Fatalf("%v %v", summary, err)
	}
}
