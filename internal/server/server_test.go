package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFlags(t *testing.T) {
	o := Defaults()
	if err := Flags(&o).Parse([]string{"--site", "x", "--panel", "push"}); err != nil {
		t.Fatal(err)
	}
	if o.Site != "x" || o.Panel != "push" || o.Addr != "127.0.0.1:8989" || o.HugoPort != 1314 {
		t.Fatalf("got %+v", o)
	}
}

func TestLogWrites(t *testing.T) {
	var buf bytes.Buffer
	h := logWrites(&buf, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/__cms/api/v1/status", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("PUT", "/__cms/api/v1/file?path=a.md", nil))
	if got := buf.String(); got != "PUT /file?path=a.md\n" {
		t.Fatalf("got %q", got)
	}
}

func TestFindHugo(t *testing.T) {
	if got := findHugo("/custom/hugo"); got != "/custom/hugo" {
		t.Fatalf("got %q", got)
	}
}
