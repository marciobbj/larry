package ui

import (
	"strings"
	"testing"

	"larry/internal/config"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func boolPtr(v bool) *bool { return &v }

func newIndentTestModel(t *testing.T, fileName string, lines []string, cfg config.Config) Model {
	t.Helper()
	isolatePluginsDir(t)
	m := InitialModel(fileName, lines, cfg)
	t.Cleanup(func() { m.ClosePlugins() })
	m.Width = 80
	m.Height = 24
	return m
}

func TestAutoIndentPythonBlocksAndPreservation(t *testing.T) {
	cfg := config.DefaultConfig()
	m := newIndentTestModel(t, "app.py", []string{"def sum_of_two(a, b):"}, cfg)
	m.CursorRow = 0
	m.CursorCol = len("def sum_of_two(a, b):")

	// Press Enter after Python def header -> 4 spaces.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if len(m.Lines) != 2 || m.Lines[1] != "    " || m.CursorRow != 1 || m.CursorCol != 4 {
		t.Fatalf("after def Enter: lines=%q cursor=(%d,%d)", m.Lines, m.CursorRow, m.CursorCol)
	}

	// Type nested if header with inline comment and press Enter -> 8 spaces.
	m.Lines[1] = "    if a > 0: # positive"
	m.CursorCol = len(m.Lines[1])
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if len(m.Lines) != 3 || m.Lines[2] != "        " || m.CursorRow != 2 || m.CursorCol != 8 {
		t.Fatalf("after nested if Enter: lines=%q cursor=(%d,%d)", m.Lines, m.CursorRow, m.CursorCol)
	}

	// Regular indented statement preserves 8 spaces.
	m.Lines[2] = "        return a + b"
	m.CursorCol = len(m.Lines[2])
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if len(m.Lines) != 4 || m.Lines[3] != "        " || m.CursorRow != 3 || m.CursorCol != 8 {
		t.Fatalf("after return Enter: lines=%q cursor=(%d,%d)", m.Lines, m.CursorRow, m.CursorCol)
	}

	// Untitled buffer still recognizes Python headers.
	untitled := newIndentTestModel(t, "", []string{"def sum_of_two(a, b):"}, cfg)
	untitled.CursorCol = len("def sum_of_two(a, b):")
	updated, _ = untitled.Update(tea.KeyMsg{Type: tea.KeyEnter})
	untitled = updated.(Model)
	if untitled.Lines[1] != "    " || untitled.CursorCol != 4 {
		t.Fatalf("untitled python def Enter: lines=%q cursor=(%d,%d)", untitled.Lines, untitled.CursorRow, untitled.CursorCol)
	}
}

func TestAutoIndentBracesPairExpansionAndUndoRedo(t *testing.T) {
	cfg := config.DefaultConfig()
	// Space-indented JS pair expansion: `  function f() {|}`
	m := newIndentTestModel(t, "app.js", []string{"  function f() {}"}, cfg)
	m.CursorRow = 0
	m.CursorCol = len("  function f() {")

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if len(m.Lines) != 3 {
		t.Fatalf("expected 3 lines after brace pair expansion, got %q", m.Lines)
	}
	if m.Lines[0] != "  function f() {" || m.Lines[1] != "      " || m.Lines[2] != "  }" {
		t.Fatalf("unexpected expanded lines: %q", m.Lines)
	}
	if m.CursorRow != 1 || m.CursorCol != 6 {
		t.Fatalf("expected cursor at (1,6), got (%d,%d)", m.CursorRow, m.CursorCol)
	}

	// Single Undo restores original line and cursor.
	m = m.undo()
	if len(m.Lines) != 1 || m.Lines[0] != "  function f() {}" || m.CursorRow != 0 || m.CursorCol != len("  function f() {") {
		t.Fatalf("after undo: lines=%q cursor=(%d,%d)", m.Lines, m.CursorRow, m.CursorCol)
	}

	// Single Redo restores expanded lines AND middle cursor position.
	m = m.redo()
	if len(m.Lines) != 3 || m.Lines[1] != "      " || m.Lines[2] != "  }" || m.CursorRow != 1 || m.CursorCol != 6 {
		t.Fatalf("after redo: lines=%q cursor=(%d,%d)", m.Lines, m.CursorRow, m.CursorCol)
	}

	// Go file defaults to tab indentation when no spaces exist yet.
	goM := newIndentTestModel(t, "main.go", []string{"func main() {"}, cfg)
	goM.CursorCol = len("func main() {")
	updated, _ = goM.Update(tea.KeyMsg{Type: tea.KeyEnter})
	goM = updated.(Model)
	if goM.Lines[1] != "\t" || goM.CursorCol != 1 {
		t.Fatalf("expected tab indent in main.go, got lines=%q col=%d", goM.Lines, goM.CursorCol)
	}
}

func TestAutoIndentLanguageOpeners(t *testing.T) {
	cfg := config.DefaultConfig()
	cases := []struct {
		name       string
		file       string
		line       string
		cursorCol  int
		wantLine1  string
		wantLines  int
	}{
		{"yaml colon", "docker-compose.yml", "services:", 9, "    ", 2},
		{"shell then", "run.sh", "if [ -f x ]; then", 17, "    ", 2},
		{"lua then", "init.lua", "if ok then", 10, "    ", 2},
		{"ruby def", "app.rb", "def hello", 9, "    ", 2},
		{"js arrow", "index.ts", "const fn = () =>", 16, "    ", 2},
		{"html open tag", "index.html", "  <div class=\"box\">", 19, "      ", 2},
		{"html void tag no increase", "index.html", "  <br>", 6, "  ", 2},
		{"html pair split", "index.html", "  <div></div>", 7, "      ", 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newIndentTestModel(t, tc.file, []string{tc.line}, cfg)
			m.CursorRow = 0
			m.CursorCol = tc.cursorCol
			updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			m = updated.(Model)
			if len(m.Lines) != tc.wantLines {
				t.Fatalf("lines count = %d, want %d: %q", len(m.Lines), tc.wantLines, m.Lines)
			}
			if m.Lines[1] != tc.wantLine1 {
				t.Fatalf("line 1 = %q, want %q", m.Lines[1], tc.wantLine1)
			}
		})
	}
}

func TestAutoDedentClosingDelimiterAndShiftTabWithTabs(t *testing.T) {
	cfg := config.DefaultConfig()
	m := newIndentTestModel(t, "app.js", []string{"    if (ok) {", "        "}, cfg)
	m.CursorRow = 1
	m.CursorCol = 8

	// Typing '}' on whitespace-only indented line dedents one level.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'}'}})
	m = updated.(Model)
	if m.Lines[1] != "    }" || m.CursorCol != 5 {
		t.Fatalf("expected auto-dedented closing brace '    }' at col 5, got %q col=%d", m.Lines[1], m.CursorCol)
	}

	// Single Undo restores original 8-space indent.
	m = m.undo()
	if m.Lines[1] != "        " || m.CursorCol != 8 {
		t.Fatalf("after undo expected 8 spaces at col 8, got %q col=%d", m.Lines[1], m.CursorCol)
	}

	// Shift+Tab removes a leading tab in tab-indented files.
	goM := newIndentTestModel(t, "main.go", []string{"\t\tx := 1"}, cfg)
	goM.CursorRow = 0
	goM.CursorCol = 3
	updated, _ = goM.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	goM = updated.(Model)
	if goM.Lines[0] != "\tx := 1" || goM.CursorCol != 2 {
		t.Fatalf("Shift+Tab on tab line: got %q col=%d", goM.Lines[0], goM.CursorCol)
	}
}

func TestAutoIndentDisabledAndMultiCursor(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AutoIndent = boolPtr(false)
	m := newIndentTestModel(t, "app.py", []string{"    def foo():"}, cfg)
	m.CursorCol = len("    def foo():")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if len(m.Lines) != 2 || m.Lines[1] != "" || m.CursorCol != 0 {
		t.Fatalf("with auto_indent=false expected col 0 empty line, got lines=%q col=%d", m.Lines, m.CursorCol)
	}

	// Multi-cursor smart Enter indents each cursor's new line.
	cfgOn := config.DefaultConfig()
	mc := newIndentTestModel(t, "app.py", []string{"def a():", "def b():"}, cfgOn)
	mc.CursorRow = 0
	mc.CursorCol = len("def a():")
	mc.extraCursors = []CursorSelection{{Row: 1, Col: len("def b():")}}
	updated, _ = mc.Update(tea.KeyMsg{Type: tea.KeyEnter})
	mc = updated.(Model)
	want := []string{"def a():", "    ", "def b():", "    "}
	if strings.Join(mc.Lines, "|") != strings.Join(want, "|") {
		t.Fatalf("multi-cursor Enter lines = %q, want %q", mc.Lines, want)
	}
}

func TestIndentGuidesDotsRenderThemeAwareAndToggle(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)

	prevTheme := theme
	prevPalette := activePalette
	prevPaintCanvasBg := paintCanvasBg
	prevOmarchy := omarchyActive
	defer func() {
		theme = prevTheme
		activePalette = prevPalette
		paintCanvasBg = prevPaintCanvasBg
		omarchyActive = prevOmarchy
		initStyles()
	}()

	SetTheme("dracula")
	draculaGuideANSI := getCompiledUIANSI().indentGuide

	cfg := config.DefaultConfig()
	cfg.WordWrap = false
	m := newIndentTestModel(t, "app.py", []string{
		"def sum_of_two(a, b):",
		"    if a > 0:",
		"        return a + b",
		"\t\tpass",
	}, cfg)

	render := func(wrap bool) string {
		m.Config.WordWrap = wrap
		return m.viewEditor(editorViewConfig{width: 60, height: 10, hideLeftBorder: true})
	}

	for _, wrap := range []bool{false, true} {
		raw := render(wrap)
		plain := stripANSI(raw)
		rows := strings.Split(strings.TrimSuffix(plain, "\n"), "\n")
		if len(rows) < 4 {
			t.Fatalf("wrap=%v: expected 4 rows, got %d:\n%s", wrap, len(rows), plain)
		}
		if strings.Contains(rows[0], "·") {
			t.Fatalf("wrap=%v: line 0 has no leading whitespace, should not have dots: %q", wrap, rows[0])
		}
		if !strings.Contains(rows[1], "····if a > 0:") {
			t.Fatalf("wrap=%v: expected 4 leading dots on line 1, got %q", wrap, rows[1])
		}
		if !strings.Contains(rows[2], "········return a + b") {
			t.Fatalf("wrap=%v: expected 8 leading dots (and normal inner spaces) on line 2, got %q", wrap, rows[2])
		}
		if !strings.Contains(rows[3], "·   ·   pass") {
			t.Fatalf("wrap=%v: expected tab-stop dots on line 3, got %q", wrap, rows[3])
		}
		if !strings.Contains(raw, draculaGuideANSI.prefix+"····") {
			t.Fatalf("wrap=%v: expected leading dots to use dracula indentGuide ANSI style", wrap)
		}
	}

	// Switching theme updates indent guide ANSI style.
	SetTheme("nord")
	nordGuideANSI := getCompiledUIANSI().indentGuide
	if nordGuideANSI.prefix == draculaGuideANSI.prefix {
		t.Fatal("expected distinct indentGuide ANSI prefix between dracula and nord")
	}
	nordRaw := render(false)
	if !strings.Contains(nordRaw, nordGuideANSI.prefix+"····") {
		t.Fatalf("expected leading dots to adopt nord indentGuide ANSI style after theme switch")
	}

	// Toggling indent guides via Command Palette hides dots immediately.
	m, _ = m.executePaletteEntry(PickerEntry{ID: "builtin.toggle_indent_guides"})
	if m.Config.ShowIndentGuides() {
		t.Fatal("expected ShowIndentGuides() to be false after toggle")
	}
	offPlain := stripANSI(render(false))
	if strings.Contains(offPlain, "·") {
		t.Fatalf("expected no indent dots when indent_guides is toggled off:\n%s", offPlain)
	}
}
