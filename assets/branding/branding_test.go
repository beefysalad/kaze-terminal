package branding

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
)

// The folded K's three flat shades, and the bird's lilac it replaced. The dark
// shade differs a little in the drawing for small sizes.
var (
	birdLilac = color.NRGBA{R: 0xbc, G: 0xac, B: 0xff, A: 0xff}
	markMid   = color.NRGBA{R: 0xb8, G: 0xa5, B: 0xf6, A: 0xff}
	markHi    = color.NRGBA{R: 0xee, G: 0xe8, B: 0xff, A: 0xff}
	markLo    = color.NRGBA{R: 0x80, G: 0x65, B: 0xcf, A: 0xff}
	markLo16  = color.NRGBA{R: 0x72, G: 0x52, B: 0xc2, A: 0xff}
)

func near(a, b color.NRGBA, tol int) bool {
	d := func(x, y uint8) int {
		if x > y {
			return int(x - y)
		}
		return int(y - x)
	}
	return d(a.R, b.R) <= tol && d(a.G, b.G) <= tol && d(a.B, b.B) <= tol
}

// Check transparency, the solid tile and the K's shades in an export.
func checkIcon(t *testing.T, name string, img image.Image) {
	t.Helper()
	b := img.Bounds()
	at := func(x, y int) color.NRGBA { return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA) }
	if c := at(b.Min.X, b.Min.Y); c.A > 40 {
		t.Errorf("%s %v: corner is not transparent: %v", name, b.Size(), c)
	}
	if c := at(b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()*15/100); c.A < 250 {
		t.Errorf("%s %v: tile is not solid near the top: %v", name, b.Size(), c)
	}
	old, mid, hi, lo := 0, 0, 0, 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := at(x, y)
			if c.A < 250 {
				continue
			}
			switch {
			case near(c, birdLilac, 2):
				old++
			case near(c, markMid, 8):
				mid++
			case near(c, markHi, 8):
				hi++
			case near(c, markLo, 8), near(c, markLo16, 8):
				lo++
			}
		}
	}
	area := b.Dx() * b.Dy()
	if old > area/100 {
		t.Errorf("%s %v: %d pixels of the old bird", name, b.Size(), old)
	}
	if mid < area/20 || hi < area/50 || lo == 0 {
		t.Errorf("%s %v: %d middle, %d light and %d dark pixels: a shade is missing", name, b.Size(), mid, hi, lo)
	}
}

// Windows picks the nearest size, so each common one is its own drawing.
func TestWindowsIconsAreTheApprovedMark(t *testing.T) {
	res, err := os.ReadFile("../../cmd/kaze/winres/winres.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, px := range []int{16, 20, 24, 32, 48, 64, 256} {
		name := fmt.Sprintf("windows/kaze-icon-%d.png", px)
		if !strings.Contains(string(res), "assets/branding/"+name) {
			t.Errorf("winres.json does not list %s", name)
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Error(err)
			continue
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != px || img.Bounds().Dy() != px {
			t.Errorf("%s is %v", name, img.Bounds().Size())
		}
		checkIcon(t, name, img)
	}
}

// Every PNG size in the macOS icon set is the new artwork.
func TestMacIconSetIsTheApprovedMark(t *testing.T) {
	b, err := os.ReadFile("kaze.icns")
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 8 || string(b[:4]) != "icns" {
		t.Fatal("not an icns file")
	}
	want := map[string]int{"icp4": 16, "icp5": 32, "ic07": 128, "ic08": 256, "ic09": 512, "ic10": 1024}
	for off := 8; off+8 <= len(b); {
		typ, n := string(b[off:off+4]), int(binary.BigEndian.Uint32(b[off+4:off+8]))
		if n < 8 || off+n > len(b) {
			t.Fatalf("bad entry %q at %d", typ, off)
		}
		if px, ok := want[typ]; ok {
			img, err := png.Decode(bytes.NewReader(b[off+8 : off+n]))
			if err != nil {
				t.Fatalf("%s: %v", typ, err)
			}
			if img.Bounds().Dx() != px {
				t.Errorf("%s is %v, want %d", typ, img.Bounds().Size(), px)
			}
			checkIcon(t, "kaze.icns "+typ, img)
			delete(want, typ)
		}
		off += n
	}
	if len(want) > 0 {
		t.Errorf("icns is missing %v", want)
	}
}

// Every SVG (the app's and the website's copies) draws the approved folded K, flat.
func TestSVGsUseTheApprovedMark(t *testing.T) {
	for _, p := range []string{"kaze-mark.svg", "kaze-icon.svg", "kaze-app-icon-macos.svg", "kaze-logo.svg", "kaze-logo-light.svg",
		"kaze-lockup.svg", "kaze-lockup-light.svg", "../../docs/site-assets/kaze-icon.svg", "../../docs/site-assets/kaze-lockup.svg"} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s := strings.ToLower(string(b))
		if !strings.Contains(s, "m6 12l22 4l22 24l62 4") || strings.Contains(s, "m3 6c22 6 35 14") || strings.Contains(s, "gradient") {
			t.Errorf("%s is not the approved folded K", p)
		}
	}
}
