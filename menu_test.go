package main

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"
)

func TestAppMenuClosesCurrentDocument(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	firstPath := writeTabFile(t, dir, "first.txt", "first")
	secondPath := writeTabFile(t, dir, "second.txt", "second")
	a := newApp()
	tt := ui.NewTester(a.view, 1080, 760)
	a.openPath(firstPath)
	finishTask(t, a, tt)
	a.openPath(secondPath)
	finishTask(t, a, tt)
	if current := a.doc.Peek(); current.path != secondPath {
		t.Fatalf("the second file is not current: %q", current.path)
	}

	items := a.appMenu().Items()
	if len(items) != 5 || items[1].Role != mygo.RoleFileMenu {
		t.Fatal("the application menu has no File menu")
	}
	var closeItem *mygo.MenuItem
	for _, item := range items[1].Submenu {
		if item.Accelerator == "CmdOrCtrl+W" {
			closeItem = item
		}
	}
	if closeItem == nil || closeItem.Role != "" || closeItem.Click == nil {
		t.Fatal("File > Close File does not close the document")
	}
	closeItem.Click(closeItem, nil)
	tt.Frame()
	if len(a.documents.Peek()) != 1 || a.doc.Peek().path != firstPath {
		t.Fatalf("Close File closed the wrong document: %d left, current %q",
			len(a.documents.Peek()), a.doc.Peek().path)
	}
}
