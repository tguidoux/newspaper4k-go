package helpers

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	// DefaultTimeoutSeconds is the default timeout for HTTP requests in seconds
	DefaultTimeoutSeconds int = 10
	// DefaultMaxBodyBytes is the default maximum response body size read by FetchURL
	DefaultMaxBodyBytes int64 = 10 << 20
)

// ErrBodyTooLarge is returned by FetchURL when a response body exceeds the allowed size.
var ErrBodyTooLarge = errors.New("response body exceeds maximum allowed size")

// CreateHTTPClient creates an HTTP client with timeout configuration
func CreateHTTPClient(timeoutSeconds int) *http.Client {
	return &http.Client{
		Timeout: time.Duration(timeoutSeconds) * time.Second,
	}
}

// CreateDefaultHTTPClient creates an HTTP client with default timeout
func CreateDefaultHTTPClient() *http.Client {
	return CreateHTTPClient(DefaultTimeoutSeconds)
}

// CreateBoundedHTTPClient creates an HTTP client that never waits forever:
// a non-positive timeout falls back to DefaultTimeoutSeconds.
func CreateBoundedHTTPClient(timeoutSeconds int) *http.Client {
	if timeoutSeconds <= 0 {
		timeoutSeconds = DefaultTimeoutSeconds
	}
	return CreateHTTPClient(timeoutSeconds)
}

// FetchResult holds the outcome of FetchURL.
type FetchResult struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// FetchURL performs a GET request with the given headers and reads at most
// maxBytes of the body (DefaultMaxBodyBytes when non-positive). Bodies larger
// than maxBytes return ErrBodyTooLarge instead of being loaded in memory.
func FetchURL(client *http.Client, rawURL string, headers map[string]string, maxBytes int64) (*FetchResult, error) {
	resp, err := Get(client, rawURL, headers)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := ReadLimited(resp.Body, maxBytes)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", rawURL, err)
	}
	return &FetchResult{StatusCode: resp.StatusCode, Header: resp.Header, Body: body}, nil
}

// Get performs a GET request with the given headers. The caller must close the response body.
func Get(client *http.Client, rawURL string, headers map[string]string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("building request for %s: %w", rawURL, err)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", rawURL, err)
	}
	return resp, nil
}

// ReadLimited reads r fully but fails with ErrBodyTooLarge past maxBytes
// (DefaultMaxBodyBytes when non-positive).
func ReadLimited(r io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBodyBytes
	}
	body, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > maxBytes {
		return nil, ErrBodyTooLarge
	}
	return body, nil
}
