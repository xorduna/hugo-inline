// Command hugo-inline-gui is the desktop app: pick a site, set the options,
// start and stop the server and read its logs. It runs the same server as the
// hugo-inline command, in process.
//
// Files: main.go (start and stop), window.go (the widgets), logs.go (the log
// view), theme.go (colors and sizes), text.go (en/ca texts).
package main

import (
	"context"
	_ "embed"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"hugo-inline/internal/server"
)

// The app icon, drawn in icon.svg; icon.icns is the same image for the macOS bundle.
//
//go:embed icon.png
var iconPNG []byte

func main() {
	a := app.NewWithID("dev.hugo-inline")
	a.Settings().SetTheme(appTheme{})
	a.SetIcon(fyne.NewStaticResource("icon.png", iconPNG))

	w := newWindow(a)
	w.win.SetCloseIntercept(func() {
		w.stopAndWait()
		w.win.Close()
	})
	w.win.ShowAndRun()
}

// startServer runs the server with the options in the form.
func (w *window) startServer() {
	if err := w.readForm(); err != nil {
		w.logs.add("hugo-inline", err.Error())
		return
	}
	w.saveOptions()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	w.cancel, w.done = cancel, done
	w.setState(starting, "")

	opts := w.opts
	go func() {
		defer close(done)
		ready := func(url string) { fyne.Do(func() { w.setState(running, url) }) }
		err := server.Run(ctx, opts, w.logs.writer("hugo-inline"), w.logs.writer("hugo"), ready)
		if err != nil {
			w.logs.add("hugo-inline", "error: "+err.Error())
		}
		fyne.Do(func() {
			if w.done != done { // stopped by the user meanwhile
				return
			}
			w.cancel, w.done = nil, nil
			if err != nil {
				w.setState(failed, "")
			} else {
				w.setState(stopped, "")
			}
		})
	}()
}

// stopServer asks the server to stop; hugo exits in the background.
func (w *window) stopServer() {
	if w.cancel == nil {
		return
	}
	w.cancel()
	w.cancel, w.done = nil, nil
	w.setState(stopped, "")
}

// stopAndWait stops the server and waits for hugo to exit (a few seconds at
// most), so closing the window never leaves hugo running.
func (w *window) stopAndWait() {
	done := w.done
	w.stopServer()
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(6 * time.Second):
	}
}

// loadOptions reads the last used options; server.Defaults() fills the rest.
func (w *window) loadOptions() {
	p := w.app.Preferences()
	d := server.Defaults()
	w.opts = server.Options{
		Site:        p.StringWithFallback("site", ""),
		Addr:        p.StringWithFallback("addr", d.Addr),
		HugoBin:     p.StringWithFallback("hugoBin", d.HugoBin),
		HugoPort:    p.IntWithFallback("hugoPort", d.HugoPort),
		PublicURL:   p.StringWithFallback("publicURL", ""),
		Lang:        p.StringWithFallback("lang", d.Lang),
		Panel:       p.StringWithFallback("panel", d.Panel),
		ImagesDir:   p.StringWithFallback("imagesDir", d.ImagesDir),
		MaxUploadMB: p.IntWithFallback("maxUploadMB", d.MaxUploadMB),
	}
	if texts[w.opts.Lang] == nil {
		w.opts.Lang = d.Lang
	}
}

func (w *window) saveOptions() {
	p := w.app.Preferences()
	p.SetString("site", w.opts.Site)
	p.SetString("addr", w.opts.Addr)
	p.SetString("hugoBin", w.opts.HugoBin)
	p.SetInt("hugoPort", w.opts.HugoPort)
	p.SetString("publicURL", w.opts.PublicURL)
	p.SetString("lang", w.opts.Lang)
	p.SetString("panel", w.opts.Panel)
	p.SetString("imagesDir", w.opts.ImagesDir)
	p.SetInt("maxUploadMB", w.opts.MaxUploadMB)
}
