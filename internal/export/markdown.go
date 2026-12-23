// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

// Package export renders and writes security advisories as local Markdown files.
package export

import (
	"bytes"

	"github.com/ErikMichelson/ghsa-pull/internal/github"

	"go.yaml.in/yaml/v3"
)

// Markdown returns advisory metadata as YAML front matter followed by the
// report description. It adds a final newline to a nonempty description if needed.
func Markdown(repo string, advisory github.Advisory) ([]byte, error) {
	metadata := struct {
		Repository      string `yaml:"repository"`
		github.Advisory `yaml:",inline"`
	}{repo, advisory}

	var result bytes.Buffer
	result.WriteString("---\n")
	encoder := yaml.NewEncoder(&result)
	encoder.SetIndent(2)
	if err := encoder.Encode(metadata); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	result.WriteString("---\n\n")
	result.WriteString(advisory.Description)
	if len(advisory.Description) > 0 && advisory.Description[len(advisory.Description)-1] != '\n' {
		result.WriteByte('\n')
	}
	return result.Bytes(), nil
}
