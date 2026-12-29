package ui

import (
	"strings"
	"testing"

	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// A reply that a usage limit, an error or an interrupt ended is not finished work.
func TestAStoppedWorkerIsNotReportedAsFinished(t *testing.T) {
	for _, agent := range []string{"claude", "codex"} {
		t.Run(agent, func(t *testing.T) {
			win, _ := sideWindow(t, true)
			parent := openIn(t, win, "")
			w := openIn(t, win, "")
			w.Parent, w.Role = parent.ID, "worker"
			win.workers = map[tabs.TabID]*worker{w.ID: {agent: agent, parent: parent.ID}}
			win.publishControl()
			notes := func(kinds ...notify.Kind) string {
				t.Helper()
				for _, k := range kinds {
					win.noteAgent(notify.Msg{Kind: k, Agent: agent}, w.ID, 0)
				}
				var all []string
				for _, m := range win.control.inboxMessages(workerID(parent.ID)) {
					all = append(all, m.Text)
				}
				return strings.Join(all, "\n")
			}
			got := notes(notify.KindPrompt, notify.KindInterrupt, notify.KindInterrupt)
			if strings.Contains(got, "finished working") || strings.Count(got, "stopped before it finished") != 1 {
				t.Fatal(got)
			}
			got = notes(notify.KindPrompt, notify.KindDone)
			if strings.Count(got, "finished working") != 1 {
				t.Fatal(got)
			}
		})
	}
}
