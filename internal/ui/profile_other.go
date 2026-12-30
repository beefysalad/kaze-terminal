//go:build !windows && !darwin

package ui

import "gioui.org/io/system"

func (win *window) presentProfile(show bool, _ uintptr) {
	if show {
		win.perform(system.ActionRaise)
	} else {
		win.perform(system.ActionMinimize)
	}
}
