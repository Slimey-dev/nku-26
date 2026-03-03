package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const defaultModel = "claude-sonnet-4-20250514"

type Client struct {
	apiKey     string
	model      string
	httpClient *http.Client
}

func NewClient(apiKey string) *Client {
	return &Client{
		apiKey: apiKey,
		model:  defaultModel,
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

func (c *Client) Model() string { return c.model }

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type apiRequest struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	System    string    `json:"system,omitempty"`
	Messages  []message `json:"messages"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type apiResponse struct {
	Content []contentBlock `json:"content"`
}

func (c *Client) Complete(ctx context.Context, system, prompt string, maxTokens int) (string, error) {
	body := apiRequest{
		Model:     c.model,
		MaxTokens: maxTokens,
		System:    system,
		Messages:  []message{{Role: "user", Content: prompt}},
	}
	data, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.anthropic.com/v1/messages", bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("anthropic API %d: %s", resp.StatusCode, string(respBody))
	}

	var apiResp apiResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return "", fmt.Errorf("unmarshal response: %w", err)
	}
	if len(apiResp.Content) == 0 {
		return "", fmt.Errorf("empty response from API")
	}
	return apiResp.Content[0].Text, nil
}

func (c *Client) Summarize(ctx context.Context, text string) (string, error) {
	system := `Jsi analytik Parlamentu České republiky. Vytvoř stručné, věcné shrnutí jednání ve formátu Markdown.
Shrnutí by mělo obsahovat: klíčové projednávané body, hlavní argumenty, výsledky hlasování a významná rozhodnutí.
Piš česky, formálním stylem.`
	return c.Complete(ctx, system, text, 4096)
}

func (c *Client) ExtractClaims(ctx context.Context, text string) ([]string, error) {
	system := `Jsi analytik zabývající se ověřováním faktů v projevech českých politiků.
Z daného textu extrahuj konkrétní tvrzení, která lze ověřit. Vrať je jako JSON pole řetězců.
Vrať POUZE JSON pole, žádný další text.`
	result, err := c.Complete(ctx, system, text, 2048)
	if err != nil {
		return nil, err
	}
	var claims []string
	if err := json.Unmarshal([]byte(result), &claims); err != nil {
		return nil, fmt.Errorf("parse claims JSON: %w", err)
	}
	return claims, nil
}

type VerifyResult struct {
	Verdict     string         `json:"verdict"`
	Explanation string         `json:"explanation"`
	Sources     map[string]any `json:"sources"`
}

func (c *Client) VerifyClaim(ctx context.Context, claim string, evidence string) (*VerifyResult, error) {
	system := `Jsi nezávislý factchecker. Na základě poskytnutých důkazů ověř tvrzení.
Odpověz ve formátu JSON s poli: verdict (true/false/misleading/unverifiable), explanation (česky), sources (objekt s relevantními zdroji).
Vrať POUZE JSON, žádný další text.`
	prompt := fmt.Sprintf("Tvrzení: %s\n\nDůkazy:\n%s", claim, evidence)
	result, err := c.Complete(ctx, system, prompt, 2048)
	if err != nil {
		return nil, err
	}
	var vr VerifyResult
	if err := json.Unmarshal([]byte(result), &vr); err != nil {
		return nil, fmt.Errorf("parse verify result: %w", err)
	}
	return &vr, nil
}
