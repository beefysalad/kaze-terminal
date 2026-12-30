package accounts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// Login is what `claude auth status` says about an account. Claude keeps the
// login; this is only who it belongs to.
type Login struct {
	SignedIn bool   `json:"loggedIn"`
	Email    string `json:"email"`
	Org      string `json:"orgId"`
}

// Same says whether both are signed in as one and the same Claude account.
func (l Login) Same(o Login) bool {
	return l.SignedIn && o.SignedIn && l.Email != "" && l.Email == o.Email && l.Org == o.Org
}

// Status asks Claude who is signed in on id.
func (s *Store) Status(ctx context.Context, shell, env []string, id string) (Login, error) {
	out, err := s.claude(ctx, shell, env, id, "claude auth status")
	// The owner's shell files may print around it, and signed out exits with 1.
	i, j := bytes.IndexByte(out, '{'), bytes.LastIndexByte(out, '}')
	var l Login
	if i < 0 || j < i || json.Unmarshal(out[i:j+1], &l) != nil || !bytes.Contains(out[i:j+1], []byte(`"loggedIn"`)) {
		if err == nil {
			err = errors.New("unexpected answer")
		}
		return Login{}, errors.New("could not ask Claude: " + err.Error())
	}
	return l, nil
}

// SignOut signs id out through Claude and checks that it worked. Only for an added
// account: Kaze never signs the main one out.
func (s *Store) SignOut(ctx context.Context, shell, env []string, id string) error {
	if id == Main || !s.Has(id) {
		return errors.New("that account no longer exists")
	}
	l, err := s.Status(ctx, shell, env, id)
	if err != nil || !l.SignedIn {
		return err
	}
	_, outErr := s.claude(ctx, shell, env, id, "claude auth logout")
	if l, err = s.Status(ctx, shell, env, id); err != nil {
		return err
	}
	if l.SignedIn {
		if outErr != nil {
			return errors.New("Claude did not sign out: " + outErr.Error())
		}
		return errors.New("Claude did not sign out")
	}
	return nil
}

// claude runs a fixed command in the owner's login shell, which knows where Claude
// is: an app started from the Dock has a bare PATH. The setting is made inside the
// shell, after the owner's own files ran.
func (s *Store) claude(ctx context.Context, shell, env []string, id, command string) ([]byte, error) {
	if len(shell) == 0 {
		return nil, errors.New("no shell")
	}
	line := "unset " + EnvVar + "; " + command
	if s.Isolated || id != Main {
		line = "export " + EnvVar + "='" + strings.ReplaceAll(s.Dir(id), "'", `'\''`) + "'; " + command
	}
	cmd := exec.CommandContext(ctx, shell[0], "-l", "-i", "-c", line)
	cmd.Env = s.Env(env, id)
	cmd.Dir = s.Home
	cmd.WaitDelay = time.Second
	detach(cmd)
	return cmd.Output()
}
