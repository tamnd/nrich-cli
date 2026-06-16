// Package nrich is the library behind the nrich command: the HTTP client,
// request pacing, HTML parsing, and the typed data models for nrich.maths.org.
//
// NRICH (nrich.maths.org) is the University of Cambridge mathematics enrichment
// project. All content is publicly accessible; no API key or account is needed.
package nrich

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Host is the canonical hostname for the NRICH site.
const Host = "nrich.maths.org"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// DefaultUserAgent is the User-Agent sent with every request.
const DefaultUserAgent = "nrich/dev (+https://github.com/tamnd/nrich-cli)"

// ErrNotFound is returned when a problem or resource does not exist.
var ErrNotFound = errors.New("not found")

// SearchResult is one item from a search or list page.
type SearchResult struct {
	ID          int    `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Age         string `json:"age"`
	Difficulty  int    `json:"difficulty"`
	Description string `json:"description"`
	URL         string `json:"url"`
}

// Problem is a fully-fetched NRICH problem.
type Problem struct {
	ID          int    `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Age         string `json:"age"`
	Difficulty  int    `json:"difficulty"`
	Description string `json:"description"`
	Body        string `json:"body"`
	URL         string `json:"url"`
	SolutionURL string `json:"solution_url"`
}

// Tag is a NRICH topic tag.
type Tag struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Config holds constructor parameters for Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults for the NRICH site.
func DefaultConfig() Config {
	return Config{
		BaseURL:   BaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      300 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
	}
}

// Client is a rate-limited HTTP client for nrich.maths.org.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client using DefaultConfig.
func NewClient() *Client {
	cfg := DefaultConfig()
	return NewClientConfig(cfg)
}

// NewClientConfig builds a Client from an explicit Config.
func NewClientConfig(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// pace enforces the configured minimum gap between requests.
func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

// get fetches a URL and returns the body bytes, retrying on transient errors.
func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			wait := time.Duration(attempt) * 500 * time.Millisecond
			if wait > 5*time.Second {
				wait = 5 * time.Second
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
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

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return nil, false, ErrNotFound
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// getFollowRedirect fetches rawURL, following redirects, and returns the final
// URL and body.
func (c *Client) getFollowRedirect(ctx context.Context, rawURL string) (string, []byte, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	finalURL := resp.Request.URL.String()

	if resp.StatusCode == http.StatusNotFound {
		return finalURL, nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return finalURL, nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return finalURL, b, err
}

// SearchProblems searches NRICH for problems matching the query. age may be one
// of "5-7", "7-11", "11-14", "14-16", "16+" or empty for any age. difficulty
// is 1-3 or 0 for any.
func (c *Client) SearchProblems(ctx context.Context, query, age string, difficulty, limit int) ([]SearchResult, error) {
	if limit <= 0 {
		limit = 20
	}
	var results []SearchResult
	for page := 0; len(results) < limit; page++ {
		u := c.buildSearchURL(query, age, difficulty, page)
		b, err := c.get(ctx, u)
		if err != nil {
			return results, err
		}
		items := parseSearchPage(b)
		if len(items) == 0 {
			break
		}
		results = append(results, items...)
	}
	if len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

// buildSearchURL constructs a search URL with the given parameters.
func (c *Client) buildSearchURL(query, age string, difficulty, page int) string {
	params := url.Values{}
	params.Set("text", query)
	params.Set("type", "problem")
	if age != "" {
		// Map CLI age flag to keystage query param
		switch age {
		case "5-7":
			params.Set("keystage", "5-7")
		case "7-11":
			params.Set("keystage", "7-11")
		case "11-14":
			params.Set("keystage", "11-14")
		case "14-16":
			params.Set("keystage", "14-16")
		case "16+":
			params.Set("keystage", "16+")
		}
	}
	if difficulty > 0 {
		params.Set("difficulty", strconv.Itoa(difficulty))
	}
	if page > 0 {
		params.Set("page", strconv.Itoa(page))
	}
	return c.cfg.BaseURL + "/search?" + params.Encode()
}

// GetProblem fetches a single problem. ref can be a node ID (numeric), a slug,
// or a full URL.
func (c *Client) GetProblem(ctx context.Context, ref string) (*Problem, error) {
	ref = strings.TrimSpace(ref)
	var fetchURL string

	if isNumeric(ref) {
		// numeric node ID: /node/<id> redirects to /problems/<slug>
		fetchURL = c.cfg.BaseURL + "/node/" + ref
	} else if isFullURL(ref) {
		fetchURL = ref
	} else {
		// treat as slug
		slug := strings.TrimPrefix(ref, "problems/")
		slug = strings.Trim(slug, "/")
		fetchURL = c.cfg.BaseURL + "/problems/" + slug
	}

	finalURL, b, err := c.getFollowRedirect(ctx, fetchURL)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, ErrNotFound
	}

	// Extract slug from final URL
	slug := extractSlug(finalURL)
	p := parseProblemPage(b, slug)
	if p.ID == 0 && p.Title == "" {
		return nil, ErrNotFound
	}
	return p, nil
}

// LatestProblems lists recently published problems from /problems/new.
func (c *Client) LatestProblems(ctx context.Context, limit int) ([]SearchResult, error) {
	if limit <= 0 {
		limit = 20
	}
	var results []SearchResult
	for page := 0; len(results) < limit; page++ {
		u := c.cfg.BaseURL + "/problems/new"
		if page > 0 {
			u += "?page=" + strconv.Itoa(page)
		}
		b, err := c.get(ctx, u)
		if err != nil {
			return results, err
		}
		items := parseSearchPage(b)
		if len(items) == 0 {
			break
		}
		results = append(results, items...)
	}
	if len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

// ListTags returns available topic tags from NRICH.
func (c *Client) ListTags(ctx context.Context) ([]Tag, error) {
	// Tags are listed in the search page sidebar
	u := c.cfg.BaseURL + "/search"
	b, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	return parseTagsPage(b), nil
}

// BrowseTag lists all problems under a topic tag.
func (c *Client) BrowseTag(ctx context.Context, tagSlug string, limit int) ([]SearchResult, error) {
	if limit <= 0 {
		limit = 20
	}
	tagSlug = strings.TrimSpace(tagSlug)
	// Tags may be given as full names; try to normalize
	tagSlug = strings.ToLower(strings.ReplaceAll(tagSlug, " ", "-"))
	u := c.cfg.BaseURL + "/tags/" + tagSlug

	var results []SearchResult
	for page := 0; len(results) < limit; page++ {
		pageURL := u
		if page > 0 {
			pageURL += "?page=" + strconv.Itoa(page)
		}
		b, err := c.get(ctx, pageURL)
		if err != nil {
			return results, err
		}
		items := parseSearchPage(b)
		if len(items) == 0 {
			break
		}
		results = append(results, items...)
	}
	if len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

// isNumeric returns true when s is a non-empty string of ASCII digits.
func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// isFullURL returns true when s starts with http:// or https://.
func isFullURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// extractSlug extracts the problem slug from a NRICH problem URL.
func extractSlug(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	path := strings.Trim(u.Path, "/")
	// path is like "problems/agile-algebra"
	parts := strings.SplitN(path, "/", 2)
	if len(parts) == 2 {
		return parts[1]
	}
	return path
}

// starFilledRE matches star_filled.svg in difficulty sections.
var starFilledRE = regexp.MustCompile(`star_filled\.svg`)

// starHiddenRE parses the "2 out of 3" accessibility span.
var starHiddenRE = regexp.MustCompile(`(\d+)\s+out\s+of\s+\d+`)

// tagRE strips HTML tags.
var tagRE = regexp.MustCompile(`<[^>]+>`)

// stripHTML removes all HTML tags and collapses whitespace.
func stripHTML(s string) string {
	s = tagRE.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(s)
}
