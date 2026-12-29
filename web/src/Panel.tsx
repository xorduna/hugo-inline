// The side panel: one panel per content file, every frontmatter field
// grouped in collapsible sections (one per top-level key).
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, App, Button, Collapse, Result, Spin, Tooltip } from "antd";
import { CloseOutlined, DownOutlined, RightOutlined } from "@ant-design/icons";
import { api, ApiError, type Field, type Page, type Value } from "./api";
import { FieldEditor } from "./editors";
import { ImagePicker } from "./ImagePicker";
import { hintsFor, isCurrentPage, topKey, urlOf } from "./dom";
import { t } from "./i18n";
import { loadPanel, patchPanel, savePanel } from "./state";

export interface Focus {
  path: string;
  n: number; // changes on every click so the same path can be focused again
}

interface Props {
  file: string;
  focus?: Focus;
  onClose: () => void;
  onDirtyChange: (dirty: boolean) => void;
  onApplied: () => void;
  onActive: (path: string) => void; // a section was opened or a field focused
}

interface Section {
  key: string;
  group: Field["group"];
  fields: Field[];
}

const GROUPS: Field["group"][] = ["page", "other", "advanced"];
const groupLabel = (g: Field["group"]) =>
  t(g === "page" ? "groupPage" : g === "other" ? "groupOther" : "groupAdvanced");

const same = (a: Value, b: Value) => JSON.stringify(a) === JSON.stringify(b);

export function Panel({ file, focus, onClose, onDirtyChange, onApplied, onActive }: Props) {
  const { message } = App.useApp();
  // State restored after a livereload, if it is for this file.
  const restored = useRef(loadPanel()?.file === file ? loadPanel() : null);
  const [page, setPage] = useState<Page | null>(null);
  const [error, setError] = useState<ApiError | null>(null);
  const [conflict, setConflict] = useState(false);
  const [draft, setDraft] = useState<Record<string, Value>>({});
  const [open, setOpen] = useState<string[]>(restored.current?.open ?? []);
  const [advancedOpen, setAdvancedOpen] = useState(restored.current?.advancedOpen ?? false);
  const [picker, setPicker] = useState<string | null>(restored.current?.picker ?? null);
  const [pickerIndex, setPickerIndex] = useState<number | null>(restored.current?.pickerIndex ?? null);
  const [pickerKey, setPickerKey] = useState<string | null>(restored.current?.pickerKey ?? null);
  const [highlight, setHighlight] = useState<string | null>(null);
  const [previews, setPreviews] = useState<Record<string, string>>({});
  const [applying, setApplying] = useState(false);
  const scrollRef = useRef<HTMLDivElement>(null);
  const hints = useMemo(() => hintsFor(file), [file]);
  // A page listed on the current page (a card): only its fields shown here
  // are edited; the rest is edited on its own page.
  const subpage = useMemo(() => !isCurrentPage(file), [file]);
  const pageUrl = useMemo(() => urlOf(file), [file]);

  const load = useCallback(async () => {
    setError(null);
    setConflict(false);
    try {
      const p = await api.page(file, hints);
      setPage(p);
      setPreviews(p.previews);
      const r = restored.current;
      setDraft(r?.draft && r.etag === p.etag ? r.draft : {});
      restored.current = null;
      if (r) requestAnimationFrame(() => scrollRef.current?.scrollTo(0, r.scrollTop));
    } catch (e) {
      setError(e as ApiError);
    }
  }, [file, hints]);

  useEffect(() => {
    setPage(null);
    load();
  }, [load]);

  // Fields plus the Markdown body, as sections.
  const sections = useMemo(() => {
    if (!page) return [];
    const fields: Field[] = [...page.fields, {
      path: ":body", type: "markdown", value: page.body,
      group: hints.some((h) => h.startsWith(":body")) ? "page" : "other",
    }];
    const out: Section[] = [];
    for (const f of fields) {
      const key = topKey(f.path);
      const s = out.find((x) => x.key === key);
      if (s) s.fields.push(f);
      else out.push({ key, group: f.group, fields: [f] });
    }
    return subpage ? out.filter((s) => s.group === "page") : out;
  }, [page, hints, subpage]);

  const original = useMemo(() => {
    const m: Record<string, Value> = {};
    sections.forEach((s) => s.fields.forEach((f) => (m[f.path] = f.value)));
    return m;
  }, [sections]);

  const dirty = Object.keys(draft).length > 0;
  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty]);

  // Persist what we need to reopen the panel after a livereload.
  useEffect(() => {
    if (!page) return;
    const prev = loadPanel();
    savePanel({
      file, focusPath: focus?.path, open, advancedOpen, picker, pickerIndex, pickerKey, etag: page.etag, draft,
      scrollTop: scrollRef.current?.scrollTop ?? 0,
      applied: prev?.file === file ? prev.applied : false,
    });
  }, [file, page, open, advancedOpen, picker, pickerIndex, pickerKey, draft, focus]);

  // Focus a field: open its section, highlight it and scroll to it.
  useEffect(() => {
    if (!focus || !page) return;
    const key = topKey(focus.path);
    const section = sections.find((s) => s.key === key);
    setPicker(null);
    setOpen((o) => (o.includes(key) ? o : [...o, key]));
    if (section?.group === "advanced") setAdvancedOpen(true);
    setHighlight(key);
    setTimeout(() => {
      const root = scrollRef.current;
      const el = root?.querySelector(`[data-section="${CSS.escape(key)}"]`)?.closest(".ant-collapse-item");
      el?.scrollIntoView({ behavior: "smooth", block: "start" });
      const field = root?.querySelector(`[data-path="${CSS.escape(focus.path)}"] input, [data-path="${CSS.escape(focus.path)}"] textarea`);
      (field as HTMLElement | null)?.focus({ preventScroll: true });
    }, 120);
  }, [focus?.n, page?.file]);

  // The user moved to another section: highlight it here and on the page.
  const activate = (key: string) => {
    setHighlight(key);
    onActive(key);
  };

  const value = (path: string) => (path in draft ? draft[path] : original[path]);
  const change = (path: string, v: Value) =>
    setDraft((d) => {
      const next = { ...d };
      if (same(v, original[path])) delete next[path];
      else next[path] = v;
      return next;
    });

  // The value the picker replaces: the field, an item of an image list, or
  // a key of an item of a list of objects.
  const pickerItem = () => {
    const v = picker ? value(picker) : null;
    if (pickerIndex === null || !Array.isArray(v)) return v;
    const item = v[pickerIndex];
    return pickerKey !== null && item && typeof item === "object" && !Array.isArray(item) ? item[pickerKey] : item;
  };

  const apply = async () => {
    if (!page || !dirty) return;
    setApplying(true);
    // Hugo reloads the page as soon as the file changes, maybe before the
    // response arrives: store the state first so the panel reopens.
    patchPanel({ applied: true, draft: {}, scrollTop: scrollRef.current?.scrollTop ?? 0 });
    try {
      const p = await api.update(file, page.etag, draft, hints);
      setPage(p);
      setDraft({});
      patchPanel({ applied: false, etag: p.etag, draft: {} });
      message.success(t("applied"));
      onApplied();
    } catch (e) {
      patchPanel({ applied: false, draft });
      const err = e as ApiError;
      if (err.status === 409) setConflict(true);
      else message.error(err.message);
    } finally {
      setApplying(false);
    }
  };

  const header = (
    <div className="hi-panel-head">
      <div className="hi-panel-title">
        <span className="hi-muted">{t("editing")}</span>
        <code className="hi-code hi-strong">content/{file}</code>
      </div>
      <Tooltip title={t("close")}>
        <Button type="text" icon={<CloseOutlined />} aria-label={t("close")} onClick={onClose} />
      </Tooltip>
    </div>
  );

  if (error) {
    return (
      <aside className="hi-panel" aria-label="hugo-inline">
        {header}
        <div className="hi-scroll"><Result status="warning" title={t("error")} subTitle={error.message} /></div>
      </aside>
    );
  }

  const sectionItems = (group: Field["group"]) =>
    sections.filter((s) => s.group === group).map((s) => {
      const changed = s.fields.some((f) => f.path in draft);
      const keys = s.fields.map((f) => f.path.slice(s.key.length + 1)).filter(Boolean);
      return {
        key: s.key,
        className: highlight === s.key ? "hi-sec-focus" : undefined,
        label: (
          <span className="hi-sec-label" data-section={s.key}>
            <span className="hi-code hi-strong">{s.key}</span>
            {changed && <span className="hi-dot" />}
          </span>
        ),
        extra: <span className="hi-code hi-muted hi-keys">{keys.length ? keys.join(" · ") : s.fields[0].type}</span>,
        children: (
          <div className="hi-sec-body" onFocusCapture={() => activate(s.key)}>
            {s.fields.map((f) => (
              <FieldEditor key={f.path} field={f} value={value(f.path)} preview={previews[f.path]}
                onChange={(v) => change(f.path, v)} mediaURL={(v) => api.mediaURL(file, v)}
                onPickImage={(i, k) => { setPicker(f.path); setPickerIndex(i ?? null); setPickerKey(k ?? null); }} />
            ))}
          </div>
        ),
      };
    });

  return (
    <aside className="hi-panel" aria-label="hugo-inline">
      {header}
      {conflict && (
        <Alert type="warning" showIcon className="hi-alert" title={t("conflict")}
          action={<Button size="small" onClick={() => { setDraft({}); load(); }}>{t("reload")}</Button>} />
      )}
      {subpage && page && (
        <Alert type="info" className="hi-subpage" title={t("onlyHere")}
          action={pageUrl && <Button size="small" type="link" href={pageUrl}>{t("openPage")}</Button>} />
      )}
      <div className="hi-scroll" ref={scrollRef}
        onScroll={(e) => patchPanel({ scrollTop: (e.target as HTMLElement).scrollTop })}>
        {!page ? (
          <div className="hi-center"><Spin /></div>
        ) : picker ? (
          <ImagePicker file={file} path={picker} current={String(pickerItem() ?? "")}
            onBack={() => setPicker(null)}
            onPick={(v, url) => {
              if (pickerIndex === null) {
                change(picker, v);
                setPreviews((p) => ({ ...p, [picker]: url }));
              } else {
                // An item of an image list; the index past the end adds one.
                const list = [...(Array.isArray(value(picker)) ? (value(picker) as Value[]) : [])];
                const item = list[pickerIndex];
                list[pickerIndex] = pickerKey === null ? v
                  : { ...(item && typeof item === "object" && !Array.isArray(item) ? item : {}), [pickerKey]: v };
                change(picker, list);
              }
              setPicker(null);
            }} />
        ) : (
          GROUPS.map((g) => {
            const items = sectionItems(g);
            if (!items.length) return null;
            const collapsed = g === "advanced" && !advancedOpen;
            return (
              <div key={g}>
                {g === "advanced" ? (
                  <button type="button" className="hi-group hi-group-btn" aria-expanded={!collapsed}
                    onClick={() => setAdvancedOpen(!advancedOpen)}>
                    {groupLabel(g)} {collapsed ? <RightOutlined /> : <DownOutlined />}
                  </button>
                ) : (
                  <div className="hi-group">{groupLabel(g)}</div>
                )}
                {!collapsed && (
                  <Collapse ghost expandIconPlacement="end" activeKey={open}
                    onChange={(k) => {
                      const keys = Array.isArray(k) ? k : [k];
                      const mine = new Set(items.map((i) => i.key));
                      const next = keys.filter((x) => mine.has(x));
                      const opened = next.find((x) => !open.includes(x));
                      if (opened) activate(opened);
                      setOpen([...open.filter((x) => !mine.has(x)), ...next]);
                    }}
                    items={items} />
                )}
              </div>
            );
          })
        )}
      </div>
      <div className="hi-panel-foot">
        <Button disabled={!dirty || applying} onClick={() => setDraft({})}>{t("cancel")}</Button>
        <Button type="primary" disabled={!dirty} loading={applying} onClick={apply}>{t("apply")}</Button>
      </div>
    </aside>
  );
}
