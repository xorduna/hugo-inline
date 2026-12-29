// Reads the marks the site's templates put on editable elements:
//
//   <h1 data-cms="title">                 a frontmatter field (dotted path: hero.image)
//   <div data-cms="about:markdown">        a field with a forced type (rarely needed)
//   <div data-cms-body>                    the Markdown body
//   <article data-cms-page="/tours/x/">    marks inside belong to that page (cards)
//   <figure data-cms-file="testimonials/a.md">  same, for pages without a URL
//
// Marks outside any data-cms-page/file belong to the page being viewed.
import { api } from "./api";

export interface Mark {
  el: HTMLElement;
  file: string;
  path: string;
  type?: string;
}

export const MARK_SELECTOR = "[data-cms],[data-cms-body]";

// Page URL path → content file, from the server (hugo list all).
let files: Record<string, string> = {};

const urlPath = (u: string) => {
  try {
    return decodeURIComponent(new URL(u, location.href).pathname);
  } catch {
    return u;
  }
};

// Loads the content files of the current page and of every data-cms-page.
export async function loadFiles() {
  const urls = new Set([urlPath(location.href)]);
  document.querySelectorAll<HTMLElement>("[data-cms-page]").forEach((el) => urls.add(urlPath(el.dataset.cmsPage!)));
  files = await api.files([...urls]);
}

export const currentFile = () => files[urlPath(location.href)];

// The URL of a file's page, if it has one.
export const urlOf = (file: string) => Object.keys(files).find((u) => files[u] === file);

// Whether the file is the page being viewed (not a page listed on it).
export const isCurrentPage = (file: string) => file === currentFile();

// Rendered Markdown contains block elements; a plain string does not.
const BLOCKS = "p, ul, ol, h1, h2, h3, h4, h5, h6, blockquote, pre, table";

export function markOf(el: HTMLElement): Mark | null {
  let path: string;
  let type: string | undefined;
  if (el.hasAttribute("data-cms-body")) {
    path = ":body";
    type = "markdown";
  } else {
    const raw = (el.dataset.cms || "").trim();
    if (!raw) return null;
    const i = raw.indexOf(":");
    path = i > 0 ? raw.slice(0, i) : raw;
    type = i > 0 ? raw.slice(i + 1) : el.querySelector(BLOCKS) ? "markdown" : undefined;
  }
  const scope = el.closest<HTMLElement>("[data-cms-file],[data-cms-page]");
  const file = scope?.dataset.cmsFile
    || files[urlPath(scope?.dataset.cmsPage ?? location.href)];
  return file ? { el, file, path, type } : null;
}

export function scanMarks(): Mark[] {
  const marks: Mark[] = [];
  document.querySelectorAll<HTMLElement>(MARK_SELECTOR).forEach((el) => {
    const m = markOf(el);
    if (m) marks.push(m);
  });
  return marks;
}

// Hints for the API: every path marked for a file, with its type if known.
export function hintsFor(file: string): string[] {
  const out = new Set<string>();
  for (const m of scanMarks()) {
    if (m.file === file) out.add(m.type ? `${m.path}:${m.type}` : m.path);
  }
  return [...out];
}

export const topKey = (path: string) => (path === ":body" ? path : path.split(".")[0]);
