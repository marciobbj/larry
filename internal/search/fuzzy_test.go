package search

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFuzzyMatcher(t *testing.T) {
	fm := NewFuzzyMatcher()

	tests := []struct {
		pattern string
		text    string
		want    bool
	}{
		{"test", "test_file.txt", true},
		{"tst", "test_file.txt", true},
		{"abc", "test_file.txt", false},
		{"", "test_file.txt", true},
		{"config", "config.json", true},
		{"cfg", "config.json", true},
	}

	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			got, _ := fm.Match(tt.pattern, tt.text)
			if got != tt.want {
				t.Errorf("Match(%q, %q) = %v, want %v", tt.pattern, tt.text, got, tt.want)
			}
		})
	}
}

func TestFuzzyMatcherOptimalPositionsAndRanking(t *testing.T) {
	fm := NewFuzzyMatcher()

	t.Run("contiguous substring beats scattered earlier characters", func(t *testing.T) {
		path := "/home/io/workspace/larry/internal/search/replace.go"
		ok, _, pos := fm.MatchPositions("/search", path)
		if !ok {
			t.Fatal("expected match")
		}
		// Must highlight "/search" at indices 33..39, NOT scattered across /home/io/workspace/larry/
		want := []int{33, 34, 35, 36, 37, 38, 39}
		if !reflect.DeepEqual(pos, want) {
			t.Fatalf("MatchPositions(\"/search\", %q) = %v, want %v", path, pos, want)
		}
	})

	t.Run("basename match beats directory match", func(t *testing.T) {
		ok1, s1, pos1 := fm.MatchPositions("/search", "internal/search/search.go")
		ok2, s2, pos2 := fm.MatchPositions("/search", "internal/search/replace.go")
		if !ok1 || !ok2 {
			t.Fatalf("expected both to match, got ok1=%v ok2=%v", ok1, ok2)
		}
		if s1 <= s2 {
			t.Fatalf("expected basename match score (%d) > dir match score (%d)", s1, s2)
		}
		// Should highlight "/search" in basename (indices 15..21), not dir (8..14)
		wantBasename := []int{15, 16, 17, 18, 19, 20, 21}
		if !reflect.DeepEqual(pos1, wantBasename) {
			t.Fatalf("basename positions = %v, want %v", pos1, wantBasename)
		}
		wantDir := []int{8, 9, 10, 11, 12, 13, 14}
		if !reflect.DeepEqual(pos2, wantDir) {
			t.Fatalf("dir positions = %v, want %v", pos2, wantDir)
		}
	})

	t.Run("relative paths reject unrelated files for /search", func(t *testing.T) {
		for _, unrelated := range []string{
			"internal/ui/omarchy.go",
			"internal/ui/omarchy_test.go",
			"internal/ui/perf_bench_test.go",
		} {
			if ok, _ := fm.Match("/search", unrelated); ok {
				t.Fatalf("expected %q NOT to match \"/search\"", unrelated)
			}
		}
	})

	t.Run("contiguous match beats scattered boundary match", func(t *testing.T) {
		ok1, s1 := fm.Match("search", "internal/search/fuzzy.go")
		ok2, s2 := fm.Match("search", "a/s_e_a_r_c_h.go")
		if !ok1 || !ok2 {
			t.Fatalf("expected both to match, got ok1=%v ok2=%v", ok1, ok2)
		}
		if s1 <= s2 {
			t.Fatalf("expected contiguous dir match (%d) > scattered basename match (%d)", s1, s2)
		}
	})

	t.Run("shorter basename wins tie among basename matches", func(t *testing.T) {
		_, sExact := fm.Match("search", "internal/search/search.go")
		_, sCmd := fm.Match("search", "internal/ui/search_cmd.go")
		_, sTest := fm.Match("search", "internal/search/search_test.go")
		if !(sExact > sCmd && sCmd > sTest) {
			t.Fatalf("expected search.go (%d) > search_cmd.go (%d) > search_test.go (%d)", sExact, sCmd, sTest)
		}
	})

	t.Run("multi-token and trailing space queries", func(t *testing.T) {
		ok, _, pos := fm.MatchPositions("search test", "internal/search/fuzzy_test.go")
		if !ok {
			t.Fatal("expected multi-token match")
		}
		if len(pos) != len("search")+len("test") {
			t.Fatalf("expected %d highlighted positions, got %v", len("search")+len("test"), pos)
		}
		if ok, _ := fm.Match("search ", "internal/search/search.go"); !ok {
			t.Fatal("expected trailing space query to still match")
		}
	})
}

func TestDirectoryScanner(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "larry-test-scan-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	testFiles := []string{"test.txt", "other.txt", "nested/file.txt"}
	for _, f := range testFiles {
		path := filepath.Join(tmpDir, f)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("failed to create dir: %v", err)
		}
		if err := os.WriteFile(path, []byte("content"), 0644); err != nil {
			t.Fatalf("failed to write file: %v", err)
		}
	}

	ds := NewDirectoryScanner()
	files, err := ds.Scan(tmpDir)
	if err != nil {
		t.Fatalf("Scan() failed: %v", err)
	}

	if len(files) != len(testFiles) {
		t.Errorf("expected %d files, got %d", len(testFiles), len(files))
	}
}

func TestLiveGrep(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "larry-test-grep-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	testContent := `hello world
this is a test
another line`
	testFile := filepath.Join(tmpDir, "test.txt")
	if err := os.WriteFile(testFile, []byte(testContent), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	lg := NewLiveGrep()
	results, err := lg.Search(tmpDir, "test")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}

	if len(results) != 1 {
		t.Errorf("expected 1 result, got %d", len(results))
	} else if results[0].Line != 2 {
		t.Errorf("expected line 2, got %d", results[0].Line)
	}
}

func TestLiveGrepSearchContextAndPureGoFallback(t *testing.T) {
	tmpDir := t.TempDir()

	// Hidden dir must be skipped
	hiddenDir := filepath.Join(tmpDir, ".hidden")
	if err := os.MkdirAll(hiddenDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hiddenDir, "secret.txt"), []byte("needle hidden\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Binary file must be skipped
	binFile := filepath.Join(tmpDir, "data.bin")
	if err := os.WriteFile(binFile, []byte("needle\x00binary\x00data"), 0644); err != nil {
		t.Fatal(err)
	}

	// Normal file with multiple matches including uppercase (smart-case check)
	srcFile := filepath.Join(tmpDir, "app.go")
	src := "line one\nNeedle two\nline three\nneedle four\nneedle five\n"
	if err := os.WriteFile(srcFile, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	lg := NewLiveGrep()

	// Test SearchContext (uses ripgrep when installed) with maxResults cap = 2
	res, err := lg.SearchContext(context.Background(), tmpDir, "needle", 2)
	if err != nil {
		t.Fatalf("SearchContext error: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("expected 2 capped results from SearchContext, got %d: %+v", len(res), res)
	}

	// Test pure-Go SearchFiles fallback directly (including binary filtering & smart-case)
	goRes, err := lg.SearchFiles(context.Background(), []string{binFile, srcFile}, "needle", 2)
	if err != nil {
		t.Fatalf("SearchFiles error: %v", err)
	}
	if len(goRes) != 2 {
		t.Fatalf("expected 2 capped results from SearchFiles, got %d: %+v", len(goRes), goRes)
	}
	for _, r := range goRes {
		if r.Path != srcFile {
			t.Fatalf("expected only srcFile match, got %q", r.Path)
		}
	}
}
