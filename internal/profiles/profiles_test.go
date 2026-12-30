package profiles

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFreshAndReload(t *testing.T) {
	root := t.TempDir()
	personal := filepath.Join(root, "config.toml")
	os.WriteFile(personal, []byte("start_dir = 'old'"), 0600)
	r, err := Open(personal)
	if err != nil || r.Path(Personal) != personal || len(r.List()) != 1 {
		t.Fatal(r, err)
	}
	p, err := r.Create(" Work ", 1, func(path string) error { return os.WriteFile(path, []byte("new"), 0600) })
	if err != nil || p.Name != "Work" || r.Path(p.ID) == personal {
		t.Fatal(p, err)
	}
	if _, err = r.Create("work", 2, nil); err == nil {
		t.Fatal("duplicate")
	}
	if err = r.Focus(p.ID); err != nil {
		t.Fatal(err)
	}
	q, err := Open(personal)
	if err != nil || q.Last() != p.ID {
		t.Fatal(err)
	}
	if err = q.Edit(p.ID, "Office", 2); err != nil || q.Path(p.ID) != r.Path(p.ID) {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(personal); string(b) != "start_dir = 'old'" {
		t.Fatal(string(b))
	}
	if _, err = r.Create("Old view", 1, nil); err == nil {
		t.Fatal("stale write")
	}
}
func TestInvalidRegistry(t *testing.T) {
	dir := t.TempDir()
	for _, data := range []string{"{", "{}", `{"version":2}`, `{"version":1,"last":"../","profiles":[{"id":"../","name":"evil"}]}`} {
		os.WriteFile(filepath.Join(dir, "profiles.json"), []byte(data), 0600)
		if _, err := Open(filepath.Join(dir, "config.toml")); err == nil {
			t.Fatal(data)
		}
	}
}
func hasTestValue(entry string) bool {
	_, value, _ := strings.Cut(entry, "=")
	return value == "bad"
}

func TestEnvironment(t *testing.T) {
	dir := t.TempDir()
	got := Environment(dir, []string{"PATH=ok", "GH_TOKEN=bad", "openai_api_key=bad", "CLAUDE_CONFIG_DIR=bad", "CODEX_HOME=bad", "GIT_CONFIG_COUNT=1", "KAZE_TAB_ID=1"})
	if slices.ContainsFunc(got, hasTestValue) || !slices.Contains(got, "KAZE_TAB_ID=1") || !slices.Contains(got, "CODEX_HOME="+filepath.Join(dir, ".codex")) {
		t.Fatal(got)
	}
}
func TestProviderAccounts(t *testing.T) {
	// Valid hexadecimal account IDs can contain the test value "bad".
	dir := filepath.Join(t.TempDir(), "cbad2bf2")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	a, err := LoadProviders(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.Add("codex", "Backup"); err != nil {
		t.Fatal(err)
	}
	if err = a.Add("github", "Team"); err != nil {
		t.Fatal(err)
	}
	b, err := LoadProviders(dir)
	if err != nil {
		t.Fatal(err)
	}
	sel := b.Current()
	env := b.Env([]string{"GH_TOKEN=bad", "CODEX_HOME=bad", "OPENAI_API_KEY=bad"}, sel)
	if len(env) != 2 || !slices.Contains(env, "CODEX_HOME="+b.Dir("codex", sel.Codex)) ||
		!slices.Contains(env, "GH_CONFIG_DIR="+b.Dir("github", sel.GitHub)) {
		t.Fatal(env)
	}
	if err = b.Pick("codex", "main"); err != nil {
		t.Fatal(err)
	}
	if err = b.Pick("github", "../"); err == nil {
		t.Fatal("invalid provider id")
	}
	if b.Current().Codex != "main" || b.Current().GitHub == "main" {
		t.Fatal(b.Current())
	}
}

func TestNewProfileDoesNotInheritPersonalVariables(t *testing.T) {
	env := Environment(t.TempDir(), []string{"PERSONAL_DATABASE_URL=bad", "KAZE_ZSH_USER_ZDOTDIR=bad", "CUSTOM_TOKEN=bad", "LANG=en_US.UTF-8", "PATH=ok", "KAZE_ROLE=worker"})
	if slices.ContainsFunc(env, hasTestValue) || !slices.Contains(env, "LANG=en_US.UTF-8") || !slices.Contains(env, "KAZE_ROLE=worker") {
		t.Fatal("wrong inherited variables")
	}
}
func TestFailedCreateAndReplacedDirectory(t *testing.T) {
	root := t.TempDir()
	r, err := Open(filepath.Join(root, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Create("Work", 1, func(string) error { return os.ErrPermission }); err == nil {
		t.Fatal("write failure ignored")
	}
	r, err = Open(filepath.Join(root, "config.toml"))
	if err != nil || len(r.List()) != 1 {
		t.Fatal("partial profile persisted", err)
	}
	p, err := r.Create("Work", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(r.Path(p.ID))
	link := filepath.Join(dir, ".claude")
	if err = os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(t.TempDir(), link); err != nil {
		t.Skip(err)
	}
	if r.Check(p.ID) == nil {
		t.Fatal("provider symlink accepted")
	}
}
