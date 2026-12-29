package ui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"golang.org/x/term"
)

const (
	syncUpdateBegin = "\x1b[?2026h"
	syncUpdateEnd   = "\x1b[?2026l"
	ansiShowCursor  = "\x1b[?25h"
	ansiHideCursor  = "\x1b[?25l"
)

type nativeCursorPos struct {
	visible bool
	row     int // 1-based terminal row
	col     int // 1-based terminal column
}

// NativeCursorOutput wraps stdout for Bubble Tea so every rendered frame is
// wrapped in Synchronized Output (CSI ?2026h/l) and positions the real
// hardware terminal cursor at Larry's active editor cursor. This allows
// terminal-native GPU cursor shaders and trails (Ghostty, Kitty, WezTerm, etc.),
// cursor shape, blink, and IME positioning to work seamlessly inside Larry.
type NativeCursorOutput struct {
	*os.File // embedded so Bubble Tea's term.File / IsTerminal / GetSize checks work

	mu           sync.Mutex
	out          io.Writer
	active       bool
	target       nativeCursorPos
	lastWritten  nativeCursorPos
	hasLastView  bool
	lastViewHash uint64
	lastViewLen  int
}

var (
	nativeCursorMu     sync.RWMutex
	activeNativeCursor *NativeCursorOutput
)

// EnableNativeCursorSync creates and activates a NativeCursorOutput wrapping f
// when f is a real TTY. Pass the returned writer to tea.WithOutput(...).
// Returns nil when f is not a terminal.
func EnableNativeCursorSync(f *os.File) *NativeCursorOutput {
	if f == nil || !term.IsTerminal(int(f.Fd())) {
		return nil
	}
	nco := &NativeCursorOutput{
		File:   f,
		out:    f,
		active: true,
	}
	nativeCursorMu.Lock()
	activeNativeCursor = nco
	nativeCursorMu.Unlock()
	return nco
}

func newNativeCursorOutputForTest(w io.Writer) *NativeCursorOutput {
	nco := &NativeCursorOutput{
		out:    w,
		active: true,
	}
	nativeCursorMu.Lock()
	activeNativeCursor = nco
	nativeCursorMu.Unlock()
	return nco
}

// DisableNativeCursorSync deactivates native cursor positioning (used on quit
// so Bubble Tea's shutdown restores the user's shell cursor cleanly).
func DisableNativeCursorSync() {
	nativeCursorMu.Lock()
	nco := activeNativeCursor
	activeNativeCursor = nil
	nativeCursorMu.Unlock()
	if nco != nil {
		nco.mu.Lock()
		nco.active = false
		nco.mu.Unlock()
	}
}

func nativeCursorActive() bool {
	nativeCursorMu.RLock()
	nco := activeNativeCursor
	nativeCursorMu.RUnlock()
	if nco == nil {
		return false
	}
	nco.mu.Lock()
	ok := nco.active
	nco.mu.Unlock()
	return ok
}

// Write intercepts Bubble Tea's standardRenderer.flush() writes and appends
// the real terminal cursor CUP sequence inside a single atomic Mode 2026 frame.
// Importantly, it avoids toggling DECTCEM (?25l/?25h) when the cursor stays
// visible between frames so Ghostty/Kitty cursor trail shaders animate smoothly.
func (n *NativeCursorOutput) Write(p []byte) (int, error) {
	n.mu.Lock()
	defer n.mu.Unlock()

	if !n.active || n.out == nil {
		if n.out != nil {
			return n.out.Write(p)
		}
		return len(p), nil
	}

	var buf bytes.Buffer
	buf.Grow(len(p) + 48)
	buf.WriteString(syncUpdateBegin)
	buf.Write(p)
	if n.target.visible && n.target.row >= 1 && n.target.col >= 1 {
		fmt.Fprintf(&buf, "\x1b[%d;%dH", n.target.row, n.target.col)
		if !n.lastWritten.visible {
			buf.WriteString(ansiShowCursor)
		}
		n.lastWritten = n.target
	} else {
		if n.lastWritten.visible {
			buf.WriteString(ansiHideCursor)
		}
		n.lastWritten = nativeCursorPos{visible: false}
	}
	buf.WriteString(syncUpdateEnd)

	if _, err := n.out.Write(buf.Bytes()); err != nil {
		return 0, err
	}
	return len(p), nil
}

// WriteString passes Bubble Tea control sequences (enter/exit alt-screen,
// clear screen, cursor visibility) straight through while keeping visibility
// tracking synchronized.
func (n *NativeCursorOutput) WriteString(s string) (int, error) {
	n.mu.Lock()
	defer n.mu.Unlock()

	if strings.Contains(s, ansiHideCursor) {
		n.lastWritten.visible = false
	}
	if strings.Contains(s, ansiShowCursor) {
		n.lastWritten.visible = true
	}
	if n.out == nil {
		return len(s), nil
	}
	return io.WriteString(n.out, s)
}

func fnv64aString(s string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	var h uint64 = offset64
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime64
	}
	return h
}

// syncNativeCursorForView records the target cursor position for the upcoming
// Bubble Tea flush. If the rendered View string is byte-for-byte identical to
// the previous frame (e.g. moving horizontally on a line where a diagnostic
// hides Ln/Col in the status bar), Bubble Tea skips flush(), so we emit a
// minimal atomic cursor-move sequence immediately.
func syncNativeCursorForView(visible bool, row, col int, view string) {
	nativeCursorMu.RLock()
	nco := activeNativeCursor
	nativeCursorMu.RUnlock()
	if nco == nil {
		return
	}

	target := nativeCursorPos{visible: visible, row: row, col: col}
	if !visible || row < 1 || col < 1 {
		target = nativeCursorPos{visible: false}
	}
	vh := fnv64aString(view)
	vl := len(view)

	nco.mu.Lock()
	defer nco.mu.Unlock()
	if !nco.active || nco.out == nil {
		return
	}

	nco.target = target
	sameView := nco.hasLastView && nco.lastViewHash == vh && nco.lastViewLen == vl
	nco.lastViewHash = vh
	nco.lastViewLen = vl
	nco.hasLastView = true

	if sameView && target != nco.lastWritten {
		var buf bytes.Buffer
		buf.Grow(40)
		buf.WriteString(syncUpdateBegin)
		if target.visible {
			fmt.Fprintf(&buf, "\x1b[%d;%dH", target.row, target.col)
			if !nco.lastWritten.visible {
				buf.WriteString(ansiShowCursor)
			}
		} else if nco.lastWritten.visible {
			buf.WriteString(ansiHideCursor)
		}
		buf.WriteString(syncUpdateEnd)
		_, _ = nco.out.Write(buf.Bytes())
		nco.lastWritten = target
	}
}

// primaryCursorTerminalPos returns the 1-based terminal (row, col) of the
// primary editor cursor when it is visible in the main editor viewport.
func (m *Model) primaryCursorTerminalPos(wsHeight int, hasPrompt bool) (row, col int, visible bool) {
	if m.Quitting || m.showWelcome || m.fileTree.Focused || hasPrompt {
		return 0, 0, false
	}
	if m.finding || m.globalReplacing || m.themePickerActive || m.pickerActive || m.pluginHover.Visible || m.showHelp {
		return 0, 0, false
	}

	rect := m.activePaneRect(wsHeight)
	editorH := rect.height
	if editorH < 1 {
		return 0, 0, false
	}

	leftChrome := rect.colOffset
	if !rect.hideLeftBorder {
		leftChrome += 1 // left border │
	}
	if m.Config.LineNumbers {
		if len(m.Lines) == 0 {
			leftChrome += 5 // "   1 " fallback in empty editor view
		} else {
			// Match writeGutterANSI exactly: 1 git sign + numDigits + 1 trailing space.
			leftChrome += 1 + lineNumberDigits(len(m.Lines)) + 1
		}
	}

	if len(m.Lines) == 0 {
		if leftChrome >= rect.colOffset+rect.width || leftChrome >= m.Width {
			return 0, 0, false
		}
		return rect.rowOffset + 1, leftChrome + 1, true
	}

	if m.CursorRow < 0 || m.CursorRow >= len(m.Lines) {
		return 0, 0, false
	}

	textW := m.editorTextWidth()
	if textW < 1 {
		return 0, 0, false
	}

	var relRow, visCol int
	if m.Config.WordWrap {
		m.ensureVisualLineCache(textW)
		chunkIdx, chunkVisCol, _ := wrappedChunkForCol(m.Lines[m.CursorRow], m.CursorCol, textW, m.Config.TabWidth)
		relRow = m.visualLinePrefix[m.CursorRow] + chunkIdx - m.yOffset
		visCol = chunkVisCol
		if visCol >= textW {
			visCol = textW - 1
		}
	} else {
		relRow = m.CursorRow - m.yOffset
		visCol = cursorVisualCol(m.Lines[m.CursorRow], m.CursorCol, m.Config.TabWidth) - m.xOffset
	}

	if relRow < 0 || relRow >= editorH || visCol < 0 || visCol >= textW {
		return 0, 0, false
	}

	screenRow := rect.rowOffset + relRow
	screenCol := leftChrome + visCol
	if screenRow < 0 || screenRow >= wsHeight || screenCol < 0 || screenCol >= m.Width {
		return 0, 0, false
	}
	return screenRow + 1, screenCol + 1, true
}
