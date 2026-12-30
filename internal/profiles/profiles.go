// Package profiles resolves stable Kaze roots. Personal keeps its original paths.
package profiles

import (
	"bytes"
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

	"github.com/beefysalad/kaze-terminal/internal/sessionstate"
)

const Personal = "personal"

type Profile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color int    `json:"color"`
}
type index struct {
	Version  int       `json:"version"`
	Last     string    `json:"last"`
	Profiles []Profile `json:"profiles"`
}
type Registry struct {
	mu   sync.RWMutex
	path string
	data index
	raw  []byte
}

func (r *Registry) List() []Profile {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Clone(r.data.Profiles)
}
func (r *Registry) Last() string { r.mu.RLock(); defer r.mu.RUnlock(); return r.data.Last }
func validID(id string) bool {
	_, err := hex.DecodeString(id)
	return len(id) == 32 && err == nil && id == strings.ToLower(id)
}
func (r *Registry) Path(id string) string {
	if id == Personal {
		return r.path
	}
	if !validID(id) {
		return ""
	}
	return filepath.Join(filepath.Dir(r.path), "profiles", id, "config.toml")
}
func checkDir(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("invalid profile directory %s", path)
	}
	return nil
}
func (r *Registry) Check(id string) error {
	if id == Personal {
		return nil
	}
	if !validID(id) {
		return errors.New("invalid profile ID")
	}
	dir := filepath.Dir(r.Path(id))
	if err := checkDir(filepath.Dir(dir)); err != nil {
		return err
	}
	if err := checkDir(dir); err != nil {
		return err
	}
	for _, name := range []string{".claude", ".codex", "gh", ".config", ".local", ".cache"} {
		if err := checkDir(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}
func validate(d index) error {
	if d.Version != 1 || len(d.Profiles) == 0 || d.Profiles[0].ID != Personal {
		return errors.New("invalid or unsupported profiles.json")
	}
	seen := map[string]bool{}
	for i, p := range d.Profiles {
		if seen[p.ID] || i > 0 && !validID(p.ID) || p.Color < 0 || p.Color >= 6 {
			return errors.New("invalid profile ID or color")
		}
		seen[p.ID] = true
		if !validName(p.Name) {
			return errors.New("use a name of 1 to 32 characters")
		}
		for _, o := range d.Profiles[:i] {
			if strings.EqualFold(o.Name, p.Name) {
				return errors.New("that profile name is already in use")
			}
		}
	}
	if !seen[d.Last] {
		return errors.New("unknown last profile")
	}
	return nil
}
func read(path string) ([]byte, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if len(b) == 0 || len(b) >= 1<<20 {
		return nil, errors.New("invalid profiles.json size")
	}
	return b, err
}
func Open(path string) (*Registry, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("configuration directory unavailable")
	}
	root := filepath.Dir(path)
	b, err := read(filepath.Join(root, "profiles.json"))
	if err != nil {
		return nil, err
	}
	d := index{Version: 1, Last: Personal, Profiles: []Profile{{Personal, "Personal", 0}}}
	if b != nil {
		d = index{}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&d); err != nil {
			return nil, err
		}
		if !json.Valid(b) {
			return nil, errors.New("invalid profiles.json")
		}
	} else if items, e := os.ReadDir(filepath.Join(root, "profiles")); len(items) > 0 || e != nil && !os.IsNotExist(e) {
		return nil, errors.New("profiles.json missing, existing profiles preserved")
	}
	if err := validate(d); err != nil {
		return nil, err
	}
	return &Registry{path: path, data: d, raw: b}, nil
}
func (r *Registry) write(d index, prepare func() error) error {
	if err := validate(d); err != nil {
		return err
	}
	dir := filepath.Dir(r.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, "profiles.json")
	l, err := sessionstate.AcquireFile(path + ".lock")
	if err != nil {
		return err
	}
	defer l.Close()
	prev, err := read(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(prev, r.raw) {
		return errors.New("profiles changed in another instance, reopen Kaze")
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	if len(b) >= 1<<20 {
		return errors.New("profile registry full")
	}
	f, err := os.CreateTemp(dir, ".profiles-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if prepare != nil {
		if err = prepare(); err != nil {
			return err
		}
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	r.data, r.raw = d, b
	return nil
}
func (r *Registry) Create(name string, color int, init func(string) error) (Profile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return Profile{}, err
	}
	p := Profile{hex.EncodeToString(token[:]), strings.TrimSpace(name), color}
	d := r.data
	d.Profiles = append(slices.Clone(d.Profiles), p)
	dir := filepath.Dir(r.Path(p.ID))
	parent := filepath.Dir(dir)
	created := false
	err := r.write(d, func() error {
		if err := os.Mkdir(parent, 0700); err != nil && !os.IsExist(err) {
			return err
		}
		if err := checkDir(parent); err != nil {
			return err
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
		created = true
		for _, name := range []string{".claude", ".codex", "gh", ".config", ".local", ".cache"} {
			if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
				return err
			}
		}
		if init != nil {
			return init(r.Path(p.ID))
		}
		return nil
	})
	if err != nil && created {
		os.RemoveAll(dir)
	}
	return p, err
}
func (r *Registry) Edit(id, name string, color int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.data
	d.Profiles = slices.Clone(d.Profiles)
	for i, p := range d.Profiles {
		if p.ID == id {
			d.Profiles[i] = Profile{id, strings.TrimSpace(name), color}
			return r.write(d, nil)
		}
	}
	return errors.New("profile unavailable")
}
func (r *Registry) Focus(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.data.Last == id {
		return nil
	}
	d := r.data
	d.Last = id
	return r.write(d, nil)
}
