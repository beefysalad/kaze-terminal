package accounts

import (
	"os"
	"path/filepath"
)

// sharedItem is an entry of ~/.claude that every account has in common.
type sharedItem struct {
	name string
	dir  bool // made in ~/.claude when it is missing, so there is something to link to
	chat bool // Claude's own files for a chat, by chat: they belong with projects
}

// shared follows Claude Code's own list of what is in ~/.claude
// (code.claude.com/docs/en/claude-directory): what the owner writes, and what a chat
// needs to go on. It must never name anything that holds, or could hold, a login:
// .credentials.json, .claude.json and its backups, ide, channels, remote. Prompt
// history, caches and the state of running sessions stay per account too.
var shared = []sharedItem{
	{name: "projects", dir: true}, {name: "settings.json"}, {name: "CLAUDE.md"},
	{name: "skills", dir: true}, {name: "agents", dir: true}, {name: "commands", dir: true}, {name: "plugins", dir: true},
	// With EnvVar set, Claude Code 2.1.347 and later never look in ~/.claude for these.
	{name: "rules", dir: true}, {name: "output-styles", dir: true}, {name: "themes", dir: true},
	{name: "workflows", dir: true}, {name: "agent-memory", dir: true}, {name: "keybindings.json"}, {name: "loop.md"},
	// Rewinding edits, the plan and the task list of a chat that moved.
	{name: "file-history", dir: true, chat: true}, {name: "plans", dir: true, chat: true}, {name: "tasks", dir: true, chat: true},
}

// link links what is not linked yet and names the items it could not link. A real
// file or folder in the way stays, except that an empty folder is replaced and that
// chat files move to ~/.claude, never over another file.
func (s *Store) link(id string) (bad []string) {
	_ = os.MkdirAll(s.Dir(id), 0o700)
	if st, err := os.Lstat(s.Dir(id)); err != nil || !st.IsDir() {
		return []string{"its folder"} // never work through a link that may lead into ~/.claude
	}
	for _, it := range shared {
		if !linkItem(it, filepath.Join(s.mainDir(), it.name), filepath.Join(s.Dir(id), it.name)) {
			bad = append(bad, it.name)
		}
	}
	return bad
}

func linkItem(it sharedItem, from, at string) bool {
	if st, err := os.Lstat(at); err == nil {
		if st.Mode()&os.ModeSymlink != 0 {
			to, err := os.Readlink(at)
			return err == nil && to == from
		}
		if !it.dir || !st.IsDir() {
			return false
		}
		if it.chat {
			moveInto(from, at)
		}
		if os.Remove(at) != nil { // only ever removes an empty folder
			return false
		}
	}
	if _, err := os.Stat(from); os.IsNotExist(err) {
		if !it.dir {
			return true // linked once it exists: Claude may replace a link to nothing
		}
		if os.MkdirAll(from, 0o700) != nil {
			return false
		}
	}
	return os.Symlink(from, at) == nil
}

// moveInto moves what is in the folder at to the folder to and leaves behind
// whatever is there already.
func moveInto(to, at string) {
	if os.MkdirAll(to, 0o700) != nil {
		return
	}
	list, err := os.ReadDir(at)
	if err != nil {
		return
	}
	for _, e := range list {
		old, now := filepath.Join(at, e.Name()), filepath.Join(to, e.Name())
		st, err := os.Lstat(now)
		switch {
		case e.Type().IsRegular():
			if os.Link(old, now) == nil { // unlike a rename, fails when now exists
				_ = os.Remove(old)
			}
		case !e.IsDir(): // a link or a socket stays
		case os.IsNotExist(err):
			_ = os.Rename(old, now)
		case err == nil && st.IsDir():
			moveInto(now, old)
			_ = os.Remove(old)
		}
	}
}
