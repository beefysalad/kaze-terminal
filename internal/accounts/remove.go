package accounts

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// own is what Claude keeps in an account's folder for that login and this machine.
// It goes with the account, and so does what isLogin names. Anything else is kept,
// since it may exist nowhere else.
var own = []string{
	".DS_Store", ".deep-link-register-failed", ".last-cleanup", ".last-update-result.json", ".storage-write.lock", ".update.lock",
	"backups", "cache", "child-logs", "daemon", "daemon.lock", "daemon.log", "debug", "history.jsonl", "ide", "image-cache",
	"logs", "paste-cache", "policy-limits.json", "remote", "remote-settings.json", "seed-admin", "session-env", "sessions",
	"shell-snapshots", "stats-cache.json", "statsig", "teams", "telemetry", "todos",
}

// isLogin says whether n, in an account's folder, can hold its login: a config or
// credentials file of Claude's, a backup or half-written copy of one, or a lock on
// it. These must never be kept.
func isLogin(n string) bool {
	for _, f := range []string{".claude.json", ".config.json"} {
		if n == f || strings.HasPrefix(n, f+".") {
			return true
		}
	}
	return strings.HasPrefix(n, ".") && (strings.Contains(n, "credentials") || strings.Contains(n, "oauth"))
}

// Kept is where Delete puts what only an account's own folder had.
func (s *Store) Kept() string { return s.Root + "-kept" }

// Unshared names what Delete would keep: files of id that are not in ~/.claude.
func (s *Store) Unshared(id string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.f.index(id) < 0 {
		return nil
	}
	keep, _, _ := s.contents(id)
	return keep
}

// contents splits id's folder into what must be kept and what goes with it. An empty
// folder and a link hold nothing of their own.
func (s *Store) contents(id string) (keep, drop []string, err error) {
	dir := s.Dir(id)
	if st, err := os.Lstat(dir); err == nil && !st.IsDir() {
		return nil, nil, nil // Delete takes only the link away
	}
	list, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	for _, e := range list {
		n := e.Name()
		goes := e.Type()&os.ModeSymlink != 0 || isLogin(n) || slices.Contains(own, n)
		if !goes && e.IsDir() {
			in, err := os.ReadDir(filepath.Join(dir, n))
			goes = err == nil && len(in) == 0
		}
		if goes {
			drop = append(drop, n)
		} else {
			keep = append(keep, n)
		}
	}
	return keep, drop, nil
}

// Delete removes id's folder and forgets the account. Signing out comes first and
// is the caller's. Links are removed, never followed. What is not shared moves to a
// folder in Kept first; kept is that folder, "" when there was nothing to move.
func (s *Store) Delete(id string) (kept string, err error) {
	defer s.lock()()
	i := s.f.index(id)
	if !ValidID(id) || i < 0 {
		return "", errors.New("that account no longer exists")
	}
	if s.bad != nil {
		return "", s.bad
	}
	if kept, err = s.removeDir(s.f.Added[i]); err == nil {
		delete(s.synced, id)
		err = s.change(func(f *file) {
			f.Added = slices.Delete(f.Added, i, i+1)
			if f.Picked == id {
				f.Picked = ""
			}
		})
	}
	if err != nil && kept != "" {
		err = fmt.Errorf("%w (some files are now in %s)", err, kept)
	}
	return kept, err
}

// removeDir deletes only what contents names and then the empty folder, never the
// folder with whatever is in it: a Claude started elsewhere may still write there.
func (s *Store) removeDir(a Account) (kept string, err error) {
	dir := s.Dir(a.ID)
	if st, err := os.Lstat(dir); err == nil && !st.IsDir() {
		return "", os.Remove(dir)
	}
	keep, drop, err := s.contents(a.ID)
	if err != nil {
		return "", err
	}
	if len(keep) > 0 {
		if err := os.MkdirAll(s.Kept(), 0o700); err != nil {
			return "", err
		}
		to, err := os.MkdirTemp(s.Kept(), folderName(a.Name)+"-*") // mode 0700
		if err != nil {
			return "", err
		}
		for _, n := range keep {
			if err := os.Rename(filepath.Join(dir, n), filepath.Join(to, n)); err != nil {
				_ = os.Remove(to) // when nothing moved yet
				return kept, err
			}
			kept = to
		}
	}
	for _, n := range drop {
		if err := os.RemoveAll(filepath.Join(dir, n)); err != nil { // of a link, only the link
			return kept, err
		}
	}
	if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
		return kept, err
	}
	return kept, nil
}

// folderName is name as a plain folder name.
func folderName(name string) string {
	s := strings.Trim(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, name), "-")
	if s == "" {
		return "account"
	}
	return s
}
