package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func initUITestGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	run("init")
	run("config", "user.email", "test@larry.dev")
	run("config", "user.name", "Larry Test")
	return dir
}

func TestGitMarkersInFileTreeEditorGutterAndStatusBar(t *testing.T) {
	repo := initUITestGitRepo(t)

	sub := filepath.Join(repo, "src")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	filePath := filepath.Join(sub, "main.go")
	if err := os.WriteFile(filePath, []byte("package main\n\nfunc main() {\n\tprintln(\"hi\")\n}"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	cmd := exec.Command("git", "-C", repo, "add", ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, string(out))
	}
	cmd = exec.Command("git", "-C", repo, "commit", "-m", "init")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, string(out))
	}

	// Modify file on disk and add an untracked file
	if err := os.WriteFile(filePath, []byte("package main\n\nfunc main() {\n\tprintln(\"edited\")\n}"), 0644); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	untracked := filepath.Join(repo, "notes.md")
	if err := os.WriteFile(untracked, []byte("# notes"), 0644); err != nil {
		t.Fatalf("write untracked: %v", err)
	}

	m := newTestModelInDir(t, repo)
	m.Width = 100
	m.Height = 24

	// Open sidebar and verify dirty folder indicator '•' and untracked '?' badge
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	m = updated.(Model)
	treeOut := stripANSI(m.fileTree.View(30, 20))
	if !strings.Contains(treeOut, "src/") || !strings.Contains(treeOut, "•") {
		t.Fatalf("expected dirty directory badge '•' on src/:\n%s", treeOut)
	}
	if !strings.Contains(treeOut, "notes.md") || !strings.Contains(treeOut, "?") {
		t.Fatalf("expected untracked badge '?' on notes.md:\n%s", treeOut)
	}

	// Open src/main.go and verify file badge 'M' and editor gutter marker '▎' on line 4
	var err error
	m, err = m.openFile(filePath)
	if err != nil {
		t.Fatalf("openFile: %v", err)
	}
	m.fileTree.Focused = false

	treeExpanded := stripANSI(m.fileTree.View(30, 20))
	if !strings.Contains(treeExpanded, "main.go") || !strings.Contains(treeExpanded, "M") {
		t.Fatalf("expected modified badge 'M' on main.go in tree:\n%s", treeExpanded)
	}

	editorOut := stripANSI(m.viewEditor(editorViewConfig{
		width:          m.mainContentWidth(),
		height:         m.editorViewportHeight(),
		hideLeftBorder: true,
	}))
	rows := strings.Split(strings.TrimSuffix(editorOut, "\n"), "\n")
	if len(rows) < 4 {
		t.Fatalf("expected at least 4 rendered lines, got:\n%s", editorOut)
	}
	if strings.Contains(rows[0], "▎") {
		t.Fatalf("expected unchanged line 1 to have no git gutter sign, got %q", rows[0])
	}
	if !strings.Contains(rows[3], "▎") {
		t.Fatalf("expected modified line 4 to show git gutter sign '▎', got %q", rows[3])
	}

	// Status bar should show git branch
	statusOut := stripANSI(m.renderStatusBar())
	if !strings.Contains(statusOut, "⎇ ") {
		t.Fatalf("expected status bar to display git branch icon, got %q", statusOut)
	}
}

func TestFileTreeGitHighlightingFollowsColorScheme(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prevProfile)

	prevTheme := theme
	prevPalette := activePalette
	prevPaintCanvasBg := paintCanvasBg
	prevOmarchy := omarchyActive
	defer func() {
		theme = prevTheme
		activePalette = prevPalette
		paintCanvasBg = prevPaintCanvasBg
		omarchyActive = prevOmarchy
		initStyles()
	}()

	repo := initUITestGitRepo(t)
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}

	assetsDir := filepath.Join(repo, "assets")
	cmdDir := filepath.Join(repo, "cmd")
	internalDir := filepath.Join(repo, "internal")
	for _, d := range []string{assetsDir, cmdDir, internalDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	if err := os.WriteFile(filepath.Join(assetsDir, "logo.txt"), []byte("logo\n"), 0644); err != nil {
		t.Fatalf("write assets: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cmdDir, "main.go"), []byte("package main\n"), 0644); err != nil {
		t.Fatalf("write cmd: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "LICENSE"), []byte("MIT\n"), 0644); err != nil {
		t.Fatalf("write LICENSE: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# larry\n"), 0644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	runGit("add", "assets/logo.txt", "cmd/main.go", "LICENSE", "README.md")
	runGit("commit", "-m", "init")

	// Modify cmd/main.go and README.md, add untracked internal/new.go, stage added.go.
	if err := os.WriteFile(filepath.Join(cmdDir, "main.go"), []byte("package main // edited\n"), 0644); err != nil {
		t.Fatalf("modify cmd/main.go: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# larry edited\n"), 0644); err != nil {
		t.Fatalf("modify README.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(internalDir, "new.go"), []byte("package internal\n"), 0644); err != nil {
		t.Fatalf("write internal/new.go: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "added.go"), []byte("package main\n"), 0644); err != nil {
		t.Fatalf("write added.go: %v", err)
	}
	runGit("add", "added.go")

	SetTheme("dracula")
	draculaYellow := activePalette.Yellow

	m := newTestModelInDir(t, repo)
	m.Width = 100
	m.Height = 24
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	m = updated.(Model)
	m.fileTree.Focused = false

	// Place cursor on README.md to verify unfocused selected row keeps git color over Surface bg.
	readmeIdx := -1
	for i, n := range m.fileTree.Nodes {
		if n.Name == "README.md" {
			readmeIdx = i
			break
		}
	}
	if readmeIdx < 0 {
		t.Fatal("expected README.md in file tree nodes")
	}
	m.fileTree.Cursor = readmeIdx

	const treeWidth = 32
	view := m.fileTree.View(treeWidth, 16)
	rows := strings.Split(view, "\n")
	findRow := func(needle string) string {
		t.Helper()
		for _, r := range rows {
			if strings.Contains(stripANSI(r), needle) {
				if gotW := lipgloss.Width(r); gotW != treeWidth {
					t.Fatalf("row %q visual width = %d, want %d", stripANSI(r), gotW, treeWidth)
				}
				return r
			}
		}
		t.Fatalf("row containing %q not found in:\n%s", needle, stripANSI(view))
		return ""
	}

	assetsRow := findRow("assets/")
	if strings.Contains(stripANSI(assetsRow), "•") || strings.Contains(stripANSI(assetsRow), "?") {
		t.Fatalf("clean dir assets/ should have no git badge: %q", stripANSI(assetsRow))
	}
	if !strings.Contains(assetsRow, treeDirStyle.Render("assets/")) {
		t.Fatalf("expected clean dir assets/ to use treeDirStyle, got %q", assetsRow)
	}

	cmdRow := findRow("cmd/")
	if !strings.Contains(stripANSI(cmdRow), "•") {
		t.Fatalf("expected modified dir cmd/ to show '•' badge: %q", stripANSI(cmdRow))
	}
	if !strings.Contains(cmdRow, treeDirStyle.Render("▸ ")) {
		t.Fatalf("expected modified dir cmd/ chevron to keep treeDirStyle, got %q", cmdRow)
	}
	if !strings.Contains(cmdRow, treeDirGitModifiedStyle.Render("cmd/")) {
		t.Fatalf("expected modified dir cmd/ name to use treeDirGitModifiedStyle, got %q", cmdRow)
	}

	internalRow := findRow("internal/")
	if !strings.Contains(stripANSI(internalRow), "?") {
		t.Fatalf("expected untracked dir internal/ to show '?' badge: %q", stripANSI(internalRow))
	}
	if !strings.Contains(internalRow, treeDirGitUntrackedStyle.Render("internal/")) {
		t.Fatalf("expected untracked dir internal/ name to use treeDirGitUntrackedStyle, got %q", internalRow)
	}

	licenseRow := findRow("LICENSE")
	if !strings.Contains(licenseRow, treeFileStyle.Render("LICENSE")) {
		t.Fatalf("expected clean file LICENSE to use treeFileStyle, got %q", licenseRow)
	}

	addedRow := findRow("added.go")
	if !strings.Contains(stripANSI(addedRow), "A") {
		t.Fatalf("expected added file added.go to show 'A' badge: %q", stripANSI(addedRow))
	}
	if !strings.Contains(addedRow, treeGitAddedStyle.Render("added.go")) {
		t.Fatalf("expected added file added.go to use treeGitAddedStyle, got %q", addedRow)
	}

	readmeRow := findRow("README.md")
	wantUnfocusedReadme := lipgloss.NewStyle().Background(activePalette.Surface).Foreground(activePalette.Yellow).Render("README.md")
	wantUnfocusedBadge := gitModifiedStyle.Background(activePalette.Surface).Render("M")
	if !strings.Contains(readmeRow, wantUnfocusedReadme) {
		t.Fatalf("expected unfocused selected README.md to preserve git color over Surface bg, got %q", readmeRow)
	}
	if !strings.Contains(readmeRow, wantUnfocusedBadge) {
		t.Fatalf("expected unfocused selected README.md badge to preserve git color over Surface bg, got %q", readmeRow)
	}

	// Focused selected row keeps high-contrast Accent styling and exact width.
	m.fileTree.Focused = true
	focusedView := m.fileTree.View(treeWidth, 16)
	for _, r := range strings.Split(focusedView, "\n") {
		if strings.Contains(stripANSI(r), "README.md") {
			if gotW := lipgloss.Width(r); gotW != treeWidth {
				t.Fatalf("focused row visual width = %d, want %d", gotW, treeWidth)
			}
			wantAccent := lipgloss.NewStyle().Background(activePalette.Accent).Foreground(activePalette.AccentFg).Bold(true).Render(" ")
			// Check the Accent background SGR is present in the focused cursor row.
			if !strings.Contains(r, "\x1b[") || !strings.Contains(focusedView, wantAccent[:len(wantAccent)-len(" \x1b[0m")]) {
				t.Fatalf("expected focused README.md row to use Accent cursor style, got %q", r)
			}
		}
	}

	// Switching colorscheme updates the ANSI colors used for git highlights.
	m.fileTree.Focused = false
	SetTheme("nord")
	if activePalette.Yellow == draculaYellow {
		t.Fatal("expected dracula and nord palettes to have distinct Yellow colors")
	}
	nordView := m.fileTree.View(treeWidth, 16)
	wantNordCmd := treeDirGitModifiedStyle.Render("cmd/")
	if !strings.Contains(nordView, wantNordCmd) {
		t.Fatalf("expected cmd/ to adopt nord palette yellow after theme switch, got %q", nordView)
	}
}
