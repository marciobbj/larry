package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"larry/internal/config"
	"larry/internal/search"
)

func TestGlobalFinderModalLayoutAndModes(t *testing.T) {
	cfg := config.DefaultConfig()
	m := InitialModel("main.go", []string{"package main"}, cfg)
	m.Width = 100
	m.Height = 30
	m.showWelcome = false

	m, _ = m.openGlobalFinder()
	m.finder.loading = false
	m.finder.results = []search.FinderResult{
		{Mode: search.ModeFiles, File: &search.FileResult{Path: "internal/ui/view_editor.go"}},
		{Mode: search.ModeFiles, File: &search.FileResult{Path: "internal/ui/finder.go"}},
		{Mode: search.ModeFiles, File: &search.FileResult{Path: "cmd/larry/main.go"}},
	}
	m.finder.cursor = 1

	view := m.View()
	plain := stripANSI(view)
	if !strings.Contains(plain, "Global Finder") {
		t.Fatalf("expected Global Finder header, got:\n%s", plain)
	}
	if !strings.Contains(plain, "FILES") || !strings.Contains(plain, "GREP") {
		t.Fatalf("expected FILES and GREP mode pills, got:\n%s", plain)
	}
	if !strings.Contains(plain, "2/3") {
		t.Fatalf("expected result counter 2/3, got:\n%s", plain)
	}
	if !strings.Contains(plain, "▸") {
		t.Fatalf("expected active selection indicator, got:\n%s", plain)
	}

	rows := strings.Split(view, "\n")
	if len(rows) > m.Height {
		t.Fatalf("finder modal height %d exceeded terminal height %d", len(rows), m.Height)
	}
	for i, r := range rows {
		if w := lipgloss.Width(r); w > m.Width {
			t.Fatalf("finder modal row %d width %d exceeded terminal width %d", i, w, m.Width)
		}
	}

	// Switch to grep mode with control chars & wide runes in content
	m.finder.mode = FinderModeGrep
	m.finder.textInput.SetValue("hello")
	m.finder.results = []search.FinderResult{
		{
			Mode: search.ModeGrep,
			Grep: &search.GrepResult{
				Path:    "internal/ui/very/deeply/nested/path/example.go",
				Line:    42,
				Content: "\t// hello 日本語\r\x1b[31m world",
			},
		},
	}
	m.finder.cursor = 0

	grepView := m.View()
	if strings.ContainsRune(grepView, '\r') || strings.Contains(grepView, "\x1b[31m") {
		t.Fatalf("grep preview leaked raw CR or ANSI escape sequence")
	}
	for i, r := range strings.Split(grepView, "\n") {
		if w := lipgloss.Width(r); w > m.Width {
			t.Fatalf("grep finder row %d width %d exceeded terminal width %d", i, w, m.Width)
		}
	}
}

func TestHelpMenuLayoutResponsiveAndScrollable(t *testing.T) {
	cfg := config.DefaultConfig()

	// 1. Tall wide terminal: 2-column layout fits completely without clipping
	m := InitialModel("main.go", []string{"package main"}, cfg)
	m.Width = 110
	m.Height = 36
	m.showHelp = true

	view := m.View()
	plain := stripANSI(view)
	for _, want := range []string{"LARRY", "Keyboard Shortcuts", "Files & Tabs", "Search & Replace", "File Tree", "Editing", "Multi-Cursor", "Next occurrence", "All occurrences", "Navigation & Selection"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("expected help menu to contain %q, got:\n%s", want, plain)
		}
	}
	rows := strings.Split(view, "\n")
	if len(rows) > m.Height {
		t.Fatalf("help menu height %d exceeded terminal height %d", len(rows), m.Height)
	}
	for i, r := range rows {
		if w := lipgloss.Width(r); w > m.Width {
			t.Fatalf("help menu row %d width %d exceeded terminal width %d", i, w, m.Width)
		}
	}

	// 2. Standard 24-row terminal: never clips border/header/footer and supports scrolling
	mShort := InitialModel("main.go", []string{"package main"}, cfg)
	mShort.Width = 80
	mShort.Height = 24
	mShort.showHelp = true

	shortView := mShort.View()
	shortPlain := stripANSI(shortView)
	if !strings.Contains(shortPlain, "Keyboard Shortcuts") || !strings.Contains(shortPlain, "Scroll") {
		t.Fatalf("expected scrollable header & footer on 24-row terminal, got:\n%s", shortPlain)
	}
	if h := len(strings.Split(shortView, "\n")); h > mShort.Height {
		t.Fatalf("24-row help menu overflowed height: got %d > %d", h, mShort.Height)
	}

	// Scrolling down with 'j' advances viewport cleanly
	updated, _ := mShort.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	mShort = updated.(Model)
	if mShort.helpScroll != 1 {
		t.Fatalf("expected helpScroll=1 after pressing j, got %d", mShort.helpScroll)
	}

	// Pressing 'q' closes help and resets scroll
	updated, _ = mShort.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	mShort = updated.(Model)
	if mShort.showHelp || mShort.helpScroll != 0 {
		t.Fatalf("expected q to close help and reset scroll, got showHelp=%v scroll=%d", mShort.showHelp, mShort.helpScroll)
	}

	// 3. Narrow terminal (< 62 inner width): collapses cleanly to single column without overflow
	mNarrow := InitialModel("main.go", []string{"package main"}, cfg)
	mNarrow.Width = 50
	mNarrow.Height = 24
	mNarrow.showHelp = true

	narrowView := mNarrow.View()
	for i, r := range strings.Split(narrowView, "\n") {
		if w := lipgloss.Width(r); w > mNarrow.Width {
			t.Fatalf("narrow help row %d width %d exceeded m.Width %d", i, w, mNarrow.Width)
		}
	}
}

func TestHelpMenuAndKeyMapAdaptToAltLeader(t *testing.T) {
	// Normalizing mixed-case/whitespace leader_key prevents Alt+Left/Right conflicts.
	km := NewKeyMap(" ALT ")
	if key.Matches(tea.KeyMsg{Type: tea.KeyLeft, Alt: true}, km.PrevTab) {
		t.Fatal("expected alt+left NOT to match PrevTab when leader is alt")
	}
	if key.Matches(tea.KeyMsg{Type: tea.KeyRight, Alt: true}, km.NextTab) {
		t.Fatal("expected alt+right NOT to match NextTab when leader is alt")
	}
	if !key.Matches(tea.KeyMsg{Type: tea.KeyLeft, Alt: true}, km.JumpWordLeft) {
		t.Fatal("expected alt+left to match JumpWordLeft when leader is alt")
	}
	if !key.Matches(tea.KeyMsg{Type: tea.KeyRight, Alt: true}, km.JumpWordRight) {
		t.Fatal("expected alt+right to match JumpWordRight when leader is alt")
	}
	if !key.Matches(tea.KeyMsg{Type: tea.KeyCtrlLeft}, km.PrevTab) || !key.Matches(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}, Alt: true}, km.PrevTab) {
		t.Fatal("expected ctrl+left and alt+[ to match PrevTab when leader is alt")
	}
	if !key.Matches(tea.KeyMsg{Type: tea.KeyCtrlRight}, km.NextTab) || !key.Matches(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}, Alt: true}, km.NextTab) {
		t.Fatal("expected ctrl+right and alt+] to match NextTab when leader is alt")
	}

	cfg := config.DefaultConfig()
	cfg.LeaderKey = " ALT "
	m := InitialModel("main.go", []string{"package main"}, cfg)
	m.Width = 110
	m.Height = 36
	m.showHelp = true

	plain := stripANSI(m.View())
	for _, want := range []string{
		"Leader: Alt",
		"Ctrl+← / →",
		"Prev/next (Alt+[])",
		"Ctrl+p / F1",
		"Ctrl+↑ / ↓",
		"Alt+← / →",
		"Jump word",
		"Alt+↑ / ↓",
		"Jump 5 lines",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("expected alt-leader help menu to contain %q, got:\n%s", want, plain)
		}
	}
}

func TestGlobalFinderCachesFilesAndNavigatesFastWithLargeBuffer(t *testing.T) {
	cfg := config.DefaultConfig()
	bigLines := make([]string, 20000)
	for i := range bigLines {
		bigLines[i] = fmt.Sprintf("func line_%d() { println(\"value_%d\") }", i, i)
	}

	m := InitialModel("huge.go", bigLines, cfg)
	m.Width = 110
	m.Height = 32
	m.showWelcome = false

	m, cmd := m.openGlobalFinder()
	if cmd == nil {
		t.Fatal("expected initial finder scan command")
	}

	// Simulate initial scan completion with 2000 candidate paths
	fakeFiles := make([]string, 2000)
	for i := range fakeFiles {
		fakeFiles[i] = fmt.Sprintf("pkg/module_%02d/file_%04d.go", i%20, i)
	}
	updated, _ := m.Update(searchMsg{
		seq:   m.finder.searchSeq,
		files: fakeFiles,
		results: []search.FinderResult{
			{Mode: search.ModeFiles, File: &search.FileResult{Path: fakeFiles[0]}},
		},
	})
	m = updated.(Model)
	if !m.finder.allFilesLoaded || len(m.finder.allFiles) != len(fakeFiles) {
		t.Fatalf("expected allFiles cache to persist, loaded=%v len=%d", m.finder.allFilesLoaded, len(m.finder.allFiles))
	}

	// Typing a query must filter synchronously in-memory (nil cmd)
	updated, nextCmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	m = updated.(Model)
	if nextCmd != nil {
		t.Fatalf("expected synchronous cached filter (nil cmd), got non-nil cmd")
	}
	if len(m.finder.results) != finderMaxResults {
		t.Fatalf("expected %d capped results, got %d", finderMaxResults, len(m.finder.results))
	}

	// Navigating 50 steps down + full View() render must stay blazing fast even with 20k-line buffer open
	start := time.Now()
	for i := 0; i < 50; i++ {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
		m = updated.(Model)
		_ = m.View()
	}
	elapsed := time.Since(start)
	if m.finder.cursor != 50 {
		t.Fatalf("expected cursor at 50, got %d", m.finder.cursor)
	}
	if elapsed > 250*time.Millisecond {
		t.Fatalf("finder navigation + View() too slow: 50 frames took %v", elapsed)
	}
}

func TestGlobalFinderMatchesRelativePathsAndRanksBestFirst(t *testing.T) {
	root := "/home/io/workspace/larry"
	finder := NewFinderModelInRoot(root, 100, 24)

	files := make([]string, 0, 120)
	// Put 105 unrelated files first to verify ranking happens before the 100-result cap
	for i := 0; i < 105; i++ {
		files = append(files, fmt.Sprintf("%s/pkg/sub_%03d/item_%03d.go", root, i, i))
	}
	files = append(files,
		root+"/internal/ui/omarchy.go",
		root+"/internal/ui/perf_bench_test.go",
		root+"/internal/search/replace.go",
		root+"/internal/search/replace_test.go",
		root+"/internal/ui/search_cmd.go",
		root+"/internal/search/search.go",
	)

	finder, _ = finder.Update(searchMsg{
		seq:   finder.searchSeq,
		files: files,
	})
	finder.textInput.SetValue("/search")
	finder.filterFilesSync()

	if len(finder.results) != 4 {
		var got []string
		for _, r := range finder.results {
			got = append(got, r.File.DisplayPath)
		}
		t.Fatalf("expected 4 matches for \"/search\" (excluding omarchy/perf_bench), got %d: %v", len(finder.results), got)
	}

	// Best ranked match must be search.go, followed by search_cmd.go, replace.go, replace_test.go
	wantDisplay := []string{
		"internal/search/search.go",
		"internal/ui/search_cmd.go",
		"internal/search/replace.go",
		"internal/search/replace_test.go",
	}
	for i, want := range wantDisplay {
		if finder.results[i].File.DisplayPath != want {
			t.Fatalf("result[%d].DisplayPath = %q, want %q", i, finder.results[i].File.DisplayPath, want)
		}
		if finder.results[i].File.Path != root+"/"+want {
			t.Fatalf("result[%d].Path = %q, want full path %q", i, finder.results[i].File.Path, root+"/"+want)
		}
	}

	// Rendered view must display relative paths, never leaking the workspace root prefix
	plain := stripANSI(finder.Render(96, 20))
	if strings.Contains(plain, "/home/io/workspace/larry") {
		t.Fatalf("expected finder to render relative paths, leaked absolute root:\n%s", plain)
	}
	if !strings.Contains(plain, "internal/search/search.go") {
		t.Fatalf("expected relative path in rendered finder output:\n%s", plain)
	}
}

func TestGlobalFinderGrepSelectCentersViewport(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "plugin_test.go")

	lines := make([]string, 400)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d filler content", i+1)
	}
	lines[337] = "\tmgr := NewManager(config.DefaultConfig(), \"\")"
	if err := os.WriteFile(filePath, []byte(strings.Join(lines, "\n")+"\n"), 0644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	for _, wrap := range []bool{false, true} {
		name := "nowrap"
		if wrap {
			name = "wordwrap"
		}
		t.Run(name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.WordWrap = wrap
			m := InitialModel("main.go", []string{"package main"}, cfg)
			m.Width = 100
			m.Height = 30
			m.showWelcome = false

			m, _ = m.openGlobalFinder()
			m.finder.mode = FinderModeGrep
			m.finder.textInput.SetValue("NewManager")
			m.finder.loading = false
			m.finder.results = []search.FinderResult{
				{
					Mode: search.ModeGrep,
					Grep: &search.GrepResult{
						Path:    filePath,
						Line:    338, // 1-indexed -> row 337
						Content: lines[337],
					},
				},
			}
			m.finder.cursor = 0

			updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			got := updated.(Model)

			if got.finding {
				t.Fatal("expected finder modal to close on Enter")
			}
			if got.CursorRow != 337 {
				t.Fatalf("CursorRow = %d, want 337", got.CursorRow)
			}
			if got.CursorCol != 8 {
				t.Fatalf("CursorCol = %d, want 8 (start of NewManager)", got.CursorCol)
			}

			vpH := got.editorViewportHeight()
			wantYOffset := 337 - (vpH / 2)
			if got.yOffset != wantYOffset {
				t.Fatalf("yOffset = %d, want centered %d (viewportHeight=%d)", got.yOffset, wantYOffset, vpH)
			}
		})
	}
}

