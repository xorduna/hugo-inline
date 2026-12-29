# Prompt: mark a site's templates for hugo-inline

A base prompt for a coding agent (Codex, Claude…) working on a Hugo site.
Copy everything below the line, fill in **Fields to mark** and paste it.

---

I want this site to be editable with hugo-inline, an editor that works on the rendered page.
All it needs is for the templates to mark the elements that show frontmatter fields.
Change nothing else: no structure, classes, styles or content.

## How to mark

Add a plain HTML attribute, `data-cms`, with the field name exactly as it is in the frontmatter:

```html
<h1 data-cms="title">{{ .Title }}</h1>
<img data-cms="hero.image" src="{{ .Params.hero.image | relURL }}">
<div data-cms="price">€{{ .Params.price }}</div>
<div data-cms-body>{{ .Content }}</div>
```

Rules:
- Nested fields use dots: `hero.image`.
- The page's Markdown body (`.Content`) is marked with `data-cms-body`, with no value.
- A list field is marked once, on its container, not on each item:
  `<ul data-cms="details">{{ range .Params.details }}<li>{{ . }}</li>{{ end }}</ul>`
- If the visible value is computed (e.g. a total price calculated in JS), still mark it with the original field.
- If the field is rendered with `markdownify`, nothing special is needed: it is detected automatically.
  To force it: `data-cms="about:markdown"`.
- Put the attribute on the element that directly wraps the value. If there is none, add a minimal `<span>` or `<div>` that does not change the layout.

## Lists of pages (cards)

When a template loops over other pages, mark each card with the page it shows.
The marks inside the card will edit that page's file:

```html
{{ range .Pages }}
<article data-cms-page="{{ .RelPermalink }}">
  <h3 data-cms="title">{{ .Title }}</h3>
</article>
{{ end }}
```

Pages without their own URL (headless) use `data-cms-file="{{ .File.Path }}"` instead of `data-cms-page`.

## What to do

1. For each field in the list below, find the template where it is shown (layouts/, including partials) and add the mark.
2. Do not mark anything that is not in the list.
3. Check that `hugo` builds without errors.
4. At the end, give me a table: field → file:line → marked element.
   Also list any field you could not find or that is computed in an unusual way. Do not make anything up.

## Fields to mark

<!-- Fill this in. Example: -->
- Home page: `title`, `hero.image`, body (`data-cms-body`)
- ... page: `...`
- ... cards on the ... list: `title`, `price`
