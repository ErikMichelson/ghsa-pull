// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

type console struct {
	in          *bufio.Reader
	out         io.Writer
	inputTTY    bool
	progressTTY bool
	active      bool
}

func (c *console) progress(message string) {
	if c.progressTTY {
		fmt.Fprintf(c.out, "\r\x1b[2K%s", message)
		c.active = true
	}
}

func (c *console) clearProgress() {
	if c.active {
		fmt.Fprint(c.out, "\r\x1b[2K")
		c.active = false
	}
}

func (c *console) readLine() (string, error) {
	line, err := c.in.ReadString('\n')
	if errors.Is(err, io.EOF) && line != "" {
		err = nil // Allow a final line without a trailing newline.
	}
	return line, err
}

func (c *console) confirmOverwrite(name string) (bool, error) {
	c.clearProgress()
	if !c.inputTTY {
		fmt.Fprintf(c.out, "Skipping existing %s (use --force to overwrite non-interactively).\n", name)
		return false, nil
	}
	for {
		fmt.Fprintf(c.out, "%s already exists. Overwrite? [y/N] ", name)
		answer, err := c.readLine()
		if err != nil {
			return false, fmt.Errorf("read overwrite confirmation: %w", err)
		}
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "y", "yes":
			return true, nil
		case "", "n", "no":
			return false, nil
		default:
			fmt.Fprintln(c.out, "Please answer yes or no.")
		}
	}
}
