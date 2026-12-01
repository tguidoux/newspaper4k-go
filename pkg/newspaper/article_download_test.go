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
