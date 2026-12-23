// SPDX-FileCopyrightText: 2026 Erik Michelson
//
// SPDX-License-Identifier: MIT

package export

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "GHSA-abcd-1234-efgh.md")
	if err := Write(path, []byte("first"), false); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, []byte("unexpected"), false); err == nil {
		t.Fatal("existing file was not protected")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "first" {
		t.Fatalf("unexpected contents: %q, %v", data, err)
	}
	if err := Write(path, []byte("second"), true); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "second" {
		t.Fatalf("unexpected contents: %q, %v", data, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("expected mode 0600: %v, %v", info, err)
		}
	}
}

func TestRefusesNonRegularFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.md")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Exists(path); err == nil {
		t.Fatal("accepted directory as output file")
	}
	target := filepath.Join(dir, "target.md")
	if err := os.WriteFile(target, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.md")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}
	if err := Write(link, []byte("bad"), true); err == nil {
		t.Fatal("accepted symlink")
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "untouched" {
		t.Fatalf("symlink target changed: %q, %v", data, err)
	}
}
