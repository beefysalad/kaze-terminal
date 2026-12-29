package accounts

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/beefysalad/kaze-terminal/internal/orderedjson"
)

// projectKeys are what the owner answered per project: trust, and MCP servers.
var projectKeys = []string{
	"hasTrustDialogAccepted", "mcpServers", "enabledMcpjsonServers", "disabledMcpjsonServers", "disabledMcpServers",
}

// firstRunKeys stop Claude's first-run screens from covering a chat that moved to
// a new account. Copied only while the account has none.
var firstRunKeys = []string{"hasCompletedOnboarding", "lastOnboardingVersion", "theme"}

// Sync copies MCP servers and trusted folders from the main account's config into
// id's. The caller makes sure that no Claude runs on id, since Claude rewrites the
// file. Keys are named one by one: account details can never come along.
func (s *Store) Sync(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f.index(id) < 0 {
		return nil // the main account is the source
	}
	return s.sync(id)
}

func (s *Store) sync(id string) error {
	from, to := s.mainConfig(), filepath.Join(s.Dir(id), configName)
	if _, err := os.Stat(from); os.IsNotExist(err) {
		return nil
	}
	if now := stampOf(from, to); now == s.synced[id] {
		return nil
	}
	src, _, err := readConfig(from)
	if err != nil {
		return err
	}
	dst, was, err := readConfig(to)
	if os.IsNotExist(err) {
		dst, err = orderedjson.Object(), nil
	}
	if err != nil {
		return err
	}
	for _, k := range firstRunKeys {
		if v := src.Get(k); v != nil && dst.Get(k) == nil {
			dst.Set(k, v)
		}
	}
	merge(dst, "mcpServers", src.Get("mcpServers"))
	if p := src.Get("projects"); p != nil && p.Kind == '{' {
		for i, path := range p.Keys {
			copyProject(dst, path, p.Vals[i])
		}
	}
	if b := dst.Encode(); !bytes.Equal(b, was) {
		if err := writeAtomic(to, b); err != nil {
			return err
		}
	}
	s.synced[id] = stampOf(from, to)
	return nil
}

// stampOf tells whether either file changed; a missing one counts as empty.
func stampOf(from, to string) (at [2]stamp) {
	for i, p := range []string{from, to} {
		if st, err := os.Stat(p); err == nil {
			at[i] = stamp{st.Size(), st.ModTime()}
		}
	}
	return at
}

func copyProject(dst *orderedjson.Node, path string, from *orderedjson.Node) {
	for _, k := range projectKeys {
		v := from.Get(k)
		if v == nil || v.Kind != 0 && len(v.Vals) == 0 || v.Raw == "false" || v.Raw == "null" {
			continue // an answer the main account never gave
		}
		p := child(child(dst, "projects"), path)
		if v.Kind == '{' {
			merge(p, k, v)
		} else {
			p.Set(k, v)
		}
	}
}

// child is n's object under key, made when there is none.
func child(n *orderedjson.Node, key string) *orderedjson.Node {
	c := n.Get(key)
	if c == nil || c.Kind != '{' {
		c = orderedjson.Object()
		n.Set(key, c)
	}
	return c
}

// merge puts from's entries into n's object under key; from wins on a clash.
func merge(n *orderedjson.Node, key string, from *orderedjson.Node) {
	if from == nil || from.Kind != '{' || len(from.Keys) == 0 {
		return
	}
	c := child(n, key)
	for i, k := range from.Keys {
		c.Set(k, from.Vals[i])
	}
}

func readConfig(path string) (*orderedjson.Node, []byte, error) {
	b, err := readBounded(path, maxConfig)
	if err != nil {
		return nil, nil, err
	}
	n, err := orderedjson.Parse(b)
	if err == nil && n.Kind != '{' {
		err = errors.New("not an object")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return n, b, nil
}
