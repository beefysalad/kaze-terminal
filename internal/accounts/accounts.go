// Package accounts keeps the Claude folders of the owner's extra Claude
// accounts (KT-9). The main account is ~/.claude; each added one has a folder of
// its own that shares everything but the login by links. Claude does every login
// itself: nothing here reads, stores or copies one.
package accounts

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/beefysalad/kaze-terminal/internal/notify"
)

// Account ids that are not an added account's.
const (
	Unknown = ""      // nothing says which
	Main    = "main"  // ~/.claude, with EnvVar unset
	Other   = "other" // a folder Kaze did not make
)

// EnvVar is Claude Code's documented setting for its folder.
const EnvVar = "CLAUDE_CONFIG_DIR"

// DefaultDir is what a hook reports when EnvVar is unset.
const DefaultDir = notify.ConfigDefault

const (
	MaxName    = 32 // runes
	maxAdded   = 8
	maxFile    = 64 << 10
	maxConfig  = 32 << 20 // Claude keeps per-project history in its config
	configName = ".claude.json"
)

// shared are the items every account has in common. A folder that ~/.claude lacks
// is made there, so there is something to link to.
var shared = []struct {
	name string
	dir  bool
}{
	{"projects", true}, {"settings.json", false}, {"CLAUDE.md", false},
	{"skills", true}, {"agents", true}, {"commands", true}, {"plugins", true},
}

// Account is one Claude login by the owner's name for it.
type Account struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type file struct {
	Version int       `json:"version"`
	Picked  string    `json:"picked,omitempty"`
	Main    string    `json:"main,omitempty"`
	Added   []Account `json:"accounts,omitempty"`
}

type stamp struct {
	size int64
	at   time.Time
}

// Store is safe for concurrent use.
type Store struct {
	Path string // accounts.json
	Root string // holds one folder per added account
	Home string

	mu     sync.RWMutex
	f      file
	bad    error // the file could not be read, so it is not written over
	synced map[string][2]stamp
}

// New keeps its files in dir, Kaze's settings folder.
func New(dir, home string) *Store {
	return &Store{Path: filepath.Join(dir, "accounts.json"), Root: filepath.Join(dir, "claude-accounts"), Home: home, synced: map[string][2]stamp{}}
}

// ValidID says whether id can name an added account's folder.
func ValidID(id string) bool {
	if len(id) != 16 {
		return false
	}
	return strings.Trim(id, "0123456789abcdef") == ""
}

func cleanName(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if r := []rune(s); len(r) > MaxName {
		s = strings.TrimSpace(string(r[:MaxName]))
	}
	return s
}

// Load reads the file; none yet means only the main account.
func (s *Store) Load() error {
	f, err := readFile(s.Path)
	s.mu.Lock()
	defer s.mu.Unlock()
	if os.IsNotExist(err) {
		err = nil
	}
	s.f, s.bad = f, err
	return err
}

func readFile(path string) (file, error) {
	b, err := readBounded(path, maxFile)
	if err != nil {
		return file{}, err
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return file{}, err
	}
	if f.Version != 1 {
		return file{}, errors.New("unsupported accounts file version")
	}
	if len(f.Added) > maxAdded {
		return file{}, errors.New("too many accounts")
	}
	seen := map[string]bool{}
	for i := range f.Added {
		a := &f.Added[i]
		if a.Name = cleanName(a.Name); !ValidID(a.ID) || a.Name == "" || seen[a.ID] {
			return file{}, errors.New("invalid account in the accounts file")
		}
		seen[a.ID] = true
	}
	f.Main = cleanName(f.Main)
	return f, nil
}

func readBounded(path string, limit int64) ([]byte, error) {
	r, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = fmt.Errorf("%s is too large", filepath.Base(path))
	}
	return b, err
}

// change edits a copy, saves it and only then keeps it. The caller holds mu.
func (s *Store) change(edit func(*file)) error {
	if s.bad != nil {
		return fmt.Errorf("accounts.json can't be read: %w", s.bad)
	}
	f := s.f
	f.Added = slices.Clone(f.Added)
	edit(&f)
	f.Version = 1
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomic(s.Path, append(b, '\n')); err != nil {
		return err
	}
	s.f = f
	return nil
}

func writeAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	t, err := os.CreateTemp(filepath.Dir(path), ".kaze-*") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(t.Name())
	_, err = t.Write(b)
	if err == nil {
		err = t.Sync()
	}
	if cerr := t.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(t.Name(), path)
}

func (f *file) index(id string) int {
	return slices.IndexFunc(f.Added, func(a Account) bool { return a.ID == id })
}

func (f *file) mainName() string {
	if f.Main == "" {
		return "Main"
	}
	return f.Main
}

// List is every account, the main one first.
func (s *Store) List() []Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Account{{Main, s.f.mainName()}}, s.f.Added...)
}

// Several says whether there is more than one account, so there is anything to show.
func (s *Store) Several() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.f.Added) > 0
}

// Has says whether id is the main account or an added one.
func (s *Store) Has(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return id == Main || s.f.index(id) >= 0
}

// Name is the owner's name for id.
func (s *Store) Name(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if id == Main {
		return s.f.mainName()
	}
	if i := s.f.index(id); i >= 0 {
		return s.f.Added[i].Name
	}
	return "Other"
}

// Picked is the account new tabs use.
func (s *Store) Picked() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.f.index(s.f.Picked) >= 0 {
		return s.f.Picked
	}
	return Main
}

// Pick makes id the account new tabs use.
func (s *Store) Pick(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != Main && s.f.index(id) < 0 {
		return errors.New("that account no longer exists")
	}
	return s.change(func(f *file) { f.Picked = id })
}

// Rename gives id a new name.
func (s *Store) Rename(id, name string) error {
	if name = cleanName(name); name == "" {
		return errors.New("an account needs a name")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.f.index(id)
	if id != Main && i < 0 {
		return errors.New("that account no longer exists")
	}
	return s.change(func(f *file) {
		if id == Main {
			f.Main = name
		} else {
			f.Added[i].Name = name
		}
	})
}

// Dir is an added account's folder.
func (s *Store) Dir(id string) string { return filepath.Join(s.Root, id) }

func (s *Store) mainDir() string    { return filepath.Join(s.Home, ".claude") }
func (s *Store) mainConfig() string { return filepath.Join(s.Home, configName) }

// Add makes a folder for a new account; the owner signs in to it afterwards.
func (s *Store) Add(name string) (Account, error) {
	if name = cleanName(name); name == "" {
		return Account{}, errors.New("an account needs a name")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.f.Added) >= maxAdded {
		return Account{}, fmt.Errorf("Kaze keeps at most %d extra accounts", maxAdded)
	}
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Account{}, err
	}
	a := Account{ID: hex.EncodeToString(raw[:]), Name: name}
	if err := os.MkdirAll(s.Root, 0o700); err != nil {
		return Account{}, err
	}
	if err := os.Mkdir(s.Dir(a.ID), 0o700); err != nil {
		return Account{}, err
	}
	bad, err := s.link(a.ID)
	if err == nil && len(bad) > 0 {
		err = errors.New("could not link " + strings.Join(bad, ", "))
	}
	if err == nil {
		err = s.sync(a.ID)
	}
	if err == nil {
		err = s.change(func(f *file) { f.Added = append(f.Added, a) })
	}
	if err != nil {
		_ = s.removeDir(a.ID)
		return Account{}, err
	}
	return a, nil
}

// Check links shared items that are new in ~/.claude and names those in id's
// folder that are something else than Kaze's link. It never replaces one.
func (s *Store) Check(id string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f.index(id) < 0 {
		return nil
	}
	bad, err := s.link(id)
	if err != nil {
		return []string{err.Error()}
	}
	return bad
}

func (s *Store) link(id string) (bad []string, err error) {
	for _, it := range shared {
		from, at := filepath.Join(s.mainDir(), it.name), filepath.Join(s.Dir(id), it.name)
		if _, err := os.Lstat(at); err == nil {
			if to, err := os.Readlink(at); err != nil || to != from {
				bad = append(bad, it.name)
			}
			continue
		}
		if _, err := os.Stat(from); os.IsNotExist(err) {
			if !it.dir {
				continue // linked once it exists: Claude may replace a link to nothing
			}
			if err := os.MkdirAll(from, 0o700); err != nil {
				return bad, err
			}
		}
		if err := os.Symlink(from, at); err != nil {
			return bad, err
		}
	}
	return bad, nil
}

// Delete removes id's folder and forgets the account. Signing out comes first and
// is the caller's. Links are removed, never followed.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !ValidID(id) || s.f.index(id) < 0 {
		return errors.New("that account no longer exists")
	}
	if s.bad != nil {
		return s.bad
	}
	if err := s.removeDir(id); err != nil {
		return err
	}
	delete(s.synced, id)
	return s.change(func(f *file) {
		f.Added = slices.Delete(f.Added, f.index(id), f.index(id)+1)
		if f.Picked == id {
			f.Picked = ""
		}
	})
}

// removeDir unlinks the shared items before the rest. os.RemoveAll does not follow
// links either; this keeps ~/.claude safe even from a mistake there.
func (s *Store) removeDir(id string) error {
	dir := s.Dir(id)
	if st, err := os.Lstat(dir); err == nil && !st.IsDir() {
		return os.Remove(dir)
	}
	for _, it := range shared {
		at := filepath.Join(dir, it.name)
		if st, err := os.Lstat(at); err == nil && st.Mode()&os.ModeSymlink != 0 {
			if err := os.Remove(at); err != nil {
				return err
			}
		}
	}
	return os.RemoveAll(dir)
}

// ByDir is the account whose folder a hook reported.
func (s *Store) ByDir(dir string) string {
	switch dir {
	case "":
		return Unknown
	case DefaultDir:
		return Main
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	dir = filepath.Clean(dir)
	for _, a := range s.f.Added {
		if dir == s.Dir(a.ID) {
			return a.ID
		}
	}
	return Other
}

// Transcript is path by its place in ~/.claude, so a chat keeps one name whichever
// account it ran on last.
func (s *Store) Transcript(path string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.f.Added {
		if rest, ok := strings.CutPrefix(path, filepath.Join(s.Dir(a.ID), "projects")+string(filepath.Separator)); ok {
			return filepath.Join(s.mainDir(), "projects", rest)
		}
	}
	return path
}

// Env is env for a new shell on account id. With one account it only drops a
// setting left by a Kaze tab that this Kaze was started from.
func (s *Store) Env(env []string, id string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(env)+1)
	for _, e := range env {
		name, v, _ := strings.Cut(e, "=")
		if name == EnvVar && (len(s.f.Added) > 0 || filepath.Dir(filepath.Clean(v)) == s.Root) {
			continue
		}
		out = append(out, e)
	}
	if s.f.index(id) >= 0 {
		out = append(out, EnvVar+"="+s.Dir(id))
	}
	return out
}
