// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

// Package github implements the read-only repository security advisories API.
package github

// Advisory contains the report fields relevant to a local Markdown export.
// Pointer fields preserve the distinction between an unset value and zero.
type Advisory struct {
	ID              string          `json:"ghsa_id" yaml:"ghsa_id"`
	CVE             *string         `json:"cve_id" yaml:"cve_id"`
	URL             string          `json:"html_url" yaml:"url"`
	Summary         string          `json:"summary" yaml:"summary"`
	Description     string          `json:"description" yaml:"-"`
	State           string          `json:"state" yaml:"state"`
	Severity        *string         `json:"severity" yaml:"severity"`
	Author          *User           `json:"author" yaml:"author"`
	Publisher       *User           `json:"publisher" yaml:"publisher"`
	CreatedAt       *string         `json:"created_at" yaml:"created_at"`
	UpdatedAt       *string         `json:"updated_at" yaml:"updated_at"`
	PublishedAt     *string         `json:"published_at" yaml:"published_at"`
	ClosedAt        *string         `json:"closed_at" yaml:"closed_at"`
	WithdrawnAt     *string         `json:"withdrawn_at" yaml:"withdrawn_at"`
	Submission      *Submission     `json:"submission" yaml:"submission"`
	Identifiers     []Identifier    `json:"identifiers" yaml:"identifiers,omitempty"`
	Vulnerabilities []Vulnerability `json:"vulnerabilities" yaml:"vulnerabilities,omitempty"`
	CVSS            *CVSS           `json:"cvss" yaml:"cvss"`
	CVSSSeverities  *CVSSSeverities `json:"cvss_severities" yaml:"cvss_severities,omitempty"`
	CWEs            []CWE           `json:"cwes" yaml:"cwes,omitempty"`
	Credits         []Credit        `json:"credits" yaml:"credits,omitempty"`
}

type User struct {
	Login string `json:"login" yaml:"login"`
}

type Submission struct {
	Accepted *bool `json:"accepted" yaml:"accepted"`
}

type Identifier struct {
	Type  string  `json:"type" yaml:"type"`
	Value *string `json:"value" yaml:"value"`
}

type Vulnerability struct {
	Package                *Package `json:"package" yaml:"package"`
	VulnerableVersionRange *string  `json:"vulnerable_version_range" yaml:"vulnerable_version_range"`
	PatchedVersions        *string  `json:"patched_versions" yaml:"patched_versions"`
	VulnerableFunctions    []string `json:"vulnerable_functions" yaml:"vulnerable_functions,omitempty"`
}

type Package struct {
	Ecosystem string  `json:"ecosystem" yaml:"ecosystem"`
	Name      *string `json:"name" yaml:"name"`
}

type CVSS struct {
	Vector *string  `json:"vector_string" yaml:"vector_string"`
	Score  *float64 `json:"score" yaml:"score"`
}

type CVSSSeverities struct {
	V3 *CVSS `json:"cvss_v3" yaml:"cvss_v3"`
	V4 *CVSS `json:"cvss_v4" yaml:"cvss_v4"`
}

type CWE struct {
	ID   string `json:"cwe_id" yaml:"cwe_id"`
	Name string `json:"name" yaml:"name"`
}

type Credit struct {
	Login string `json:"login" yaml:"login"`
	Type  string `json:"type" yaml:"type"`
}
