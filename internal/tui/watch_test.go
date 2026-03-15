package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	gitclient "github.com/justgook/local-history/internal/git"
	"github.com/justgook/local-history/internal/snapshot"
	"github.com/justgook/local-history/internal/watchsession"
)

type fakeLoader struct {
	commits    []gitclient.Commit
	details    map[string]gitclient.SnapshotDetails
	patches    map[string]string
	logErr     error
	showErr    error
	patchErr   error
	convertErr error
}

func (f fakeLoader) Log() ([]gitclient.Commit, error) {
	return f.commits, f.logErr
}

func (f fakeLoader) Show(rev string) (gitclient.SnapshotDetails, error) {
	if f.showErr != nil {
		return gitclient.SnapshotDetails{}, f.showErr
	}
	return f.details[rev], nil
}

func (f fakeLoader) ShowPatch(rev, path string) (string, error) {
	if f.patchErr != nil {
		return "", f.patchErr
	}
	return f.patches[patchCacheKey(rev, path)], nil
}

func (f fakeLoader) ConvertSnapshotToCheckpoint(rev, message string) error {
	return f.convertErr
}

func TestWatchModelAppliesSnapshotCreatedEvent(t *testing.T) {
	model := newWatchModel(nil, nil)
	model.applyEvent(watchsession.Event{
		Type: watchsession.EventSnapshotCreated,
		Result: snapshot.Result{
			CommitMessage:    "snapshot: 2026-03-13T15:22:10Z",
			ChangedFileCount: 3,
		},
	})

	if model.status != "snapshot created: 3 files changed" {
		t.Fatalf("unexpected status: %q", model.status)
	}
	if model.lastDetail != "snapshot: 2026-03-13T15:22:10Z" {
		t.Fatalf("unexpected detail: %q", model.lastDetail)
	}
}

func TestWatchModelQuitKey(t *testing.T) {
	model := newWatchModel(nil, nil)
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatal("expected quit command")
	}
	if _, ok := updated.(watchModel); !ok {
		t.Fatalf("expected watchModel, got %T", updated)
	}
	if msg := cmd(); msg != tea.Quit() {
		t.Fatalf("expected tea.Quit message, got %T", msg)
	}
}

func TestWatchModelLoadsHistoryItems(t *testing.T) {
	now := time.Date(2026, 3, 13, 12, 0, 0, 0, time.UTC)
	model := newWatchModel(nil, nil)
	model.now = func() time.Time { return now }

	commits := []gitclient.Commit{
		{Hash: "abcdef123456", Timestamp: now.Add(-20 * time.Second), Message: "snapshot: 2026-03-13T11:59:40Z"},
		{Hash: "fedcba654321", Timestamp: now.Add(-2 * time.Hour), Message: "checkpoint: before refactor"},
	}

	model.applyHistory(commits, nil)

	if got := len(model.history.Items()); got != 2 {
		t.Fatalf("expected 2 history items, got %d", got)
	}
	item, ok := model.history.Items()[0].(historyItem)
	if !ok {
		t.Fatalf("expected history item, got %T", model.history.Items()[0])
	}
	if item.label != "snapshot 2026-03-13 11:59" {
		t.Fatalf("expected history label, got %q", item.label)
	}
	if item.relative != "20s ago" {
		t.Fatalf("expected relative time, got %q", item.relative)
	}
	if model.selected == nil || model.selected.shortHash != "abcdef1" {
		t.Fatalf("expected first item selected, got %+v", model.selected)
	}
}

func TestWatchModelLoadsFilesForSelectedCommit(t *testing.T) {
	now := time.Date(2026, 3, 13, 12, 0, 0, 0, time.UTC)
	loader := fakeLoader{
		details: map[string]gitclient.SnapshotDetails{
			"abcdef123456": {
				Hash:           "abcdef123456",
				Message:        "snapshot: 2026-03-13T11:59:40Z",
				ChangedFiles:   []string{"a.txt", "b.txt"},
				ChangedEntries: []gitclient.ChangedEntry{{Path: "a.txt", Status: "M"}, {Path: "b.txt", Status: "A"}},
				StatSummary:    "2 files changed, 5 insertions(+)",
			},
		},
		patches: map[string]string{
			patchCacheKey("abcdef123456", "a.txt"): "diff --git a/a.txt b/a.txt\n@@ -1 +1,2 @@\n one\n+two",
		},
	}
	model := newWatchModel(nil, loader)
	model.now = func() time.Time { return now }
	model.applyHistory([]gitclient.Commit{{Hash: "abcdef123456", Timestamp: now.Add(-20 * time.Second), Message: "snapshot: 2026-03-13T11:59:40Z"}}, nil)

	cmds := model.updateSelectionDetail()
	if len(cmds) != 1 {
		t.Fatalf("expected 1 load-details cmd, got %d", len(cmds))
	}
	msg := cmds[0]()
	detailsMsg, ok := msg.(detailsLoadedMsg)
	if !ok {
		t.Fatalf("expected detailsLoadedMsg, got %T", msg)
	}
	model.applyDetails(detailsMsg)

	if got := len(model.files.Items()); got != 2 {
		t.Fatalf("expected 2 file items, got %d", got)
	}
	if model.selectedFile == nil || model.selectedFile.path != "a.txt" || model.selectedFile.status != "M" {
		t.Fatalf("expected first file selected, got %+v", model.selectedFile)
	}
	if model.detailsCache["abcdef123456"].StatSummary == "" {
		t.Fatal("expected details cached")
	}
	cmd := model.updateSelectedFile()
	if cmd == nil {
		t.Fatal("expected patch load command")
	}
	patchMsg, ok := cmd().(patchLoadedMsg)
	if !ok {
		t.Fatalf("expected patchLoadedMsg, got %T", cmd())
	}
	model.applyPatch(patchMsg)
	if model.patchCache[patchCacheKey("abcdef123456", "a.txt")] == "" {
		t.Fatal("expected patch cached")
	}
}

func TestWatchModelEnterMovesFocusToFiles(t *testing.T) {
	model := newWatchModel(nil, nil)
	model.selected = &historyItem{shortHash: "abcdef1", kind: "snapshot"}
	model.files.SetItems([]list.Item{newFileItem("a.txt", "M")})

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next := updated.(watchModel)
	if next.focus != paneFiles {
		t.Fatalf("expected files focus, got %s", next.focus)
	}
	if next.selectedFile == nil || next.selectedFile.path != "a.txt" {
		t.Fatalf("expected first file selected, got %+v", next.selectedFile)
	}
}

func TestFollowLatestDefaultsEnabled(t *testing.T) {
	model := newWatchModel(nil, nil)
	if !model.followLatest {
		t.Fatal("expected follow latest enabled by default")
	}
}

func TestCheckpointModalOpensForSnapshot(t *testing.T) {
	model := newWatchModel(nil, nil)
	model.focus = paneHistory
	model.selected = &historyItem{commit: gitclient.Commit{Hash: "abc"}, kind: "snapshot"}

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	next := updated.(watchModel)
	if !next.checkpointModal {
		t.Fatal("expected checkpoint modal to open")
	}
	if next.checkpointRev != "abc" {
		t.Fatalf("expected checkpoint rev abc, got %q", next.checkpointRev)
	}
	if cmd == nil {
		t.Fatal("expected blink cmd")
	}
}

func TestCheckpointModalEscapeCancels(t *testing.T) {
	model := newWatchModel(nil, nil)
	model.checkpointModal = true
	model.checkpointRev = "abc"
	model.checkpointInput.Focus()

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	next := updated.(watchModel)
	if next.checkpointModal {
		t.Fatal("expected checkpoint modal to close")
	}
}

func TestWatchModelDownKeyFollowsFocusedPanel(t *testing.T) {
	now := time.Date(2026, 3, 13, 12, 0, 0, 0, time.UTC)
	model := newWatchModel(nil, nil)
	model.now = func() time.Time { return now }
	model.applyHistory([]gitclient.Commit{
		{Hash: "first000", Timestamp: now.Add(-20 * time.Second), Message: "snapshot: 2026-03-13T11:59:40Z"},
		{Hash: "second00", Timestamp: now.Add(-10 * time.Second), Message: "snapshot: 2026-03-13T11:59:50Z"},
	}, nil)
	model.files.SetItems([]list.Item{newFileItem("a.txt", "M"), newFileItem("b.txt", "A")})
	model.focus = paneFiles
	model.files.Select(0)
	model.history.Select(0)
	model.selected = &historyItem{commit: gitclient.Commit{Hash: "first000"}, shortHash: "first00", kind: "snapshot"}

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
	next := updated.(watchModel)

	if next.files.Index() != 1 {
		t.Fatalf("expected files index 1, got %d", next.files.Index())
	}
	if next.history.Index() != 0 {
		t.Fatalf("expected history index to stay 0, got %d", next.history.Index())
	}
}

func TestWatchModelRefreshRelativeTimes(t *testing.T) {
	now := time.Date(2026, 3, 13, 12, 0, 0, 0, time.UTC)
	model := newWatchModel(nil, nil)
	model.now = func() time.Time { return now }
	model.applyHistory([]gitclient.Commit{{Hash: "abcdef123456", Timestamp: now.Add(-20 * time.Second), Message: "snapshot: 2026-03-13T11:59:40Z"}}, nil)

	model.refreshRelativeTimes(now.Add(5 * time.Second))

	item, ok := model.history.Items()[0].(historyItem)
	if !ok {
		t.Fatalf("expected history item, got %T", model.history.Items()[0])
	}
	if item.relative != "25s ago" {
		t.Fatalf("expected refreshed relative time, got %q", item.relative)
	}
}

func TestApplyHistoryPreservesSelectionWhenFollowLatestDisabled(t *testing.T) {
	now := time.Date(2026, 3, 13, 12, 0, 0, 0, time.UTC)
	model := newWatchModel(nil, nil)
	model.now = func() time.Time { return now }
	model.followLatest = false
	model.applyHistory([]gitclient.Commit{
		{Hash: "newest", Timestamp: now.Add(-10 * time.Second), Message: "snapshot: 2026-03-13T11:59:50Z"},
		{Hash: "older", Timestamp: now.Add(-20 * time.Second), Message: "snapshot: 2026-03-13T11:59:40Z"},
	}, nil)
	model.history.Select(1)
	model.updateSelectionDetail()

	model.applyHistory([]gitclient.Commit{
		{Hash: "brandnew", Timestamp: now, Message: "snapshot: 2026-03-13T12:00:00Z"},
		{Hash: "newest", Timestamp: now.Add(-10 * time.Second), Message: "snapshot: 2026-03-13T11:59:50Z"},
		{Hash: "older", Timestamp: now.Add(-20 * time.Second), Message: "snapshot: 2026-03-13T11:59:40Z"},
	}, nil)

	if model.selected == nil || model.selected.commit.Hash != "older" {
		t.Fatalf("expected older commit to stay selected, got %+v", model.selected)
	}
	if model.history.Index() != 2 {
		t.Fatalf("expected preserved history index 2, got %d", model.history.Index())
	}
}

func TestApplyHistoryFollowsLatestWhenEnabled(t *testing.T) {
	now := time.Date(2026, 3, 13, 12, 0, 0, 0, time.UTC)
	model := newWatchModel(nil, nil)
	model.now = func() time.Time { return now }
	model.followLatest = true
	model.applyHistory([]gitclient.Commit{
		{Hash: "newest", Timestamp: now.Add(-10 * time.Second), Message: "snapshot: 2026-03-13T11:59:50Z"},
		{Hash: "older", Timestamp: now.Add(-20 * time.Second), Message: "snapshot: 2026-03-13T11:59:40Z"},
	}, nil)
	model.history.Select(1)
	model.updateSelectionDetail()

	model.applyHistory([]gitclient.Commit{
		{Hash: "brandnew", Timestamp: now, Message: "snapshot: 2026-03-13T12:00:00Z"},
		{Hash: "newest", Timestamp: now.Add(-10 * time.Second), Message: "snapshot: 2026-03-13T11:59:50Z"},
		{Hash: "older", Timestamp: now.Add(-20 * time.Second), Message: "snapshot: 2026-03-13T11:59:40Z"},
	}, nil)

	if model.selected == nil || model.selected.commit.Hash != "brandnew" {
		t.Fatalf("expected newest commit selected, got %+v", model.selected)
	}
	if model.history.Index() != 0 {
		t.Fatalf("expected newest history index 0, got %d", model.history.Index())
	}
}

func TestApplyDetailsPreservesSelectedFileOnRefresh(t *testing.T) {
	now := time.Date(2026, 3, 13, 12, 0, 0, 0, time.UTC)
	model := newWatchModel(nil, nil)
	model.now = func() time.Time { return now }
	model.selected = &historyItem{commit: gitclient.Commit{Hash: "abc"}, shortHash: "abc", kind: "snapshot"}
	model.preservedFilePath = "b.txt"

	cmd := model.applyDetails(detailsLoadedMsg{rev: "abc", details: gitclient.SnapshotDetails{ChangedEntries: []gitclient.ChangedEntry{{Path: "a.txt", Status: "M"}, {Path: "b.txt", Status: "A"}}}})
	if cmd == nil {
		// acceptable, no patch loader in nil-loader case
	}
	if model.selectedFile == nil || model.selectedFile.path != "b.txt" {
		t.Fatalf("expected preserved file selection, got %+v", model.selectedFile)
	}
}

func TestStylePatchHighlightsDiffLines(t *testing.T) {
	styled := stylePatch("diff --git a/a.txt b/a.txt\n@@ -1 +1,2 @@\n-line\n+line")
	if !strings.Contains(styled, "diff --git a/a.txt b/a.txt") {
		t.Fatalf("expected diff header in styled output, got %q", styled)
	}
	if !strings.Contains(styled, "+line") {
		t.Fatalf("expected added line in styled output, got %q", styled)
	}
}

func TestRenderHistoryRowTruncatesToSingleLine(t *testing.T) {
	item := historyItem{kind: "checkpoint", label: "checkpoint this is a very long message", relative: "12m ago"}
	rendered := renderHistoryRow(item, false, 20)
	if ansi.StringWidth(rendered) > 20 {
		t.Fatalf("expected truncated width <= 20, got %d for %q", ansi.StringWidth(rendered), rendered)
	}
	if !strings.Contains(rendered, ".. 12m ago") {
		t.Fatalf("expected preserved relative time with short ellipsis, got %q", rendered)
	}
}

func TestFileStyleForStatus(t *testing.T) {
	if fileColorForStatus("A") != "78" {
		t.Fatalf("expected add color 78, got %s", fileColorForStatus("A"))
	}
	if fileColorForStatus("D") != "203" {
		t.Fatalf("expected delete color 203, got %s", fileColorForStatus("D"))
	}
}

func TestHistoryProgressLineShowsPositionAndTotal(t *testing.T) {
	model := newWatchModel(nil, nil)
	model.history.SetItems([]list.Item{
		historyItem{label: "one"},
		historyItem{label: "two"},
		historyItem{label: "three"},
	})
	model.history.Select(1)

	line := model.historyProgressLine()
	if !strings.Contains(line, "2:3") {
		t.Fatalf("expected position summary in progress line, got %q", line)
	}
	if !strings.Contains(line, "█") {
		t.Fatalf("expected scrollbar thumb in progress line, got %q", line)
	}
}

func TestHistoryScrollbarMovesAcrossTrack(t *testing.T) {
	first := historyScrollbar(1, 10, 8)
	last := historyScrollbar(10, 10, 8)
	if !strings.HasPrefix(first, "█") {
		t.Fatalf("expected first thumb at start, got %q", first)
	}
	if !strings.HasSuffix(last, "█") {
		t.Fatalf("expected last thumb at end, got %q", last)
	}
}

func TestCurrentLayoutKeepsCarouselOnSmallTerminal(t *testing.T) {
	model := newWatchModel(nil, nil)
	model.width = 80
	model.height = 18

	l := model.currentLayout()
	if l.windowWidth != 78 {
		t.Fatalf("expected content width 78, got %d", l.windowWidth)
	}
	if l.historyTotal != preferredHistoryWidth || l.filesTotal != preferredFilesWidth {
		t.Fatalf("expected preferred widths on compact terminal, got %+v", l)
	}
	if l.gap != 0 {
		t.Fatalf("expected zero gap on compact terminal, got %+v", l)
	}
	if l.totalWidth <= l.windowWidth {
		t.Fatalf("expected scrolling layout on compact terminal, got %+v", l)
	}
}

func TestCurrentLayoutFitsWideTerminal(t *testing.T) {
	model := newWatchModel(nil, nil)
	model.width = 180
	model.height = 40

	l := model.currentLayout()
	if l.windowWidth != 176 {
		t.Fatalf("expected content width 176, got %d", l.windowWidth)
	}
	if l.totalWidth != l.windowWidth {
		t.Fatalf("expected all panels to fit without scrolling, got %+v", l)
	}
	if l.previewTotal <= preferredPreviewWidth {
		t.Fatalf("expected preview to stretch on wide terminal, got %+v", l)
	}
	if l.gap != 2 {
		t.Fatalf("expected gap 2 on wide terminal, got %+v", l)
	}
}

func TestOffsetForFocusCentersPanel(t *testing.T) {
	model := newWatchModel(nil, nil)
	model.width = 80
	model.height = 30
	l := model.currentLayout()

	model.focus = paneHistory
	historyOffset := model.offsetForFocus(l)
	model.focus = paneFiles
	filesOffset := model.offsetForFocus(l)
	model.focus = panePreview
	previewOffset := model.offsetForFocus(l)

	if !(historyOffset < filesOffset && filesOffset < previewOffset) {
		t.Fatalf("expected offsets to move right across panels, got %d %d %d", historyOffset, filesOffset, previewOffset)
	}
}

func TestPreviewOffsetLeavesNeighborBorderVisible(t *testing.T) {
	model := newWatchModel(nil, nil)
	model.width = 90
	model.height = 30
	l := model.currentLayout()

	model.focus = panePreview
	offset := model.offsetForFocus(l)
	want := model.maxOffset(l)
	if offset != want {
		t.Fatalf("expected preview offset %d, got %d", want, offset)
	}
}

func TestFocusedPanelAlwaysFullyVisibleAcrossWidths(t *testing.T) {
	widths := []int{40, 50, 60, 70, 80, 90, 110, 140, 180}
	foci := []pane{paneHistory, paneFiles, panePreview}

	for _, width := range widths {
		for _, focus := range foci {
			t.Run(fmt.Sprintf("w%d-%s", width, focus), func(t *testing.T) {
				model := newWatchModel(nil, nil)
				model.width = width
				model.height = 30
				model.focus = focus

				l := model.currentLayout()
				offset := model.offsetForFocus(l)
				start, end := focusedPanelBounds(l, focus)

				if offset > start {
					t.Fatalf("focused panel starts before viewport: width=%d focus=%s offset=%d start=%d end=%d layout=%+v", width, focus, offset, start, end, l)
				}
				if end > offset+l.windowWidth {
					t.Fatalf("focused panel ends after viewport: width=%d focus=%s offset=%d start=%d end=%d viewportEnd=%d layout=%+v", width, focus, offset, start, end, offset+l.windowWidth, l)
				}
			})
		}
	}
}

func TestRenderedPreviewPanelEndsAtRightBorder(t *testing.T) {
	model := newWatchModel(nil, nil)
	model.width = 40
	model.height = 20
	model.focus = panePreview
	model.resize()

	l := model.currentLayout()
	historyPanel := panelStyle.Width(l.historyWidth).Height(l.panelHeight).Render("H")
	filesPanel := panelStyle.Width(l.filesWidth).Height(l.panelHeight).Render("F")
	previewPanel := activePanelStyle.Width(l.previewWidth).Height(l.panelHeight).Render("P")
	canvas := lipgloss.JoinHorizontal(lipgloss.Top, historyPanel, strings.Repeat(" ", l.gap), filesPanel, strings.Repeat(" ", l.gap), previewPanel)
	view := cropRenderedBlock(canvas, model.offsetForFocus(l), l.windowWidth)
	lines := strings.Split(view, "\n")
	if len(lines) == 0 {
		t.Fatal("expected rendered lines")
	}
	last := []rune(lines[0])
	if len(last) == 0 {
		t.Fatal("expected rendered content")
	}
	if last[len(last)-1] != '╮' {
		t.Fatalf("expected preview top-right border at viewport edge, got %q in %q", string(last[len(last)-1]), lines[0])
	}
}

func TestAppPaddingCollapsesOnNarrowTerminal(t *testing.T) {
	x, y := appPadding(40)
	if x != 0 || y != 0 {
		t.Fatalf("expected zero app padding on narrow terminal, got x=%d y=%d", x, y)
	}
}

func focusedPanelBounds(l layout, focus pane) (int, int) {
	historyStart := 0
	historyEnd := historyStart + l.historyTotal
	filesStart := historyEnd + l.gap
	filesEnd := filesStart + l.filesTotal
	previewStart := filesEnd + l.gap
	previewEnd := previewStart + l.previewTotal

	switch focus {
	case paneHistory:
		return historyStart, historyEnd
	case paneFiles:
		return filesStart, filesEnd
	case panePreview:
		return previewStart, previewEnd
	default:
		return 0, 0
	}
}

func TestRelativeTime(t *testing.T) {
	now := time.Date(2026, 3, 13, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		then time.Time
		want string
	}{
		{name: "just now", then: now.Add(-1 * time.Second), want: "just now"},
		{name: "seconds", then: now.Add(-20 * time.Second), want: "20s ago"},
		{name: "minutes", then: now.Add(-5 * time.Minute), want: "5m ago"},
		{name: "hours", then: now.Add(-3 * time.Hour), want: "3h ago"},
		{name: "days", then: now.Add(-48 * time.Hour), want: "2d ago"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := relativeTime(tt.then, now); got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}
