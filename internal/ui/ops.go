package ui

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

type OpType int

const (
	OpInsert OpType = iota
	OpDelete
	OpMultiEdit
	OpReplaceAll
)

type EditOp struct {
	Type          OpType
	Row           int
	Col           int
	Text          string
	RangeEdits    []RangeEdit
	BeforeCursors []CursorSelection
	AfterCursors  []CursorSelection
	BeforeLines   []string
	AfterLines    []string
	BeforeRow     int
	BeforeCol     int
	AfterRow      int
	AfterCol      int
}

var writeClipboard = func(m Model, text string) error {
	return m.clipboardWrite(text)
}

var readClipboard = func(m Model) (string, error) {
	return m.clipboardRead()
}

func (m Model) getSelectedText() string {
	if !m.selecting || len(m.Lines) == 0 {
		return ""
	}
	sr, sc, er, ec := m.primaryCursor().selectionRange(m.Lines)
	return extractRangeText(m.Lines, sr, sc, er, ec)
}

// deleteRange deletes the half-open range [sr:sc .. er:ec) and places the
// cursor at (sr, sc) with selecting cleared.
func (m Model) deleteRange(sr, sc, er, ec int) Model {
	if len(m.Lines) == 0 {
		m.selecting = false
		return m
	}
	if sr > er || (sr == er && sc > ec) {
		sr, er = er, sr
		sc, ec = ec, sc
	}
	sr = clampInt(sr, 0, len(m.Lines)-1)
	er = clampInt(er, 0, len(m.Lines)-1)
	sc = clampInt(sc, 0, lineRuneLen(m.Lines, sr))
	ec = clampInt(ec, 0, lineRuneLen(m.Lines, er))

	m.markModified()
	applyRangeReplace(&m.Lines, sr, sc, er, ec, "")
	m.CursorRow = sr
	m.CursorCol = sc
	m.selecting = false
	return m
}

func (m Model) deleteSelectedText() Model {
	if !m.selecting || len(m.Lines) == 0 {
		return m
	}
	sr, sc, er, ec := m.primaryCursor().selectionRange(m.Lines)
	return m.deleteRange(sr, sc, er, ec)
}

func (m Model) deleteEmptyLineAtCursor() Model {
	if m.CursorRow < 0 || m.CursorRow >= len(m.Lines) {
		return m
	}

	if m.Lines[m.CursorRow] != "" || len(m.Lines) <= 1 {
		return m
	}

	m.markModified()

	if m.CursorRow == len(m.Lines)-1 {
		prevLine := []rune(m.Lines[m.CursorRow-1])
		m.pushUndo(EditOp{Type: OpDelete, Row: m.CursorRow - 1, Col: len(prevLine), Text: "\n"})
		m.Lines = m.Lines[:m.CursorRow]
		m.CursorRow = len(m.Lines) - 1
	} else {
		m.pushUndo(EditOp{Type: OpDelete, Row: m.CursorRow, Col: 0, Text: "\n"})
		m.Lines = append(m.Lines[:m.CursorRow], m.Lines[m.CursorRow+1:]...)
	}

	m.CursorCol = 0
	m.selecting = false
	m.statusMsg = "Removed empty line"
	return m
}

func (m Model) insertTextAtCursor(text string) Model {
	if text == "" {
		return m
	}

	m.markModified()
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	linesToInsert := strings.Split(text, "\n")

	row := m.CursorRow
	col := m.CursorCol
	if row >= len(m.Lines) {
		row = len(m.Lines) - 1
	}
	if row < 0 {
		row = 0
		m.Lines = []string{""}
	}

	line := []rune(m.Lines[row])
	if col > len(line) {
		col = len(line)
	}

	prefix := string(line[:col])
	suffix := string(line[col:])

	if len(linesToInsert) == 1 {
		m.Lines[row] = prefix + linesToInsert[0] + suffix
		m.CursorCol += len([]rune(linesToInsert[0]))
	} else {
		m.Lines[row] = prefix + linesToInsert[0]
		var middleLines []string
		for i := 1; i < len(linesToInsert)-1; i++ {
			middleLines = append(middleLines, linesToInsert[i])
		}

		lastInsertLine := linesToInsert[len(linesToInsert)-1]
		lastLineContent := lastInsertLine + suffix

		newLines := make([]string, 0)
		newLines = append(newLines, m.Lines[:row+1]...)
		newLines = append(newLines, middleLines...)
		newLines = append(newLines, lastLineContent)
		newLines = append(newLines, m.Lines[row+1:]...)
		m.Lines = newLines

		m.CursorRow += len(linesToInsert) - 1
		m.CursorCol = len([]rune(lastInsertLine))
	}
	return m
}

func (m Model) clipboardWrite(text string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("pbcopy")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard", "-in")
	}

	cmd.Stdin = strings.NewReader(text)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if runtime.GOOS == "linux" {
			wlCmd := exec.Command("wl-copy")
			wlCmd.Stdin = strings.NewReader(text)
			if errWl := wlCmd.Run(); errWl == nil {
				return nil
			}
		}
		return fmt.Errorf("%v: %s", err, stderr.String())
	}
	return nil
}

func (m Model) clipboardRead() (string, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("pbpaste")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard", "-out")
	}

	out, err := cmd.Output()
	if err != nil {
		if runtime.GOOS == "linux" {
			wlCmd := exec.Command("wl-paste")
			outWl, errWl := wlCmd.Output()
			if errWl == nil {
				return string(outWl), nil
			}
		}
		return "", err
	}
	return string(out), nil
}

func (m *Model) pushUndo(op EditOp) {
	m.UndoStack = append(m.UndoStack, op)
	m.RedoStack = nil
}

func (m *Model) markModified() {
	m.Modified = true
	m.markdownCacheValid = false
	m.invalidateVisualCache()
}

func (m Model) undo() Model {
	if len(m.UndoStack) == 0 {
		m.statusMsg = "Nothing to undo"
		return m
	}

	op := m.UndoStack[len(m.UndoStack)-1]
	m.UndoStack = m.UndoStack[:len(m.UndoStack)-1]

	switch op.Type {
	case OpInsert:
		lines := strings.Split(op.Text, "\n")
		endRow, endCol := op.Row, op.Col+len([]rune(lines[0]))
		if len(lines) > 1 {
			endRow = op.Row + len(lines) - 1
			endCol = len([]rune(lines[len(lines)-1]))
		}
		m = m.deleteRange(op.Row, op.Col, endRow, endCol)

	case OpDelete:
		m.CursorRow = op.Row
		m.CursorCol = op.Col
		m = m.insertTextAtCursor(op.Text)

	case OpMultiEdit:
		// Reverse order of recorded edits restores the exact buffer in O(k) time/memory.
		for i := len(op.RangeEdits) - 1; i >= 0; i-- {
			e := op.RangeEdits[i]
			applyRangeReplace(&m.Lines, e.StartRow, e.StartCol, e.NewRow, e.NewCol, e.OldText)
		}
		m.setAllCursors(cloneCursors(op.BeforeCursors))
		m.markModified()

	case OpReplaceAll:
		m.Lines = append([]string(nil), op.BeforeLines...)
		if len(m.Lines) == 0 {
			m.Lines = []string{""}
		}
		m.CursorRow = clampInt(op.BeforeRow, 0, len(m.Lines)-1)
		m.CursorCol = clampInt(op.BeforeCol, 0, lineRuneLen(m.Lines, m.CursorRow))
		m.selecting = false
		m.clearExtraCursors()
		m.markModified()
	}

	m.RedoStack = append(m.RedoStack, op)
	m.statusMsg = "Undid change"
	return m
}

func (m Model) redo() Model {
	if len(m.RedoStack) == 0 {
		m.statusMsg = "Nothing to redo"
		return m
	}

	op := m.RedoStack[len(m.RedoStack)-1]
	m.RedoStack = m.RedoStack[:len(m.RedoStack)-1]

	switch op.Type {
	case OpInsert:
		m.CursorRow = op.Row
		m.CursorCol = op.Col
		m = m.insertTextAtCursor(op.Text)

	case OpDelete:
		lines := strings.Split(op.Text, "\n")
		endRow, endCol := op.Row, op.Col+len([]rune(lines[0]))
		if len(lines) > 1 {
			endRow = op.Row + len(lines) - 1
			endCol = len([]rune(lines[len(lines)-1]))
		}
		m = m.deleteRange(op.Row, op.Col, endRow, endCol)

	case OpMultiEdit:
		for _, e := range op.RangeEdits {
			applyRangeReplace(&m.Lines, e.StartRow, e.StartCol, e.EndRow, e.EndCol, e.NewText)
		}
		m.setAllCursors(cloneCursors(op.AfterCursors))
		m.markModified()

	case OpReplaceAll:
		m.Lines = append([]string(nil), op.AfterLines...)
		if len(m.Lines) == 0 {
			m.Lines = []string{""}
		}
		m.CursorRow = clampInt(op.AfterRow, 0, len(m.Lines)-1)
		m.CursorCol = clampInt(op.AfterCol, 0, lineRuneLen(m.Lines, m.CursorRow))
		m.selecting = false
		m.clearExtraCursors()
		m.markModified()
	}

	m.UndoStack = append(m.UndoStack, op)
	m.statusMsg = "Redid change"
	return m
}
