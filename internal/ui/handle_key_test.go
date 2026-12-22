package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"larry/internal/config"
)

func TestCutRemovesEmptyLine(t *testing.T) {
	tests := []struct {
		name          string
		lines         []string
		cursorRow     int
		wantLines     []string
		wantCursorRow int
		wantCursorCol int
	}{
		{
			name:          "first empty line",
			lines:         []string{"", "omega"},
			cursorRow:     0,
			wantLines:     []string{"omega"},
			wantCursorRow: 0,
			wantCursorCol: 0,
		},
		{
			name:          "middle empty line",
			lines:         []string{"alpha", "", "omega"},
			cursorRow:     1,
			wantLines:     []string{"alpha", "omega"},
			wantCursorRow: 1,
			wantCursorCol: 0,
		},
		{
			name:          "last empty line",
			lines:         []string{"alpha", ""},
			cursorRow:     1,
			wantLines:     []string{"alpha"},
			wantCursorRow: 0,
			wantCursorCol: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := InitialModel("file.txt", append([]string(nil), tt.lines...), config.DefaultConfig())
			m.Width = 80
			m.Height = 20
			m.CursorRow = tt.cursorRow
			m.CursorCol = 0

			updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
			got := updated.(Model)

			if !reflect.DeepEqual(got.Lines, tt.wantLines) {
				t.Fatalf("lines after cut = %#v, want %#v", got.Lines, tt.wantLines)
			}
			if got.CursorRow != tt.wantCursorRow || got.CursorCol != tt.wantCursorCol {
				t.Fatalf("cursor after cut = (%d,%d), want (%d,%d)", got.CursorRow, got.CursorCol, tt.wantCursorRow, tt.wantCursorCol)
			}
			if !got.Modified {
				t.Fatal("expected buffer to be marked modified")
			}
			if len(got.UndoStack) != 1 {
				t.Fatalf("undo stack size = %d, want 1", len(got.UndoStack))
			}

			undone := got.undo()
			if !reflect.DeepEqual(undone.Lines, tt.lines) {
				t.Fatalf("lines after undo = %#v, want %#v", undone.Lines, tt.lines)
			}

			redone := undone.redo()
			if !reflect.DeepEqual(redone.Lines, tt.wantLines) {
				t.Fatalf("lines after redo = %#v, want %#v", redone.Lines, tt.wantLines)
			}
		})
	}
}

func TestCutRemovesCurrentLineContents(t *testing.T) {
	originalWriteClipboard := writeClipboard
	var clipboardText string
	writeClipboard = func(_ Model, text string) error {
		clipboardText = text
		return nil
	}
	t.Cleanup(func() { writeClipboard = originalWriteClipboard })

	m := InitialModel("file.txt", []string{"alpha", "omega"}, config.DefaultConfig())
	m.Width = 80
	m.Height = 20
	m.CursorRow = 1
	m.CursorCol = 2

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
	got := updated.(Model)

	if clipboardText != "omega" {
		t.Fatalf("clipboard = %q, want %q", clipboardText, "omega")
	}
	if got.Lines[1] != "" {
		t.Fatalf("line after cut = %q, want empty line", got.Lines[1])
	}
	if got.CursorRow != 1 || got.CursorCol != 0 {
		t.Fatalf("cursor after cut = (%d,%d), want (1,0)", got.CursorRow, got.CursorCol)
	}
	if len(got.UndoStack) != 1 {
		t.Fatalf("undo stack size = %d, want 1", len(got.UndoStack))
	}

	undone := got.undo()
	if !reflect.DeepEqual(undone.Lines, []string{"alpha", "omega"}) {
		t.Fatalf("lines after undo = %#v, want %#v", undone.Lines, []string{"alpha", "omega"})
	}

	redone := undone.redo()
	if redone.Lines[1] != "" {
		t.Fatalf("lines after redo = %#v, want empty second line", redone.Lines)
	}
}

func TestSaveAutoSavesExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatalf("setup file: %v", err)
	}

	m := InitialModel(path, []string{"new content"}, config.DefaultConfig())
	m.Width = 80
	m.Height = 20
	m.Modified = true

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	got := updated.(Model)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if string(data) != "new content" {
		t.Fatalf("saved file = %q, want %q", string(data), "new content")
	}
	if got.saving {
		t.Fatal("expected save flow to stay closed")
	}
	if got.Modified {
		t.Fatal("expected buffer to be marked clean")
	}
	if got.statusMsg != "Saved: "+path {
		t.Fatalf("status = %q, want %q", got.statusMsg, "Saved: "+path)
	}
}

func TestSavePromptsForNewFile(t *testing.T) {
	m := InitialModel("", []string{"draft"}, config.DefaultConfig())
	m.Width = 80
	m.Height = 20

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	got := updated.(Model)

	if !got.saving {
		t.Fatal("expected save flow to open for unnamed file")
	}
	if got.textInput.Value() != "" {
		t.Fatalf("filename prompt value = %q, want empty", got.textInput.Value())
	}
}

func TestSelectMultipleLinesWithCtrlShiftAndAltShiftArrows(t *testing.T) {
	lines := []string{"l0", "l1", "l2", "l3", "l4", "l5", "l6", "l7"}

	t.Run("ctrl+shift+down and ctrl+shift+up", func(t *testing.T) {
		m := InitialModel("test.txt", append([]string(nil), lines...), config.DefaultConfig())
		m.Width = 80
		m.Height = 20
		m.CursorRow = 0
		m.CursorCol = 0

		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlShiftDown})
		got := updated.(Model)
		if !got.selecting {
			t.Fatal("expected Ctrl+Shift+Down to enable selection")
		}
		if got.startRow != 0 || got.CursorRow != JumpLineCount {
			t.Fatalf("selection rows = (%d -> %d), want (0 -> %d)", got.startRow, got.CursorRow, JumpLineCount)
		}

		updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyCtrlShiftUp})
		got = updated.(Model)
		if !got.selecting {
			t.Fatal("expected Ctrl+Shift+Up to keep selection active")
		}
		if got.CursorRow != 0 {
			t.Fatalf("cursor row after Ctrl+Shift+Up = %d, want 0", got.CursorRow)
		}
	})

	t.Run("alt+shift+down fallback", func(t *testing.T) {
		m := InitialModel("test.txt", append([]string(nil), lines...), config.DefaultConfig())
		m.Width = 80
		m.Height = 20
		m.CursorRow = 1
		m.CursorCol = 0

		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyShiftDown, Alt: true})
		got := updated.(Model)
		if !got.selecting {
			t.Fatal("expected Alt+Shift+Down to enable selection")
		}
		if got.startRow != 1 || got.CursorRow != 1+JumpLineCount {
			t.Fatalf("selection rows = (%d -> %d), want (1 -> %d)", got.startRow, got.CursorRow, 1+JumpLineCount)
		}
	})
}

func TestUnboundAltKeyDoesNotInsertText(t *testing.T) {
	m := InitialModel("test.txt", []string{"hello"}, config.DefaultConfig())
	m.Width = 80
	m.Height = 20
	m.CursorRow = 0
	m.CursorCol = 5

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}, Alt: true})
	got := updated.(Model)
	if got.Lines[0] != "hello" || got.Modified {
		t.Fatalf("expected unbound Alt+x not to modify buffer, got line=%q modified=%v", got.Lines[0], got.Modified)
	}
}

func TestDeleteDeletesForwardWhileBackspaceDeletesBackward(t *testing.T) {
	t.Run("mid-line forward delete with UTF-8 and undo/redo", func(t *testing.T) {
		m := InitialModel("test.txt", []string{"olá mundo"}, config.DefaultConfig())
		m.Width = 80
		m.Height = 20
		m.CursorRow = 0
		m.CursorCol = 2 // on 'á'

		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDelete})
		got := updated.(Model)
		if got.Lines[0] != "ol mundo" {
			t.Fatalf("line after Delete = %q, want %q", got.Lines[0], "ol mundo")
		}
		if got.CursorRow != 0 || got.CursorCol != 2 {
			t.Fatalf("cursor after Delete = (%d, %d), want (0, 2)", got.CursorRow, got.CursorCol)
		}
		if !got.Modified {
			t.Fatal("expected Modified=true after Delete")
		}

		// Undo restores the deleted rune
		updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
		got = updated.(Model)
		if got.Lines[0] != "olá mundo" {
			t.Fatalf("line after Undo = %q, want %q", got.Lines[0], "olá mundo")
		}

		// Redo removes it again
		updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
		got = updated.(Model)
		if got.Lines[0] != "ol mundo" {
			t.Fatalf("line after Redo = %q, want %q", got.Lines[0], "ol mundo")
		}
		if got.CursorRow != 0 || got.CursorCol != 2 {
			t.Fatalf("cursor after Redo = (%d, %d), want (0, 2)", got.CursorRow, got.CursorCol)
		}
	})

	t.Run("forward delete at end of line merges next line and undoes cleanly", func(t *testing.T) {
		m := InitialModel("test.txt", []string{"alpha", "beta", "gamma"}, config.DefaultConfig())
		m.Width = 80
		m.Height = 20
		m.CursorRow = 0
		m.CursorCol = 5 // EOL of "alpha"

		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDelete})
		got := updated.(Model)
		want := []string{"alphabeta", "gamma"}
		if !reflect.DeepEqual(got.Lines, want) {
			t.Fatalf("lines after EOL Delete = %#v, want %#v", got.Lines, want)
		}
		if got.CursorRow != 0 || got.CursorCol != 5 {
			t.Fatalf("cursor after EOL Delete = (%d, %d), want (0, 5)", got.CursorRow, got.CursorCol)
		}

		// Undo splits the merged lines back
		updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
		got = updated.(Model)
		wantOriginal := []string{"alpha", "beta", "gamma"}
		if !reflect.DeepEqual(got.Lines, wantOriginal) {
			t.Fatalf("lines after Undo = %#v, want %#v", got.Lines, wantOriginal)
		}

		// Redo re-merges
		updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
		got = updated.(Model)
		if !reflect.DeepEqual(got.Lines, want) {
			t.Fatalf("lines after Redo = %#v, want %#v", got.Lines, want)
		}
	})

	t.Run("forward delete at EOF is a no-op", func(t *testing.T) {
		m := InitialModel("test.txt", []string{"alpha", "beta"}, config.DefaultConfig())
		m.Width = 80
		m.Height = 20
		m.CursorRow = 1
		m.CursorCol = 4

		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDelete})
		got := updated.(Model)
		if !reflect.DeepEqual(got.Lines, []string{"alpha", "beta"}) {
			t.Fatalf("lines after EOF Delete = %#v, want unchanged", got.Lines)
		}
		if got.Modified {
			t.Fatal("expected Modified=false after EOF Delete no-op")
		}
		if got.CursorRow != 1 || got.CursorCol != 4 {
			t.Fatalf("cursor after EOF Delete = (%d, %d), want (1, 4)", got.CursorRow, got.CursorCol)
		}
	})

	t.Run("forward delete with selection deletes selected range", func(t *testing.T) {
		m := InitialModel("test.txt", []string{"abcdef"}, config.DefaultConfig())
		m.Width = 80
		m.Height = 20
		// Inclusive backwards selection from col 3 ('d') to col 1 ('b') -> "bcd"
		m.selecting = true
		m.startRow = 0
		m.startCol = 3
		m.CursorRow = 0
		m.CursorCol = 1

		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDelete})
		got := updated.(Model)
		if got.Lines[0] != "aef" {
			t.Fatalf("line after selection Delete = %q, want %q", got.Lines[0], "aef")
		}
		if got.selecting || got.CursorRow != 0 || got.CursorCol != 1 {
			t.Fatalf("state after selection Delete = selecting:%v (%d,%d), want false (0,1)", got.selecting, got.CursorRow, got.CursorCol)
		}

		updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
		got = updated.(Model)
		if got.Lines[0] != "abcdef" {
			t.Fatalf("line after Undo of backwards selection Delete = %q, want %q", got.Lines[0], "abcdef")
		}
	})

	t.Run("backspace still deletes backward", func(t *testing.T) {
		m := InitialModel("test.txt", []string{"abcd"}, config.DefaultConfig())
		m.Width = 80
		m.Height = 20
		m.CursorRow = 0
		m.CursorCol = 2

		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
		got := updated.(Model)
		if got.Lines[0] != "acd" {
			t.Fatalf("line after Backspace = %q, want %q", got.Lines[0], "acd")
		}
		if got.CursorRow != 0 || got.CursorCol != 1 {
			t.Fatalf("cursor after Backspace = (%d, %d), want (0, 1)", got.CursorRow, got.CursorCol)
		}
	})
}

func TestInclusiveSelectionIncludesCharUnderCursor(t *testing.T) {
	t.Run("multi-line Shift+Down includes closing brace at col 0", func(t *testing.T) {
		lines := []string{
			"class ReadingHomePage extends StatefulWidget {",
			"  const ReadingHomePage({super.key});",
			"",
			"  @override",
			"  State<ReadingHomePage> createState() => _ReadingHomePageState();",
			"}",
		}
		m := InitialModel("home.dart", append([]string(nil), lines...), config.DefaultConfig())
		m.Width = 100
		m.Height = 20
		m.CursorRow = 0
		m.CursorCol = 0

		for i := 0; i < 5; i++ {
			updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyShiftDown})
			m = updated.(Model)
		}
		if m.CursorRow != 5 || m.CursorCol != 0 {
			t.Fatalf("cursor = (%d,%d), want (5,0)", m.CursorRow, m.CursorCol)
		}

		wantText := "class ReadingHomePage extends StatefulWidget {\n  const ReadingHomePage({super.key});\n\n  @override\n  State<ReadingHomePage> createState() => _ReadingHomePageState();\n}"
		if got := m.getSelectedText(); got != wantText {
			t.Fatalf("getSelectedText() =\n%q\nwant\n%q", got, wantText)
		}

		rs := newEditorRenderState(&m, 0, len(m.Lines))
		if !rs.isSelected(5, 0) {
			t.Fatal("expected '}' at (5,0) to be marked selected in editorRenderState")
		}

		// Backspace deletes the entire class including "}" and Undo restores it
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
		m = updated.(Model)
		if !reflect.DeepEqual(m.Lines, []string{""}) {
			t.Fatalf("lines after deleting inclusive selection = %#v, want [\"\"]", m.Lines)
		}
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
		m = updated.(Model)
		if !reflect.DeepEqual(m.Lines, lines) {
			t.Fatalf("lines after Undo = %#v, want %#v", m.Lines, lines)
		}
	})

	t.Run("horizontal Shift+Right and Shift+Left include cursor character", func(t *testing.T) {
		m := InitialModel("test.txt", []string{"hello}"}, config.DefaultConfig())
		m.CursorRow, m.CursorCol = 0, 0
		for i := 0; i < 5; i++ {
			u, _ := m.Update(tea.KeyMsg{Type: tea.KeyShiftRight})
			m = u.(Model)
		}
		if m.CursorCol != 5 || m.getSelectedText() != "hello}" {
			t.Fatalf("forward inclusive = (col=%d, text=%q), want (col=5, text=%q)", m.CursorCol, m.getSelectedText(), "hello}")
		}

		// Backwards from EOL (col 6) selects "}" on 1st Shift+Left
		m2 := InitialModel("test.txt", []string{"hello}"}, config.DefaultConfig())
		m2.CursorRow, m2.CursorCol = 0, 6
		u, _ := m2.Update(tea.KeyMsg{Type: tea.KeyShiftLeft})
		m2 = u.(Model)
		if m2.CursorCol != 5 || m2.getSelectedText() != "}" {
			t.Fatalf("backward from EOL = (col=%d, text=%q), want (col=5, text=%q)", m2.CursorCol, m2.getSelectedText(), "}")
		}
	})

	t.Run("Ctrl+Shift+Right selects whole words inclusively without trailing space", func(t *testing.T) {
		m := InitialModel("test.txt", []string{"foo bar baz"}, config.DefaultConfig())
		m.CursorRow, m.CursorCol = 0, 0

		u, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlShiftRight})
		m = u.(Model)
		if m.getSelectedText() != "foo" || m.CursorCol != 2 {
			t.Fatalf("1st SelectWordRight = (%q, col=%d), want (\"foo\", col=2)", m.getSelectedText(), m.CursorCol)
		}

		u, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlShiftRight})
		m = u.(Model)
		if m.getSelectedText() != "foo bar" || m.CursorCol != 6 {
			t.Fatalf("2nd SelectWordRight = (%q, col=%d), want (\"foo bar\", col=6)", m.getSelectedText(), m.CursorCol)
		}

		u, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlShiftRight})
		m = u.(Model)
		if m.getSelectedText() != "foo bar baz" || m.CursorCol != 10 {
			t.Fatalf("3rd SelectWordRight = (%q, col=%d), want (\"foo bar baz\", col=10)", m.getSelectedText(), m.CursorCol)
		}
	})
}
