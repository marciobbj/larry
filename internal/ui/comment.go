package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/alecthomas/chroma/v2/lexers"
)

type commentSyntax struct {
	line       string
	blockStart string
	blockEnd   string
}

func (s commentSyntax) isBlockOnly() bool {
	return s.line == "" && s.blockStart != "" && s.blockEnd != ""
}

func (s commentSyntax) isValid() bool {
	return s.line != "" || (s.blockStart != "" && s.blockEnd != "")
}

var (
	commentSlash = commentSyntax{line: "//"}
	commentHash  = commentSyntax{line: "#"}
	commentDash  = commentSyntax{line: "--"}
	commentSemi  = commentSyntax{line: ";"}
	commentPct   = commentSyntax{line: "%"}
	commentBang  = commentSyntax{line: "!"}
	commentQuote = commentSyntax{line: `"`}
	commentApos  = commentSyntax{line: "'"}
	commentRem   = commentSyntax{line: "REM"}
	commentHTML  = commentSyntax{blockStart: "<!--", blockEnd: "-->"}
	commentCSS   = commentSyntax{blockStart: "/*", blockEnd: "*/"}
	commentML    = commentSyntax{blockStart: "(*", blockEnd: "*)"}
)

var commentByBasename = map[string]commentSyntax{
	"dockerfile":        commentHash,
	"containerfile":     commentHash,
	"makefile":          commentHash,
	"gnumakefile":       commentHash,
	"cmakelists.txt":    commentHash,
	"justfile":          commentHash,
	"vagrantfile":       commentHash,
	"gemfile":           commentHash,
	"rakefile":          commentHash,
	"procfile":          commentHash,
	"pkgbuild":          commentHash,
	"meson.build":       commentHash,
	"meson_options.txt": commentHash,
	"build":             commentHash,
	"build.bazel":       commentHash,
	"workspace":         commentHash,
	"workspace.bazel":   commentHash,
	".gitignore":        commentHash,
	".gitattributes":    commentHash,
	".gitmodules":       commentHash,
	".dockerignore":     commentHash,
	".editorconfig":     commentHash,
	".npmrc":            commentHash,
	".yarnrc":           commentHash,
	".env":              commentHash,
	".bashrc":           commentHash,
	".bash_profile":     commentHash,
	".zshrc":            commentHash,
	".zprofile":         commentHash,
	".profile":          commentHash,
	".tmux.conf":        commentHash,
	".inputrc":          commentHash,
	".flake8":           commentHash,
	".pylintrc":         commentHash,
	".coveragerc":       commentHash,
	"requirements.txt":  commentHash,
	"pipfile":           commentHash,
	"podfile":           commentHash,
	"fastfile":          commentHash,
	"appfile":           commentHash,
	"brewfile":          commentHash,
	"crontab":           commentHash,

	"jenkinsfile":   commentSlash,
	"go.mod":        commentSlash,
	"go.sum":        commentSlash,
	"tsconfig.json": commentSlash,
	"jsconfig.json": commentSlash,

	".vimrc":  commentQuote,
	".gvimrc": commentQuote,
	"_vimrc":  commentQuote,
}

var commentByExt = map[string]commentSyntax{
	// C-family & // languages
	".go":     commentSlash,
	".js":     commentSlash,
	".mjs":    commentSlash,
	".cjs":    commentSlash,
	".jsx":    commentSlash,
	".ts":     commentSlash,
	".mts":    commentSlash,
	".cts":    commentSlash,
	".tsx":    commentSlash,
	".dart":   commentSlash,
	".rs":     commentSlash,
	".c":      commentSlash,
	".h":      commentSlash,
	".cc":     commentSlash,
	".cpp":    commentSlash,
	".cxx":    commentSlash,
	".hpp":    commentSlash,
	".hh":     commentSlash,
	".hxx":    commentSlash,
	".mm":     commentSlash,
	".java":   commentSlash,
	".kt":     commentSlash,
	".kts":    commentSlash,
	".swift":  commentSlash,
	".cs":     commentSlash,
	".fs":     commentSlash,
	".fsx":    commentSlash,
	".scala":  commentSlash,
	".sc":     commentSlash,
	".groovy": commentSlash,
	".gradle": commentSlash,
	".php":    commentSlash,
	".zig":    commentSlash,
	".v":      commentSlash,
	".odin":   commentSlash,
	".gleam":  commentSlash,
	".sol":    commentSlash,
	".proto":  commentSlash,
	".prisma": commentSlash,
	".scss":   commentSlash,
	".sass":   commentSlash,
	".less":   commentSlash,
	".styl":   commentSlash,
	".jsonc":  commentSlash,
	".json5":  commentSlash,
	".d":      commentSlash,
	".hx":     commentSlash,
	".glsl":   commentSlash,
	".vert":   commentSlash,
	".frag":   commentSlash,
	".wgsl":   commentSlash,
	".hlsl":   commentSlash,
	".typ":    commentSlash,

	// Hash (#) languages
	".py":         commentHash,
	".pyi":        commentHash,
	".pyw":        commentHash,
	".rb":         commentHash,
	".sh":         commentHash,
	".bash":       commentHash,
	".zsh":        commentHash,
	".ksh":        commentHash,
	".fish":       commentHash,
	".pl":         commentHash,
	".pm":         commentHash,
	".r":          commentHash,
	".jl":         commentHash,
	".ex":         commentHash,
	".exs":        commentHash,
	".cr":         commentHash,
	".nim":        commentHash,
	".ps1":        commentHash,
	".psm1":       commentHash,
	".psd1":       commentHash,
	".tf":         commentHash,
	".tfvars":     commentHash,
	".hcl":        commentHash,
	".nix":        commentHash,
	".gql":        commentHash,
	".graphql":    commentHash,
	".coffee":     commentHash,
	".awk":        commentHash,
	".sed":        commentHash,
	".cmake":      commentHash,
	".mk":         commentHash,
	".mak":        commentHash,
	".dockerfile": commentHash,
	".yaml":       commentHash,
	".yml":        commentHash,
	".toml":       commentHash,
	".ini":        commentHash,
	".cfg":        commentHash,
	".conf":       commentHash,
	".env":        commentHash,
	".properties": commentHash,
	".mojo":       commentHash,
	".pyx":        commentHash,
	".pxd":        commentHash,
	".star":       commentHash,
	".bzl":        commentHash,
	".bazel":      commentHash,
	".meson":      commentHash,
	".ninja":      commentHash,
	".tcl":        commentHash,
	".gd":         commentHash,
	".nu":         commentHash,

	// Double-dash (--) languages
	".sql":         commentDash,
	".psql":        commentDash,
	".plsql":       commentDash,
	".lua":         commentDash,
	".hs":          commentDash,
	".elm":         commentDash,
	".ada":         commentDash,
	".adb":         commentDash,
	".ads":         commentDash,
	".vhd":         commentDash,
	".vhdl":        commentDash,
	".applescript": commentDash,
	".cabal":       commentDash,

	// Semicolon (;) languages
	".lisp": commentSemi,
	".lsp":  commentSemi,
	".cl":   commentSemi,
	".el":   commentSemi,
	".scm":  commentSemi,
	".ss":   commentSemi,
	".rkt":  commentSemi,
	".clj":  commentSemi,
	".cljs": commentSemi,
	".cljc": commentSemi,
	".edn":  commentSemi,
	".asm":  commentSemi,
	".s":    commentSemi,
	".nasm": commentSemi,

	// Percent (%) languages
	".tex":    commentPct,
	".sty":    commentPct,
	".cls":    commentPct,
	".bib":    commentPct,
	".erl":    commentPct,
	".hrl":    commentPct,
	".matlab": commentPct,
	".pro":    commentPct,

	// Other single-line markers
	".bat":   commentRem,
	".cmd":   commentRem,
	".vim":   commentQuote,
	".vimrc": commentQuote,
	".vb":    commentApos,
	".vbs":   commentApos,
	".f":     commentBang,
	".f90":   commentBang,
	".f95":   commentBang,
	".f03":   commentBang,
	".f08":   commentBang,

	// Block-only languages
	".html":     commentHTML,
	".htm":      commentHTML,
	".xhtml":    commentHTML,
	".xml":      commentHTML,
	".svg":      commentHTML,
	".vue":      commentHTML,
	".svelte":   commentHTML,
	".astro":    commentHTML,
	".md":       commentHTML,
	".markdown": commentHTML,
	".mdown":    commentHTML,
	".mkd":      commentHTML,
	".mdx":      commentHTML,
	".css":      commentCSS,
	".ml":       commentML,
	".mli":      commentML,
	".sml":      commentML,
	".pas":      commentML,
}

// commentSyntaxForFile resolves the appropriate comment markers for a buffer
// based on basename, extension, Chroma lexer fallback, or first-line shebang.
func commentSyntaxForFile(filename string, lines []string) (commentSyntax, bool) {
	if filename != "" {
		base := strings.ToLower(filepath.Base(filename))
		if syn, ok := commentByBasename[base]; ok {
			return syn, true
		}
		if strings.HasPrefix(base, "dockerfile.") ||
			strings.HasPrefix(base, "containerfile.") ||
			strings.HasPrefix(base, "makefile.") ||
			strings.HasPrefix(base, ".env.") {
			return commentHash, true
		}

		ext := strings.ToLower(filepath.Ext(base))
		if ext == ".json" || ext == ".txt" {
			return commentSyntax{}, false
		}
		if syn, ok := commentByExt[ext]; ok {
			return syn, true
		}
		if xmlExtensions[ext] {
			return commentHTML, true
		}

		if lexer := lexers.Match(filename); lexer != nil && lexer != lexers.Fallback {
			if cfg := lexer.Config(); cfg != nil {
				if syn, ok := commentSyntaxForLexerName(cfg.Name); ok {
					return syn, true
				}
			}
		}
	}

	if len(lines) > 0 && strings.HasPrefix(lines[0], "#!") {
		return commentSyntaxForShebang(lines[0]), true
	}

	return commentSyntax{}, false
}

func commentSyntaxForLexerName(name string) (commentSyntax, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	switch {
	case n == "plaintext", n == "text only", n == "text":
		return commentSyntax{}, false
	case n == "larry-markdown", strings.Contains(n, "html"), strings.Contains(n, "xml"),
		strings.Contains(n, "markdown"), n == "svelte", n == "vue", n == "astro":
		return commentHTML, true
	case n == "css":
		return commentCSS, true
	case n == "ocaml", n == "standard ml", n == "pascal", n == "delphi":
		return commentML, true
	case strings.Contains(n, "python"), strings.Contains(n, "ruby"), strings.Contains(n, "bash"),
		strings.Contains(n, "shell"), strings.Contains(n, "perl"), strings.Contains(n, "elixir"),
		strings.Contains(n, "yaml"), strings.Contains(n, "toml"), strings.Contains(n, "cmake"),
		strings.Contains(n, "docker"), strings.Contains(n, "makefile"), strings.Contains(n, "terraform"),
		n == "hcl", n == "nix", n == "nixos", strings.Contains(n, "graphql"),
		strings.Contains(n, "julia"), strings.Contains(n, "crystal"), n == "nim", n == "nimrod",
		strings.Contains(n, "powershell"), n == "fish", n == "tcl",
		strings.Contains(n, "awk"), n == "ini", strings.Contains(n, "properties"),
		strings.Contains(n, "meson"), strings.Contains(n, "coffee"), n == "r", n == "s":
		return commentHash, true
	case strings.Contains(n, "sql"), strings.Contains(n, "lua"), strings.Contains(n, "haskell"),
		n == "elm", n == "ada", strings.Contains(n, "vhdl"):
		return commentDash, true
	case strings.Contains(n, "lisp"), strings.Contains(n, "scheme"), strings.Contains(n, "clojure"),
		strings.Contains(n, "racket"), strings.Contains(n, "nasm"), strings.Contains(n, "assembly"):
		return commentSemi, true
	case strings.Contains(n, "erlang"), n == "tex", n == "latex", n == "bibtex", n == "context",
		strings.Contains(n, "matlab"), strings.Contains(n, "octave"), strings.Contains(n, "prolog"):
		return commentPct, true
	case strings.Contains(n, "fortran"):
		return commentBang, true
	case strings.Contains(n, "vim"):
		return commentQuote, true
	case strings.Contains(n, "batch"):
		return commentRem, true
	case strings.Contains(n, "vb.net"), strings.Contains(n, "vbscript"), strings.Contains(n, "visual basic"):
		return commentApos, true
	case n == "go", n == "rust", n == "c", n == "c++", n == "c#", n == "f#", n == "java",
		n == "kotlin", n == "swift", n == "dart", n == "scala", n == "groovy", n == "php",
		n == "zig", n == "javascript", n == "typescript", n == "jsx", n == "tsx", n == "scss",
		n == "sass", n == "less", n == "solidity", n == "protobuf", n == "prisma", n == "odin",
		n == "gleam", n == "glsl", n == "hlsl", n == "wgsl", n == "d", n == "haxe",
		strings.Contains(n, "objective-c"), strings.Contains(n, "json5"), strings.Contains(n, "jsonc"):
		return commentSlash, true
	}
	return commentSyntax{}, false
}

func commentSyntaxForShebang(firstLine string) commentSyntax {
	body := strings.TrimSpace(strings.TrimPrefix(firstLine, "#!"))
	fields := strings.Fields(body)
	if len(fields) == 0 {
		return commentHash
	}
	interp := strings.ToLower(filepath.Base(fields[0]))
	if interp == "env" {
		for _, f := range fields[1:] {
			if strings.HasPrefix(f, "-") || strings.Contains(f, "=") {
				continue
			}
			interp = strings.ToLower(filepath.Base(f))
			break
		}
	}
	switch {
	case interp == "node", interp == "nodejs", interp == "deno", interp == "bun",
		interp == "ts-node", interp == "php", interp == "tcc":
		return commentSlash
	case strings.HasPrefix(interp, "lua"), interp == "runhaskell", interp == "runghc":
		return commentDash
	case interp == "escript":
		return commentPct
	case interp == "sbcl", interp == "guile", interp == "racket", interp == "clisp":
		return commentSemi
	default:
		return commentHash
	}
}

func leadingIndentLen(line string) int {
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	return n
}

func lineIsCommented(line string, syn commentSyntax) bool {
	if syn.isBlockOnly() {
		trimmed := strings.TrimSpace(line)
		return len(trimmed) >= len(syn.blockStart)+len(syn.blockEnd) &&
			strings.HasPrefix(trimmed, syn.blockStart) &&
			strings.HasSuffix(trimmed, syn.blockEnd)
	}
	trimmed := strings.TrimLeft(line, " \t")
	return strings.HasPrefix(trimmed, syn.line)
}

func adjustColForSingleLineEdit(col, editStart, oldLen, newLen int, includeBoundary bool) int {
	if col < editStart || (!includeBoundary && col == editStart) {
		return col
	}
	if col < editStart+oldLen {
		return editStart
	}
	return col + (newLen - oldLen)
}

func shiftCursorsForLineEdit(cursors []CursorSelection, row, editStart, oldLen, newLen int, includeBoundary bool) {
	for i := range cursors {
		c := &cursors[i]
		if c.Row == row {
			c.Col = adjustColForSingleLineEdit(c.Col, editStart, oldLen, newLen, includeBoundary)
		}
		if c.Selecting && c.StartRow == row {
			c.StartCol = adjustColForSingleLineEdit(c.StartCol, editStart, oldLen, newLen, includeBoundary)
		}
	}
}

// targetCommentRows returns the unique sorted row indices covered by all active
// cursors/selections, excluding a trailing line when a multi-line selection ends
// right at column 0 (matching VS Code's toggle line comment behavior).
func (m Model) targetCommentRows() []int {
	if len(m.Lines) == 0 {
		return nil
	}
	rowSet := make(map[int]struct{})
	maxRow := len(m.Lines) - 1
	for _, c := range m.allCursors() {
		if !c.Selecting {
			rowSet[clampInt(c.Row, 0, maxRow)] = struct{}{}
			continue
		}
		sr, _, er, ec := c.selectionRange(m.Lines)
		sr = clampInt(sr, 0, maxRow)
		er = clampInt(er, 0, maxRow)
		if er > sr && ec == 0 {
			er--
		}
		for r := sr; r <= er; r++ {
			rowSet[r] = struct{}{}
		}
	}
	rows := make([]int, 0, len(rowSet))
	for r := range rowSet {
		rows = append(rows, r)
	}
	sort.Ints(rows)
	return rows
}

// toggleLineComment comments or uncomments the selected line(s) (or current line
// / all multi-cursor lines) using the comment syntax detected for the active file,
// recording a single atomic OpMultiEdit for instant undo/redo.
func (m Model) toggleLineComment() Model {
	if len(m.Lines) == 0 {
		return m
	}

	syn, ok := commentSyntaxForFile(m.FileName, m.Lines)
	if !ok || !syn.isValid() {
		m.statusMsg = "No comment syntax for this file type"
		return m
	}

	rows := m.targetCommentRows()
	if len(rows) == 0 {
		return m
	}

	var nonBlank []int
	minIndent := -1
	allCommented := true
	for _, r := range rows {
		line := m.Lines[r]
		if strings.TrimSpace(line) == "" {
			continue
		}
		nonBlank = append(nonBlank, r)
		ind := leadingIndentLen(line)
		if minIndent < 0 || ind < minIndent {
			minIndent = ind
		}
		if !lineIsCommented(line, syn) {
			allCommented = false
		}
	}

	// All targeted lines are blank: comment only when toggling a single blank line.
	if len(nonBlank) == 0 {
		if len(rows) != 1 || m.hasMultiCursor() {
			return m
		}
		r := rows[0]
		beforeCursors := cloneCursors(m.allCursors())
		col := len([]rune(m.Lines[r]))
		var insert string
		var cursorOffset int
		if syn.isBlockOnly() {
			insert = syn.blockStart + "  " + syn.blockEnd
			cursorOffset = len(syn.blockStart) + 1
		} else {
			insert = syn.line + " "
			cursorOffset = len(insert)
		}
		newRow, newCol := applyRangeReplace(&m.Lines, r, col, r, col, insert)
		edit := RangeEdit{
			StartRow: r, StartCol: col, EndRow: r, EndCol: col,
			NewRow: newRow, NewCol: newCol,
			OldText: "", NewText: insert,
		}
		m.setAllCursors([]CursorSelection{{Row: r, Col: col + cursorOffset}})
		m.markModified()
		m.pushUndo(EditOp{
			Type:          OpMultiEdit,
			RangeEdits:    []RangeEdit{edit},
			BeforeCursors: beforeCursors,
			AfterCursors:  cloneCursors(m.allCursors()),
		})
		m.statusMsg = "Commented 1 line"
		return m
	}

	beforeCursors := cloneCursors(m.allCursors())
	cursors := cloneCursors(beforeCursors)
	var edits []RangeEdit
	changedLines := 0

	applyEdit := func(row, startCol, endCol int, newText string, includeBoundary bool) {
		oldText := extractRangeText(m.Lines, row, startCol, row, endCol)
		newRow, newCol := applyRangeReplace(&m.Lines, row, startCol, row, endCol, newText)
		edits = append(edits, RangeEdit{
			StartRow: row, StartCol: startCol, EndRow: row, EndCol: endCol,
			NewRow: newRow, NewCol: newCol,
			OldText: oldText, NewText: newText,
		})
		oldLen := endCol - startCol
		newLen := len([]rune(newText))
		shiftCursorsForLineEdit(cursors, row, startCol, oldLen, newLen, includeBoundary)
	}

	for _, r := range nonBlank {
		line := m.Lines[r]
		if !syn.isBlockOnly() {
			if allCommented {
				ind := leadingIndentLen(line)
				removeLen := len(syn.line)
				if ind+removeLen < len(line) && line[ind+removeLen] == ' ' {
					removeLen++
				}
				applyEdit(r, ind, ind+removeLen, "", true)
			} else {
				insert := syn.line + " "
				applyEdit(r, minIndent, minIndent, insert, true)
			}
			changedLines++
			continue
		}

		// Block-only comment languages (HTML, XML, CSS, Markdown, OCaml, etc.).
		runes := []rune(line)
		ind := leadingIndentLen(line)
		end := len(runes)
		for end > ind && unicode.IsSpace(runes[end-1]) {
			end--
		}
		if allCommented {
			startLen := len(syn.blockStart)
			endLen := len(syn.blockEnd)
			removeStart := startLen
			if ind+removeStart < end-endLen && runes[ind+removeStart] == ' ' {
				removeStart++
			}
			removeEnd := endLen
			if end-removeEnd > ind+removeStart && runes[end-removeEnd-1] == ' ' {
				removeEnd++
			}
			// Emit suffix edit before prefix edit so columns stay valid for apply, undo, and redo.
			applyEdit(r, end-removeEnd, end, "", true)
			applyEdit(r, ind, ind+removeStart, "", true)
		} else {
			suffix := " " + syn.blockEnd
			prefix := syn.blockStart + " "
			applyEdit(r, end, end, suffix, false)
			applyEdit(r, minIndent, minIndent, prefix, true)
		}
		changedLines++
	}

	if len(edits) == 0 {
		return m
	}

	m.setAllCursors(cursors)
	m.markModified()
	m.pushUndo(EditOp{
		Type:          OpMultiEdit,
		RangeEdits:    edits,
		BeforeCursors: beforeCursors,
		AfterCursors:  cloneCursors(m.allCursors()),
	})

	action := "Commented"
	if allCommented {
		action = "Uncommented"
	}
	if changedLines == 1 {
		m.statusMsg = fmt.Sprintf("%s 1 line", action)
	} else {
		m.statusMsg = fmt.Sprintf("%s %d lines", action, changedLines)
	}
	return m
}
