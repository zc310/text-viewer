package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestMain(m *testing.M) {
	// Keep test expectations independent of the desktop's language, and keep
	// language-menu tests from writing a real saved preference.
	if err := os.Setenv("MYGO_LOCALE", "zh-Hans"); err != nil {
		panic(err)
	}
	os.Exit(apptest.Run(m))
}

func TestViewerEditingSearchAndEncodingMenu(t *testing.T) {
	a := newApp()
	d := newDocument(&loadedFile{path: "demo.go", text: "// 中文\npackage main\n", encoding: utf8Encoding})
	a.doc.Set(d)
	tt := ui.NewTester(a.view, 1080, 760)
	if !tt.HasText("只读") || !tt.HasText("Go") || d.state.LineNumbers != editor.LineNumbersOn {
		t.Fatalf("missing viewer defaults: %q", tt.Texts())
	}
	tt.Type("不能编辑")
	if strings.Contains(d.state.Buffer.String(), "不能编辑") {
		t.Fatal("read-only editor accepted typing")
	}
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Type("你好")
	if !strings.HasPrefix(d.state.Buffer.String(), "你好") || !tt.HasText("未保存") {
		t.Fatalf("editing did not update: %q / %q", d.state.Buffer.String(), tt.Texts())
	}
	if !tt.HasText("第 1 行，第 3 列") {
		t.Fatalf("Chinese columns should count characters: %q", tt.Texts())
	}
	d.state.SetFindQuery(editor.FindQuery{Text: "package"})
	d.state.Run(editor.FindNext)
	tt.Frame()
	if d.state.SelectedText() != "package" {
		t.Fatalf("find selected %q", d.state.SelectedText())
	}
	if err := tt.Click("文件编码"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("转换编码（下次保存生效）", "GB2312"); err != nil {
		t.Fatal(err)
	}
	if d.encoding != gb2312 || !tt.HasText("GB2312") {
		t.Fatalf("encoding menu failed: %s / %q", d.encoding, tt.Texts())
	}
	if err := tt.Click("跳行"); err != nil {
		t.Fatal(err)
	}
	tt.Type("2")
	tt.Key(0, ui.KeyEnter)
	if d.state.CursorPos().Line != 1 {
		t.Fatalf("goto cursor = %+v", d.state.CursorPos())
	}
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Errorf("untracked reactive reads: %v", reads)
	}
}

func TestCancelAndFailedSaveKeepWorkingDocument(t *testing.T) {
	apptest.Reset()
	a := newApp()
	d := a.doc.Peek()
	d.state.Buffer.Edit(editor.Edit{Text: "尚未保存 😀"})
	tt := ui.NewTester(a.view, 1080, 760)
	continued := false
	apptest.AnswerMessage(mygo.MessageResult{Button: 2})
	a.confirmDiscard(func() { continued = true })
	if continued || a.doc.Peek() != d {
		t.Fatal("cancel discarded working document")
	}
	apptest.AnswerMessage(mygo.MessageResult{Button: 0})
	apptest.AnswerSave("")
	a.confirmDiscard(func() { continued = true })
	if continued {
		t.Fatal("canceling save still continued")
	}
	d.encoding = gbk // invalid target after subsequent edits
	path := filepath.Join(t.TempDir(), "file.txt")
	apptest.AnswerMessage(mygo.MessageResult{Button: 0})
	apptest.AnswerSave(path)
	a.confirmDiscard(func() { continued = true })
	finishTask(t, a, tt)
	if continued || !d.modified() {
		t.Fatal("failed save discarded working document")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("failed save created a file")
	}
	// A successful save, in contrast, must resume the pending action.
	d.encoding = utf8Encoding
	apptest.AnswerMessage(mygo.MessageResult{Button: 0})
	apptest.AnswerSave(path)
	a.confirmDiscard(func() { continued = true })
	finishTask(t, a, tt)
	if !continued || d.modified() {
		t.Fatal("successful save did not continue")
	}
}

func TestSaveAndReopenFromBottomMenu(t *testing.T) {
	apptest.Reset()
	path := filepath.Join(t.TempDir(), "中文.txt")
	raw, err := encodeText("第一行\r\n第二行\r\n", gb2312, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp()
	tt := ui.NewTester(a.view, 1080, 760)
	a.openPath(path)
	finishTask(t, a, tt)
	if !tt.HasText("（推测）") || !tt.HasText("CRLF") {
		t.Fatalf("open status: %q", tt.Texts())
	}
	if err := tt.Click("文件编码"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("以此编码重新打开", "GB2312"); err != nil {
		t.Fatal(err)
	}
	finishTask(t, a, tt)
	d := a.doc.Peek()
	if d.encoding != gb2312 || d.guessed {
		t.Fatalf("explicit reload = %s, %v", d.encoding, d.guessed)
	}
	if err := d.setEncoding(utf8BOM); err != nil {
		t.Fatal(err)
	}
	a.save(false, nil)
	finishTask(t, a, tt)
	saved, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(saved), "\ufeff第一行\r\n") || d.modified() {
		t.Fatalf("save conversion = %x, modified %v", saved, d.modified())
	}
}

func TestOpenBeforeFirstFrame(t *testing.T) {
	path := filepath.Join(t.TempDir(), "startup.txt")
	if err := os.WriteFile(path, []byte("启动时打开中文文件\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp()
	a.openPath(path)
	tt := ui.NewTester(a.view, 1080, 760)
	tt.Frame() // deliver the open queued by the first mount
	finishTask(t, a, tt)
	if a.doc.Peek().path != path || !tt.HasText("startup.txt") {
		t.Fatalf("startup file not opened: %q", tt.Texts())
	}
}

func TestSaveAsRejectsNonRegularTarget(t *testing.T) {
	apptest.Reset()
	a := newApp()
	d := a.doc.Peek()
	d.state.Buffer.Edit(editor.Edit{Text: "尚未保存"})
	tt := ui.NewTester(a.view, 1080, 760)
	apptest.AnswerSave(t.TempDir())
	a.save(true, nil)
	finishTask(t, a, tt)
	if !d.modified() || d.path != "" {
		t.Fatal("failed Save as changed the document")
	}
	if !tt.HasText(tr("notRegularTarget")) {
		t.Fatalf("Save as to a directory did not report a regular file: %q", tt.Texts())
	}
}

func TestFileDialogsFilterTextAndAddDefaultExtension(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	openPath := writeTabFile(t, dir, "open.txt", "open")
	a := newApp()
	tt := ui.NewTester(a.view, 1080, 760)
	apptest.AnswerOpen([]string{openPath})
	a.chooseFile()
	finishTask(t, a, tt)

	d := a.doc.Peek()
	d.state.Buffer.Edit(editor.Edit{Start: 0, End: len("open"), Text: "saved"})
	apptest.AnswerSave(filepath.Join(dir, "notes"))
	a.save(true, nil)
	finishTask(t, a, tt)

	dialogs := apptest.Dialogs()
	if len(dialogs) != 2 || dialogs[0].Open == nil || dialogs[1].Save == nil {
		t.Fatalf("dialogs = %+v", dialogs)
	}
	checkFilters := func(name string, filters []mygo.FileFilter) {
		t.Helper()
		if len(filters) < 2 || filters[0].Name != tr("textFilesFilter") ||
			len(filters[0].Extensions) == 0 || filters[0].MIMETypes[0] != "text/*" ||
			filters[len(filters)-1].Name != tr("allFilesFilter") {
			t.Fatalf("%s filters = %+v", name, filters)
		}
	}
	checkFilters("open", dialogs[0].Open.Filters)
	checkFilters("save", dialogs[1].Save.Filters)

	want := filepath.Join(dir, "notes.txt")
	if d.path != want {
		t.Fatalf("default extension path = %q, want %q", d.path, want)
	}
	if got, err := os.ReadFile(want); err != nil || string(got) != "saved" {
		t.Fatalf("default extension save = %q, %v", got, err)
	}

	// An explicit extension stays as typed.
	d.state.Buffer.Edit(editor.Edit{Text: "again"})
	apptest.AnswerSave(filepath.Join(dir, "other.md"))
	a.save(true, nil)
	finishTask(t, a, tt)
	if d.path != filepath.Join(dir, "other.md") {
		t.Fatalf("save changed an explicit extension: %q", d.path)
	}
}

func TestReadOnlySaveDoesNotRewrite(t *testing.T) {
	a := newApp()
	// The path need not exist: an unchanged viewer must perform no disk I/O.
	d := newDocument(&loadedFile{
		path: filepath.Join(t.TempDir(), "absent.txt"), text: "查看而未修改", encoding: gb18030,
	})
	a.doc.Set(d)
	tt := ui.NewTester(a.view, 1080, 760)
	a.save(false, nil)
	tt.Frame()
	if a.busy.Peek() || !tt.HasText("没有需要保存的修改") {
		t.Fatal("unchanged save should be a no-op")
	}
	if _, err := os.Stat(d.path); !os.IsNotExist(err) {
		t.Fatal("unchanged save touched the filesystem")
	}
}

func TestLargeFileStatusAndNotice(t *testing.T) {
	a := newApp()
	d := newDocument(&loadedFile{path: "large.log", text: "large", encoding: utf8Encoding, large: true})
	a.doc.Set(d)
	tt := ui.NewTester(a.view, 1080, 760)
	a.setMessage("largeFileOpened")
	tt.Frame()
	if !tt.HasText(tr("largeFile")) || !tt.HasText(tr("largeFileOpened")) {
		t.Fatalf("large file status missing: %q", tt.Texts())
	}
}

func TestToolbarFitsMinimumWindow(t *testing.T) {
	apptest.Reset()
	a := newApp()
	tt := ui.NewTester(a.view, 720, 420)
	tt.Frame()
	labels := []string{
		tr("open"), tr("openEncoding"), tr("save"), tr("saveAs"), tr("closeFile"),
		tr("find"), tr("goToLine"), tr("edit"), tr("view"), tr("about"),
	}
	for _, label := range labels {
		info, ok := tt.AccessNamed(label)
		if !ok || info.Bounds.W == 0 {
			t.Errorf("toolbar button %q is not reachable in a 720px window", label)
			continue
		}
		if info.Bounds.X+info.Bounds.W > 720 {
			t.Errorf("toolbar button %q is clipped: %+v", label, info.Bounds)
		}
	}
	if err := tt.Click(tr("about")); err != nil {
		t.Fatal(err)
	}
	if !a.showAbout.Peek() {
		t.Fatal("About did not open from the narrow toolbar")
	}
}

func finishTask(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for a.busy.Peek() {
		if time.Now().After(deadline) {
			t.Fatal("file operation did not complete")
		}
		runtime.Gosched()
		tt.Frame()
	}
	tt.Frame()
}
