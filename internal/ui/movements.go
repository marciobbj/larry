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
	if col < 0 {
		col = 0
	}
	// If already at or past end of line (including empty lines), wrap to next line.
	if col >= lineLen {
		if row < len(lines)-1 {
			return row + 1, 0
		}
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
		if row < len(lines)-1 {
			return row + 1, 0
		}
		return row, 0
	}
	start := col
	if alreadySelecting && start < lineLen {
		start++
	}
	newRow, end := FindNextWordBoundary(lines, row, start)
	if newRow != row {
		return newRow, end
	}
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

	// If at or before the start of line, wrap to the end of the previous line.
	if col <= 0 {
		if row > 0 {
			return row - 1, lineRuneLen(lines, row-1)
		}
		return row, 0
	}

	lineRunes := []rune(lines[row])
	lineLen := len(lineRunes)
	if lineLen == 0 {
		if row > 0 {
			return row - 1, lineRuneLen(lines, row-1)
		}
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

type wrappedChunk struct {
	start int // inclusive rune index
	end   int // exclusive rune index
}

func wrapLineChunks(line string, textWidth, tabWidth int) []wrappedChunk {
	if textWidth < 1 {
		textWidth = 1
	}
	if tabWidth < 1 {
		tabWidth = 4
	}
	runes := []rune(line)
	if len(runes) == 0 {
		return []wrappedChunk{{start: 0, end: 0}}
	}
	chunks := make([]wrappedChunk, 0, 1+len(runes)/textWidth)
	chunkStart := 0
	visW := 0
	for i, r := range runes {
		cw := displayRuneWidth(r, tabWidth)
		if visW > 0 && visW+cw > textWidth {
			chunks = append(chunks, wrappedChunk{start: chunkStart, end: i})
			chunkStart = i
			visW = cw
		} else {
			visW += cw
		}
	}
	chunks = append(chunks, wrappedChunk{start: chunkStart, end: len(runes)})
	return chunks
}

// wrappedChunkForCol returns the visual chunk index and visual column offset
// within that chunk for rune column col on line.
func wrappedChunkForCol(line string, col, textWidth, tabWidth int) (chunkIdx int, visCol int, chunks []wrappedChunk) {
	if tabWidth < 1 {
		tabWidth = 4
	}
	chunks = wrapLineChunks(line, textWidth, tabWidth)
	runes := []rune(line)
	col = clampInt(col, 0, len(runes))

	chunkIdx = len(chunks) - 1
	for i, ch := range chunks {
		if col < ch.end || i == len(chunks)-1 {
			chunkIdx = i
			break
		}
	}
	start := chunks[chunkIdx].start
	for i := start; i < col && i < len(runes); i++ {
		visCol += displayRuneWidth(runes[i], tabWidth)
	}
	return chunkIdx, visCol, chunks
}

func runeColAtVisualColInChunk(line string, ch wrappedChunk, isLastChunk bool, targetVisCol, tabWidth int) int {
	if tabWidth < 1 {
		tabWidth = 4
	}
	runes := []rune(line)
	if ch.start >= ch.end || len(runes) == 0 {
		return ch.start
	}
	maxCol := ch.end
	if !isLastChunk && maxCol > ch.start {
		maxCol = ch.end - 1
	}
	visW := 0
	for i := ch.start; i < maxCol; i++ {
		cw := displayRuneWidth(runes[i], tabWidth)
		if visW+cw > targetVisCol {
			return i
		}
		visW += cw
	}
	return maxCol
}

// MoveVisualLineDown moves the cursor down by one wrapped visual row,
// descending through wrapped segments of the current line before entering row+1.
func MoveVisualLineDown(lines []string, row, col, textWidth, tabWidth int) (int, int) {
	if len(lines) == 0 {
		return 0, 0
	}
	row = clampInt(row, 0, len(lines)-1)
	chunkIdx, visCol, chunks := wrappedChunkForCol(lines[row], col, textWidth, tabWidth)
	if chunkIdx+1 < len(chunks) {
		next := chunks[chunkIdx+1]
		isLast := chunkIdx+1 == len(chunks)-1
		return row, runeColAtVisualColInChunk(lines[row], next, isLast, visCol, tabWidth)
	}
	if row >= len(lines)-1 {
		return row, clampInt(col, 0, lineRuneLen(lines, row))
	}
	nextRow := row + 1
	nextChunks := wrapLineChunks(lines[nextRow], textWidth, tabWidth)
	return nextRow, runeColAtVisualColInChunk(lines[nextRow], nextChunks[0], len(nextChunks) == 1, visCol, tabWidth)
}

// MoveVisualLineUp moves the cursor up by one wrapped visual row, ascending
// through wrapped segments of the current line before entering the last visual
// segment of row-1.
func MoveVisualLineUp(lines []string, row, col, textWidth, tabWidth int) (int, int) {
	if len(lines) == 0 {
		return 0, 0
	}
	row = clampInt(row, 0, len(lines)-1)
	chunkIdx, visCol, chunks := wrappedChunkForCol(lines[row], col, textWidth, tabWidth)
	if chunkIdx > 0 {
		prev := chunks[chunkIdx-1]
		return row, runeColAtVisualColInChunk(lines[row], prev, false, visCol, tabWidth)
	}
	if row <= 0 {
		return row, clampInt(col, 0, lineRuneLen(lines, row))
	}
	prevRow := row - 1
	prevChunks := wrapLineChunks(lines[prevRow], textWidth, tabWidth)
	lastIdx := len(prevChunks) - 1
	return prevRow, runeColAtVisualColInChunk(lines[prevRow], prevChunks[lastIdx], true, visCol, tabWidth)
}
