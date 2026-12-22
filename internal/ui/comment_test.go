package ui

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"larry/internal/config"
)

func TestCommentSyntaxDetection(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		lines    []string
		want     commentSyntax
		wantOK   bool
	}{
		// Basenames & prefixes
		{"dockerfile", "Dockerfile", nil, commentHash, true},
		{"dockerfile variant", "Dockerfile.dev", nil, commentHash, true},
		{"makefile", "Makefile", nil, commentHash, true},
		{"cmake", "CMakeLists.txt", nil, commentHash, true},
		{"env variant", ".env.local", nil, commentHash, true},
		{"go.mod", "go.mod", nil, commentSlash, true},
		{"tsconfig", "tsconfig.json", nil, commentSlash, true},
		{"vimrc", ".vimrc", nil, commentQuote, true},
		{"jenkinsfile", "Jenkinsfile", nil, commentSlash, true},

		// Extensions
		{"go", "main.go", nil, commentSlash, true},
		{"typescript", "app.ts", nil, commentSlash, true},
		{"rust", "lib.rs", nil, commentSlash, true},
		{"dart", "widget.dart", nil, commentSlash, true},
		{"scss", "style.scss", nil, commentSlash, true},
		{"jsonc", "config.jsonc", nil, commentSlash, true},
		{"python", "script.py", nil, commentHash, true},
		{"ruby", "app.rb", nil, commentHash, true},
		{"shell", "run.sh", nil, commentHash, true},
		{"yaml", "ci.yml", nil, commentHash, true},
		{"toml", "Cargo.toml", nil, commentHash, true},
		{"lua", "init.lua", nil, commentDash, true},
		{"sql", "query.sql", nil, commentDash, true},
		{"haskell", "Main.hs", nil, commentDash, true},
		{"clojure", "core.clj", nil, commentSemi, true},
		{"asm", "boot.asm", nil, commentSemi, true},
		{"latex", "paper.tex", nil, commentPct, true},
		{"erlang", "srv.erl", nil, commentPct, true},
		{"batch", "build.bat", nil, commentRem, true},
		{"vim", "plugin.vim", nil, commentQuote, true},
		{"vb", "macro.vb", nil, commentApos, true},
		{"fortran", "calc.f90", nil, commentBang, true},
		{"html", "index.html", nil, commentHTML, true},
		{"xml", "data.xml", nil, commentHTML, true},
		{"svg", "icon.svg", nil, commentHTML, true},
		{"csproj via xmlExtensions", "App.csproj", nil, commentHTML, true},
		{"markdown", "README.md", nil, commentHTML, true},
		{"vue", "App.vue", nil, commentHTML, true},
		{"css", "theme.css", nil, commentCSS, true},
		{"ocaml", "main.ml", nil, commentML, true},

		// Unsupported
		{"strict json", "package.json", nil, commentSyntax{}, false},
		{"plain text", "notes.txt", nil, commentSyntax{}, false},
		{"unnamed empty", "", []string{"hello"}, commentSyntax{}, false},

		// Shebang detection on extensionless files
		{"shebang python", "myscript", []string{"#!/usr/bin/env python3", "print(1)"}, commentHash, true},
		{"shebang bash", "deploy", []string{"#!/bin/bash", "echo hi"}, commentHash, true},
		{"shebang node env -S", "cli", []string{"#!/usr/bin/env -S node", "console.log(1)"}, commentSlash, true},
		{"shebang lua", "", []string{"#!/usr/bin/env lua", "print(1)"}, commentDash, true},
		{"shebang escript", "run", []string{"#!/usr/bin/env escript", "main(_) -> ok."}, commentPct, true},
		{"shebang sbcl", "run", []string{"#!/usr/bin/env sbcl", "(print 1)"}, commentSemi, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := commentSyntaxForFile(tc.filename, tc.lines)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("commentSyntaxForFile(%q) = (%+v, %v), want (%+v, %v)", tc.filename, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestToggleCommentMultiLineAlignedAndUndoRedo(t *testing.T) {
	orig := []string{
		"func f() {",
		"    if ok {",
		"        run()",
		"",
		"        done()",
		"    }",
		"}",
	}
	m := InitialModel("main.go", append([]string(nil), orig...), config.DefaultConfig())
	m.Width = 80
	m.Height = 20
	// Select rows 1..5
	m.selecting = true
	m.startRow, m.startCol = 1, 0
	m.CursorRow, m.CursorCol = 5, 5

	// Ctrl+/ arrives as Ctrl+_ in terminals
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	m = updated.(Model)

	wantCommented := []string{
		"func f() {",
		"    // if ok {",
		"    //     run()",
		"",
		"    //     done()",
		"    // }",
		"}",
	}
	if !reflect.DeepEqual(m.Lines, wantCommented) {
		t.Fatalf("after comment:\n%#v\nwant:\n%#v", m.Lines, wantCommented)
	}
	if !m.selecting {
		t.Fatal("expected selection to remain active after toggling comment")
	}
	if m.statusMsg != "Commented 4 lines" {
		t.Fatalf("statusMsg = %q, want %q", m.statusMsg, "Commented 4 lines")
	}

	// Toggle back using Alt+/
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}, Alt: true})
	m = updated.(Model)
	if !reflect.DeepEqual(m.Lines, orig) {
		t.Fatalf("after uncomment:\n%#v\nwant:\n%#v", m.Lines, orig)
	}
	if m.statusMsg != "Uncommented 4 lines" {
		t.Fatalf("statusMsg = %q, want %q", m.statusMsg, "Uncommented 4 lines")
	}

	// Single undo restores commented state; second undo restores original
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	m = updated.(Model)
	if !reflect.DeepEqual(m.Lines, wantCommented) {
		t.Fatalf("after 1st undo:\n%#v\nwant:\n%#v", m.Lines, wantCommented)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	m = updated.(Model)
	if !reflect.DeepEqual(m.Lines, orig) {
		t.Fatalf("after 2nd undo:\n%#v\nwant:\n%#v", m.Lines, orig)
	}

	// Single redo reapplies comments atomically
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	m = updated.(Model)
	if !reflect.DeepEqual(m.Lines, wantCommented) {
		t.Fatalf("after redo:\n%#v\nwant:\n%#v", m.Lines, wantCommented)
	}
}

func TestToggleCommentMixedSelectionAndNoSpaceUncomment(t *testing.T) {
	lines := []string{
		"  # a = 1",
		"  b = 2",
		"",
	}
	m := InitialModel("app.py", append([]string(nil), lines...), config.DefaultConfig())
	m.selecting = true
	m.startRow, m.startCol = 0, 0
	m.CursorRow, m.CursorCol = 1, 7

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	m = updated.(Model)
	want := []string{
		"  # # a = 1",
		"  # b = 2",
		"",
	}
	if !reflect.DeepEqual(m.Lines, want) {
		t.Fatalf("mixed comment = %#v, want %#v", m.Lines, want)
	}

	// Toggle back restores original
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	m = updated.(Model)
	if !reflect.DeepEqual(m.Lines, lines) {
		t.Fatalf("mixed uncomment = %#v, want %#v", m.Lines, lines)
	}

	// Uncommenting lines with no space after marker
	m2 := InitialModel("app.py", []string{"#foo", "  #bar"}, config.DefaultConfig())
	m2.selecting = true
	m2.startRow, m2.startCol = 0, 0
	m2.CursorRow, m2.CursorCol = 1, 6
	u, _ := m2.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	m2 = u.(Model)
	if !reflect.DeepEqual(m2.Lines, []string{"foo", "  bar"}) {
		t.Fatalf("no-space uncomment = %#v, want %#v", m2.Lines, []string{"foo", "  bar"})
	}
}

func TestToggleCommentIncludesCursorCharAtColZero(t *testing.T) {
	// With inclusive block-cursor selection, ending at (2, 0) puts the cursor
	// on 'c' (or '}' in a class block), so line 2 is part of the selection.
	m := InitialModel("main.go", []string{"a := 1", "b := 2", "}"}, config.DefaultConfig())
	m.selecting = true
	m.startRow, m.startCol = 0, 0
	m.CursorRow, m.CursorCol = 2, 0 // cursor sits on "}"

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	m = updated.(Model)
	want := []string{"// a := 1", "// b := 2", "// }"}
	if !reflect.DeepEqual(m.Lines, want) {
		t.Fatalf("inclusive col 0 = %#v, want %#v", m.Lines, want)
	}

	// Trailing empty line at col 0 remains untouched.
	m2 := InitialModel("main.go", []string{"a := 1", "b := 2", ""}, config.DefaultConfig())
	m2.selecting = true
	m2.startRow, m2.startCol = 0, 0
	m2.CursorRow, m2.CursorCol = 2, 0
	updated, _ = m2.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	m2 = updated.(Model)
	want2 := []string{"// a := 1", "// b := 2", ""}
	if !reflect.DeepEqual(m2.Lines, want2) {
		t.Fatalf("empty trailing line = %#v, want %#v", m2.Lines, want2)
	}
}

func TestToggleCommentBlockLanguagesAndUTF8(t *testing.T) {
	origHTML := []string{
		"  <div>Olá café</div>",
		"    <p>Mundo</p>",
	}
	m := InitialModel("index.html", append([]string(nil), origHTML...), config.DefaultConfig())
	m.selecting = true
	m.startRow, m.startCol = 0, 0
	m.CursorRow, m.CursorCol = 1, 16

	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	m = u.(Model)
	wantHTML := []string{
		"  <!-- <div>Olá café</div> -->",
		"  <!--   <p>Mundo</p> -->",
	}
	if !reflect.DeepEqual(m.Lines, wantHTML) {
		t.Fatalf("HTML comment = %#v, want %#v", m.Lines, wantHTML)
	}

	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	m = u.(Model)
	if !reflect.DeepEqual(m.Lines, origHTML) {
		t.Fatalf("HTML uncomment = %#v, want %#v", m.Lines, origHTML)
	}

	// Single undo restores commented HTML, second restores original
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	m = u.(Model)
	if !reflect.DeepEqual(m.Lines, wantHTML) {
		t.Fatalf("HTML undo 1 = %#v, want %#v", m.Lines, wantHTML)
	}
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	m = u.(Model)
	if !reflect.DeepEqual(m.Lines, origHTML) {
		t.Fatalf("HTML undo 2 = %#v, want %#v", m.Lines, origHTML)
	}

	// CSS block comment
	origCSS := []string{"  color: red;", "  margin: 0;"}
	mc := InitialModel("app.css", append([]string(nil), origCSS...), config.DefaultConfig())
	mc.selecting = true
	mc.startRow, mc.startCol = 0, 0
	mc.CursorRow, mc.CursorCol = 1, 12
	u, _ = mc.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	mc = u.(Model)
	wantCSS := []string{"  /* color: red; */", "  /* margin: 0; */"}
	if !reflect.DeepEqual(mc.Lines, wantCSS) {
		t.Fatalf("CSS comment = %#v, want %#v", mc.Lines, wantCSS)
	}
	u, _ = mc.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	mc = u.(Model)
	if !reflect.DeepEqual(mc.Lines, origCSS) {
		t.Fatalf("CSS uncomment = %#v, want %#v", mc.Lines, origCSS)
	}
}

func TestToggleCommentSingleBlankLineAndUnsupportedFile(t *testing.T) {
	// Single blank line in Go
	m := InitialModel("main.go", []string{"    "}, config.DefaultConfig())
	m.CursorRow, m.CursorCol = 0, 4
	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	m = u.(Model)
	if m.Lines[0] != "    // " || m.CursorCol != 7 {
		t.Fatalf("blank Go line = (%q, col=%d), want (%q, col=7)", m.Lines[0], m.CursorCol, "    // ")
	}
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	m = u.(Model)
	if m.Lines[0] != "    " {
		t.Fatalf("blank Go line after undo = %q, want %q", m.Lines[0], "    ")
	}

	// Single blank line in HTML puts cursor inside <!-- | -->
	mh := InitialModel("index.html", []string{""}, config.DefaultConfig())
	u, _ = mh.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	mh = u.(Model)
	if mh.Lines[0] != "<!--  -->" || mh.CursorCol != 5 {
		t.Fatalf("blank HTML line = (%q, col=%d), want (%q, col=5)", mh.Lines[0], mh.CursorCol, "<!--  -->")
	}

	// Multiple all-blank lines: no-op
	mb := InitialModel("main.go", []string{"", "  "}, config.DefaultConfig())
	mb.selecting = true
	mb.startRow, mb.startCol = 0, 0
	mb.CursorRow, mb.CursorCol = 1, 2
	u, _ = mb.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	mb = u.(Model)
	if mb.Modified {
		t.Fatalf("expected all-blank multi-line selection to be a no-op, got %#v", mb.Lines)
	}

	// Unsupported strict JSON
	mj := InitialModel("data.json", []string{`{"a": 1}`}, config.DefaultConfig())
	u, _ = mj.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	mj = u.(Model)
	if mj.Lines[0] != `{"a": 1}` || mj.statusMsg != "No comment syntax for this file type" {
		t.Fatalf("JSON toggle = (%q, %q), want unchanged with status message", mj.Lines[0], mj.statusMsg)
	}
}

func TestToggleCommentMultiCursorAndHelpMenu(t *testing.T) {
	orig := []string{"local a = 1", "local b = 2", "local c = 3"}
	m := InitialModel("init.lua", append([]string(nil), orig...), config.DefaultConfig())
	m.CursorRow, m.CursorCol = 0, 0
	m.extraCursors = []CursorSelection{{Row: 2, Col: 0}}

	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlUnderscore})
	m = u.(Model)
	want := []string{"-- local a = 1", "local b = 2", "-- local c = 3"}
	if !reflect.DeepEqual(m.Lines, want) {
		t.Fatalf("multi-cursor comment = %#v, want %#v", m.Lines, want)
	}

	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	m = u.(Model)
	if !reflect.DeepEqual(m.Lines, orig) {
		t.Fatalf("multi-cursor undo = %#v, want %#v", m.Lines, orig)
	}

	// Help menu displays Toggle comment shortcut for both Ctrl and Alt leader
	m.Width = 110
	m.Height = 36
	m.showHelp = true
	plain := stripANSI(m.View())
	if !strings.Contains(plain, "Ctrl+/ / Alt+/") || !strings.Contains(plain, "Toggle comment") {
		t.Fatalf("expected help menu to contain Toggle comment shortcut, got:\n%s", plain)
	}

	cfgAlt := config.DefaultConfig()
	cfgAlt.LeaderKey = "alt"
	ma := InitialModel("main.go", []string{"x := 1"}, cfgAlt)
	ma.Width = 110
	ma.Height = 36
	ma.showHelp = true
	altPlain := stripANSI(ma.View())
	if !strings.Contains(altPlain, "Alt+/ / Ctrl+/") {
		t.Fatalf("expected alt-leader help menu to contain Alt+/ / Ctrl+/, got:\n%s", altPlain)
	}
}
