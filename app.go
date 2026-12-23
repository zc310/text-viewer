package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type app struct {
	win          *mygo.Window
	context      *ui.Context
	doc          *ui.Signal[*document]
	documents    *ui.Signal[[]*document]
	selected     *ui.Signal[int]
	busy         *ui.Signal[bool]
	revision     *ui.Signal[int]
	message      *ui.Signal[*notice]
	openEncoding *ui.Signal[textEncoding]
	wrap         *ui.Signal[bool]
	fontSize     *ui.Signal[float32]
	appearance   *ui.Signal[string]
	showAbout    *ui.Signal[bool]
	editor       ui.Element
	allowClose   bool
	pendingOpens []openRequest
	opening      string
	selection    uint64
}

func newApp() *app {
	return &app{
		doc:       ui.NewSignal(newDocument(&loadedFile{encoding: utf8Encoding})),
		documents: ui.NewSignalFunc([]*document{}, nil), selected: ui.NewSignal(0),
		busy: ui.NewSignal(false), revision: ui.NewSignal(0),
		message:      ui.NewSignal(&notice{key: "start"}),
		openEncoding: ui.NewSignal(textEncoding("")),
		wrap:         ui.NewSignal(false),
		fontSize:     ui.NewSignal(float32(14)), appearance: ui.NewSignal("system"),
		showAbout: ui.NewSignal(false),
	}
}

var (
	barStyle = s.Of(s.Gap(8), s.Padding(6, 12), s.Align(s.Center),
		s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	mutedStyle  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	statusStyle = s.Of(mutedStyle, s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"))
	pathStyle   = s.Of(s.FontSize(12), s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"))
)

// toolbarLabelsWidth is where the toolbar's buttons have room for their
// labels: below it, the labels go and the icons and tooltips stay, so every
// button remains reachable in a narrow window.
const toolbarLabelsWidth = 1000

func (a *app) touch() { a.revision.Update(func(n int) int { return n + 1 }) }

func (a *app) setMessage(key string, args ...any) {
	a.message.Set(&notice{key: key, args: args})
}

func toolbarButton[V ui.StringValue](label V, icon func() *ui.SVG, menu bool) ui.Element {
	size := ui.Current().Size()
	return ui.Button("").Label(label).Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.NoShrink(true))
		ui.Show(func() bool { return size.Get().Width >= toolbarLabelsWidth }, func() {
			ui.Text(label).Style(s.NoWrap(true), s.MaxLines(1))
		})
		if menu {
			ui.Icon(lucide.ChevronDown()).Style(s.Width(12), s.Height(12), s.NoShrink(true))
		}
	})
}

func (a *app) view() {
	a.context = ui.Current()
	ui.Effect(func() {
		// Remake the menu labels when the language changes.
		a.context.Locale()
		a.installMenu()
	})
	ui.Effect(func() {
		d, busy := a.doc.Get(), a.busy.Get()
		d.state.ReadOnly = !d.editable.Get() || busy
		d.state.SoftWrap = a.wrap.Get()
		d.state.Font.Size = a.fontSize.Get()
		d.state.Label = tr("textContent")
		d.state.Placeholder = tr("placeholder", "shortcut", ui.ShortcutText(ui.Cmd, ui.KeyO))
		ui.Untrack(func() struct{} { d.state.Refresh(); return struct{}{} })
	})
	ui.Effect(func() {
		switch a.appearance.Get() {
		case "light":
			a.context.SetTheme(ui.LightTheme())
		case "dark":
			a.context.SetTheme(ui.DarkTheme())
		default:
			a.context.SetThemes(ui.LightTheme(), ui.DarkTheme())
		}
	})
	ui.Effect(func() {
		d := a.doc.Get()
		a.revision.Get()
		d.state.Version()
		name := tr("noFile")
		if d.path != "" {
			name = filepath.Base(d.path)
		}
		if a.win != nil {
			a.win.SetTitle(name + " — Text Viewer")
			// Let the platform mark unsaved changes and show the file on
			// macOS's title bar without repeating the tab's bullet.
			a.win.SetDocumentEdited(d.modified())
			a.win.SetRepresentedFile(d.path)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyO, a.chooseFile)
	ui.Shortcut(ui.Cmd, ui.KeyS, func() { a.save(false, nil) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, func() { a.save(true, nil) })
	ui.Shortcut(ui.Cmd, ui.KeyW, func() { a.closeDocument(a.doc.Peek()) })
	ui.Shortcut(ui.Ctrl, ui.KeyTab, func() { a.cycleDocument(1) })
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab, func() { a.cycleDocument(-1) })
	ui.Shortcut(ui.Cmd, ui.KeyE, a.toggleEditing)
	ui.Shortcut(ui.Cmd, ui.KeyEqual, func() { a.zoom(1) })
	ui.Shortcut(ui.Cmd, ui.KeyMinus, func() { a.zoom(-1) })
	ui.Shortcut(ui.Cmd, ui.Key0, func() { a.fontSize.Set(14) })
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Toolbar(func() {
			toolbarButton(tr("open"), lucide.FolderOpen, false).Disabled(a.busy).OnClick(a.chooseFile).
				Tooltip(tr("openTooltip", "shortcut", ui.ShortcutText(ui.Cmd, ui.KeyO)))
			toolbarButton(tr("openEncoding"), lucide.FileInput, true).Menu(a.openEncodingMenu).Disabled(a.busy).
				Tooltip(tr("openEncoding"))
			toolbarButton(tr("save"), lucide.Save, false).Disabled(a.busy).OnClick(func() { a.save(false, nil) }).
				Tooltip(tr("saveTooltip", "shortcut", ui.ShortcutText(ui.Cmd, ui.KeyS)))
			toolbarButton(tr("saveAs"), lucide.SaveAll, false).Disabled(a.busy).OnClick(func() { a.save(true, nil) }).
				Tooltip(tr("saveAs"))
			toolbarButton(tr("closeFile"), lucide.X, false).Disabled(a.busy).
				OnClick(func() { a.closeDocument(a.doc.Peek()) }).
				Tooltip(tr("closeFileTooltip", "shortcut", ui.ShortcutText(ui.Cmd, ui.KeyW)))
			ui.Spacer()
			toolbarButton(tr("find"), lucide.Search, false).OnClick(func() { a.command(editor.Find) }).
				Tooltip(tr("find"))
			toolbarButton(tr("goToLine"), lucide.ListOrdered, false).OnClick(func() { a.command(editor.GoToLine) }).
				Tooltip(tr("goToLine"))
			toolbarButton(func() string {
				if a.doc.Get().editable.Get() {
					return tr("switchReadOnly")
				}
				return tr("edit")
			}, func() *ui.SVG {
				if a.doc.Get().editable.Get() {
					return lucide.LockKeyhole()
				}
				return lucide.Pencil()
			}, false).Disabled(a.busy).OnClick(a.toggleEditing).
				Tooltip(tr("editTooltip", "shortcut", ui.ShortcutText(ui.Cmd, ui.KeyE)))
			toolbarButton(tr("view"), lucide.Settings2, true).Menu(a.displayMenu).
				Tooltip(tr("view"))
			toolbarButton(tr("about"), lucide.Info, false).OnClick(func() { a.showAbout.Set(true) }).
				Tooltip(tr("about"))
		}).Style(barStyle, s.Width(s.Fill)).Label(tr("toolbar"))
		a.drawTabs()
		ui.Row().Style(s.Padding(5, 14), s.NoShrink(true), s.Gap(10)).Children(func() {
			ui.Text(func() string {
				d := a.doc.Get()
				a.revision.Get()
				d.state.Version()
				name := d.path
				if name == "" {
					name = tr("noFile")
				}
				if d.modified() {
					name += "  • " + tr("unsaved")
				}
				return name
			}).Style(pathStyle, s.Grow(1), s.MinWidth(0)).
				Tooltip(func() string { return a.doc.Get().path })
		})
		var shown *document
		ui.Dynamic(func() {
			d := a.doc.Get()
			// The editor caches its built-in labels at mount. Remount its view
			// on a language change, retaining the same buffer and editor state.
			a.context.Locale()
			ui.Untrack(func() struct{} {
				// Focus the editor when the document shown changed, as after
				// clicking a tab, so typing reaches the new document.
				focus := shown == nil || shown != d || shown.state.Focused()
				a.editor = editor.View(d.state).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
				if focus {
					a.editor.Focus()
				}
				shown = d
				return struct{}{}
			})
		})
		ui.Row().Style(barStyle).Role(ui.RoleStatus).Children(func() {
			ui.Text(func() string {
				if a.busy.Get() {
					return tr("processing")
				}
				if a.doc.Get().editable.Get() {
					return tr("edit")
				}
				return tr("readOnly")
			}).Style(statusStyle)
			ui.Show(func() bool { return a.doc.Get().large }, func() {
				ui.Text(func() string { return tr("largeFile") }).Style(statusStyle).
					Tooltip(func() string {
						return tr("largeFileTooltip", "size", fileSizeText(largeFileSize))
					})
			})
			ui.Button(func() string {
				d := a.doc.Get()
				a.revision.Get()
				name := string(d.encoding)
				if d.guessed {
					name += tr("guessed")
				}
				return name + " ▾"
			}).Menu(a.encodingMenu).Label(tr("fileEncoding")).Disabled(a.busy)
			ui.Text(func() string {
				d := a.doc.Get()
				d.state.Version()
				if d.state.Buffer.MixedLineEndings() {
					return tr("mixedEndings")
				}
				return map[string]string{"\n": "LF", "\r\n": "CRLF", "\r": "CR"}[d.state.Buffer.LineEnding()]
			}).Style(statusStyle)
			ui.Text(func() string { return a.message.Get().text() }).Style(statusStyle, s.Grow(1), s.MinWidth(0))
			ui.Text(func() string {
				d := a.doc.Get()
				d.state.Version()
				lang := tr("plainText")
				if l := d.state.Buffer.Language(); l != nil {
					lang = l.Name
				}
				return tr("documentStats", "language", lang, "count", d.state.Buffer.LineCount())
			}).Style(statusStyle)
			ui.Text(func() string {
				d := a.doc.Get()
				pos := d.state.CursorPos()
				// Editor columns are byte offsets; display Unicode character columns.
				line := d.state.Buffer.Line(pos.Line)
				col := utf8.RuneCountInString(line[:min(pos.Col, len(line))]) + 1
				return tr("cursorPosition", "line", pos.Line+1, "column", col)
			}).Style(statusStyle)
		})
	})
	a.drawAbout()
	if len(a.pendingOpens) > 0 {
		a.context.Post(a.startNextOpen)
	}
}

func (a *app) displayMenu(m *ui.Menu) {
	m.Item(tr("softWrap")).Checked(a.wrap.Peek()).OnClick(func() { a.wrap.Set(!a.wrap.Peek()) })
	m.Item(tr("zoomIn")).OnClick(func() { a.zoom(1) })
	m.Item(tr("zoomOut")).OnClick(func() { a.zoom(-1) })
	m.Item(tr("resetZoom")).OnClick(func() { a.fontSize.Set(14) })
	m.Separator()
	for _, name := range []string{"system", "light", "dark"} {
		m.Item(tr(name)).Checked(a.appearance.Peek() == name).OnClick(func() { a.appearance.Set(name) })
	}
	m.Separator()
	m.Submenu(tr("language"), a.languageMenu)
}

func (a *app) languageMenu(m *ui.Menu) {
	chosen := mygo.App.ChosenLocale()
	m.Item(tr("system")).Checked(chosen == "").OnClick(func() { mygo.App.SetLocale("") })
	for _, lang := range []struct{ tag, name string }{
		{"zh-Hans", "简体中文"}, {"zh-Hant", "繁體中文"}, {"en", "English"},
	} {
		m.Item(lang.name).Checked(chosen == lang.tag).OnClick(func() { mygo.App.SetLocale(lang.tag) })
	}
}

func (a *app) openEncodingMenu(m *ui.Menu) {
	m.Item(tr("autoDetect")).Checked(a.openEncoding.Peek() == "").OnClick(func() {
		a.openEncoding.Set("")
		a.setMessage("nextOpenAuto")
	})
	for _, enc := range encodings {
		m.Item(string(enc)).Checked(a.openEncoding.Peek() == enc).OnClick(func() {
			a.openEncoding.Set(enc)
			a.setMessage("nextOpenEncoding", "encoding", string(enc))
		})
	}
}

func (a *app) encodingMenu(m *ui.Menu) {
	d := a.doc.Peek()
	m.Submenu(tr("reopenEncoding"), func(sub *ui.Menu) {
		sub.Item(tr("autoDetect")).Disabled(d.path == "").OnClick(func() { a.reload("") })
		for _, enc := range encodings {
			sub.Item(string(enc)).Checked(d.encoding == enc).Disabled(d.path == "").OnClick(func() { a.reload(enc) })
		}
	})
	m.Submenu(tr("convertEncoding"), func(sub *ui.Menu) {
		for _, enc := range encodings {
			sub.Item(string(enc)).Checked(d.encoding == enc).OnClick(func() {
				if err := d.setEncoding(enc); err != nil {
					a.showError(err)
					return
				}
				a.touch()
				a.setMessage("saveEncoding", "encoding", string(enc), "shortcut", ui.ShortcutText(ui.Cmd, ui.KeyS))
			})
		}
	})
}

func (a *app) zoom(delta float32) {
	a.fontSize.Update(func(n float32) float32 { return min(32, max(10, n+delta)) })
}

func (a *app) command(cmd editor.Command) {
	if !a.busy.Peek() {
		a.doc.Peek().state.Run(cmd)
	}
}

func (a *app) toggleEditing() {
	if a.busy.Peek() {
		return
	}
	d := a.doc.Peek()
	d.editable.Set(!d.editable.Peek())
	a.editor.Focus()
}

func (a *app) showError(err error) {
	a.message.Set(&notice{err: err})
	_, _ = mygo.Dialog.Message(mygo.MessageOptions{
		Parent: a.win, Type: mygo.MessageError, Title: "Text Viewer",
		Message: tr("operationFailed"), Detail: err.Error(), Buttons: []string{tr("ok")},
	})
}

// Continuations ensure canceling or failing a save also cancels the pending
// close/reload/open, without discarding the user's working buffer.
func (a *app) confirmDiscard(next func()) {
	a.confirmDiscardDocument(a.doc.Peek(), next)
}

func (a *app) confirmDiscardDocument(d *document, next func()) {
	if a.busy.Peek() {
		return
	}
	if !d.modified() {
		next()
		return
	}
	result, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: a.win, Type: mygo.MessageQuestion, Title: tr("unsavedTitle"),
		Message:       tr("saveChangesFor", "name", documentName(d)),
		Detail:        d.path,
		Buttons:       []string{tr("save"), tr("discard"), tr("cancel")},
		DefaultButton: 0, CancelButton: 2, DestructiveButtons: []int{1},
	})
	if err != nil {
		a.showError(err)
		return
	}
	switch result.Button {
	case 0:
		a.saveDocument(d, false, next)
	case 1:
		next()
	}
}

// textExtensions are the common text extensions the open dialog shows first.
// The filter also accepts the system's text media types, and the dialog
// always offers all files, so other text such as source code stays reachable.
var textExtensions = []string{
	"txt", "text", "log", "md", "markdown", "json", "yaml", "yml",
	"toml", "ini", "cfg", "conf", "csv", "tsv", "xml",
}

func textFileFilters() []mygo.FileFilter {
	return []mygo.FileFilter{
		{Name: tr("textFilesFilter"), Extensions: textExtensions, MIMETypes: []string{"text/*"}},
		{Name: tr("allFilesFilter"), Extensions: []string{"*"}},
	}
}

// withTextExtension gives a new saved file a .txt name when the user typed
// none, as the save dialog cannot add one for every platform. An existing
// destination keeps the exact name chosen, including a directory that the
// save then rejects as a non-regular target.
func withTextExtension(path string) string {
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return path
	}
	ext := filepath.Ext(path)
	if ext != "" && ext != "." {
		return path
	}
	return strings.TrimSuffix(path, ".") + ".txt"
}

func (a *app) chooseFile() {
	if a.busy.Peek() {
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: a.win, Title: tr("openDialog"), Multiple: true,
		Filters: textFileFilters(),
	})
	if err != nil {
		a.showError(err)
		return
	}
	a.openPaths(paths)
}

func (a *app) openPath(path string) {
	a.openPaths([]string{path})
}

// recordRecent adds a document to the system's and MyGo's recent lists. It
// is skipped without a window, as in tests, where there is no app to record
// it with; failing to record is not worth interrupting the user.
func (a *app) recordRecent(path string) {
	if path == "" || a.win == nil {
		return
	}
	_ = mygo.App.AddRecentDocument(path)
}

func (a *app) reload(enc textEncoding) {
	d := a.doc.Peek()
	if d.path != "" {
		a.confirmDiscardDocument(d, func() { a.reloadDocument(d, enc) })
	}
}

func (a *app) save(saveAs bool, next func()) {
	a.saveDocument(a.doc.Peek(), saveAs, next)
}

func (a *app) saveDocument(d *document, saveAs bool, next func()) {
	if a.busy.Peek() {
		return
	}
	path := d.path
	if !saveAs && path != "" && !d.modified() {
		a.setMessage("noChanges")
		if next != nil {
			next()
		}
		return
	}
	if saveAs || path == "" {
		defaultPath := path
		if defaultPath == "" {
			defaultPath = tr("untitledFile")
		}
		var err error
		path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: a.win, Title: tr("saveDialog"), DefaultPath: defaultPath,
			Filters: textFileFilters(),
		})
		if err != nil {
			a.showError(err)
			return
		}
		if path == "" {
			return
		}
		path = withTextExtension(path)
	}
	version := d.state.Buffer.Version()
	snap := d.state.Buffer.Snapshot()
	enc, bom := d.encoding, d.bomFor(d.encoding)
	baseline, originalPath := d.baseline, d.path
	var otherPaths []string
	for _, other := range a.documents.Peek() {
		if other != d && other.path != "" {
			otherPaths = append(otherPaths, other.path)
		}
	}
	a.busy.Set(true)
	a.setMessage("saving")
	post := a.context.Post
	go func() {
		// Resolve existing symlinks before comparing and replacing the target.
		target, err := filepath.Abs(path)
		if err == nil {
			if resolved, resolveErr := filepath.EvalSymlinks(target); resolveErr == nil {
				target = resolved
			} else if !errors.Is(resolveErr, os.ErrNotExist) {
				err = resolveErr
			}
		}
		if err == nil {
			for _, otherPath := range otherPaths {
				if samePath(target, otherPath) {
					err = textError("fileAlreadyOpen", "path", target)
					break
				}
			}
		}
		expected, existed := baseline, originalPath != ""
		if err == nil && target != originalPath {
			// Check the destination is a regular file before reading it, so
			// Save as to a device or pipe fails instead of blocking forever.
			info, statErr := os.Lstat(target)
			switch {
			case errors.Is(statErr, os.ErrNotExist):
				existed = false
			case statErr != nil:
				err = statErr
			case !info.Mode().IsRegular():
				err = textError("notRegularTarget")
			default:
				expected, err = readFileBaseline(target)
				existed = err == nil
			}
		}
		var data []byte
		if err == nil {
			data, err = snapshotBytes(snap, enc, bom)
		}
		if err == nil {
			err = saveAtomic(target, data, expected, existed)
		}
		post(func() {
			a.busy.Set(false)
			if err != nil {
				a.showError(err)
				a.startNextOpen()
				return
			}
			d.path, d.baseline, d.savedEncoding, d.bom, d.guessed = target, newFileBaseline(data), enc, bom, false
			d.markSavedIfUnchanged(version)
			if !d.large {
				d.state.Buffer.SetLanguage(editor.LanguageFor(target))
			}
			d.state.Refresh()
			a.addDocumentIfMissing(d)
			a.recordRecent(target)
			a.touch()
			a.setMessage("saved")
			if next != nil {
				next()
			}
			a.startNextOpen()
		})
	}()
}
