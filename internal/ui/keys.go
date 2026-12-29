package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
)

type KeyMap struct {
	Quit               key.Binding
	SelectAll          key.Binding
	MoveSelectionDown  key.Binding
	MoveSelectionUp    key.Binding
	MoveSelectionLeft  key.Binding
	MoveSelectionRight key.Binding
	Copy               key.Binding
	Paste              key.Binding
	Cut                key.Binding
	Save               key.Binding
	Open               key.Binding
	FocusTree          key.Binding
	CursorUp           key.Binding
	CursorDown         key.Binding
	CursorLeft         key.Binding
	CursorRight        key.Binding
	Backspace          key.Binding
	Delete             key.Binding
	Undo               key.Binding
	Redo               key.Binding
	GoToLine           key.Binding
	ToggleHelp         key.Binding
	Search             key.Binding
	Replace            key.Binding
	GlobalReplace      key.Binding
	GlobalFinder       key.Binding
	// Agile Navigation
	JumpWordLeft          key.Binding
	JumpWordRight         key.Binding
	JumpLinesUp           key.Binding
	JumpLinesDown         key.Binding
	SelectWordLeft        key.Binding
	SelectWordRight       key.Binding
	SelectLinesUp         key.Binding
	SelectLinesDown       key.Binding
	LineStart             key.Binding
	LineEnd               key.Binding
	FileStart             key.Binding
	FileEnd               key.Binding
	SelectToLineStart     key.Binding
	SelectToLineEnd       key.Binding
	ToggleMarkdownPreview key.Binding
	ToggleWordWrap        key.Binding
	NewTab                key.Binding
	CloseTab              key.Binding
	NextTab               key.Binding
	PrevTab               key.Binding
	SelectNextOccurrence  key.Binding
	SelectAllOccurrences  key.Binding
	AddCursorUp           key.Binding
	AddCursorDown         key.Binding
	CommandPalette        key.Binding
	ThemePicker           key.Binding
	ToggleComment         key.Binding
	SplitVertical         key.Binding
	SplitHorizontal       key.Binding
	SwitchSplit           key.Binding
	CloseSplit            key.Binding
}

func normalizeLeaderKey(leader string) string {
	leader = strings.ToLower(strings.TrimSpace(leader))
	if leader == "" {
		return "ctrl"
	}
	return leader
}

func displayLeaderKey(leader string) string {
	l := normalizeLeaderKey(leader)
	return strings.ToUpper(l[:1]) + l[1:]
}

func NewKeyMap(leader string) KeyMap {
	leader = normalizeLeaderKey(leader)
	prevTabKeys := []string{"alt+["}
	nextTabKeys := []string{"alt+]"}
	addCursorUpKeys := []string{"alt+up"}
	addCursorDownKeys := []string{"alt+down"}
	paletteKeys := []string{"alt+p", "f1"}
	themePickerKeys := []string{"alt+t"}
	// Terminals send ASCII 0x1F ("ctrl+_") for Ctrl+/; include "ctrl+/" for
	// enhanced keyboard protocols and "alt+/" as a universal fallback.
	toggleCommentKeys := []string{"ctrl+_", "ctrl+/", "alt+/"}
	splitVertKeys := []string{"alt+\\", "alt+v"}
	splitHorizKeys := []string{"alt+-", "alt+s"}
	switchSplitKeys := []string{"alt+w", "f6"}
	closeSplitKeys := []string{"alt+q"}
	if leader == "alt" {
		prevTabKeys = append(prevTabKeys, "ctrl+left")
		nextTabKeys = append(nextTabKeys, "ctrl+right")
		addCursorUpKeys = []string{"ctrl+up"}
		addCursorDownKeys = []string{"ctrl+down"}
		paletteKeys = []string{"ctrl+p", "f1"}
		themePickerKeys = []string{"ctrl+t"}
		toggleCommentKeys = []string{"alt+/", "ctrl+_", "ctrl+/"}
		splitVertKeys = []string{"ctrl+\\", "alt+\\"}
		splitHorizKeys = []string{"alt+-"}
		switchSplitKeys = []string{"ctrl+w", "f6"}
		closeSplitKeys = []string{"ctrl+q"}
	} else {
		prevTabKeys = append(prevTabKeys, "alt+left")
		nextTabKeys = append(nextTabKeys, "alt+right")
	}

	return KeyMap{
		Quit:               key.NewBinding(key.WithKeys(leader + "+q")),
		SelectAll:          key.NewBinding(key.WithKeys(leader + "+a")),
		MoveSelectionDown:  key.NewBinding(key.WithKeys("shift+down")),
		MoveSelectionLeft:  key.NewBinding(key.WithKeys("shift+left")),
		MoveSelectionRight: key.NewBinding(key.WithKeys("shift+right")),
		MoveSelectionUp:    key.NewBinding(key.WithKeys("shift+up")),
		Copy:               key.NewBinding(key.WithKeys(leader + "+c")),
		Paste:              key.NewBinding(key.WithKeys(leader + "+v")),
		Cut:                key.NewBinding(key.WithKeys(leader + "+x")),
		Save:               key.NewBinding(key.WithKeys(leader + "+s")),
		Open:               key.NewBinding(key.WithKeys(leader + "+o")),
		FocusTree:          key.NewBinding(key.WithKeys(leader + "+e")),
		CursorUp:           key.NewBinding(key.WithKeys("up")),
		CursorDown:         key.NewBinding(key.WithKeys("down")),
		CursorLeft:         key.NewBinding(key.WithKeys("left")),
		CursorRight:        key.NewBinding(key.WithKeys("right")),
		Backspace:          key.NewBinding(key.WithKeys("backspace")),
		Delete:             key.NewBinding(key.WithKeys("delete")),
		Undo:               key.NewBinding(key.WithKeys(leader + "+z")),
		Redo:               key.NewBinding(key.WithKeys(leader + "+r")),
		GoToLine:           key.NewBinding(key.WithKeys(leader + "+g")),
		ToggleHelp:         key.NewBinding(key.WithKeys(leader + "+h")),
		Search:             key.NewBinding(key.WithKeys(leader + "+f")),
		Replace:            key.NewBinding(key.WithKeys(leader + "+t")),
		GlobalReplace:      key.NewBinding(key.WithKeys(leader + "+w")),
		GlobalFinder:       key.NewBinding(key.WithKeys(leader + "+p")),
		// Agile Navigation
		JumpWordLeft:          key.NewBinding(key.WithKeys(leader + "+left")),
		JumpWordRight:         key.NewBinding(key.WithKeys(leader + "+right")),
		JumpLinesUp:           key.NewBinding(key.WithKeys(leader + "+up")),
		JumpLinesDown:         key.NewBinding(key.WithKeys(leader + "+down")),
		SelectWordLeft:        key.NewBinding(key.WithKeys(leader+"+shift+left", "alt+shift+left")),
		SelectWordRight:       key.NewBinding(key.WithKeys(leader+"+shift+right", "alt+shift+right")),
		SelectLinesUp:         key.NewBinding(key.WithKeys(leader+"+shift+up", "alt+shift+up")),
		SelectLinesDown:       key.NewBinding(key.WithKeys(leader+"+shift+down", "alt+shift+down")),
		LineStart:             key.NewBinding(key.WithKeys("home")),
		LineEnd:               key.NewBinding(key.WithKeys("end")),
		FileStart:             key.NewBinding(key.WithKeys(leader + "+home")),
		FileEnd:               key.NewBinding(key.WithKeys(leader + "+end")),
		SelectToLineStart:     key.NewBinding(key.WithKeys("shift+home")),
		SelectToLineEnd:       key.NewBinding(key.WithKeys("shift+end")),
		ToggleMarkdownPreview: key.NewBinding(key.WithKeys(leader + "+u")),
		ToggleWordWrap:        key.NewBinding(key.WithKeys(leader + "+l")),
		NewTab:                key.NewBinding(key.WithKeys(leader + "+n")),
		CloseTab:              key.NewBinding(key.WithKeys(leader + "+d")),
		PrevTab:               key.NewBinding(key.WithKeys(prevTabKeys...)),
		NextTab:               key.NewBinding(key.WithKeys(nextTabKeys...)),
		SelectNextOccurrence:  key.NewBinding(key.WithKeys(leader+"+k", "alt+i")),
		SelectAllOccurrences:  key.NewBinding(key.WithKeys(leader+"+b", "alt+I")),
		AddCursorUp:           key.NewBinding(key.WithKeys(addCursorUpKeys...)),
		AddCursorDown:         key.NewBinding(key.WithKeys(addCursorDownKeys...)),
		CommandPalette:        key.NewBinding(key.WithKeys(paletteKeys...)),
		ThemePicker:           key.NewBinding(key.WithKeys(themePickerKeys...)),
		ToggleComment:         key.NewBinding(key.WithKeys(toggleCommentKeys...)),
		SplitVertical:         key.NewBinding(key.WithKeys(splitVertKeys...)),
		SplitHorizontal:       key.NewBinding(key.WithKeys(splitHorizKeys...)),
		SwitchSplit:           key.NewBinding(key.WithKeys(switchSplitKeys...)),
		CloseSplit:            key.NewBinding(key.WithKeys(closeSplitKeys...)),
	}
}

var DefaultKeyMap = NewKeyMap("ctrl")
