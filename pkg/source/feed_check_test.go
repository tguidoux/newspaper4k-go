package source

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tguidoux/newspaper4k-go/pkg/configuration"
)

const testRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>t</title>
<item><link>%s/2026/12/01/some-long-article-title-here.html</link></item>
</channel></rss>`

func TestLooksLikeFeed(t *testing.T) {
	tests := []struct {
		name string
		head string
		want bool
	}{
		{"rss with xml prolog", `<?xml version="1.0"?><rss version="2.0">`, true},
		{"atom", `<feed xmlns="http://www.w3.org/2005/Atom">`, true},
		{"rdf", `<rdf:RDF xmlns:rdf="x">`, true},
		{"bom and whitespace", "\uFEFF\n  <rss>", true},
		{"html doctype", "<!DOCTYPE html><html>", false},
		{"html tag", "<html lang=\"en\">", false},
		{"xhtml with xml prolog", `<?xml version="1.0"?><!DOCTYPE html><html>`, false},
		{"plain text", "Not found", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := looksLikeFeed([]byte(tt.head)); got != tt.want {
				t.Errorf("looksLikeFeed(%q) = %v, want %v", tt.head, got, tt.want)
			}
		})
	}
}

func newTestSource(t *testing.T, url string) *DefaultSource {
	t.Helper()
	src, err := NewDefaultSource(SourceRequest{URL: url, Config: *configuration.NewConfiguration()})
	if err != nil {
		t.Fatalf("NewDefaultSource: %v", err)
	}
	return src
}

func TestCheckFeedRejectsCatchAllHTML(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!DOCTYPE html><html><body>" + strings.Repeat("<p>filler</p>", 10000) + "</body></html>"))
	}))
	defer server.Close()

	rss, valid, err := newTestSource(t, server.URL).checkFeed(server.URL + "/feed")
	if valid || err == nil || rss != "" {
		t.Fatalf("expected HTML page to be rejected, got valid=%v err=%v len=%d", valid, err, len(rss))
	}
}

func TestCheckFeedAcceptsRSS(t *testing.T) {
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.ReplaceAll(testRSS, "%s", serverURL)))
	}))
	defer server.Close()
	serverURL = server.URL

	rss, valid, err := newTestSource(t, server.URL).checkFeed(server.URL + "/feed")
	if !valid || err != nil || !strings.Contains(rss, "<item>") {
		t.Fatalf("expected RSS to be accepted, got valid=%v err=%v rss=%q", valid, err, rss)
	}
}

func TestCheckFeedRejectsOversizedFeed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss>` + strings.Repeat("<item/>", 1000) + `</rss>`))
	}))
	defer server.Close()

	src := newTestSource(t, server.URL)
	src.Config.RequestsParams.MaxBodyBytes = 1024
	if _, valid, err := src.checkFeed(server.URL + "/feed"); valid || err == nil {
		t.Fatalf("expected oversized feed to be rejected, got valid=%v err=%v", valid, err)
	}
}

func TestGetFeedsWithParamsKeepsValidFeeds(t *testing.T) {
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/feed" {
			_, _ = w.Write([]byte(strings.ReplaceAll(testRSS, "%s", serverURL)))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	serverURL = server.URL

	src := newTestSource(t, server.URL)
	src.GetFeedsWithParams(DefaultBuildParams())

	found := false
	for _, feed := range src.Feeds {
		if strings.HasSuffix(feed.URL, "/feed") && feed.RSS != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected the /feed RSS to be kept, got %+v", src.Feeds)
	}
}

func TestBuildLimitsCategoriesBeforeDownload(t *testing.T) {
	var links strings.Builder
	for _, name := range []string{"news", "sport", "world", "tech", "music"} {
		links.WriteString(`<a href="/` + name + `">` + name + `</a>`)
	}
	categoryHits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			_, _ = w.Write([]byte("<html><body>" + links.String() + "</body></html>"))
		case "/news", "/sport", "/world", "/tech", "/music":
			categoryHits++
			_, _ = w.Write([]byte("<html><body>" + r.URL.Path + "</body></html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	src := newTestSource(t, server.URL)
	params := DefaultBuildParams()
	params.LimitCategories = 2
	if err := src.BuildWithParams(params); err != nil {
		t.Fatalf("BuildWithParams: %v", err)
	}
	if categoryHits != 2 || len(src.Categories) != 2 {
		t.Fatalf("expected 2 categories downloaded and kept, got hits=%d kept=%d", categoryHits, len(src.Categories))
	}
	for _, cat := range src.Categories {
		if cat.Doc == nil || cat.HTML != "" {
			t.Errorf("expected parsed category without raw HTML: %s", cat.URL)
		}
	}
}

func TestBuildDropsCategoriesThatCopyTheHomepage(t *testing.T) {
	homepage := `<html><body><a href="/news">n</a><a href="/sport">s</a><a href="/world">w</a></body></html>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/news":
			_, _ = w.Write([]byte("<html><body>news</body></html>"))
		case "/sport":
			_, _ = w.Write([]byte("<html><body>news</body></html>"))
		default:
			_, _ = w.Write([]byte(homepage))
		}
	}))
	defer server.Close()

	src := newTestSource(t, server.URL)
	if err := src.BuildWithParams(DefaultBuildParams()); err != nil {
		t.Fatalf("BuildWithParams: %v", err)
	}
	if len(src.Categories) != 1 || !strings.HasSuffix(src.Categories[0].URL, "/news") {
		t.Fatalf("expected only the distinct /news category, got %+v", src.Categories)
	}
}
