//go:build unix

package accounts

import (
	"os/exec"
	"syscall"
)

// detach gives the interactive shell a session of its own, so it cannot stop on, or
// take over, the terminal that Kaze was started from.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
