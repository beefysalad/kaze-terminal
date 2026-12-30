package profiles

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Provider directories are selected when a tab starts. Credentials stay with the CLI.
type Selection struct{ Codex, GitHub string }
type Account struct{ ID, Name string }
type provider struct {
	Picked   string
	Accounts []Account
}
type Providers struct {
	dir  string
	data map[string]provider
}

func LoadProviders(dir string) (*Providers, error) {
	p := &Providers{dir: dir, data: map[string]provider{}}
	b, err := read(filepath.Join(dir, "provider-accounts.json"))
	if err != nil {
		return nil, err
	}
	if b != nil {
		if err = json.Unmarshal(b, &p.data); err != nil || len(p.data) != 2 {
			return nil, errors.New("invalid provider-accounts.json")
		}
	}
	for _, k := range []string{"codex", "github"} {
		if b == nil {
			p.data[k] = provider{"main", []Account{{"main", "Main"}}}
		}
		v := p.data[k]
		if len(v.Accounts) == 0 || v.Accounts[0].ID != "main" || !p.has(k, v.Picked) {
			return nil, errors.New("invalid default account")
		}
		for i, a := range v.Accounts {
			if !validName(a.Name) {
				return nil, errors.New("invalid account name")
			}
			if i > 0 {
				if !validID(a.ID) {
					return nil, errors.New("invalid provider ID")
				}
				if err := checkDir(p.Dir(k, a.ID)); err != nil {
					return nil, err
				}
			}
		}
	}
	return p, nil
}
func validName(s string) bool {
	return s != "" && strings.TrimSpace(s) == s && strings.IndexFunc(s, unicode.IsControl) < 0 && utf8.RuneCountInString(s) <= 32
}
func (p *Providers) List(k string) []Account { return slices.Clone(p.data[k].Accounts) }
func (p *Providers) has(k, id string) bool {
	for _, a := range p.data[k].Accounts {
		if a.ID == id {
			return true
		}
	}
	return false
}
func (p *Providers) Current() Selection {
	return Selection{p.data["codex"].Picked, p.data["github"].Picked}
}
func (p *Providers) Dir(k, id string) string {
	if !validID(id) || (k != "codex" && k != "github") {
		return ""
	}
	return filepath.Join(p.dir, k+"-"+id)
}
func (p *Providers) save(k string, v provider) error {
	old := p.data[k]
	p.data[k] = v
	b, err := json.MarshalIndent(p.data, "", "  ")
	if err == nil {
		var f *os.File
		f, err = os.CreateTemp(p.dir, ".providers-*")
		if err == nil {
			defer os.Remove(f.Name())
			_, err = f.Write(b)
			if err == nil {
				err = f.Sync()
			}
			if e := f.Close(); err == nil {
				err = e
			}
			if err == nil {
				err = os.Rename(f.Name(), filepath.Join(p.dir, "provider-accounts.json"))
			}
		}
	}
	if err != nil {
		p.data[k] = old
	}
	return err
}
func (p *Providers) Pick(k, id string) error {
	if !p.has(k, id) {
		return errors.New("unknown account")
	}
	v := p.data[k]
	v.Picked = id
	return p.save(k, v)
}
func (p *Providers) Add(k, name string) error {
	name = strings.TrimSpace(name)
	v, ok := p.data[k]
	if !ok || !validName(name) || len(v.Accounts) >= 9 {
		return errors.New("use 1 to 32 characters and at most 9 accounts")
	}
	for _, a := range v.Accounts {
		if strings.EqualFold(a.Name, name) {
			return errors.New("duplicate account name")
		}
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return err
	}
	id := hex.EncodeToString(token[:])
	dir := p.Dir(k, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	v.Picked = id
	v.Accounts = append(slices.Clone(v.Accounts), Account{id, name})
	if err := p.save(k, v); err != nil {
		os.Remove(dir)
		return err
	}
	return nil
}
func (p *Providers) Valid(s Selection) bool {
	return p.has("codex", s.Codex) && p.has("github", s.GitHub)
}
func (p *Providers) Env(env []string, s Selection) []string {
	for _, pair := range [][3]string{{"codex", s.Codex, "CODEX_HOME"}, {"github", s.GitHub, "GH_CONFIG_DIR"}} {
		k, id, key := pair[0], pair[1], pair[2]
		if id == "main" {
			continue
		}
		out := make([]string, 0, len(env)+1)
		for _, e := range env {
			name, _, _ := strings.Cut(e, "=")
			name = strings.ToUpper(name)
			if k == "codex" && (strings.HasPrefix(name, "CODEX_") || strings.HasPrefix(name, "OPENAI_")) || k == "github" && (strings.HasPrefix(name, "GH_") || strings.HasPrefix(name, "GITHUB_")) {
				continue
			}
			out = append(out, e)
		}
		env = append(out, key+"="+p.Dir(k, id))
	}
	return env
}
