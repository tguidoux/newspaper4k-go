package helpers

import (
	"bytes"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding"
	"golang.org/x/text/transform"
)

// utf8BOM is the byte order mark of a UTF-8 document. It is not part of the
// text: kept, it shows up as U+FEFF at the start of the extracted title.
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// metaScanBytes is how much of a document is scanned for a charset
// declaration, the same window as the HTML standard's prescan.
const metaScanBytes = 1024

// NonHTMLMediaType returns the media type declared by the Content-Type
// header of an article response when it is not an HTML document, or "" when
// the response may be HTML.
//
// A link of a source's article list can point at a file the site serves with
// its real type (a PDF press release, an image, an archive). Such a body is
// not a web page: parsed as HTML, its bytes end up in the article's text,
// where they defeat every text treatment downstream. A header that is
// missing or cannot be parsed is accepted: many servers send none, and the
// body is then the only evidence of what the page is.
func NonHTMLMediaType(header http.Header) string {
	contentType := header.Get("Content-Type")
	if contentType == "" {
		return ""
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}
	mediaType = strings.ToLower(mediaType)
	if mediaType == "text/html" || mediaType == "application/xhtml+xml" {
		return ""
	}
	return mediaType
}

// DecodeHTMLBody returns the HTML document in result as valid UTF-8.
//
// The document is decoded with the charset it declares: a byte order mark,
// the charset parameter of the Content-Type header, or a <meta charset> /
// <meta http-equiv="content-type"> tag near the top of the page.
//
// A document that declares no charset is kept as it is when it is already
// valid UTF-8, so UTF-8 and ASCII pages stay byte-for-byte identical (the
// HTML is stored and compared as a string). One that declares none and is not
// valid UTF-8 is decoded as Windows-1252, the HTML default: such pages used
// to be read as if they were UTF-8, so their text carried invalid byte
// sequences and every consumer that stores it as text (a database with UTF-8
// encoding, a JSON column) rejected the article.
func DecodeHTMLBody(result *FetchResult) string {
	body := result.Body
	if len(body) == 0 {
		return ""
	}

	// A UTF-8 byte order mark is not part of the text: drop it before
	// anything looks at the bytes, so UTF-8 documents (marked or not) are
	// handled the same way.
	body = bytes.TrimPrefix(body, utf8BOM)
	contentType := result.Header.Get("Content-Type")
	if !declaresCharset(body, contentType) && utf8.Valid(body) {
		return string(body)
	}
	e, _, _ := charset.DetermineEncoding(body, contentType)
	if e == encoding.Nop {
		return string(body)
	}
	decoded, err := io.ReadAll(transform.NewReader(bytes.NewReader(body), e.NewDecoder()))
	if err != nil {
		// A byte sequence the declared charset cannot decode is kept as it
		// is: the caller's UTF-8 checks then apply to it, as before.
		return string(body)
	}
	return string(decoded)
}

// declaresCharset reports whether a byte order mark, the Content-Type header
// or a meta tag at the start of the document declares a charset.
func declaresCharset(body []byte, contentType string) bool {
	// A UTF-8 byte order mark is stripped before this is called; UTF-16 ones
	// remain and are declarations of their own.
	if bytes.HasPrefix(body, []byte{0xFE, 0xFF}) || bytes.HasPrefix(body, []byte{0xFF, 0xFE}) {
		return true
	}
	if _, params, err := mime.ParseMediaType(contentType); err == nil {
		if _, ok := params["charset"]; ok {
			return true
		}
	}
	return metaCharset(body[:min(len(body), metaScanBytes)]) != ""
}

// metaCharset returns the charset declared by the first <meta charset> or
// <meta http-equiv="content-type" content="…; charset=…"> tag of an HTML
// document's start, or "".
func metaCharset(head []byte) string {
	z := html.NewTokenizer(bytes.NewReader(head))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return ""
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			if !bytes.Equal(name, []byte("meta")) {
				continue
			}
			attrs := map[string]string{}
			for hasAttr {
				var key, val []byte
				key, val, hasAttr = z.TagAttr()
				attrs[strings.ToLower(string(key))] = strings.TrimSpace(string(val))
			}
			if cs := attrs["charset"]; cs != "" {
				return cs
			}
			if strings.EqualFold(attrs["http-equiv"], "content-type") {
				if _, params, err := mime.ParseMediaType(attrs["content"]); err == nil {
					return params["charset"]
				}
			}
		}
	}
}
