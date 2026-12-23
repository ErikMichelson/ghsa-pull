// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ErikMichelson/ghsa-pull/internal/version"
)

const apiVersion = "2022-11-28"

var (
	repoPattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+$`)
	idPattern       = regexp.MustCompile(`^GHSA-[a-z0-9]{4}-[a-z0-9]{4}-[a-z0-9]{4}$`)
	numericRepoPath = regexp.MustCompile(`^/repositories/[0-9]+/security-advisories$`)
	nextLink        = regexp.MustCompile(`<([^>]+)>\s*;\s*rel="next"`)
)

// ValidRepository reports whether repo is an accepted owner/repository identifier.
// It rejects repository names ".", "..", and names ending in ".git".
func ValidRepository(repo string) bool {
	_, name, _ := strings.Cut(repo, "/")
	return repoPattern.MatchString(repo) && name != "." && name != ".." && !strings.HasSuffix(name, ".git")
}

// ValidID reports whether id matches the expected GHSA identifier format.
func ValidID(id string) bool {
	return idPattern.MatchString(id)
}

// ValidFilter reports whether state is empty (all states) or a supported
// advisory state: triage, draft, published, or closed.
func ValidFilter(state string) bool {
	return state == "" || slices.Contains([]string{"triage", "draft", "published", "closed"}, state)
}

type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewClient creates a GitHub API client authenticated with token.
// The client uses a 45-second request timeout and does not follow redirects.
func NewClient(token string) *Client {
	return &Client{
		baseURL: "https://api.github.com",
		token:   token,
		http: &http.Client{
			Timeout: 45 * time.Second,
			// Do not forward credentials to redirected locations.
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// List returns all advisories for repo, optionally filtered by state.
// It fetches every page before returning and returns no partial results on error.
// Duplicate IDs retain their last representation, and results are sorted by ID.
// If progress is non-nil, it is called with each page number before fetching it.
func (c *Client) List(ctx context.Context, repo, state string, progress func(int)) ([]Advisory, error) {
	if !ValidRepository(repo) || !ValidFilter(state) {
		return nil, errors.New("invalid repository or filter")
	}
	endpoint, err := url.Parse(c.baseURL + "/repos/" + repo + "/security-advisories")
	if err != nil {
		return nil, err
	}
	query := endpoint.Query()
	query.Set("per_page", "100")
	if state != "" {
		query.Set("state", state)
	}
	endpoint.RawQuery = query.Encode()

	var all []Advisory
	visited := make(map[string]bool)
	for page, target := 1, endpoint; target != nil; page++ {
		if visited[target.String()] {
			return nil, errors.New("GitHub returned a repeated pagination link")
		}
		visited[target.String()] = true
		if progress != nil {
			progress(page)
		}
		batch, link, err := c.fetch(ctx, target)
		if err != nil {
			return nil, fmt.Errorf("fetch page %d: %w", page, err)
		}
		for _, advisory := range batch {
			if !ValidID(advisory.ID) {
				return nil, errors.New("GitHub returned an invalid GHSA ID")
			}
			if state != "" && advisory.State != state {
				return nil, errors.New("GitHub returned an advisory outside the requested filter")
			}
		}
		all = append(all, batch...)
		target, err = nextPage(endpoint, target, link)
		if err != nil {
			return nil, err
		}
	}
	// Cursor pagination over a changing repository can yield duplicates.
	// Retain the last representation and sort for deterministic prompts.
	unique := make(map[string]Advisory, len(all))
	for _, advisory := range all {
		unique[advisory.ID] = advisory
	}
	all = all[:0]
	for _, advisory := range unique {
		all = append(all, advisory)
	}
	slices.SortFunc(all, func(a, b Advisory) int { return strings.Compare(a.ID, b.ID) })
	return all, nil
}

func (c *Client) fetch(ctx context.Context, target *url.URL) ([]Advisory, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "ghsa-pull/"+version.Version)
	resp, err := c.http.Do(req)
	if err != nil {
		// Avoid printing arbitrary request headers or URLs in errors.
		return nil, "", fmt.Errorf("GitHub request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", statusError(resp)
	}

	var advisories []Advisory
	decoder := json.NewDecoder(resp.Body)
	if err := decoder.Decode(&advisories); err != nil {
		return nil, "", errors.New("invalid JSON advisory response")
	}
	if advisories == nil || decoder.Decode(new(any)) != io.EOF {
		return nil, "", errors.New("expected a JSON advisory array")
	}
	return advisories, strings.Join(resp.Header.Values("Link"), ", "), nil
}

func statusError(resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return errors.New("GitHub returned 401: invalid or expired token")
	case http.StatusForbidden, http.StatusTooManyRequests:
		if resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.StatusCode == http.StatusTooManyRequests {
			return fmt.Errorf("GitHub returned %d: API rate limit reached; retry later", resp.StatusCode)
		}
		return errors.New("GitHub returned 403: access denied or API rate limit reached")
	case http.StatusNotFound:
		return errors.New("GitHub returned 404: repository not found or token lacks access")
	default:
		return fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
}

// nextPage resolves and validates the next cursor URL from a GitHub Link header.
// It returns nil when no next link is present and preserves the original filter.
func nextPage(endpoint, current *url.URL, header string) (*url.URL, error) {
	match := nextLink.FindStringSubmatch(header)
	if match == nil {
		return nil, nil
	}
	target, err := current.Parse(match[1])
	if err != nil {
		return nil, errors.New("invalid GitHub pagination link")
	}
	if target.Scheme != endpoint.Scheme || target.Host != endpoint.Host ||
		(target.EscapedPath() != endpoint.EscapedPath() && !numericRepoPath.MatchString(target.EscapedPath())) ||
		target.User != nil || target.Fragment != "" {
		return nil, errors.New("unexpected GitHub pagination link")
	}
	// Only allow the original filter on subsequent requests.
	q := target.Query()
	state := endpoint.Query().Get("state")
	if q.Has("state") && q.Get("state") != state {
		return nil, errors.New("GitHub pagination link changed the requested filter")
	}
	if state != "" && !q.Has("state") {
		q.Set("state", state)
		target.RawQuery = q.Encode()
	}
	return target, nil
}
