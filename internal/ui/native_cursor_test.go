package ui

import (
	"bytes"
	"strings"
	"testing"

	"larry/internal/config"
)

func TestNativeCursorPositioningAcrossModes(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.LineNumbers = true
	cfg.WordWrap = false
	disabled := false
	cfg.Plugins.Enabled = &disabled

	m := InitialModel("main.go", []string{"line zero", "line one", "    hello world"}, cfg)
	m.Width = 80
	m.Height = 20
	m.CursorRow = 2
	m.CursorCol = 4 // on 'h'

	// Tab bar occupies row 1 (tabH=1); leftChrome = 1 (border) + 5 (gutter: 1 git + 3 digits + 1 space) = 6
	// CursorRow=2 => screenRow = 1 + 2 = 3 => 1-based row = 4; col = 6 + 4 + 1 = 11
	row, col, visible := m.primaryCursorTerminalPos(19, false)
	if !visible || row != 4 || col != 11 {
		t.Fatalf("basic pos = (%d,%d,visible=%v), want (4,11,true)", row, col, visible)
	}

	// Verify against the ACTUAL rendered View() output that (row, col) lands on the exact rune ('h' and 'p')
	m.Lines[0] = "package git"
	m.CursorRow = 0
	m.CursorCol = 0
	plainRows := strings.Split(stripANSI(m.View()), "\n")
	pRow, pCol, pVis := m.primaryCursorTerminalPos(19, false)
	if !pVis {
		t.Fatal("expected cursor visible at (0,0)")
	}
	renderedRunes := []rune(plainRows[pRow-1])
	if pCol-1 >= len(renderedRunes) || renderedRunes[pCol-1] != 'p' {
		t.Fatalf("rendered cell at (%d,%d) = %q (line=%q), want 'p'", pRow, pCol, string(renderedRunes[pCol-1]), plainRows[pRow-1])
	}

	// With file tree sidebar open (width sw + 1 divider + 5 gutter): col lands on exact rendered rune 'p'
	m.OpenDirectory(t.TempDir())
	m.fileTree.Focused = false
	m.CursorRow = 0
	m.CursorCol = 0
	sidebarPlainRows := strings.Split(stripANSI(m.View()), "\n")
	sRow, sCol, sVis := m.primaryCursorTerminalPos(19, false)
	if !sVis {
		t.Fatal("expected cursor visible with sidebar open")
	}
	sidebarRunes := []rune(sidebarPlainRows[sRow-1])
	if sCol-1 >= len(sidebarRunes) || sidebarRunes[sCol-1] != 'p' {
		t.Fatalf("sidebar rendered cell at (%d,%d) = %q (line=%q), want 'p'", sRow, sCol, string(sidebarRunes[sCol-1]), sidebarPlainRows[sRow-1])
	}
	m.fileTree.Visible = false

	// WordWrap ON: cursor in chunk 1 of a wrapped line
	m.Config.WordWrap = true
	m.Lines = []string{"0123456789abcdefghijXYZ"}
	m.Width = 17 // editorTextWidth = 17 - 1 - 6 = 10
	m.CursorRow = 0
	m.CursorCol = 12 // chunk 1, visCol 2 ('c')
	m.yOffset = 0
	m.invalidateVisualCache()
	wrapPlainRows := strings.Split(stripANSI(m.View()), "\n")
	row, col, visible = m.primaryCursorTerminalPos(19, false)
	// tabH=1 + relRow=1 => screenRow=2 => 1-based row=3; leftChrome=6 + visCol=2 => 1-based col=9
	if !visible || row != 3 || col != 9 {
		t.Fatalf("wrapped pos = (%d,%d,visible=%v), want (3,9,true)", row, col, visible)
	}
	wrapRunes := []rune(wrapPlainRows[row-1])
	if col-1 >= len(wrapRunes) || wrapRunes[col-1] != 'c' {
		t.Fatalf("wrapped rendered cell at (%d,%d) = %q (line=%q), want 'c'", row, col, string(wrapRunes[col-1]), wrapPlainRows[row-1])
	}

	// Hidden when modal / prompt / welcome / tree focus / quitting
	if _, _, vis := m.primaryCursorTerminalPos(19, true); vis {
		t.Fatal("expected native cursor hidden when prompt is active")
	}
	m.showHelp = true
	if _, _, vis := m.primaryCursorTerminalPos(19, false); vis {
		t.Fatal("expected native cursor hidden when help modal is open")
	}
	m.showHelp = false
	m.fileTree.Focused = true
	if _, _, vis := m.primaryCursorTerminalPos(19, false); vis {
		t.Fatal("expected native cursor hidden when file tree is focused")
	}
	m.fileTree.Focused = false
	m.showWelcome = true
	if _, _, vis := m.primaryCursorTerminalPos(19, false); vis {
		t.Fatal("expected native cursor hidden on welcome screen")
	}
}

func TestNativeCursorOutputSyncFramesWithoutVisibilityChurn(t *testing.T) {
	var out bytes.Buffer
	nco := newNativeCursorOutputForTest(&out)
	defer DisableNativeCursorSync()

	cfg := config.DefaultConfig()
	disabled := false
	cfg.Plugins.Enabled = &disabled
	m := InitialModel("app.go", []string{"alpha", "beta", "gamma"}, cfg)
	m.Width = 80
	m.Height = 20
	m.CursorRow = 0
	m.CursorCol = 2

	// 1. Frame 1: hidden -> visible emits Mode 2026 + CUP + ShowCursor once
	view1 := m.View()
	if _, err := nco.Write([]byte("FRAME1")); err != nil {
		t.Fatalf("Write frame 1: %v", err)
	}
	got1 := out.String()
	wantCup1 := "\x1b[2;9H" // tabH(1) + row(0) + 1 = 2; leftChrome(6) + col(2) + 1 = 9
	if !strings.HasPrefix(got1, syncUpdateBegin) || !strings.HasSuffix(got1, syncUpdateEnd) {
		t.Fatalf("frame 1 missing synchronized update wrapper: %q", got1)
	}
	if !strings.Contains(got1, wantCup1+ansiShowCursor) {
		t.Fatalf("frame 1 missing %q: %q", wantCup1+ansiShowCursor, got1)
	}
	out.Reset()

	// 2. Frame 2: visible -> visible cursor jump emits CUP with NO ?25l/?25h churn
	m.CursorRow = 2
	m.CursorCol = 4
	_ = m.View()
	if _, err := nco.Write([]byte("FRAME2")); err != nil {
		t.Fatalf("Write frame 2: %v", err)
	}
	got2 := out.String()
	wantCup2 := "\x1b[4;11H"
	if !strings.Contains(got2, wantCup2) {
		t.Fatalf("frame 2 missing %q: %q", wantCup2, got2)
	}
	if strings.Contains(got2, ansiHideCursor) || strings.Contains(got2, ansiShowCursor) {
		t.Fatalf("frame 2 must NOT toggle cursor visibility between visible frames (breaks terminal cursor trails): %q", got2)
	}
	out.Reset()

	// 3. Same-view fast path: identical view string still moves cursor immediately
	syncNativeCursorForView(true, 2, 9, view1)
	syncNativeCursorForView(true, 2, 11, view1)
	gotFast := out.String()
	if !strings.Contains(gotFast, "\x1b[2;11H") {
		t.Fatalf("same-view fast path did not emit cursor move: %q", gotFast)
	}
	out.Reset()

	// 4. Opening modal hides cursor cleanly
	m.showHelp = true
	_ = m.View()
	if _, err := nco.Write([]byte("HELP")); err != nil {
		t.Fatalf("Write help: %v", err)
	}
	if !strings.Contains(out.String(), ansiHideCursor) {
		t.Fatalf("expected modal frame to hide native cursor: %q", out.String())
	}

	// 5. Primary software cursor is omitted while extra multi-cursors still render software cursor
	m.showHelp = false
	m.CursorRow = 0
	m.CursorCol = 0
	m.extraCursors = []CursorSelection{{Row: 1, Col: 0}}
	rs := newEditorRenderState(&m, 0, len(m.Lines))
	if !rs.hidePrimaryCursor {
		t.Fatal("expected hidePrimaryCursor=true when native cursor is active")
	}
	_, isPrimaryDirect := m.resolveCharANSI(0, 0, nil, nil, nil, nil, rs.cursorsByRow[0], &rs)
	if isPrimaryDirect {
		t.Fatal("expected primary cursor NOT to render software cursor when native cursor is active")
	}
	_, isExtraDirect := m.resolveCharANSI(1, 0, nil, nil, nil, nil, rs.cursorsByRow[1], &rs)
	if !isExtraDirect {
		t.Fatal("expected extra multi-cursor to still render software cursor")
	}
}
