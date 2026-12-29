// Small client for the hugo-inline API.
export const API = "/__cms/api/v1";

export type FieldType =
  | "text" | "textarea" | "markdown" | "number" | "bool" | "date" | "image" | "list" | "readonly"
  | "object"; // item type of a list of objects

export type Value = string | number | boolean | null | Value[] | { [key: string]: Value };

export interface ItemKey {
  key: string;
  type: FieldType;
}

export interface Field {
  path: string;
  type: FieldType;
  itemType?: FieldType;
  keys?: ItemKey[]; // the keys of "object" items, in file order
  value: Value;
  group: "page" | "other" | "advanced";
}

export interface Page {
  file: string;
  etag: string;
  fields: Field[];
  body: string;
  previews: Record<string, string>;
}

export interface Image {
  name: string;
  value: string;
  url: string;
  dir: string;
}

export interface Images {
  bundle: boolean;
  uploadDir: string;
  images: Image[];
}

export interface Status {
  pending: string[];
  git: boolean;
}

export interface Config {
  lang: string;
  gitPush: boolean;
  panel: "overlay" | "push";
}

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(API + path, init);
  const data = await res.json().catch(() => ({ error: res.statusText }));
  if (!res.ok) throw new ApiError(res.status, data.error || res.statusText);
  return data as T;
}

const q = (params: Record<string, string | string[]>) => {
  const s = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    for (const item of Array.isArray(v) ? v : [v]) s.append(k, item);
  }
  return s.toString();
};

export const api = {
  config: () => call<Config>("/config"),
  files: (urls: string[]) => call<{ files: Record<string, string> }>("/files?" + q({ url: urls })).then((r) => r.files),
  page: (file: string, hints: string[]) => call<Page>("/page?" + q({ file, hint: hints })),
  update: (file: string, etag: string, set: Record<string, Value>, hints: string[]) =>
    call<Page>("/page", {
      method: "PUT",
      headers: { "Content-Type": "application/json", "If-Match": etag },
      body: JSON.stringify({ file, set, hints }),
    }),
  images: (file: string, path: string) => call<Images>("/images?" + q({ file, path })),
  uploadURL: (file: string, path: string) => API + "/upload?" + q({ file, path }),
  // Same as the server's mediaURL: remote images are used as they are.
  mediaURL: (file: string, value: string) =>
    /^https?:\/\//.test(value) ? value : API + "/media?" + q({ file, value }),
  status: () => call<Status>("/status"),
  save: () => call<{ commit: string; files: string[]; pushed: boolean }>("/save", { method: "POST" }),
};
