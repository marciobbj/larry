package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// SplitLayout describes the orientation of a split node.
type SplitLayout int

const (
	SplitNone SplitLayout = iota
	SplitVertical
	SplitHorizontal
)

const (
	minSplitPaneWidth  = 12
	minSplitPaneHeight = 3 // 1 header row + at least 2 editor rows
)

type paneViewport struct {
	CursorRow int
	CursorCol int
	YOffset   int
	XOffset   int
}

type paneRect struct {
	topRow         int  // 0-based screen row of pane header (or editor top when single pane)
	rowOffset      int  // 0-based screen row of the pane body (below header)
	colOffset      int  // 0-based screen col of the pane left edge
	width          int  // total width of the pane
	totalHeight    int  // header + body height
	height         int  // body height of the pane (excluding headerHeight)
	headerHeight   int  // 1 when split is active, 0 otherwise
	hideLeftBorder bool
}

// splitNode is a node in a recursive Binary Space Partitioning (BSP) split tree.
// Internal nodes have layout != SplitNone and non-nil first/second children.
// Leaf nodes have layout == SplitNone and represent individual editor panes.
type splitNode struct {
	layout SplitLayout
	first  *splitNode
	second *splitNode

	// Leaf pane fields:
	id           int
	tabIdx       int
	view         paneViewport
	syntaxCache  *fileSyntaxCache
	gitDiffCache *fileGitDiffCache
}

func (n *splitNode) isLeaf() bool {
	return n != nil && n.layout == SplitNone
}

func (n *splitNode) collectLeaves(out *[]*splitNode) {
	if n == nil {
		return
	}
	if n.isLeaf() {
		*out = append(*out, n)
		return
	}
	n.first.collectLeaves(out)
	n.second.collectLeaves(out)
}

func (n *splitNode) leafCount() int {
	if n == nil {
		return 0
	}
	if n.isLeaf() {
		return 1
	}
	return n.first.leafCount() + n.second.leafCount()
}

func (n *splitNode) findLeaf(id int) *splitNode {
	if n == nil {
		return nil
	}
	if n.isLeaf() {
		if n.id == id {
			return n
		}
		return nil
	}
	if found := n.first.findLeaf(id); found != nil {
		return found
	}
	return n.second.findLeaf(id)
}

func (n *splitNode) firstLeaf() *splitNode {
	if n == nil {
		return nil
	}
	if n.isLeaf() {
		return n
	}
	return n.first.firstLeaf()
}

// removeLeaf deletes the leaf with targetID, promoting its sibling to replace
// its parent. Returns the new root, the preferred next active leaf, and true if
// targetID was found.
func removeLeaf(node *splitNode, targetID int) (newRoot *splitNode, nextFocus *splitNode, removed bool) {
	if node == nil || node.isLeaf() {
		return node, nil, false
	}
	if node.first != nil && node.first.isLeaf() && node.first.id == targetID {
		return node.second, node.second.firstLeaf(), true
	}
	if node.second != nil && node.second.isLeaf() && node.second.id == targetID {
		return node.first, node.first.firstLeaf(), true
	}
	if newFirst, nf, ok := removeLeaf(node.first, targetID); ok {
		node.first = newFirst
		return node, nf, true
	}
	if newSecond, nf, ok := removeLeaf(node.second, targetID); ok {
		node.second = newSecond
		return node, nf, true
	}
	return node, nil, false
}

func (m *Model) allocPaneID() int {
	m.nextPaneSeq++
	return m.nextPaneSeq
}

func (m *Model) resetSplits() {
	m.splitRoot = nil
	m.activePaneID = 0
}

func (m Model) hasSplits() bool {
	return m.splitRoot != nil && m.splitRoot.leafCount() > 1
}

// splitPaneStatus returns the 1-based active pane number and total pane count
// (0, 0 when not in split mode).
func (m Model) splitPaneStatus() (activeNum, total int) {
	if !m.hasSplits() {
		return 0, 0
	}
	var leaves []*splitNode
	m.splitRoot.collectLeaves(&leaves)
	for i, leaf := range leaves {
		if leaf.id == m.activePaneID {
			return i + 1, len(leaves)
		}
	}
	return 1, len(leaves)
}

func (m *Model) clearSplitCaches() {
	if m.splitRoot == nil {
		return
	}
	var leaves []*splitNode
	m.splitRoot.collectLeaves(&leaves)
	for _, leaf := range leaves {
		leaf.syntaxCache = &fileSyntaxCache{}
		leaf.gitDiffCache = &fileGitDiffCache{}
	}
}

func (m *Model) remapSplitTabs(remap func(int) int) {
	if m.splitRoot == nil {
		return
	}
	var leaves []*splitNode
	m.splitRoot.collectLeaves(&leaves)
	for _, leaf := range leaves {
		leaf.tabIdx = remap(leaf.tabIdx)
	}
}

func (m Model) editorAreaHeight(wsHeight int) int {
	h := wsHeight - m.tabBarHeight()
	if h < 1 {
		return 1
	}
	return h
}

func (m Model) isEditorSplitActive() bool {
	if !m.hasSplits() || m.showWelcome || m.pluginPanel.Visible {
		return false
	}
	if m.viewMode == ViewModeSplit && isMarkdownFile(m.FileName) {
		return false
	}
	return true
}

// computeSplitRects walks the BSP tree recursively to assign exact screen
// rectangles to every leaf pane.
func computeSplitRects(node *splitNode, topRow, leftCol, width, height int, hideLeftBorder bool, out map[int]paneRect) {
	if node == nil {
		return
	}
	if node.isLeaf() {
		bodyH := height - 1
		if bodyH < 1 {
			bodyH = 1
		}
		out[node.id] = paneRect{
			topRow:         topRow,
			rowOffset:      topRow + 1,
			colOffset:      leftCol,
			width:          width,
			totalHeight:    height,
			height:         bodyH,
			headerHeight:   1,
			hideLeftBorder: hideLeftBorder,
		}
		return
	}

	switch node.layout {
	case SplitVertical:
		leftW := width / 2
		rightW := width - leftW - 1
		if leftW < 1 {
			leftW = 1
		}
		if rightW < 1 {
			rightW = 1
		}
		computeSplitRects(node.first, topRow, leftCol, leftW, height, hideLeftBorder, out)
		computeSplitRects(node.second, topRow, leftCol+leftW+1, rightW, height, true, out)

	case SplitHorizontal:
		topH := height / 2
		botH := height - topH - 1
		if topH < 1 {
			topH = 1
		}
		if botH < 1 {
			botH = 1
		}
		computeSplitRects(node.first, topRow, leftCol, width, topH, hideLeftBorder, out)
		computeSplitRects(node.second, topRow+topH+1, leftCol, width, botH, hideLeftBorder, out)
	}
}

func (m Model) splitRects(wsHeight int) (map[int]paneRect, bool) {
	if !m.isEditorSplitActive() {
		return nil, false
	}
	tabH := m.tabBarHeight()
	areaH := m.editorAreaHeight(wsHeight)
	mainW := m.mainContentWidth()
	sw := m.sidebarWidth()
	baseCol := 0
	if sw > 0 {
		baseCol = sw + 1
	}
	if mainW < minSplitPaneWidth || areaH < minSplitPaneHeight {
		return nil, false
	}
	rects := make(map[int]paneRect, m.splitRoot.leafCount())
	computeSplitRects(m.splitRoot, tabH, baseCol, mainW, areaH, sw > 0, rects)
	return rects, true
}

// activePaneRect returns the geometry of the currently focused editor pane
// (whether single-pane or at any depth inside a recursive split tree).
func (m Model) activePaneRect(wsHeight int) paneRect {
	if rects, ok := m.splitRects(wsHeight); ok {
		if r, exists := rects[m.activePaneID]; exists {
			return r
		}
		if first := m.splitRoot.firstLeaf(); first != nil {
			if r, exists := rects[first.id]; exists {
				return r
			}
		}
	}

	tabH := m.tabBarHeight()
	areaH := m.editorAreaHeight(wsHeight)
	mainW := m.mainContentWidth()
	sw := m.sidebarWidth()
	baseCol := 0
	if sw > 0 {
		baseCol = sw + 1
	}
	return paneRect{
		topRow:         tabH,
		rowOffset:      tabH,
		colOffset:      baseCol,
		width:          mainW,
		totalHeight:    areaH,
		height:         areaH,
		headerHeight:   0,
		hideLeftBorder: sw > 0,
	}
}

func (m *Model) syncActivePaneState() {
	if m.splitRoot == nil {
		return
	}
	leaf := m.splitRoot.findLeaf(m.activePaneID)
	if leaf == nil {
		return
	}
	leaf.tabIdx = m.activeTab
	leaf.view = paneViewport{
		CursorRow: m.CursorRow,
		CursorCol: m.CursorCol,
		YOffset:   m.yOffset,
		XOffset:   m.xOffset,
	}
	leaf.syntaxCache = m.syntaxCache
	leaf.gitDiffCache = m.gitDiffCache
}

// canSplitActivePane checks whether the currently focused pane has enough
// terminal columns/rows to be subdivided in layout direction.
func (m Model) canSplitActivePane(layout SplitLayout) bool {
	wsH := m.workspaceHeight()
	rect := m.activePaneRect(wsH)
	switch layout {
	case SplitVertical:
		// Need 2 child panes of at least minSplitPaneWidth + 1 divider col.
		return rect.width >= minSplitPaneWidth*2+1 && rect.totalHeight >= minSplitPaneHeight
	case SplitHorizontal:
		// Need 2 child panes of at least minSplitPaneHeight + 1 divider row.
		return rect.totalHeight >= minSplitPaneHeight*2+1 && rect.width >= minSplitPaneWidth
	}
	return false
}

// splitActiveLeaf subdivides the currently focused pane recursively in layout
// direction, populating the new sibling pane with newTabIdx and focusing it.
func (m *Model) splitActiveLeaf(layout SplitLayout, newTabIdx int, newView paneViewport) bool {
	if !m.canSplitActivePane(layout) {
		return false
	}

	curView := paneViewport{
		CursorRow: m.CursorRow,
		CursorCol: m.CursorCol,
		YOffset:   m.yOffset,
		XOffset:   m.xOffset,
	}

	newLeaf := &splitNode{
		layout:       SplitNone,
		id:           m.allocPaneID(),
		tabIdx:       newTabIdx,
		view:         newView,
		syntaxCache:  &fileSyntaxCache{},
		gitDiffCache: &fileGitDiffCache{},
	}

	if m.splitRoot == nil {
		firstLeaf := &splitNode{
			layout:       SplitNone,
			id:           m.allocPaneID(),
			tabIdx:       m.activeTab,
			view:         curView,
			syntaxCache:  m.syntaxCache,
			gitDiffCache: m.gitDiffCache,
		}
		m.splitRoot = &splitNode{
			layout: layout,
			first:  firstLeaf,
			second: newLeaf,
		}
		m.activePaneID = newLeaf.id
		return true
	}

	target := m.splitRoot.findLeaf(m.activePaneID)
	if target == nil {
		target = m.splitRoot.firstLeaf()
	}
	if target == nil {
		return false
	}

	// Sync current active pane before splitting it into two children.
	target.tabIdx = m.activeTab
	target.view = curView
	target.syntaxCache = m.syntaxCache
	target.gitDiffCache = m.gitDiffCache

	existingChild := &splitNode{
		layout:       SplitNone,
		id:           target.id,
		tabIdx:       target.tabIdx,
		view:         target.view,
		syntaxCache:  target.syntaxCache,
		gitDiffCache: target.gitDiffCache,
	}
	target.layout = layout
	target.id = 0
	target.first = existingChild
	target.second = newLeaf
	m.activePaneID = newLeaf.id
	return true
}

// splitEditor subdivides the currently active pane vertically or horizontally
// (recursively, to arbitrary depth as long as terminal space permits).
func (m Model) splitEditor(layout SplitLayout) Model {
	if layout == SplitNone {
		return m.closeSplit()
	}
	if m.showWelcome {
		m.statusMsg = "Open a file first to split"
		return m
	}
	m.ensureTabsInitialized()
	m.viewMode = ViewModeEditor
	m.saveActiveTabState()
	m.syncActivePaneState()

	if !m.canSplitActivePane(layout) {
		m.statusMsg = "Pane too small to split"
		return m
	}

	// Pick the next tab when splitting from single-pane with multiple tabs open;
	// otherwise open the current pane's file in the new child pane.
	nextTab := m.activeTab
	nextView := paneViewport{
		CursorRow: m.CursorRow,
		CursorCol: m.CursorCol,
		YOffset:   m.yOffset,
		XOffset:   m.xOffset,
	}
	if !m.hasSplits() && len(m.tabs) > 1 {
		nextTab = (m.activeTab + 1) % len(m.tabs)
		t := m.tabs[nextTab]
		nextView = paneViewport{
			CursorRow: t.CursorRow,
			CursorCol: t.CursorCol,
			YOffset:   t.YOffset,
			XOffset:   t.XOffset,
		}
	}

	if !m.splitActiveLeaf(layout, nextTab, nextView) {
		m.statusMsg = "Pane too small to split"
		return m
	}

	m = m.loadTabState(nextTab)
	m.applyViewportClamped(nextView)
	if leaf := m.splitRoot.findLeaf(m.activePaneID); leaf != nil {
		m.syntaxCache = leaf.syntaxCache
		m.gitDiffCache = leaf.gitDiffCache
	}
	m.invalidateVisualCache()
	m = m.updateViewport()

	dirName := "vertical"
	if layout == SplitHorizontal {
		dirName = "horizontal"
	}
	activeNum, total := m.splitPaneStatus()
	m.statusMsg = fmt.Sprintf("Split %s (%d/%d)", dirName, activeNum, total)
	return m
}

// openFileInSplit subdivides the currently active pane in layout direction and
// opens path inside the newly created pane.
func (m Model) openFileInSplit(path string, layout SplitLayout) (Model, error) {
	m.ensureTabsInitialized()
	m.viewMode = ViewModeEditor

	if m.showWelcome && m.isEmptyInitialTab() {
		var err error
		m, err = m.openFile(path)
		if err == nil {
			m.fileTree.Focused = false
			m = m.updateViewport()
		}
		return m, err
	}

	m.saveActiveTabState()
	m.syncActivePaneState()

	if !m.canSplitActivePane(layout) {
		m.statusMsg = "Pane too small to split"
		return m, fmt.Errorf("pane too small to split")
	}

	prevPaneID := m.activePaneID
	prevTab := m.activeTab
	if !m.splitActiveLeaf(layout, m.activeTab, paneViewport{}) {
		m.statusMsg = "Pane too small to split"
		return m, fmt.Errorf("pane too small to split")
	}

	if leaf := m.splitRoot.findLeaf(m.activePaneID); leaf != nil {
		m.syntaxCache = leaf.syntaxCache
		m.gitDiffCache = leaf.gitDiffCache
	}

	var err error
	m, err = m.openFile(path)
	if err != nil {
		// Revert the newly created leaf on open failure.
		newRoot, _, removed := removeLeaf(m.splitRoot, m.activePaneID)
		if removed {
			if newRoot == nil || newRoot.isLeaf() {
				m.resetSplits()
			} else {
				m.splitRoot = newRoot
				m.activePaneID = prevPaneID
			}
			m = m.loadTabState(prevTab)
		}
		return m, err
	}

	m.syncActivePaneState()
	m.fileTree.Focused = false
	m.invalidateVisualCache()
	m = m.updateViewport()
	return m, nil
}

// switchSplitPane cycles focus to the next leaf pane in visual order.
func (m Model) switchSplitPane() Model {
	if !m.hasSplits() {
		m.statusMsg = "No active split"
		return m
	}
	m.ensureTabsInitialized()
	m.saveActiveTabState()
	m.syncActivePaneState()

	var leaves []*splitNode
	m.splitRoot.collectLeaves(&leaves)
	if len(leaves) <= 1 {
		m.statusMsg = "No active split"
		return m
	}

	curIdx := 0
	for i, leaf := range leaves {
		if leaf.id == m.activePaneID {
			curIdx = i
			break
		}
	}
	nextIdx := (curIdx + 1) % len(leaves)
	nextLeaf := leaves[nextIdx]

	m.activePaneID = nextLeaf.id
	targetTab := clampInt(nextLeaf.tabIdx, 0, len(m.tabs)-1)
	nextLeaf.tabIdx = targetTab

	m = m.loadTabState(targetTab)
	m.applyViewportClamped(nextLeaf.view)
	if nextLeaf.syntaxCache == nil {
		nextLeaf.syntaxCache = &fileSyntaxCache{}
	}
	if nextLeaf.gitDiffCache == nil {
		nextLeaf.gitDiffCache = &fileGitDiffCache{}
	}
	m.syntaxCache = nextLeaf.syntaxCache
	m.gitDiffCache = nextLeaf.gitDiffCache
	m.invalidateVisualCache()
	m = m.updateViewport()
	m.statusMsg = fmt.Sprintf("Focused pane %d/%d", nextIdx+1, len(leaves))
	return m
}

// closeSplit closes the active leaf pane, promoting its sibling. When only one
// leaf remains, exits split mode cleanly while preserving all open tabs.
func (m Model) closeSplit() Model {
	if !m.hasSplits() {
		m.statusMsg = "No active split"
		return m
	}
	m.ensureTabsInitialized()
	m.saveActiveTabState()
	m.syncActivePaneState()

	newRoot, nextLeaf, removed := removeLeaf(m.splitRoot, m.activePaneID)
	if !removed || newRoot == nil {
		m.resetSplits()
		m.statusMsg = "Closed split"
		return m
	}

	if nextLeaf == nil {
		nextLeaf = newRoot.firstLeaf()
	}
	keepTab := 0
	var keepView paneViewport
	if nextLeaf != nil {
		keepTab = clampInt(nextLeaf.tabIdx, 0, len(m.tabs)-1)
		keepView = nextLeaf.view
	}

	if newRoot.isLeaf() {
		m.resetSplits()
	} else {
		m.splitRoot = newRoot
		m.activePaneID = nextLeaf.id
	}

	m = m.loadTabState(keepTab)
	m.applyViewportClamped(keepView)
	if nextLeaf != nil && nextLeaf.syntaxCache != nil {
		m.syntaxCache = nextLeaf.syntaxCache
	}
	if nextLeaf != nil && nextLeaf.gitDiffCache != nil {
		m.gitDiffCache = nextLeaf.gitDiffCache
	}
	m.invalidateVisualCache()
	m = m.updateViewport()

	if m.hasSplits() {
		activeNum, total := m.splitPaneStatus()
		m.statusMsg = fmt.Sprintf("Closed pane (%d/%d)", activeNum, total)
	} else {
		m.statusMsg = "Closed split"
	}
	return m
}

func (m *Model) applyViewportClamped(vp paneViewport) {
	if len(m.Lines) == 0 {
		m.CursorRow = 0
		m.CursorCol = 0
		m.yOffset = 0
		m.xOffset = 0
		return
	}
	m.CursorRow = clampInt(vp.CursorRow, 0, len(m.Lines)-1)
	m.CursorCol = clampInt(vp.CursorCol, 0, len([]rune(m.Lines[m.CursorRow])))
	m.yOffset = vp.YOffset
	if m.yOffset < 0 {
		m.yOffset = 0
	}
	m.xOffset = vp.XOffset
	if m.xOffset < 0 {
		m.xOffset = 0
	}
}

func (m Model) leafTitle(leaf *splitNode) (name string, modified bool) {
	if leaf.id == m.activePaneID || leaf.tabIdx == m.activeTab {
		if m.FileName == "" {
			return "[No Name]", m.Modified
		}
		return filepath.Base(m.FileName), m.Modified
	}
	tabIdx := clampInt(leaf.tabIdx, 0, len(m.tabs)-1)
	tab := m.tabs[tabIdx]
	if tab.FileName == "" {
		return "[No Name]", tab.Modified
	}
	return filepath.Base(tab.FileName), tab.Modified
}

func (m Model) renderLeafHeader(paneNum int, leaf *splitNode, width int, focused bool) string {
	if width <= 0 {
		return ""
	}
	p := activePalette
	name, modified := m.leafTitle(leaf)

	badge := fmt.Sprintf(" %d ", paneNum)
	title := " " + name
	if modified {
		title += " ●"
	}

	var bg, fg, badgeBg, badgeFg lipgloss.Color
	if focused && !m.fileTree.Focused {
		bg = p.Surface
		fg = p.Foreground
		badgeBg = p.Accent
		badgeFg = p.AccentFg
	} else {
		bg = p.Background
		fg = p.MutedFg
		badgeBg = p.Surface
		badgeFg = p.SubtleFg
	}

	badgeRendered := lipgloss.NewStyle().Background(badgeBg).Foreground(badgeFg).Bold(focused).Render(badge)
	badgeW := len(badge)
	remW := width - badgeW
	if remW < 0 {
		remW = 0
	}
	titleText := padOrTruncate(title, remW)
	titleStyle := lipgloss.NewStyle().Background(bg).Foreground(fg)
	if focused && !m.fileTree.Focused {
		titleStyle = titleStyle.Bold(true)
	}
	return badgeRendered + titleStyle.Render(titleText)
}

func (m Model) renderLeafBody(leaf *splitNode, width, height int, hideLeftBorder, padToWidth bool) string {
	isActive := leaf.id == m.activePaneID
	cfg := editorViewConfig{
		width:          width,
		height:         height,
		showSearchUI:   false,
		hideLeftBorder: hideLeftBorder,
		hideAllCursors: !isActive,
		padToWidth:     padToWidth,
	}

	if isActive {
		return m.viewEditor(cfg)
	}

	other := m
	other.selecting = false
	other.extraCursors = nil
	other.searchResults = nil
	other.replaceResults = nil
	other.visualLineCounts = nil
	other.visualLinePrefix = nil
	other.visualLineWidth = 0

	tabIdx := clampInt(leaf.tabIdx, 0, len(m.tabs)-1)
	if tabIdx == m.activeTab {
		other.FileName = m.FileName
		other.Lines = m.Lines
		other.Modified = m.Modified
	} else {
		tab := m.tabs[tabIdx]
		other.activeTab = tabIdx
		other.FileName = tab.FileName
		other.Lines = tab.Lines
		other.Modified = tab.Modified
	}
	if len(other.Lines) == 0 {
		other.Lines = []string{""}
	}
	other.applyViewportClamped(leaf.view)
	if leaf.syntaxCache != nil {
		other.syntaxCache = leaf.syntaxCache
	} else {
		other.syntaxCache = &fileSyntaxCache{}
	}
	if leaf.gitDiffCache != nil {
		other.gitDiffCache = leaf.gitDiffCache
	} else {
		other.gitDiffCache = &fileGitDiffCache{}
	}
	return other.viewEditor(cfg)
}

func padEditorBlockLines(rendered string, width, height int, uiANSI compiledUIANSI, padToWidth bool) []string {
	lines := strings.Split(rendered, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	if len(lines) < height {
		var blank string
		if padToWidth {
			if uiANSI.paintBg {
				blank = uiANSI.canvasBg.wrap(strings.Repeat(" ", width))
			} else {
				blank = strings.Repeat(" ", width)
			}
		} else if uiANSI.paintBg {
			blank = uiANSI.canvasBg.wrap(strings.Repeat(" ", width)) + uiANSI.eolClear
		} else {
			blank = uiANSI.eolClear
		}
		for len(lines) < height {
			lines = append(lines, blank)
		}
	}
	return lines
}

// renderSplitNode recursively renders a BSP split subtree into exactly `height`
// lines of visual width `width`. When padRightEdge is true, rows are padded to
// exact width without emitting \x1b[K so they can be stitched beside a vertical divider.
func (m Model) renderSplitNode(
	node *splitNode,
	width, height int,
	hideLeftBorder bool,
	padRightEdge bool,
	paneNumbers map[int]int,
	uiANSI compiledUIANSI,
) []string {
	if node == nil || width <= 0 || height <= 0 {
		return nil
	}

	if node.isLeaf() {
		paneNum := paneNumbers[node.id]
		if paneNum < 1 {
			paneNum = 1
		}
		header := m.renderLeafHeader(paneNum, node, width, node.id == m.activePaneID)
		if !padRightEdge {
			header += uiANSI.eolClear
		}
		if height == 1 {
			return []string{header}
		}
		bodyH := height - 1
		body := padEditorBlockLines(
			m.renderLeafBody(node, width, bodyH, hideLeftBorder, padRightEdge),
			width, bodyH, uiANSI, padRightEdge,
		)
		rows := make([]string, 0, height)
		rows = append(rows, header)
		rows = append(rows, body...)
		return rows
	}

	switch node.layout {
	case SplitVertical:
		leftW := width / 2
		rightW := width - leftW - 1
		if leftW < 1 {
			leftW = 1
		}
		if rightW < 1 {
			rightW = 1
		}
		leftRows := m.renderSplitNode(node.first, leftW, height, hideLeftBorder, true, paneNumbers, uiANSI)
		rightRows := m.renderSplitNode(node.second, rightW, height, true, padRightEdge, paneNumbers, uiANSI)
		div := borderStyle.Render("│")

		rows := make([]string, height)
		for i := 0; i < height; i++ {
			var l, r string
			if i < len(leftRows) {
				l = leftRows[i]
			}
			if i < len(rightRows) {
				r = rightRows[i]
			}
			rows[i] = l + div + r
		}
		return rows

	case SplitHorizontal:
		topH := height / 2
		botH := height - topH - 1
		if topH < 1 {
			topH = 1
		}
		if botH < 1 {
			botH = 1
		}
		topRows := m.renderSplitNode(node.first, width, topH, hideLeftBorder, padRightEdge, paneNumbers, uiANSI)
		botRows := m.renderSplitNode(node.second, width, botH, hideLeftBorder, padRightEdge, paneNumbers, uiANSI)
		hRule := withCanvasBg(lipgloss.NewStyle().Foreground(activePalette.Border)).Render(strings.Repeat("─", width))
		if !padRightEdge {
			hRule += uiANSI.eolClear
		}

		rows := make([]string, 0, height)
		rows = append(rows, topRows...)
		rows = append(rows, hRule)
		rows = append(rows, botRows...)
		if len(rows) > height {
			rows = rows[:height]
		}
		return rows
	}

	return nil
}

// viewEditorSplit renders the recursive split editor tree.
func (m Model) viewEditorSplit(wsHeight int) string {
	mainW := m.mainContentWidth()
	areaH := m.editorAreaHeight(wsHeight)
	if !m.isEditorSplitActive() || mainW < minSplitPaneWidth || areaH < minSplitPaneHeight {
		return m.viewEditor(editorViewConfig{
			width:          mainW,
			height:         areaH,
			showSearchUI:   false,
			hideLeftBorder: m.sidebarWidth() > 0,
		})
	}

	var leaves []*splitNode
	m.splitRoot.collectLeaves(&leaves)
	paneNumbers := make(map[int]int, len(leaves))
	for i, leaf := range leaves {
		paneNumbers[leaf.id] = i + 1
	}

	uiANSI := getCompiledUIANSI()
	rows := m.renderSplitNode(m.splitRoot, mainW, areaH, m.sidebarWidth() > 0, false, paneNumbers, uiANSI)
	return strings.Join(rows, "\n")
}
