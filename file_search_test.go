// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFdArgs(t *testing.T) {
	args := fdArgs("--exec=rm")
	if n := len(args); args[n-2] != "--" || args[n-1] != "--exec=rm" {
		t.Errorf("query is not protected: %q", args)
	}
	for query, want := range map[string][2]bool{"a": {false, false}, ".env": {true, false}, "x/.y": {true, true}, "x/y": {false, true}} {
		got := [2]bool{slices.Contains(fdArgs(query), "--hidden"), slices.Contains(fdArgs(query), "--full-path")}
		if got != want {
			t.Errorf("%q: hidden, full path = %v, want %v", query, got, want)
		}
	}
}

func TestBestFilesOrderAndLimit(t *testing.T) {
	in := "/usr/tax.pdf\x00/home/ana/old/my tax.pdf\x00/home/ana/a/b/tax.pdf\x00/home/ana/dl/tax.pdf\x00/home/ana/dl/sub/a\ntax\x00/home/ana/tax/\x00/cut"
	got, more, err := bestFiles(strings.NewReader(in), "TAX", "/home/ana/dl", "/home/ana/")
	want := []foundFile{{"/home/ana/dl/sub/a\ntax", false}, {"/home/ana/tax", true}, {"/home/ana/a/b/tax.pdf", false},
		{"/home/ana/old/my tax.pdf", false}, {"/usr/tax.pdf", false}}
	if err != nil || more || !slices.Equal(got, want) {
		t.Errorf("got %v, %v, %v", got, more, err)
	}
	var b strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&b, "/usr/x%d\x00", i)
	}
	b.WriteString("/home/ana/x\x00")
	got, more, _ = bestFiles(strings.NewReader(b.String()), "x", "/tmp", "/home/ana")
	if len(got) != fileSearchLimit || !more || got[0].path != "/home/ana/x" {
		t.Errorf("limit: %d results, more %v, first %v", len(got), more, got[0])
	}
}

func TestSearchFiles(t *testing.T) {
	if _, err := findFd(); err != nil {
		t.Skip(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old := fileSearchRoot
	fileSearchRoot = root
	t.Cleanup(func() { fileSearchRoot = old })
	for _, name := range []string{"far/away/Tax [2026].pdf", "proc/tax [2026]", ".hidden/tax [2026]"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	got, _, err := searchFiles(context.Background(), "tax [2026]", "/none", "/nohome")
	if err != nil || len(got) != 1 || got[0].path != filepath.Join(root, "far/away/Tax [2026].pdf") {
		t.Errorf("got %v, %v", got, err)
	}
	c, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := searchFiles(c, "tax", "/none", "/nohome"); err == nil {
		t.Error("a cancelled search should report an error")
	}
}

func TestSearchFilesWithoutFd(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, _, err := searchFiles(context.Background(), "tax", "/", "/"); !errors.Is(err, errNoFd) {
		t.Errorf("got %v", err)
	}
}
