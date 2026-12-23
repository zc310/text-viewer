package main

import (
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestForwardedFilesMatchLaunchArguments(t *testing.T) {
	dir := t.TempDir()
	relative := filepath.Join(dir, "relative.txt")
	if got := forwardedFiles([]string{"-encoding", "GBK", "relative.txt"}, dir); !reflect.DeepEqual(got, []string{relative}) {
		t.Fatalf("encoding flag and relative path = %q", got)
	}
	dashName := "-dash.txt"
	if got := forwardedFiles([]string{"--encoding=UTF-8", "--", dashName}, dir); !reflect.DeepEqual(got, []string{filepath.Join(dir, dashName)}) {
		t.Fatalf("-- arguments = %q", got)
	}
	if got := forwardedFiles([]string{"first.json", "second.go"}, dir); !reflect.DeepEqual(got, []string{
		filepath.Join(dir, "first.json"), filepath.Join(dir, "second.go"),
	}) {
		t.Fatalf("multiple files = %q", got)
	}
	if got := forwardedFiles(nil, dir); len(got) != 0 {
		t.Fatalf("no files = %q", got)
	}
}

func TestFilePathsDecodeFileURLs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "中文 文件.txt")
	raw := (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(path), "/")}).String()
	if got := filePaths([]string{raw}, ""); !reflect.DeepEqual(got, []string{path}) {
		t.Fatalf("file URL = %q, want %q", got, path)
	}
	// Positions after -- are files even when their names start with a dash.
	if got := filePaths([]string{"-file.txt"}, ""); !reflect.DeepEqual(got, []string{"-file.txt"}) {
		t.Fatalf("dash file = %q", got)
	}
}
