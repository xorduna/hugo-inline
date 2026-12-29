// Package server runs hugo and the editor in front of it. The terminal command
// and the desktop app both use it.
package server

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"hugo-inline/internal/api"
	"hugo-inline/internal/hugo"
	"hugo-inline/internal/proxy"
	"hugo-inline/web"
)

// Options are the settings of a run; the command line flags map to them.
type Options struct {
	Site, Addr, HugoBin, PublicURL, Lang, ImagesDir, Panel string
	HugoPort, MaxUploadMB                                  int
	GitPush                                                bool
}

// Defaults returns the default options.
func Defaults() Options {
	return Options{Site: ".", Addr: "127.0.0.1:8989", HugoBin: "hugo", HugoPort: 1314, Lang: "en",
		Panel: "overlay", ImagesDir: "static/images", MaxUploadMB: 15}
}

// Flags binds the command line flags to o; o's values are the defaults.
func Flags(o *Options) *flag.FlagSet {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	fs.StringVar(&o.Site, "site", o.Site, "Hugo site directory")
	fs.StringVar(&o.Addr, "addr", o.Addr, "address to listen on (localhost only by default: there is no auth)")
	fs.StringVar(&o.HugoBin, "hugo", o.HugoBin, "hugo binary")
	fs.IntVar(&o.HugoPort, "hugo-port", o.HugoPort, "port for the internal hugo server")
	fs.StringVar(&o.PublicURL, "public-url", o.PublicURL, "URL users open (default http://<addr>)")
	fs.BoolVar(&o.GitPush, "git-push", o.GitPush, "push after each Save")
	fs.StringVar(&o.Lang, "lang", o.Lang, "UI language: en or ca")
	fs.StringVar(&o.Panel, "panel", o.Panel, "editor panel: overlay (over the page) or push (the page shrinks to make room)")
	fs.StringVar(&o.ImagesDir, "images-dir", o.ImagesDir, "folder for uploaded images of pages that are not bundles (relative to the site)")
	fs.IntVar(&o.MaxUploadMB, "max-upload-mb", o.MaxUploadMB, "maximum image upload size in MB")
	return fs
}

// findHugo returns bin, or a hugo from the usual install folders when bin is
// the default and not on PATH (apps opened from the Finder get a short PATH).
func findHugo(bin string) string {
	if bin != "hugo" {
		return bin
	}
	if _, err := exec.LookPath(bin); err == nil {
		return bin
	}
	for _, p := range []string{"/opt/homebrew/bin/hugo", "/usr/local/bin/hugo", "/usr/bin/hugo"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return bin
}

// Run serves the editor until ctx is done or hugo exits. Our messages go to
// logw and hugo's output to hugoOut; ready, if set, gets the URL to open.
func Run(ctx context.Context, o Options, logw, hugoOut io.Writer, ready func(url string)) error {
	if o.Lang != "en" && o.Lang != "ca" {
		return fmt.Errorf("unsupported language %q (en, ca)", o.Lang)
	}
	if o.Panel != "overlay" && o.Panel != "push" {
		return fmt.Errorf("unsupported panel %q (overlay, push)", o.Panel)
	}
	site, err := filepath.Abs(o.Site)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(site, "content")); err != nil {
		return fmt.Errorf("%s has no content/ folder: is it a Hugo site?", site)
	}
	host, port, err := net.SplitHostPort(o.Addr)
	if err != nil {
		return fmt.Errorf("invalid address: %w", err)
	}
	if o.PublicURL == "" {
		// Use the same host we listen on: "localhost" may resolve to ::1
		// where another program can be listening.
		if host == "" || host == "0.0.0.0" || host == "::" {
			host = "localhost"
		}
		o.PublicURL = "http://" + net.JoinHostPort(host, port)
	}
	o.HugoBin = findHugo(o.HugoBin)

	ln, err := net.Listen("tcp", o.Addr)
	if err != nil {
		return err
	}
	defer ln.Close()

	fmt.Fprintf(logw, "starting %s on 127.0.0.1:%d (site %s)\n", o.HugoBin, o.HugoPort, site)
	h, err := hugo.Start(hugo.Config{Bin: o.HugoBin, Site: site, Port: o.HugoPort, PublicURL: o.PublicURL, Output: hugoOut})
	if err != nil {
		return err
	}
	defer h.Stop()

	readyCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	err = h.WaitReady(readyCtx, o.HugoPort)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("hugo: %w", err)
	}

	target, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", o.HugoPort))
	apiServer := api.New(api.Config{
		Site:      site,
		ImagesDir: filepath.FromSlash(o.ImagesDir),
		MaxUpload: int64(o.MaxUploadMB) << 20,
		GitPush:   o.GitPush,
		Lang:      o.Lang,
		Panel:     o.Panel,
		Pages:     func() (map[string]string, error) { return hugo.Pages(o.HugoBin, site) },
	})
	mux := http.NewServeMux()
	mux.Handle(api.Prefix+"/", logWrites(logw, apiServer.Handler()))
	mux.Handle("/__cms/static/", noCache(http.StripPrefix("/__cms/static/", http.FileServerFS(web.Dist()))))
	mux.Handle("/", proxy.New(target, proxy.ScriptTag))

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	srvErr := make(chan error, 1)
	go func() { srvErr <- srv.Serve(ln) }()
	fmt.Fprintf(logw, "\nhugo-inline is ready: open %s/\n\n", o.PublicURL)
	if ready != nil {
		ready(o.PublicURL + "/")
	}

	select {
	case <-ctx.Done():
		fmt.Fprintln(logw, "shutting down")
	case <-h.Done():
		srv.Close()
		return fmt.Errorf("hugo exited: %v", h.Err())
	case err := <-srvErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	shutCtx, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()
	_ = srv.Shutdown(shutCtx)
	return nil
}

// logWrites logs every API call that changes something (Apply, Save, uploads).
func logWrites(w io.Writer, h http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			fmt.Fprintf(w, "%s %s\n", r.Method, strings.TrimPrefix(r.URL.RequestURI(), api.Prefix))
		}
		h.ServeHTTP(rw, r)
	})
}

func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}
