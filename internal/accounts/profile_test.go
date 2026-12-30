package accounts

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestProfileMain(t *testing.T) {
	root := t.TempDir()
	st := New(root, root)
	st.Isolated = true
	dir := filepath.Join(root, ".claude")
	if !slices.Equal(st.Env([]string{EnvVar + "=/personal"}, Main), []string{EnvVar + "=" + dir}) || st.ByDir(dir) != Main || st.ByDir(DefaultDir) == Main || st.mainConfig() != filepath.Join(dir, ".claude.json") {
		t.Fatal("profile main falls back to Personal")
	}
}
