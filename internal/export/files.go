// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

package export

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Exists reports whether path names an existing regular file without following
// symlinks. It returns an error if path exists but is not a regular file.
func Exists(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("%s is not a regular file", filepath.Base(path))
	}
	return true, nil
}

// Write publishes data from a private temporary file in path's directory.
// If replace is false, it fails when path already exists, including when a file
// is created concurrently. If replace is true, it replaces an existing regular
// file or creates path if it does not exist.
func Write(path string, data []byte, replace bool) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".ghsa-pull-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())

	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if replace {
		if _, err := Exists(path); err != nil {
			return err
		}
		return os.Rename(temp.Name(), path)
	}
	return os.Link(temp.Name(), path)
}
