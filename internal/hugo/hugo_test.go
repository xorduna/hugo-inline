package hugo

import "testing"

func TestParsePages(t *testing.T) {
	csv := "path,slug,title,date,expiryDate,publishDate,draft,permalink,kind,section\n" +
		"content/_index.md,,Home,,,,false,https://example.org/,home,\n" +
		"content/tours/a.md,,A,,,,false,https://example.org/tours/a/,page,tours\n" +
		"content/services/s/index.md,,S,,,,false,http://127.0.0.1:8989/services/s/,page,services\n"
	got, err := parsePages([]byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"/": "_index.md", "/tours/a/": "tours/a.md", "/services/s/": "services/s/index.md"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q want %q", k, got[k], v)
		}
	}
}

func TestArgs(t *testing.T) {
	args, err := Args(Config{Site: "s", Port: 1314, PublicURL: "http://127.0.0.1:8989"})
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range args {
		if a == "--liveReloadPort" && args[i+1] != "8989" {
			t.Errorf("livereload port %s", args[i+1])
		}
	}
}
