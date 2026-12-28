package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/accounts"
)

// With a menu open (/model, /config, /permissions) Claude 2.1.358 takes the first
// two Ctrl+C to close the menu and quits on the next two.
func TestSwitchClosesClaudeBehindAMenu(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.pickAccount(f.work)
	f.tick(time.Second)
	waitSent(t, p, "\x03\x03") // it may only need a moment
	f.tick(time.Second)
	waitSent(t, p, "\x03\x03\x03\x03")
	f.prompt(tb, p)
	f.tick(100 * time.Millisecond)
	sentSoon(t, p, "--resume '"+chatID+"'\r")
	f.wantAccount(tb, f.work)
}

func TestSwitchAsksOnlyTwice(t *testing.T) {
	f := accountsWindow(t)
	tb, p := f.claude()
	f.pickAccount(f.work)
	for range 2 * switchQuitFor / time.Second {
		f.tick(time.Second)
	}
	waitSent(t, p, "\x03\x03\x03\x03")
	f.wantNotice("did not close")
	f.wantAccount(tb, accounts.Main)
}

// Whatever else is in front by then gets no Ctrl+C.
func TestSwitchAsksAgainOnlyWhileClaudeIsInFront(t *testing.T) {
	for _, front := range []tabFront{frontShell, frontOther, frontUnknown} {
		f := accountsWindow(t)
		tb, p := f.claude()
		f.pickAccount(f.work)
		f.front[tb.ID] = front
		f.tick(2 * time.Second)
		f.tick(2 * time.Second)
		if n := strings.Count(p.sent(), "\x03"); n > 2 {
			t.Errorf("front %d got %d Ctrl+C", front, n)
		}
	}
}
