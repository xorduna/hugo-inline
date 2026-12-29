package gitops

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestPendingAndCommitInsideLargerRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	site := filepath.Join(root, "sites", "web")
	write := func(rel, s string) {
		p := filepath.Join(site, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	write("content/a.md", "a")
	write("layouts/x.html", "x")
	run(t, root, "init", "-q")
	run(t, root, "config", "user.email", "test@example.com")
	run(t, root, "config", "user.name", "Test")
	run(t, root, "add", ".")
	run(t, root, "commit", "-qm", "init")

	r := &Repo{Site: site, Paths: []string{"content", "static/images", "static/missing"}}
	write("content/a.md", "changed")
	write("content/b/index.md", "new")
	write("static/images/p.jpg", "img")
	write("layouts/x.html", "not watched")
	os.WriteFile(filepath.Join(root, "other.txt"), []byte("staged"), 0o644)
	run(t, root, "add", "other.txt")

	got, err := r.Pending()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"content/a.md", "content/b/index.md", "static/images/p.jpg"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pending %v want %v", got, want)
	}
	res, err := r.Commit(false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Commit == "" || res.Pushed {
		t.Errorf("result %+v", res)
	}
	log := run(t, root, "log", "-1", "--name-only", "--format=%s")
	if !strings.HasPrefix(log, "hugo-inline: update content/a.md, content/b/index.md, static/images/p.jpg") {
		t.Errorf("log %q", log)
	}
	if strings.Contains(log, "other.txt") || strings.Contains(log, "layouts") {
		t.Errorf("unrelated files committed: %q", log)
	}
	if p, _ := r.Pending(); len(p) != 0 {
		t.Errorf("still pending %v", p)
	}
	if _, err := r.Commit(false); err != ErrNothing {
		t.Errorf("want ErrNothing, got %v", err)
	}
}

func TestNotRepo(t *testing.T) {
	r := &Repo{Site: t.TempDir(), Paths: []string{"content"}}
	if _, err := r.Pending(); err != ErrNotRepo {
		t.Fatalf("got %v", err)
	}
}

func TestMessage(t *testing.T) {
	if got := Message([]string{"a", "b", "c", "d", "e"}); got != "hugo-inline: update a, b, c and 2 more" {
		t.Fatal(got)
	}
}
