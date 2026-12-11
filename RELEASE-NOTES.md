# newspaper4k-go release notes

## 2026-12-11 - v1.7.5

### Fixed/Improvements

- Fix: refuse an article response that is not HTML

A link of a source's article list can point at a file the site serves
with its real type: a PDF press release (?layout=file), an image, an
archive. Article.Download never looked at the Content-Type header and
parsed such a body as HTML, so the bytes of the file ended up in the
article's text.

Every text treatment downstream then runs on that garbage. In artia-
worker, the keyword extraction's tokenizer hit an internal state it
cannot recover from and called log.Fatalf: the pod exited, was
restarted on the same message, and crashed again (tguidoux/source#421).

Refuse the response as a failed download when the Content-Type header
declares a media type other than text/html or application/xhtml+xml,
the same way an HTTP error status is refused. A header that is missing
or cannot be parsed is still accepted: many servers send none, and the
body is then the only evidence of what the page is.

Co-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>

## 2026-12-10 - v1.7.4

### Fixed/Improvements

- Fix: decode pages with their declared charset before parsing

Article and source pages were read as if they were UTF-8 whatever their
charset. A page served in a single-byte charset (Windows-1252,
ISO-8859-7, ...) therefore produced text with replacement characters or
invalid byte sequences, and consumers that store the article as text (a
database with UTF-8 encoding, a JSON column) rejected it: artia-worker
lost about 11,000 articles a day on "invalid byte sequence for encoding
UTF8" (tguidoux/source#394).

Decode a downloaded document with the charset it declares (byte order
mark, Content-Type header, then <meta charset> / <meta
http-equiv="content-type">), before it is parsed, so the DOM is built
from the right characters. A document that declares nothing is kept as
it is when it is valid UTF-8, and decoded as Windows-1252 (the HTML
default) when it is not.

Article.HTML also keeps the downloaded document: it was reset to the
empty InputHTML right after being set, which left the extractors that
read it with no HTML.

Co-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>

## 2026-12-02 - v1.7.3

### Fixed/Improvements

- Fix(nlp): stop the tokenizer killing the process on invalid UTF-8

The sugarme tokenizer's BertNormalizer log.Fatalf's ("1. Expected to
remove N characters but couldn't find them ...") on text containing
invalid UTF-8: doCleanText turns stray bytes into RuneError and removes
them, leaving the NormalizedString alignments in a state the next
Transform (stripAccents) cannot reconcile. artia-worker pods were dying
with exit 1 several times an hour on scraped articles (#86, source#318).

Sanitize the input with strings.ToValidUTF8 (invalid bytes -> space)
before EncodeSingle. Valid UTF-8 passes through untouched; the existing
panic recovery stays as a second line of defense.

Found with a go fuzz target (FuzzTokenize); the three fuzzer-found
crashers are committed as seed corpus and regression tests. 8.1M fuzz
executions after the fix: no crashes.

Fixes #86

## 2026-12-01 - v1.7.2

### Fixed/Improvements

- Fix(ci): pass release outputs to the release script via env

Release notes were interpolated into a single-quoted shell string, so a
commit message containing a quote broke the release job.

Co-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>
- Fix: stop BodyExtractor from serializing candidate parents

computeGravityScores keyed its parent map by the OuterHTML of each
paragraph's parent and grandparent, so every scored paragraph serialized
a whole subtree. On large pages (e.g. dice.fm/venues, 4 MB) this used
30 GB of allocations and >5 GB RSS, OOMKilling consumers. Nodes are now
compared by identity (also in nodesToCheck and complementWithSiblings).

Co-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>

## 2026-12-01 - v1.7.1

### Fixed/Improvements

- Fix: bound HTTP timeouts and memory during article/source downloads

- Article.Download used http.Get with no timeout: a server that accepts the
  connection but never answers blocked the caller forever. It now uses
  RequestsParams.Timeout (10s fallback), sends configured headers and
  honors HTTPSuccessOnly.
- Response bodies are capped by the new RequestsParams.MaxBodyBytes
  (10 MiB default) instead of an unbounded io.ReadAll.
- checkFeed accepted any 2xx body as RSS, so catch-all sites stored their
  full HTML homepage once per feed suffix (100x). It now sniffs the first
  bytes and only keeps RSS/Atom/RDF documents; response bodies are always
  closed.
- Fix inverted condition in DefaultSource.GetFeedsWithParams that dropped
  every valid feed.
- LimitCategories is applied before downloading; category pages that copy
  the homepage or an earlier category are dropped, and raw category HTML
  is released once parsed.

Co-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>

## 2025-09-08 - v1.7.0

### Added/Refactoring/Deprecation

- Feat: enhance language regex handling with Unicode support
- Feat: add shuffle option to BuildParams and implement shuffling of articles

## 2025-09-04 - v1.6.0

### Added/Refactoring/Deprecation

- Feat: add panic recovery to tokenizer with safe encoding function

## 2025-09-04 - v1.5.1

### Fixed/Improvements

- Fix: deduplicate category URLs using helper function

## 2025-09-04 - v1.5.0

### Added/Refactoring/Deprecation

- Refactor: replace interface{} with any for improved type safety

### Fixed/Improvements

- Fix: enrich file IOCs with full URLs when available and remove duplicate file entries
- Fix: update SourceURL assignment to use ParsedURL for consistency
- Fix: validate category URLs to ensure host, TLD, and domain are present
- Fix: enhance keyword filtering to exclude unk and enforce minimum length

## 2025-09-01 - v1.4.0

### Added/Refactoring/Deprecation

- Feat: have bert tokenizer implemented locally

## 2025-09-01 - v1.3.0

### Added/Refactoring/Deprecation

- Feat(nlp): implement MultiSegmenter for lightweight multilingual tokenization

## 2025-09-01 - v1.2.0

### Added/Refactoring/Deprecation

- Refactor: replace hardcoded English stop words with text.StopwordsEN

## 2025-08-30 - v1.1.0

### Added/Refactoring/Deprecation

- Feat: enhance async source functionality with improved article building and category downloading
- Refactor: simplify GetArticles method and update DefaultSource to use default parameters
- Feat: implement DefaultSource struct and its methods for source handling
- Refactor: rename package from mymodule to newspaper4kgo and remove unused Clone function and tests

### Fixed/Improvements

- Fix: update User-Agent header to reflect correct module version

## 2025-08-29 - v1.0.0

### Removed

- Remove nlp package and associated GetStopWordsForLanguage function
- Remove main binary from repository and update .gitignore

### Added/Refactoring/Deprecation

- Feat: Enhance main functionality with article fetching and parsing, and add simple-source example
- Feat: Implement article fetching and parsing from URL in simple-article example
- Refactor: Simplify URL handling in NewArticle function
- Refactor: Remove unused DownloadArticles and ParseArticles methods from DefaultSource
- Feat: Enhance article JSON conversion with error handling and output display
- Refactor: Remove unused comment for demonstrateURL function in demo code
- Feat: Enhance IOCsExtractor to parse and normalize additional URLs from articles
- Refactor: Update article JSON methods for clarity; consolidate ToJSON functionality
- Feat: Enhance Article struct with additional fields and implement ToSimpleJSON method for simplified JSON representation
- Feat: Add IOCsExtractor to the default extractors for enhanced IOC extraction
- Refactor: Remove deprecated fields and streamline article initialization; enhance language detection in Article struct
- Refactor: Restructure scoreWeights to a struct for improved clarity and maintainability; enhance language detection logic in MetadataExtractor
- Refactor: Improve error handling and simplify client initialization in tests
- Refactor: Normalize key to lowercase in UniqueStructByKey for consistent case handling
- Refactor: Update main function to enhance article and source demonstration flow
- Refactor: Update Source interface and methods for improved clarity and functionality
- Refactor IsValidCategoryURL function to improve URL validation and streamline prefix checks
- Add IsLikelyArticleURL function to improve URL validation and enhance article detection
- Add constants for various extraction configurations and stopwords
- Refactor extractors to use constants for attributes, stopwords, and URL handling
- Add cleanURL function to sanitize URLs and implement tests for it
- Refactor article and list helpers: remove unused functions and clean up imports
- Add URL demonstration: implement URL parsing and manipulation examples in main function
- Refactor article and category handling in newspaper4k

- Introduced a new Category struct to represent category objects.
- Updated Article struct to use []*urls.URL for Categories.
- Added validation for category URLs in the new Category package.
- Refactored video and title extractors to utilize a helper function for document parsing.
- Consolidated common constants and variables into defines.go for better organization.
- Enhanced feed handling by creating a Feed struct and updating related methods.
- Improved error handling in the DefaultSource methods for better reliability.
- Streamlined the Build process in DefaultSource to handle articles and feeds more efficiently.
- Refactor error handling and improve resource management: use blank identifier for error results and replace deprecated string replacement methods
- Refactor CodeQL config and CI workflow: remove paths-ignore section and update test command to cover all packages
- Refactor module references and update versioning in Go files

### Fixed/Improvements

- Fix: Correct version number in release notes from v1.0.0 to 0.1.0
- Fix: Improve error handling when closing response body in Download method
- Fix: Remove Title field from Feed struct to simplify RSS feed representation

## 2025-08-28 - 0.1.0

### Added/Refactoring

- **Initial release** of newspaper4k-go - A Go implementation of newspaper4k
- Complete article extraction functionality from URLs and HTML strings
- Comprehensive metadata extraction including:
  - Article title, authors, and publication date
  - Full article text content
  - Images, videos, and media extraction
  - Keywords and automatic summary generation
  - Language detection and site metadata
  - Favicon, description, and other site information

### Features

- `NewArticleFromURL()` - Extract and parse articles directly from web URLs
- `NewArticleFromHTML()` - Parse articles from HTML string content
- Automatic content cleaning and article structure detection
- Multi-language support with automatic language detection
- Image and video extraction with metadata
- Keyword analysis and content summarization
- Robust error handling for network requests and malformed content

### Others

- Full project setup with Go module structure
- Comprehensive test suite
- Complete documentation and usage examples
- Ready for production use
