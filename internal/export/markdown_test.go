// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

package export

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ErikMichelson/ghsa-pull/internal/github"

	"go.yaml.in/yaml/v3"
)

func TestMarkdown(t *testing.T) {
	falseValue := false
	advisory := github.Advisory{
		ID:          "GHSA-abcd-1234-efgh",
		Summary:     "Example: tricky — summary\nwith a second line",
		State:       "triage",
		Description: "## Original report\n\n```text\nexample\n```\n",
		Submission:  &github.Submission{Accepted: &falseValue},
	}
	data, err := Markdown("owner/repo", advisory)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(string(data), "---\n", 3)
	if len(parts) != 3 || parts[0] != "" || parts[2] != "\n"+advisory.Description {
		t.Fatalf("report body was not preserved: %s", data)
	}
	var frontmatter struct {
		Repository      string `yaml:"repository"`
		github.Advisory `yaml:",inline"`
	}
	if err := yaml.Unmarshal([]byte(parts[1]), &frontmatter); err != nil {
		t.Fatal(err)
	}
	if frontmatter.Repository != "owner/repo" || frontmatter.Summary != advisory.Summary ||
		frontmatter.ID != advisory.ID || frontmatter.Submission == nil ||
		frontmatter.Submission.Accepted == nil || *frontmatter.Submission.Accepted {
		t.Fatalf("unexpected front matter: %+v", frontmatter)
	}
	again, err := Markdown("owner/repo", advisory)
	if err != nil || !bytes.Equal(data, again) {
		t.Fatal("markdown rendering is not deterministic")
	}
}
