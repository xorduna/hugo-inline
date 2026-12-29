// Package api implements the editor's JSON API under /__cms/api/v1.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"hugo-inline/internal/content"
	"hugo-inline/internal/gitops"
	"hugo-inline/internal/media"
)

// Prefix is where the API is mounted.
const Prefix = "/__cms/api/v1"

// Config is the site the API edits.
type Config struct {
	Site      string // absolute site directory
	ImagesDir string // relative to Site, default "static/images"
	MaxUpload int64  // bytes
	GitPush   bool
	Lang      string
	Panel     string // "overlay" (panel over the page) or "push" (page shrinks)
	// Pages maps page URL paths to content files (hugo.Pages). Optional.
	Pages func() (map[string]string, error)
}

// Server handles API requests.
type Server struct {
	cfg     Config
	store   *content.Store
	repo    *gitops.Repo
	root    string // absolute static/ or assets/: image values are relative to it
	content string // absolute content directory

	pagesMu sync.Mutex
	pages   map[string]string // cache of cfg.Pages
}

// New creates the API server.
func New(cfg Config) *Server {
	if cfg.ImagesDir == "" {
		cfg.ImagesDir = filepath.Join("static", "images")
	}
	// Sites that keep their images as Hugo resources (assets/images, used with
	// resources.Get) and have no static/images: use that folder by default.
	if cfg.ImagesDir == filepath.Join("static", "images") &&
		!isDir(filepath.Join(cfg.Site, "static", "images")) && isDir(filepath.Join(cfg.Site, "assets", "images")) {
		cfg.ImagesDir = filepath.Join("assets", "images")
	}
	if cfg.MaxUpload == 0 {
		cfg.MaxUpload = 15 << 20
	}
	// Resolved paths are compared with the site dir: resolve it the same way.
	cfg.Site = mustReal(cfg.Site)
	contentDir := filepath.Join(cfg.Site, "content")
	return &Server{
		cfg:     cfg,
		store:   &content.Store{Dir: contentDir},
		repo:    &gitops.Repo{Site: cfg.Site, Paths: []string{"content", filepath.ToSlash(cfg.ImagesDir)}},
		root:    filepath.Join(cfg.Site, strings.Split(filepath.ToSlash(cfg.ImagesDir), "/")[0]),
		content: contentDir,
	}
}

// Handler returns the API routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+Prefix+"/config", s.getConfig)
	mux.HandleFunc("GET "+Prefix+"/files", s.getFiles)
	mux.HandleFunc("GET "+Prefix+"/page", s.getPage)
	mux.HandleFunc("PUT "+Prefix+"/page", s.putPage)
	mux.HandleFunc("GET "+Prefix+"/images", s.getImages)
	mux.HandleFunc("GET "+Prefix+"/media", s.getMedia)
	mux.HandleFunc("POST "+Prefix+"/upload", s.upload)
	mux.HandleFunc("GET "+Prefix+"/status", s.getStatus)
	mux.HandleFunc("POST "+Prefix+"/save", s.save)
	mux.HandleFunc(Prefix+"/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// fail maps known errors to status codes.
func fail(w http.ResponseWriter, err error) {
	var maxErr *http.MaxBytesError
	switch {
	case errors.Is(err, content.ErrBadPath):
		if strings.Contains(err.Error(), "does not exist") {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, content.ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, content.ErrUnsupported), errors.Is(err, content.ErrInvalid), errors.Is(err, media.ErrHEIC), errors.Is(err, media.ErrUnsupported):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, gitops.ErrNotRepo), errors.Is(err, gitops.ErrNothing):
		writeError(w, http.StatusConflict, err.Error())
	case errors.As(err, &maxErr):
		writeError(w, http.StatusRequestEntityTooLarge, "the file is too large")
	default:
		log.Printf("api error: %v", err)
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

// getFiles maps page URLs (?url=/tours/x/&url=/) to content files.
// The list is cached and reloaded when a URL is unknown (a new page).
func (s *Server) getFiles(w http.ResponseWriter, r *http.Request) {
	urls := r.URL.Query()["url"]
	s.pagesMu.Lock()
	defer s.pagesMu.Unlock()
	missing := s.pages == nil
	for _, u := range urls {
		if _, ok := s.pages[u]; !ok {
			missing = true
		}
	}
	if missing && s.cfg.Pages != nil {
		pages, err := s.cfg.Pages()
		if err != nil {
			fail(w, err)
			return
		}
		s.pages = pages
	}
	files := map[string]string{}
	for _, u := range urls {
		if f, ok := s.pages[u]; ok {
			files[u] = f
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files})
}

func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"lang": s.cfg.Lang, "gitPush": s.cfg.GitPush, "panel": s.cfg.Panel})
}

// parseHints reads "path" or "path:type" values.
func parseHints(values []string) []content.Hint {
	var hints []content.Hint
	for _, v := range values {
		h := content.Hint{Path: v}
		if i := strings.LastIndex(v, ":"); i > 0 {
			h.Path, h.Type = v[:i], v[i+1:]
		}
		hints = append(hints, h)
	}
	return hints
}

func (s *Server) getPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, err := s.store.Read(q.Get("file"), parseHints(q["hint"]))
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("ETag", p.ETag)
	writeJSON(w, http.StatusOK, s.decorate(p))
}

type putRequest struct {
	File  string         `json:"file"`
	Set   map[string]any `json:"set"`
	Hints []string       `json:"hints"`
}

func (s *Server) putPage(w http.ResponseWriter, r *http.Request) {
	etag := r.Header.Get("If-Match")
	if etag == "" {
		writeError(w, http.StatusPreconditionRequired, "If-Match header is required")
		return
	}
	var req putRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 10<<20))
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	p, err := s.store.Update(req.File, etag, req.Set, parseHints(req.Hints))
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("ETag", p.ETag)
	writeJSON(w, http.StatusOK, s.decorate(p))
}

// pageResponse adds preview URLs for image fields.
type pageResponse struct {
	*content.Page
	Previews map[string]string `json:"previews"`
}

func (s *Server) decorate(p *content.Page) pageResponse {
	prev := map[string]string{}
	for _, f := range p.Fields {
		if f.Type == content.TypeImage {
			if v, ok := f.Value.(string); ok && v != "" {
				prev[f.Path] = s.mediaURL(p.File, v)
			}
		}
	}
	return pageResponse{Page: p, Previews: prev}
}

func (s *Server) mediaURL(file, value string) string {
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return value
	}
	return Prefix + "/media?file=" + url.QueryEscape(file) + "&value=" + url.QueryEscape(value)
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// isBundle reports whether a content file is a leaf page bundle.
func isBundle(file string) bool { return path.Base(file) == "index.md" }

// resolveMedia finds the file on disk for an image value as Hugo would:
// a page bundle resource first, then a file under static/ or assets/.
func (s *Server) resolveMedia(file, value string) (string, bool) {
	if !media.ImageExts[strings.ToLower(path.Ext(value))] {
		return "", false
	}
	full, err := s.store.Resolve(file)
	if err != nil {
		return "", false
	}
	var candidates []string
	if !strings.HasPrefix(value, "/") {
		candidates = append(candidates, filepath.Join(filepath.Dir(full), filepath.FromSlash(value)))
	}
	rel := filepath.FromSlash(strings.TrimPrefix(value, "/"))
	for _, root := range []string{s.root, filepath.Join(s.cfg.Site, "static"), filepath.Join(s.cfg.Site, "assets")} {
		candidates = append(candidates, filepath.Join(root, rel))
	}
	for _, c := range candidates {
		c = filepath.Clean(c)
		if !content.Within(s.cfg.Site, c) {
			continue
		}
		if real, err := filepath.EvalSymlinks(c); err == nil && content.Within(s.cfg.Site, real) {
			if fi, err := os.Stat(real); err == nil && fi.Mode().IsRegular() {
				return real, true
			}
		}
	}
	return "", false
}

func mustReal(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func (s *Server) getMedia(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, ok := s.resolveMedia(q.Get("file"), q.Get("value"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	if strings.EqualFold(filepath.Ext(p), ".svg") {
		// Never let an SVG run scripts in our origin.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	}
	http.ServeFile(w, r, p)
}

// Image is an image that can be picked for a field.
type Image struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	URL   string `json:"url"`
	Dir   string `json:"dir"` // directory relative to the site, for display
}

type imagesResponse struct {
	Bundle    bool    `json:"bundle"`
	UploadDir string  `json:"uploadDir"` // relative to the site
	Images    []Image `json:"images"`
}

func (s *Server) getImages(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	file := q.Get("file")
	full, err := s.store.Resolve(file)
	if err != nil {
		fail(w, err)
		return
	}
	current := s.currentValue(full, q.Get("path"))
	res := imagesResponse{Images: []Image{}}
	dest, _ := s.uploadDir(file, full, current)
	res.UploadDir = filepath.ToSlash(relTo(s.cfg.Site, dest))
	res.Bundle = isBundle(file)

	add := func(abs, value string) {
		res.Images = append(res.Images, Image{
			Name:  filepath.Base(abs),
			Value: value,
			URL:   s.mediaURL(file, value),
			Dir:   filepath.ToSlash(relTo(s.cfg.Site, filepath.Dir(abs))),
		})
	}
	if res.Bundle {
		dir := filepath.Dir(full)
		walkImages(dir, func(abs string) {
			add(abs, filepath.ToSlash(relTo(dir, abs)))
		})
	}
	slash := strings.HasPrefix(current, "/")
	walkImages(filepath.Join(s.cfg.Site, s.cfg.ImagesDir), func(abs string) {
		v := filepath.ToSlash(relTo(s.root, abs))
		if slash {
			v = "/" + v
		}
		add(abs, v)
	})
	// Images in the upload folder first, then by folder and name.
	sort.SliceStable(res.Images, func(i, j int) bool {
		a, b := res.Images[i], res.Images[j]
		if (a.Dir == res.UploadDir) != (b.Dir == res.UploadDir) {
			return a.Dir == res.UploadDir
		}
		if a.Dir != b.Dir {
			return a.Dir < b.Dir
		}
		return a.Name < b.Name
	})
	writeJSON(w, http.StatusOK, res)
}

func relTo(base, p string) string {
	if r, err := filepath.Rel(base, p); err == nil {
		return r
	}
	return p
}

func walkImages(dir string, fn func(abs string)) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && p != dir {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() && media.ImageExts[strings.ToLower(filepath.Ext(p))] {
			fn(p)
		}
		return nil
	})
}

// currentValue returns the string value of a field, or "". For a list it
// returns the last item (or the last item's image, for a list of objects),
// so a new gallery image goes next to the others.
func (s *Server) currentValue(full, fieldPath string) string {
	if fieldPath == "" {
		return ""
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return ""
	}
	doc, err := content.Parse(data)
	if err != nil {
		return ""
	}
	n := doc.Lookup(fieldPath)
	if n == nil {
		return ""
	}
	if n.Kind == yaml.SequenceNode {
		for i := len(n.Content) - 1; i >= 0; i-- {
			item := n.Content[i]
			if item.Value != "" {
				return item.Value
			}
			// A list of objects: the item's image, if it has one.
			for j := 1; j < len(item.Content); j += 2 {
				if v := item.Content[j].Value; media.ImageExts[strings.ToLower(path.Ext(v))] {
					return v
				}
			}
		}
		return ""
	}
	return n.Value
}

// uploadDir decides where an uploaded image goes and how its value is
// written: next to a page bundle (bare file name), or in the images folder
// (path relative to static/ or assets/, in the style of the current value).
func (s *Server) uploadDir(file, full, current string) (dir string, valueFor func(name string) string) {
	if isBundle(file) {
		return filepath.Dir(full), func(name string) string { return name }
	}
	dir = filepath.Join(s.cfg.Site, s.cfg.ImagesDir)
	slash := strings.HasPrefix(current, "/")
	if current != "" && !strings.Contains(current, "://") {
		// Keep using the folder of the current image if it is in the images folder.
		cand := filepath.Clean(filepath.Join(s.root, filepath.FromSlash(path.Dir(strings.TrimPrefix(current, "/")))))
		if content.Within(dir, cand) {
			dir = cand
		}
	}
	return dir, func(name string) string {
		v := filepath.ToSlash(relTo(s.root, filepath.Join(dir, name)))
		if slash {
			v = "/" + v
		}
		return v
	}
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	file := q.Get("file")
	full, err := s.store.Resolve(file)
	if err != nil {
		fail(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUpload+1<<20)
	f, hdr, err := r.FormFile("file")
	if err != nil {
		fail(w, err)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, s.cfg.MaxUpload+1))
	if err != nil {
		fail(w, err)
		return
	}
	if int64(len(data)) > s.cfg.MaxUpload {
		writeError(w, http.StatusRequestEntityTooLarge, "the file is too large")
		return
	}
	out, ext, err := media.Process(data)
	if err != nil {
		fail(w, err)
		return
	}
	dir, valueFor := s.uploadDir(file, full, s.currentValue(full, q.Get("path")))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail(w, err)
		return
	}
	name := media.FreeName(dir, hdr.Filename, ext)
	if err := content.WriteAtomic(filepath.Join(dir, name), out); err != nil {
		fail(w, err)
		return
	}
	value := valueFor(name)
	writeJSON(w, http.StatusOK, map[string]string{"value": value, "url": s.mediaURL(file, value), "name": name})
}

func (s *Server) getStatus(w http.ResponseWriter, r *http.Request) {
	files, err := s.repo.Pending()
	if errors.Is(err, gitops.ErrNotRepo) {
		writeJSON(w, http.StatusOK, map[string]any{"pending": []string{}, "git": false})
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pending": files, "git": true})
}

func (s *Server) save(w http.ResponseWriter, r *http.Request) {
	res, err := s.repo.Commit(s.cfg.GitPush)
	if err != nil {
		if res != nil { // committed, push failed
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error(), "commit": res.Commit, "files": res.Files})
			return
		}
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
