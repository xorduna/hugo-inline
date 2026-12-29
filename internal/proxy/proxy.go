// Package proxy forwards requests to Hugo and injects the editor script
// into HTML pages.
package proxy

import (
	"bytes"
	"io"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
)

// ScriptTag is the tag injected before </body>.
const ScriptTag = `<script type="module" src="/__cms/static/editor.js"></script>`

// New returns a reverse proxy to target that injects tag into HTML pages.
// Websocket upgrades (Hugo's livereload) pass through unchanged.
func New(target *url.URL, tag string) *httputil.ReverseProxy {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DisableCompression = true // otherwise Go asks for gzip itself
	return &httputil.ReverseProxy{
		Transport: tr,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.Out.Host = r.In.Host
			// We need the HTML uncompressed to inject the script.
			r.Out.Header.Del("Accept-Encoding")
		},
		ModifyResponse: func(resp *http.Response) error {
			if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Encoding") != "" {
				return nil
			}
			mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
			if mt != "text/html" {
				return nil
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				return err
			}
			body = Inject(body, tag)
			resp.Body = io.NopCloser(bytes.NewReader(body))
			resp.ContentLength = int64(len(body))
			resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
			resp.Header.Del("Etag") // the body is no longer Hugo's
			return nil
		},
	}
}

// Inject inserts tag before the last </body>, or appends it if missing.
func Inject(html []byte, tag string) []byte {
	i := bytes.LastIndex(bytes.ToLower(html), []byte("</body>"))
	if i < 0 {
		return append(html, tag...)
	}
	out := make([]byte, 0, len(html)+len(tag))
	out = append(out, html[:i]...)
	out = append(out, tag...)
	return append(out, html[i:]...)
}
