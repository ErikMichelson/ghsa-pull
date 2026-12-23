// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ErikMichelson/ghsa-pull/internal/github"
	"github.com/ErikMichelson/ghsa-pull/internal/version"
)

func TestParseArgs(t *testing.T) {
	opts, err := parseArgs([]string{"owner/repo", "--directory", "test dir", "--filter=closed", "--force", "--token", "abc"}, io.Discard)
	if err != nil || opts.repo != "owner/repo" || opts.directory != "test dir" || opts.filter != "closed" || !opts.force || opts.token != "abc" {
		t.Fatalf("unexpected options: %+v, %v", opts, err)
	}
	for _, args := range [][]string{{}, {"repo"}, {"owner/repo", "--filter=wrong"}, {"owner/repo", "--directory="}, {"owner/repo", "extra"}} {
		if _, err := parseArgs(args, io.Discard); err == nil {
			t.Errorf("accepted invalid args: %v", args)
		}
	}
	opts, err = parseArgs([]string{"owner/repo"}, io.Discard)
	if err != nil || opts.directory != "." || opts.filter != "" || opts.force {
		t.Fatalf("unexpected defaults: %+v, %v", opts, err)
	}
}

func TestVersionAndHelp(t *testing.T) {
	for _, arg := range []string{"--help", "--version"} {
		t.Run(arg, func(t *testing.T) {
			output, err := os.CreateTemp(t.TempDir(), "output")
			if err != nil {
				t.Fatal(err)
			}
			defer output.Close()
			if err := Run(context.Background(), []string{arg}, nil, output, nil); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(output.Name())
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), "ghsa-pull "+version.Version) {
				t.Fatalf("missing version in %s output: %s", arg, data)
			}
			if arg == "--help" && !strings.Contains(string(data), "--version") {
				t.Fatalf("missing version flag in help: %s", data)
			}
		})
	}
}

func TestTokenOrder(t *testing.T) {
	for _, tc := range []struct {
		flag, gh, github, stdin, want string
	}{
		{"flag", "gh", "github", "stdin", "flag"},
		{"", "gh", "github", "stdin", "gh"},
		{"", "", "github", "stdin", "github"},
		{"", "", "", " stdin \n", "stdin"},
	} {
		con := &console{in: bufio.NewReader(strings.NewReader(tc.stdin)), out: io.Discard}
		getenv := func(key string) string {
			return map[string]string{"GH_TOKEN": tc.gh, "GITHUB_TOKEN": tc.github}[key]
		}
		got, err := getToken(tc.flag, getenv, con, nil)
		if err != nil || got != tc.want {
			t.Fatalf("unexpected token result: %v", err)
		}
	}
}

type fakeLister struct {
	advisories []github.Advisory
	err        error
}

func (f fakeLister) List(_ context.Context, _, _ string, progress func(int)) ([]github.Advisory, error) {
	progress(1)
	return f.advisories, f.err
}

func TestPullOverwrite(t *testing.T) {
	for _, tc := range []struct {
		name, answers, wantA, wantB string
		tty, force                  bool
	}{
		{"prompt", "invalid\nyes\nno\n", "new A", "old", true, false},
		{"default no", "\n\n", "old", "old", true, false},
		{"force", "", "new A", "new B", false, true},
		{"noninteractive", "", "old", "old", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			a := github.Advisory{ID: "GHSA-aaaa-aaaa-aaaa", Description: "new A"}
			b := github.Advisory{ID: "GHSA-bbbb-bbbb-bbbb", Description: "new B"}
			c := github.Advisory{ID: "GHSA-cccc-cccc-cccc", Description: "new C"}
			for _, id := range []string{a.ID, b.ID} {
				if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte("old"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var status, summary bytes.Buffer
			con := &console{in: bufio.NewReader(strings.NewReader(tc.answers)), out: &status, inputTTY: tc.tty, progressTTY: tc.tty}
			opts := options{repo: "owner/repo", directory: dir, force: tc.force}
			if err := pull(context.Background(), opts, fakeLister{advisories: []github.Advisory{a, b, c}}, con, &summary); err != nil {
				t.Fatal(err)
			}
			for id, want := range map[string]string{a.ID: tc.wantA, b.ID: tc.wantB, c.ID: "new C"} {
				got, err := os.ReadFile(filepath.Join(dir, id+".md"))
				if err != nil || !strings.Contains(string(got), want) {
					t.Fatalf("%s: expected %q, got %q (%v)", id, want, got, err)
				}
			}
			if !strings.Contains(summary.String(), "1 created") {
				t.Fatalf("unexpected summary: %s", &summary)
			}
			if tc.tty && strings.Count(status.String(), "already exists") < 2 {
				t.Fatalf("did not prompt for each existing file: %s", &status)
			}
			if !tc.tty && strings.Contains(status.String(), "\x1b") {
				t.Fatal("terminal escapes leaked to noninteractive output")
			}
		})
	}
}

func TestFailedFetchDoesNotCreateDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	con := &console{out: io.Discard}
	err := pull(context.Background(), options{directory: dir}, fakeLister{err: errors.New("API error")}, con, io.Discard)
	if err == nil {
		t.Fatal("expected API error")
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("output directory unexpectedly exists: %v", err)
	}
}
