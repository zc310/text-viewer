package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestEncodingRoundTrip(t *testing.T) {
	for _, enc := range encodings {
		t.Run(string(enc), func(t *testing.T) {
			text := "中文文本 ABC 123\r\n第二行\n"
			data, err := encodeText(text, enc, true)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decodeText(data, enc)
			if err != nil || got != text {
				t.Fatalf("round trip: %q, %v", got, err)
			}
		})
	}
	for _, enc := range []textEncoding{utf8Encoding, utf8BOM, gb18030, utf16LE, utf16BE} {
		t.Run(string(enc)+" supplementary", func(t *testing.T) {
			text := "中文 😀 𠀀"
			data, err := encodeText(text, enc, true)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decodeText(data, enc)
			if err != nil || got != text {
				t.Fatalf("supplementary round trip: %q, %v", got, err)
			}
		})
	}
}

func TestKnownGB2312Bytes(t *testing.T) {
	raw := []byte{0xc4, 0xe3, 0xba, 0xc3, 0xa1, 0xa4, 0xa1, 0xaa}
	const text = "你好・―"
	got, err := decodeText(raw, gb2312)
	if err != nil || got != text {
		t.Fatalf("decode = %q, %v", got, err)
	}
	data, err := encodeText(text, gb2312, false)
	if err != nil || !bytes.Equal(data, raw) {
		t.Fatalf("encode = %x, %v", data, err)
	}
	count := 0
	for a := 0xa1; a <= 0xf7; a++ {
		for b := 0xa1; b <= 0xfe; b++ {
			if validGB2312Pair(byte(a), byte(b)) {
				count++
			}
		}
	}
	if count != 7445 {
		t.Fatalf("GB2312 assigned pairs: %d", count)
	}
}

func TestRejectInvalidAndUnrepresentableText(t *testing.T) {
	for _, tc := range []struct {
		enc textEncoding
		raw []byte
	}{
		{utf8Encoding, []byte{0xff}}, {gbk, []byte{0x81}}, {gb18030, []byte{0xff}},
		{big5, []byte{0x81}}, {gb2312, []byte{0xa2, 0xa1}}, // GBK extension in a GB2312 hole
		{utf16LE, []byte{0x00}}, {utf16LE, []byte{0x00, 0xd8}},
		{utf16BE, []byte{0xdc, 0x00}}, {utf16LE, []byte{0xfe, 0xff}},
	} {
		if _, err := decodeText(tc.raw, tc.enc); err == nil {
			t.Errorf("%s accepted invalid bytes %x", tc.enc, tc.raw)
		}
	}
	for _, tc := range []struct {
		enc  textEncoding
		text string
	}{
		{gb2312, "囧"}, {gb2312, "·"}, {gb2312, "—"}, {gbk, "😀"}, {big5, "😀"},
	} {
		if _, err := encodeText(tc.text, tc.enc, false); err == nil {
			t.Errorf("%s accepted %q", tc.enc, tc.text)
		}
	}
}

func TestDetectEncoding(t *testing.T) {
	for _, tc := range []struct {
		enc     textEncoding
		text    string
		bom     bool
		want    textEncoding
		guessed bool
	}{
		{utf8Encoding, "你好，文本查看器\n", false, utf8Encoding, false},
		{utf8BOM, "你好\n", false, utf8BOM, false},
		{utf16LE, "你好\n", true, utf16LE, false},
		{utf16BE, "你好\n", true, utf16BE, false},
		{utf16LE, "hello 中文\n", false, utf16LE, true},
		{utf16BE, "hello 中文\n", false, utf16BE, true},
		{gb2312, "中文文件测试，打开查看和编辑，保存成功。\r\n", false, gb18030, true},
		{gbk, "中文文件测试，打开查看和编辑，保存成功。\r\n", false, gb18030, true},
		{gb18030, "中文文件测试 😀\n", false, gb18030, true},
		{big5, "這是一個繁體中文文件，歡迎使用文字編輯器。\r\n", false, big5, true},
	} {
		t.Run(string(tc.enc)+tc.text, func(t *testing.T) {
			data, err := encodeText(tc.text, tc.enc, tc.bom)
			if err != nil {
				t.Fatal(err)
			}
			got, guessed, err := detectEncoding(data)
			if err != nil || got != tc.want || guessed != tc.guessed {
				t.Fatalf("detect = %s, %v, %v; want %s, %v", got, guessed, err, tc.want, tc.guessed)
			}
		})
	}
	if _, _, err := detectEncoding([]byte{0xff}); err == nil {
		t.Fatal("invalid text should require explicit encoding")
	}
}

func TestUTF16BOMPreservation(t *testing.T) {
	for _, enc := range []textEncoding{utf16LE, utf16BE} {
		for _, bom := range []bool{false, true} {
			data, err := encodeText("文字\r\n😀", enc, bom)
			if err != nil {
				t.Fatal(err)
			}
			if hasUTF16BOM(data) != bom {
				t.Fatalf("BOM = %x, expected %v", data, bom)
			}
			text, err := decodeText(data, enc)
			if err != nil || !strings.Contains(text, "😀") {
				t.Fatalf("decode = %q, %v", text, err)
			}
		}
	}
}
