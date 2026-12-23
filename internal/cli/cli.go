// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

// Package cli handles command-line arguments and orchestrates a read-only pull.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ErikMichelson/ghsa-pull/internal/export"
	"github.com/ErikMichelson/ghsa-pull/internal/github"
	"github.com/ErikMichelson/ghsa-pull/internal/version"

	"github.com/spf13/pflag"
	"golang.org/x/term"
)

type options struct {
	repo, directory, token, filter string
	force, version                 bool
}

func parseArgs(args []string, output io.Writer) (options, error) {
	var opts options
	flags := pflag.NewFlagSet("ghsa-pull", pflag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&opts.directory, "directory", ".", "Output directory (default: current working directory)")
	flags.StringVar(&opts.token, "token", "", "GitHub API token")
	flags.StringVar(&opts.filter, "filter", "", "Filter by state: triage, draft, published, closed (default: all)")
	flags.BoolVar(&opts.force, "force", false, "Overwrite existing files without prompting")
	flags.BoolVar(&opts.version, "version", false, "Show version")
	flags.Usage = func() {
		fmt.Fprintf(output, "ghsa-pull %s\n\n", version.Version)
		fmt.Fprintln(output, "Usage: ghsa-pull <owner/repo> [options]")
		fmt.Fprintln(output, "\nExport GitHub repository security advisories as Markdown files.\n\nOptions:")
		flags.PrintDefaults()
		fmt.Fprintln(output, "  -h, --help               Show this help")
	}
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	if opts.version {
		return opts, nil
	}
	if flags.NArg() != 1 || !github.ValidRepository(flags.Arg(0)) {
		return opts, errors.New("expected exactly one repository in owner/repo format (see --help)")
	}
	opts.repo = flags.Arg(0)
	if !github.ValidFilter(opts.filter) {
		return opts, errors.New("--filter must be one of: triage, draft, published, closed")
	}
	if opts.directory == "" {
		return opts, errors.New("--directory must not be empty")
	}
	return opts, nil
}

type advisoryLister interface {
	List(context.Context, string, string, func(int)) ([]github.Advisory, error)
}

// Run executes the CLI with args and the supplied standard streams.
// Prompts and transient progress go to stderr; the summary, help, and version
// output go to stdout. It returns an error if the requested operation fails.
func Run(ctx context.Context, args []string, stdin, stdout, stderr *os.File) error {
	opts, err := parseArgs(args, stdout)
	if errors.Is(err, pflag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	if opts.version {
		fmt.Fprintf(stdout, "ghsa-pull %s\n", version.Version)
		return nil
	}
	con := &console{
		in:          bufio.NewReader(stdin),
		out:         stderr,
		inputTTY:    term.IsTerminal(int(stdin.Fd())),
		progressTTY: term.IsTerminal(int(stderr.Fd())) && os.Getenv("TERM") != "dumb",
	}
	token, err := getToken(opts.token, os.Getenv, con, stdin)
	if err != nil {
		return err
	}
	return pull(ctx, opts, github.NewClient(token), con, stdout)
}

func getToken(flagToken string, getenv func(string) string, con *console, stdin *os.File) (string, error) {
	for _, token := range []string{flagToken, getenv("GH_TOKEN"), getenv("GITHUB_TOKEN")} {
		if token = strings.TrimSpace(token); token != "" {
			return validateToken(token)
		}
	}
	fmt.Fprint(con.out, "GitHub API token: ")
	var token string
	var err error
	if con.inputTTY {
		var raw []byte
		raw, err = term.ReadPassword(int(stdin.Fd()))
		token = string(raw)
		fmt.Fprintln(con.out)
	} else {
		token, err = con.readLine()
	}
	if err != nil {
		return "", errors.New("could not read token from stdin; set GH_TOKEN or GITHUB_TOKEN")
	}
	return validateToken(strings.TrimSpace(token))
}

func validateToken(token string) (string, error) {
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", errors.New("a nonempty GitHub API token without whitespace is required")
	}
	for _, r := range token {
		if r < 33 || r > 126 {
			return "", errors.New("GitHub API token contains invalid characters")
		}
	}
	return token, nil
}

func pull(ctx context.Context, opts options, client advisoryLister, con *console, stdout io.Writer) error {
	defer con.clearProgress()
	advisories, err := client.List(ctx, opts.repo, opts.filter, func(page int) {
		con.progress(fmt.Sprintf("Fetching advisories (page %d)...", page))
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(opts.directory, 0700); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	var created, replaced, skipped int
	for i, advisory := range advisories {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !github.ValidID(advisory.ID) {
			return errors.New("invalid advisory ID")
		}
		name := advisory.ID + ".md"
		path := filepath.Join(opts.directory, name)
		con.progress(fmt.Sprintf("Processing %d/%d: %s", i+1, len(advisories), name))
		exists, err := export.Exists(path)
		if err != nil {
			return fmt.Errorf("check %s: %w", name, err)
		}
		if exists && !opts.force {
			overwrite, err := con.confirmOverwrite(name)
			if err != nil {
				return err
			}
			if !overwrite {
				skipped++
				continue
			}
		}

		data, err := export.Markdown(opts.repo, advisory)
		if err != nil {
			return fmt.Errorf("render %s: %w", name, err)
		}
		if err := export.Write(path, data, exists); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
		if exists {
			replaced++
		} else {
			created++
		}
	}
	con.clearProgress()
	fmt.Fprintf(stdout, "Fetched %d advisories: %d created, %d overwritten, %d skipped.\n",
		len(advisories), created, replaced, skipped)
	return nil
}
