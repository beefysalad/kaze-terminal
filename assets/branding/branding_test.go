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

// The Kaze bird is one flat lilac; the folded K's violet gradient is gone.
var (
	oldViolet = color.NRGBA{R: 0x8b, G: 0x7b, B: 0xff, A: 0xff}
	birdLilac = color.NRGBA{R: 0xbc, G: 0xac, B: 0xff, A: 0xff}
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

// Check transparency, the solid tile and the bird's flat colour in an export.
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
	bird, old := 0, 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := at(x, y)
			if c.A < 250 {
				continue
			}
			if near(c, oldViolet, 6) {
				old++
			}
			if near(c, birdLilac, 10) {
				bird++
			}
		}
	}
	if old > 0 {
		t.Errorf("%s %v: %d pixels of the old violet K", name, b.Size(), old)
	}
	if bird < b.Dx()*b.Dy()/20 {
		t.Errorf("%s %v: only %d lilac pixels", name, b.Size(), bird)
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

// Every SVG (the app's and the website's copies) draws the approved bird, flat.
func TestSVGsUseTheApprovedMark(t *testing.T) {
	for _, p := range []string{"kaze-mark.svg", "kaze-icon.svg", "kaze-app-icon-macos.svg", "kaze-logo.svg", "kaze-logo-light.svg",
		"kaze-lockup.svg", "kaze-lockup-light.svg", "../../docs/site-assets/kaze-icon.svg", "../../docs/site-assets/kaze-lockup.svg"} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s := strings.ToLower(string(b))
		if !strings.Contains(s, "m3 6c22 6 35 14 43 27") || strings.Contains(s, "m114 100h139") || strings.Contains(s, "gradient") {
			t.Errorf("%s is not the approved bird", p)
		}
	}
}
