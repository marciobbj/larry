package ui

import "testing"

func TestFindNextWordBoundaryWrapsToNextLineAtEOL(t *testing.T) {
	lines := []string{"alpha", "", "beta"}
	row, col := FindNextWordBoundary(lines, 0, 0)
	if row != 0 || col != 5 {
		t.Fatalf("FindNextWordBoundary() = (%d,%d), want (0,5)", row, col)
	}
	// At EOL, pressing Ctrl+Right again wraps to start of next line (even empty)
	row, col = FindNextWordBoundary(lines, row, col)
	if row != 1 || col != 0 {
		t.Fatalf("FindNextWordBoundary() at EOL = (%d,%d), want (1,0)", row, col)
	}
	// On empty line, wraps to next line
	row, col = FindNextWordBoundary(lines, row, col)
	if row != 2 || col != 0 {
		t.Fatalf("FindNextWordBoundary() on empty line = (%d,%d), want (2,0)", row, col)
	}
	// Advances to end of "beta", then stays at EOF
	row, col = FindNextWordBoundary(lines, row, col)
	if row != 2 || col != 4 {
		t.Fatalf("FindNextWordBoundary() on last line = (%d,%d), want (2,4)", row, col)
	}
	row, col = FindNextWordBoundary(lines, row, col)
	if row != 2 || col != 4 {
		t.Fatalf("FindNextWordBoundary() at EOF = (%d,%d), want (2,4)", row, col)
	}
}

func TestFindPrevWordBoundaryWrapsToPrevLineAtStart(t *testing.T) {
	lines := []string{"alpha", "", "beta"}
	row, col := FindPrevWordBoundary(lines, 2, 0)
	if row != 1 || col != 0 {
		t.Fatalf("FindPrevWordBoundary() at start of row 2 = (%d,%d), want (1,0)", row, col)
	}
	row, col = FindPrevWordBoundary(lines, row, col)
	if row != 0 || col != 5 {
		t.Fatalf("FindPrevWordBoundary() on empty row 1 = (%d,%d), want (0,5)", row, col)
	}
	// At (0,0), stays at BOF
	row, col = FindPrevWordBoundary(lines, 0, 0)
	if row != 0 || col != 0 {
		t.Fatalf("FindPrevWordBoundary() at BOF = (%d,%d), want (0,0)", row, col)
	}
}

func TestSelectNextWordBoundaryWrapsToNextLineAtEOL(t *testing.T) {
	lines := []string{"foo bar", "baz"}
	row, col := SelectNextWordBoundary(lines, 0, 0, false)
	if row != 0 || col != 2 {
		t.Fatalf("1st SelectNextWordBoundary = (%d,%d), want (0,2)", row, col)
	}
	row, col = SelectNextWordBoundary(lines, row, col, true)
	if row != 0 || col != 6 {
		t.Fatalf("2nd SelectNextWordBoundary = (%d,%d), want (0,6)", row, col)
	}
	// At last char of line 0, next SelectWordRight wraps to (1,0)
	row, col = SelectNextWordBoundary(lines, row, col, true)
	if row != 1 || col != 0 {
		t.Fatalf("3rd SelectNextWordBoundary (wrap) = (%d,%d), want (1,0)", row, col)
	}
	row, col = SelectNextWordBoundary(lines, row, col, true)
	if row != 1 || col != 2 {
		t.Fatalf("4th SelectNextWordBoundary = (%d,%d), want (1,2)", row, col)
	}
}

func TestFindNextWordBoundaryStopsAtEachWordInChainedCalls(t *testing.T) {
	lines := []string{"PaintingBinding.instance.imageCache.clear();"}
	wantCols := []int{
		len("PaintingBinding"),
		len("PaintingBinding.instance"),
		len("PaintingBinding.instance.imageCache"),
		len("PaintingBinding.instance.imageCache.clear"),
		len("PaintingBinding.instance.imageCache.clear();"),
	}

	row, col := 0, 0
	for i, want := range wantCols {
		row, col = FindNextWordBoundary(lines, row, col)
		if row != 0 || col != want {
			t.Fatalf("step %d: FindNextWordBoundary() = (%d,%d), want (0,%d)", i+1, row, col, want)
		}
	}
}

func TestFindPrevWordBoundaryStopsAtStartOfEachWordInChainedCalls(t *testing.T) {
	lines := []string{"PaintingBinding.instance.imageCache.clear();"}
	wantCols := []int{
		len("PaintingBinding.instance.imageCache."),
		len("PaintingBinding.instance."),
		len("PaintingBinding."),
		0,
	}

	row, col := 0, len(lines[0])
	for i, want := range wantCols {
		row, col = FindPrevWordBoundary(lines, row, col)
		if row != 0 || col != want {
			t.Fatalf("step %d: FindPrevWordBoundary() = (%d,%d), want (0,%d)", i+1, row, col, want)
		}
	}
}

func TestFindWordBoundaryHandlesSpacesPunctuationAndUnicode(t *testing.T) {
	lines := []string{"  return ação(foo_bar, 123);"}

	// Forward: stops at end of return, ação, foo_bar, 123, then EOL
	var gotForward []int
	row, col := 0, 0
	for i := 0; i < 5; i++ {
		row, col = FindNextWordBoundary(lines, row, col)
		gotForward = append(gotForward, col)
	}
	wantForward := []int{8, 13, 21, 26, 28}
	for i := range wantForward {
		if gotForward[i] != wantForward[i] {
			t.Fatalf("forward step %d: got %d, want %d (all=%v)", i+1, gotForward[i], wantForward[i], gotForward)
		}
	}

	// Backward from EOL: stops at start of 123, foo_bar, ação, return, then 0
	var gotBackward []int
	for i := 0; i < 5; i++ {
		row, col = FindPrevWordBoundary(lines, row, col)
		gotBackward = append(gotBackward, col)
	}
	wantBackward := []int{23, 14, 9, 2, 0}
	for i := range wantBackward {
		if gotBackward[i] != wantBackward[i] {
			t.Fatalf("backward step %d: got %d, want %d (all=%v)", i+1, gotBackward[i], wantBackward[i], gotBackward)
		}
	}
}

func TestMoveVisualLineUpAndDownWithWordWrap(t *testing.T) {
	// textWidth=10 splits line 0 (23 chars) into [0..10), [10..20), [20..23)
	lines := []string{
		"0123456789abcdefghijXYZ",
		"next line here",
	}

	// Start at (0, 3) -> Down descends visual chunks within row 0, then enters row 1
	row, col := 0, 3
	row, col = MoveVisualLineDown(lines, row, col, 10, 4)
	if row != 0 || col != 13 {
		t.Fatalf("down 1 = (%d,%d), want (0,13)", row, col)
	}
	row, col = MoveVisualLineDown(lines, row, col, 10, 4)
	if row != 0 || col != 23 { // chunk 2 has width 3 ("XYZ"), visCol=3 lands at EOL
		t.Fatalf("down 2 = (%d,%d), want (0,23)", row, col)
	}
	row, col = MoveVisualLineDown(lines, row, col, 10, 4)
	if row != 1 || col != 3 {
		t.Fatalf("down 3 (into row 1) = (%d,%d), want (1,3)", row, col)
	}

	// Up from row 1 chunk 0 at visCol=2 lands in row 0's LAST chunk at col 22 ('Z')
	row, col = MoveVisualLineUp(lines, 1, 2, 10, 4)
	if row != 0 || col != 22 {
		t.Fatalf("up into last chunk = (%d,%d), want (0,22)", row, col)
	}
	row, col = MoveVisualLineUp(lines, row, col, 10, 4)
	if row != 0 || col != 12 {
		t.Fatalf("up into middle chunk = (%d,%d), want (0,12)", row, col)
	}
	row, col = MoveVisualLineUp(lines, row, col, 10, 4)
	if row != 0 || col != 2 {
		t.Fatalf("up into first chunk = (%d,%d), want (0,2)", row, col)
	}

	// Descending from EOL of a 10-char line into a multi-chunk line clamps to last char of chunk 0 (col 9, not chunk 1!)
	r, c := MoveVisualLineDown([]string{"0123456789", "abcdefghijXYZ"}, 0, 10, 10, 4)
	if r != 1 || c != 9 {
		t.Fatalf("down from EOL into wrapped line = (%d,%d), want (1,9)", r, c)
	}
}
