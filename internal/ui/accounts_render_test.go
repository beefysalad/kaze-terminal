package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/input"

	"github.com/beefysalad/kaze-terminal/internal/accounts"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// TestRenderAccounts writes PNGs of the account list and its settings.
func TestRenderAccounts(t *testing.T) {
	dir := os.Getenv("KAZE_ACCOUNTS_RENDER_DIR")
	if dir == "" {
		t.Skip("set KAZE_ACCOUNTS_RENDER_DIR to a folder")
	}
	for _, key := range []string{"midnight", "washi"} {
		th, _ := theme.ByKey(key)
		for _, size := range []image.Point{{X: 1200, Y: 760}, {X: 620, Y: 420}} {
			f := accountsWindow(t)
			f.opt.Config.ShowUsage, f.opt.Config.Motion = true, "off"
			f.applyTheme(th)
			f.add("A client with a long name indeed")
			resets := time.Now().Add(2 * time.Hour).Unix()
			f.acct = notify.Usage{FiveHour: &notify.Window{Pct: 91, Resets: resets}, Week: &notify.Window{Pct: 64, Resets: resets}}
			f.usageFor(f.work).FiveHour = &notify.Window{Pct: 8, Resets: resets}
			f.accts.page.ask = &fakeAsker{logins: map[string]accounts.Login{
				accounts.Main: {SignedIn: true, Email: "personal@example.com", Org: "1"}, f.work: {SignedIn: true, Email: "personal@example.com", Org: "1"}}}
			tb, _ := f.claude()
			f.hook(tb, notify.KindPrompt, accounts.DefaultDir)
			f.pickAccount(f.work)
			f.toggleAccountPopover()
			var r input.Router
			sizedFrame(t, f.window, &r, size.X, size.Y)
			name := key + "-" + size.String()
			savePNG(t, shot(t, f.window, &r, size), filepath.Join(dir, name+"-list.png"))
			f.openAgentSettings()
			f.posted(func() bool { return len(f.accts.page.logins) == 3 })
			sizedFrame(t, f.window, &r, size.X, size.Y)
			f.set.scroll = 740
			sizedFrame(t, f.window, &r, size.X, size.Y)
			savePNG(t, shot(t, f.window, &r, size), filepath.Join(dir, name+"-settings.png"))
		}
	}
}
