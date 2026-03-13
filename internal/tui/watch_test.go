package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	gitclient "github.com/justgook/local-history/internal/git"
	"github.com/justgook/local-history/internal/snapshot"
	"github.com/justgook/local-history/internal/watchsession"
)

type fakeLoader struct {
	commits  []gitclient.Commit
	details  map[string]gitclient.SnapshotDetails
	patches  map[string]string
	logErr   error
	showErr  error
	patchErr error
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
	if item.title != "20s ago" {
		t.Fatalf("expected relative snapshot title, got %q", item.title)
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
				Hash:         "abcdef123456",
				Message:      "snapshot: 2026-03-13T11:59:40Z",
				ChangedFiles: []string{"a.txt", "b.txt"},
				StatSummary:  "2 files changed, 5 insertions(+)",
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
	if model.selectedFile == nil || model.selectedFile.path != "a.txt" {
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
	model.files.SetItems([]list.Item{newFileItem("a.txt")})

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next := updated.(watchModel)
	if next.focus != paneFiles {
		t.Fatalf("expected files focus, got %s", next.focus)
	}
	if next.selectedFile == nil || next.selectedFile.path != "a.txt" {
		t.Fatalf("expected first file selected, got %+v", next.selectedFile)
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
	model.files.SetItems([]list.Item{newFileItem("a.txt"), newFileItem("b.txt")})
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
	if item.title != "25s ago" {
		t.Fatalf("expected refreshed relative time, got %q", item.title)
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
