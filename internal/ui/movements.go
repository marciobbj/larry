package ui

const JumpLineCount = 5

func FindNextWordBoundary(lines []string, row, col int) (int, int) {
	if len(lines) == 0 {
		return 0, 0
	}

	// Ensure valid row
	if row >= len(lines) {
		row = len(lines) - 1
	}
	if row < 0 {
		row = 0
	}

	lineRunes := []rune(lines[row])
	lineLen := len(lineRunes)
	if lineLen == 0 {
		return row, 0
	}

	if col < 0 {
		col = 0
	}
	// If already at or past end of line, stay on the same line.
	if col >= lineLen {
		return row, lineLen
	}

	// Skip leading whitespace and punctuation (., (), ;, operators, etc.)
	for col < lineLen && !isWordRune(lineRunes[col]) {
		col++
	}

	// Advance to the end of the word (letters, digits, underscores)
	for col < lineLen && isWordRune(lineRunes[col]) {
		col++
	}

	return row, col
}

// SelectNextWordBoundary advances to the last character of the next word so
// inclusive block-cursor selection selects the word itself without trailing
// whitespace or punctuation.
func SelectNextWordBoundary(lines []string, row, col int, alreadySelecting bool) (int, int) {
	if len(lines) == 0 {
		return 0, 0
	}
	row = clampInt(row, 0, len(lines)-1)
	lineLen := lineRuneLen(lines, row)
	if lineLen == 0 {
		return row, 0
	}
	start := col
	if alreadySelecting && start < lineLen {
		start++
	}
	newRow, end := FindNextWordBoundary(lines, row, start)
	if end > 0 {
		end--
	}
	return newRow, end
}

func FindPrevWordBoundary(lines []string, row, col int) (int, int) {
	if len(lines) == 0 {
		return 0, 0
	}

	// Ensure valid row
	if row >= len(lines) {
		row = len(lines) - 1
	}
	if row < 0 {
		row = 0
	}

	lineRunes := []rune(lines[row])
	lineLen := len(lineRunes)
	if lineLen == 0 {
		return row, 0
	}

	// If at or before the start of line, stay on the first character.
	if col <= 0 {
		return row, 0
	}
	if col > lineLen {
		col = lineLen
	}

	// Skip whitespace and punctuation backwards
	for col > 0 && !isWordRune(lineRunes[col-1]) {
		col--
	}

	// Move to the start of the word
	for col > 0 && isWordRune(lineRunes[col-1]) {
		col--
	}

	return row, col
}

func MoveToLineStart(row, col int) (int, int) {
	return row, 0
}

func MoveToLineEnd(lines []string, row int) (int, int) {
	if row < 0 || row >= len(lines) {
		return row, 0
	}
	return row, len([]rune(lines[row]))
}

func MoveToFileStart() (int, int) {
	return 0, 0
}

func MoveToFileEnd(lines []string) (int, int) {
	if len(lines) == 0 {
		return 0, 0
	}
	lastRow := len(lines) - 1
	return lastRow, len([]rune(lines[lastRow]))
}

func JumpLinesUp(lines []string, row, col int) (int, int) {
	newRow := row - JumpLineCount
	if newRow < 0 {
		newRow = 0
	}

	// Adjust column if new line is shorter
	if newRow < len(lines) {
		lineLen := len([]rune(lines[newRow]))
		if col > lineLen {
			col = lineLen
		}
	}

	return newRow, col
}

func JumpLinesDown(lines []string, row, col int) (int, int) {
	newRow := row + JumpLineCount
	maxRow := len(lines) - 1
	if maxRow < 0 {
		maxRow = 0
	}
	if newRow > maxRow {
		newRow = maxRow
	}

	// Adjust column if new line is shorter
	if newRow < len(lines) {
		lineLen := len([]rune(lines[newRow]))
		if col > lineLen {
			col = lineLen
		}
	}

	return newRow, col
}
