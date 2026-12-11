package helpers

import (
	"net/http"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
)

// encode returns s encoded with e, for building single-byte test pages.
func encode(t *testing.T, e encoding.Encoding, s string) []byte {
	t.Helper()
	enc, err := e.NewEncoder().Bytes([]byte(s))
	if err != nil {
		t.Fatalf("encoding %q: %v", s, err)
	}
	return enc
}

// page returns text wrapped in a minimal HTML document.
func page(text string) string {
	return "<html><head></head><body>" + text + "</body></html>"
}

func TestDecodeHTMLBody(t *testing.T) {
	const greek = "άέή"
	tests := []struct {
		name        string
		contentType string
		body        []byte
		want        string
	}{
		{
			name:        "declared utf-8 is unchanged",
			contentType: "text/html; charset=utf-8",
			body:        []byte(page("Café")),
			want:        page("Café"),
		},
		{
			name:        "undeclared valid utf-8 is unchanged",
			contentType: "text/html",
			body:        []byte(page("Café")),
			want:        page("Café"),
		},
		{
			name:        "charset in the content-type header",
			contentType: "text/html; charset=windows-1252",
			body:        encode(t, charmap.Windows1252, page("µ café")),
			want:        page("µ café"),
		},
		{
			name:        "charset in a meta tag",
			contentType: "text/html",
			body: []byte(`<html><head><meta charset="iso-8859-7"></head><body>` +
				string(encode(t, charmap.ISO8859_7, greek)) + "</body></html>"),
			want: `<html><head><meta charset="iso-8859-7"></head><body>` + greek + "</body></html>",
		},
		{
			name:        "charset in a meta http-equiv tag",
			contentType: "text/html",
			body: []byte(`<html><head><meta http-equiv="Content-Type" content="text/html; charset=windows-1252"></head><body>` +
				string(encode(t, charmap.Windows1252, "µ")) + "</body></html>"),
			want: `<html><head><meta http-equiv="Content-Type" content="text/html; charset=windows-1252"></head><body>` +
				"µ" + "</body></html>",
		},
		{
			name:        "undeclared invalid utf-8 falls back to windows-1252",
			contentType: "text/html",
			body:        encode(t, charmap.Windows1252, page("café µ")),
			want:        page("café µ"),
		},
		{
			name:        "utf-8 byte order mark is removed",
			contentType: "text/html; charset=utf-8",
			body:        append([]byte{0xEF, 0xBB, 0xBF}, []byte(page("x"))...),
			want:        page("x"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{}
			if tt.contentType != "" {
				header.Set("Content-Type", tt.contentType)
			}
			got := DecodeHTMLBody(&FetchResult{Header: header, Body: tt.body})
			if got != tt.want {
				t.Errorf("DecodeHTMLBody() = %q, want %q", got, tt.want)
			}
			if !utf8.ValidString(got) {
				t.Errorf("DecodeHTMLBody() is not valid UTF-8: %q", got)
			}
		})
	}
}

func TestDecodeHTMLBodyEmpty(t *testing.T) {
	if got := DecodeHTMLBody(&FetchResult{}); got != "" {
		t.Errorf("empty body = %q, want empty", got)
	}
}

func TestMetaCharset(t *testing.T) {
	cases := map[string]string{
		`<html><head><meta charset="utf-8">`:                                                     "utf-8",
		`<html><head><META CHARSET='iso-8859-1'>`:                                                "iso-8859-1",
		`<html><head><meta http-equiv="content-type" content="text/html; charset=windows-1253">`: "windows-1253",
		`<html><head><title>No charset</title>`:                                                  "",
	}
	for doc, want := range cases {
		if got := metaCharset([]byte(doc)); got != want {
			t.Errorf("metaCharset(%q) = %q, want %q", doc, got, want)
		}
	}
}

func TestDeclaresCharset(t *testing.T) {
	const plain = "<html><body>x</body></html>"
	if !declaresCharset([]byte(plain), "text/html; charset=utf-8") {
		t.Error("a charset in the header is a declaration")
	}
	if declaresCharset([]byte(plain), "text/html") {
		t.Error("no declaration expected")
	}
	if !declaresCharset([]byte(`<meta charset="utf-8">`), "text/html") {
		t.Error("a meta charset is a declaration")
	}
	if !declaresCharset([]byte{0xFE, 0xFF, '<', 'h'}, "") {
		t.Error("a UTF-16 byte order mark is a declaration")
	}
}

func TestNonHTMLMediaType(t *testing.T) {
	cases := map[string]struct {
		contentType string
		want        string
	}{
		"html":                {"text/html; charset=utf-8", ""},
		"html, upper case":    {"Text/HTML", ""},
		"xhtml":               {"application/xhtml+xml; charset=utf-8", ""},
		"pdf":                 {"application/pdf;charset=utf-8", "application/pdf"},
		"pdf with parameters": {"application/pdf; charset=binary", "application/pdf"},
		"image":               {"image/png", "image/png"},
		"json":                {"application/json", "application/json"},
		"plain text":          {"text/plain; charset=utf-8", "text/plain"},
		"octet-stream":        {"application/octet-stream", "application/octet-stream"},
	}
	for name, c := range cases {
		header := http.Header{}
		header.Set("Content-Type", c.contentType)
		if got := NonHTMLMediaType(header); got != c.want {
			t.Errorf("%s: NonHTMLMediaType(%q) = %q, want %q", name, c.contentType, got, c.want)
		}
	}

	// Without a usable header the body is the only evidence of the type.
	for name, header := range map[string]http.Header{
		"no header":        {},
		"empty header":     {"Content-Type": {""}},
		"malformed header": {"Content-Type": {"text/html; charset=\xff"}},
	} {
		if got := NonHTMLMediaType(header); got != "" {
			t.Errorf("%s: NonHTMLMediaType() = %q, want an accepted response", name, got)
		}
	}
}
