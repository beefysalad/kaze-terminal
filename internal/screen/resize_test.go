package screen_test

import (
	"strings"
	"testing"

	"github.com/beefysalad/kaze-terminal/internal/screen"
)

func printAt(s *screen.Screen, col, row int, text string) {
	s.SetCursor(col, row)
	for _, r := range text {
		s.Print(r)
	}
}

func rowText(s *screen.Screen, r int) string {
	cols, _ := s.Size()
	var b strings.Builder
	for c := 0; c < cols; c++ {
		if cell := s.Cell(c, r); cell.Width != 0 {
			b.WriteRune(cell.Rune)
		}
	}
	return strings.TrimRight(b.String(), " ")
}

func TestResizeGrowPadsWithBlanks(t *testing.T) {
	s := screen.New(4, 2)
	printAt(s, 0, 0, "abcd")
	printAt(s, 0, 1, "ef")
	s.Resize(6, 3)
	if c, r := s.Size(); c != 6 || r != 3 {
		t.Fatalf("size %dx%d", c, r)
	}
	if rowText(s, 0) != "abcd" || rowText(s, 1) != "ef" || rowText(s, 2) != "" {
		t.Fatalf("rows %q %q %q", rowText(s, 0), rowText(s, 1), rowText(s, 2))
	}
	if got := s.Cell(5, 2); got.Rune != ' ' || got.Width != 1 {
		t.Fatalf("pad cell = %+v", got)
	}
}

func TestResizeShrinkTruncatesColumns(t *testing.T) {
	s := screen.New(6, 2)
	printAt(s, 0, 0, "abcdef")
	s.Resize(3, 2)
	if rowText(s, 0) != "abc" {
		t.Fatalf("row 0 = %q", rowText(s, 0))
	}
	if col, _ := s.Cursor(); col != 2 {
		t.Fatalf("cursor col = %d", col)
	}
}

func TestResizeShrinkRowsKeepsCursorLine(t *testing.T) {
	s := screen.NewWithScrollback(4, 4, 100)
	for r, txt := range []string{"r0", "r1", "r2", "r3"} {
		printAt(s, 0, r, txt)
	}
	s.SetCursor(0, 3)
	s.Resize(4, 2)
	if rowText(s, 0) != "r2" || rowText(s, 1) != "r3" {
		t.Fatalf("rows %q %q", rowText(s, 0), rowText(s, 1))
	}
	if _, row := s.Cursor(); row != 1 {
		t.Fatalf("cursor row = %d", row)
	}
	if s.ScrollbackLen() != 2 || s.ScrollbackLine(1)[1].Rune != '1' {
		t.Fatalf("scrollback len %d", s.ScrollbackLen())
	}
}

func TestResizeShrinkRowsAboveCursorTruncatesBottom(t *testing.T) {
	s := screen.New(4, 4)
	printAt(s, 0, 0, "top")
	printAt(s, 0, 3, "bot")
	s.SetCursor(0, 0)
	s.Resize(4, 2)
	if rowText(s, 0) != "top" || rowText(s, 1) != "" {
		t.Fatalf("rows %q %q", rowText(s, 0), rowText(s, 1))
	}
}

func TestResizeResetsScrollRegion(t *testing.T) {
	s := screen.New(4, 10)
	s.SetScrollRegion(2, 5)
	s.Resize(4, 3)
	// With a full-screen region, a line feed on the last row scrolls the whole screen.
	printAt(s, 0, 0, "x")
	s.SetCursor(0, 2)
	s.LineFeed()
	if rowText(s, 0) != "" {
		t.Fatalf("region not reset; row 0 = %q", rowText(s, 0))
	}
}

func TestResizeSplitWideCharIsBlanked(t *testing.T) {
	s := screen.New(4, 1)
	printAt(s, 0, 0, "ab日")
	s.Resize(3, 1)
	if got := s.Cell(2, 0); got.Width != 1 || got.Rune != ' ' {
		t.Fatalf("orphan wide lead = %+v", got)
	}
}

func TestResizeMarksAllDirty(t *testing.T) {
	s := screen.New(4, 2)
	s.TakeDirty()
	s.Resize(4, 3)
	if got := s.TakeDirty(); len(got) != 3 {
		t.Fatalf("dirty = %v", got)
	}
}

func TestResizeClampsToOneByOne(t *testing.T) {
	s := screen.New(4, 2)
	s.Resize(0, -3)
	if c, r := s.Size(); c != 1 || r != 1 {
		t.Fatalf("size %dx%d", c, r)
	}
}

func TestResizeResizesBothBuffers(t *testing.T) {
	s := screen.New(4, 2)
	printAt(s, 0, 0, "main")
	s.UseAltScreen(true)
	printAt(s, 0, 0, "alt")
	s.Resize(6, 3)
	printAt(s, 0, 2, "zzzzzz") // would index out of range if alt kept the old size
	s.UseAltScreen(false)
	if c, r := s.Size(); c != 6 || r != 3 {
		t.Fatalf("size %dx%d", c, r)
	}
	if rowText(s, 0) != "main" {
		t.Fatalf("main row 0 = %q", rowText(s, 0))
	}
	printAt(s, 0, 2, "yyyyyy")
	if rowText(s, 2) != "yyyyyy" {
		t.Fatalf("main row 2 = %q", rowText(s, 2))
	}
	s.UseAltScreen(true)
	if rowText(s, 0) != "" {
		t.Fatal("re-entering alt should be blank")
	}
}

func TestResizeOldScrollbackStillReadable(t *testing.T) {
	s := screen.NewWithScrollback(3, 1, 10)
	feed1(s, "a")
	s.Resize(8, 1)
	if s.ScrollbackLine(0)[0].Rune != 'a' {
		t.Fatal("scrollback lost")
	}
	s.SetViewOffset(1)
	if got := s.VisibleCell(7, 0); got.Rune != ' ' {
		t.Fatalf("narrow history line should pad, got %+v", got)
	}
}

func TestResizeWiderClearsSavedWrapPending(t *testing.T) {
	for name, restore := range map[string]func(*screen.Screen){
		"decsc":   func(s *screen.Screen) { s.RestoreCursor() },
		"alt1049": func(s *screen.Screen) { s.RestoreAltCursor() },
	} {
		s := screen.New(4, 2)
		printAt(s, 0, 0, "abcd") // wrap pending at the right edge
		s.SaveCursor()
		s.SaveAltCursor()
		s.Resize(8, 2)
		restore(s)
		s.Print('X')
		if c := s.Cell(3, 0); c.Rune != 'X' {
			t.Fatalf("%s: cell(3,0) = %q, want X at the restored position", name, c.Rune)
		}
		if col, row := s.Cursor(); row != 0 || col != 4 {
			t.Fatalf("%s: cursor (%d,%d), want (4,0)", name, col, row)
		}
	}
}

func TestResizeShiftsSavedRowOnAltScreen(t *testing.T) {
	s := screen.New(4, 4)
	s.UseAltScreen(true)
	s.SetCursor(0, 2)
	s.SaveCursor()
	s.SetCursor(0, 3)
	s.Resize(4, 2) // drops 2 rows
	s.RestoreCursor()
	if _, row := s.Cursor(); row != 0 {
		t.Fatalf("restored row = %d, want 0", row)
	}
}

// Growing back after a shrink takes the lines the shrink pushed into history,
// so the text stays at the bottom instead of leaving a gap under it.
func TestResizeGrowPullsHistoryBack(t *testing.T) {
	s := screen.NewWithScrollback(4, 4, 100)
	s.PullHistory(true)
	for r, txt := range []string{"r0", "r1", "r2", "r3"} {
		printAt(s, 0, r, txt)
	}
	s.Resize(4, 2)
	s.Resize(4, 4)
	for r, want := range []string{"r0", "r1", "r2", "r3"} {
		if got := rowText(s, r); got != want {
			t.Fatalf("row %d = %q, want %q", r, got, want)
		}
	}
	if col, row := s.Cursor(); col != 2 || row != 3 {
		t.Fatalf("cursor (%d,%d)", col, row)
	}
	if s.ScrollbackLen() != 0 {
		t.Fatalf("%d lines left in history", s.ScrollbackLen())
	}
}

func TestResizeGrowPullKeepsHistoryRing(t *testing.T) {
	s := screen.NewWithScrollback(4, 2, 3)
	s.PullHistory(true)
	for _, r := range "abcdefgh" {
		s.Print(r)
		s.CarriageReturn()
		s.LineFeed()
	}
	// The ring has wrapped: history e f g, live h and a blank row.
	before := s.Evicted()
	s.Resize(4, 4)
	for r, want := range []string{"f", "g", "h", ""} {
		if got := rowText(s, r); got != want {
			t.Fatalf("row %d = %q, want %q", r, got, want)
		}
	}
	if s.ScrollbackLen() != 1 || s.ScrollbackLine(0)[0].Rune != 'e' || s.Evicted() != before {
		t.Fatalf("history %d, evicted %d", s.ScrollbackLen(), s.Evicted())
	}
	for range 3 { // and it still fills and wraps: f, g and h scroll off after e
		s.LineFeed()
	}
	if s.ScrollbackLen() != 3 {
		t.Fatalf("history %d after refilling", s.ScrollbackLen())
	}
	if got := s.ScrollbackLine(0); len(got) == 0 || got[0].Rune != 'f' {
		t.Fatalf("oldest line %v", got)
	}
}

// A cleared screen, the alternate screen and a screen with pulling off keep
// their text where it is.
func TestResizeGrowLeavesOtherScreensAlone(t *testing.T) {
	for name, set := range map[string]func(*screen.Screen){
		"cleared":   func(s *screen.Screen) { s.PullHistory(true); s.ScrollUp(2); s.SetCursor(0, 0); s.Print('$') },
		"alternate": func(s *screen.Screen) { s.PullHistory(true); s.UseAltScreen(true); printAt(s, 0, 1, "$") },
		"off":       func(s *screen.Screen) {},
	} {
		s := screen.NewWithScrollback(4, 2, 10)
		for range 5 {
			s.Print('x')
			s.CarriageReturn()
			s.LineFeed()
		}
		set(s)
		held, top := s.ScrollbackLen(), rowText(s, 0)
		s.Resize(4, 5)
		if s.ScrollbackLen() != held || rowText(s, 0) != top {
			t.Errorf("%s: history %d, was %d; top %q, was %q", name, s.ScrollbackLen(), held, rowText(s, 0), top)
		}
	}
}

// A view scrolled back keeps showing the same lines.
func TestResizeGrowKeepsScrolledView(t *testing.T) {
	s := screen.NewWithScrollback(4, 2, 100)
	s.PullHistory(true)
	for _, r := range "abcdefgh" {
		s.Print(r)
		s.CarriageReturn()
		s.LineFeed()
	}
	s.SetViewOffset(5)
	top := s.VisibleCell(0, 0).Rune
	s.Resize(4, 4)
	if got := s.VisibleCell(0, 0).Rune; got != top {
		t.Fatalf("view top %q, was %q", got, top)
	}
}

// A line longer than the screen would lose its end on the grid: it stays in history.
func TestResizeGrowLeavesLongLinesInHistory(t *testing.T) {
	s := screen.NewWithScrollback(8, 2, 100)
	s.PullHistory(true)
	printAt(s, 0, 0, "longline")
	printAt(s, 0, 1, "b")
	s.CarriageReturn()
	s.LineFeed()
	printAt(s, 0, 1, "c")
	s.CarriageReturn()
	s.LineFeed()
	s.Resize(4, 2)
	s.Resize(4, 4)
	if s.ScrollbackLen() != 1 || len(s.ScrollbackLine(0)) != 8 {
		t.Fatalf("history %d", s.ScrollbackLen())
	}
	if rowText(s, 0) != "b" || rowText(s, 1) != "c" {
		t.Fatalf("rows %q %q", rowText(s, 0), rowText(s, 1))
	}
}

// A line that ran on into the next one keeps its mark only at its own width. At
// another width it stays in history, so copied text does not break in two.
func TestResizeGrowKeepsWrappedLinesWhole(t *testing.T) {
	for _, cols := range []int{4, 6} {
		s := screen.NewWithScrollback(4, 2, 100)
		s.PullHistory(true)
		for _, r := range "abcde" {
			s.Print(r)
		}
		s.CarriageReturn()
		s.LineFeed()
		s.Print('X')
		s.Resize(cols, 3)
		if got := strings.TrimRight(screen.Text(s, 100), "\n"); got != "abcde\nX" {
			t.Errorf("%d columns: %q", cols, got)
		}
	}
}
