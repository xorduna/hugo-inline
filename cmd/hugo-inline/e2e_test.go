//go:build e2e

// End-to-end smoke test: runs the real hugo binary against a copy of
// example/. Run with: go test -tags e2e ./cmd/hugo-inline/
package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestEndToEnd(t *testing.T) {
	for _, bin := range []string{"hugo", "git"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not on PATH", bin)
		}
	}
	tmp := t.TempDir()
	run := func(dir string, name string, args ...string) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
	}
	// Copy the example into a git repo.
	run(".", "cp", "-R", "../../example", filepath.Join(tmp, "example"))
	run(tmp, "git", "init", "-q")
	run(tmp, "git", "config", "user.email", "e2e@example.com")
	run(tmp, "git", "config", "user.name", "e2e")
	run(tmp, "git", "add", ".")
	run(tmp, "git", "commit", "-qm", "init")

	bin := filepath.Join(tmp, "hugo-inline")
	run(".", "go", "build", "-o", bin, ".")
	cmd := exec.Command(bin, "serve", "--site", filepath.Join(tmp, "example"), "--addr", "127.0.0.1:18731", "--hugo-port", "18732")
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	ready := make(chan bool)
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			if strings.Contains(sc.Text(), "hugo-inline is ready") {
				ready <- true
			}
		}
	}()
	select {
	case <-ready:
	case <-time.After(60 * time.Second):
		t.Fatal("server did not start")
	}
	base := "http://127.0.0.1:18731"
	get := func(path string) (string, http.Header) {
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b), resp.Header
	}

	html, _ := get("/tours/seniors/old-town-and-harbour/")
	for _, want := range []string{`data-cms="price_per_person"`, `/__cms/static/editor.js`, `livereload.js`} {
		if !strings.Contains(html, want) {
			t.Errorf("page misses %q", want)
		}
	}
	if js, _ := get("/__cms/static/editor.js"); len(js) < 1000 {
		t.Error("editor.js not served")
	}

	// The page URL maps to its content file (hugo list all).
	if files, _ := get("/__cms/api/v1/files?url=/tours/seniors/old-town-and-harbour/"); !strings.Contains(files, `"tours/seniors/old-town-and-harbour.md"`) {
		t.Errorf("files: %s", files)
	}

	_, hdr := get("/__cms/api/v1/page?file=tours/seniors/old-town-and-harbour.md")
	req, _ := http.NewRequest("PUT", base+"/__cms/api/v1/page",
		strings.NewReader(`{"file":"tours/seniors/old-town-and-harbour.md","set":{"price_per_person":70}}`))
	req.Header.Set("If-Match", hdr.Get("ETag"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("PUT: %v %v", err, resp.Status)
	}

	// Hugo re-renders the page with the new value.
	deadline := time.Now().Add(15 * time.Second)
	for {
		html, _ = get("/tours/seniors/old-town-and-harbour/")
		if strings.Contains(html, `data-price-per-person="70"`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("page was not re-rendered")
		}
		time.Sleep(200 * time.Millisecond)
	}

	resp, err = http.Post(base+"/__cms/api/v1/save", "application/json", nil)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("save: %v %v", err, resp.Status)
	}
	var res struct{ Files []string }
	json.NewDecoder(resp.Body).Decode(&res)
	if len(res.Files) != 1 || res.Files[0] != "content/tours/seniors/old-town-and-harbour.md" {
		t.Errorf("saved files %v", res.Files)
	}
	out, _ := exec.Command("git", "-C", tmp, "log", "-1", "--format=%s").Output()
	if !strings.HasPrefix(string(out), "hugo-inline: update content/tours/seniors/old-town-and-harbour.md") {
		t.Errorf("commit %q", out)
	}

	cmd.Process.Signal(syscall.SIGINT)
	done := make(chan error)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("exit: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("did not stop on SIGINT")
	}
	if _, err := os.Stat(filepath.Join(tmp, "example", "public")); err == nil {
		t.Error("hugo wrote public/")
	}
}
