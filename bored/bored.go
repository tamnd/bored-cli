// Package bored is the library behind the bored command line:
// the HTTP client, request shaping, and the typed data models for the Bored API.
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public site throws under load.
package bored

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// DefaultUserAgent identifies the client to the Bored API.
const DefaultUserAgent = "bored/dev (+https://github.com/tamnd/bored-cli)"

// Host is the site this client talks to, and the host the URI driver in
// domain.go claims.
const Host = "bored-api.appbrewery.com"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// Config holds the tunable settings for a Client.
type Config struct {
	BaseURL string
	Rate    time.Duration
	Retries int
	Timeout time.Duration
}

// DefaultConfig returns sensible defaults for the Bored API client.
func DefaultConfig() Config {
	return Config{
		BaseURL: BaseURL,
		Rate:    200 * time.Millisecond,
		Retries: 3,
		Timeout: 15 * time.Second,
	}
}

// Client talks to the Bored API over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	BaseURL   string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults.
func NewClient() *Client {
	cfg := DefaultConfig()
	return &Client{
		HTTP:      &http.Client{Timeout: cfg.Timeout},
		UserAgent: DefaultUserAgent,
		BaseURL:   cfg.BaseURL,
		Rate:      cfg.Rate,
		Retries:   cfg.Retries,
	}
}

// Activity is one activity record from the Bored API.
type Activity struct {
	Key           string  `kit:"id" json:"key"`
	Activity      string  `json:"activity"`
	Type          string  `json:"type"`
	Participants  int     `json:"participants"`
	Price         float64 `json:"price"`
	Availability  float64 `json:"availability"`
	Accessibility string  `json:"accessibility"`
	Duration      string  `json:"duration"`
	KidFriendly   bool    `json:"kid_friendly"`
	Link          string  `json:"link"`
}

// wireActivity mirrors the JSON the API actually sends. The API uses camelCase
// kidFriendly; the canonical Activity uses snake_case kid_friendly.
type wireActivity struct {
	Activity      string  `json:"activity"`
	Availability  float64 `json:"availability"`
	Type          string  `json:"type"`
	Participants  int     `json:"participants"`
	Price         float64 `json:"price"`
	Accessibility string  `json:"accessibility"`
	Duration      string  `json:"duration"`
	KidFriendly   bool    `json:"kidFriendly"`
	Link          string  `json:"link"`
	Key           string  `json:"key"`
}

func (w wireActivity) toActivity() Activity {
	return Activity{
		Key:           w.Key,
		Activity:      w.Activity,
		Type:          w.Type,
		Participants:  w.Participants,
		Price:         w.Price,
		Availability:  w.Availability,
		Accessibility: w.Accessibility,
		Duration:      w.Duration,
		KidFriendly:   w.KidFriendly,
		Link:          w.Link,
	}
}

// Random returns one activity selected at random from the Bored API.
func (c *Client) Random(ctx context.Context) (*Activity, error) {
	body, err := c.Get(ctx, c.BaseURL+"/random")
	if err != nil {
		return nil, err
	}
	var w wireActivity
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, fmt.Errorf("decode random: %w", err)
	}
	a := w.toActivity()
	return &a, nil
}

// Filter returns activities matching the given criteria. Any zero/empty
// parameter is omitted from the request so the API applies no constraint on it.
func (c *Client) Filter(ctx context.Context, actType string, participants int, minPrice, maxPrice float64) ([]Activity, error) {
	q := url.Values{}
	if actType != "" {
		q.Set("type", actType)
	}
	if participants > 0 {
		q.Set("participants", strconv.Itoa(participants))
	}
	if minPrice > 0 {
		q.Set("minprice", strconv.FormatFloat(minPrice, 'f', -1, 64))
	}
	if maxPrice > 0 {
		q.Set("maxprice", strconv.FormatFloat(maxPrice, 'f', -1, 64))
	}
	rawURL := c.BaseURL + "/filter"
	if len(q) > 0 {
		rawURL += "?" + q.Encode()
	}

	body, err := c.Get(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	var ws []wireActivity
	if err := json.Unmarshal(body, &ws); err != nil {
		return nil, fmt.Errorf("decode filter: %w", err)
	}
	out := make([]Activity, len(ws))
	for i, w := range ws {
		out[i] = w.toActivity()
	}
	return out, nil
}

// Get fetches rawURL and returns the response body. It paces and retries
// according to the client's settings.
func (c *Client) Get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
