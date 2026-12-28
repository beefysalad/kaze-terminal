package tabs_test

import (
	"slices"
	"testing"

	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

func TestEnvHookShapesEachTabsEnvironment(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "/old")
	m, st := newManager(t)
	var ids []tabs.TabID
	m.SetEnv(func(id tabs.TabID, o tabs.StartOpts, env []string) []string {
		ids = append(ids, id)
		env = slices.DeleteFunc(env, func(e string) bool { return e == "CLAUDE_CONFIG_DIR=/old" })
		return append(env, "CLAUDE_CONFIG_DIR=/"+o.Account, "KAZE_TAB_ID=99")
	})
	for _, a := range []string{"one", "two"} {
		if _, err := m.NewOpts(tabs.StartOpts{Account: a, Env: []string{"X=" + a}}); err != nil {
			t.Fatal(err)
		}
	}
	for i, a := range []string{"one", "two"} {
		if n, got := countPrefix(st.envs[i], "CLAUDE_CONFIG_DIR="); n != 1 || got != "CLAUDE_CONFIG_DIR=/"+a {
			t.Errorf("tab %d: %d entries, last %q", i+1, n, got)
		}
		if !slices.Contains(st.envs[i], "X="+a) {
			t.Errorf("tab %d lost its own entry", i+1)
		}
	}
	if _, got := countPrefix(st.envs[1], "KAZE_TAB_ID="); got != "KAZE_TAB_ID=2" {
		t.Errorf("the hook set Kaze's own variable: %q", got)
	}
	if !slices.Equal(ids, []tabs.TabID{1, 2}) {
		t.Error(ids)
	}
}
