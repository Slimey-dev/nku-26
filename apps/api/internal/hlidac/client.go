package hlidac

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// StenoRecord represents a single speech record from the stenozaznamy-psp dataset.
type StenoRecord struct {
	Id              string   `json:"Id"`
	Poradi          int      `json:"poradi"`
	Obdobi          int      `json:"obdobi"`
	Datum           string   `json:"datum"`
	Schuze          int      `json:"schuze"`
	URL             string   `json:"url"`
	CisloHlasovani  *int     `json:"cisloHlasovani"`
	CeleJmeno       string   `json:"celeJmeno"`
	Narozeni        *string  `json:"narozeni"`
	OsobaId         string   `json:"OsobaId"`
	Funkce          string   `json:"funkce"`
	Tema            string   `json:"tema"`
	Text            string   `json:"text"`
	PocetSlov       int64    `json:"pocetSlov"`
	DobaProslovuSec int64    `json:"dobaProslovuSec"`
	PolitickaStrana string   `json:"politickaStrana"`
	PoliticiZminky  []string `json:"politiciZminky"`
	Temata          []string `json:"temata"`
}

// SearchResponse represents the paginated response from the dataset search endpoint.
type SearchResponse struct {
	Total   int           `json:"total"`
	Page    int           `json:"page"`
	Results []StenoRecord `json:"results"`
}

type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		baseURL: baseURL,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

const datasetName = "stenozaznamy-psp"

// SearchSpeeches searches the steno dataset with the given query string and page number (1-based).
func (c *Client) SearchSpeeches(ctx context.Context, query string, page int) (*SearchResponse, error) {
	u, err := url.Parse(fmt.Sprintf("%s/api/v2/datasety/%s/hledat", c.baseURL, datasetName))
	if err != nil {
		return nil, fmt.Errorf("parse url: %w", err)
	}
	q := u.Query()
	q.Set("dotaz", query)
	q.Set("strana", fmt.Sprintf("%d", page))
	q.Set("sort", "poradi")
	q.Set("desc", "0")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", fmt.Sprintf("Token %s", c.apiKey))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	var result SearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return &result, nil
}

// FetchSessionSpeeches returns all speech records for a given term (obdobi) and session (schuze) number.
// It paginates through all results automatically.
func (c *Client) FetchSessionSpeeches(ctx context.Context, obdobi, schuze int) ([]StenoRecord, int, error) {
	query := fmt.Sprintf("schuze:%d AND obdobi:%d", schuze, obdobi)

	// First page to get total
	first, err := c.SearchSpeeches(ctx, query, 1)
	if err != nil {
		return nil, 0, fmt.Errorf("first page: %w", err)
	}

	all := make([]StenoRecord, 0, first.Total)
	all = append(all, first.Results...)

	if first.Total <= len(first.Results) {
		return all, first.Total, nil
	}

	// Calculate total pages
	pageSize := len(first.Results)
	if pageSize == 0 {
		return all, first.Total, nil
	}
	totalPages := (first.Total + pageSize - 1) / pageSize

	for page := 2; page <= totalPages; page++ {
		resp, err := c.SearchSpeeches(ctx, query, page)
		if err != nil {
			return nil, 0, fmt.Errorf("page %d: %w", page, err)
		}
		all = append(all, resp.Results...)
		if len(resp.Results) == 0 {
			break
		}
		// Small delay to be respectful of rate limits
		select {
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}

	return all, first.Total, nil
}

// FetchSessionSpeechesPage returns a single page of speech records for the given query.
func (c *Client) FetchSessionSpeechesPage(ctx context.Context, obdobi, schuze, page int) (*SearchResponse, error) {
	query := fmt.Sprintf("schuze:%d AND obdobi:%d", schuze, obdobi)
	return c.SearchSpeeches(ctx, query, page)
}
