package elasticsearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/policy"
)

var (
	ErrNotConfigured = errors.New("elasticsearch is not configured")
	ErrResponseLarge = errors.New("elasticsearch response exceeds configured limit")
)

type Config struct {
	BaseURL              string
	Username             string
	Password             string
	APIKey               string
	AllowedIndexPatterns []string
	Timeout              time.Duration
	MaxQueryBytes        int64
	MaxResponseBytes     int64
}

type Client struct {
	baseURL string
	http    *http.Client
	auth    Config
	policy  policy.ESQueryPolicy
	maxResp int64
}

type SearchResult struct {
	Took     int       `json:"took"`
	TimedOut bool      `json:"timed_out"`
	Total    int64     `json:"total"`
	Hits     []Hit     `json:"hits"`
}

type Hit struct {
	Index  string         `json:"_index"`
	ID     string         `json:"_id"`
	Score  *float64       `json:"_score,omitempty"`
	Source map[string]any `json:"_source"`
}

type searchEnvelope struct {
	Took     int  `json:"took"`
	TimedOut bool `json:"timed_out"`
	Hits     struct {
		Total struct {
			Value int64 `json:"value"`
		} `json:"total"`
		Hits []Hit `json:"hits"`
	} `json:"hits"`
}

func NewClient(cfg Config) (*Client, error) {
	raw := strings.TrimSpace(cfg.BaseURL)
	if raw == "" {
		return nil, ErrNotConfigured
	}
	if len(cfg.AllowedIndexPatterns) == 0 {
		return nil, fmt.Errorf("at least one Elasticsearch index allowlist pattern is required")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("invalid Elasticsearch base URL: expected an http(s) origin without credentials, path, query or fragment")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 8 * time.Second
	}
	if cfg.MaxQueryBytes <= 0 {
		cfg.MaxQueryBytes = 1 << 20
	}
	if cfg.MaxResponseBytes <= 0 {
		cfg.MaxResponseBytes = 10 << 20
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyFromEnvironment
	transport.DialContext = (&net.Dialer{Timeout: 3 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	httpClient := &http.Client{
		Transport: transport,
		Timeout: cfg.Timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return &Client{
		baseURL: strings.TrimRight(u.String(), "/"),
		http: httpClient,
		auth: cfg,
		policy: policy.ESQueryPolicy{AllowedIndexPatterns: cfg.AllowedIndexPatterns, MaxBodyBytes: cfg.MaxQueryBytes},
		maxResp: cfg.MaxResponseBytes,
	}, nil
}

// Search accepts a server-generated query body only after endpoint and body policy
// validation. Callers should not pass arbitrary user-authored Elasticsearch DSL.
func (c *Client) Search(ctx context.Context, index string, query []byte) (SearchResult, error) {
	if c == nil || c.http == nil {
		return SearchResult{}, ErrNotConfigured
	}
	endpoint := "/" + url.PathEscape(index) + "/_search"
	if err := c.policy.ValidateRequest(http.MethodPost, endpoint); err != nil {
		return SearchResult{}, err
	}
	if err := c.policy.ValidateSearchBody(query); err != nil {
		return SearchResult{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+endpoint, bytes.NewReader(query))
	if err != nil {
		return SearchResult{}, fmt.Errorf("create Elasticsearch request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.auth.APIKey != "" {
		req.Header.Set("Authorization", "ApiKey "+c.auth.APIKey)
	} else if c.auth.Username != "" {
		req.SetBasicAuth(c.auth.Username, c.auth.Password)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return SearchResult{}, fmt.Errorf("Elasticsearch request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return SearchResult{}, fmt.Errorf("Elasticsearch returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxResp+1))
	if err != nil {
		return SearchResult{}, fmt.Errorf("read Elasticsearch response: %w", err)
	}
	if int64(len(body)) > c.maxResp {
		return SearchResult{}, ErrResponseLarge
	}
	var envelope searchEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return SearchResult{}, fmt.Errorf("decode Elasticsearch response: %w", err)
	}
	return SearchResult{
		Took: envelope.Took, TimedOut: envelope.TimedOut,
		Total: envelope.Hits.Total.Value, Hits: envelope.Hits.Hits,
	}, nil
}
