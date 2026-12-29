package content

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ErrBadPath is returned for file paths outside content/ or not Markdown.
var ErrBadPath = errors.New("invalid file path")

// ErrConflict is returned when the file changed since it was read.
var ErrConflict = errors.New("the file changed on disk")

// Store reads and writes Markdown files under a content directory.
type Store struct {
	Dir string // absolute content directory
}

// Page is what the API returns for a file.
type Page struct {
	File   string  `json:"file"`
	ETag   string  `json:"etag"`
	Fields []Field `json:"fields"`
	Body   string  `json:"body"`
}

// Resolve validates a path relative to the content directory and returns
// the absolute path. It rejects absolute paths, "..", non .md files and
// symlinks that point outside the content directory.
func (s *Store) Resolve(file string) (string, error) {
	if file == "" || filepath.IsAbs(file) || strings.HasPrefix(file, "/") || strings.Contains(file, "\\") {
		return "", ErrBadPath
	}
	clean := filepath.Clean(filepath.FromSlash(file))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", ErrBadPath
	}
	for _, part := range strings.Split(filepath.ToSlash(clean), "/") {
		if part == ".." {
			return "", ErrBadPath
		}
	}
	if strings.ToLower(filepath.Ext(clean)) != ".md" {
		return "", ErrBadPath
	}
	base, err := filepath.EvalSymlinks(s.Dir)
	if err != nil {
		return "", err
	}
	full := filepath.Join(base, clean)
	real, err := filepath.EvalSymlinks(full)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("%w: %s does not exist", ErrBadPath, file)
		}
		return "", err
	}
	if !Within(base, real) {
		return "", ErrBadPath
	}
	return real, nil
}

// Within reports whether path is inside dir (both absolute, already clean).
func Within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// ETag returns a strong ETag for file contents.
func ETag(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

// Read loads a page.
func (s *Store) Read(file string, hints []Hint) (*Page, error) {
	full, err := s.Resolve(file)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	return pageFrom(file, data, hints)
}

func pageFrom(file string, data []byte, hints []Hint) (*Page, error) {
	doc, err := Parse(data)
	if err != nil {
		return nil, err
	}
	return &Page{File: filepath.ToSlash(filepath.Clean(file)), ETag: ETag(data), Fields: doc.Fields(hints), Body: doc.Body()}, nil
}

// Update applies changes to a file if its ETag still matches.
func (s *Store) Update(file, etag string, set map[string]any, hints []Hint) (*Page, error) {
	full, err := s.Resolve(file)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	if etag != ETag(data) {
		return nil, ErrConflict
	}
	doc, err := Parse(data)
	if err != nil {
		return nil, err
	}
	// Apply in a stable order so errors are deterministic.
	for _, path := range sortedKeys(set) {
		if err := doc.Set(path, set[path]); err != nil {
			return nil, fmt.Errorf("%w value for %s: %v", ErrInvalid, path, err)
		}
	}
	out, err := doc.Bytes()
	if err != nil {
		return nil, err
	}
	if string(out) != string(data) {
		if err := WriteAtomic(full, out); err != nil {
			return nil, err
		}
	}
	return pageFrom(file, out, hints)
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// WriteAtomic writes a file via a temp file in the same directory and a
// rename, keeping the original file mode.
func WriteAtomic(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".hugo-inline-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
