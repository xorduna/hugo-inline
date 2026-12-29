// Package gitops lists, commits and pushes the files edited in the site.
// The site may live inside a larger repository; paths are reported
// relative to the site directory.
package gitops

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrNotRepo is returned when the site is not inside a git repository.
var ErrNotRepo = errors.New("the site is not inside a git repository")

// ErrNothing is returned by Commit when there is nothing to save.
var ErrNothing = errors.New("there are no changes to save")

// Repo runs git for a site directory and a set of watched paths
// (relative to the site, e.g. "content", "static/images").
type Repo struct {
	Site  string
	Paths []string
}

func (r *Repo) git(args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", r.Site}, args...)...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if strings.Contains(msg, "not a git repository") {
			return "", ErrNotRepo
		}
		if msg == "" {
			msg = err.Error()
		}
		return out.String(), fmt.Errorf("git %s: %s", args[0], msg)
	}
	return out.String(), nil
}

// Pending returns changed files under the watched paths, relative to the site.
func (r *Repo) Pending() ([]string, error) {
	prefix, err := r.git("rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	prefix = strings.TrimSpace(prefix)
	// Pathspecs that match nothing are fine for status.
	out, err := r.git(append([]string{"status", "--porcelain", "-z", "--untracked-files=all", "--"}, r.Paths...)...)
	if err != nil {
		return nil, err
	}
	files := []string{}
	entries := strings.Split(out, "\x00")
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if len(e) < 4 {
			continue
		}
		if e[0] == 'R' || e[0] == 'C' {
			i++ // skip the original name of a rename
		}
		files = append(files, strings.TrimPrefix(e[3:], prefix))
	}
	return files, nil
}

// Result describes a saved commit.
type Result struct {
	Commit string   `json:"commit"`
	Files  []string `json:"files"`
	Pushed bool     `json:"pushed"`
}

// Commit stages and commits the watched paths only, and pushes if asked.
func (r *Repo) Commit(push bool) (*Result, error) {
	files, err := r.Pending()
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, ErrNothing
	}
	if _, err := r.git(append([]string{"add", "-A", "--"}, files...)...); err != nil {
		return nil, err
	}
	// "commit -- files" commits only those files, leaving anything else the
	// user staged untouched.
	args := append([]string{"commit", "-m", Message(files), "--"}, files...)
	if _, err := r.git(args...); err != nil {
		return nil, err
	}
	hash, err := r.git("rev-parse", "--short", "HEAD")
	if err != nil {
		return nil, err
	}
	res := &Result{Commit: strings.TrimSpace(hash), Files: files}
	if push {
		if _, err := r.git("push"); err != nil {
			return res, fmt.Errorf("committed %s but push failed: %w", res.Commit, err)
		}
		res.Pushed = true
	}
	return res, nil
}

// Message builds the commit message for the saved files.
func Message(files []string) string {
	const max = 3
	names := files
	if len(files) > max {
		names = files[:max]
	}
	msg := "hugo-inline: update " + strings.Join(names, ", ")
	if len(files) > max {
		msg += fmt.Sprintf(" and %d more", len(files)-max)
	}
	return msg
}
