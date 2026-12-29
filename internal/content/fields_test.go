package content

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestInferType(t *testing.T) {
	cases := []struct {
		yaml, key, typ, item string
	}{
		{`265`, "price", TypeNumber, ""},
		{`1.5`, "ratio", TypeNumber, ""},
		{`true`, "featured", TypeBool, ""},
		{`2024-03-01`, "date", TypeDate, ""},
		{`2024-03-01T10:00:00+01:00`, "date", TypeDate, ""},
		{`"2024-03-01"`, "date", TypeText, ""}, // a quoted date is a string
		{`"Hello"`, "title", TypeText, ""},
		{`"123"`, "code", TypeText, ""},
		{`images/a.jpg`, "picture", TypeImage, ""},
		{`hero.PNG`, "x", TypeImage, ""},
		{`foo`, "image", TypeImage, ""},
		{`foo`, "cover_img", TypeImage, ""},
		{`foo`, "thumbnails", TypeImage, ""},
		{`foo`, "imagery", TypeText, ""},
		{`"a very long text that goes on and on and on and on and on and on and on and on and on and on and on and on and on"`, "summary", TypeTextarea, ""},
		{"|\n  line one\n  line two", "about", TypeTextarea, ""},
		{`[a, b]`, "tags", TypeList, TypeText},
		{`[1, 2]`, "sizes", TypeList, TypeNumber},
		{`[a.jpg, b.jpg]`, "gallery", TypeList, TypeImage},
		{`[]`, "tags", TypeList, TypeText},
		{`[{name: a}]`, "team", TypeList, TypeObject},
		{`[{name: a, tags: [x]}]`, "team", TypeReadonly, ""}, // nested values
		{`[{name: a}, b]`, "team", TypeReadonly, ""},         // mixed items
		{`~`, "subtitle", TypeText, ""},
	}
	for _, c := range cases {
		var doc yaml.Node
		if err := yaml.Unmarshal([]byte(c.yaml), &doc); err != nil {
			t.Fatalf("%s: %v", c.yaml, err)
		}
		typ, item := InferType(c.key, doc.Content[0])
		if typ != c.typ || item != c.item {
			t.Errorf("%s=%s: got %s/%s, want %s/%s", c.key, c.yaml, typ, item, c.typ, c.item)
		}
	}
}

func TestObjectKeys(t *testing.T) {
	var doc yaml.Node
	yaml.Unmarshal([]byte("- {title: A, text: '', photo: ''}\n- {title: B, text: 'a very long text that goes on and on and on and on and on and on and on and on and on and on and on and on', photo: b.jpg, price: 3}\n"), &doc)
	keys, ok := objectKeys(doc.Content[0])
	want := []ItemKey{{"title", TypeText}, {"text", TypeTextarea}, {"photo", TypeImage}, {"price", TypeNumber}}
	if !ok || fmt.Sprint(keys) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", keys, want)
	}
}

func TestFields(t *testing.T) {
	data, _ := os.ReadFile("testdata/nested.md")
	doc, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	fields := doc.Fields([]Hint{{Path: "title"}, {Path: "hero.image"}, {Path: "subtitle", Type: "markdown"}, {Path: "missing", Type: "image"}, {Path: "count", Type: "text"}})
	byPath := map[string]Field{}
	for _, f := range fields {
		byPath[f.Path] = f
	}
	want := map[string][2]string{ // path: type, group
		"title":      {TypeText, GroupPage},
		"subtitle":   {TypeMarkdown, GroupPage},
		"hero.image": {TypeImage, GroupPage},
		"hero.alt":   {TypeText, GroupPage},
		"count":      {TypeNumber, GroupPage}, // a hint never turns a number into text
		"featured":   {TypeBool, GroupOther},
		"date":       {TypeDate, GroupAdvanced},
		"tags":       {TypeList, GroupOther},
		"team":       {TypeList, GroupOther},
		"missing":    {TypeImage, GroupPage},
	}
	for p, w := range want {
		f, ok := byPath[p]
		if !ok {
			t.Errorf("missing field %s", p)
			continue
		}
		if f.Type != w[0] || f.Group != w[1] {
			t.Errorf("%s: got %s/%s, want %s/%s", p, f.Type, f.Group, w[0], w[1])
		}
	}
	if v := byPath["count"].Value; v != int64(3) {
		t.Errorf("count value %#v", v)
	}
	if team := byPath["team"]; team.ItemType != TypeObject || len(team.Keys) == 0 {
		t.Errorf("team: %+v", team)
	}
	if fields[0].Path != "title" {
		t.Errorf("fields must keep file order, first is %s", fields[0].Path)
	}
}

func TestResolve(t *testing.T) {
	root := t.TempDir()
	content := filepath.Join(root, "content")
	os.MkdirAll(filepath.Join(content, "tours"), 0o755)
	os.WriteFile(filepath.Join(content, "tours", "a.md"), []byte("---\ntitle: a\n---\n"), 0o644)
	os.WriteFile(filepath.Join(content, "tours", "a.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(root, "secret.md"), []byte("x"), 0o644)
	os.Symlink(filepath.Join(root, "secret.md"), filepath.Join(content, "link.md"))
	s := &Store{Dir: content}

	if _, err := s.Resolve("tours/a.md"); err != nil {
		t.Fatalf("valid path rejected: %v", err)
	}
	if _, err := s.Resolve("tours/../tours/a.md"); err != nil {
		t.Fatalf("clean path rejected: %v", err)
	}
	for _, bad := range []string{"", "/etc/passwd.md", "../secret.md", "tours/../../secret.md", "tours/a.txt", "link.md", "tours", "tours\\a.md", "missing.md", ".."} {
		if _, err := s.Resolve(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestUpdateConflictAndAtomicWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.md")
	os.WriteFile(path, []byte("---\ntitle: a\nprice: 1\n---\nbody\n"), 0o600)
	s := &Store{Dir: dir}
	p, err := s.Read("a.md", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update("a.md", `"stale"`, map[string]any{"title": "b"}, nil); err != ErrConflict {
		t.Fatalf("want conflict, got %v", err)
	}
	p2, err := s.Update("a.md", p.ETag, map[string]any{"title": "b", "price": num("2")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "---\ntitle: b\nprice: 2\n---\nbody\n" {
		t.Fatalf("got %q", got)
	}
	if p2.ETag == p.ETag {
		t.Error("etag did not change")
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode changed to %v", fi.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("temp file left behind: %v", entries)
	}
}

func TestClearNumberWritesNull(t *testing.T) {
	doc, _ := Parse([]byte("---\nprice: 10\nempty:\n---\n"))
	doc.Set("price", nil)
	doc.Set("empty", "x")
	out, _ := doc.Bytes()
	if string(out) != "---\nprice: null\nempty: x\n---\n" {
		t.Fatalf("got %q", out)
	}
}

func TestFlowRootFallsBackToFullEncode(t *testing.T) {
	doc, err := Parse([]byte("---\n{title: a, n: 1}\n---\nx\n"))
	if err != nil {
		t.Fatal(err)
	}
	doc.Set("title", "b")
	out, _ := doc.Bytes()
	if string(out) != "---\n{title: b, n: 1}\n---\nx\n" {
		t.Fatalf("got %q", out)
	}
}
