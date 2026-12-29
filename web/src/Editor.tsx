// Root component: overlay, panel and bar.
import { useCallback, useEffect, useRef, useState } from "react";
import { App } from "antd";
import { api, type Status } from "./api";
import { Bar } from "./Bar";
import { Overlay } from "./Overlay";
import { Panel, type Focus } from "./Panel";
import { scanMarks, topKey } from "./dom";
import { t } from "./i18n";
import { loadEditMode, loadPanel, patchPanel, saveEditMode, savePanel } from "./state";

const PANEL_WIDTH = 440;

// push: the page shrinks to make room for the panel instead of being covered.
export function Editor({ push }: { push: boolean }) {
  const { message, modal } = App.useApp();
  const [editMode, setEditMode] = useState(loadEditMode);
  const [panel, setPanel] = useState<{ file: string; focus?: Focus } | null>(() => {
    const s = loadPanel();
    return s ? { file: s.file, focus: s.focusPath ? { path: s.focusPath, n: 0 } : undefined } : null;
  });
  // Section the user is working on in the panel; outlined on the page.
  const [active, setActive] = useState<string | undefined>();
  const [status, setStatus] = useState<Status | null>(null);
  const [saving, setSaving] = useState(false);
  const dirty = useRef(false);

  const refresh = useCallback(() => {
    api.status().then(setStatus).catch(() => setStatus(null));
  }, []);

  useEffect(() => {
    refresh();
    const id = setInterval(refresh, 5000);
    const s = loadPanel();
    if (s?.applied) {
      message.success(t("applied"));
      patchPanel({ applied: false });
    }
    return () => clearInterval(id);
  }, []);

  // In push mode, reserve space for the panel so it does not cover the page.
  useEffect(() => {
    if (!panel || !push) return;
    const body = document.body;
    const prev = body.style.marginRight;
    body.style.marginRight = PANEL_WIDTH + "px";
    return () => { body.style.marginRight = prev; };
  }, [!!panel, push]);

  const confirmDiscard = (file: string, then: () => void) => {
    if (!dirty.current) return then();
    modal.confirm({
      title: t("discardTitle"),
      content: t("discardText", { file }),
      okText: t("discard"),
      okButtonProps: { danger: true },
      cancelText: t("keepEditing"),
      onOk: then,
    });
  };

  const close = () => confirmDiscard(panel?.file ?? "", () => {
    dirty.current = false;
    savePanel(null);
    setPanel(null);
    setActive(undefined);
  });

  // The panel moved to another section: show it on the page.
  const activate = (path: string) => {
    setActive(path);
    const el = scanMarks().find((m) => m.file === panel?.file && topKey(m.path) === topKey(path))?.el;
    const r = el?.getBoundingClientRect();
    if (el && r && (r.top < 0 || r.bottom > window.innerHeight - 60)) el.scrollIntoView({ behavior: "smooth", block: "center" });
  };

  const pick = (file: string, path: string) => {
    const focus = { path, n: Date.now() };
    setActive(undefined);
    if (panel && panel.file !== file) {
      confirmDiscard(panel.file, () => {
        dirty.current = false;
        savePanel(null);
        setPanel({ file, focus });
      });
    } else {
      setPanel({ file, focus });
    }
  };

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && panel && !document.querySelector("hugo-inline")?.shadowRoot?.querySelector(".ant-modal")) close();
      // Cmd/Alt + Left/Right is history back/forward when the focus is not in a
      // text field (e.g. after clicking a section header). With the panel open
      // that would leave the page, so block it; in a field it still moves the caret.
      if (panel && (e.metaKey || e.altKey) && (e.key === "ArrowLeft" || e.key === "ArrowRight")) {
        const el = e.composedPath()[0] as HTMLElement | undefined;
        const editable = el && (el.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName));
        if (!editable) e.preventDefault();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const save = async () => {
    setSaving(true);
    try {
      const r = await api.save();
      message.success(t(r.pushed ? "savedPushed" : "saved", { commit: r.commit }));
    } catch (e) {
      message.error((e as Error).message);
    } finally {
      setSaving(false);
      refresh();
    }
  };

  return (
    <>
      {editMode && <Overlay activeFile={panel?.file} activePath={active ?? panel?.focus?.path} onPick={pick}
        coveredRight={panel && !push ? PANEL_WIDTH : 0} />}
      {panel && (
        <Panel key={panel.file} file={panel.file} focus={panel.focus} onClose={close}
          onDirtyChange={(d) => { dirty.current = d; }} onApplied={refresh} onActive={activate} />
      )}
      <Bar editMode={editMode} status={status} saving={saving} onSave={save}
        onEditMode={(on) => { setEditMode(on); saveEditMode(on); }} />
    </>
  );
}
