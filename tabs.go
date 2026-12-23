package main

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Cyenoch/mygoicons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SingleLine cuts long names with an ellipsis; NoWrap with MaxLines would
// draw past the tab and overlap its neighbors.
var tabTextStyle = s.Of(s.MaxWidth(220), s.SingleLine(true))

type openRequest struct {
	path     string
	encoding textEncoding
}

type openDocument struct {
	path string
	doc  *document
}

func documentName(d *document) string {
	if d.path == "" {
		return tr("untitledFile")
	}
	return filepath.Base(d.path)
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func (a *app) tabName(d *document) string {
	a.revision.Get()
	name := documentName(d)
	if d.path != "" {
		for _, other := range a.documents.Get() {
			if other != d && samePath(documentName(other), name) {
				name = d.path
				break
			}
		}
	}
	return name
}

func (a *app) tabLabel(d *document) string {
	name := a.tabName(d)
	d.state.Version()
	if d.modified() {
		name += " •"
	}
	return name
}

func (a *app) drawTabs() {
	ui.Show(func() bool { return len(a.documents.Get()) > 1 }, func() {
		ui.Box().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true),
			s.Overflow(s.ScrollX), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
			tabs := ui.TabsBase(a.selected)
			tabs.List.Label(tr("openFiles")).Style(s.Gap(2)).
				OnChange(func() { a.selectIndex(a.selected.Peek()) }).
				Children(func() {
					ui.For(a.documents, func(d *document) *document { return d }, func(d *document) {
						ui.Row().Style(s.Align(s.Center), s.NoShrink(true)).Children(func() {
							tab := tabs.Tab().Label(func() string { return a.tabLabel(d) }).
								Tooltip(func() string {
									a.revision.Get()
									return d.path
								}).
								Style(s.Padding(7, 10), s.Radius(5),
									s.Hover(s.Background(s.Palette.SurfaceHover)),
									s.Checked(s.Background(s.Palette.SurfacePressed))).
								OnKey(func(k ui.KeyEvent) bool {
									if k.Mods == 0 && (k.Key == ui.KeyDelete || k.Key == ui.KeyBackspace) {
										a.closeDocument(d)
										return true
									}
									return false
								}).
								Children(func() {
									ui.Text(func() string { return a.tabLabel(d) }).
										Style(tabTextStyle)
								})
							ui.Watch(func() bool { return a.doc.Get() == d }, func(active, _ bool) {
								if active {
									tab.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
								}
							})
							ui.Button("").Label(func() string {
								return tr("closeNamedFile", "name", a.tabName(d))
							}).Disabled(a.busy).Style(s.Padding(4), s.BorderWidth(0),
								s.Background(s.Transparent)).OnClick(func() { a.closeDocument(d) }).
								Children(func() {
									ui.Icon(lucide.X()).Style(s.Width(14), s.Height(14))
								})
						})
					})
				})
		})
	})
}

func (a *app) selectIndex(index int) {
	docs := a.documents.Peek()
	if index >= 0 && index < len(docs) {
		a.selectDocument(docs[index])
	}
}

func (a *app) selectDocument(d *document) {
	index := slices.Index(a.documents.Peek(), d)
	if index < 0 {
		return
	}
	a.selected.Set(index)
	if a.doc.Peek() != d {
		a.selection++
		a.doc.Set(d)
	}
}

func (a *app) cycleDocument(delta int) {
	docs := a.documents.Peek()
	if len(docs) < 2 {
		return
	}
	index := slices.Index(docs, a.doc.Peek())
	if index < 0 {
		index = 0
	}
	a.selectIndex((index + delta + len(docs)) % len(docs))
}

func (a *app) addDocumentIfMissing(d *document) {
	docs := a.documents.Peek()
	if slices.Contains(docs, d) {
		return
	}
	docs = append(slices.Clone(docs), d)
	a.documents.Set(docs)
	if a.doc.Peek() == d {
		a.selected.Set(len(docs) - 1)
	}
}

func (a *app) closeDocument(d *document) {
	if a.busy.Peek() {
		return
	}
	a.confirmDiscardDocument(d, func() {
		docs := a.documents.Peek()
		index := slices.Index(docs, d)
		if index < 0 {
			// The initial empty editor is not a tab.
			if a.doc.Peek() == d {
				a.doc.Set(newDocument(&loadedFile{encoding: utf8Encoding}))
				a.setMessage("start")
			}
			return
		}
		docs = slices.Delete(slices.Clone(docs), index, index+1)
		a.documents.Set(docs)
		if len(docs) == 0 {
			a.selected.Set(0)
			a.selection++
			a.doc.Set(newDocument(&loadedFile{encoding: utf8Encoding}))
			a.setMessage("start")
		} else if a.doc.Peek() == d {
			a.selectIndex(min(index, len(docs)-1))
		} else {
			a.selected.Set(slices.Index(docs, a.doc.Peek()))
		}
	})
}

// Confirm each document in turn. No tab is removed until the window closes,
// so cancelling a later confirmation leaves every working document open.
func (a *app) confirmCloseAll(done func()) {
	docs := slices.Clone(a.documents.Peek())
	if d := a.doc.Peek(); d.modified() && !slices.Contains(docs, d) {
		docs = append(docs, d)
	}
	var confirmNext func(int)
	confirmNext = func(index int) {
		if index == len(docs) {
			done()
			return
		}
		a.confirmDiscardDocument(docs[index], func() { confirmNext(index + 1) })
	}
	confirmNext(0)
}

func (a *app) openPaths(paths []string) {
	for _, path := range paths {
		if path != "" && !a.isOpening(path) {
			a.pendingOpens = append(a.pendingOpens, openRequest{path: path, encoding: a.openEncoding.Peek()})
		}
	}
	a.startNextOpen()
}

// isOpening reports whether path is already queued or being read. MyGo also
// reports forwarded files whose extension is registered, so the same path can
// arrive both from OnSecondInstance and OnOpenFile.
func (a *app) isOpening(path string) bool {
	if a.opening != "" && sameOpenPath(a.opening, path) {
		return true
	}
	for _, req := range a.pendingOpens {
		if sameOpenPath(req.path, path) {
			return true
		}
	}
	return false
}

func sameOpenPath(first, second string) bool {
	if abs, err := filepath.Abs(first); err == nil {
		first = abs
	}
	if abs, err := filepath.Abs(second); err == nil {
		second = abs
	}
	return samePath(first, second)
}

// Opens are serialized with saves and reloads. OS open-file events and file
// drops arriving during an operation stay queued instead of being lost.
func (a *app) startNextOpen() {
	if a.context == nil || a.busy.Peek() || len(a.pendingOpens) == 0 || (a.win != nil && a.win.IsDestroyed()) {
		return
	}
	req := a.pendingOpens[0]
	a.pendingOpens = a.pendingOpens[1:]
	a.opening = req.path
	if d := a.doc.Peek(); d.path == "" && d.modified() {
		a.addDocumentIfMissing(d)
	}
	selection := a.selection
	var existing []openDocument
	for _, d := range a.documents.Peek() {
		if d.path != "" {
			existing = append(existing, openDocument{path: d.path, doc: d})
		}
	}
	a.busy.Set(true)
	a.setMessage("reading")
	post := a.context.Post
	go func() {
		d, loaded, err := openFileOrDocument(req, existing)
		post(func() {
			a.opening = ""
			a.busy.Set(false)
			if err != nil {
				a.showError(err)
				a.startNextOpen()
				return
			}
			if d == nil {
				d = newDocument(loaded)
				a.addDocumentIfMissing(d)
			}
			// Do not steal focus if the user switched tabs during the read.
			if a.selection == selection {
				a.selectDocument(d)
			}
			a.recordRecent(d.path)
			a.setMessage("opened")
			if d.large {
				a.setMessage("largeFileOpened")
			}
			if d.guessed {
				a.setMessage("encodingGuess")
			}
			a.startNextOpen()
		})
	}()
}

// Check the absolute path and symlink target before reading: reopening an
// already open document must preserve its buffer even if its file vanished
// or the requested encoding would not decode it.
func openFileOrDocument(req openRequest, existing []openDocument) (*document, *loadedFile, error) {
	path, err := filepath.Abs(req.path)
	if err != nil {
		return nil, nil, err
	}
	match := func(path string) *document {
		for _, item := range existing {
			if samePath(path, item.path) {
				return item.doc
			}
		}
		return nil
	}
	if d := match(path); d != nil {
		return d, nil, nil
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		if d := match(resolved); d != nil {
			return d, nil, nil
		}
	}
	loaded, err := loadFile(path, req.encoding)
	return nil, loaded, err
}

func (a *app) reloadDocument(d *document, enc textEncoding) {
	a.busy.Set(true)
	a.setMessage("reading")
	post := a.context.Post
	go func() {
		loaded, err := loadFile(d.path, enc)
		post(func() {
			a.busy.Set(false)
			if err != nil {
				a.showError(err)
				a.startNextOpen()
				return
			}
			replacement := newDocument(loaded)
			replacement.editable.Set(d.editable.Peek())
			docs := slices.Clone(a.documents.Peek())
			if index := slices.Index(docs, d); index >= 0 {
				docs[index] = replacement
				a.documents.Set(docs)
			}
			if a.doc.Peek() == d {
				a.doc.Set(replacement)
			}
			a.setMessage("opened")
			if loaded.large {
				a.setMessage("largeFileOpened")
			}
			if loaded.guessed {
				a.setMessage("encodingGuess")
			}
			a.startNextOpen()
		})
	}()
}
