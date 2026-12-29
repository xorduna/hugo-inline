// What survives a livereload: edit mode (localStorage) and the open panel
// (sessionStorage).
import type { Value } from "./api";

export interface PanelState {
  file: string;
  focusPath?: string;
  open: string[];
  advancedOpen: boolean;
  scrollTop: number;
  picker?: string | null;
  pickerIndex?: number | null; // item of an image list, or null for the whole field
  pickerKey?: string | null; // key of that item, for a list of objects
  etag?: string;
  draft?: Record<string, Value>;
  applied?: boolean;
}

const PANEL = "hugo-inline:panel";
const EDIT = "hugo-inline:edit";

export function loadPanel(): PanelState | null {
  try {
    return JSON.parse(sessionStorage.getItem(PANEL) || "null");
  } catch {
    return null;
  }
}

export function savePanel(s: PanelState | null) {
  if (s) sessionStorage.setItem(PANEL, JSON.stringify(s));
  else sessionStorage.removeItem(PANEL);
}

export function patchPanel(p: Partial<PanelState>) {
  const s = loadPanel();
  if (s) savePanel({ ...s, ...p });
}

export function loadEditMode(): boolean {
  return localStorage.getItem(EDIT) !== "off";
}

export function saveEditMode(on: boolean) {
  localStorage.setItem(EDIT, on ? "on" : "off");
}
