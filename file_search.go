// SPDX-License-Identifier: AGPL-3.0-only

package main

// file_search.go: whole-system file search for the attachment picker, done by
// the external program fd. It runs without a shell and off the UI goroutine.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	fileSearchDelay   = 250 * time.Millisecond // wait for typing to pause
	fileSearchTimeout = 60 * time.Second
	fileSearchLimit   = 200 // results shown
	fileSearchMin     = 2   // shortest query, in characters
)

var errNoFd = errors.New("fd is not installed")

// fileSearchRoot is where the search starts; tests replace it.
var fileSearchRoot = "/"

// foundFile is one search result.
type foundFile struct {
	path  string
	isDir bool
}

// findFd returns the path of fd, which Debian and Ubuntu name fdfind.
func findFd() (string, error) {
	for _, name := range []string{"fd", "fdfind"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errNoFd
}

// fdArgs builds the arguments. The query is literal text after "--", so it is
// never read as an option or a pattern. Kernel file systems and per-user
// runtime mounts are skipped; hidden files are found only when asked for.
func fdArgs(query string) []string {
	args := []string{"--print0", "--color=never", "--absolute-path", "--ignore-case", "--fixed-strings",
		"--no-ignore", "--type=file", "--type=directory",
		"--exclude=/proc", "--exclude=/sys", "--exclude=/dev", "--exclude=/run/user"}
	if strings.HasPrefix(query, ".") || strings.Contains(query, "/.") {
		args = append(args, "--hidden")
	}
	if strings.Contains(query, "/") {
		args = append(args, "--full-path")
	}
	return append(args, "--", query)
}

// searchFiles returns the best matches for query, best first, and whether
// there were more than fileSearchLimit.
func searchFiles(parent context.Context, query, dir, home string) ([]foundFile, bool, error) {
	fd, err := findFd()
	if err != nil {
		return nil, false, err
	}
	c, cancel := context.WithTimeout(parent, fileSearchTimeout)
	defer cancel()
	cmd := exec.CommandContext(c, fd, fdArgs(query)...)
	cmd.Dir = fileSearchRoot
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false, err
	}
	if err := cmd.Start(); err != nil {
		return nil, false, err
	}
	found, more, readErr := bestFiles(out, query, dir, home)
	if readErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	switch {
	case c.Err() != nil && readErr == nil:
		return found, more, c.Err()
	case readErr != nil:
		return found, more, readErr
	case waitErr != nil && len(found) == 0:
		if line, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n"); line != "" {
			return nil, false, errors.New(line)
		}
		return nil, false, waitErr
	}
	return found, more, nil
}

// bestFiles reads NUL-separated paths and keeps the best fileSearchLimit, so
// a short query with very many matches does not fill the memory.
func bestFiles(r io.Reader, query, dir, home string) ([]foundFile, bool, error) {
	type ranked struct {
		foundFile
		place, name, depth int
	}
	query = strings.ToLower(query)
	home = filepath.Clean(home)
	var best []ranked
	more := false
	trim := func() {
		sort.Slice(best, func(i, j int) bool {
			a, b := best[i], best[j]
			if a.place != b.place {
				return a.place < b.place
			}
			if a.name != b.name {
				return a.name < b.name
			}
			if a.depth != b.depth {
				return a.depth < b.depth
			}
			return a.path < b.path
		})
		if len(best) > fileSearchLimit {
			best, more = best[:fileSearchLimit], true
		}
	}
	in := bufio.NewReader(r)
	var err error
	for {
		var raw string
		raw, err = in.ReadString(0)
		if err != nil {
			break // an unterminated path is incomplete
		}
		raw = strings.TrimSuffix(raw, "\x00")
		path := filepath.Clean(raw)
		if filepath.Dir(path) == dir {
			continue // the picker lists the open folder itself
		}
		f := ranked{foundFile: foundFile{path, strings.HasSuffix(raw, "/")}, place: 2, name: 1, depth: strings.Count(path, "/")}
		switch {
		case within(path, dir) && !within(home, dir):
			f.place = 0
		case within(path, home):
			f.place = 1
		}
		if strings.HasPrefix(strings.ToLower(filepath.Base(path)), query) {
			f.name = 0
		}
		if best = append(best, f); len(best) >= 20*fileSearchLimit {
			trim()
		}
	}
	trim()
	files := make([]foundFile, len(best))
	for i, f := range best {
		files[i] = f.foundFile
	}
	if err == io.EOF {
		err = nil
	}
	return files, more, err
}

// within reports whether path is dir or below it. Both must be clean.
func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, "/")+"/")
}

// shortPath writes the home folder as ~.
func shortPath(path, home string) string {
	if home = filepath.Clean(home); home != "/" && within(path, home) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}
