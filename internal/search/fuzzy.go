package search

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

type FinderMode int

const (
	ModeFiles FinderMode = iota
	ModeGrep
)

type FileResult struct {
	Path        string
	DisplayPath string
}

type GrepResult struct {
	Path    string
	Line    int
	Content string
}

type FinderResult struct {
	File *FileResult
	Grep *GrepResult
	Mode FinderMode
}

type FuzzyMatcher struct{}

func NewFuzzyMatcher() *FuzzyMatcher {
	return &FuzzyMatcher{}
}

// Match returns whether pattern fuzzy-matches text along with a relevance score
// where higher scores indicate better matches (contiguous runs, path/word
// boundaries, basename matches, and shorter paths rank highest).
func (fm *FuzzyMatcher) Match(pattern, text string) (bool, int) {
	matched, score, _ := fm.match(pattern, text, false)
	return matched, score
}

// MatchPositions returns whether pattern fuzzy-matches text, its relevance score,
// and the sorted rune indices in text corresponding to the highest-scoring alignment.
func (fm *FuzzyMatcher) MatchPositions(pattern, text string) (bool, int, []int) {
	return fm.match(pattern, text, true)
}

func (fm *FuzzyMatcher) match(pattern, text string, wantPositions bool) (bool, int, []int) {
	if pattern == "" {
		return true, 0, nil
	}

	if ok, score, pos := matchSingle(pattern, text, wantPositions); ok {
		return true, score, pos
	}

	// Support space-separated multi-token queries (fzf-style AND across tokens)
	// and gracefully handle trailing whitespace while typing.
	if strings.ContainsRune(pattern, ' ') {
		tokens := strings.Fields(pattern)
		if len(tokens) == 0 {
			return false, 0, nil
		}
		if len(tokens) == 1 {
			return matchSingle(tokens[0], text, wantPositions)
		}
		totalScore := 0
		var mergedPos []int
		for _, tok := range tokens {
			ok, sc, pos := matchSingle(tok, text, wantPositions)
			if !ok {
				return false, 0, nil
			}
			totalScore += sc
			if wantPositions {
				mergedPos = append(mergedPos, pos...)
			}
		}
		if wantPositions && len(mergedPos) > 1 {
			sort.Ints(mergedPos)
			w := 1
			for i := 1; i < len(mergedPos); i++ {
				if mergedPos[i] != mergedPos[w-1] {
					mergedPos[w] = mergedPos[i]
					w++
				}
			}
			mergedPos = mergedPos[:w]
		}
		return true, totalScore, mergedPos
	}

	return false, 0, nil
}

func asciiSubsequenceCheck(pattern, text string) (matched bool, isASCII bool) {
	for i := 0; i < len(pattern); i++ {
		if pattern[i] >= utf8.RuneSelf {
			return false, false
		}
	}
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf {
			return false, false
		}
	}
	if len(pattern) > len(text) {
		return false, true
	}
	pi := 0
	pb := asciiLowerNorm(pattern[0])
	for ti := 0; ti < len(text); ti++ {
		if asciiLowerNorm(text[ti]) == pb {
			pi++
			if pi == len(pattern) {
				return true, true
			}
			pb = asciiLowerNorm(pattern[pi])
		}
	}
	return false, true
}

func asciiLowerNorm(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	if b == '\\' {
		return '/'
	}
	return b
}

func runeLowerNorm(r rune) rune {
	if r == '\\' {
		return '/'
	}
	return unicode.ToLower(r)
}

func matchSingle(pattern, text string, wantPositions bool) (bool, int, []int) {
	if pattern == "" {
		return true, 0, nil
	}

	// Fast zero-allocation ASCII subsequence pre-check eliminates ~95%+ of
	// non-matching paths in nanoseconds before touching DP tables.
	if ok, isASCII := asciiSubsequenceCheck(pattern, text); isASCII {
		if !ok {
			return false, 0, nil
		}
	}

	pRunes := []rune(pattern)
	tRunes := []rune(text)
	m, n := len(pRunes), len(tRunes)
	if m > n {
		return false, 0, nil
	}

	pLower := make([]rune, m)
	for i, r := range pRunes {
		pLower[i] = runeLowerNorm(r)
	}
	tLower := make([]rune, n)
	lastSlash := -1
	for j, r := range tRunes {
		lr := runeLowerNorm(r)
		tLower[j] = lr
		if lr == '/' {
			lastSlash = j
		}
	}

	// Rune subsequence pre-check for non-ASCII inputs
	pi := 0
	for j := 0; j < n && pi < m; j++ {
		if tLower[j] == pLower[pi] {
			pi++
		}
	}
	if pi < m {
		return false, 0, nil
	}

	const (
		baseMatch        = 16
		consecutiveBonus = 36
		slashBoundary    = 28
		startBoundary    = 28
		wordSepBoundary  = 16
		camelBoundary    = 14
		basenameBonus    = 8
		exactCaseBonus   = 4
		gapStartPenalty  = 12
		gapExtendPenalty = 2
		negInf           = -1 << 29
		maxDPPattern     = 64
		maxDPText        = 512
	)

	// Guard against pathological inputs with a bounded linear fallback.
	if m > maxDPPattern || n > maxDPText {
		var pos []int
		if wantPositions {
			pos = make([]int, 0, m)
		}
		score := 0
		pi = 0
		prevIdx := -2
		for j := 0; j < n && pi < m; j++ {
			if tLower[j] == pLower[pi] {
				score += baseMatch
				if j == prevIdx+1 {
					score += consecutiveBonus
				}
				if j > lastSlash {
					score += basenameBonus
				}
				if wantPositions {
					pos = append(pos, j)
				}
				prevIdx = j
				pi++
			}
		}
		return true, score - (n - m), pos
	}

	// Precompute per-character positional bonuses in text.
	bonus := make([]int, n)
	for j := 0; j < n; j++ {
		b := baseMatch
		if j == 0 {
			b += startBoundary
		} else {
			prev := tRunes[j-1]
			curr := tRunes[j]
			switch {
			case prev == '/' || prev == '\\':
				b += slashBoundary
			case prev == '_' || prev == '-' || prev == '.' || prev == ' ':
				b += wordSepBoundary
			case (unicode.IsLower(prev) || unicode.IsDigit(prev)) && unicode.IsUpper(curr):
				b += camelBoundary
			}
		}
		if j > lastSlash {
			b += basenameBonus
		}
		bonus[j] = b
	}

	prevMatch := make([]int, n)
	currMatch := make([]int, n)
	prevGap := make([]int, n)
	currGap := make([]int, n)

	var prevGapArg, currGapArg, backtrack []int
	if wantPositions {
		prevGapArg = make([]int, n)
		currGapArg = make([]int, n)
		backtrack = make([]int, m*n)
	}

	// Row 0
	for j := 0; j < n; j++ {
		if tLower[j] == pLower[0] {
			sc := bonus[j]
			if tRunes[j] == pRunes[0] {
				sc += exactCaseBonus
			}
			prevMatch[j] = sc
		} else {
			prevMatch[j] = negInf
		}

		bestGap := negInf
		bestArg := -1
		if j > 0 && prevGap[j-1] > negInf {
			bestGap = prevGap[j-1] - gapExtendPenalty
			if wantPositions {
				bestArg = prevGapArg[j-1]
			}
		}
		if prevMatch[j] > negInf {
			cand := prevMatch[j] - gapStartPenalty
			if cand >= bestGap {
				bestGap = cand
				bestArg = j
			}
		}
		prevGap[j] = bestGap
		if wantPositions {
			prevGapArg[j] = bestArg
		}
	}

	// Rows 1..m-1
	for i := 1; i < m; i++ {
		rowOff := i * n
		for j := 0; j < n; j++ {
			currMatch[j] = negInf
			from := -1
			if j >= i && tLower[j] == pLower[i] {
				cb := bonus[j]
				if tRunes[j] == pRunes[i] {
					cb += exactCaseBonus
				}
				best := negInf
				if prevMatch[j-1] > negInf {
					best = prevMatch[j-1] + cb + consecutiveBonus
					from = j - 1
				}
				if j >= 2 && prevGap[j-2] > negInf {
					cand := prevGap[j-2] + cb
					if cand > best {
						best = cand
						if wantPositions {
							from = prevGapArg[j-2]
						}
					}
				}
				currMatch[j] = best
			}
			if wantPositions {
				backtrack[rowOff+j] = from
			}

			bestGap := negInf
			bestArg := -1
			if j > 0 && currGap[j-1] > negInf {
				bestGap = currGap[j-1] - gapExtendPenalty
				if wantPositions {
					bestArg = currGapArg[j-1]
				}
			}
			if currMatch[j] > negInf {
				cand := currMatch[j] - gapStartPenalty
				if cand >= bestGap {
					bestGap = cand
					bestArg = j
				}
			}
			currGap[j] = bestGap
			if wantPositions {
				currGapArg[j] = bestArg
			}
		}
		prevMatch, currMatch = currMatch, prevMatch
		prevGap, currGap = currGap, prevGap
		if wantPositions {
			prevGapArg, currGapArg = currGapArg, prevGapArg
		}
	}

	bestScore := negInf
	bestJ := -1
	for j := m - 1; j < n; j++ {
		if prevMatch[j] >= bestScore && prevMatch[j] > negInf {
			bestScore = prevMatch[j]
			bestJ = j
		}
	}
	if bestJ < 0 {
		return false, 0, nil
	}

	var positions []int
	if wantPositions {
		positions = make([]int, m)
		j := bestJ
		for i := m - 1; i >= 0; i-- {
			positions[i] = j
			if i > 0 {
				j = backtrack[i*n+j]
			}
		}
	}

	basenameLen := n - (lastSlash + 1)
	finalScore := bestScore - (n - m) - basenameLen/2
	return true, finalScore, positions
}

type DirectoryScanner struct {
	ignoreDirs map[string]bool
}

func NewDirectoryScanner() *DirectoryScanner {
	return &DirectoryScanner{
		ignoreDirs: map[string]bool{
			".git":         true,
			"node_modules": true,
			"vendor":       true,
			".vscode":      true,
			".idea":        true,
			"dist":         true,
			"build":        true,
			"target":       true,
			".cache":       true,
			".next":        true,
			".nuxt":        true,
			".venv":        true,
			"venv":         true,
			"__pycache__":  true,
			".gradle":      true,
			".cargo":       true,
		},
	}
}

var binaryExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".bmp": true, ".ico": true, ".tiff": true, ".psd": true, ".avif": true,
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true, ".ppt": true, ".pptx": true,
	".zip": true, ".tar": true, ".gz": true, ".tgz": true, ".bz2": true, ".xz": true, ".7z": true, ".rar": true, ".zst": true,
	".mp3": true, ".mp4": true, ".mkv": true, ".avi": true, ".mov": true, ".webm": true, ".wav": true, ".flac": true, ".ogg": true, ".m4a": true,
	".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".eot": true,
	".exe": true, ".dll": true, ".so": true, ".dylib": true, ".a": true, ".o": true, ".obj": true,
	".pyc": true, ".pyo": true, ".class": true, ".jar": true, ".war": true, ".wasm": true,
	".db": true, ".sqlite": true, ".sqlite3": true, ".bin": true, ".iso": true, ".img": true, ".deb": true, ".rpm": true,
}

// HasBinaryExtension returns true if the filename extension is a known binary format.
func HasBinaryExtension(filePath string) bool {
	ext := strings.ToLower(filepath.Ext(filePath))
	return ext != "" && binaryExtensions[ext]
}

const maxScanPaths = 50000

var (
	rgPathOnce sync.Once
	rgPathVal  string
)

func findRipgrep() string {
	rgPathOnce.Do(func() {
		if p, err := exec.LookPath("rg"); err == nil {
			rgPathVal = p
		}
	})
	return rgPathVal
}

// Scan returns non-binary files under root (checking content when needed).
func (ds *DirectoryScanner) Scan(root string) ([]string, error) {
	var files []string
	err := ds.walk(root, &files, true, 0)
	return files, err
}

// ScanPaths quickly walks root collecting candidate file paths without opening
// every file on disk, skipping hidden/ignored directories and known binary extensions.
func (ds *DirectoryScanner) ScanPaths(root string) ([]string, error) {
	var files []string
	err := ds.walk(root, &files, false, maxScanPaths)
	return files, err
}

// ScanPathsFast uses ripgrep (--files) when installed for fast gitignore-aware
// listing, falling back to the pure-Go walker when ripgrep is unavailable.
func (ds *DirectoryScanner) ScanPathsFast(ctx context.Context, root string) ([]string, error) {
	rg := findRipgrep()
	if rg == "" {
		return ds.ScanPaths(root)
	}

	cmdCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, rg, "--files", "--color=never", root)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return ds.ScanPaths(root)
	}
	if err := cmd.Start(); err != nil {
		return ds.ScanPaths(root)
	}

	files := make([]string, 0, 256)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		if ctx.Err() != nil {
			cancel()
			break
		}
		p := scanner.Text()
		if p == "" || HasBinaryExtension(p) {
			continue
		}
		files = append(files, p)
		if len(files) >= maxScanPaths {
			cancel()
			break
		}
	}
	_ = cmd.Wait()

	if ctx.Err() != nil {
		return files, ctx.Err()
	}
	return files, nil
}

// IsBinaryData inspects a byte slice (up to the first 8 KiB) to determine
// whether the content is binary rather than plain text.
func IsBinaryData(data []byte) bool {
	if len(data) == 0 {
		return false
	}

	// Well-known binary file headers whose first bytes may be ASCII before
	// compressed/binary streams (e.g. PDFs often start streams past 8 KiB).
	if bytes.HasPrefix(data, []byte("%PDF-")) ||
		bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) ||
		bytes.HasPrefix(data, []byte("\xff\xd8\xff")) ||
		bytes.HasPrefix(data, []byte("GIF87a")) ||
		bytes.HasPrefix(data, []byte("GIF89a")) ||
		bytes.HasPrefix(data, []byte("PK\x03\x04")) ||
		bytes.HasPrefix(data, []byte("\x7fELF")) ||
		bytes.HasPrefix(data, []byte("\x1f\x8b")) {
		return true
	}

	limit := len(data)
	if limit > 8192 {
		limit = 8192
	}
	sample := data[:limit]

	// Any NUL byte in the first 8 KiB indicates binary data.
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}

	checkLen := len(sample)
	if len(data) > limit && checkLen > 3 {
		checkLen -= 3
	}

	suspicious := 0
	for i := 0; i < checkLen; {
		b := sample[i]
		if b < 0x20 {
			if b != '\t' && b != '\n' && b != '\r' && b != '\f' && b != 0x1b {
				suspicious++
			}
			i++
			continue
		}
		if b == 0x7f {
			suspicious++
			i++
			continue
		}
		if b < 0x80 {
			i++
			continue
		}
		r, size := utf8.DecodeRune(sample[i:checkLen])
		if r == utf8.RuneError && size == 1 {
			suspicious++
			i++
			continue
		}
		i += size
	}

	return checkLen > 0 && suspicious*100/checkLen > 30
}

func IsBinary(filePath string) bool {
	if HasBinaryExtension(filePath) {
		return true
	}
	f, err := os.Open(filePath)
	if err != nil {
		return false
	}
	defer f.Close()

	buf := make([]byte, 8192)
	n, _ := f.Read(buf)
	return IsBinaryData(buf[:n])
}

func (ds *DirectoryScanner) walk(root string, files *[]string, checkContent bool, maxFiles int) error {
	if maxFiles > 0 && len(*files) >= maxFiles {
		return nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}

	for _, entry := range entries {
		if maxFiles > 0 && len(*files) >= maxFiles {
			return nil
		}
		name := entry.Name()
		fullPath := strings.Join([]string{root, name}, string(os.PathSeparator))

		if entry.IsDir() {
			if ds.ignoreDirs[name] || (strings.HasPrefix(name, ".") && name != "." && name != "..") {
				continue
			}
			_ = ds.walk(fullPath, files, checkContent, maxFiles)
		} else {
			if HasBinaryExtension(fullPath) {
				continue
			}
			if checkContent && IsBinary(fullPath) {
				continue
			}
			*files = append(*files, fullPath)
		}
	}

	return nil
}

type LiveGrep struct {
	scanner *DirectoryScanner
	bm      *BoyerMooreSearch
}

func NewLiveGrep() *LiveGrep {
	return &LiveGrep{
		scanner: NewDirectoryScanner(),
		bm:      &BoyerMooreSearch{},
	}
}

const maxGrepFileSize = 2 * 1024 * 1024 // 2 MiB

func (lg *LiveGrep) Search(root, pattern string) ([]GrepResult, error) {
	return lg.SearchContext(context.Background(), root, pattern, 0)
}

// SearchContext searches for pattern under root, using ripgrep when available
// for streaming SIMD + gitignore-aware grep with immediate cancellation at
// maxResults, and falling back to a fast pure-Go worker pool otherwise.
func (lg *LiveGrep) SearchContext(ctx context.Context, root, pattern string, maxResults int) ([]GrepResult, error) {
	if pattern == "" {
		return nil, nil
	}
	if rg := findRipgrep(); rg != "" {
		results, ok := searchWithRipgrep(ctx, rg, root, pattern, maxResults)
		if ok {
			return results, nil
		}
	}
	files, err := lg.scanner.ScanPaths(root)
	if err != nil {
		return nil, err
	}
	return lg.SearchFiles(ctx, files, pattern, maxResults)
}

func searchWithRipgrep(ctx context.Context, rg, root, pattern string, maxResults int) ([]GrepResult, bool) {
	cmdCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	args := []string{
		"--no-heading",
		"--line-number",
		"--with-filename",
		"--null",
		"--color=never",
		"--fixed-strings",
		"--smart-case",
		"--max-filesize", "2M",
		"--",
		pattern,
		root,
	}
	cmd := exec.CommandContext(cmdCtx, rg, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false
	}
	if err := cmd.Start(); err != nil {
		return nil, false
	}

	capHint := 32
	if maxResults > 0 && maxResults < 256 {
		capHint = maxResults
	}
	results := make([]GrepResult, 0, capHint)

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		if ctx.Err() != nil {
			cancel()
			break
		}
		raw := scanner.Bytes()
		nulIdx := bytes.IndexByte(raw, 0)
		if nulIdx <= 0 || nulIdx+1 >= len(raw) {
			continue
		}
		path := string(raw[:nulIdx])
		rest := raw[nulIdx+1:]
		colonIdx := bytes.IndexByte(rest, ':')
		if colonIdx <= 0 {
			continue
		}
		lineNum, err := strconv.Atoi(string(rest[:colonIdx]))
		if err != nil {
			continue
		}
		content := strings.TrimSpace(string(rest[colonIdx+1:]))
		results = append(results, GrepResult{
			Path:    path,
			Line:    lineNum,
			Content: content,
		})
		if maxResults > 0 && len(results) >= maxResults {
			cancel()
			break
		}
	}
	_ = cmd.Wait()
	return results, true
}

// SearchFiles greps pattern across a pre-scanned list of file paths using a
// bounded worker pool, SIMD bytes.Index pre-filtering, zero-split line scanning,
// and early cancellation once maxResults (> 0) are found or ctx is cancelled.
func (lg *LiveGrep) SearchFiles(ctx context.Context, files []string, pattern string, maxResults int) ([]GrepResult, error) {
	if pattern == "" || len(files) == 0 {
		return nil, nil
	}

	searchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	patternBytes := []byte(pattern)
	// Smart-case: lowercase patterns match case-insensitively, uppercase makes it exact.
	caseInsensitive := strings.ToLower(pattern) == pattern
	lowerPattern := []byte(strings.ToLower(pattern))

	numWorkers := runtime.NumCPU()
	if numWorkers > 8 {
		numWorkers = 8
	}
	if numWorkers < 2 {
		numWorkers = 2
	}

	jobs := make(chan string, numWorkers*4)
	var results []GrepResult
	var mu sync.Mutex
	var found int64

	var wg sync.WaitGroup
	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for filePath := range jobs {
				if searchCtx.Err() != nil {
					return
				}
				content, ok := readSmallFile(filePath, maxGrepFileSize)
				if !ok || len(content) == 0 {
					continue
				}

				haystack := content
				needle := patternBytes
				if caseInsensitive {
					// Fast exact check first; only lowercase if exact bytes aren't found
					if !bytes.Contains(content, patternBytes) {
						haystack = bytes.ToLower(content)
						needle = lowerPattern
						if !bytes.Contains(haystack, needle) {
							continue
						}
					}
				} else if !bytes.Contains(content, patternBytes) {
					continue
				}

				// Only pay the binary heuristic cost on files that actually matched!
				if IsBinaryData(content) {
					continue
				}

				// Jump directly between matching lines using SIMD bytes.Index
				lineNum := 1
				scanPos := 0
				for scanPos < len(haystack) {
					if searchCtx.Err() != nil {
						return
					}
					rel := bytes.Index(haystack[scanPos:], needle)
					if rel < 0 {
						break
					}
					matchPos := scanPos + rel
					lineNum += bytes.Count(content[scanPos:matchPos], []byte{'\n'})

					lineStart := bytes.LastIndexByte(content[:matchPos], '\n') + 1
					lineEnd := bytes.IndexByte(content[matchPos:], '\n')
					if lineEnd < 0 {
						lineEnd = len(content)
					} else {
						lineEnd = matchPos + lineEnd
					}

					lineText := strings.TrimSpace(string(content[lineStart:lineEnd]))
					mu.Lock()
					if maxResults <= 0 || len(results) < maxResults {
						results = append(results, GrepResult{
							Path:    filePath,
							Line:    lineNum,
							Content: lineText,
						})
						n := atomic.AddInt64(&found, 1)
						if maxResults > 0 && int(n) >= maxResults {
							cancel()
						}
					}
					mu.Unlock()
					if maxResults > 0 && int(atomic.LoadInt64(&found)) >= maxResults {
						return
					}

					// Advance past the end of this line so we report at most one match per line
					if lineEnd < len(content) {
						scanPos = lineEnd + 1
						lineNum++
					} else {
						break
					}
				}
			}
		}()
	}

	for _, f := range files {
		if searchCtx.Err() != nil {
			break
		}
		select {
		case jobs <- f:
		case <-searchCtx.Done():
		}
	}
	close(jobs)
	wg.Wait()

	return results, nil
}

func readSmallFile(filePath string, maxSize int64) ([]byte, bool) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, false
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() || info.Size() == 0 || info.Size() > maxSize {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil || int64(len(data)) > maxSize {
		return nil, false
	}
	return data, true
}
