package newspaper4k

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/tguidoux/newspaper4k-go/internal/parsers"
	"github.com/tguidoux/newspaper4k-go/pkg/configuration"
	"github.com/tguidoux/newspaper4k-go/pkg/newspaper"
)

func newBodyTestArticle(t *testing.T, html string) *newspaper.Article {
	t.Helper()
	config := configuration.NewConfiguration()
	config.DownloadOptions.InputHTML = html
	article := &newspaper.Article{URL: "https://example.com/2026/12/01/story.html", Config: config}
	if err := article.Download(); err != nil {
		t.Fatalf("Download: %v", err)
	}
	return article
}

func TestBodyExtractorSelectsTopNode(t *testing.T) {
	paragraph := "<p>The council said that the new bridge will be opened in the spring and that it is one of the largest projects in the history of the city.</p>"
	html := `<html><body><nav><a href="/a">A</a><a href="/b">B</a></nav><div id="story">` +
		strings.Repeat(paragraph, 5) + `</div><footer>Copyright</footer></body></html>`
	article := newBodyTestArticle(t, html)

	extractor := NewBodyExtractor(article.Config)
	if err := extractor.Parse(article); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if id, _ := extractor.topNode.Attr("id"); id != "story" {
		t.Fatalf("expected the story div as best node, got %q", parsers.OuterHTML(extractor.topNode))
	}
}

// Every scored paragraph used to serialize its parent and grandparent to HTML
// to deduplicate them, allocating O(paragraphs x page size): gigabytes on large
// pages such as https://dice.fm/venues, which OOMKilled consumers.
func TestBodyExtractorDoesNotSerializeParents(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("<html><body><div>")
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&sb, "<p>Venue %d is one of the places where the band will play and it is in the city.</p>", i)
	}
	sb.WriteString("</div></body></html>")
	article := newBodyTestArticle(t, sb.String())

	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := NewBodyExtractor(article.Config).Parse(article); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	runtime.ReadMemStats(&after)

	const maxAllocMiB = 600
	if allocated := (after.TotalAlloc - before.TotalAlloc) >> 20; allocated > maxAllocMiB {
		t.Fatalf("body extraction allocated %d MiB, want <= %d MiB", allocated, maxAllocMiB)
	}
}
