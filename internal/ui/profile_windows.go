package ui

import (
	"gioui.org/io/system"
	"golang.org/x/sys/windows"
	"syscall"
	"unsafe"
)

var profileUser32 = syscall.NewLazyDLL("user32.dll")
var profileShowWindow = profileUser32.NewProc("ShowWindowAsync")
var profileGetRect = profileUser32.NewProc("GetWindowRect")
var profileSetPos = profileUser32.NewProc("SetWindowPos")

func (win *window) presentProfile(show bool, match uintptr) {
	h := win.hwnd.Load()
	if h == 0 {
		return
	}
	if show {
		if match != 0 {
			var r windows.Rect
			if ok, _, _ := profileGetRect.Call(match, uintptr(unsafe.Pointer(&r))); ok != 0 {
				// SWP_NOZORDER | SWP_NOACTIVATE | SWP_ASYNCWINDOWPOS
				profileSetPos.Call(h, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x4014)
			}
		}
		profileShowWindow.Call(h, windows.SW_SHOW)
		go win.w.Perform(system.ActionRaise)
	} else {
		profileShowWindow.Call(h, windows.SW_HIDE)
	}
}
