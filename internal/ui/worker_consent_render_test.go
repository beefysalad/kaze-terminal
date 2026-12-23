package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

func TestWorkerConsentBannerRenders(t *testing.T) {
	dir := os.Getenv("KAZE_CONSENT_RENDER_DIR")
	if dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"midnight", "washi"} {
		for _, size := range []image.Point{image.Pt(1200, 800), image.Pt(560, 640)} {
			t.Run(fmt.Sprintf("%s-%dx%d", key, size.X, size.Y), func(t *testing.T) {
				win, _ := workerWindow(t)
				win.opt.Config.Orchestrator.Confirm = "first"
				th, _ := theme.ByKey(key)
				win.applyTheme(th)
				win.agents = map[tabs.TabID]agentState{1: {claude: true, running: true, shellAt: shellSeq(win.mgr.Active())}}
				r := consentRequest("t1")
				r.req.CWD = filepath.Join(win.opt.Dir, "kaze-terminal")
				if err := os.Mkdir(r.req.CWD, 0700); err != nil {
					t.Fatal(err)
				}
				win.holdWorkerConsent(r)
				var router input.Router
				for range 3 {
					g := pageContext(size.X, size.Y)
					g.Now = t0
					g.Source = router.Source()
					if err := win.frame(g); err != nil {
						t.Fatal(err)
					}
					router.Frame(g.Ops)
					if dir != "" {
						if _, err := writeShot(t, g.Ops, size, filepath.Join(dir, fmt.Sprintf("consent-%s-%dx%d.png", key, size.X, size.Y))); err != nil {
							t.Fatal(err)
						}
					}
				}
				if len(win.consent.hits) != 3 {
					t.Fatalf("missing banner %v", win.consent.hits)
				}
				for _, h := range win.consent.hits {
					if h.rect.Intersect(image.Rectangle{Max: size}) != h.rect {
						t.Fatalf("banner outside window %v", h.rect)
					}
				}
				g := pageContext(size.X, size.Y)
				draw := func() {
					g.Ops.Reset()
					if !win.drawWorkerConsent(g, win.mgr.Active(), win.consent.cache.rect) {
						t.Fatal("missing consent")
					}
				}
				for range 3 {
					draw()
				}
				if n := testing.AllocsPerRun(30, draw); n != 0 {
					t.Fatalf("unchanged banner allocates %v", n)
				}
				// Route through headless Gio only. No native keyboard or mouse injection.
				clickAt(t, win, &router, centre(win.consent.hits[2].rect))
				consentCode(t, r, "consent_denied")
			})
		}
	}
}

// No slice of the terminal's text shows above or beside a worker request.
func TestWorkerConsentHidesTextAroundIt(t *testing.T) {
	win, st := workerWindow(t)
	win.opt.Config.Orchestrator.Confirm = "first"
	win.opt.Config.Motion = "off"
	win.agents = map[tabs.TabID]agentState{1: {claude: true, running: true, shellAt: shellSeq(win.mgr.Active())}}
	size := image.Pt(1200, 800)
	var r input.Router
	shot(t, win, &r, size)
	full := strings.Repeat(strings.Repeat("\u2588", 300)[:3*80]+"\r\n", 12)
	if _, err := st.ptys[0].w.Write([]byte(full)); err != nil {
		t.Fatal(err)
	}
	s := win.mgr.Active().Session
	deadline := time.Now().Add(2 * time.Second)
	for {
		s.Lock()
		_, row := s.Screen().Cursor()
		s.Unlock()
		if row >= 11 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no output")
		}
		time.Sleep(time.Millisecond)
	}
	win.holdWorkerConsent(consentRequest("t1"))
	img := shot(t, win, &r, size)
	box, term := win.consent.hits[0].rect, win.consent.cache.rect
	bg := win.pal.BG
	for y := term.Min.Y + 1; y < box.Min.Y-3; y++ {
		for x := box.Min.X + 20; x < box.Min.X+200; x += 5 {
			if !pxNear(img, image.Pt(x, y), bg, 40) {
				t.Fatalf("text shows above the request at %d,%d: %v", x, y, img.RGBAAt(x, y))
			}
		}
	}
	for y := box.Min.Y + 20; y < box.Max.Y-20; y++ {
		if x := box.Min.X - 4; !pxNear(img, image.Pt(x, y), bg, 40) {
			t.Fatalf("text shows beside the request at %d,%d: %v", x, y, img.RGBAAt(x, y))
		}
	}
}
