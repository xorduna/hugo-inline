// Package hugo runs "hugo server" as a child process.
package hugo

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Config describes how to start Hugo.
type Config struct {
	Bin       string // hugo binary
	Site      string // site directory
	Port      int    // port Hugo listens on (127.0.0.1)
	PublicURL string // URL users open (the proxy)
	Output    io.Writer
}

// Process is a running Hugo server.
type Process struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

// Args returns the hugo command line arguments for cfg.
func Args(cfg Config) ([]string, error) {
	u, err := url.Parse(cfg.PublicURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid public URL %q", cfg.PublicURL)
	}
	lrPort := u.Port()
	if lrPort == "" {
		lrPort = "80"
		if u.Scheme == "https" {
			lrPort = "443"
		}
	}
	return []string{
		"server",
		"--source", cfg.Site,
		"--bind", "127.0.0.1",
		"--port", strconv.Itoa(cfg.Port),
		"--baseURL", cfg.PublicURL,
		"--appendPort=false",
		// Livereload's websocket goes through the proxy.
		"--liveReloadPort", lrPort,
		// Fast render can leave list pages stale after editing a child page.
		"--disableFastRender",
		"--noHTTPCache",
		// Never write into the site's public/ folder.
		"--renderToMemory",
	}, nil
}

// Start launches Hugo.
func Start(cfg Config) (*Process, error) {
	args, err := Args(cfg)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(cfg.Bin, args...)
	cmd.Stdout = cfg.Output
	cmd.Stderr = cfg.Output
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting %s: %w", cfg.Bin, err)
	}
	p := &Process{cmd: cmd, done: make(chan struct{})}
	go func() {
		p.err = cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

// Done is closed when Hugo exits.
func (p *Process) Done() <-chan struct{} { return p.done }

// Err returns Hugo's exit error after Done is closed.
func (p *Process) Err() error { return p.err }

// Stop asks Hugo to exit and kills it after a timeout.
func (p *Process) Stop() {
	select {
	case <-p.done:
		return
	default:
	}
	_ = p.cmd.Process.Signal(os.Interrupt)
	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
		_ = p.cmd.Process.Signal(syscall.SIGKILL)
		<-p.done
	}
}

// WaitReady polls Hugo until it answers HTTP or exits.
func (p *Process) WaitReady(ctx context.Context, port int) error {
	addr := fmt.Sprintf("http://127.0.0.1:%d/", port)
	client := &http.Client{Timeout: time.Second}
	for {
		resp, err := client.Get(addr)
		if err == nil {
			resp.Body.Close()
			return nil
		}
		select {
		case <-p.done:
			return errors.New("hugo exited before it was ready")
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// Pages maps each page's URL path ("/tours/x/") to its content file
// ("tours/x.md"), using "hugo list all". Pages that are not rendered
// (headless) have no URL and are not listed.
func Pages(bin, site string) (map[string]string, error) {
	cmd := exec.Command(bin, "list", "all", "--source", site)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("hugo list all: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return parsePages(out)
}

func parsePages(csvData []byte) (map[string]string, error) {
	rows, err := csv.NewReader(bytes.NewReader(csvData)).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("hugo list all: %w", err)
	}
	if len(rows) == 0 {
		return map[string]string{}, nil
	}
	pathCol, linkCol := -1, -1
	for i, h := range rows[0] {
		switch h {
		case "path":
			pathCol = i
		case "permalink":
			linkCol = i
		}
	}
	if pathCol < 0 || linkCol < 0 {
		return nil, errors.New("hugo list all: unexpected columns")
	}
	pages := map[string]string{}
	for _, row := range rows[1:] {
		file := filepath.ToSlash(row[pathCol])
		u, err := url.Parse(row[linkCol])
		if err != nil || u.Path == "" || !strings.HasPrefix(file, "content/") {
			continue
		}
		pages[u.Path] = strings.TrimPrefix(file, "content/")
	}
	return pages, nil
}
