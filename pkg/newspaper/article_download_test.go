package newspaper

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tguidoux/newspaper4k-go/pkg/configuration"
)

func newDownloadArticle(url string, config *configuration.Configuration) *Article {
	return &Article{URL: url, Config: config}
}

func TestDownloadTimesOutOnUnresponsiveServer(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer server.Close()
	defer close(release)

	config := configuration.NewConfiguration()
	config.RequestsParams.Timeout = 1
	article := newDownloadArticle(server.URL, config)

	done := make(chan error, 1)
	go func() { done <- article.Download() }()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected a timeout error")
		}
		if article.DownloadState != FailedResponse {
			t.Errorf("expected FailedResponse, got %v", article.DownloadState)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Download did not honor the configured timeout")
	}
}

func TestDownloadRejectsOversizedBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html><body>" + strings.Repeat("a", 4096) + "</body></html>"))
	}))
	defer server.Close()

	config := configuration.NewConfiguration()
	config.RequestsParams.MaxBodyBytes = 1024
	article := newDownloadArticle(server.URL, config)

	if err := article.Download(); err == nil {
		t.Fatal("expected an error for an oversized body")
	}
	if article.DownloadState != FailedResponse || article.Doc != nil {
		t.Errorf("expected failed download without a document, got state %v", article.DownloadState)
	}
}

func TestDownloadSendsConfiguredHeaders(t *testing.T) {
	const page = "<html><head><title>Hello</title></head><body><p>World</p></body></html>"
	var gotUserAgent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserAgent = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(page))
	}))
	defer server.Close()

	config := configuration.NewConfiguration()
	config.RequestsParams.Headers = map[string]string{"User-Agent": "test-agent"}
	article := newDownloadArticle(server.URL, config)

	if err := article.Download(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotUserAgent != "test-agent" {
		t.Errorf("expected configured User-Agent, got %q", gotUserAgent)
	}
	if article.DownloadState != Success || article.Doc == nil {
		t.Fatalf("expected successful download with a document")
	}
	if got := article.Doc.Find("title").Text(); got != "Hello" {
		t.Errorf("expected parsed title %q, got %q", "Hello", got)
	}
}

func TestDownloadFailsOnHTTPErrorWhenSuccessOnly(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "gone", http.StatusNotFound)
	}))
	defer server.Close()

	article := newDownloadArticle(server.URL, configuration.NewConfiguration())
	if err := article.Download(); err == nil {
		t.Fatal("expected an error for a 404 response")
	}
	if article.DownloadState != FailedResponse {
		t.Errorf("expected FailedResponse, got %v", article.DownloadState)
	}
}

// A page served in a single-byte charset used to be read as if it were
// UTF-8: the title and the text then carried replacement characters (or
// invalid bytes), and the article could not be stored as text.
func TestDownloadDecodesDeclaredCharset(t *testing.T) {
	body := append([]byte(`<html><head><meta charset="windows-1252"><title>Caf`), 0xE9)
	body = append(body, []byte(`</title></head><body><p>50 `)...)
	body = append(body, 0xB5)
	body = append(body, []byte(`g</p></body></html>`)...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(body)
	}))
	defer server.Close()

	article := newDownloadArticle(server.URL, configuration.NewConfiguration())
	if err := article.Download(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := article.Doc.Find("title").Text(); got != "Café" {
		t.Errorf("title = %q, want %q", got, "Café")
	}
	if got := article.Doc.Find("p").Text(); got != "50 µg" {
		t.Errorf("text = %q, want %q", got, "50 µg")
	}
}

// The charset of the Content-Type header wins over an absent meta tag.
func TestDownloadDecodesContentTypeCharset(t *testing.T) {
	body := append([]byte("<html><head><title>caf"), 0xE9)
	body = append(body, []byte("</title></head><body></body></html>")...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
		_, _ = w.Write(body)
	}))
	defer server.Close()

	article := newDownloadArticle(server.URL, configuration.NewConfiguration())
	if err := article.Download(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := article.Doc.Find("title").Text(); got != "café" {
		t.Errorf("title = %q, want %q", got, "café")
	}
	if article.HTML != "<html><head><title>café</title></head><body></body></html>" {
		t.Errorf("HTML = %q, want the decoded document", article.HTML)
	}
}

// A UTF-8 page must come out byte-for-byte identical.
func TestDownloadKeepsUTF8Unchanged(t *testing.T) {
	const page = "<html><head><title>Café — Ünïcödé 日本語</title></head><body><p>ok</p></body></html>"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	}))
	defer server.Close()

	article := newDownloadArticle(server.URL, configuration.NewConfiguration())
	if err := article.Download(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if article.HTML != page {
		t.Errorf("HTML was changed:\n got %q\nwant %q", article.HTML, page)
	}
}

// A link of a source's article list can point at a file the site serves with
// its real type. Parsed as HTML, the bytes of that file ended up in the
// article's text, where they crashed the NLP step of the consumer that builds
// the article (tguidoux/source#421).
func TestDownloadRejectsNonHTMLContent(t *testing.T) {
	// The start of a PDF file: a signature no HTML parser can make sense of.
	body := append([]byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n"), make([]byte, 4096)...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf;charset=utf-8")
		_, _ = w.Write(body)
	}))
	defer server.Close()

	article := newDownloadArticle(server.URL, configuration.NewConfiguration())
	err := article.Download()
	if err == nil {
		t.Fatal("expected an error for a PDF response")
	}
	if !strings.Contains(err.Error(), `non-HTML content type "application/pdf"`) {
		t.Errorf("error = %v, want it to name the content type", err)
	}
	if article.DownloadState != FailedResponse || article.Doc != nil || article.HTML != "" {
		t.Errorf("expected a failed download without a document, got state %v", article.DownloadState)
	}
}

// A server that sends no Content-Type, or a malformed one, is still read:
// the body is then the only evidence of what the page is.
func TestDownloadAcceptsMissingContentType(t *testing.T) {
	const page = "<html><head><title>Hello</title></head><body><p>World</p></body></html>"
	for name, contentType := range map[string]string{
		"missing":       "",
		"malformed":     "text/html; charset=\xff",
		"no media type": ";charset=utf-8",
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if contentType != "" {
					w.Header().Set("Content-Type", contentType)
				}
				_, _ = w.Write([]byte(page))
			}))
			defer server.Close()

			article := newDownloadArticle(server.URL, configuration.NewConfiguration())
			if err := article.Download(); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if article.DownloadState != Success || article.Doc == nil {
				t.Fatalf("expected a successful download, got state %v", article.DownloadState)
			}
		})
	}
}
