# hugo-inline

Edit a [Hugo](https://gohugo.io) site **live, on the rendered page**.

`hugo-inline` is one Go binary. It runs `hugo server` for you and sits in front
of it as a reverse proxy. Every page gets a small editor: click any outlined element on
the page, change any field of the page's frontmatter in the side panel, click
**Apply**. The Markdown file on disk changes, Hugo reloads the page, and the
panel reopens where you were. **Save** commits the changes to git (and can push).

The editor never edits HTML. The `.md` file is the single source of truth; the
page is only used to find which field you clicked.

> Status: proof of concept. Local use only: there is no authentication.

## Quick start

Requirements: Go 1.26+ (the desktop app also needs cgo: Xcode command line tools on macOS), `hugo` (extended not required) and `git` on your `PATH`.

```sh
go run ./cmd/hugo-inline --site ./example
# or
make build && ./bin/hugo-inline --site /path/to/your/site --lang ca
```

Open the URL it prints (default `http://127.0.0.1:8989/`). Change the port with `--addr 127.0.0.1:9000`.

### Desktop app

`hugo-inline-gui` is a separate, standalone binary with a small window (Fyne):
pick the site folder, set the language, the panel mode and the other flags,
start and stop the server and read the logs of hugo-inline and hugo. It runs the
same server in process and remembers the last settings. The terminal command
`hugo-inline` stays small and has no GUI code.

```sh
make build                # bin/hugo-inline.app (macOS): double-click it
make gui                  # or run it from source
```

`--git-push` is only available in the terminal command.

### Flags

| Flag | Default | |
|---|---|---|
| `--site` | `.` | Hugo site directory |
| `--addr` | `127.0.0.1:8989` | address to listen on (localhost: there is no auth) |
| `--public-url` | `http://<addr>` | URL users open (used as Hugo's `baseURL` and livereload port) |
| `--hugo` | `hugo` | hugo binary |
| `--hugo-port` | `1314` | port of the internal `hugo server` (always on 127.0.0.1) |
| `--lang` | `en` | UI language: `en` or `ca` |
| `--panel` | `overlay` | `overlay`: the panel covers the right side of the page; `push`: the page shrinks to make room |
| `--images-dir` | `static/images` | where uploads go for pages that are not page bundles; `assets/images` if the site has only that one (Hugo resources). Image values are relative to its top folder (`static/` or `assets/`) |
| `--max-upload-mb` | `15` | maximum upload size |
| `--git-push` | `false` | run `git push` after each Save |

## Marking editable elements in your templates

Put a plain `data-cms` attribute on any element, with the name of the frontmatter
field it shows. Nothing else: no partial, no Hugo function.

To have a coding agent do it on an existing site, use the base prompt in
[docs/tagging-prompt.md](docs/tagging-prompt.md).

```html
<h1 data-cms="title">{{ .Title }}</h1>
<img data-cms="hero.image" src="{{ .Params.hero.image | relURL }}">
<div data-cms="price">€{{ .Params.price }}</div>
<section data-cms="details"><ul>{{ range .Params.details }}<li>{{ . }}</li>{{ end }}</ul></section>
<div data-cms-body>{{ .Content }}</div>
```

- The value is the field name, exactly as in the frontmatter. Nested fields use dots: `hero.image`.
- `data-cms-body` marks the Markdown body.
- A list field (`details`) is marked once, on its container, not on each item.
- The page's file is found from the URL (hugo-inline asks Hugo with `hugo list all`).

**Lists of pages (cards).** Mark the card with the page it shows; the marks inside
edit that page's file:

```html
{{ range .Pages }}
<article data-cms-page="{{ .RelPermalink }}">
  <h3 data-cms="title">{{ .Title }}</h3>
  <span data-cms="price">from €{{ .Params.price }}</span>
</article>
{{ end }}
```

Headless pages (no URL, only listed elsewhere) use their file instead:
`data-cms-file="{{ .File.Path }}"` (see the testimonials in `example/layouts/home.html`).

**Types** are inferred (see [Field types](#field-types)). A text field whose element
contains rendered Markdown (`<p>`, `<ul>`, headings…, e.g. `{{ .Params.about | markdownify }}`)
gets the Markdown editor. To force a type: `data-cms="about:markdown"`.

Notes:

- The attributes are plain HTML, so they are also in production builds. They do nothing there.
- Mark computed values with the raw field (e.g. a total computed by your JavaScript
  from `price`): the panel always shows raw frontmatter values.
- When you click a card (a page listed on the current page), the panel shows only the
  fields marked on this page, with a link to edit the rest on its own page.

## The panel

One panel per content file. It shows **every** field of the frontmatter, flattened
to dotted paths and grouped in one collapsible section per top-level key:

- **On the page**: keys marked somewhere on the current page.
- **Not on the page**: everything else (SEO fields, summaries…).
- **Advanced** (collapsed): Hugo's built-in keys (`aliases`, `date`, `draft`, `weight`, `build`…).

Wording: **Apply** writes the file to disk (preview). **Save** commits.

### Field types

Inferred from the YAML (and the page, for Markdown), unless the mark forces it (`data-cms="field:type"`):

| Type | Inferred from | Editor |
|---|---|---|
| `number` | int / float | number input (int stays int, float stays float) |
| `bool` | `true` / `false` | checkbox |
| `date` | YAML timestamp | date (+ time) input, keeps the original format |
| `image` | key like `image`, `cover_img`, `photos`… or a value ending in `.jpg`, `.png`, `.webp`… | thumbnail, change (upload or pick) / remove |
| `textarea` | string longer than ~100 chars or multi-line | auto-growing textarea |
| `text` | other strings | input |
| `list` | list of scalars | rows with up/down, delete, add |
| `list · object` | list of one-level maps (`- title: … text: …`) | one card per item, an editor per key; up/down, delete, add |
| `markdown` | the body, an element with rendered Markdown inside, or `:markdown` | tabs: Rendered (preview), Visual (WYSIWYG, [Tiptap](https://tiptap.dev)), Raw. An edit in Visual rewrites that field in Tiptap's Markdown style |
| `readonly` | nested lists of maps, aliases… | YAML shown, not editable yet |

## How files are written

- YAML frontmatter only. TOML/JSON frontmatter returns a clear error (422).
- Unchanged bytes stay unchanged:
  - an edited one-line value is patched in place (only that token changes, comments and quoting stay);
  - other changes (lists, nested keys, new keys) re-encode **only that top-level key's lines**;
  - the body is kept byte for byte unless you edit it.
- Known limitation: inside a re-encoded key, blank lines and comment spacing are
  normalised. If the whole frontmatter is a flow mapping (`{...}`), it is re-encoded.
  The golden files in `internal/content/testdata/golden` show exactly what changes.
- Writes are atomic (temp file + rename, same file mode).
- `GET` returns an `ETag`; `PUT` needs `If-Match`. If the file changed meanwhile you get
  `409` and the panel offers to reload.
- Paths are relative to `content/`; absolute paths, `..`, non-`.md` files and symlinks
  that escape `content/` are rejected.

## Images

JPEG, PNG and WebP (type sniffed from the bytes). Uploads are re-encoded: long edge
limited to 2400 px, EXIF orientation applied, **all metadata (EXIF/GPS) removed**.
File names are slugified, with `-2`, `-3`… on collisions.

- Page bundles (`index.md` in its own folder): the image is stored next to it and the
  field gets the bare file name.
- Other pages: stored in `--images-dir` (or in the folder of the current image), the field
  gets a path in the same style as the current value (`images/tours/x.jpg`).
- Lists of images (a `gallery:` of paths) get a thumbnail and the same picker per item;
  a new image goes to the folder of the list's last one.
- Previews find images in the page bundle, `static/` and `assets/`.
- Remove only clears the field; files are never deleted.
- HEIC is not supported yet (export as JPEG).

## Git

The bar shows the number of changed files under `content/` and the images folder
(`git status`). **Save** stages and commits **only those files**
(`hugo-inline: update <files>`), even when the site lives inside a larger repository
and even if you have other staged changes. With `--git-push` it pushes too.

## API

JSON under `/__cms/api/v1`:

| Method | Path | |
|---|---|---|
| GET | `/files?url=/tours/x/` | page URLs → content files |
| GET | `/page?file=tours/x.md&hint=title&hint=about:markdown` | fields, body, `ETag` |
| PUT | `/page` | `{file, set: {path: value}, hints}` + `If-Match` |
| GET | `/images?file=…&path=image` | images for a field (bundle + images folder) |
| POST | `/upload?file=…&path=image` | multipart `file`; returns `{value, url}` |
| GET | `/media?file=…&value=…` | serves an image value (for thumbnails) |
| GET | `/status` | `{pending: [...], git: bool}` |
| POST | `/save` | commit (+ push) |

## Development

```sh
make build     # everything in bin/: hugo-inline and hugo-inline.app, universal (Apple Silicon + Intel, macOS 12+)
make build-go  # the same, using the committed web/dist bundle (no Node)
make test      # unit tests
make e2e       # end-to-end with the real hugo binary
make web       # rebuild web/dist/editor.js (React + antd + Tiptap, bundled with esbuild)
make lint      # gofmt, vet, staticcheck, tsc
```

The frontend lives in `web/src` (React + [Ant Design](https://ant.design), mounted in a
Shadow DOM so the site's CSS and the editor's never mix). The built bundle
`web/dist/editor.js` is committed so `go build` / `go install` work without Node.
To change the look, edit the antd theme tokens in `web/src/main.tsx` and the few
custom styles in `web/src/styles.ts`.

Layout:

```
cmd/hugo-inline/     terminal command
cmd/hugo-inline-gui/ desktop app (Fyne + zenity)
internal/server/     runs hugo + editor (used by both commands)
internal/hugo/       hugo server child process
internal/proxy/      reverse proxy + script injection
internal/content/    frontmatter parse/edit/write, type inference, path safety
internal/api/        HTTP API
internal/media/      image processing
internal/gitops/     status / commit / push
web/                 editor UI (TypeScript + React), dist/ is committed
example/             demo site used for manual testing
```

## Security

There is no authentication: anyone who can reach the port can edit files and commit.
It binds to `127.0.0.1` by default. For remote use put an authenticating proxy in front.

## License

MIT
