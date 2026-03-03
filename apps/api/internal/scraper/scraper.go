package scraper

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/text/encoding/charmap"
)

const parserVersion = "psp-ingest-v1"

// maxConcurrentFetches limits parallel HTTP requests to psp.cz.
const maxConcurrentFetches = 8

// PageMeta tracks metadata about each fetched page.
type PageMeta struct {
	URL          string  `json:"url"`
	HTTPStatus   int32   `json:"http_status"`
	ContentHash  *string `json:"content_hash"`
	Encoding     *string `json:"encoding"`
	ContentBytes *int32  `json:"content_bytes"`
	ParseStatus  string  `json:"parse_status"`
	ParseError   *string `json:"parse_error"`
}

// Scraper is an HTTP client that fetches PSP pages, decodes cp1250, and records page metadata.
type Scraper struct {
	client *http.Client
	sem    chan struct{} // bounded concurrency semaphore

	mu    sync.Mutex
	pages []PageMeta
}

func New() *Scraper {
	return &Scraper{
		client: &http.Client{Timeout: 20 * time.Second},
		sem:    make(chan struct{}, maxConcurrentFetches),
	}
}

// Pages returns all collected page metadata.
func (s *Scraper) Pages() []PageMeta {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]PageMeta, len(s.pages))
	copy(out, s.pages)
	return out
}

func (s *Scraper) addPage(p PageMeta) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pages = append(s.pages, p)
}

// FetchHTML fetches a URL, decodes cp1250 to UTF-8, and returns the HTML string.
// It retries up to 3 times with exponential backoff. Concurrency is bounded by the semaphore.
func (s *Scraper) FetchHTML(url string) (string, error) {
	s.sem <- struct{}{}        // acquire
	defer func() { <-s.sem }() // release

	enc := "cp1250"
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		resp, err := s.client.Get(url)
		if err != nil {
			lastErr = err
			if attempt < 3 {
				time.Sleep(time.Duration(attempt) * time.Second)
				continue
			}
			s.addPage(PageMeta{
				URL:         url,
				HTTPStatus:  0,
				Encoding:    &enc,
				ParseStatus: "failed",
				ParseError:  strPtr(err.Error()),
			})
			return "", fmt.Errorf("fetch %s: %w", url, err)
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			if attempt < 3 {
				time.Sleep(time.Duration(attempt) * time.Second)
				continue
			}
			s.addPage(PageMeta{
				URL:         url,
				HTTPStatus:  int32(resp.StatusCode),
				Encoding:    &enc,
				ParseStatus: "failed",
				ParseError:  strPtr(err.Error()),
			})
			return "", fmt.Errorf("read body %s: %w", url, err)
		}

		hash := fmt.Sprintf("%x", sha256.Sum256(body))
		contentBytes := int32(len(body))
		parseStatus := "ok"
		var parseError *string

		text, decErr := charmap.Windows1250.NewDecoder().Bytes(body)
		if decErr != nil {
			text = body
			parseStatus = "failed"
			parseError = strPtr(decErr.Error())
		}

		s.addPage(PageMeta{
			URL:          url,
			HTTPStatus:   int32(resp.StatusCode),
			ContentHash:  &hash,
			Encoding:     &enc,
			ContentBytes: &contentBytes,
			ParseStatus:  parseStatus,
			ParseError:   parseError,
		})

		if resp.StatusCode >= 400 {
			return "", nil
		}
		return string(text), nil
	}
	return "", lastErr
}

// FetchDocument fetches a URL and returns a parsed goquery Document.
func (s *Scraper) FetchDocument(url string) (*goquery.Document, error) {
	html, err := s.FetchHTML(url)
	if err != nil {
		return nil, err
	}
	if html == "" {
		return nil, fmt.Errorf("empty response from %s", url)
	}
	return goquery.NewDocumentFromReader(strings.NewReader(html))
}

func strPtr(s string) *string { return &s }

func int32Ptr(i int32) *int32 { return &i }

