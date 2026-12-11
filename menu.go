package main

import (
	"runtime"

	"github.com/egoist/mygo"
)

// appMenu is the application menu. macOS's default File menu closes the whole
// window on Cmd+W, while the app closes the current document there; the menu
// below keeps that key for the document and adds the app's file commands.
func (a *app) appMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Role: mygo.RoleFileMenu, Submenu: []*mygo.MenuItem{
			{Label: tr("open"), Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.chooseFile()
			}},
			{Role: mygo.RoleOpenRecent},
			mygo.Separator(),
			{Label: tr("save"), Accelerator: "CmdOrCtrl+S", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.save(false, nil)
			}},
			{Label: tr("saveAs"), Accelerator: "CmdOrCtrl+Shift+S", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.save(true, nil)
			}},
			mygo.Separator(),
			{Label: tr("closeFile"), Accelerator: "CmdOrCtrl+W", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.closeDocument(a.doc.Peek())
			}},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	})
}

// installMenu installs the application menu on macOS, where MyGo's default
// menu would close the window instead of the current document on Cmd+W, and
// remakes its labels on a language change. Elsewhere the app draws its own
// toolbar and MyGo installs no default menu.
func (a *app) installMenu() {
	if runtime.GOOS != "darwin" {
		return
	}
	mygo.App.SetMenu(a.appMenu())
}
