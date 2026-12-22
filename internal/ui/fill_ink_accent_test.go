package ui

import (
	"image/color"
	"testing"

	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Text on an accent or amber fill is a near-white or near-black ink, whichever
// reads better: a tinted label on the accent looks disabled.
func TestInkOnAFillIsTheStrongerOfWhiteAndBlack(t *testing.T) {
	white, black := color.NRGBA{0xfc, 0xfc, 0xfd, 0xff}, color.NRGBA{0x0b, 0x0d, 0x12, 0xff}
	for _, th := range theme.All() {
		c := newChrome()
		c.setTheme(th)
		for name, p := range map[string][2]color.NRGBA{
			"primary button":    {c.bars.primary.text, c.bars.primary.fill},
			"board primary":     {c.boardInk().priFG, c.boardInk().priBG},
			"count badge":       {c.bars.badge, c.th.Accent},
			"count badge waits": {c.bars.badgeNeeds, c.th.Needs},
		} {
			got := contrast(p[0], p[1])
			if best := max(contrast(white, p[1]), contrast(black, p[1])); got < 4.5 || got < best-0.01 {
				t.Errorf("%s: %s %v on %v has %.2f, want the better of white and black (%.2f), at least 4.5", th.Key, name, p[0], p[1], got, best)
			}
		}
	}
}
