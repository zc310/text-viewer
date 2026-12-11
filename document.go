package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const (
	// largeFileSize is where a document opens as plain text and stops
	// keeping a second complete copy of the file for change detection.
	largeFileSize = 10 << 20 // 10 MiB
	// maxFileSize is the largest file the viewer loads into memory. Larger
	// files would risk exhausting memory before there is anything to show.
	maxFileSize = 256 << 20 // 256 MiB
)

// fileBaseline is the content a document last read or wrote, enough to
// notice when another program changes the file before it is saved. Large
// files keep only a digest, so a second full copy does not stay in memory;
// small files keep their bytes and compare faster.
type fileBaseline struct {
	data   []byte
	sum    [sha256.Size]byte
	hashed bool
}

func newFileBaseline(data []byte) fileBaseline {
	if len(data) > largeFileSize {
		return fileBaseline{sum: sha256.Sum256(data), hashed: true}
	}
	return fileBaseline{data: data}
}

// matches reports whether path still holds the baseline, reading large
// files as a stream rather than into memory.
func (b fileBaseline) matches(path string) (bool, error) {
	if b.hashed {
		f, err := os.Open(path)
		if err != nil {
			return false, err
		}
		defer func() { _ = f.Close() }()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return false, err
		}
		return bytes.Equal(h.Sum(nil), b.sum[:]), nil
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	return bytes.Equal(current, b.data), nil
}

// readFileBaseline reads what a file holds now, keeping its bytes for small
// files and only a digest for large ones.
func readFileBaseline(path string) (fileBaseline, error) {
	info, err := os.Stat(path)
	if err != nil {
		return fileBaseline{}, err
	}
	if info.Size() <= largeFileSize {
		data, err := os.ReadFile(path)
		if err != nil {
			return fileBaseline{}, err
		}
		return newFileBaseline(data), nil
	}
	f, err := os.Open(path)
	if err != nil {
		return fileBaseline{}, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fileBaseline{}, err
	}
	var sum [sha256.Size]byte
	copy(sum[:], h.Sum(nil))
	return fileBaseline{sum: sum, hashed: true}, nil
}

func fileSizeText(size int64) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%d MiB", (size+(1<<20)-1)>>20)
	case size >= 1<<10:
		return fmt.Sprintf("%d KiB", (size+(1<<10)-1)>>10)
	default:
		return fmt.Sprintf("%d B", size)
	}
}

type loadedFile struct {
	path     string
	baseline fileBaseline
	text     string
	encoding textEncoding
	guessed  bool
	bom      bool
	large    bool
}

func loadFile(path string, requested textEncoding) (*loadedFile, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// Save to the link's target rather than replacing the symlink.
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, textError("selectRegularFile")
	}
	if info.Size() > maxFileSize {
		return nil, textError("fileTooLarge", "size", fileSizeText(info.Size()), "limit", fileSizeText(maxFileSize))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// The file may have grown since Stat; check again before displaying it.
	if len(raw) > maxFileSize {
		return nil, textError("fileTooLarge", "size", fileSizeText(int64(len(raw))), "limit", fileSizeText(maxFileSize))
	}
	enc, guessed := requested, false
	if enc == "" {
		enc, guessed, err = detectEncoding(raw)
		if err != nil {
			return nil, err
		}
	}
	text, err := decodeText(raw, enc)
	if err != nil {
		return nil, err
	}
	return &loadedFile{
		path: path, baseline: newFileBaseline(raw), text: text,
		encoding: enc, guessed: guessed, bom: hasUTF16BOM(raw),
		large: len(raw) > largeFileSize,
	}, nil
}

type document struct {
	path          string
	baseline      fileBaseline // for external-change checks, updated after save
	state         *editor.State
	editable      *ui.Signal[bool]
	encoding      textEncoding // encoding selected for the next save
	savedEncoding textEncoding
	bom           bool
	guessed       bool
	large         bool
}

func newDocument(f *loadedFile) *document {
	buf := editor.NewBuffer(f.text)
	// Syntax highlighting scans the whole buffer, so a large file opens as
	// plain text instead.
	if !f.large {
		buf.SetLanguage(editor.LanguageForText(f.path, f.text))
	}
	buf.MarkSaved()
	return &document{
		path: f.path, baseline: f.baseline, encoding: f.encoding, savedEncoding: f.encoding,
		bom: f.bom, guessed: f.guessed, large: f.large, editable: ui.NewSignal(false),
		state: &editor.State{
			Buffer: buf, ReadOnly: true, LineNumbers: editor.LineNumbersOn,
			NoAutoClose: true, NoIndentGuides: true, NoScrollPastEnd: true,
			KeepScrollbars: true, Label: tr("textContent"),
			Placeholder: tr("placeholder", "shortcut", ui.ShortcutText(ui.Cmd, ui.KeyO)),
			Bindings: []editor.Binding{
				{Mods: ui.Cmd, Key: ui.KeyE, Command: editor.NoCommand},
			},
		},
	}
}

func (d *document) modified() bool {
	return d.state.Buffer.Modified() || d.encoding != d.savedEncoding
}

// markSavedIfUnchanged clears the buffer's modified state only if it still
// holds the version that was written, so an edit made while saving is not
// lost from the unsaved state.
func (d *document) markSavedIfUnchanged(version uint64) {
	if d.state.Buffer.Version() == version {
		d.state.Buffer.MarkSaved()
	}
}

func (d *document) setEncoding(enc textEncoding) error {
	var text bytes.Buffer
	if _, err := d.state.Buffer.WriteTo(&text); err != nil {
		return err
	}
	if _, err := encodeText(text.String(), enc, d.bomFor(enc)); err != nil {
		return err
	}
	d.encoding, d.guessed = enc, false
	return nil
}

func (d *document) bomFor(enc textEncoding) bool {
	if enc != utf16LE && enc != utf16BE {
		return false
	}
	if d.savedEncoding == utf16LE || d.savedEncoding == utf16BE {
		return d.bom
	}
	return true // newly converted UTF-16 includes a signature
}

func snapshotBytes(snap editor.Snapshot, enc textEncoding, bom bool) ([]byte, error) {
	var text bytes.Buffer
	if _, err := snap.WriteTo(&text); err != nil {
		return nil, err
	}
	return encodeText(text.String(), enc, bom)
}

// saveAtomic stages a complete file before replacing the destination. expected
// is the last observed content (zero for a destination that did not exist).
// It prevents overwriting a file changed by another program since it was read.
func saveAtomic(path string, data []byte, expected fileBaseline, existed bool) error {
	check := func() (fs.FileMode, error) {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			if existed {
				return 0, textError("fileDeleted")
			}
			return 0o644, nil
		}
		if err != nil {
			return 0, err
		}
		if !info.Mode().IsRegular() {
			return 0, textError("notRegularTarget")
		}
		if !existed {
			return 0, textError("externalChange")
		}
		same, err := expected.matches(path)
		if err != nil {
			return 0, err
		}
		if !same {
			return 0, textError("externalChange")
		}
		if info.Mode().Perm()&0o222 == 0 {
			return 0, textError("fileReadOnly")
		}
		return info.Mode().Perm(), nil
	}
	mode, err := check()
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".text-viewer-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	// The temporary file is removed after a successful rename too, where
	// there is nothing left to remove, and closing it again on the error
	// paths is harmless: both errors are deliberately ignored.
	defer func() { _ = os.Remove(name) }()
	defer func() { _ = tmp.Close() }()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Chmod(mode); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if _, err = check(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
