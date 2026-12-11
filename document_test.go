package main

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestLoadEditAndSaveChineseFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "中文.txt")
	const original = "第一行\r\n第二行\n第三行\r"
	raw, err := encodeText(original, gb2312, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o640); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadFile(path, gb2312)
	if err != nil {
		t.Fatal(err)
	}
	d := newDocument(loaded)
	d.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "中文"})
	data, err := snapshotBytes(d.state.Buffer.Snapshot(), d.encoding, d.bom)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveAtomic(path, data, d.baseline, true); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	decoded, err := decodeText(got, gb2312)
	if err != nil || decoded != "中文"+original {
		t.Fatalf("saved = %q, %v", decoded, err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("permissions changed: %v", info.Mode())
	}
}

func TestEncodingConversionIsAnUnsavedChange(t *testing.T) {
	d := newDocument(&loadedFile{text: "中文", encoding: utf8Encoding})
	if d.modified() {
		t.Fatal("newly loaded document is modified")
	}
	if err := d.setEncoding(gb2312); err != nil || !d.modified() {
		t.Fatalf("encoding change not tracked: %v", err)
	}
	d.state.Buffer.Edit(editor.Edit{Start: len("中文"), End: len("中文"), Text: "😀"})
	if err := d.setEncoding(gbk); err == nil || d.encoding != gb2312 {
		t.Fatalf("failed conversion changed selected encoding: %v, %s", err, d.encoding)
	}
	if _, err := snapshotBytes(d.state.Buffer.Snapshot(), gb2312, false); err == nil {
		t.Fatal("lossy save accepted")
	}
	if err := d.setEncoding(utf8Encoding); err != nil {
		t.Fatal(err)
	}
}

func TestEditDuringSaveStaysUnsaved(t *testing.T) {
	d := newDocument(&loadedFile{text: "已保存", encoding: utf8Encoding})
	version := d.state.Buffer.Version()
	d.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "新"})
	d.markSavedIfUnchanged(version)
	if !d.modified() {
		t.Fatal("an edit made during the save was marked saved")
	}
	d.markSavedIfUnchanged(d.state.Buffer.Version())
	if d.modified() {
		t.Fatal("an unchanged save did not clear the modified state")
	}
}

func TestAtomicSaveRejectsExternalChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.txt")
	baseline := newFileBaseline([]byte("原始内容"))
	other := []byte("其他程序的修改")
	if err := os.WriteFile(path, other, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := saveAtomic(path, []byte("我的修改"), baseline, true); err == nil {
		t.Fatal("overwrote external change")
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(got, other) {
		t.Fatalf("external content changed: %s", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := saveAtomic(path, []byte("我的修改"), baseline, true); err == nil {
		t.Fatal("recreated deleted file")
	}
	if err := saveAtomic(path, []byte("新文件"), fileBaseline{}, false); err != nil {
		t.Fatal(err)
	}
}

func TestAtomicSaveDigestBaselineRejectsExternalChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.log")
	original := []byte("原始内容")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	baseline := fileBaseline{sum: sha256.Sum256(original), hashed: true}
	if err := saveAtomic(path, []byte("我的修改"), baseline, true); err != nil {
		t.Fatalf("save against matching digest: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "我的修改" {
		t.Fatalf("saved content = %q", got)
	}
	if err := os.WriteFile(path, []byte("其他程序"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := saveAtomic(path, []byte("再次修改"), baseline, true); err == nil {
		t.Fatal("overwrote a file changed after the digest baseline")
	}
}

func TestLargeFileOpensAsPlainTextWithoutExtraCopy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large.go")
	text := strings.Repeat("package main\n", largeFileSize/len("package main\n")+1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadFile(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.large || !loaded.baseline.hashed || len(loaded.baseline.data) != 0 {
		t.Fatalf("large file kept a full baseline: %+v", loaded.baseline)
	}
	if d := newDocument(loaded); d.state.Buffer.Language() != nil {
		t.Fatalf("large file still has syntax highlighting: %v", d.state.Buffer.Language())
	}

	smallPath := filepath.Join(dir, "small.go")
	if err := os.WriteFile(smallPath, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	small, err := loadFile(smallPath, "")
	if err != nil {
		t.Fatal(err)
	}
	if small.large || small.baseline.hashed || newDocument(small).state.Buffer.Language() == nil {
		t.Fatal("small source file lost its syntax highlighting or kept a digest baseline")
	}
}

func TestFileSizeText(t *testing.T) {
	for _, tc := range []struct {
		size int64
		want string
	}{
		{1, "1 B"},
		{1 << 10, "1 KiB"},
		{1<<10 + 1, "2 KiB"},
		{1 << 20, "1 MiB"},
		{maxFileSize, "256 MiB"},
	} {
		if got := fileSizeText(tc.size); got != tc.want {
			t.Errorf("fileSizeText(%d) = %q, want %q", tc.size, got, tc.want)
		}
	}
}

func TestReadFileBaselineKeepsOnlyDigestForLargeFiles(t *testing.T) {
	dir := t.TempDir()
	large := filepath.Join(dir, "large.log")
	if err := os.WriteFile(large, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(large, largeFileSize+1); err != nil {
		t.Fatal(err)
	}
	baseline, err := readFileBaseline(large)
	if err != nil || !baseline.hashed || len(baseline.data) != 0 {
		t.Fatalf("large baseline = %+v, %v", baseline, err)
	}
	if same, err := baseline.matches(large); err != nil || !same {
		t.Fatalf("large baseline did not match its file: %v, %v", same, err)
	}

	small := filepath.Join(dir, "small.log")
	if err := os.WriteFile(small, []byte("small"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseline, err = readFileBaseline(small)
	if err != nil || baseline.hashed || string(baseline.data) != "small" {
		t.Fatalf("small baseline = %+v, %v", baseline, err)
	}
}

func TestLoadRejectsOversizedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.log")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, maxFileSize+1); err != nil {
		t.Fatal(err)
	}
	_, err := loadFile(path, "")
	if err == nil || !strings.Contains(err.Error(), fileSizeText(maxFileSize)) {
		t.Fatalf("oversized file error = %v", err)
	}
}

func TestSymbolicLinkLoadsTarget(t *testing.T) {
	dir := t.TempDir()
	path, link := filepath.Join(dir, "target.txt"), filepath.Join(dir, "link.txt")
	if err := os.WriteFile(path, []byte("原始内容"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, link); err != nil {
		t.Skip(err)
	}
	loaded, err := loadFile(link, "")
	if err != nil || loaded.path != path {
		t.Fatalf("resolved = %+v, %v", loaded, err)
	}
	if err := saveAtomic(loaded.path, []byte("新内容"), loaded.baseline, true); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Lstat(link)
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("symlink replaced")
	}
}
