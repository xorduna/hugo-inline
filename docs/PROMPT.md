# hugocms — PoC brief

You are building the proof of concept of **hugocms**: a standalone, open-source Go binary that lets non-technical people edit a Hugo site **live, on the rendered page**, by editing the Markdown files' frontmatter on disk.

Read this whole file and the files in `mockups/` and `fixtures/` before writing code. Work in the slices at the end, commit after each one, and ask before deviating from a decision marked **(decided)**.

---

## 1. The idea in one paragraph

`hugocms` runs `hugo server` as a child process and sits in front of it as a reverse proxy. It injects a small editor UI into every HTML page. The site's templates mark editable elements with `data-cms-*` attributes (emitted only under `hugo server`). Clicking an element opens a **side panel** that shows **every field of that page's frontmatter** (not just the visible ones). Saving writes the `.md` file on disk. Hugo's livereload refreshes the page. A "Save" button in a floating bar commits the changes to git and pushes.

The editor **never edits HTML**. The `.md` file is the single source of truth; the DOM is only used to *locate* fields.

## 2. Hard constraints

- **Language: Go** (decided). One `go build` produces a single binary with the UI assets embedded (`embed.FS`). No runtime dependency other than `hugo` (and `git` for saving) on `PATH`.
- Frontend: **TypeScript, bundled with esbuild** into one JS file. Commit the built bundle (`web/dist/`) so `go build` / `go install` works without Node.
- **Open source**: write it as a public project from day one — English everywhere (code, comments, README, commit messages), a clear README, `LICENSE` (MIT unless told otherwise), no personal or client data in the repo.
- Minimal dependencies. Expected: `gopkg.in/yaml.v3`, `golang.org/x/image` (resize/webp decode). Justify anything else.
- Frontend UI strings in a small locale map; ship `en` (default) and `ca`. Language via flag `--lang`.

## 3. Repository layout (suggested)

```
hugocms/
  cmd/hugocms/main.go         # CLI entry point
  internal/proxy/             # reverse proxy + HTML injection
  internal/hugo/              # child process lifecycle
  internal/content/           # frontmatter parse/edit/write, type inference
  internal/api/               # HTTP API handlers
  internal/media/             # image upload, resize, EXIF stripping
  internal/gitops/            # status / commit / push
  web/                        # TS sources, esbuild config, dist/ (committed)
  hugo/                       # Hugo module users import (the attrs partial)
  example/                    # sample site (see §9) — used for manual testing and demos
  testdata/                   # golden files for frontmatter round-trips
  README.md, LICENSE, Makefile
```

## 4. CLI

```
hugocms serve [--site ./example] [--addr :8080] [--hugo hugo] [--hugo-port 1314]
              [--public-url http://localhost:8080] [--git-push] [--lang en|ca]
```

- Starts `hugo server --source <site> --bind 127.0.0.1 --port <hugo-port> --baseURL <public-url> --appendPort=false --liveReloadPort <port of public-url>` so livereload's websocket goes through the proxy.
- Waits until Hugo answers, then serves on `--addr`. Forwards Hugo's output to stderr. On SIGINT/SIGTERM shuts down Hugo cleanly. If Hugo dies, exit non-zero with its output.
- Print one line with the URL to open.
- No auth in the PoC: bind to localhost by default and say so in the README (remote use = put an auth proxy in front; out of scope).

## 5. Proxy

- `httputil.ReverseProxy` to Hugo. Everything under `/__cms/` is handled by hugocms; everything else is proxied.
- Remove `Accept-Encoding` from upstream requests so HTML arrives uncompressed.
- For `200` responses with `Content-Type: text/html`, insert `<script type="module" src="/__cms/static/editor.js"></script>` just before the last `</body>` (append if missing). Fix `Content-Length`.
- Websocket upgrades (livereload) must pass through.
- Tests: injection, non-HTML untouched, 304 untouched, gzip not requested.

## 6. Hugo side: the attrs partial (decided)

Ship a Hugo module in `hugo/` with `layouts/partials/hugocms/attrs.html`. It outputs the attributes **only when `hugo.IsServer`**, so production builds are clean:

```
data-cms-file="<.File.Path relative to content/>"  data-cms-path="<dotted.path>"  [data-cms-type="<type>"]
```

Usage in templates (verify the exact syntax works with the latest Hugo; adjust if needed, e.g. return a `safeHTMLAttr` value):

```go-html-template
<h1 {{ partial "hugocms/attrs.html" (dict "page" . "path" "title") }}>{{ .Title }}</h1>
<div {{ partial "hugocms/attrs.html" (dict "page" . "path" ":body" "type" "markdown") }}>{{ .Content }}</div>
```

- `path` is a dotted path into the frontmatter (`hero.image`, `details`). `:body` is the Markdown body.
- In list pages each card uses **its own** page (`.File.Path` of that page), so clicking a card opens that card's file.
- Elements whose displayed value is **computed** (e.g. a total price computed by the site's JavaScript from `price` and `price_per_person`) are still marked with the raw path. The panel always shows **raw frontmatter values**, never the rendered text.
- Pages without a backing file (taxonomies, generated lists) emit nothing.

## 7. Content model and API

### 7.1 Frontmatter editing (decided)

- YAML frontmatter only (`---`). TOML/JSON: return a clear `422` ("not supported yet").
- Parse with `yaml.v3` into `yaml.Node` and edit **only the target nodes**. Keep key order, comments, and each scalar's quoting style. Lists keep their flow/block style. A string that would be read as another type when written plain (e.g. `"123"`, `"yes"`) must stay a string.
- The body after the closing `---` is preserved **byte for byte** unless `:body` is edited.
- Known limitation, acceptable for the PoC: re-encoding drops blank lines inside the frontmatter (see `fixtures/tour.md`, which has blank lines containing spaces). Document it, and add a golden test showing exactly what changes on first save. Stretch goal: patch only the byte ranges of changed nodes so the diff touches only edited lines.
- Writes are atomic: write a temp file in the same directory, keep the file mode, then `rename`.
- Concurrency: `GET` returns an `ETag` (hash of the file). `PUT` requires `If-Match`; a mismatch returns `409`, and the UI says "the file changed, reload".
- Paths: `file` is relative to `content/`. Clean it, reject absolute paths, `..`, symlinks that escape, and anything that is not `.md`.

### 7.2 Type inference (decided: zero-config first; overrides from the template)

Types: `text`, `textarea`, `markdown`, `number`, `bool`, `date`, `image`, `list`, `readonly`.

Resolution order:
1. `data-cms-type` on any element on the page for that file and path (the frontend sends these hints).
2. Inference from the YAML node:
   - `!!int` / `!!float` → `number`; `!!bool` → `bool`; `!!timestamp` → `date`.
   - String: `image` if the key matches `(^|_)(image|img|photo|cover|thumbnail)s?$` or the value ends in `.jpg|.jpeg|.png|.webp|.gif|.svg|.avif`; `textarea` if longer than ~100 chars or multi-line; otherwise `text`.
   - Mapping → recurse; fields are flattened to dotted paths.
   - Sequence of scalars → `list` with an `itemType` inferred from the items (by the same rules).
   - Sequence of mappings, aliases, anything else → `readonly` (show the YAML, not editable in the PoC).
3. `:body` → `markdown`.

**Rejected alternative** (keep it out): encoding the type in the key name (e.g. `img_hero`). It forces renaming existing content and templates and conflicts with Hugo's own keys.

Panel grouping, zero-config:
- **On the page**: top-level keys that have at least one `data-cms-path` on the current page.
- **Not on the page**: the rest (SEO fields, summaries…).
- **Advanced**: Hugo's built-in keys (`aliases`, `url`, `slug`, `type`, `layout`, `draft`, `weight`, `date`, `publishDate`, `expiryDate`, `lastmod`, `outputs`, `build`, `cascade`…), collapsed by default.
- One collapsible section per top-level key, labelled with the **raw key/path** (decided: labels show `hero.image`, not human names).
- Stretch: an optional `hugocms.yaml` in the site root to name groups, rename labels, set types, mark fields hidden or derived per content section.

### 7.3 Endpoints (JSON, prefix `/__cms/api/v1`)

| Method | Path | Purpose |
|---|---|---|
| GET | `/page?file=tours/x.md` | `{file, etag, fields:[{path, type, itemType?, value, group}], body}` |
| PUT | `/page` | body `{file, set: {path: value, ...}}` (`:body` allowed) + `If-Match`; returns the updated page |
| GET | `/images?file=...` | images usable for that page: page-bundle resources, plus the site's image folder(s) |
| POST | `/upload?file=...` | multipart upload; returns `{value}`, the string to store in the field |
| GET | `/status` | `{pending: ["content/..."]}` from `git status --porcelain` (content + uploaded images) |
| POST | `/save` | `git add` those paths, commit (`hugocms: update <files>`), push if `--git-push`; returns the result |

Errors: `{error: "..."}` with the right status code. No secrets in logs.

### 7.4 Images

- Accept JPEG, PNG and WebP up to a configurable size (default 15 MB). Sniff the type from the bytes, not the extension.
- Re-encode: limit the long edge to 2400 px, **strip all metadata (EXIF/GPS)**, keep the orientation correct (apply the EXIF orientation before stripping it).
- Filename: slugify it; add a `-2`, `-3`… suffix on collisions.
- Destination: if the page is a **page bundle** (`index.md` in its own folder), store the image next to it and return the bare filename. Otherwise store it in the folder where the site keeps images (default `static/images/`, configurable) and return a path in the same style as the existing values (the fixture uses `images/tours/...`).
- "Remove" only clears the field. Never delete files in the PoC.
- HEIC: out of scope; return a clear error suggesting JPEG. Leave a TODO about converting with libvips.

## 8. Frontend (see `mockups/editor-panel.html`)

Open the mockup in a browser. It is the **visual and interaction reference** (static, Catalan copy, hand-written). Reproduce the behaviour, not the code.

- Mount everything inside **one Shadow DOM host** so the site's CSS cannot leak in and ours cannot leak out. Global page changes are limited to reserving space for the panel (e.g. `margin-right` on `body` while it is open).
- **Overlay**: for each `[data-cms-path]`, draw an outline box and a blue chip labelled with the path. Position them from `getBoundingClientRect`. Recompute on resize, scroll containers, images loading and DOM changes (ResizeObserver/MutationObserver, throttled with rAF). The overlay never changes the site's layout.
- **Edit mode toggle** in the bar. Off = no overlay. Persist it in `localStorage`.
- **Side panel**: one panel per file (decided). Clicking a chip opens the panel for its `data-cms-file`, opens that field's section, highlights it and scrolls it into view. Clicking a chip of another file switches files (ask first if there are unapplied changes).
- **Editors by type**: `text` → input; `textarea` → auto-growing textarea; `number` → number input (send a number, keep int vs float); `bool` → checkbox; `date` → date/datetime input that keeps the original format; `image` → thumbnail + path + Change/Remove buttons + picker view (upload with progress, grid of existing images; see mockup); `list` → rows with drag handle (or up/down buttons), delete, "+ Add"; `markdown` → Visual/Markdown tabs (PoC: Markdown tab is a monospace textarea; Visual tab may be a read-only preview at first; Tiptap or Milkdown with Markdown round-trip is a stretch goal); `readonly` → YAML in a `<pre>`.
- **Apply** (panel) writes only the changed fields to disk (`PUT`). Hugo then reloads the page. The panel must **survive the reload**: store `{file, openSections, focusPath, scrollTop}` in `sessionStorage` and reopen on load, plus a short "Applied" toast.
- **Cancel** discards unapplied edits.
- **Bottom bar**: hugocms label, edit-mode toggle, "N unsaved changes" from `/status`, and a **Save** button (`/save`: commit + optional push).
- Wording (decided): **Apply** = write to disk and preview; **Save** = commit/publish. Never use two synonyms for different actions. Catalan: "Aplicar" / "Guardar".
- Accessible: real `<button>`/`<label>`, focus states, Escape closes the panel, keyboard-reachable chips.

## 9. Example site (`example/`)

A small site with its **own simple theme** (no external theme, minimal CSS, no build tools) that covers everything above. It is the demo and the manual test bed:

- **Home** (`content/_index.md`): `title`, `description`, `hero.image`, `hero.alt`, a long `about` field in Markdown (shown on the page), and a list of services rendered from child pages.
- **Services** (`content/services/<name>/index.md`, page bundles with their own image): `title`, `description`, `price`, `image`. Rendered as cards on the home page; each card opens its own file.
- **Tours** section with list and single pages modelled exactly on `fixtures/tour.md` (copy it as one of the tours and add two more with the same shape). The single page reproduces the mockup: title, duration, ribbon, image, a booking box whose **total is computed by a small site script** from `data-price` / `data-price-per-person` and a people selector, body, details list, included / not included, CTA label. `seo_title`, `description`, `short_description`, `code`, `aliases`, `audiences` and `duration_iso` are used in `<head>`, in list cards or in JSON-LD, but **not** shown as page text.
- **About** page whose content is mostly the Markdown body.
- A page with **TOML** frontmatter, to show the "not supported" error.
- Images: small, freely-licensed or generated placeholder images only.
- `example/` must be its own git repo for the save flow, or `hugocms` must handle a site that lives inside a larger repo (decide and document; inside a larger repo is the more realistic case).

## 10. Tests and quality bar

- Golden tests for the content package using `fixtures/tour.md`: edit a string, a number, a list (reorder/add/remove), a nested path and `:body`; assert the output file, with only the expected changes.
- Type inference table test.
- Path-traversal tests for every endpoint that takes `file`.
- Proxy injection tests (`httptest`).
- An end-to-end smoke test behind a build tag that runs the real `hugo` binary against `example/` if it is on `PATH`.
- `go vet`, `gofmt`, `staticcheck` clean; `tsc --noEmit` clean.

## 11. Out of scope for the PoC

Auth and users, multi-user editing, creating/duplicating/deleting pages (noted as the next feature: "duplicate this page"), menus, `data/` files and `hugo.toml` editing, i18n content, TOML/JSON frontmatter, HEIC, deployment to Kubernetes, Windows support (should work but is not tested).

## 12. Slices (commit after each; stop and report after slice 3)

1. **Skeleton**: CLI, Hugo child process, proxy with script injection, livereload working through the proxy, `example/` home page rendering.
2. **Content core**: frontmatter parse/edit/write with golden tests, type inference, path safety.
3. **API**: `GET`/`PUT /page` with ETag, wired to the example site; verify with curl.
4. **Overlay + panel**: chips, single panel per file, editors for text, textarea, number, bool, list, markdown (textarea), Apply plus reopening after livereload.
5. **Images**: upload pipeline, picker, page-bundle vs static destination.
6. **Git**: status, Save, push flag, bar counter.
7. **Polish**: grouping (on page / not on page / advanced), `en`/`ca` locales, README with a GIF, `go install` instructions.

## 13. Definition of done (PoC)

On a Mac with `hugo` installed: `go run ./cmd/hugocms serve --site ./example`, open the URL, click the tour price chip, change `price_per_person`, click Apply → the file on disk changes only on that line (apart from the documented blank-line normalisation), the page reloads with the new computed total, the panel reopens on the same section, and Save creates a git commit.
