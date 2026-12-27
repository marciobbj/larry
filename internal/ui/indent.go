package ui

import (
	"path/filepath"
	"strings"
	"unicode"
)

// leadingWhitespace returns the leading spaces/tabs of s.
func leadingWhitespace(s string) string {
	end := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			end = i + 1
		} else {
			break
		}
	}
	return s[:end]
}

// leadingWhitespaceEnd returns the rune index of the first non-whitespace
// character (' ' or '\t') in runes, or len(runes) if the line is all whitespace.
func leadingWhitespaceEnd(runes []rune) int {
	i := 0
	for i < len(runes) && (runes[i] == ' ' || runes[i] == '\t') {
		i++
	}
	return i
}

// effectiveTabWidth returns a positive tab width (defaulting to 4).
func effectiveTabWidth(tabWidth int) int {
	if tabWidth < 1 {
		return 4
	}
	return tabWidth
}

// detectIndentUnit determines whether the buffer uses tabs or spaces for one
// indentation level at row.
func detectIndentUnit(lines []string, row int, fileName string, tabWidth int) string {
	tw := effectiveTabWidth(tabWidth)
	spaceIndent := strings.Repeat(" ", tw)

	// 1. Follow the current line's leading whitespace style if present.
	if row >= 0 && row < len(lines) {
		ws := leadingWhitespace(lines[row])
		if strings.HasPrefix(ws, "\t") {
			return "\t"
		}
		if strings.HasPrefix(ws, " ") {
			return spaceIndent
		}
	}

	// 2. Scan nearby lines in the buffer to infer tabs vs spaces.
	tabLines := 0
	spaceLines := 0
	start := row - 40
	if start < 0 {
		start = 0
	}
	end := row + 40
	if end > len(lines) {
		end = len(lines)
	}
	for i := start; i < end; i++ {
		if len(lines[i]) == 0 {
			continue
		}
		switch lines[i][0] {
		case '\t':
			tabLines++
		case ' ':
			spaceLines++
		}
	}
	if tabLines > spaceLines {
		return "\t"
	}
	if spaceLines > tabLines {
		return spaceIndent
	}

	// 3. Language default for well-known tab-indented files when buffer has no indent yet.
	base := strings.ToLower(filepath.Base(fileName))
	ext := strings.ToLower(filepath.Ext(fileName))
	if ext == ".go" || ext == ".mk" || base == "makefile" || base == "gnumakefile" {
		return "\t"
	}
	return spaceIndent
}

// dedentOneLevel removes one indentation level from a whitespace-only prefix.
func dedentOneLevel(ws string, tabWidth int) string {
	if ws == "" {
		return ""
	}
	if strings.HasSuffix(ws, "\t") {
		return ws[:len(ws)-1]
	}
	tw := effectiveTabWidth(tabWidth)
	trailingSpaces := 0
	for i := len(ws) - 1; i >= 0 && ws[i] == ' '; i-- {
		trailingSpaces++
	}
	if trailingSpaces == 0 {
		return ws
	}
	rem := trailingSpaces % tw
	if rem == 0 {
		rem = tw
	}
	if rem > trailingSpaces {
		rem = trailingSpaces
	}
	return ws[:len(ws)-rem]
}

// isColonBlockLanguage reports whether a line ending with ':' opens an indented
// block in the language identified by fileName / shebang.
func isColonBlockLanguage(fileName string, lines []string) bool {
	base := strings.ToLower(filepath.Base(fileName))
	ext := strings.ToLower(filepath.Ext(fileName))

	switch ext {
	case ".py", ".pyi", ".pyw", ".pyx", ".pxd",
		".yml", ".yaml",
		".nim", ".nims",
		".coffee",
		".mk":
		return true
	}
	switch base {
	case "makefile", "gnumakefile":
		return true
	}

	if len(lines) > 0 && strings.HasPrefix(lines[0], "#!") {
		shebang := strings.ToLower(lines[0])
		if strings.Contains(shebang, "python") {
			return true
		}
	}
	return false
}

// isPythonBlockHeader checks whether trimmed code ending with ':' starts with a
// Python compound-statement header so untitled buffers also auto-indent Python.
func isPythonBlockHeader(trimmed string) bool {
	if !strings.HasSuffix(trimmed, ":") {
		return false
	}
	prefixes := []string{
		"def ", "async def ", "class ",
		"if ", "elif ", "else:",
		"for ", "async for ", "while ",
		"try:", "except:", "except ", "finally:",
		"with ", "async with ",
		"match ", "case ",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(trimmed, p) {
			return true
		}
	}
	return false
}

// isSwitchCaseLine checks for `case ...:` or `default:` lines in C-like/Go/JS/etc.
func isSwitchCaseLine(trimmed string) bool {
	if !strings.HasSuffix(trimmed, ":") {
		return false
	}
	return trimmed == "default:" || strings.HasPrefix(trimmed, "case ")
}

// stripTrailingInlineComment removes an unquoted trailing line comment (//, #, --)
// from a line prefix so block openers like `def f(): # note` or `if ok { // note`
// are still recognized.
func stripTrailingInlineComment(s string, fileName string, lines []string) string {
	syntax, ok := commentSyntaxForFile(fileName, lines)
	marker := ""
	if ok {
		marker = syntax.line
	}
	if marker == "" {
		// In untitled buffers, allow both // and # as common inline comments.
		if fileName == "" {
			s = stripMarkerOutsideStrings(s, "//")
			s = stripMarkerOutsideStrings(s, "#")
			return s
		}
		return s
	}
	return stripMarkerOutsideStrings(s, marker)
}

func stripMarkerOutsideStrings(s, marker string) string {
	if marker == "" || len(s) < len(marker) {
		return s
	}
	var quote byte
	escaped := false
	for i := 0; i <= len(s)-len(marker); i++ {
		ch := s[i]
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' && quote != '`' {
				escaped = true
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' || ch == '`' {
			quote = ch
			continue
		}
		if s[i:i+len(marker)] == marker {
			// Avoid misidentifying URLs like http:// or shebangs/anchor-only # in odd cases:
			// inside strings is already skipped; for `#` in untitled/other files require
			// start-of-line or preceding whitespace.
			if marker == "#" && i > 0 && s[i-1] != ' ' && s[i-1] != '\t' {
				continue
			}
			return s[:i]
		}
	}
	return s
}

func lastWord(s string) string {
	i := len(s)
	for i > 0 {
		r := rune(s[i-1])
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			i--
		} else {
			break
		}
	}
	return s[i:]
}

func firstWord(s string) string {
	i := 0
	for i < len(s) {
		r := rune(s[i])
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			i++
		} else {
			break
		}
	}
	return s[:i]
}

var htmlVoidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true,
	"embed": true, "hr": true, "img": true, "input": true,
	"link": true, "meta": true, "param": true, "source": true,
	"track": true, "wbr": true,
}

// extractTrailingOpenTag returns the lowercase tag name if trimmed ends with an
// unclosed HTML/XML/JSX opening tag like `<div class="x">`.
func extractTrailingOpenTag(trimmed string) (string, bool) {
	if !strings.HasSuffix(trimmed, ">") ||
		strings.HasSuffix(trimmed, "/>") ||
		strings.HasSuffix(trimmed, "-->") ||
		strings.HasSuffix(trimmed, "?>") {
		return "", false
	}
	lt := strings.LastIndexByte(trimmed, '<')
	if lt < 0 || lt+1 >= len(trimmed)-1 {
		return "", false
	}
	next := trimmed[lt+1]
	if next == '/' || next == '!' || next == '?' {
		return "", false
	}
	// Extract tag name (letters, digits, '-', '_', '.', ':')
	j := lt + 1
	for j < len(trimmed)-1 {
		c := trimmed[j]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == ':' {
			j++
		} else {
			break
		}
	}
	if j == lt+1 {
		return "", false
	}
	// Tag name must be followed by '>' or whitespace.
	if trimmed[j] != '>' && trimmed[j] != ' ' && trimmed[j] != '\t' {
		return "", false
	}
	tag := strings.ToLower(trimmed[lt+1 : j])
	if htmlVoidElements[tag] {
		return "", false
	}
	return tag, true
}

func isMarkupLanguage(fileName string) bool {
	ext := strings.ToLower(filepath.Ext(fileName))
	switch ext {
	case ".html", ".htm", ".xml", ".svg", ".xhtml", ".jsx", ".tsx", ".vue", ".svelte", ".astro":
		return true
	}
	return false
}

// shouldIncreaseIndent reports whether pressing Enter at the end of prefix
// should indent the new line one level deeper than prefix's own indentation.
func shouldIncreaseIndent(prefix, fileName string, lines []string) bool {
	code := strings.TrimSpace(stripTrailingInlineComment(prefix, fileName, lines))
	if code == "" {
		return false
	}

	// Universal bracket/brace/paren openers.
	last := code[len(code)-1]
	if last == '{' || last == '[' || last == '(' {
		return true
	}

	// Arrow expression openers (JS/TS/Rust/C#/Scala/Elixir/PHP).
	if strings.HasSuffix(code, "=>") {
		return true
	}

	// Colon block openers (Python, YAML, Nim, Makefile, switch/case, or Python header in untitled buffer).
	if last == ':' {
		if isColonBlockLanguage(fileName, lines) || isPythonBlockHeader(code) || isSwitchCaseLine(code) {
			return true
		}
	}

	// Language-specific keyword block openers.
	ext := strings.ToLower(filepath.Ext(fileName))
	lw := lastWord(code)
	fw := firstWord(code)
	switch ext {
	case ".sh", ".bash", ".zsh":
		switch lw {
		case "then", "do", "else", "elif":
			return true
		}
	case ".lua":
		switch lw {
		case "then", "do", "else", "repeat":
			return true
		}
		if (fw == "function" || strings.HasPrefix(code, "local function ")) && last == ')' {
			return true
		}
	case ".rb", ".ex", ".exs":
		switch lw {
		case "do", "else", "elsif", "rescue", "ensure":
			return true
		}
		if lw != "end" {
			switch fw {
			case "def", "class", "module", "if", "unless", "while", "until", "case", "begin":
				return true
			}
		}
	}

	// HTML/XML/JSX opening tag at EOL.
	if isMarkupLanguage(fileName) {
		if _, ok := extractTrailingOpenTag(code); ok {
			return true
		}
	}

	return false
}

// isMatchingPairSplit reports whether the cursor sits directly between a
// matching opening/closing pair such as {|}, [|], (|), or <div>|</div>.
func isMatchingPairSplit(prefix, suffix, fileName string) bool {
	p := strings.TrimRight(prefix, " \t")
	s := strings.TrimLeft(suffix, " \t")
	if p == "" || s == "" {
		return false
	}
	openCh := p[len(p)-1]
	closeCh := s[0]
	if (openCh == '{' && closeCh == '}') ||
		(openCh == '[' && closeCh == ']') ||
		(openCh == '(' && closeCh == ')') {
		return true
	}
	if isMarkupLanguage(fileName) && strings.HasPrefix(s, "</") {
		if tag, ok := extractTrailingOpenTag(p); ok {
			closingPrefix := "</" + tag
			if len(s) > len(closingPrefix) && strings.EqualFold(s[:len(closingPrefix)], closingPrefix) {
				next := s[len(closingPrefix)]
				if next == '>' || next == ' ' || next == '\t' {
					return true
				}
			}
		}
	}
	return false
}

// handleSmartEnter inserts a newline at every cursor (single or multi-cursor),
// applying IDE-style auto-indentation and matched-pair expansion when
// auto_indent is enabled.
func (m Model) handleSmartEnter() Model {
	if !m.Config.UseAutoIndent() {
		if m.hasMultiCursor() {
			return m.multiInsertText("\n")
		}
		return m.runMultiEdit(func(lines *[]string, sorted []indexedCursor) []RangeEdit {
			sr, sc, er, ec := sorted[0].c.selectionRange(*lines)
			oldText := extractRangeText(*lines, sr, sc, er, ec)
			newRow, newCol := applyRangeReplace(lines, sr, sc, er, ec, "\n")
			sorted[0].c = CursorSelection{Row: newRow, Col: newCol}
			return []RangeEdit{{
				StartRow: sr, StartCol: sc, EndRow: er, EndCol: ec,
				NewRow: newRow, NewCol: newCol,
				OldText: oldText, NewText: "\n",
			}}
		})
	}

	return m.runMultiEdit(func(lines *[]string, sorted []indexedCursor) []RangeEdit {
		edits := make([]RangeEdit, 0, len(sorted))
		for i := len(sorted) - 1; i >= 0; i-- {
			sr, sc, er, ec := sorted[i].c.selectionRange(*lines)

			startRunes := []rune((*lines)[sr])
			endRunes := []rune((*lines)[er])
			sc = clampInt(sc, 0, len(startRunes))
			ec = clampInt(ec, 0, len(endRunes))

			prefix := string(startRunes[:sc])
			suffix := string(endRunes[ec:])

			baseIndent := leadingWhitespace(prefix)
			indentUnit := detectIndentUnit(*lines, sr, m.FileName, m.Config.TabWidth)

			var insertText string
			var cursorRowOffset int
			var cursorCol int
			replaceEndCol := ec

			if isMatchingPairSplit(prefix, suffix, m.FileName) {
				// Trim any leading spaces between cursor and closing delimiter so
				// the closing delimiter aligns cleanly with baseIndent.
				trimmedSuffix := strings.TrimLeft(suffix, " \t")
				trimmedCount := len([]rune(suffix)) - len([]rune(trimmedSuffix))
				replaceEndCol = ec + trimmedCount

				innerIndent := baseIndent + indentUnit
				insertText = "\n" + innerIndent + "\n" + baseIndent
				cursorRowOffset = 1
				cursorCol = len([]rune(innerIndent))
			} else {
				nextIndent := baseIndent
				if shouldIncreaseIndent(prefix, m.FileName, *lines) {
					nextIndent = baseIndent + indentUnit
				}
				insertText = "\n" + nextIndent
				cursorRowOffset = 1
				cursorCol = len([]rune(nextIndent))
			}

			oldText := extractRangeText(*lines, sr, sc, er, replaceEndCol)
			newRow, newCol := applyRangeReplace(lines, sr, sc, er, replaceEndCol, insertText)
			edits = append(edits, RangeEdit{
				StartRow: sr, StartCol: sc, EndRow: er, EndCol: replaceEndCol,
				NewRow: newRow, NewCol: newCol,
				OldText: oldText, NewText: insertText,
			})

			sorted[i].c = CursorSelection{Row: sr + cursorRowOffset, Col: cursorCol}
			for j := i + 1; j < len(sorted); j++ {
				shiftCursorAfterEdit(&sorted[j].c, sr, sc, er, replaceEndCol, newRow, newCol)
			}
		}
		return edits
	})
}

// tryAutoDedentClosingChar dedents a whitespace-only line prefix by one level
// before inserting '}', ']', or ')' when auto_indent is enabled.
func (m Model) tryAutoDedentClosingChar(ch rune) (Model, bool) {
	if !m.Config.UseAutoIndent() || m.hasMultiCursor() || m.selecting {
		return m, false
	}
	if ch != '}' && ch != ']' && ch != ')' {
		return m, false
	}
	if m.CursorRow < 0 || m.CursorRow >= len(m.Lines) || m.CursorCol <= 0 {
		return m, false
	}
	lineRunes := []rune(m.Lines[m.CursorRow])
	col := clampInt(m.CursorCol, 0, len(lineRunes))
	if col == 0 {
		return m, false
	}
	prefix := string(lineRunes[:col])
	if strings.Trim(prefix, " \t") != "" {
		return m, false
	}

	dedented := dedentOneLevel(prefix, m.Config.TabWidth)
	if dedented == prefix {
		return m, false
	}

	row := m.CursorRow
	newText := dedented + string(ch)
	m = m.runMultiEdit(func(lines *[]string, sorted []indexedCursor) []RangeEdit {
		oldText := extractRangeText(*lines, row, 0, row, col)
		newRow, newCol := applyRangeReplace(lines, row, 0, row, col, newText)
		sorted[0].c = CursorSelection{Row: newRow, Col: newCol}
		return []RangeEdit{{
			StartRow: row, StartCol: 0, EndRow: row, EndCol: col,
			NewRow: newRow, NewCol: newCol,
			OldText: oldText, NewText: newText,
		}}
	})
	return m, true
}
