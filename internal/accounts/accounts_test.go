package accounts

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/orderedjson"
)

// store is a Store with a temporary home and settings folder.
func store(t *testing.T) *Store {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("accounts are off on Windows: links need Developer Mode or an administrator")
	}
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	write(t, filepath.Join(home, ".claude", "settings.json"), `{"model":"opus"}`)
	write(t, filepath.Join(home, ".claude", "CLAUDE.md"), "rules")
	write(t, filepath.Join(home, ".claude", "projects", "p", "chat.jsonl"), "chat")
	return New(filepath.Join(dir, "cfg", "kaze"), home)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func add(t *testing.T, s *Store, name string) Account {
	t.Helper()
	a, err := s.Add(name)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestNoFileIsOneAccount(t *testing.T) {
	s := store(t)
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	if l := s.List(); len(l) != 1 || l[0].ID != Main || l[0].Name != "Main" {
		t.Fatalf("%+v", l)
	}
	if _, err := os.Stat(s.Path); !os.IsNotExist(err) {
		t.Fatal("reading must not write")
	}
}

func TestAddLinksTheSharedItems(t *testing.T) {
	s := store(t)
	a := add(t, s, " Work ")
	if a.Name != "Work" || !ValidID(a.ID) {
		t.Fatalf("%+v", a)
	}
	dir := s.Dir(a.ID)
	if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("%v %v", st, err)
	}
	if got := read(t, filepath.Join(dir, "projects", "p", "chat.jsonl")); got != "chat" {
		t.Fatal(got)
	}
	for _, n := range sharedDirs {
		if to, err := os.Readlink(filepath.Join(dir, n)); err != nil || to != filepath.Join(s.Home, ".claude", n) {
			t.Fatalf("%s: %q %v", n, to, err)
		}
	}
	if p := s.Check(a.ID); len(p) != 0 {
		t.Fatal(p)
	}
	again := New(filepath.Dir(s.Path), s.Home)
	if err := again.Load(); err != nil || len(again.List()) != 2 || again.List()[1] != a {
		t.Fatalf("%v %+v", err, again.List())
	}
}

func TestAMissingSharedFileIsLinkedLater(t *testing.T) {
	s := store(t)
	md := filepath.Join(s.Home, ".claude", "CLAUDE.md")
	os.Remove(md)
	a := add(t, s, "Work")
	link := filepath.Join(s.Dir(a.ID), "CLAUDE.md")
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatal("a link to nothing", err)
	}
	write(t, md, "new")
	if p := s.Check(a.ID); len(p) != 0 || read(t, link) != "new" {
		t.Fatal(p)
	}
}

// sharedDirs are spelled out here, so a new entry is a decision and not an accident:
// nothing that holds, or could hold, a login may be on it.
var sharedDirs = []string{
	"projects", "skills", "agents", "commands", "plugins", "rules", "output-styles", "themes",
	"workflows", "agent-memory", "file-history", "plans", "tasks",
}

func TestOnlyTheNamedItemsAreShared(t *testing.T) {
	s := store(t)
	main := filepath.Join(s.Home, ".claude")
	files := []string{"settings.json", "CLAUDE.md", "keybindings.json", "loop.md"}
	for _, n := range files {
		write(t, filepath.Join(main, n), n)
	}
	for _, n := range []string{".credentials.json", ".claude.json", "history.jsonl", "ide/1.lock", "channels/x/.env", "backups/x", "stats-cache.json"} {
		write(t, filepath.Join(main, n), "private")
	}
	a := add(t, s, "Work")
	got, err := os.ReadDir(s.Dir(a.ID))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range got {
		names = append(names, e.Name())
	}
	want := append(slices.Clone(sharedDirs), files...)
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Fatalf("got  %v\nwant %v", names, want)
	}
}

// before makes a's folder look as it did when only the first seven were shared.
func before(t *testing.T, s *Store, a Account) (dir string) {
	t.Helper()
	dir = s.Dir(a.ID)
	for _, n := range sharedDirs[5:] {
		if err := os.Remove(filepath.Join(dir, n)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAnOlderAccountPicksUpNewItems(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	dir := before(t, s, a)
	main := filepath.Join(s.Home, ".claude")
	write(t, filepath.Join(main, "rules", "go.md"), "tabs")
	write(t, filepath.Join(main, "keybindings.json"), "{}")
	os.Mkdir(filepath.Join(dir, "themes"), 0o700)            // Claude made it and never used it
	write(t, filepath.Join(dir, "workflows", "w.js"), "own") // the owner's, only here
	if p := s.Check(a.ID); !slices.Equal(p, []string{"workflows"}) {
		t.Fatal(p)
	}
	if read(t, filepath.Join(dir, "rules", "go.md")) != "tabs" || read(t, filepath.Join(dir, "keybindings.json")) != "{}" {
		t.Fatal("not linked")
	}
	if _, err := os.Readlink(filepath.Join(dir, "themes")); err != nil {
		t.Fatal("an empty folder kept the link away", err)
	}
	if read(t, filepath.Join(dir, "workflows", "w.js")) != "own" {
		t.Fatal("changed the owner's file")
	}
	if _, err := os.Stat(filepath.Join(main, "workflows", "w.js")); err == nil {
		t.Fatal("spread the owner's file to every account")
	}
}

// What Claude wrote for a chat follows the chat, which is shared already.
func TestAnOlderAccountsChatDataMovesIn(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	dir, main := before(t, s, a), filepath.Join(s.Home, ".claude")
	write(t, filepath.Join(main, "file-history", "both", "a@v1"), "main a")
	write(t, filepath.Join(dir, "file-history", "both", "b@v1"), "work b")
	write(t, filepath.Join(dir, "file-history", "new", "c@v1"), "work c")
	write(t, filepath.Join(main, "tasks", "both", "1.json"), "main")
	write(t, filepath.Join(dir, "tasks", "both", "1.json"), "work")
	write(t, filepath.Join(dir, "tasks", "new", "1.json"), "new")
	if p := s.Check(a.ID); !slices.Equal(p, []string{"tasks"}) {
		t.Fatal(p)
	}
	for path, want := range map[string]string{
		filepath.Join(main, "file-history", "both", "a@v1"): "main a",
		filepath.Join(main, "file-history", "both", "b@v1"): "work b",
		filepath.Join(dir, "file-history", "new", "c@v1"):   "work c",
		filepath.Join(main, "tasks", "both", "1.json"):      "main",
		filepath.Join(dir, "tasks", "both", "1.json"):       "work",
		filepath.Join(main, "tasks", "new", "1.json"):       "new",
	} {
		if got := read(t, path); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if _, err := os.Readlink(filepath.Join(dir, "file-history")); err != nil {
		t.Fatal("not linked after the move", err)
	}
}

func TestOneBadItemDoesNotStopTheRest(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	dir, main := before(t, s, a), filepath.Join(s.Home, ".claude")
	os.Remove(filepath.Join(main, "rules"))
	os.Symlink(filepath.Join(s.Home, "gone"), filepath.Join(main, "rules")) // a broken dotfiles link
	if p := s.Check(a.ID); !slices.Equal(p, []string{"rules"}) {
		t.Fatal(p)
	}
	if _, err := os.Readlink(filepath.Join(dir, "tasks")); err != nil {
		t.Fatal(err)
	}
}

func TestCheckReportsAReplacedLinkAndKeepsIt(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	f := filepath.Join(s.Dir(a.ID), "settings.json")
	os.Remove(f)
	write(t, f, "mine")
	if p := s.Check(a.ID); !slices.Equal(p, []string{"settings.json"}) {
		t.Fatal(p)
	}
	if read(t, f) != "mine" {
		t.Fatal("overwritten")
	}
	os.Remove(f)
	os.Symlink(filepath.Join(s.Home, "elsewhere"), f)
	if p := s.Check(a.ID); !slices.Equal(p, []string{"settings.json"}) {
		t.Fatal("a link to another place is not ours", p)
	}
}

func TestCheckOfALostFolder(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	os.RemoveAll(s.Dir(a.ID))
	if p := s.Check(a.ID); len(p) != 0 || read(t, filepath.Join(s.Dir(a.ID), "CLAUDE.md")) != "rules" {
		t.Fatal(p)
	}
	os.RemoveAll(s.Dir(a.ID))
	os.Symlink(filepath.Join(s.Home, ".claude"), s.Dir(a.ID))
	if p := s.Check(a.ID); len(p) != 1 {
		t.Fatal("a folder that leads into ~/.claude must be reported and left", p)
	}
	if _, err := os.Stat(filepath.Join(s.Home, ".claude", "plans")); err != nil {
		t.Fatal(err)
	}
}

func TestSyncCopiesOnlyServersAndTrust(t *testing.T) {
	s := store(t)
	write(t, s.mainConfig(), `{"oauthAccount":{"emailAddress":"main"},"userID":"m","hasCompletedOnboarding":true,"theme":"dark",
		"mcpServers":{"a":{"command":"new"},"b":{"command":"b"}},
		"projects":{"/x":{"hasTrustDialogAccepted":true,"lastCost":3,"mcpServers":{"p":{"command":"p"}},"enabledMcpjsonServers":["q"]}}}`)
	a := add(t, s, "Work")
	cfg := filepath.Join(s.Dir(a.ID), ".claude.json")
	write(t, cfg, `{"oauthAccount":{"emailAddress":"work"},"userID":"w","theme":"light",
		"mcpServers":{"a":{"command":"old"},"own":{"command":"own"}},
		"projects":{"/x":{"lastCost":9},"/y":{"hasTrustDialogAccepted":true}}}`)
	if err := s.Sync(a.ID); err != nil {
		t.Fatal(err)
	}
	n := parse(t, cfg)
	for path, want := range map[string]string{
		"oauthAccount.emailAddress": "work", "userID": "w", "theme": "light",
		"mcpServers.a.command": "new", "mcpServers.b.command": "b", "mcpServers.own.command": "own",
		"projects./x.mcpServers.p.command": "p",
	} {
		if got := n.str(path); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	text := read(t, cfg)
	for _, want := range []string{`"lastCost": 9`, `"/y"`, `"hasCompletedOnboarding": true`, `"q"`} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %s in %s", want, text)
		}
	}
	if strings.Contains(text, `"emailAddress": "main"`) || strings.Count(text, `"hasTrustDialogAccepted": true`) != 2 {
		t.Error(text)
	}
	if st, _ := os.Stat(cfg); st.Mode().Perm() != 0o600 {
		t.Error(st.Mode())
	}
	if strings.Contains(read(t, s.mainConfig()), "own") {
		t.Error("copied back to the main account")
	}
}

// A new account has no config yet, and the account details must not leak in.
func TestSyncIntoANewAccount(t *testing.T) {
	s := store(t)
	write(t, s.mainConfig(), `{"oauthAccount":{"emailAddress":"main"},"primaryApiKey":"k","mcpServers":{"a":{"command":"a"}}}`)
	a := add(t, s, "Work")
	text := read(t, filepath.Join(s.Dir(a.ID), ".claude.json"))
	if !strings.Contains(text, `"a"`) || strings.Contains(text, "main") || strings.Contains(text, "primaryApiKey") {
		t.Fatal(text)
	}
}

func TestSyncLeavesABrokenConfigAlone(t *testing.T) {
	s := store(t)
	write(t, s.mainConfig(), `{"mcpServers":{"a":{}}}`)
	a := add(t, s, "Work")
	cfg := filepath.Join(s.Dir(a.ID), ".claude.json")
	write(t, cfg, `{broken`)
	if s.Sync(a.ID) == nil || read(t, cfg) != `{broken` {
		t.Fatal("a config that cannot be read must stay")
	}
}

func TestDeleteNeverFollowsALink(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	dir := s.Dir(a.ID)
	write(t, filepath.Join(dir, "cache", "x"), "x")
	os.Symlink(filepath.Join(s.Home, ".claude"), filepath.Join(dir, "cache", "deep"))
	s.Pick(a.ID)
	if kept, err := s.Delete(a.ID); err != nil || kept != "" {
		t.Fatal(kept, err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatal("still there", err)
	}
	if read(t, filepath.Join(s.Home, ".claude", "projects", "p", "chat.jsonl")) != "chat" ||
		read(t, filepath.Join(s.Home, ".claude", "settings.json")) != `{"model":"opus"}` {
		t.Fatal("the main account changed")
	}
	if len(s.List()) != 1 || s.Picked() != Main {
		t.Fatalf("%+v %q", s.List(), s.Picked())
	}
	for _, bad := range []string{Main, "..", "nope", "0123456789abcdef"} {
		if _, err := s.Delete(bad); err == nil {
			t.Errorf("deleted %q", bad)
		}
	}
}

// Only what is a link is safe in ~/.claude; the rest exists nowhere else.
func TestDeleteKeepsWhatIsOnlyThere(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work / Büro")
	dir := s.Dir(a.ID)
	os.Remove(filepath.Join(dir, "projects")) // something replaced the links
	write(t, filepath.Join(dir, "projects", "p", "mine.jsonl"), "only here")
	os.Remove(filepath.Join(dir, "settings.json"))
	write(t, filepath.Join(dir, "settings.json"), "mine")
	write(t, filepath.Join(dir, "statusline.sh"), "script") // not on any list
	os.Mkdir(filepath.Join(dir, "empty"), 0o700)
	os.Symlink(s.Home, filepath.Join(dir, "elsewhere"))
	for _, n := range []string{".credentials.json", ".credentials.json.tmp.12.ab", ".claude.json", ".claude.json.backup.17", ".config.json", ".oauth_refresh.lock/owner",
		".last-cleanup", ".update.lock", ".DS_Store", "history.jsonl", "backups/.claude.json.backup.1", "ide/1.lock", "cache/x"} {
		write(t, filepath.Join(dir, n), "state")
	}
	write(t, filepath.Join(dir, ".notes.md"), "mine") // the owner's, though it is hidden
	write(t, filepath.Join(dir, ".git", "HEAD"), "ref")
	want := []string{".git", ".notes.md", "projects", "settings.json", "statusline.sh"}
	if got := s.Unshared(a.ID); !slices.Equal(got, want) {
		t.Fatal(got)
	}
	kept, err := s.Delete(a.ID)
	if err != nil || filepath.Dir(kept) != s.Kept() {
		t.Fatal(kept, err)
	}
	if read(t, filepath.Join(kept, "projects", "p", "mine.jsonl")) != "only here" || read(t, filepath.Join(kept, "settings.json")) != "mine" {
		t.Fatal("changed on the way")
	}
	if read(t, filepath.Join(kept, ".notes.md")) != "mine" {
		t.Fatal("a hidden file of the owner's is gone")
	}
	if st, err := os.Stat(kept); err != nil || st.Mode().Perm() != 0o700 {
		t.Fatal(st, err)
	}
	list, _ := os.ReadDir(kept)
	if len(list) != len(want) {
		t.Fatal("kept more than it should", list)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatal("still there", err)
	}
	read(t, filepath.Join(s.Home, ".claude", "projects", "p", "chat.jsonl"))
}

func TestDeleteStopsWhenItCannotKeep(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	mine := filepath.Join(s.Dir(a.ID), "notes.md")
	write(t, mine, "only here")
	write(t, s.Kept(), "a file where the folder should go")
	if _, err := s.Delete(a.ID); err == nil || read(t, mine) != "only here" || !s.Has(a.ID) {
		t.Fatal("deleted without keeping", err)
	}
	os.Remove(s.Kept())
	if kept, err := s.Delete(a.ID); err != nil || read(t, filepath.Join(kept, "notes.md")) != "only here" {
		t.Fatal(kept, err)
	}
}

// An account folder swapped for a link must not lead the removal elsewhere.
func TestDeleteOfALinkedFolderRemovesTheLink(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	os.RemoveAll(s.Dir(a.ID))
	os.Symlink(filepath.Join(s.Home, ".claude"), s.Dir(a.ID))
	if got := s.Unshared(a.ID); len(got) != 0 {
		t.Fatal(got)
	}
	if kept, err := s.Delete(a.ID); err != nil || kept != "" {
		t.Fatal(kept, err)
	}
	read(t, filepath.Join(s.Home, ".claude", "settings.json"))
}

func TestPickAndRenamePersist(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	if err := s.Pick(a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Rename(Main, "Personal"); err != nil {
		t.Fatal(err)
	}
	again := New(filepath.Dir(s.Path), s.Home)
	again.Load()
	if again.Picked() != a.ID || again.Name(Main) != "Personal" || again.Name("gone") != "Other" {
		t.Fatalf("%q %q", again.Picked(), again.Name(Main))
	}
	if again.Pick("gone") == nil || again.Rename(a.ID, " \n ") == nil {
		t.Fatal("accepted nonsense")
	}
	if again.Rename(a.ID, strings.Repeat("x", 100)); len([]rune(again.Name(a.ID))) != MaxName {
		t.Fatal(again.Name(a.ID))
	}
}

// Typing a name must not write the file for each letter, nor lose the name.
func TestRenameSoonSavesOnceAfterAPause(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	s.pause = 50 * time.Millisecond
	was := read(t, s.Path)
	saved := make(chan error, 10)
	for _, n := range []string{"C", "Cl", "Client"} {
		if err := s.RenameSoon(a.ID, n, func(err error) { saved <- err }); err != nil {
			t.Fatal(err)
		}
		if s.Name(a.ID) != n || read(t, s.Path) != was {
			t.Fatal("not at once, or already written")
		}
	}
	select {
	case err := <-saved:
		if err != nil || !strings.Contains(read(t, s.Path), `"Client"`) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("never saved")
	}
	time.Sleep(3 * s.pause)
	if len(saved) != 0 {
		t.Fatal("saved more than once")
	}
	if s.RenameSoon(a.ID, "  ", nil) == nil || s.RenameSoon("gone", "x", nil) == nil {
		t.Fatal("accepted nonsense")
	}
}

func TestFlushSavesAWaitingName(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	s.pause = time.Hour
	s.RenameSoon(Main, "Personal", nil)
	s.RenameSoon(a.ID, "Client", nil)
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	again := New(filepath.Dir(s.Path), s.Home)
	if again.Load(); again.Name(Main) != "Personal" || again.Name(a.ID) != "Client" {
		t.Fatalf("%+v", again.List())
	}
	// Any other save takes a waiting name along.
	s.RenameSoon(Main, "Mine", nil)
	s.Pick(a.ID)
	if again.Load(); again.Name(Main) != "Mine" || again.Picked() != a.ID {
		t.Fatalf("%+v", again.List())
	}
	var none *Store
	if none.Flush() != nil {
		t.Fatal("the feature is off")
	}
}

// A name that could not be saved is tried again when Kaze closes.
func TestAFailedSaveIsReportedAndKept(t *testing.T) {
	s := store(t)
	add(t, s, "Work")
	s.pause = time.Millisecond
	path := s.Path
	write(t, filepath.Join(filepath.Dir(path), "blocked"), "")
	s.Path = filepath.Join(filepath.Dir(path), "blocked", "accounts.json")
	saved := make(chan error, 1)
	s.RenameSoon(Main, "Personal", func(err error) { saved <- err })
	select {
	case err := <-saved:
		if err == nil {
			t.Fatal("no error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no answer")
	}
	s.Path = path
	if err := s.Flush(); err != nil || !strings.Contains(read(t, path), "Personal") {
		t.Fatal(err)
	}
}

func TestLoadRefusesABadFile(t *testing.T) {
	for _, text := range []string{`{`, `{"version":2}`, `{"version":1,"accounts":[{"id":"../../x","name":"a"}]}`} {
		s := store(t)
		write(t, s.Path, text)
		if s.Load() == nil || len(s.List()) != 1 {
			t.Errorf("%s accepted", text)
		}
		if _, err := s.Add("Work"); err == nil {
			t.Errorf("%s: written over", text)
		}
	}
}

func TestFolderToAccount(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	for dir, want := range map[string]string{
		DefaultDir: Main, "": Unknown, s.Dir(a.ID): a.ID, s.Dir(a.ID) + "/": a.ID,
		filepath.Join(s.Home, ".claude"): Other, "/somewhere": Other, filepath.Join(s.Root, "gone"): Other,
	} {
		if got := s.ByDir(dir); got != want {
			t.Errorf("%q is %q, want %q", dir, got, want)
		}
	}
}

func TestCanonicalTranscript(t *testing.T) {
	s := store(t)
	a := add(t, s, "Work")
	main := filepath.Join(s.Home, ".claude", "projects", "p", "chat.jsonl")
	if got := s.Transcript(filepath.Join(s.Dir(a.ID), "projects", "p", "chat.jsonl")); got != main {
		t.Fatal(got)
	}
	for _, p := range []string{main, "", "/x/y", filepath.Join(s.Dir(a.ID), "other")} {
		if s.Transcript(p) != p {
			t.Errorf("%q changed", p)
		}
	}
}

func TestEnv(t *testing.T) {
	s := store(t)
	in := []string{"A=1", "CLAUDE_CONFIG_DIR=/mine", "B=2"}
	if got := s.Env(in, Main); !slices.Equal(got, in) {
		t.Fatal("one account changes nothing", got)
	}
	left := "CLAUDE_CONFIG_DIR=" + filepath.Join(s.Root, "0123456789abcdef") // Kaze started from one of its own tabs
	if got := s.Env([]string{"A=1", left}, Main); !slices.Equal(got, []string{"A=1"}) {
		t.Fatal(got)
	}
	a := add(t, s, "Work")
	if got := s.Env(in, Main); !slices.Equal(got, []string{"A=1", "B=2"}) {
		t.Fatal(got)
	}
	if got := s.Env(in, a.ID); !slices.Equal(got, []string{"A=1", "B=2", "CLAUDE_CONFIG_DIR=" + s.Dir(a.ID)}) {
		t.Fatal(got)
	}
	if in[1] != "CLAUDE_CONFIG_DIR=/mine" {
		t.Fatal("input changed")
	}
}

type doc struct{ n *orderedjson.Node }

func parse(t *testing.T, path string) doc {
	t.Helper()
	n, err := orderedjson.Parse([]byte(read(t, path)))
	if err != nil {
		t.Fatal(err)
	}
	return doc{n}
}

func (d doc) str(path string) string {
	n := d.n
	for _, k := range strings.Split(path, ".") {
		n = n.Get(k)
	}
	s, _ := n.Str()
	return s
}
