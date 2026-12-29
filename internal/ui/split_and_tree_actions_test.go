package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"larry/internal/config"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func selectTreePath(t *testing.T, m *Model, targetPath string) {
	t.Helper()
	idx := m.fileTree.indexOfPath(targetPath)
	if idx < 0 {
		t.Fatalf("path %s not found in file tree nodes", targetPath)
	}
	m.fileTree.Cursor = idx
}

func TestFileTreeRenameFileAndFolderSyncsOpenTabs(t *testing.T) {
	dir := t.TempDir()
	fileA := filepath.Join(dir, "alpha.txt")
	fileB := filepath.Join(dir, "beta.txt")
	subDir := filepath.Join(dir, "pkg")
	subFile := filepath.Join(subDir, "util.go")

	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(fileA, []byte("hello alpha\n"), 0o644); err != nil {
		t.Fatalf("write alpha: %v", err)
	}
	if err := os.WriteFile(fileB, []byte("hello beta\n"), 0o644); err != nil {
		t.Fatalf("write beta: %v", err)
	}
	if err := os.WriteFile(subFile, []byte("package pkg\n"), 0o644); err != nil {
		t.Fatalf("write util: %v", err)
	}

	m := newTestModelInDir(t, dir)
	m.Width = 100
	m.Height = 24
	var err error
	m, err = m.openFile(fileA)
	if err != nil {
		t.Fatalf("open alpha: %v", err)
	}
	m, err = m.openFile(subFile)
	if err != nil {
		t.Fatalf("open util: %v", err)
	}
	m = m.switchToTab(0) // focus alpha.txt

	// Focus tree and select alpha.txt.
	m.fileTree.Visible = true
	m.fileTree.Focused = true
	m.fileTree.Rebuild()
	selectTreePath(t, &m, fileA)

	// Press 'R' to start rename, cancel with Esc first.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'R'}})
	m = updated.(Model)
	if !m.treeRenaming || m.textInput.Value() != "alpha.txt" {
		t.Fatalf("expected treeRenaming with value 'alpha.txt', got renaming=%v val=%q", m.treeRenaming, m.textInput.Value())
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.treeRenaming {
		t.Fatal("expected Esc to cancel rename")
	}

	// Attempting to rename alpha.txt to existing beta.txt fails safely.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'R'}})
	m = updated.(Model)
	m.textInput.SetValue("beta.txt")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if _, statErr := os.Stat(fileA); statErr != nil {
		t.Fatalf("expected alpha.txt to remain intact on collision: %v", statErr)
	}
	if !strings.Contains(m.statusMsg, "Already exists") {
		t.Fatalf("expected collision message, got %q", m.statusMsg)
	}

	// Rename alpha.txt -> renamed.go
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyF2})
	m = updated.(Model)
	m.textInput.SetValue("renamed.go")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	renamedPath := filepath.Join(dir, "renamed.go")
	if _, statErr := os.Stat(renamedPath); statErr != nil {
		t.Fatalf("expected renamed.go on disk: %v", statErr)
	}
	if _, statErr := os.Stat(fileA); !os.IsNotExist(statErr) {
		t.Fatalf("expected alpha.txt to be gone")
	}
	if filepath.Base(m.FileName) != "renamed.go" {
		t.Fatalf("expected active tab filename updated to renamed.go, got %q", m.FileName)
	}
	if sel, ok := m.fileTree.SelectedNode(); !ok || filepath.Clean(sel.Path) != filepath.Clean(renamedPath) {
		t.Fatalf("expected file tree cursor on renamed.go, got %+v", sel)
	}

	// Rename folder pkg -> core and verify open tab pkg/util.go synced to core/util.go.
	selectTreePath(t, &m, subDir)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyF2})
	m = updated.(Model)
	m.textInput.SetValue("core")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	movedSubFile := filepath.Join(dir, "core", "util.go")
	if _, statErr := os.Stat(movedSubFile); statErr != nil {
		t.Fatalf("expected core/util.go on disk: %v", statErr)
	}
	if idx := m.findTabByAbsPath(movedSubFile); idx < 0 {
		t.Fatalf("expected open tab for moved folder file %s to be synced, tabs=%+v", movedSubFile, m.tabs)
	}
}

func TestFileTreeDeleteWithConfirmationSyncsOpenTabs(t *testing.T) {
	dir := t.TempDir()
	keepFile := filepath.Join(dir, "keep.txt")
	delFile := filepath.Join(dir, "trash.txt")
	delDir := filepath.Join(dir, "olddir")
	delNested := filepath.Join(delDir, "nested.txt")

	if err := os.MkdirAll(delDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(keepFile, []byte("keep\n"), 0o644); err != nil {
		t.Fatalf("write keep: %v", err)
	}
	if err := os.WriteFile(delFile, []byte("trash\n"), 0o644); err != nil {
		t.Fatalf("write trash: %v", err)
	}
	if err := os.WriteFile(delNested, []byte("nested\n"), 0o644); err != nil {
		t.Fatalf("write nested: %v", err)
	}

	m := newTestModelInDir(t, dir)
	m.Width = 100
	m.Height = 24
	var err error
	m, err = m.openFile(keepFile)
	if err != nil {
		t.Fatalf("open keep: %v", err)
	}
	m, err = m.openFile(delFile)
	if err != nil {
		t.Fatalf("open trash: %v", err)
	}
	m, err = m.openFile(delNested)
	if err != nil {
		t.Fatalf("open nested: %v", err)
	}

	m.fileTree.Visible = true
	m.fileTree.Focused = true
	m.fileTree.Rebuild()
	selectTreePath(t, &m, delFile)

	// Press 'd', then press Enter (default No) -> must NOT delete.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = updated.(Model)
	if !m.treeDeleting {
		t.Fatal("expected treeDeleting=true on 'd'")
	}
	promptView := stripANSI(m.View())
	if !strings.Contains(promptView, "Delete file") || !strings.Contains(promptView, "trash.txt") {
		t.Fatalf("expected delete confirmation prompt in View(), got:\n%s", promptView)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.treeDeleting {
		t.Fatal("expected Enter to cancel delete confirmation")
	}
	if _, statErr := os.Stat(delFile); statErr != nil {
		t.Fatalf("expected trash.txt to still exist after cancel: %v", statErr)
	}

	// Press Delete then 'y' -> deletes file and closes its open tab.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDelete})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = updated.(Model)
	if _, statErr := os.Stat(delFile); !os.IsNotExist(statErr) {
		t.Fatalf("expected trash.txt to be removed")
	}
	if m.findTabByAbsPath(delFile) >= 0 {
		t.Fatalf("expected deleted file tab to be closed")
	}

	// Delete directory olddir/ -> removes folder and closes nested tab.
	selectTreePath(t, &m, delDir)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = updated.(Model)
	if _, statErr := os.Stat(delDir); !os.IsNotExist(statErr) {
		t.Fatalf("expected olddir to be removed recursively")
	}
	if m.findTabByAbsPath(delNested) >= 0 {
		t.Fatalf("expected nested file tab inside deleted folder to be closed")
	}
	if len(m.tabs) != 1 || filepath.Base(m.FileName) != "keep.txt" {
		t.Fatalf("expected keep.txt to remain as only tab, got tabs=%d active=%q", len(m.tabs), m.FileName)
	}
}

func TestEditorSplitViewsRecursiveNestedVerticalHorizontalAndClose(t *testing.T) {
	dir := t.TempDir()
	file1 := filepath.Join(dir, "left.go")
	file2 := filepath.Join(dir, "right.go")
	file3 := filepath.Join(dir, "bottom.go")
	file4 := filepath.Join(dir, "corner.go")
	if err := os.WriteFile(file1, []byte("package left\nfunc Alpha() {}\n"), 0o644); err != nil {
		t.Fatalf("write file1: %v", err)
	}
	if err := os.WriteFile(file2, []byte("package right\nfunc Beta() {}\n"), 0o644); err != nil {
		t.Fatalf("write file2: %v", err)
	}
	if err := os.WriteFile(file3, []byte("package bottom\nfunc Gamma() {}\n"), 0o644); err != nil {
		t.Fatalf("write file3: %v", err)
	}
	if err := os.WriteFile(file4, []byte("package corner\nfunc Delta() {}\n"), 0o644); err != nil {
		t.Fatalf("write file4: %v", err)
	}

	m := newTestModelInDir(t, dir)
	m.Width = 120
	m.Height = 30
	var err error
	m, err = m.openFile(file1)
	if err != nil {
		t.Fatalf("open file1: %v", err)
	}

	verifyNativeCursorCell := func(label string, wantRune rune) {
		t.Helper()
		view := m.View()
		rows := strings.Split(stripANSI(view), "\n")
		cupRow, cupCol, vis := m.primaryCursorTerminalPos(m.workspaceHeight(), m.hasPromptBar())
		if !vis {
			t.Fatalf("%s: expected visible native cursor", label)
		}
		if cupRow < 1 || cupRow > len(rows) {
			t.Fatalf("%s: cupRow %d out of range (rows=%d)", label, cupRow, len(rows))
		}
		runes := []rune(rows[cupRow-1])
		if cupCol < 1 || cupCol > len(runes) {
			t.Fatalf("%s: cupCol %d out of range (row len=%d, row=%q)", label, cupCol, len(runes), rows[cupRow-1])
		}
		if runes[cupCol-1] != wantRune {
			t.Fatalf("%s: cell at (%d,%d) = %q, want %q in row %q", label, cupRow, cupCol, runes[cupCol-1], wantRune, rows[cupRow-1])
		}
	}

	// 1) Open file2 directly into a vertical split from file tree using 'v' -> 2 panes (left.go | right.go).
	m.fileTree.Visible = true
	m.fileTree.Focused = true
	m.fileTree.Rebuild()
	selectTreePath(t, &m, file2)

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	m = updated.(Model)
	if activeNum, total := m.splitPaneStatus(); total != 2 || activeNum != 2 || m.fileTree.Focused {
		t.Fatalf("expected 2-pane split focused on pane 2, got (%d/%d) treeFocused=%v", activeNum, total, m.fileTree.Focused)
	}
	if filepath.Base(m.FileName) != "right.go" {
		t.Fatalf("expected pane 2 active file right.go, got %q", m.FileName)
	}

	// 2) Recursively subdivide pane 2 horizontally via file tree 's' with file3 -> 3 panes:
	//    left.go | (right.go / bottom.go)
	m.fileTree.Visible = false
	m, err = m.openFileInSplit(file3, SplitHorizontal)
	if err != nil {
		t.Fatalf("openFileInSplit horizontal: %v", err)
	}
	if activeNum, total := m.splitPaneStatus(); total != 3 || activeNum != 3 {
		t.Fatalf("expected 3 recursive panes focused on pane 3, got (%d/%d)", activeNum, total)
	}

	// 3) Recursively subdivide pane 3 vertically with Alt+\ and open file4 -> 4 nested panes!
	//    left.go | (right.go / (bottom.go | corner.go))
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'\\'}, Alt: true})
	m = updated.(Model)
	if activeNum, total := m.splitPaneStatus(); total != 4 || activeNum != 4 {
		t.Fatalf("expected 4 recursive panes focused on pane 4, got (%d/%d)", activeNum, total)
	}
	m, err = m.openFile(file4)
	if err != nil {
		t.Fatalf("open file4 in pane 4: %v", err)
	}

	// Verify all 4 files render simultaneously, status bar shows SPLIT 4/4, and no line overflows m.Width.
	fourView := m.View()
	fourPlain := stripANSI(fourView)
	for _, needle := range []string{"left.go", "right.go", "bottom.go", "corner.go", "package left", "package right", "package bottom", "package corner", "SPLIT 4/4"} {
		if !strings.Contains(fourPlain, needle) {
			t.Fatalf("expected 4-pane recursive split to contain %q:\n%s", needle, fourPlain)
		}
	}
	for idx, row := range strings.Split(fourView, "\n") {
		if w := lipgloss.Width(row); w > m.Width {
			t.Fatalf("4-pane split row %d width %d exceeds terminal width %d: %q", idx, w, m.Width, stripANSI(row))
		}
	}

	// Verify native cursor cell alignment in nested pane 4 ('D' in "func Delta() {}").
	m.CursorRow = 1
	m.CursorCol = 5
	m = m.updateViewport()
	verifyNativeCursorCell("nested pane 4 (corner.go)", 'D')

	// Cycle focus with Alt+w across all 4 panes: 4 -> 1 -> 2 -> 3 -> 4 and verify each pane's cursor!
	expectedOrder := []struct {
		file string
		ch   rune
	}{
		{"left.go", 'A'},
		{"right.go", 'B'},
		{"bottom.go", 'G'},
		{"corner.go", 'D'},
	}
	for i, exp := range expectedOrder {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}, Alt: true})
		m = updated.(Model)
		activeNum, total := m.splitPaneStatus()
		if activeNum != i+1 || total != 4 || filepath.Base(m.FileName) != exp.file {
			t.Fatalf("cycle %d: got pane %d/%d file=%q, want %d/4 %s", i, activeNum, total, m.FileName, i+1, exp.file)
		}
		m.CursorRow = 1
		m.CursorCol = 5
		m = m.updateViewport()
		verifyNativeCursorCell("cycle pane "+exp.file, exp.ch)
	}

	// Close panes one by one with Alt+q: 4 -> 3 -> 2 -> 1 (single-pane), preserving all 4 open tabs!
	for wantTotal := 3; wantTotal >= 1; wantTotal-- {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}, Alt: true})
		m = updated.(Model)
		_, total := m.splitPaneStatus()
		if wantTotal == 1 {
			if m.hasSplits() || total != 0 {
				t.Fatalf("expected split mode exited after closing down to 1 pane, got hasSplits=%v total=%d", m.hasSplits(), total)
			}
		} else if total != wantTotal {
			t.Fatalf("after closing pane expected %d panes remaining, got %d", wantTotal, total)
		}
	}
	if len(m.tabs) != 4 {
		t.Fatalf("expected all 4 tabs preserved after closing splits, got %d", len(m.tabs))
	}
}

func TestSameFileSplitLiveSyncAndHelpDocumentation(t *testing.T) {
	cfg := config.DefaultConfig()
	m := newIndentTestModel(t, "same.go", []string{"line one", "line two", "line three"}, cfg)
	m.Width = 90
	m.Height = 20

	// Split same file vertically via Command Palette.
	m, _ = m.executePaletteEntry(PickerEntry{ID: "builtin.split_vertical"})
	if !m.hasSplits() {
		t.Fatalf("expected vertical split via Command Palette")
	}

	// Edit line 0 in pane 2 -> both panes should display the live edit.
	m.Lines[0] = "UPDATED_LIVE"
	plain := stripANSI(m.View())
	if strings.Count(plain, "UPDATED_LIVE") < 2 {
		t.Fatalf("expected live edit on shared file to appear in both panes:\n%s", plain)
	}

	// Help menu documents both new split shortcuts and file tree rename/delete.
	m.Height = 44
	helpOut := stripANSI(m.viewHelpMenu(""))
	for _, needle := range []string{"Split vert / horiz", "Switch / close split", "Rename file/dir", "Delete file/dir", "Open in v/h split"} {
		if !strings.Contains(helpOut, needle) {
			t.Fatalf("expected help menu to mention %q:\n%s", needle, helpOut)
		}
	}
}
