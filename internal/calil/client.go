// Package calil implements the documented public library API.
package calil

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	BaseURL = "https://api.calil.jp"
	MaxSystems = 100
	PollInterval = 2 * time.Second
	maxResponse = 8 << 20
)

type Limiter interface {
	Consume(ctx context.Context, endpoint string, n int) error
}

type Client struct {
	key string
	limiter Limiter
	http *http.Client
	baseURL string
	interval time.Duration
}

func New(key string, limiter Limiter) *Client {
	return &Client{
		key: key, limiter: limiter, baseURL: BaseURL, interval: PollInterval,
		http: &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

type Library struct {
	SystemID string `json:"systemid"`
	LibKey string `json:"libkey"`
	Formal string `json:"formal"`
	Short string `json:"short"`
	Address string `json:"address"`
}

type LibraryQuery struct {
	Pref, City, SystemID, Geocode string
	Limit int
}

type SystemResult struct {
	Status string `json:"status"`
	ReserveURL string `json:"reserveurl"`
	LibKey map[string]string `json:"libkey"`
}

type SearchResponse struct {
	Continue *int `json:"continue"`
	Session string `json:"session"`
	Books map[string]map[string]SystemResult `json:"books"`
}

func (c *Client) request(ctx context.Context, endpoint string, params url.Values, count int, out any) error {
	if count > 0 && c.limiter != nil {
		if err := c.limiter.Consume(ctx, endpoint, count); err != nil {
			return err
		}
	}
	params.Set("appkey", c.key)
	params.Set("format", "json")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/"+endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return errors.New("could not create the API request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "calil-cli/0.1.0")
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Transport errors may contain the URL, including the API key.
		return errors.New("could not communicate with the API")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return errors.New("check your API key and access permissions")
	case http.StatusTooManyRequests:
		return errors.New("API rate limit reached")
	default:
		return fmt.Errorf("API returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse {
		return errors.New("could not read the API response")
	}
	body := strings.TrimSpace(strings.TrimPrefix(string(data), "\uFEFF"))
	// The library endpoint documents an empty callback for JSON.
	// Accept the documented default JSONP wrapper, without evaluating code.
	if strings.HasPrefix(body, "callback(") {
		body = strings.TrimSpace(strings.TrimPrefix(body, "callback("))
		body = strings.TrimSpace(strings.TrimSuffix(body, ";"))
		if !strings.HasSuffix(body, ")") {
			return errors.New("invalid JSONP response from the API")
		}
		body = body[:len(body)-1]
	}
	if err := json.Unmarshal([]byte(body), out); err != nil {
		return errors.New("could not decode the API response as JSON")
	}
	return nil
}

func (c *Client) Libraries(ctx context.Context, q LibraryQuery) ([]Library, error) {
	if q.City != "" && q.Pref == "" {
		return nil, errors.New("a municipality requires a prefecture")
	}
	if q.Pref == "" && q.SystemID == "" && q.Geocode == "" {
		return nil, errors.New("specify at least one library search criterion")
	}
	p := url.Values{"callback": {""}}
	for k, v := range map[string]string{"pref": q.Pref, "city": q.City, "systemid": q.SystemID, "geocode": q.Geocode} {
		if v != "" {
			p.Set(k, v)
		}
	}
	if q.Limit > 0 {
		p.Set("limit", fmt.Sprint(q.Limit))
	}
	var result []Library
	if err := c.request(ctx, "library", p, 1, &result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("invalid library list response")
	}
	for _, lib := range result {
		if lib.SystemID == "" || lib.LibKey == "" {
			return nil, errors.New("missing information required to generate a library link")
		}
	}
	return result, nil
}

func (c *Client) Search(ctx context.Context, isbn string, systems []string) (SearchResponse, error) {
	var empty SearchResponse
	if len(systems) < 1 || len(systems) > MaxSystems {
		return empty, errors.New("search requires 1 to 100 library systems")
	}
	p := url.Values{"isbn": {isbn}, "systemid": {strings.Join(systems, ",")}, "callback": {"no"}}
	count := len(systems)
	for {
		var response SearchResponse
		if err := c.request(ctx, "check", p, count, &response); err != nil {
			return empty, err
		}
		if response.Continue == nil || (*response.Continue != 0 && *response.Continue != 1) {
			return empty, errors.New("invalid holdings search response")
		}
		if *response.Continue == 0 {
			if response.Books == nil {
				return empty, errors.New("no holdings search results")
			}
			return response, nil
		}
		if response.Session == "" {
			return empty, errors.New("missing session ID required for polling")
		}
		timer := time.NewTimer(c.interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return empty, ctx.Err()
		case <-timer.C:
		}
		p = url.Values{"session": {response.Session}, "callback": {"no"}}
		count = 0
	}
}

func LibraryLink(systemID, libKey string) string {
	p := url.Values{"s": {systemID}, "k": {libKey}}
	return "https://calil.jp/library/search?" + p.Encode()
}
