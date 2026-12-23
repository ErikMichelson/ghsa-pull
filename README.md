# ghsa-pull

**CLI to download GitHub security reports to a local directory for further processing.**

[![Linux | amd64](https://img.shields.io/badge/Linux-amd64-blue)](https://nightly.link/ErikMichelson/ghsa-pull/workflows/build/main/ghsa-pull-linux-amd64.zip)
[![Linux | arm64](https://img.shields.io/badge/Linux-arm64-orange)](https://nightly.link/ErikMichelson/ghsa-pull/workflows/build/main/ghsa-pull-linux-arm64.zip)
[![macOS | amd64](https://img.shields.io/badge/macOS-amd64-blue)](https://nightly.link/ErikMichelson/ghsa-pull/workflows/build/main/ghsa-pull-darwin-amd64.zip)
[![macOS | arm64](https://img.shields.io/badge/macOS-arm64-orange)](https://nightly.link/ErikMichelson/ghsa-pull/workflows/build/main/ghsa-pull-darwin-arm64.zip)
[![Windows | amd64](https://img.shields.io/badge/Windows-amd64-blue)](https://nightly.link/ErikMichelson/ghsa-pull/workflows/build/main/ghsa-pull-windows-amd64.zip)
[![Windows | arm64](https://img.shields.io/badge/Windows-arm64-orange)](https://nightly.link/ErikMichelson/ghsa-pull/workflows/build/main/ghsa-pull-windows-arm64.zip)

Downloads are ZIP artifacts from the latest successful build on `main`, served via nightly.link.

This can be done using some cURL calls and the GitHub API directly as well, there's no magic inside, it's just a small little helping wrapper.

## Why?

FOSS maintainers are overwhelmed by the amount of (slop) security reports being submitted via GitHub's private vulnerability disclosure feature. While most of these reports are legitimate, not all classify as real security problems but instead as bugs, and need in-depth review.
While most of today's reports are AI-generated, maintainers might want to use AI based tools for triaging, such as clustering and sorting out duplicates. Personally, I'm of the opinion that this is acceptable as long as the individual review is still carried out by a human but standpoints differ of course.

This tool aims at making local preprocessing of the given reports easier by syncing them as Markdown files into a local directory.

## Usage

```text
ghsa-pull <owner/repo> [options]
```

The CLI downloads security reports for the specified GitHub repo into the current working directory. The options allow some adjustments.

### Options

| Option             | Behavior |
| ------------------ | --- |
| `--directory PATH` | Output directory (default: current working directory), created if missing |
| `--token TOKEN`    | GitHub API token (default: read from env variable) |
| `--filter STATE`   | `triage`, `draft`, `published`, or `closed` (default: all) |
| `--force`          | Replace existing local files without prompting |
| `--help`           | Show usage information |


### Authentication

For authentication against GitHub the following environment variables will be checked for a PAT. It should have at least the **Repository security advisories: Read** permission.

- `GH_TOKEN`
- `GITHUB_TOKEN`

If no token is present using environment variables and CLI options, the user will be asked to provide it on STDIN.

### Examples

```sh
# Download all reports into the local working directory
ghsa-pull example/my-repo

# Use the GitHub CLI login
ghsa-pull example/my-repo --token "$(gh auth token)"

# Download only reports on triage to the reports directory and overwrite existing ones
ghsa-pull example/my-repo --directory ./reports --filter triage --force
```

## Output format

Downloaded files are stored in Markdown format as `GHSA-xxxx-xxxx-xxxx.md`.
They contain a YAML frontmatter with metadata from the security report.


```markdown
---
repository: example/my-repo
ghsa_id: GHSA-abcd-1234-efgh
cve_id: null
url: https://github.com/example/my-repo/security/advisories/GHSA-abcd-1234-efgh
summary: Example report
state: triage
---

Original Markdown report
```

## Development

This tool uses the standard Go toolchain and requires at least Go 1.26.  
The repository uses modern SHA256 hashing for Git, this requires a modern git version.

```sh
go build -o dist/ghsa-pull cmd/ghsa-pull.go
```

The project uses standard Go formatting, vet and tests.

## Privacy

This tool catches errors and exceptions and reports them anonymously to the developer using a self-hosted Sentry
instance. PII is stripped and other identifiable information removed before sending.
You can opt out by setting the environment variable `DO_NOT_TRACK=1`, following [donottrack.sh](https://donottrack.sh/)
recommendation.

## License

Written by Erik Michelson, 2026.
Licensed under MIT.
