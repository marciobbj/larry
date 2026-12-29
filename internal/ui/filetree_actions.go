package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"larry/internal/git"
)

func displayPathFor(absPath string) string {
	if absPath == "" {
		return ""
	}
	clean := filepath.Clean(absPath)
	if wd, err := os.Getwd(); err == nil {
		if rel, relErr := filepath.Rel(wd, clean); relErr == nil && !strings.HasPrefix(rel, "..") && rel != "." {
			return rel
		}
	}
	return clean
}

// pathWithinOrEqual reports whether target equals base or is nested inside base.
// When ok is true, rel is "." for equality or the relative path beneath base.
func pathWithinOrEqual(target, base string) (string, bool) {
	if target == "" || base == "" {
		return "", false
	}
	t := filepath.Clean(target)
	b := filepath.Clean(base)
	rel, err := filepath.Rel(b, t)
	if err != nil {
		return "", false
	}
	if rel == "." {
		return ".", true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

func (m Model) startTreeRename() Model {
	node, ok := m.fileTree.SelectedNode()
	if !ok {
		return m
	}
	m.treeRenaming = true
	m.treeDeleting = false
	m.treeActionPath = node.Path
	m.treeActionIsDir = node.IsDir
	m.textInput.Prompt = "Rename: "
	m.textInput.SetValue(node.Name)
	m.textInput.CursorEnd()
	m.textInput.Focus()
	return m
}

func (m Model) commitTreeRename(rawName string) Model {
	oldPath := m.treeActionPath
	isDir := m.treeActionIsDir
	m.treeRenaming = false
	m.treeActionPath = ""
	m.treeActionIsDir = false

	newName := strings.TrimSpace(rawName)
	if newName == "" || newName == "." || newName == ".." {
		m.statusMsg = "Rename cancelled"
		return m
	}

	oldAbs := normalizeAbsPath(oldPath)
	newAbs := filepath.Clean(filepath.Join(filepath.Dir(oldAbs), newName))
	if newAbs == oldAbs {
		m.statusMsg = "Rename cancelled"
		return m
	}

	if _, err := os.Lstat(newAbs); err == nil {
		m.statusMsg = "Already exists: " + filepath.Base(newAbs)
		return m
	}

	if err := os.MkdirAll(filepath.Dir(newAbs), 0o755); err != nil {
		m.statusMsg = "Rename failed: " + err.Error()
		return m
	}
	if err := os.Rename(oldAbs, newAbs); err != nil {
		m.statusMsg = "Rename failed: " + err.Error()
		return m
	}

	// Migrate expanded directory keys if a directory was renamed.
	if isDir && len(m.fileTree.expanded) > 0 {
		updatedExpanded := make(map[string]bool, len(m.fileTree.expanded))
		for k, v := range m.fileTree.expanded {
			if !v {
				continue
			}
			if rel, inside := pathWithinOrEqual(k, oldAbs); inside {
				if rel == "." {
					updatedExpanded[newAbs] = true
				} else {
					updatedExpanded[filepath.Join(newAbs, rel)] = true
				}
			} else {
				updatedExpanded[k] = true
			}
		}
		m.fileTree.expanded = updatedExpanded
	}

	// Synchronize open tabs and the active buffer path.
	m.saveActiveTabState()
	activeRenamed := false
	for i := range m.tabs {
		if m.tabs[i].AbsPath == "" {
			continue
		}
		if rel, inside := pathWithinOrEqual(m.tabs[i].AbsPath, oldAbs); inside {
			var updatedAbs string
			if rel == "." {
				updatedAbs = newAbs
			} else {
				updatedAbs = filepath.Join(newAbs, rel)
			}
			m.tabs[i].AbsPath = updatedAbs
			m.tabs[i].FileName = displayPathFor(updatedAbs)
			m.tabs[i].GitBase = git.FileBase{}
			if i == m.activeTab {
				activeRenamed = true
			}
		}
	}
	if activeRenamed && m.activeTab >= 0 && m.activeTab < len(m.tabs) {
		m.FileName = m.tabs[m.activeTab].FileName
		m.syntaxCache = &fileSyntaxCache{}
		m.invalidateGitCache()
		m.fileTree.SetActiveFile(m.FileName)
	}
	// Reset split pane syntax/git caches so renamed extensions re-tokenize cleanly.
	m.clearSplitCaches()

	m.fileTree.Rebuild()
	if idx := m.fileTree.indexOfPath(newAbs); idx >= 0 {
		m.fileTree.Cursor = idx
		m.fileTree.ensureCursorVisible()
	}
	m.fileTree.RefreshGitStatus()
	m.statusMsg = fmt.Sprintf("Renamed: %s → %s", filepath.Base(oldAbs), filepath.Base(newAbs))
	return m
}

func (m Model) startTreeDelete() Model {
	node, ok := m.fileTree.SelectedNode()
	if !ok {
		return m
	}
	targetAbs := normalizeAbsPath(node.Path)
	rootAbs := normalizeAbsPath(m.fileTree.RootPath)
	if targetAbs == "" || targetAbs == rootAbs || targetAbs == filepath.Dir(targetAbs) {
		m.statusMsg = "Cannot delete workspace root"
		return m
	}

	m.treeDeleting = true
	m.treeRenaming = false
	m.treeActionPath = targetAbs
	m.treeActionIsDir = node.IsDir
	return m
}

func (m Model) confirmTreeDelete() Model {
	targetAbs := normalizeAbsPath(m.treeActionPath)
	isDir := m.treeActionIsDir
	m.treeDeleting = false
	m.treeActionPath = ""
	m.treeActionIsDir = false

	rootAbs := normalizeAbsPath(m.fileTree.RootPath)
	if targetAbs == "" || targetAbs == rootAbs || targetAbs == filepath.Dir(targetAbs) {
		m.statusMsg = "Cannot delete workspace root"
		return m
	}

	var err error
	if isDir {
		err = os.RemoveAll(targetAbs)
	} else {
		err = os.Remove(targetAbs)
	}
	if err != nil {
		m.statusMsg = "Delete failed: " + err.Error()
		return m
	}

	if isDir && len(m.fileTree.expanded) > 0 {
		for k := range m.fileTree.expanded {
			if _, inside := pathWithinOrEqual(k, targetAbs); inside {
				delete(m.fileTree.expanded, k)
			}
		}
	}

	m = m.closeTabsUnderPath(targetAbs)
	m.fileTree.Rebuild()
	m.fileTree.RefreshGitStatus()
	m.statusMsg = "Deleted: " + filepath.Base(targetAbs)
	return m
}

// closeTabsUnderPath removes any open tabs matching targetAbs (or inside it if
// targetAbs was a directory), updating activeTab and split pane indices safely.
func (m Model) closeTabsUnderPath(targetAbs string) Model {
	m.ensureTabsInitialized()
	m.saveActiveTabState()

	kept := make([]EditorTab, 0, len(m.tabs))
	oldToNew := make(map[int]int, len(m.tabs))
	removedAny := false
	for i, tab := range m.tabs {
		if tab.AbsPath != "" {
			if _, inside := pathWithinOrEqual(tab.AbsPath, targetAbs); inside {
				removedAny = true
				continue
			}
		}
		oldToNew[i] = len(kept)
		kept = append(kept, tab)
	}
	if !removedAny {
		return m
	}

	if len(kept) == 0 {
		m.tabs = []EditorTab{{
			Lines:    []string{""},
			ViewMode: ViewModeEditor,
		}}
		m.resetSplits()
		m = m.loadTabState(0)
		m.showWelcome = true
		return m
	}

	m.tabs = kept
	remap := func(oldIdx int) int {
		if newIdx, ok := oldToNew[oldIdx]; ok {
			return newIdx
		}
		if oldIdx >= len(m.tabs) {
			return len(m.tabs) - 1
		}
		if oldIdx < 0 {
			return 0
		}
		return oldIdx
	}

	newActive := remap(m.activeTab)
	if m.hasSplits() {
		m.remapSplitTabs(remap)
		if leaf := m.splitRoot.findLeaf(m.activePaneID); leaf != nil {
			newActive = leaf.tabIdx
		}
	}
	m = m.loadTabState(newActive)
	return m
}
