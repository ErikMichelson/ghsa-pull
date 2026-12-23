// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"
	"os"

	"github.com/ErikMichelson/ghsa-pull/internal/cli"
	"github.com/ErikMichelson/ghsa-pull/internal/reporting"
)

func main() {
	os.Exit(run())
}

func run() int {
	reporter := reporting.New()
	defer reporter.Flush()
	defer func() {
		if value := recover(); value != nil {
			reporter.Panic()
			panic(value)
		}
	}()
	if err := cli.Run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "ghsa-pull:", err)
		reporter.Error(err)
		return 1
	}
	return 0
}
