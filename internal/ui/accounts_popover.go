package ui

type accountPopover struct{ open bool }

func (win *window) toggleAccountPopover() { win.accts.pop.open = !win.accts.pop.open; win.redraw() }
