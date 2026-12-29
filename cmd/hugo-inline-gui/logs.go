package main

import (
	"bytes"
	"fmt"
	"io"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

const maxLogLines = 5000

type logLine struct{ time, src, text string }

// logView keeps the log lines and shows them in a list. Lines come from the
// server's goroutines; the list is only touched on the UI goroutine.
type logView struct {
	list *widget.List

	mu     sync.Mutex
	lines  []logLine
	filter string // "" (all), "hugo-inline" or "hugo"
	shown  []logLine
	queued bool // a refresh is already scheduled
}

func newLogView() *logView {
	v := &logView{}
	mono := fyne.TextStyle{Monospace: true}
	v.list = widget.NewList(
		func() int { return len(v.shown) },
		func() fyne.CanvasObject {
			// One row: time, source, message.
			return container.NewHBox(
				newText("", termMuted, 12, mono),
				newText("", termBlue, 12, mono),
				newText("", termText, 12, mono))
		},
		func(i widget.ListItemID, row fyne.CanvasObject) {
			line := v.shown[i]
			cells := row.(*fyne.Container).Objects
			cells[0].(*canvas.Text).Text = line.time
			src := cells[1].(*canvas.Text)
			src.Text = fmt.Sprintf("%-13s", "["+line.src+"]")
			src.Color = termBlue
			if line.src == "hugo" {
				src.Color = termOrange
			}
			cells[2].(*canvas.Text).Text = line.text
			row.Refresh()
		},
	)
	v.list.HideSeparators = true
	return v
}

// add appends a line. It can be called from any goroutine.
func (v *logView) add(src, text string) {
	v.mu.Lock()
	v.lines = append(v.lines, logLine{time.Now().Format("15:04:05"), src, text})
	if len(v.lines) > maxLogLines {
		v.lines = v.lines[len(v.lines)-maxLogLines:]
	}
	// Many lines can arrive at once: refresh the list once for all of them.
	schedule := !v.queued
	v.queued = true
	v.mu.Unlock()
	if schedule {
		fyne.Do(v.refresh)
	}
}

func (v *logView) setFilter(src string) {
	v.mu.Lock()
	v.filter = src
	v.mu.Unlock()
	v.refresh()
}

func (v *logView) clear() {
	v.mu.Lock()
	v.lines = nil
	v.mu.Unlock()
	v.refresh()
}

// refresh shows the lines that pass the filter and scrolls to the last one.
func (v *logView) refresh() {
	v.mu.Lock()
	v.queued = false
	v.shown = v.shown[:0]
	for _, l := range v.lines {
		if v.filter == "" || l.src == v.filter {
			v.shown = append(v.shown, l)
		}
	}
	v.mu.Unlock()
	v.list.Refresh()
	v.list.ScrollToBottom()
}

// writer returns an io.Writer that adds each line written to it.
func (v *logView) writer(src string) io.Writer { return &lineWriter{add: v.add, src: src} }

type lineWriter struct {
	add func(src, text string)
	src string
	mu  sync.Mutex
	buf []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		line := string(bytes.TrimRight(w.buf[:i], "\r"))
		w.buf = w.buf[i+1:]
		if line != "" {
			w.add(w.src, line)
		}
	}
}
