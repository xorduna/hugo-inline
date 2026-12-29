package api

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// site creates a small Hugo-like site in a temp dir.
func site(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, s string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	write("content/tours/a.md", "---\ntitle: A\nprice: 10\nimage: images/tours/a.jpg\n---\nBody\n")
	write("content/services/s/index.md", "---\ntitle: S\nimage: photo.jpg\n---\n")
	write("content/services/s/photo.jpg", "jpg")
	write("content/legacy.md", "+++\ntitle = 'x'\n+++\n")
	write("static/images/tours/a.jpg", "jpg")
	write("secret.md", "---\nsecret: yes\n---\n")
	srv := httptest.NewServer(New(Config{Site: dir, Lang: "en"}).Handler())
	t.Cleanup(srv.Close)
	return srv, dir
}

func do(t *testing.T, method, u string, body io.Reader, hdr map[string]string) (int, map[string]any, http.Header) {
	t.Helper()
	req, _ := http.NewRequest(method, u, body)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out, resp.Header
}

func TestGetAndPutPage(t *testing.T) {
	srv, dir := site(t)
	code, page, hdr := do(t, "GET", srv.URL+Prefix+"/page?file=tours/a.md&hint=title&hint=:body:markdown", nil, nil)
	if code != 200 {
		t.Fatalf("status %d %v", code, page)
	}
	etag := hdr.Get("ETag")
	if etag == "" || page["etag"] != etag {
		t.Fatalf("etag %q vs %v", etag, page["etag"])
	}
	if prev := page["previews"].(map[string]any)["image"]; !strings.Contains(prev.(string), "/media?") {
		t.Errorf("preview %v", prev)
	}

	body := `{"file":"tours/a.md","set":{"price":12,":body":"New\n"}}`
	code, _, _ = do(t, "PUT", srv.URL+Prefix+"/page", strings.NewReader(body), nil)
	if code != http.StatusPreconditionRequired {
		t.Errorf("without If-Match: %d", code)
	}
	code, _, _ = do(t, "PUT", srv.URL+Prefix+"/page", strings.NewReader(body), map[string]string{"If-Match": `"old"`})
	if code != http.StatusConflict {
		t.Errorf("stale etag: %d", code)
	}
	code, out, _ := do(t, "PUT", srv.URL+Prefix+"/page", strings.NewReader(body), map[string]string{"If-Match": etag})
	if code != 200 {
		t.Fatalf("put: %d %v", code, out)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "content/tours/a.md"))
	if string(got) != "---\ntitle: A\nprice: 12\nimage: images/tours/a.jpg\n---\nNew\n" {
		t.Errorf("file %q", got)
	}
	code, out, _ = do(t, "PUT", srv.URL+Prefix+"/page", strings.NewReader(`{"file":"tours/a.md","set":{"price":{"x":1}}}`), map[string]string{"If-Match": out["etag"].(string)})
	if code != http.StatusUnprocessableEntity {
		t.Errorf("invalid value: %d %v", code, out)
	}
}

func TestTOMLIsUnprocessable(t *testing.T) {
	srv, _ := site(t)
	code, out, _ := do(t, "GET", srv.URL+Prefix+"/page?file=legacy.md", nil, nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(out["error"].(string), "TOML") {
		t.Fatalf("%d %v", code, out)
	}
}

// Every endpoint that takes a file must reject paths outside content/.
func TestPathTraversal(t *testing.T) {
	srv, _ := site(t)
	bad := []string{"../secret.md", "/etc/passwd", "tours/../../secret.md", "tours/a.txt", "..", ""}
	for _, f := range bad {
		e := url.QueryEscape(f)
		for _, c := range []struct{ method, path string }{
			{"GET", "/page?file=" + e},
			{"GET", "/images?file=" + e},
			{"POST", "/upload?file=" + e},
		} {
			code, _, _ := do(t, c.method, srv.URL+Prefix+c.path, nil, nil)
			if code != 400 && code != 404 {
				t.Errorf("%s %s: status %d", c.method, c.path, code)
			}
		}
		body := `{"file":` + strconvQuote(f) + `,"set":{"secret":"no"}}`
		code, _, _ := do(t, "PUT", srv.URL+Prefix+"/page", strings.NewReader(body), map[string]string{"If-Match": `"x"`})
		if code != 400 && code != 404 {
			t.Errorf("PUT %q: status %d", f, code)
		}
	}
	// Media values cannot escape the site either.
	for _, v := range []string{"../../secret.md", "../../../../etc/hosts.jpg", "/../../x.jpg"} {
		resp, _ := http.Get(srv.URL + Prefix + "/media?file=tours/a.md&value=" + url.QueryEscape(v))
		if resp.StatusCode != 404 {
			t.Errorf("media %q: %d", v, resp.StatusCode)
		}
	}
}

func strconvQuote(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestImagesAndMedia(t *testing.T) {
	srv, _ := site(t)
	code, out, _ := do(t, "GET", srv.URL+Prefix+"/images?file=services/s/index.md&path=image", nil, nil)
	if code != 200 || out["bundle"] != true || out["uploadDir"] != "content/services/s" {
		t.Fatalf("%d %v", code, out)
	}
	imgs := out["images"].([]any)
	if first := imgs[0].(map[string]any); first["value"] != "photo.jpg" {
		t.Errorf("bundle image first, got %v", first)
	}
	resp, _ := http.Get(srv.URL + Prefix + "/media?file=services/s/index.md&value=photo.jpg")
	if resp.StatusCode != 200 {
		t.Errorf("bundle media %d", resp.StatusCode)
	}
	resp, _ = http.Get(srv.URL + Prefix + "/media?file=tours/a.md&value=images/tours/a.jpg")
	if resp.StatusCode != 200 {
		t.Errorf("static media %d", resp.StatusCode)
	}
}

func upload(t *testing.T, u, name string, data []byte) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("file", name)
	fw.Write(data)
	w.Close()
	code, out, _ := do(t, "POST", u, &buf, map[string]string{"Content-Type": w.FormDataContentType()})
	return code, out
}

func TestUploadDestinations(t *testing.T) {
	srv, dir := site(t)
	var png1 bytes.Buffer
	png.Encode(&png1, image.NewRGBA(image.Rect(0, 0, 4, 4)))

	// Not a bundle: next to the current image, value in the same style.
	code, out := upload(t, srv.URL+Prefix+"/upload?file=tours/a.md&path=image", "My Photo.png", png1.Bytes())
	if code != 200 || out["value"] != "images/tours/my-photo.png" {
		t.Fatalf("%d %v", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "static/images/tours/my-photo.png")); err != nil {
		t.Error(err)
	}
	// Same name again gets a suffix.
	_, out = upload(t, srv.URL+Prefix+"/upload?file=tours/a.md&path=image", "My Photo.png", png1.Bytes())
	if out["value"] != "images/tours/my-photo-2.png" {
		t.Errorf("collision: %v", out)
	}
	// Image list: next to its last item.
	os.WriteFile(filepath.Join(dir, "content/tours/g.md"), []byte("---\ngallery:\n  - images/galleries/a/one.jpg\n  - images/galleries/a/two.jpg\n---\n"), 0o644)
	_, out = upload(t, srv.URL+Prefix+"/upload?file=tours/g.md&path=gallery", "new.png", png1.Bytes())
	if out["value"] != "images/galleries/a/new.png" {
		t.Errorf("gallery: %v", out)
	}
	// List of objects: next to the last item's image.
	os.WriteFile(filepath.Join(dir, "content/tours/o.md"), []byte("---\nteam:\n  - name: A\n    photo: images/team/a.jpg\n  - name: B\n---\n"), 0o644)
	_, out = upload(t, srv.URL+Prefix+"/upload?file=tours/o.md&path=team", "b.png", png1.Bytes())
	if out["value"] != "images/team/b.png" {
		t.Errorf("objects: %v", out)
	}
	// Bundle: bare file name next to index.md.
	_, out = upload(t, srv.URL+Prefix+"/upload?file=services/s/index.md&path=image", "x.png", png1.Bytes())
	if out["value"] != "x.png" {
		t.Errorf("bundle: %v", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "content/services/s/x.png")); err != nil {
		t.Error(err)
	}
	// Not an image.
	code, _ = upload(t, srv.URL+Prefix+"/upload?file=tours/a.md", "x.jpg", []byte("hello"))
	if code != http.StatusUnprocessableEntity {
		t.Errorf("text upload: %d", code)
	}
}

func TestStatusWithoutGit(t *testing.T) {
	srv, _ := site(t)
	code, out, _ := do(t, "GET", srv.URL+Prefix+"/status", nil, nil)
	if code != 200 || out["git"] != false {
		t.Fatalf("%d %v", code, out)
	}
	code, _, _ = do(t, "POST", srv.URL+Prefix+"/save", nil, nil)
	if code != http.StatusConflict {
		t.Errorf("save without git: %d", code)
	}
}

func TestConfig(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "content"), 0o755)
	srv := httptest.NewServer(New(Config{Site: dir, Lang: "ca", Panel: "push"}).Handler())
	defer srv.Close()
	code, out, _ := do(t, "GET", srv.URL+Prefix+"/config", nil, nil)
	if code != 200 || out["lang"] != "ca" || out["panel"] != "push" {
		t.Fatalf("%d %v", code, out)
	}
}

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "content"), 0o755)
	calls := 0
	pages := map[string]string{"/": "_index.md", "/tours/a/": "tours/a.md"}
	srv := httptest.NewServer(New(Config{Site: dir, Pages: func() (map[string]string, error) {
		calls++
		return maps.Clone(pages), nil
	}}).Handler())
	defer srv.Close()
	code, out, _ := do(t, "GET", srv.URL+Prefix+"/files?url=/&url=/tours/a/", nil, nil)
	files := out["files"].(map[string]any)
	if code != 200 || files["/"] != "_index.md" || files["/tours/a/"] != "tours/a.md" {
		t.Fatalf("%d %v", code, out)
	}
	do(t, "GET", srv.URL+Prefix+"/files?url=/", nil, nil)
	if calls != 1 {
		t.Errorf("cached list reloaded: %d calls", calls)
	}
	// A new page: the list is reloaded once.
	pages["/new/"] = "new.md"
	_, out, _ = do(t, "GET", srv.URL+Prefix+"/files?url=/new/", nil, nil)
	if out["files"].(map[string]any)["/new/"] != "new.md" || calls != 2 {
		t.Errorf("%v, %d calls", out, calls)
	}
}

// A site that keeps its images as Hugo resources in assets/images.
func TestAssetsImages(t *testing.T) {
	dir := t.TempDir()
	for rel, s := range map[string]string{
		"content/park.md":                          "---\ngallery:\n  - images/galleries/park/one.jpg\n  - images/galleries/park/two two.jpg\n---\n",
		"assets/images/galleries/park/one.jpg":     "jpg",
		"assets/images/galleries/park/two two.jpg": "jpg",
	} {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	srv := httptest.NewServer(New(Config{Site: dir, ImagesDir: filepath.Join("static", "images")}).Handler())
	defer srv.Close()

	resp, _ := http.Get(srv.URL + Prefix + "/media?file=park.md&value=" + url.QueryEscape("images/galleries/park/two two.jpg"))
	if resp.StatusCode != 200 {
		t.Errorf("assets media %d", resp.StatusCode)
	}
	_, out, _ := do(t, "GET", srv.URL+Prefix+"/images?file=park.md&path=gallery", nil, nil)
	if out["uploadDir"] != "assets/images/galleries/park" {
		t.Errorf("uploadDir %v", out["uploadDir"])
	}
	if first := out["images"].([]any)[0].(map[string]any); first["value"] != "images/galleries/park/one.jpg" {
		t.Errorf("value relative to assets/, got %v", first["value"])
	}
	var png1 bytes.Buffer
	png.Encode(&png1, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	_, up := upload(t, srv.URL+Prefix+"/upload?file=park.md&path=gallery", "new.png", png1.Bytes())
	if up["value"] != "images/galleries/park/new.png" {
		t.Errorf("upload %v", up)
	}
	if _, err := os.Stat(filepath.Join(dir, "assets/images/galleries/park/new.png")); err != nil {
		t.Error(err)
	}
}
