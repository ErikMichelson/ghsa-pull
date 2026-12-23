// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ErikMichelson/ghsa-pull/internal/version"
)

func TestListPagination(t *testing.T) {
	var count int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		if r.Method != http.MethodGet || r.URL.Path != "/repos/example/project/security-advisories" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" || r.Header.Get("X-GitHub-Api-Version") != apiVersion {
			t.Error("missing API headers")
		}
		if got := r.Header.Get("User-Agent"); got != "ghsa-pull/"+version.Version {
			t.Errorf("unexpected User-Agent: %q", got)
		}
		if r.URL.Query().Get("state") != "triage" || r.URL.Query().Get("per_page") != "100" {
			t.Errorf("unexpected query %s", r.URL.RawQuery)
		}
		switch count {
		case 1:
			w.Header().Set("Link", fmt.Sprintf("<%s?after=abc%%3D&state=triage&per_page=100>; rel=\"next\"", r.URL.Path))
			fmt.Fprint(w, `[{"ghsa_id":"GHSA-bbbb-bbbb-bbbb","state":"triage","description":"old"}]`)
		case 2:
			if r.URL.Query().Get("after") != "abc=" {
				t.Error("cursor lost")
			}
			fmt.Fprint(w, `[{"ghsa_id":"GHSA-aaaa-aaaa-aaaa","state":"triage"},{"ghsa_id":"GHSA-bbbb-bbbb-bbbb","state":"triage","description":"new"}]`)
		default:
			t.Error("unexpected request")
			w.WriteHeader(500)
		}
	}))
	defer server.Close()

	client := NewClient("test-token")
	client.baseURL = server.URL
	var pages []int
	advisories, err := client.List(context.Background(), "example/project", "triage", func(page int) {
		pages = append(pages, page)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(advisories) != 2 || advisories[0].ID != "GHSA-aaaa-aaaa-aaaa" || advisories[1].Description != "new" {
		t.Fatalf("unexpected advisories: %+v", advisories)
	}
	if len(pages) != 2 || pages[0] != 1 || pages[1] != 2 {
		t.Fatalf("unexpected progress: %v", pages)
	}
}

func TestListFailures(t *testing.T) {
	for _, tc := range []struct {
		name, body, link, want string
		status                 int
	}{
		{"unauthorized", "", "", "401", 401},
		{"forbidden", "", "", "403", 403},
		{"not found", "", "", "404", 404},
		{"rate limit", "", "", "rate limit", 429},
		{"server error", "", "", "500", 500},
		{"malformed", "{", "", "invalid JSON", 200},
		{"null", "null", "", "array", 200},
		{"trailing data", "[] {}", "", "array", 200},
		{"bad id", `[{"ghsa_id":"../../evil"}]`, "", "invalid GHSA", 200},
		{"foreign link", "[]", `<https://other.invalid/repos/example/project/security-advisories>; rel="next"`, "unexpected", 200},
		{"loop", "[]", `</repos/example/project/security-advisories?per_page=100>; rel="next"`, "repeated", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Link", tc.link)
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			client := NewClient("secret")
			client.baseURL = server.URL
			advisories, err := client.List(context.Background(), "example/project", "", nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "secret") || advisories != nil {
				t.Fatalf("expected safe %q error, got %v (%v)", tc.want, err, advisories)
			}
		})
	}
}

func TestListDoesNotReturnPartialResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("after") != "" {
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Link", `<?after=second>; rel="next"`)
		fmt.Fprint(w, `[{"ghsa_id":"GHSA-aaaa-aaaa-aaaa"}]`)
	}))
	defer server.Close()
	client := NewClient("test")
	client.baseURL = server.URL
	result, err := client.List(context.Background(), "example/project", "", nil)
	if err == nil || result != nil {
		t.Fatalf("expected error and no partial results, got %v, %v", result, err)
	}
}

func TestValidRepository(t *testing.T) {
	for _, repo := range []string{"owner/project", "hedgedoc/hedgedoc", "owner-1/test.repo", "owner/.github"} {
		if !ValidRepository(repo) {
			t.Errorf("rejected %q", repo)
		}
	}
	for _, repo := range []string{"owner", "https://github.com/o/r", "../project", "owner/..", "owner/.", "owner/repo.git", "a/b/c", "o/repo?x=1", "o/repo%2F"} {
		if ValidRepository(repo) {
			t.Errorf("accepted %q", repo)
		}
	}
}

func TestNumericRepositoryPagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/example/project/security-advisories":
			w.Header().Set("Link", `</repositories/123/security-advisories?after=abc>; rel="next"`)
		case "/repositories/123/security-advisories":
			if r.URL.Query().Get("state") != "draft" || r.URL.Query().Get("after") != "abc" {
				t.Errorf("missing required query values: %s", r.URL.RawQuery)
			}
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		fmt.Fprint(w, "[]")
	}))
	defer server.Close()
	client := NewClient("test")
	client.baseURL = server.URL
	if _, err := client.List(context.Background(), "example/project", "draft", nil); err != nil {
		t.Fatal(err)
	}
}
