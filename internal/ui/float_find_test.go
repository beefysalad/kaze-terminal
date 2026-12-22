package ui

import (
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"gioui.org/io/input"

	"github.com/beefysalad/kaze-terminal/internal/config"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

// Soft redesign: the find bar and the two banners.

func TestSoftFindBar(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, st, r, a, _, _, _ := memberWindow(t)
		th, _ := theme.ByKey(key)
		win.applyTheme(th)
		lines(t, st, 0, a, "warn", "warn")
		findKey(t, win, r)
		setFind(t, win, r, "warn")
		img := shot(t, win, r, softSize)
		h, pop := win.find.hits, win.ui.th.ToastBG
		if h.bar.Dy() != 40 || h.close.Dy() != 28 {
			t.Errorf("%s: bar %v, close %v; want 40 and 28 high", key, h.bar, h.close)
		}
		if pxNear(img, h.bar.Min.Add(image.Pt(3, 3)), pop, 1) {
			t.Errorf("%s: the bar's corner is not rounded at 14", key)
		}
		// Space, not a line, parts the count from the buttons.
		mid := h.bar.Min.Y + h.bar.Dy()/2
		for x := h.count.Max.X; x < h.caseBtn.Min.X; x++ {
			if !pxNear(img, image.Pt(x, mid), pop, 2) {
				t.Errorf("%s: a line at x %d: %v", key, x, img.RGBAAt(x, mid))
				break
			}
		}
	}
}

// bannerFills checks a banner's surface and its buttons' fills: the first of
// want is the primary button's kind.
func bannerFills(t *testing.T, key string, img *image.RGBA, win *window, hits []bannerHit, primary bannerKind) {
	t.Helper()
	pop, k := win.ui.th.ToastBG, win.ui.bars
	body := hits[0].rect
	if pxNear(img, body.Min.Add(image.Pt(3, 3)), pop, 1) {
		t.Errorf("%s: the banner's corner %v is not rounded at 14", key, body)
	}
	for _, h := range hits[1:] {
		want := k.soft.fill
		if h.kind == primary {
			want = k.primary.fill
		}
		p := image.Pt(h.rect.Min.X+5, h.rect.Min.Y+h.rect.Dy()/2)
		if !pxNear(img, p, want, 2) || h.rect.Dy() != 30 {
			t.Errorf("%s: button %d %v is %v, want %v, 30 high", key, h.kind, h.rect, img.RGBAAt(p.X, p.Y), want)
		}
		// Radius 10: the very corner is the banner's surface.
		if !pxNear(img, h.rect.Min, pop, 8) {
			t.Errorf("%s: button %v has no rounded corner: %v", key, h.rect, img.RGBAAt(h.rect.Min.X, h.rect.Min.Y))
		}
	}
}

func TestSoftWorkspaceBanner(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		f := newRunFixture(t)
		f.win.opt.Config = config.Default()
		th, _ := theme.ByKey(key)
		f.win.applyTheme(th)
		f.win.runWorkspace("ws_samurai")
		var r input.Router
		size := image.Pt(1000, 600)
		sizedFrame(t, f.win, &r, size.X, size.Y)
		f.theRun().members[0].run.State = workspaces.NeedsConfirmation
		img := shot(t, f.win, &r, size)
		if len(f.win.wsr.hits) != 3 {
			t.Fatalf("%s: hits %v", key, f.win.wsr.hits)
		}
		bannerFills(t, key, img, f.win, f.win.wsr.hits, bannerRun)
	}
}

func TestSoftWorkerConsent(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, _ := workerWindow(t)
		win.opt.Config.Orchestrator.Confirm = "first"
		th, _ := theme.ByKey(key)
		win.applyTheme(th)
		win.agents = map[tabs.TabID]agentState{1: {claude: true, running: true, shellAt: shellSeq(win.mgr.Active())}}
		req := consentRequest("t1")
		req.req.CWD = filepath.Join(win.opt.Dir, ".")
		win.holdWorkerConsent(req)
		var r input.Router
		size := image.Pt(1000, 600)
		sizedFrame(t, win, &r, size.X, size.Y)
		img := shot(t, win, &r, size)
		if len(win.consent.hits) != 3 {
			t.Fatalf("%s: hits %v", key, win.consent.hits)
		}
		bannerFills(t, key, img, win, win.consent.hits, bannerRun)
	}
}

// A button's words read on its fill in every theme.
func TestSoftButtonsReadInEveryTheme(t *testing.T) {
	for _, th := range theme.All() {
		c := newChrome()
		c.setTheme(th)
		for name, ink := range map[string]pillInk{"primary": c.bars.primary, "soft": c.bars.soft} {
			if r := contrast(ink.text, ink.fill); r < 4.5 {
				t.Errorf("%s: %s button %.2f:1", th.Key, name, r)
			}
		}
		for name, fg := range map[string]color.NRGBA{"title": c.bars.popFG, "muted": c.bars.popMuted, "needs": c.bars.popNeeds} {
			if r := contrast(fg, th.UI.ToastBG); r < 4.5 {
				t.Errorf("%s: %s on Pop %.2f:1", th.Key, name, r)
			}
		}
	}
}
