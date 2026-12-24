package ui

import "testing"

// A command cut to fit fills its room, so its chip ends where the row does. A
// short one keeps its own width.
func TestWSChipWidth(t *testing.T) {
	for _, tc := range []struct {
		text, room int
		cut        bool
		want       int
	}{
		{text: 80, room: 300, want: 92},
		{text: 281, room: 300, cut: true, want: 300},
		{text: 40, room: 20, cut: true, want: 52}, // no room at all: never narrower than its text
	} {
		if got := wsChipWidth(tc.text, 6, tc.room, tc.cut); got != tc.want {
			t.Errorf("%+v: %d", tc, got)
		}
	}
}
