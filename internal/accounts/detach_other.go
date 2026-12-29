//go:build !unix

package accounts

import "os/exec"

func detach(*exec.Cmd) {}
