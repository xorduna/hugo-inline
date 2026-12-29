package content

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

func num(s string) json.Number { return json.Number(s) }

// edit parses a fixture, applies changes and returns the new file.
func edit(t *testing.T, fixture string, set map[string]any) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range sortedKeys(set) {
		if err := doc.Set(k, set[k]); err != nil {
			t.Fatalf("set %s: %v", k, err)
		}
	}
	out, err := doc.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name+".md")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test -update)", err)
	}
	if got != string(want) {
		t.Errorf("output differs from %s:\n%s", path, got)
	}
}

// changedLines returns the line numbers that differ (same line count only).
func changedLines(t *testing.T, a, b string) []int {
	t.Helper()
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	if len(la) != len(lb) {
		t.Fatalf("line count changed: %d -> %d", len(la), len(lb))
	}
	var out []int
	for i := range la {
		if la[i] != lb[i] {
			out = append(out, i+1)
		}
	}
	return out
}

func TestGolden(t *testing.T) {
	cases := []struct {
		name    string
		fixture string
		set     map[string]any
	}{
		{"tour-string", "tour.md", map[string]any{"title": "Old Town & Harbour Walk"}},
		{"tour-number", "tour.md", map[string]any{"price_per_person": num("70")}},
		{"tour-list-reorder", "tour.md", map[string]any{"details": []any{
			"Walk along the harbour front, where old warehouses and new architecture sit side by side.",
			"Discover two of the city’s most iconic neighbourhoods—the Old Town and the Harbour—through a carefully paced, immersive experience designed for comfort and enjoyment.",
			"Step inside the cathedral and discover a space shaped by centuries of craftsmanship, where stained glass fills the interior with shifting light and color throughout the day.",
		}}},
		{"tour-list-add-remove", "tour.md", map[string]any{
			"included":     []any{"Entrance tickets to the cathedral and the maritime museum", "A coffee stop"},
			"not_included": []any{},
		}},
		{"tour-flow-list", "tour.md", map[string]any{"audiences": []any{"seniors", "families"}}},
		{"tour-body", "tour.md", map[string]any{BodyPath: "A new body.\n"}},
		{"objects-edit", "objects.md", map[string]any{"points": []any{map[string]any{"title": "Your pace.", "text": "Stop when the kids are curious. Move on when they're done."}, map[string]any{"title": "Stories kids love.", "text": "Legends, mysteries and characters."}, map[string]any{"title": "Always private.", "text": "Just your family."}}}},
		{"objects-reorder", "objects.md", map[string]any{"points": []any{map[string]any{"title": "Always private.", "text": "Just your family."}, map[string]any{"title": "Your pace.", "text": "Stop when the kids are curious. Move on when they're done."}, map[string]any{"title": "Stories kids love.", "text": "Legends and characters, not dates."}}}},
		{"objects-add-remove", "objects.md", map[string]any{"points": []any{map[string]any{"title": "Your pace.", "text": "Stop when the kids are curious. Move on when they're done."}, map[string]any{"title": "Always private.", "text": "Just your family."}, map[string]any{"title": "New one.", "text": "Added at the end."}}}},
		{"objects-new-key", "objects.md", map[string]any{"points": []any{map[string]any{"title": "Your pace.", "text": "Stop.", "image": "images/a.jpg"}}}},
		{"objects-flow", "objects.md", map[string]any{"faq": []any{map[string]any{"q": "How long?", "a": "Four hours."}}}},
		{"nested-scalar", "nested.md", map[string]any{"hero.alt": "It's sunny", "subtitle": "123", "count": num("4"), "ratio": num("2")}},
		{"nested-bool-date", "nested.md", map[string]any{"featured": false, "date": "2025-01-31"}},
		{"nested-new-path", "nested.md", map[string]any{"hero.caption": "New", "seo.title": "SEO"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			golden(t, c.name, edit(t, c.fixture, c.set))
		})
	}
}

// One-line scalar edits must touch only their own line.
func TestPatchTouchesOnlyEditedLine(t *testing.T) {
	orig, _ := os.ReadFile("testdata/tour.md")
	got := edit(t, "tour.md", map[string]any{"price_per_person": num("70")})
	lines := changedLines(t, string(orig), got)
	if len(lines) != 1 || lines[0] != 13 {
		t.Fatalf("changed lines %v, want [13]", lines)
	}
	if !strings.Contains(got, "\nprice_per_person: 70\n") {
		t.Fatal("new value missing")
	}

	orig, _ = os.ReadFile("testdata/nested.md")
	got = edit(t, "nested.md", map[string]any{"subtitle": "123", "hero.alt": "It's sunny"})
	if lines := changedLines(t, string(orig), got); len(lines) != 2 {
		t.Fatalf("changed lines %v", lines)
	}
	for _, want := range []string{`subtitle: "123"  # shown under the title`, `alt: 'It''s sunny'`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestNoChangeKeepsBytes(t *testing.T) {
	orig, _ := os.ReadFile("testdata/tour.md")
	got := edit(t, "tour.md", map[string]any{"title": "Old Town and Harbour Walk", "price": num("265")})
	if got != string(orig) {
		t.Fatal("file changed although values did not")
	}
}

func TestBodyKeptByteForByte(t *testing.T) {
	orig, _ := os.ReadFile("testdata/tour.md")
	got := edit(t, "tour.md", map[string]any{"details": []any{"Only one"}})
	i := strings.Index(string(orig), "\n---\n")
	j := strings.Index(got, "\n---\n")
	if string(orig[i:]) != got[j:] {
		t.Fatal("body changed")
	}
}

func TestUnsupported(t *testing.T) {
	for _, in := range []string{"+++\ntitle = 'x'\n+++\n", "{\"title\": \"x\"}\n"} {
		if _, err := Parse([]byte(in)); err == nil || !strings.Contains(err.Error(), "not supported") {
			t.Errorf("%q: got %v", in, err)
		}
	}
}

func TestNoFrontmatter(t *testing.T) {
	doc, err := Parse([]byte("Just a body.\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Set("title", "Hi"); err != nil {
		t.Fatal(err)
	}
	out, _ := doc.Bytes()
	if string(out) != "---\ntitle: Hi\n---\n\nJust a body.\n" {
		t.Fatalf("got %q", out)
	}
}
