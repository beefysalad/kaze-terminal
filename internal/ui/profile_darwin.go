package ui

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#import <AppKit/AppKit.h>
static void kzProfileTitle(CFTypeRef view, const char *text) {
 NSWindow *w = [(__bridge NSView *)view window];
 w.title = [NSString stringWithUTF8String:text];
}
static void kzProfileVisible(CFTypeRef view, int visible, uintptr_t match) {
 NSWindow *w = [(__bridge NSView *)view window];
 if (visible) {
  if (match && !(w.styleMask & NSWindowStyleMaskFullScreen)) {
   for (NSWindow *other in NSApp.windows) {
    if ((uintptr_t)(__bridge void *)other.contentView == match && !(other.styleMask & NSWindowStyleMaskFullScreen)) {
     NSRect frame = other.frame;
     if (other.screen) {
      NSRect usable = other.screen.visibleFrame;
      frame.size.width = MIN(usable.size.width, frame.size.width);
      frame.size.height = MIN(usable.size.height, frame.size.height);
     }
     if (!NSEqualRects(w.frame,frame)) [w setFrame:frame display:NO];
     break;
    }
   }
  }
  if ([w isMiniaturized]) [w deminiaturize:nil];
  [w makeKeyAndOrderFront:nil];
 } else {
  [w orderOut:nil];
 }
}
*/
import "C"
import "unsafe"

// A Gio title option also reconfigures the window size using the main screen's
// scale, which can differ from the backing scale of a hidden profile.
func (win *window) profileTitle(title string) bool {
	b := win.lights
	if b == nil || b.attachedView() == 0 {
		return false
	}
	gen := b.generation()
	b.run(func() {
		if b.current(gen) {
			if view := b.attachedView(); view != 0 {
				str := C.CString(title)
				defer C.free(unsafe.Pointer(str))
				C.kzProfileTitle(C.CFTypeRef(view), str)
			}
		}
	})
	return true
}

func (win *window) presentProfile(show bool, match uintptr) {
	b := win.lights
	if b == nil {
		return
	}
	gen := b.generation()
	b.run(func() {
		if b.current(gen) {
			if v := b.attachedView(); v != 0 {
				var visible C.int
				if show {
					visible = 1
				}
				C.kzProfileVisible(C.CFTypeRef(v), visible, C.uintptr_t(match))
			}
		}
	})
}
