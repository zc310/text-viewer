package main

import (
	"embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

//go:embed locales/*.json
var localeFiles embed.FS

func TestTranslationCatalogs(t *testing.T) {
	read := func(tag string) map[string]string {
		t.Helper()
		data, err := localeFiles.ReadFile("locales/" + tag + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Fatal(err)
		}
		messages := make(map[string]string)
		for key, value := range raw {
			if strings.HasPrefix(key, "@") {
				continue
			}
			var text string
			if err := json.Unmarshal(value, &text); err != nil {
				t.Fatal(err)
			}
			messages[key] = text
		}
		return messages
	}
	args := func(text string) []string {
		t.Helper()
		message, err := i18n.ParseMessage(text)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, arg := range message.Args() {
			names = append(names, arg.Name)
		}
		slices.Sort(names)
		return names
	}
	source := read("zh-Hans")
	for _, lang := range []string{"en", "zh-Hant", "zh-Hans"} {
		messages := read(lang)
		if len(messages) != len(source) {
			t.Errorf("%s: %d messages; source has %d", lang, len(messages), len(source))
		}
		for key, text := range source {
			translation := messages[key]
			if translation == "" {
				t.Errorf("%s: missing %s", lang, key)
				continue
			}
			if !slices.Equal(args(text), args(translation)) {
				t.Errorf("%s/%s: placeholder names differ", lang, key)
			}
			if _, actual, ok := translations.Message(lang, key); !ok || actual != lang {
				t.Errorf("%s/%s fell back to %s", lang, key, actual)
			}
		}
	}
}

func TestLiveLocaleSwitchPreservesEditingAndAbout(t *testing.T) {
	a := newApp()
	d := newDocument(&loadedFile{path: "demo.go", text: "// 中文\npackage main\n", encoding: utf8Encoding})
	a.doc.Set(d)
	tt := ui.NewTester(a.view, 1080, 760)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Type("修改")
	d.state.GoTo(editor.Pos{Line: 1, Col: 3})
	a.setMessage("nextOpenEncoding", "encoding", "GB2312")
	tt.Frame()
	original, cursor := d.state.Buffer.String(), d.state.CursorPos()

	for _, lang := range []struct {
		tag, open, more, about, close, unsaved, notice string
	}{
		{"en", "Open", "More", "About", "Close", "Unsaved", "Next open: GB2312"},
		{"zh-Hant", "開啟", "更多", "關於", "關閉", "尚未儲存", "下次開啟：GB2312"},
		{"zh-Hans", "打开", "更多", "关于", "关闭", "未保存", "下次打开：GB2312"},
	} {
		tt.SetLocale(lang.tag)
		if !tt.HasExactText(lang.open) || !tt.HasText(lang.unsaved) || !tt.HasText(lang.notice) {
			t.Fatalf("%s interface not translated: %q", lang.tag, tt.Texts())
		}
		// The toolbar folds its last buttons into More when localized labels no
		// longer fit, as they may not with another platform's font metrics.
		if err := tt.Click(lang.about); err != nil {
			if moreErr := tt.Click(lang.more); moreErr != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem(lang.about); err != nil {
				t.Fatal(err)
			}
		}
		// Localize an already-open dialog as well as a newly-opened one.
		tt.SetLocale("en")
		if !a.showAbout.Peek() || !tt.HasText("Version: "+version) || !tt.HasText("Desktop UI:") {
			t.Fatalf("open About dialog did not translate: %q", tt.Texts())
		}
		tt.SetLocale(lang.tag)
		if err := tt.Click(lang.close); err != nil {
			t.Fatal(err)
		}
		if a.doc.Peek() != d || d.state.Buffer.String() != original || !d.modified() ||
			d.state.CursorPos() != cursor || !d.editable.Peek() {
			t.Fatal("locale switch lost the document, cursor, or editing state")
		}
	}
	// Undo history also survives localization.
	d.state.Run(editor.Undo)
	tt.Frame()
	if d.state.Buffer.String() != "// 中文\npackage main\n" {
		t.Fatal("locale switch discarded undo history")
	}
}

func TestLocalizedErrorsAndEditorControls(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1080, 760)
	t.Cleanup(func() { tt.SetLocale("") })
	cause := errors.New("detail")
	a.message.Set(&notice{err: wrapTextError(cause, "encodeFailed", "encoding", "GBK")})
	for _, lang := range []struct{ tag, errorText, goTo string }{
		{"en", "Could not convert to GBK: detail", "Go to line"},
		{"zh-Hant", "無法轉換為 GBK: detail", "跳行"},
		{"zh-Hans", "无法转换为 GBK: detail", "跳行"},
	} {
		tt.SetLocale(lang.tag)
		if !tt.HasText(lang.errorText) {
			t.Fatalf("error did not translate: %q", tt.Texts())
		}
		if err := tt.Click(lang.goTo); err != nil {
			t.Fatal(err)
		}
		// The status inside the bar comes from MyGo's bundled translations.
		expected := map[string]string{
			"en": "Current line 1 of 1, column 1", "zh-Hans": "第 1 行，共 1 行，第 1 列",
			"zh-Hant": "第 1 行，共 1 行，第 1 欄",
		}[lang.tag]
		if !tt.HasText(expected) {
			t.Fatalf("%s built-in go-to bar not translated: %q", lang.tag, tt.Texts())
		}
		tt.Key(0, ui.KeyEscape)
	}
	tt.SetLocale("en")
	_, err := encodeText("😀", gbk, false)
	if err == nil || !strings.Contains(err.Error(), "GBK cannot represent") || !strings.Contains(err.Error(), "U+1F600") {
		t.Fatalf("encoding error not localized: %v", err)
	}
	if !errors.Is(wrapTextError(cause, "encodeFailed", "encoding", "GBK"), cause) {
		t.Fatal("localized wrapper lost the original error")
	}
}

func TestLanguageMenu(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1080, 760)
	defer func() {
		mygo.App.SetLocale("zh-Hans")
		_ = mygo.App.ChosenLocale()
	}()
	if err := tt.Click("显示"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("语言", "English"); err != nil {
		t.Fatal(err)
	}
	if got := mygo.App.ChosenLocale(); got != "en" {
		t.Fatalf("language menu selected %s, expected en", got)
	}
}
