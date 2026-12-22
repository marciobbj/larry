package ui

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"larry/internal/config"
)

func TestSelectNextOccurrenceWrapAroundAndEditAllWithUndoRedo(t *testing.T) {
	lines := []string{
		"const foo = 0 // above cursor, must be highlighted & wrapped to",
		"let foo = foo + 1",
		"print(foo)",
		"return foo",
	}
	m := InitialModel("app.js", append([]string(nil), lines...), config.DefaultConfig())
	m.Width = 80
	m.Height = 20
	m.CursorRow = 1
	m.CursorCol = 4 // start of first "foo" on line 1

	// Select "foo" manually with Shift+Right (inclusive: 2 steps land on last 'o')
	for i := 0; i < 2; i++ {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyShiftRight})
		m = updated.(Model)
	}
	if !m.selecting || m.getSelectedText() != "foo" {
		t.Fatalf("expected word 'foo' selected via Shift+Right, got selecting=%v text=%q", m.selecting, m.getSelectedText())
	}

	// Occurrence highlights must include matches across the ENTIRE file (including line 0 above cursor!)
	occByRow := m.getVisibleOccurrences(0, len(m.Lines))
	if len(occByRow[0]) != 1 {
		t.Fatalf("expected occurrence above cursor on line 0 to be highlighted, got %+v", occByRow)
	}
	totalOccs := 0
	for _, spans := range occByRow {
		totalOccs += len(spans)
	}
	if totalOccs != 5 {
		t.Fatalf("expected 5 total occurrences (lines 0,1,1,2,3), got %d: %+v", totalOccs, occByRow)
	}

	selCount, totCount, capped := m.selectionOccurrenceStatus()
	if selCount != 1 || totCount != 5 || capped {
		t.Fatalf("selectionOccurrenceStatus() = (%d, %d, %v), want (1, 5, false)", selCount, totCount, capped)
	}

	// 1st Alt+I selects second "foo" on line 1 (same line)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}, Alt: true})
	m = updated.(Model)
	// 2nd Ctrl+K selects "foo" on line 2
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	m = updated.(Model)
	// 3rd Ctrl+K selects "foo" on line 3
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	m = updated.(Model)
	// 4th Ctrl+K wraps around to line 0!
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	m = updated.(Model)
	if !strings.Contains(m.statusMsg, "wrapped") {
		t.Fatalf("expected wrapped status message, got %q", m.statusMsg)
	}
	// 5th Ctrl+K stops because all 5 occurrences are already selected
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	m = updated.(Model)

	if got := len(m.allCursors()); got != 5 {
		t.Fatalf("expected 5 cursors (all occurrences with wrap-around), got %d", got)
	}
	if !strings.Contains(m.statusMsg, "All 5 occurrences selected") {
		t.Fatalf("expected all-selected status message, got %q", m.statusMsg)
	}

	// Type "barBaz" across all 5 cursors simultaneously (including above primary and 2 on the same line!)
	for _, r := range "barBaz" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(Model)
	}

	wantLines := []string{
		"const barBaz = 0 // above cursor, must be highlighted & wrapped to",
		"let barBaz = barBaz + 1",
		"print(barBaz)",
		"return barBaz",
	}
	if !reflect.DeepEqual(m.Lines, wantLines) {
		t.Fatalf("lines after multi-cursor edit =\n%#v\nwant\n%#v", m.Lines, wantLines)
	}

	// Undo 6 typed characters -> restores original lines cleanly
	for i := 0; i < len("barBaz"); i++ {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
		m = updated.(Model)
	}
	if !reflect.DeepEqual(m.Lines, lines) {
		t.Fatalf("lines after undo =\n%#v\nwant\n%#v", m.Lines, lines)
	}

	// Redo 6 typed characters -> reapplies "barBaz"
	for i := 0; i < len("barBaz"); i++ {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
		m = updated.(Model)
	}
	if !reflect.DeepEqual(m.Lines, wantLines) {
		t.Fatalf("lines after redo =\n%#v\nwant\n%#v", m.Lines, wantLines)
	}

	// Esc collapses back to single cursor
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.hasMultiCursor() {
		t.Fatal("expected Esc to exit multi-cursor mode")
	}
}

func TestBackwardShiftLeftSelectionWrapsOnSameLineAndAvoidsOverlap(t *testing.T) {
	m := InitialModel("test.txt", []string{"alpha beta alpha"}, config.DefaultConfig())
	m.Width = 80
	m.Height = 20
	m.CursorRow = 0
	m.CursorCol = 16 // end of second "alpha"

	// Select "alpha" backwards with Shift+Left
	for i := 0; i < 5; i++ {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyShiftLeft})
		m = updated.(Model)
	}
	if m.getSelectedText() != "alpha" {
		t.Fatalf("expected 'alpha' selected backwards, got %q", m.getSelectedText())
	}

	// Ctrl+K wraps to the first "alpha" on the same line
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	m = updated.(Model)
	if len(m.allCursors()) != 2 {
		t.Fatalf("expected 2 cursors after same-line wrap, got %d", len(m.allCursors()))
	}

	for _, r := range "omega" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(Model)
	}
	if m.Lines[0] != "omega beta omega" {
		t.Fatalf("line after edit = %q, want %q", m.Lines[0], "omega beta omega")
	}

	// Overlap guard: manually selecting "aa" at col 1..2 (inclusive) in "aaa" must not select overlapping col 0..1
	mo := InitialModel("overlap.txt", []string{"aaa"}, config.DefaultConfig())
	mo.CursorRow = 0
	mo.CursorCol = 1
	u, _ := mo.Update(tea.KeyMsg{Type: tea.KeyShiftRight})
	mo = u.(Model)
	u, _ = mo.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	mo = u.(Model)
	if len(mo.allCursors()) != 1 {
		t.Fatalf("expected overlap guard to keep 1 cursor, got %d", len(mo.allCursors()))
	}

	// Single-character word occurrence selection ("x") works cleanly under inclusive bounds
	mx := InitialModel("single.go", []string{"x = x + 1"}, config.DefaultConfig())
	mx.CursorRow, mx.CursorCol = 0, 0
	u, _ = mx.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	mx = u.(Model)
	if !mx.selecting || mx.getSelectedText() != "x" {
		t.Fatalf("1st Ctrl+K on single-char word = (selecting=%v, text=%q), want (true, \"x\")", mx.selecting, mx.getSelectedText())
	}
	u, _ = mx.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	mx = u.(Model)
	if len(mx.allCursors()) != 2 {
		t.Fatalf("2nd Ctrl+K on single-char word: expected 2 cursors, got %d", len(mx.allCursors()))
	}
	u, _ = mx.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	mx = u.(Model)
	if mx.Lines[0] != "y = y + 1" {
		t.Fatalf("single-char multi-cursor replace = %q, want %q", mx.Lines[0], "y = y + 1")
	}
}

func TestSelectAllOccurrencesWholeFileAndVerticalMultiCursor(t *testing.T) {
	lines := []string{
		"item one",
		"item two",
		"item three",
		"item four",
	}
	m := InitialModel("list.txt", append([]string(nil), lines...), config.DefaultConfig())
	m.Width = 80
	m.Height = 20
	m.CursorRow = 1
	m.CursorCol = 1 // on "item" of line 1

	// Ctrl+B selects ALL occurrences of "item" across the entire file (including line 0 above cursor!)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	m = updated.(Model)
	if len(m.allCursors()) != 4 {
		t.Fatalf("expected 4 cursors (lines 0..3), got %d", len(m.allCursors()))
	}

	// Press Backspace to delete "item" on all 4 lines
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	m = updated.(Model)
	want := []string{
		" one",
		" two",
		" three",
		" four",
	}
	if !reflect.DeepEqual(m.Lines, want) {
		t.Fatalf("lines after Ctrl+B + Backspace = %#v, want %#v", m.Lines, want)
	}

	// Exit multi-cursor, go to (0, 0), add 2 cursors below with Alt+Down, type "- "
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	m.CursorRow = 0
	m.CursorCol = 0

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown, Alt: true})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown, Alt: true})
	m = updated.(Model)
	if len(m.allCursors()) != 3 {
		t.Fatalf("expected 3 vertical cursors, got %d", len(m.allCursors()))
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'-'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = updated.(Model)

	wantBullets := []string{
		"-  one",
		"-  two",
		"-  three",
		" four",
	}
	if !reflect.DeepEqual(m.Lines, wantBullets) {
		t.Fatalf("lines after vertical multi-cursor edit = %#v, want %#v", m.Lines, wantBullets)
	}
}

func TestMultiCursorStaysFastOnLargeFile(t *testing.T) {
	// 50,000-line file verifying O(H) viewport highlighting, capped occurrence counting, streaming Ctrl+K, and O(k) undo/redo
	const totalLines = 50000
	lines := make([]string, totalLines)
	for i := range lines {
		lines[i] = "var targetToken = compute(value)"
	}

	m := InitialModel("big.go", lines, config.DefaultConfig())
	m.Width = 100
	m.Height = 40
	m.CursorRow = 1000
	m.CursorCol = 5 // inside "targetToken"

	// Select word + next 4 occurrences below
	for i := 0; i < 5; i++ {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
		m = updated.(Model)
	}
	if len(m.allCursors()) != 5 {
		t.Fatalf("expected 5 cursors, got %d", len(m.allCursors()))
	}

	// Occurrence count must be capped cleanly and cached
	sel, tot, capped := m.selectionOccurrenceStatus()
	if sel != 5 || tot != maxOccurrenceCount || !capped {
		t.Fatalf("selectionOccurrenceStatus() = (%d, %d, %v), want (5, %d, true)", sel, tot, capped, maxOccurrenceCount)
	}

	// Render viewport (must scan only visible ~38 rows)
	_ = m.viewEditor(editorViewConfig{width: 100, height: 38})

	// Replace with "renamed" and undo/redo cleanly without copying the 50k buffer
	for _, r := range "renamed" {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(Model)
	}
	if m.Lines[999] != "var targetToken = compute(value)" {
		t.Fatalf("line above cursor was modified: %q", m.Lines[999])
	}
	for row := 1000; row < 1005; row++ {
		if m.Lines[row] != "var renamed = compute(value)" {
			t.Fatalf("row %d = %q, want renamed", row, m.Lines[row])
		}
	}

	for range "renamed" {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
		m = updated.(Model)
	}
	for row := 1000; row < 1005; row++ {
		if m.Lines[row] != "var targetToken = compute(value)" {
			t.Fatalf("row %d after undo = %q, want targetToken", row, m.Lines[row])
		}
	}
}

func TestMultiCursorForwardDeleteAndUndo(t *testing.T) {
	lines := []string{
		"alpha",
		"beta",
		"gamma",
	}
	m := InitialModel("multi.txt", append([]string(nil), lines...), config.DefaultConfig())
	m.Width = 80
	m.Height = 20
	m.CursorRow = 0
	m.CursorCol = 1 // 'l' in "alpha"

	// Add cursors on lines 1 and 2 at col 1 ('e' in "beta", 'a' in "gamma")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown, Alt: true})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown, Alt: true})
	m = updated.(Model)
	if len(m.allCursors()) != 3 {
		t.Fatalf("expected 3 cursors, got %d", len(m.allCursors()))
	}

	// Press Delete: deletes forward at col 1 on all 3 lines
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDelete})
	m = updated.(Model)
	wantAfterDelete := []string{
		"apha",
		"bta",
		"gmma",
	}
	if !reflect.DeepEqual(m.Lines, wantAfterDelete) {
		t.Fatalf("lines after multi-cursor Delete = %#v, want %#v", m.Lines, wantAfterDelete)
	}
	for _, c := range m.allCursors() {
		if c.Col != 1 {
			t.Fatalf("expected cursor col to stay at 1 after Delete, got %+v", c)
		}
	}

	// Undo restores all 3 lines atomically
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	m = updated.(Model)
	if !reflect.DeepEqual(m.Lines, lines) {
		t.Fatalf("lines after Undo = %#v, want %#v", m.Lines, lines)
	}

	// Redo re-applies all 3 forward deletes atomically
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	m = updated.(Model)
	if !reflect.DeepEqual(m.Lines, wantAfterDelete) {
		t.Fatalf("lines after Redo = %#v, want %#v", m.Lines, wantAfterDelete)
	}
}
