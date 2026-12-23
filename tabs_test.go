package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func writeTabFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTabsSwitchPreservesDocumentStateAndClosesToEmpty(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	firstPath := writeTabFile(t, dir, "first.txt", strings.Repeat("first line\n", 150))
	secondPath := writeTabFile(t, dir, "second.txt", "second")
	a := newApp()
	tt := ui.NewTester(a.view, 1400, 760)

	a.openPath(firstPath)
	finishTask(t, a, tt)
	first := a.doc.Peek()
	if len(a.documents.Peek()) != 1 || tt.HasText("关闭 first.txt") {
		t.Fatalf("single file should have no tab bar: %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Type("changed")
	first.state.GoTo(editor.Pos{Line: 30, Col: 2})
	first.state.SetScrollY(300)
	tt.Frame()
	cursor, scroll := first.state.CursorPos(), first.state.ScrollY()
	if scroll == 0 {
		t.Fatal("test document did not scroll")
	}

	a.openPath(secondPath)
	finishTask(t, a, tt)
	second := a.doc.Peek()
	if second == first || len(a.documents.Peek()) != 2 || !tt.HasText("关闭 first.txt") {
		t.Fatalf("second file did not create tabs: %q", tt.Texts())
	}
	if second.editable.Peek() || !first.editable.Peek() {
		t.Fatal("editing mode was not kept per document")
	}
	if err := tt.Click("first.txt •"); err != nil {
		t.Fatal(err)
	}
	if a.doc.Peek() != first || first.state.CursorPos() != cursor || first.state.ScrollY() != scroll {
		t.Fatalf("switch lost document state: cursor %v, scroll %v (want %v, %v)",
			first.state.CursorPos(), first.state.ScrollY(), cursor, scroll)
	}
	if !tt.HasText("first.txt •") {
		t.Fatalf("dirty tab not marked: %q", tt.Texts())
	}
	first.state.Run(editor.Undo)
	tt.Frame()
	if strings.HasPrefix(first.state.Buffer.String(), "changed") {
		t.Fatal("undo history was lost on switching tabs")
	}

	tt.Key(ui.Ctrl, ui.KeyTab)
	if a.doc.Peek() != second {
		t.Fatal("Ctrl+Tab did not switch to the next file")
	}
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if a.doc.Peek() != first || len(a.documents.Peek()) != 1 || tt.HasText("关闭 first.txt") {
		t.Fatalf("closing second file did not hide tabs: %q", tt.Texts())
	}
	first.state.Buffer.Edit(editor.Edit{Text: "last edit"})
	tt.Frame()
	apptest.AnswerMessage(mygo.MessageResult{Button: 2})
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if a.doc.Peek() != first || !first.modified() || len(a.documents.Peek()) != 1 {
		t.Fatal("cancelling close of the last file lost its edits")
	}
	apptest.AnswerMessage(mygo.MessageResult{Button: 1})
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if len(a.documents.Peek()) != 0 || a.doc.Peek().path != "" || !tt.HasText("打开或拖入") {
		t.Fatalf("closing the last file did not leave an empty window: %q", tt.Texts())
	}
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Errorf("untracked reactive reads: %v", reads)
	}
}

func TestTypingAfterTabClickReachesEditor(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	firstPath := writeTabFile(t, dir, "first.txt", "first")
	secondPath := writeTabFile(t, dir, "second.txt", "second")
	a := newApp()
	tt := ui.NewTester(a.view, 1400, 760)
	a.openPath(firstPath)
	finishTask(t, a, tt)
	tt.Key(ui.Cmd, ui.KeyE)
	a.openPath(secondPath)
	finishTask(t, a, tt)
	tt.Key(ui.Cmd, ui.KeyE)

	if err := tt.Click("first.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Type("A")
	tt.Frame()
	if got := a.doc.Peek().state.Buffer.String(); got != "Afirst" {
		t.Fatalf("typing after clicking a tab went elsewhere: %q", got)
	}
	if err := tt.Click("second.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Type("B")
	tt.Frame()
	if got := a.doc.Peek().state.Buffer.String(); got != "Bsecond" {
		t.Fatalf("typing after clicking the other tab went elsewhere: %q", got)
	}
}

func TestOpenManyDeduplicatesAndKeepsUntitledEdits(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	first := writeTabFile(t, dir, "a.txt", "a")
	second := writeTabFile(t, dir, "b.txt", "b")
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(first, link); err != nil {
		t.Skip(err)
	}
	a := newApp()
	tt := ui.NewTester(a.view, 1400, 760)
	untitled := a.doc.Peek()
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Type("unsaved")
	a.openPaths([]string{first, second, link})
	finishTask(t, a, tt)
	if len(a.documents.Peek()) != 3 || a.documents.Peek()[0] != untitled ||
		untitled.state.Buffer.String() != "unsaved" || a.doc.Peek().path != first {
		t.Fatalf("open queue, unsaved document or symlink deduplication failed: %+v", a.documents.Peek())
	}
	if len(apptest.Dialogs()) != 0 {
		t.Fatal("opening new tabs should not ask to discard current edits")
	}
}

func TestCloseTabsAndWindowConfirmTheCorrectDocuments(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	firstPath := writeTabFile(t, dir, "first.txt", "first")
	secondPath := writeTabFile(t, dir, "second.txt", "second")
	a := newApp()
	tt := ui.NewTester(a.view, 1400, 760)
	a.openPaths([]string{firstPath, secondPath})
	finishTask(t, a, tt)
	first, second := a.documents.Peek()[0], a.documents.Peek()[1]
	first.state.Buffer.Edit(editor.Edit{Text: "A"})
	second.state.Buffer.Edit(editor.Edit{Text: "B"})
	tt.Frame()

	apptest.AnswerMessage(mygo.MessageResult{Button: 2})
	if err := tt.Click("关闭 first.txt"); err != nil {
		t.Fatal(err)
	}
	if a.doc.Peek() != second || len(a.documents.Peek()) != 2 {
		t.Fatal("cancelling close changed the selected tab or closed a document")
	}
	dialogs := apptest.Dialogs()
	if got := dialogs[len(dialogs)-1].Message.Message; !strings.Contains(got, "first.txt") {
		t.Fatalf("close confirmed the wrong document: %q", got)
	}

	apptest.AnswerMessage(mygo.MessageResult{Button: 1})
	apptest.AnswerMessage(mygo.MessageResult{Button: 2})
	closed := false
	a.confirmCloseAll(func() { closed = true })
	if closed || len(a.documents.Peek()) != 2 || !first.modified() || !second.modified() {
		t.Fatal("cancelling window close did not retain both documents")
	}
	dialogs = apptest.Dialogs()
	if !strings.Contains(dialogs[len(dialogs)-2].Message.Message, "first.txt") ||
		!strings.Contains(dialogs[len(dialogs)-1].Message.Message, "second.txt") {
		t.Fatal("window close did not confirm both modified documents")
	}

	apptest.AnswerMessage(mygo.MessageResult{Button: 0})
	a.closeDocument(first)
	a.selectDocument(second)
	finishTask(t, a, tt)
	data, err := os.ReadFile(firstPath)
	if err != nil || string(data) != "Afirst" || a.doc.Peek() != second ||
		len(a.documents.Peek()) != 1 || !second.modified() {
		t.Fatalf("saving a background tab closed or changed the wrong file: %q, %v", data, err)
	}
}

func TestSaveAsRejectsAnotherOpenFile(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	firstPath := writeTabFile(t, dir, "first.txt", "first")
	secondPath := writeTabFile(t, dir, "second.txt", "second")
	a := newApp()
	tt := ui.NewTester(a.view, 1400, 760)
	a.openPaths([]string{firstPath, secondPath})
	finishTask(t, a, tt)
	second := a.doc.Peek()
	second.state.Buffer.Edit(editor.Edit{Text: "modified"})
	apptest.AnswerSave(firstPath)
	a.save(true, nil)
	finishTask(t, a, tt)
	got, err := os.ReadFile(firstPath)
	if err != nil || string(got) != "first" || !second.modified() || second.path != secondPath {
		t.Fatalf("save as overwrote an open file: %q, %v", got, err)
	}
}

func TestReloadTargetsOriginalTabAfterSwitching(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	firstPath := writeTabFile(t, dir, "first.txt", "first")
	secondPath := writeTabFile(t, dir, "second.txt", "second")
	a := newApp()
	tt := ui.NewTester(a.view, 1400, 760)
	a.openPaths([]string{firstPath, secondPath})
	finishTask(t, a, tt)
	first, second := a.documents.Peek()[0], a.documents.Peek()[1]
	first.editable.Set(true)
	a.selectDocument(first)
	a.reload(utf8Encoding)
	a.selectDocument(second)
	finishTask(t, a, tt)
	reloaded := a.documents.Peek()[0]
	if a.doc.Peek() != second || reloaded == first || reloaded.path != firstPath ||
		reloaded.encoding != utf8Encoding || !reloaded.editable.Peek() || second.path != secondPath {
		t.Fatal("reload replaced or selected the wrong tab, or lost its editing mode")
	}
}

func TestManyTabsScrollAndShowSelectedFile(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	var paths []string
	for i := range 12 {
		paths = append(paths, writeTabFile(t, dir, fmt.Sprintf("file-%02d.txt", i), "contents"))
	}
	a := newApp()
	a.openPaths(paths) // Requests arriving before the first frame are queued.
	tt := ui.NewTester(a.view, 720, 600)
	tt.Frame()
	finishTask(t, a, tt)
	if len(a.documents.Peek()) != len(paths) || a.doc.Peek().path != paths[len(paths)-1] {
		t.Fatal("startup requests were lost or reordered")
	}
	if err := tt.Click("file-11.txt"); err != nil {
		t.Fatalf("newly selected tab is not visible: %v", err)
	}
	a.selectIndex(0)
	tt.Frame()
	if err := tt.Click("file-00.txt"); err != nil {
		t.Fatalf("selected tab did not scroll into view: %v", err)
	}
}

func TestOpenDialogAcceptsMultipleFiles(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	paths := []string{
		writeTabFile(t, dir, "first.txt", "first"),
		writeTabFile(t, dir, "second.txt", "second"),
	}
	a := newApp()
	tt := ui.NewTester(a.view, 1400, 760)
	apptest.AnswerOpen(paths)
	a.chooseFile()
	finishTask(t, a, tt)
	dialogs := apptest.Dialogs()
	if len(dialogs) != 1 || dialogs[0].Open == nil || !dialogs[0].Open.Multiple ||
		len(a.documents.Peek()) != 2 || a.doc.Peek().path != paths[1] {
		t.Fatalf("multiple file selection failed: dialogs=%+v documents=%d", dialogs, len(a.documents.Peek()))
	}
}

func TestSameNamedFilesShowDistinctPaths(t *testing.T) {
	apptest.Reset()
	base := t.TempDir()
	var paths []string
	for _, name := range []string{"left", "right"} {
		dir := filepath.Join(base, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, writeTabFile(t, dir, "shared.txt", name))
	}
	a := newApp()
	tt := ui.NewTester(a.view, 1800, 760)
	a.openPaths(paths)
	finishTask(t, a, tt)
	for _, path := range paths {
		if !tt.HasText("关闭 " + path) {
			t.Fatalf("same-named tabs were not distinguishable: %q", tt.Texts())
		}
	}
	tt.SetLocale("en")
	if !tt.HasText("Close "+paths[0]) || !tt.HasText("Close "+paths[1]) {
		t.Fatalf("tab labels did not follow language change: %q", tt.Texts())
	}
	t.Cleanup(func() { tt.SetLocale("") })
}

func TestOpeningDoesNotOverrideTabChosenDuringRead(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	paths := []string{
		writeTabFile(t, dir, "first.txt", "first"),
		writeTabFile(t, dir, "second.txt", "second"),
		writeTabFile(t, dir, "third.txt", "third"),
	}
	a := newApp()
	tt := ui.NewTester(a.view, 1400, 760)
	a.openPaths(paths[:2])
	finishTask(t, a, tt)
	first := a.documents.Peek()[0]
	a.openPath(paths[2])
	a.selectDocument(first)
	finishTask(t, a, tt)
	if len(a.documents.Peek()) != 3 || a.doc.Peek() != first {
		t.Fatal("opening a file overrode the tab chosen during the read")
	}
}

func TestLongFileNamesTruncateOnOneLine(t *testing.T) {
	long := strings.Repeat("W", 200) + ".txt"
	var tabLabel, shortLabel, pathLabel ui.Element
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(400), s.Gap(4)).Children(func() {
			tabLabel = ui.Text(long).Style(tabTextStyle)
			shortLabel = ui.Text("short.txt").Style(tabTextStyle)
			ui.Box().Style(s.Width(180)).Children(func() {
				pathLabel = ui.Text("/tmp/" + long).Style(pathStyle)
			})
		})
	}, 400, 200)
	tt.Frame()
	tabCut, shortCut, pathCut := tabLabel.Truncated(), shortLabel.Truncated(), pathLabel.Truncated()
	tt.Frame()
	if !tabCut.Get() || shortCut.Get() || !pathCut.Get() {
		t.Fatalf("long labels should be cut: tab=%v short=%v path=%v", tabCut.Get(), shortCut.Get(), pathCut.Get())
	}
}

func TestReopenAlreadyOpenFileWithoutReadingItAgain(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	firstPath := writeTabFile(t, dir, "first.txt", "first")
	secondPath := writeTabFile(t, dir, "second.txt", "second")
	a := newApp()
	tt := ui.NewTester(a.view, 1400, 760)
	a.openPaths([]string{firstPath, secondPath})
	finishTask(t, a, tt)
	first := a.documents.Peek()[0]
	first.state.Buffer.Edit(editor.Edit{Text: "unsaved"})
	if err := os.Remove(firstPath); err != nil {
		t.Fatal(err)
	}
	a.openEncoding.Set(gb2312)
	a.openPath(firstPath)
	finishTask(t, a, tt)
	if len(a.documents.Peek()) != 2 || a.doc.Peek() != first ||
		first.state.Buffer.String() != "unsavedfirst" || !first.modified() || len(apptest.Dialogs()) != 0 {
		t.Fatal("reopening an existing tab read the file again or lost its edits")
	}
}
