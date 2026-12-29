package main

import (
	"context"
	"fmt"
	"image/color"
	"net/url"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/ncruces/zenity"

	"hugo-inline/internal/server"
)

type state int

const (
	stopped state = iota
	starting
	running
	failed
)

// window is the app's only window. build creates the widgets; after that the
// handlers only change what they need (setState, showFilter).
type window struct {
	app  fyne.App
	win  fyne.Window
	opts server.Options
	logs *logView

	state  state
	url    string             // the editor's URL while running
	cancel context.CancelFunc // stops the server; nil when stopped
	done   chan struct{}      // closed when the server has stopped

	site, addr, hugoPort, hugoBin, publicURL, imagesDir, maxUpload *widget.Entry
	panel                                                          *widget.Select

	choose, start, stop, open *widget.Button
	filterButtons             map[string]*widget.Button // by log source; "" is all
	status                    *canvas.Text
	link                      *widget.Hyperlink
}

func newWindow(a fyne.App) *window {
	w := &window{app: a, win: a.NewWindow("hugo-inline"), logs: newLogView()}
	w.loadOptions()
	w.win.Resize(fyne.NewSize(880, 780))
	w.build()
	return w
}

func (w *window) t(key string) string { return texts[w.opts.Lang][key] }

// build creates the widgets in the current language and shows them. It runs
// at start and when the language changes.
func (w *window) build() {
	// Header: name on the left, language on the right.
	var names []string
	for _, l := range languages {
		names = append(names, l.name)
	}
	lang := widget.NewSelect(names, nil)
	for _, l := range languages {
		if l.code == w.opts.Lang {
			lang.SetSelected(l.name)
		}
	}
	lang.OnChanged = func(name string) {
		for _, l := range languages {
			if l.name == name && l.code != w.opts.Lang {
				w.readForm() // keep what was typed
				w.opts.Lang = l.code
				w.app.Preferences().SetString("lang", l.code)
				w.build()
			}
		}
	}
	header := container.NewHBox(
		newText("hugo-inline", colText, 16, fyne.TextStyle{Bold: true}),
		layout.NewSpacer(), widget.NewLabel(w.t("lang")), lang,
		widget.NewButtonWithIcon("", theme.QuestionIcon(), w.showHelp))

	// Site.
	w.site = newEntry(w.opts.Site, "/path/to/hugo/site")
	w.choose = widget.NewButtonWithIcon(w.t("choose"), theme.FolderOpenIcon(), w.chooseSite)
	form := container.New(layout.NewFormLayout(),
		widget.NewLabel(w.t("site")), container.NewBorder(nil, nil, nil, w.choose, w.site))

	// Advanced options: the rest of the server options.
	w.addr = newEntry(w.opts.Addr, "")
	w.hugoPort = newEntry(strconv.Itoa(w.opts.HugoPort), "")
	w.hugoBin = newEntry(w.opts.HugoBin, "")
	w.publicURL = newEntry(w.opts.PublicURL, "http://<addr>")
	w.imagesDir = newEntry(w.opts.ImagesDir, "")
	w.maxUpload = newEntry(strconv.Itoa(w.opts.MaxUploadMB), "")
	w.panel = widget.NewSelect([]string{"Overlay", "Push"}, func(p string) { w.opts.Panel = strings.ToLower(p) })
	w.panel.SetSelected(map[string]string{"overlay": "Overlay", "push": "Push"}[w.opts.Panel])
	label := func(key string) fyne.CanvasObject { return widget.NewLabel(w.t(key)) }
	advanced := container.NewGridWithColumns(2,
		container.New(layout.NewFormLayout(),
			label("addr"), w.addr,
			label("hugoBin"), w.hugoBin,
			label("imagesDir"), w.imagesDir,
			label("panel"), w.panel),
		container.New(layout.NewFormLayout(),
			label("hugoPort"), w.hugoPort,
			label("publicURL"), w.publicURL,
			label("maxUpload"), w.maxUpload))
	accordion := widget.NewAccordion(widget.NewAccordionItem(w.t("advanced"), advanced))

	// Start / stop, the status and the editor's link.
	w.start = widget.NewButtonWithIcon(w.t("start"), theme.MediaPlayIcon(), w.startServer)
	w.start.Importance = widget.HighImportance
	w.stop = widget.NewButtonWithIcon(w.t("stop"), theme.MediaStopIcon(), w.stopServer)
	w.status = newText("", colMuted, 13, fyne.TextStyle{})
	w.link = widget.NewHyperlink("", nil)
	w.open = widget.NewButton(w.t("open"), func() { w.app.OpenURL(w.link.URL) })
	controls := container.NewHBox(w.start, w.stop, container.NewCenter(w.status), w.link, layout.NewSpacer(), w.open)

	// Logs: filter buttons over a terminal-like list.
	toolbar := container.NewHBox(newText("Logs", colText, 13, fyne.TextStyle{Bold: true}))
	w.filterButtons = map[string]*widget.Button{}
	for _, f := range []struct{ src, label string }{{"", w.t("all")}, {"hugo-inline", "hugo-inline"}, {"hugo", "hugo"}} {
		b := widget.NewButton(f.label, func() {
			w.logs.setFilter(f.src)
			w.showFilter()
		})
		w.filterButtons[f.src] = b
		toolbar.Add(b)
	}
	toolbar.Add(layout.NewSpacer())
	toolbar.Add(widget.NewButton(w.t("clear"), w.logs.clear))
	terminal := canvas.NewRectangle(termBackground)
	terminal.CornerRadius = 4
	logs := container.NewStack(terminal, container.NewPadded(w.logs.list))

	top := container.NewVBox(header, widget.NewSeparator(), gap(), form, gap(),
		box(accordion), gap(), controls, gap(), toolbar)
	w.win.SetContent(container.New(layout.NewCustomPaddedLayout(20, 24, 28, 28),
		container.NewBorder(top, nil, nil, nil, logs)))

	w.showFilter()
	w.setState(w.state, w.url)
}

// setState shows the server state: which buttons are active, the status text
// and, while running, the link to the editor.
func (w *window) setState(s state, editorURL string) {
	w.state, w.url = s, editorURL
	busy := s == starting || s == running

	for _, e := range []*widget.Entry{w.site, w.addr, w.hugoPort, w.hugoBin, w.publicURL, w.imagesDir, w.maxUpload} {
		setEnabled(e, !busy)
	}
	setEnabled(w.choose, !busy)
	setEnabled(w.panel, !busy)
	setVisible(w.start, !busy)
	setVisible(w.stop, busy)

	status := map[state]struct {
		key string
		col color.Color
	}{stopped: {"stopped", colMuted}, starting: {"starting", colMuted}, running: {"running", colGreen}, failed: {"failed", colRed}}[s]
	w.status.Text, w.status.Color = "● "+w.t(status.key), status.col
	w.status.Refresh()

	u, _ := url.Parse(editorURL)
	w.link.SetText(editorURL)
	w.link.SetURL(u)
	setVisible(w.link, s == running)
	setVisible(w.open, s == running)
}

// showFilter highlights the selected log filter.
func (w *window) showFilter() {
	for src, b := range w.filterButtons {
		b.Importance = importance(src == w.logs.filter)
		b.Refresh()
	}
}

// showHelp explains the basics in a small window.
func (w *window) showHelp() {
	markdown := func(key string) *widget.RichText {
		t := widget.NewRichTextFromMarkdown(w.t(key))
		t.Wrapping = fyne.TextWrapWord
		return t
	}
	var popup *widget.PopUp
	ok := widget.NewButton("OK", func() { popup.Hide() })
	ok.Importance = widget.HighImportance
	content := container.NewVBox(
		newText(w.t("helpTitle"), colText, 15, fyne.TextStyle{Bold: true}),
		markdown("help"), gap(),
		markdown("helpOptions"), gap(),
		container.NewHBox(layout.NewSpacer(), ok))
	popup = widget.NewModalPopUp(container.New(layout.NewCustomPaddedLayout(14, 14, 18, 18), content), w.win.Canvas())
	popup.Resize(fyne.NewSize(600, content.MinSize().Height+28))
	popup.Show()
}

// readForm copies the form into w.opts.
func (w *window) readForm() error {
	w.opts.Site = w.site.Text
	w.opts.Addr = w.addr.Text
	w.opts.HugoBin = w.hugoBin.Text
	w.opts.PublicURL = w.publicURL.Text
	w.opts.ImagesDir = w.imagesDir.Text
	var err error
	if w.opts.HugoPort, err = strconv.Atoi(w.hugoPort.Text); err != nil {
		return fmt.Errorf("%s: %q is not a number", w.t("hugoPort"), w.hugoPort.Text)
	}
	if w.opts.MaxUploadMB, err = strconv.Atoi(w.maxUpload.Text); err != nil {
		return fmt.Errorf("%s: %q is not a number", w.t("maxUpload"), w.maxUpload.Text)
	}
	return nil
}

// chooseSite opens the system's folder dialog.
func (w *window) chooseSite() {
	start := w.site.Text
	if start != "" {
		start += "/"
	}
	go func() {
		dir, err := zenity.SelectFile(zenity.Directory(), zenity.Filename(start), zenity.Title(w.t("chooseTitle")))
		if err == nil { // err is set when cancelled
			fyne.Do(func() { w.site.SetText(dir) })
		}
	}()
}

// Small helpers.

func newEntry(value, placeholder string) *widget.Entry {
	e := widget.NewEntry()
	e.TextStyle = fyne.TextStyle{Monospace: true}
	e.SetText(value)
	e.SetPlaceHolder(placeholder)
	return e
}

func newText(s string, c color.Color, size float32, style fyne.TextStyle) *canvas.Text {
	t := canvas.NewText(s, c)
	t.TextSize = size
	t.TextStyle = style
	return t
}

// box draws content on a light rounded rectangle with a thin border.
func box(content fyne.CanvasObject) fyne.CanvasObject {
	bg := canvas.NewRectangle(colSurface)
	bg.StrokeColor = colBorder
	bg.StrokeWidth = 1
	bg.CornerRadius = 4
	return container.NewStack(bg, container.New(layout.NewCustomPaddedLayout(4, 14, 6, 14), content))
}

// gap is empty vertical space between blocks.
func gap() fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(0, 8))
	return r
}

// importance is how a toggle button looks: highlighted when selected.
func importance(selected bool) widget.Importance {
	if selected {
		return widget.HighImportance
	}
	return widget.LowImportance
}

func setEnabled(w fyne.Disableable, on bool) {
	if on {
		w.Enable()
	} else {
		w.Disable()
	}
}

func setVisible(o fyne.CanvasObject, on bool) {
	if on {
		o.Show()
	} else {
		o.Hide()
	}
}
