package proxy

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func setup(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	upstream := httptest.NewServer(h)
	t.Cleanup(upstream.Close)
	u, _ := url.Parse(upstream.URL)
	front := httptest.NewServer(New(u, "<s>"))
	t.Cleanup(front.Close)
	return front
}

func get(t *testing.T, url string, hdr map[string]string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	tr := &http.Transport{DisableCompression: true}
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, string(b)
}

func TestInjectHTML(t *testing.T) {
	var gotAE string
	front := setup(t, func(w http.ResponseWriter, r *http.Request) {
		gotAE = r.Header.Get("Accept-Encoding")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, "<html><body><p>a</p></BODY></html>")
	})
	resp, body := get(t, front.URL, map[string]string{"Accept-Encoding": "gzip"})
	if body != "<html><body><p>a</p><s></BODY></html>" {
		t.Fatalf("body %q", body)
	}
	if resp.ContentLength != int64(len(body)) {
		t.Errorf("content length %d, body %d", resp.ContentLength, len(body))
	}
	if gotAE != "" {
		t.Errorf("Accept-Encoding forwarded: %q", gotAE)
	}
}

func TestInjectAppendsWithoutBody(t *testing.T) {
	if got := string(Inject([]byte("<p>x"), "<s>")); got != "<p>x<s>" {
		t.Fatal(got)
	}
	if got := string(Inject([]byte("<body></body><!-- </body> -->"), "<s>")); got != "<body></body><!-- <s></body> -->" {
		t.Fatal(got) // last occurrence wins, as specified
	}
}

func TestNonHTMLUntouched(t *testing.T) {
	front := setup(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		io.WriteString(w, "body{}</body>")
	})
	if _, body := get(t, front.URL, nil); body != "body{}</body>" {
		t.Fatalf("body %q", body)
	}
}

func Test304Untouched(t *testing.T) {
	front := setup(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusNotModified)
	})
	resp, body := get(t, front.URL, nil)
	if resp.StatusCode != 304 || body != "" {
		t.Fatalf("status %d body %q", resp.StatusCode, body)
	}
}

func TestWebsocketUpgradePassesThrough(t *testing.T) {
	front := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" {
			http.Error(w, "no upgrade", 400)
			return
		}
		conn, rw, _ := w.(http.Hijacker).Hijack()
		defer conn.Close()
		rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\nhello")
		rw.Flush()
	})
	conn, err := net.Dial("tcp", strings.TrimPrefix(front.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	io.WriteString(conn, "GET /livereload HTTP/1.1\r\nHost: x\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 101 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	buf := make([]byte, 5)
	io.ReadFull(br, buf)
	if string(buf) != "hello" {
		t.Fatalf("got %q", buf)
	}
}
