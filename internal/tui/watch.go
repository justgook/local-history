package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	gitclient "github.com/justgook/local-history/internal/git"
	"github.com/justgook/local-history/internal/watchsession"
)

var (
	panelStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("62")).
			Padding(0, 1)

	activePanelStyle = panelStyle.Copy().BorderForeground(lipgloss.Color("86"))
	titleStyle       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("229"))
	mutedStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("246"))
	statusStyle      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230"))
	errorStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	footerStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	metaStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("109"))
	accentStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("117"))
	diffAddStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("78"))
	diffRemoveStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	diffHunkStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("117")).Bold(true)
	diffMetaStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
)

type historyLoader interface {
	Log() ([]gitclient.Commit, error)
	Show(rev string) (gitclient.SnapshotDetails, error)
	ShowPatch(rev, filePath string) (string, error)
}

type pane string

const (
	paneHistory pane = "history"
	paneFiles   pane = "files"
	panePreview pane = "preview"
)

type watchEventMsg struct{ event watchsession.Event }

type historyLoadedMsg struct {
	commits []gitclient.Commit
	err     error
}

type detailsLoadedMsg struct {
	rev     string
	details gitclient.SnapshotDetails
	err     error
}

type patchLoadedMsg struct {
	rev   string
	path  string
	patch string
	err   error
}

type clockTickMsg time.Time
type animationTickMsg struct{}
type sessionClosedMsg struct{}

type watchKeyMap struct {
	Quit  key.Binding
	Up    key.Binding
	Down  key.Binding
	Top   key.Binding
	End   key.Binding
	Enter key.Binding
	Back  key.Binding
}

func (k watchKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Up, k.Down, k.Enter, k.Back, k.Quit}
}

func (k watchKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{{k.Up, k.Down, k.Top, k.End, k.Enter, k.Back, k.Quit}}
}

type historyItem struct {
	commit      gitclient.Commit
	relative    string
	kind        string
	shortHash   string
	title       string
	description string
}

func newHistoryItem(commit gitclient.Commit, now time.Time) historyItem {
	kind := "snapshot"
	title := commit.Message
	if strings.HasPrefix(commit.Message, "checkpoint: ") {
		kind = "checkpoint"
		title = strings.TrimPrefix(commit.Message, "checkpoint: ")
	} else if strings.HasPrefix(commit.Message, "snapshot: ") {
		title = relativeTime(commit.Timestamp, now)
	}

	return historyItem{
		commit:      commit,
		relative:    relativeTime(commit.Timestamp, now),
		kind:        kind,
		shortHash:   shortHash(commit.Hash),
		title:       title,
		description: fmt.Sprintf("%s %s", kind, commit.Timestamp.UTC().Format("2006-01-02 15:04:05Z")),
	}
}

func (i historyItem) Title() string       { return i.title }
func (i historyItem) Description() string { return i.description }
func (i historyItem) FilterValue() string { return i.commit.Hash + " " + i.commit.Message }

type fileItem struct {
	path        string
	description string
}

func newFileItem(path string) fileItem {
	return fileItem{path: path, description: "changed file"}
}

func (i fileItem) Title() string       { return i.path }
func (i fileItem) Description() string { return i.description }
func (i fileItem) FilterValue() string { return i.path }

type layout struct {
	windowWidth  int
	historyTotal int
	filesTotal   int
	previewTotal int
	historyWidth int
	filesWidth   int
	previewWidth int
	panelHeight  int
	contentWidth int
	gap          int
	totalWidth   int
}

const (
	preferredHistoryWidth = 34
	preferredFilesWidth   = 42
	preferredPreviewWidth = 72
	panelBorderWidth      = 2
	panelInnerPadding     = 2
)

type watchModel struct {
	width          int
	height         int
	status         string
	lastError      string
	lastDetail     string
	historyErr     string
	filesErr       string
	patchErr       string
	loadingFiles   bool
	loadingPatch   bool
	help           help.Model
	keys           watchKeyMap
	events         <-chan watchsession.Event
	history        list.Model
	files          list.Model
	preview        viewport.Model
	historyLoader  historyLoader
	now            func() time.Time
	focus          pane
	selected       *historyItem
	selectedFile   *fileItem
	detailsCache   map[string]gitclient.SnapshotDetails
	patchCache     map[string]string
	historyCommits []gitclient.Commit
	currentOffset  int
	targetOffset   int
}

func RunWatch(ctx context.Context, session *watchsession.Session, loader historyLoader) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	runErr := make(chan error, 1)
	go func() { runErr <- session.Run(ctx) }()

	program := tea.NewProgram(newWatchModel(session.Events(), loader), tea.WithAltScreen())
	_, err := program.Run()
	cancel()
	sessionErr := <-runErr

	if err != nil {
		return err
	}
	if sessionErr != nil && !errors.Is(sessionErr, context.Canceled) {
		return sessionErr
	}
	return nil
}

func newWatchModel(events <-chan watchsession.Event, loader historyLoader) watchModel {
	keys := watchKeyMap{
		Quit:  key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		Up:    key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("up/k", "move")),
		Down:  key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("down/j", "move")),
		Top:   key.NewBinding(key.WithKeys("g", "home"), key.WithHelp("g", "top")),
		End:   key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G", "bottom")),
		Enter: key.NewBinding(key.WithKeys("enter", "l", "right"), key.WithHelp("enter", "deeper")),
		Back:  key.NewBinding(key.WithKeys("h", "left", "esc"), key.WithHelp("esc", "back")),
	}

	h := help.New()
	h.ShowAll = false

	historyList := list.New([]list.Item{}, list.NewDefaultDelegate(), 0, 0)
	historyList.Title = "History"
	historyList.SetShowHelp(false)
	historyList.SetFilteringEnabled(false)
	historyList.SetShowStatusBar(false)
	historyList.SetShowPagination(false)
	historyList.Styles.Title = titleStyle
	historyList.Styles.NoItems = mutedStyle

	filesList := list.New([]list.Item{}, list.NewDefaultDelegate(), 0, 0)
	filesList.Title = "Files"
	filesList.SetShowHelp(false)
	filesList.SetFilteringEnabled(false)
	filesList.SetShowStatusBar(false)
	filesList.SetShowPagination(false)
	filesList.Styles.Title = titleStyle
	filesList.Styles.NoItems = mutedStyle

	previewViewport := viewport.New(0, 0)
	previewViewport.SetContent(mutedStyle.Render("Select a file to preview its diff."))

	return watchModel{
		status:        "starting watch UI...",
		lastDetail:    "Waiting for watch session and history data.",
		help:          h,
		keys:          keys,
		events:        events,
		history:       historyList,
		files:         filesList,
		preview:       previewViewport,
		historyLoader: loader,
		now:           time.Now,
		focus:         paneHistory,
		detailsCache:  map[string]gitclient.SnapshotDetails{},
		patchCache:    map[string]string{},
	}
}

func (m watchModel) Init() tea.Cmd {
	return tea.Batch(waitForWatchEvent(m.events), loadHistoryCmd(m.historyLoader), tickClockCmd())
}

func (m watchModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resize()
		return m, nil
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit
		case key.Matches(msg, m.keys.Enter):
			switch m.focus {
			case paneHistory:
				if m.selected != nil {
					m.focus = paneFiles
					cmds = append(cmds, m.startAnimation()...)
					if m.selectedFile == nil && len(m.files.Items()) > 0 {
						m.files.Select(0)
						if cmd := m.updateSelectedFile(); cmd != nil {
							cmds = append(cmds, cmd)
						}
					}
					return m, tea.Batch(cmds...)
				}
			case paneFiles:
				if m.selectedFile != nil {
					m.focus = panePreview
					cmds = append(cmds, m.startAnimation()...)
					return m, tea.Batch(cmds...)
				}
			}
		case key.Matches(msg, m.keys.Back):
			switch m.focus {
			case panePreview:
				m.focus = paneFiles
				cmds = append(cmds, m.startAnimation()...)
				return m, tea.Batch(cmds...)
			case paneFiles:
				m.focus = paneHistory
				cmds = append(cmds, m.startAnimation()...)
				return m, tea.Batch(cmds...)
			}
		}
	case watchEventMsg:
		m.applyEvent(msg.event)
		if msg.event.Type == watchsession.EventSnapshotCreated {
			cmds = append(cmds, loadHistoryCmd(m.historyLoader))
		}
		if msg.event.Type == watchsession.EventWatchError {
			return m, tea.Quit
		}
		cmds = append(cmds, waitForWatchEvent(m.events))
	case historyLoadedMsg:
		cmds = append(cmds, m.applyHistory(msg.commits, msg.err)...)
	case detailsLoadedMsg:
		if cmd := m.applyDetails(msg); cmd != nil {
			cmds = append(cmds, cmd)
		}
	case patchLoadedMsg:
		m.applyPatch(msg)
	case clockTickMsg:
		m.refreshRelativeTimes(time.Time(msg))
		cmds = append(cmds, tickClockCmd())
	case animationTickMsg:
		if m.stepAnimation() {
			cmds = append(cmds, animatePanelsCmd())
		}
	case sessionClosedMsg:
		m.status = "watch session ended"
		return m, tea.Quit
	}

	cmds = append(cmds, m.updateFocusedPanels(msg)...)
	return m, tea.Batch(cmds...)
}

func (m *watchModel) updateFocusedPanels(msg tea.Msg) []tea.Cmd {
	var cmds []tea.Cmd
	_, isKeyMsg := msg.(tea.KeyMsg)

	if !isKeyMsg || m.focus == paneHistory {
		previousHash := m.selectedHash()
		updatedHistory, historyCmd := m.history.Update(msg)
		m.history = updatedHistory
		if historyCmd != nil {
			cmds = append(cmds, historyCmd)
		}
		if m.selectedHash() != previousHash {
			cmds = append(cmds, m.updateSelectionDetail()...)
		}
	}

	if !isKeyMsg || m.focus == paneFiles {
		previousFile := m.selectedFilePath()
		updatedFiles, filesCmd := m.files.Update(msg)
		m.files = updatedFiles
		if filesCmd != nil {
			cmds = append(cmds, filesCmd)
		}
		if m.selectedFilePath() != previousFile {
			if cmd := m.updateSelectedFile(); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
	}

	if !isKeyMsg || m.focus == panePreview {
		updatedPreview, previewCmd := m.preview.Update(msg)
		m.preview = updatedPreview
		if previewCmd != nil {
			cmds = append(cmds, previewCmd)
		}
	}

	return cmds
}

func (m *watchModel) applyHistory(commits []gitclient.Commit, err error) []tea.Cmd {
	if err != nil {
		m.historyErr = err.Error()
		m.history.SetItems(nil)
		return nil
	}

	previousHash := m.selectedHash()
	items := make([]list.Item, 0, len(commits))
	for _, commit := range commits {
		items = append(items, newHistoryItem(commit, m.now()))
	}
	m.historyCommits = append([]gitclient.Commit(nil), commits...)
	m.historyErr = ""
	m.history.SetItems(items)
	if len(items) == 0 {
		m.selected = nil
		m.files.SetItems(nil)
		m.selectedFile = nil
		m.preview.SetContent(mutedStyle.Render("Select a file to preview its diff."))
		return nil
	}

	index := 0
	if previousHash != "" {
		for i, item := range items {
			candidate := item.(historyItem)
			if candidate.commit.Hash == previousHash {
				index = i
				break
			}
		}
	}
	m.history.Select(index)
	cmds := m.updateSelectionDetail()
	cmds = append(cmds, m.startAnimation()...)
	return cmds
}

func (m *watchModel) applyDetails(msg detailsLoadedMsg) tea.Cmd {
	if m.selected == nil || m.selected.commit.Hash != msg.rev {
		return nil
	}
	if msg.err != nil {
		m.filesErr = msg.err.Error()
		m.loadingFiles = false
		m.files.SetItems(nil)
		m.selectedFile = nil
		m.preview.SetContent(errorStyle.Render("file list failed: " + m.filesErr))
		return nil
	}

	m.loadingFiles = false
	m.filesErr = ""
	m.detailsCache[msg.rev] = msg.details

	items := make([]list.Item, 0, len(msg.details.ChangedFiles))
	for _, path := range msg.details.ChangedFiles {
		items = append(items, newFileItem(path))
	}
	m.files.SetItems(items)
	if len(items) == 0 {
		m.selectedFile = nil
		m.preview.SetContent(mutedStyle.Render("No diff to preview for this history item."))
		return nil
	}
	m.files.Select(0)
	cmd := m.updateSelectedFile()
	if m.historyErr == "" && msg.details.StatSummary != "" {
		m.lastDetail = fmt.Sprintf("Selected %s with %s.", m.selected.shortHash, msg.details.StatSummary)
	}
	return cmd
}

func (m *watchModel) applyPatch(msg patchLoadedMsg) {
	if m.selected == nil || m.selectedFile == nil {
		return
	}
	if m.selected.commit.Hash != msg.rev || m.selectedFile.path != msg.path {
		return
	}

	m.loadingPatch = false
	if msg.err != nil {
		m.patchErr = msg.err.Error()
		m.preview.SetContent(errorStyle.Render("diff load failed: " + m.patchErr))
		return
	}

	m.patchErr = ""
	m.patchCache[patchCacheKey(msg.rev, msg.path)] = msg.patch
	content := msg.patch
	if strings.TrimSpace(content) == "" {
		content = "no diff for selected file"
	}
	m.preview.SetContent(stylePatch(content))
	m.preview.GotoTop()
}

func (m *watchModel) refreshRelativeTimes(now time.Time) {
	if len(m.historyCommits) == 0 {
		return
	}

	selectedHash := m.selectedHash()
	items := make([]list.Item, 0, len(m.historyCommits))
	selectedIndex := 0
	for i, commit := range m.historyCommits {
		item := newHistoryItem(commit, now)
		items = append(items, item)
		if commit.Hash == selectedHash {
			selectedIndex = i
		}
	}
	m.history.SetItems(items)
	m.history.Select(selectedIndex)
	if item, ok := m.history.SelectedItem().(historyItem); ok {
		m.selected = &item
	}
}

func (m *watchModel) applyEvent(event watchsession.Event) {
	switch event.Type {
	case watchsession.EventWatching:
		m.status = "watching project..."
		m.lastDetail = "Live local history is active. Use the left panel to browse snapshots and checkpoints."
		m.lastError = ""
	case watchsession.EventChangeDetected:
		m.status = "change detected"
		m.lastDetail = fmt.Sprintf("Detected %s on %s. Waiting for debounce window before snapshotting.", fallback(event.Op, "change"), fallback(event.Path, "project"))
	case watchsession.EventSnapshotStart:
		m.status = "creating snapshot..."
		m.lastDetail = "Snapshot service is staging and checking project changes."
	case watchsession.EventSnapshotCreated:
		m.status = fmt.Sprintf("snapshot created: %d files changed", event.Result.ChangedFileCount)
		m.lastDetail = fallback(event.Result.CommitMessage, "Snapshot committed to .history.")
		m.lastError = ""
	case watchsession.EventSnapshotSkipped:
		m.status = "no changes to snapshot"
		m.lastDetail = "Watch mode stayed active, but the settled project state matched the latest history entry."
	case watchsession.EventSnapshotFailed:
		m.status = "snapshot failed"
		m.lastError = fmt.Sprintf("watch snapshot failed: %v", event.Err)
		m.lastDetail = "Watch mode keeps running so a later change can still snapshot successfully."
	case watchsession.EventWatchError:
		m.status = "watch failed"
		m.lastError = fmt.Sprintf("watch error: %v", event.Err)
		m.lastDetail = "The watch session ended because the filesystem watcher returned a fatal error."
	}
}

func (m *watchModel) updateSelectionDetail() []tea.Cmd {
	item, ok := m.history.SelectedItem().(historyItem)
	if !ok {
		m.selected = nil
		m.files.SetItems(nil)
		m.selectedFile = nil
		m.preview.SetContent(mutedStyle.Render("Select a file to preview its diff."))
		return nil
	}

	m.selected = &item
	m.selectedFile = nil
	m.files.SetItems(nil)
	m.files.Select(0)
	m.preview.SetContent(mutedStyle.Render("Loading changed files..."))
	m.preview.GotoTop()
	m.loadingFiles = true
	m.loadingPatch = false
	m.filesErr = ""
	m.patchErr = ""
	if m.historyErr == "" {
		m.lastDetail = fmt.Sprintf("Selected %s %s from %s.", item.kind, item.shortHash, item.relative)
	}
	if details, ok := m.detailsCache[item.commit.Hash]; ok {
		return []tea.Cmd{func() tea.Msg { return detailsLoadedMsg{rev: item.commit.Hash, details: details} }}
	}
	return []tea.Cmd{loadDetailsCmd(m.historyLoader, item.commit.Hash)}
}

func (m *watchModel) updateSelectedFile() tea.Cmd {
	item, ok := m.files.SelectedItem().(fileItem)
	if !ok {
		m.selectedFile = nil
		m.preview.SetContent(mutedStyle.Render("Select a file to preview its diff."))
		return nil
	}

	m.selectedFile = &item
	m.loadingPatch = true
	m.patchErr = ""
	m.preview.SetContent(mutedStyle.Render("Loading file diff..."))
	m.preview.GotoTop()
	if m.selected != nil {
		m.lastDetail = fmt.Sprintf("Selected file %s from %s %s.", item.path, m.selected.kind, m.selected.shortHash)
		key := patchCacheKey(m.selected.commit.Hash, item.path)
		if patch, ok := m.patchCache[key]; ok {
			return func() tea.Msg { return patchLoadedMsg{rev: m.selected.commit.Hash, path: item.path, patch: patch} }
		}
		return loadPatchCmd(m.historyLoader, m.selected.commit.Hash, item.path)
	}
	return nil
}

func (m watchModel) View() string {
	if m.width == 0 || m.height == 0 {
		return "starting watch UI..."
	}

	l := m.currentLayout()
	appStyle := appContainerStyle(m.width)

	historyStyle := panelStyle
	filesStyle := panelStyle
	previewStyle := panelStyle
	if m.focus == paneHistory {
		historyStyle = activePanelStyle
	}
	if m.focus == paneFiles {
		filesStyle = activePanelStyle
	}
	if m.focus == panePreview {
		previewStyle = activePanelStyle
	}

	historyPanel := historyStyle.Width(l.historyWidth).Height(l.panelHeight).Render(m.renderHistoryPanel())
	filesPanel := filesStyle.Width(l.filesWidth).Height(l.panelHeight).Render(m.renderFilesPanel())
	previewPanel := previewStyle.Width(l.previewWidth).Height(l.panelHeight).Render(m.renderPreviewPanel())
	spacer := strings.Repeat(" ", l.gap)
	canvas := lipgloss.JoinHorizontal(lipgloss.Top, historyPanel, spacer, filesPanel, spacer, previewPanel)
	panels := cropRenderedBlock(canvas, m.currentOffset, l.windowWidth)
	footer := footerStyle.Render(m.help.View(m.keys))

	return appStyle.Render(lipgloss.JoinVertical(lipgloss.Left, panels, "", footer))
}

func (m *watchModel) resize() {
	l := m.currentLayout()
	m.history.SetSize(max(l.historyWidth-panelInnerPadding, 8), max(l.panelHeight-4, 3))
	m.files.SetSize(max(l.filesWidth-panelInnerPadding, 8), max(l.panelHeight-5, 3))
	m.preview.Width = max(l.previewWidth-panelInnerPadding, 8)
	m.preview.Height = max(l.panelHeight-9, 3)
	m.targetOffset = m.offsetForFocus(l)
	if m.currentOffset == 0 || m.currentOffset > m.maxOffset(l) {
		m.currentOffset = m.targetOffset
	}
}

func (m watchModel) currentLayout() layout {
	paddingX, paddingY := appPadding(m.width)
	contentWidth := max(m.width-(paddingX*2), 16)
	contentHeight := max(m.height-((paddingY*2)+3), 8)
	gap := 0
	switch {
	case contentWidth >= 140:
		gap = 2
	case contentWidth >= 100:
		gap = 1
	}

	historyTotal := min(preferredHistoryWidth, max(contentWidth-1, panelBorderWidth+panelInnerPadding+8))
	filesTotal := min(preferredFilesWidth, max(contentWidth-2, panelBorderWidth+panelInnerPadding+8))
	previewTotal := min(preferredPreviewWidth, max(contentWidth-1, panelBorderWidth+panelInnerPadding+8))

	preferredTotal := historyTotal + filesTotal + previewTotal + (gap * 2)
	if preferredTotal <= contentWidth {
		previewTotal += contentWidth - preferredTotal
	}

	historyWidth := max(historyTotal-panelBorderWidth, 8)
	filesWidth := max(filesTotal-panelBorderWidth, 8)
	previewWidth := max(previewTotal-panelBorderWidth, 8)

	panelHeight := max(contentHeight-2, 6)
	totalWidth := historyTotal + filesTotal + previewTotal + (gap * 2)
	return layout{
		windowWidth:  contentWidth,
		historyTotal: historyTotal,
		filesTotal:   filesTotal,
		previewTotal: previewTotal,
		historyWidth: historyWidth,
		filesWidth:   filesWidth,
		previewWidth: previewWidth,
		panelHeight:  panelHeight,
		contentWidth: contentWidth,
		gap:          gap,
		totalWidth:   totalWidth,
	}
}

func (m watchModel) offsetForFocus(l layout) int {
	if l.totalWidth <= l.windowWidth {
		return 0
	}

	filesStart := l.historyTotal + l.gap
	filesEnd := filesStart + l.filesTotal
	previewStart := filesStart + l.filesTotal + l.gap
	previewEnd := previewStart + l.previewTotal
	window := l.windowWidth

	switch m.focus {
	case paneHistory:
		return 0
	case paneFiles:
		minOffset := max(filesEnd-window, 0)
		maxOffset := min(filesStart, m.maxOffset(l))
		if maxOffset < minOffset {
			maxOffset = minOffset
		}
		centerOffset := filesStart + (l.filesWidth / 2) - (window / 2)
		return clamp(centerOffset, minOffset, maxOffset)
	case panePreview:
		minOffset := max(previewEnd-window, 0)
		maxOffset := min(previewStart, m.maxOffset(l))
		if maxOffset < minOffset {
			maxOffset = minOffset
		}
		return maxOffset
	}
	return 0
}

func (m watchModel) maxOffset(l layout) int {
	return max(l.totalWidth-l.windowWidth, 0)
}

func (m *watchModel) startAnimation() []tea.Cmd {
	l := m.currentLayout()
	m.targetOffset = m.offsetForFocus(l)
	if m.currentOffset == m.targetOffset {
		return nil
	}
	return []tea.Cmd{animatePanelsCmd()}
}

func (m *watchModel) stepAnimation() bool {
	if m.currentOffset == m.targetOffset {
		return false
	}
	delta := m.targetOffset - m.currentOffset
	step := max(abs(delta)/3, 1)
	if delta < 0 {
		step = -step
	}
	next := m.currentOffset + step
	if (step > 0 && next > m.targetOffset) || (step < 0 && next < m.targetOffset) {
		next = m.targetOffset
	}
	m.currentOffset = next
	return m.currentOffset != m.targetOffset
}

func (m watchModel) renderHistoryPanel() string {
	parts := []string{titleStyle.Render("History")}
	if m.historyErr != "" {
		parts = append(parts, "", errorStyle.Render("history load failed: "+m.historyErr))
	}
	parts = append(parts, "")
	parts = append(parts, m.history.View())
	return strings.Join(parts, "\n")
}

func (m watchModel) renderFilesPanel() string {
	lines := []string{titleStyle.Render("Files")}
	if m.selected == nil {
		lines = append(lines, "", "Select a history entry on the left.", mutedStyle.Render("Entering a history item reveals its changed files here."))
		return strings.Join(lines, "\n")
	}

	lines = append(lines, "", fmt.Sprintf("%s %s", strings.Title(m.selected.kind), m.selected.shortHash), metaStyle.Render(m.selected.relative))
	if m.loadingFiles {
		lines = append(lines, "", mutedStyle.Render("Loading changed files..."))
		return strings.Join(lines, "\n")
	}
	if m.filesErr != "" {
		lines = append(lines, "", errorStyle.Render("file list failed: "+m.filesErr))
		return strings.Join(lines, "\n")
	}
	if len(m.files.Items()) == 0 {
		lines = append(lines, "", mutedStyle.Render("No changed files for this history item."))
		return strings.Join(lines, "\n")
	}
	lines = append(lines, "", m.files.View())
	return strings.Join(lines, "\n")
}

func (m watchModel) renderPreviewPanel() string {
	lines := []string{titleStyle.Render("Preview"), "", statusStyle.Render(m.status), ""}
	if m.selected != nil {
		lines = append(lines, metaStyle.Render(fmt.Sprintf("selected: %s %s", m.selected.kind, m.selected.shortHash)))
	}
	if m.selectedFile != nil {
		lines = append(lines, accentStyle.Render("file: "+m.selectedFile.path))
	}
	if m.selected != nil {
		if details, ok := m.detailsCache[m.selected.commit.Hash]; ok && details.StatSummary != "" {
			lines = append(lines, metaStyle.Render(details.StatSummary))
		}
	}
	if m.lastError != "" {
		lines = append(lines, "", errorStyle.Render(m.lastError))
	}
	if m.patchErr != "" {
		lines = append(lines, "", errorStyle.Render("diff load failed: "+m.patchErr))
	}
	lines = append(lines, "", m.preview.View())
	return strings.Join(lines, "\n")
}

func (m watchModel) selectedHash() string {
	item, ok := m.history.SelectedItem().(historyItem)
	if !ok {
		return ""
	}
	return item.commit.Hash
}

func (m watchModel) selectedFilePath() string {
	item, ok := m.files.SelectedItem().(fileItem)
	if !ok {
		return ""
	}
	return item.path
}

func loadHistoryCmd(loader historyLoader) tea.Cmd {
	return func() tea.Msg {
		if loader == nil {
			return historyLoadedMsg{}
		}
		commits, err := loader.Log()
		return historyLoadedMsg{commits: commits, err: err}
	}
}

func loadDetailsCmd(loader historyLoader, rev string) tea.Cmd {
	return func() tea.Msg {
		if loader == nil || strings.TrimSpace(rev) == "" {
			return detailsLoadedMsg{rev: rev}
		}
		details, err := loader.Show(rev)
		return detailsLoadedMsg{rev: rev, details: details, err: err}
	}
}

func loadPatchCmd(loader historyLoader, rev, path string) tea.Cmd {
	return func() tea.Msg {
		if loader == nil || strings.TrimSpace(rev) == "" || strings.TrimSpace(path) == "" {
			return patchLoadedMsg{rev: rev, path: path}
		}
		patch, err := loader.ShowPatch(rev, path)
		return patchLoadedMsg{rev: rev, path: path, patch: patch, err: err}
	}
}

func tickClockCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return clockTickMsg(t) })
}

func animatePanelsCmd() tea.Cmd {
	return tea.Tick(24*time.Millisecond, func(time.Time) tea.Msg { return animationTickMsg{} })
}

func waitForWatchEvent(events <-chan watchsession.Event) tea.Cmd {
	return func() tea.Msg {
		event, ok := <-events
		if !ok {
			return sessionClosedMsg{}
		}
		return watchEventMsg{event: event}
	}
}

func fallback(value, defaultValue string) string {
	if strings.TrimSpace(value) == "" {
		return defaultValue
	}
	return value
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func clamp(v, low, high int) int {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}

func shortHash(hash string) string {
	if len(hash) <= 7 {
		return hash
	}
	return hash[:7]
}

func patchCacheKey(rev, path string) string {
	return rev + "\x00" + path
}

func stylePatch(patch string) string {
	if strings.TrimSpace(patch) == "" {
		return mutedStyle.Render("no diff for selected file")
	}

	lines := strings.Split(patch, "\n")
	styled := make([]string, 0, len(lines))
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "diff --git") || strings.HasPrefix(line, "index "):
			styled = append(styled, diffMetaStyle.Render(line))
		case strings.HasPrefix(line, "@@"):
			styled = append(styled, diffHunkStyle.Render(line))
		case strings.HasPrefix(line, "+"):
			styled = append(styled, diffAddStyle.Render(line))
		case strings.HasPrefix(line, "-"):
			styled = append(styled, diffRemoveStyle.Render(line))
		default:
			styled = append(styled, line)
		}
	}
	return strings.Join(styled, "\n")
}

func cropRenderedBlock(block string, left, width int) string {
	if width <= 0 {
		return ""
	}
	lines := strings.Split(block, "\n")
	cut := make([]string, 0, len(lines))
	for _, line := range lines {
		segment := ansi.Cut(line, left, left+width)
		cut = append(cut, lipgloss.NewStyle().Width(width).Render(segment))
	}
	return strings.Join(cut, "\n")
}

func appContainerStyle(width int) lipgloss.Style {
	paddingX, paddingY := appPadding(width)
	return lipgloss.NewStyle().Padding(paddingY, paddingX)
}

func appPadding(width int) (x, y int) {
	switch {
	case width < 50:
		return 0, 0
	case width < 90:
		return 1, 1
	default:
		return 2, 1
	}
}

func relativeTime(then, now time.Time) string {
	if now.Before(then) {
		now = then
	}
	d := now.Sub(then)
	switch {
	case d < time.Minute:
		seconds := int(d / time.Second)
		if seconds <= 1 {
			return "just now"
		}
		return fmt.Sprintf("%ds ago", seconds)
	case d < time.Hour:
		minutes := int(d / time.Minute)
		return fmt.Sprintf("%dm ago", minutes)
	case d < 24*time.Hour:
		hours := int(d / time.Hour)
		return fmt.Sprintf("%dh ago", hours)
	case d < 7*24*time.Hour:
		days := int(d / (24 * time.Hour))
		return fmt.Sprintf("%dd ago", days)
	case d < 30*24*time.Hour:
		weeks := int(d / (7 * 24 * time.Hour))
		return fmt.Sprintf("%dw ago", weeks)
	case d < 365*24*time.Hour:
		months := int(d / (30 * 24 * time.Hour))
		return fmt.Sprintf("%dmo ago", months)
	default:
		years := int(d / (365 * 24 * time.Hour))
		return fmt.Sprintf("%dy ago", years)
	}
}
