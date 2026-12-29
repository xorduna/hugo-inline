// Draws a dashed outline over every marked element. Clicking a marked element
// opens it in the panel. The field name shows as a small tag on hover and on
// the section being edited. It never changes the site's layout: everything
// is position: fixed inside our shadow root.
import { useEffect, useRef, useState } from "react";
import { MARK_SELECTOR, markOf, scanMarks, topKey, type Mark } from "./dom";

interface Box extends Mark {
  top: number;
  left: number;
  width: number;
  height: number;
}

const TAG_H = 18;

function measure(): Box[] {
  const boxes: Box[] = [];
  for (const m of scanMarks()) {
    const r = m.el.getBoundingClientRect();
    if (r.width === 0 && r.height === 0) continue;
    if (r.bottom < -40 || r.top > window.innerHeight + 40) continue;
    boxes.push({ ...m, top: r.top, left: r.left, width: r.width, height: r.height });
  }
  return boxes;
}

interface Props {
  activeFile?: string;
  activePath?: string;
  onPick: (file: string, path: string) => void;
  coveredRight?: number; // px covered by the panel on the right; tags stay out of it
}

export function Overlay({ activeFile, activePath, onPick, coveredRight = 0 }: Props) {
  const [boxes, setBoxes] = useState<Box[]>([]);
  const [hover, setHover] = useState<HTMLElement | null>(null);
  const pick = useRef(onPick);
  pick.current = onPick;

  useEffect(() => {
    let raf = 0;
    const schedule = () => {
      if (!raf) raf = requestAnimationFrame(() => { raf = 0; setBoxes(measure()); });
    };
    schedule();
    const ro = new ResizeObserver(schedule);
    ro.observe(document.documentElement);
    ro.observe(document.body);
    const mo = new MutationObserver(schedule);
    mo.observe(document.body, { subtree: true, childList: true, attributes: true, characterData: true });
    window.addEventListener("scroll", schedule, true);
    window.addEventListener("resize", schedule);
    document.addEventListener("load", schedule, true); // images loading

    const markEl = (e: Event) => (e.target as Element | null)?.closest?.(MARK_SELECTOR) as HTMLElement | null;
    const over = (e: MouseEvent) => setHover(markEl(e));
    // Capture phase, so a marked element inside a link opens the panel
    // instead of following the link.
    const click = (e: MouseEvent) => {
      const el = markEl(e);
      const m = el && markOf(el);
      if (!m) return;
      e.preventDefault();
      e.stopPropagation();
      pick.current(m.file, m.path);
    };
    document.addEventListener("mouseover", over);
    document.addEventListener("click", click, true);

    // Marked elements look clickable.
    const style = document.createElement("style");
    style.textContent = `:is(${MARK_SELECTOR}) { cursor: pointer; }`;
    document.head.appendChild(style);

    return () => {
      cancelAnimationFrame(raf);
      ro.disconnect();
      mo.disconnect();
      window.removeEventListener("scroll", schedule, true);
      window.removeEventListener("resize", schedule);
      document.removeEventListener("load", schedule, true);
      document.removeEventListener("mouseover", over);
      document.removeEventListener("click", click, true);
      style.remove();
    };
  }, []);

  const isActive = (b: Box) =>
    b.file === activeFile && activePath !== undefined && topKey(b.path) === topKey(activePath);

  return (
    <div className="hi-overlay">
      {boxes.map((b, i) => {
        const on = isActive(b) || b.el === hover;
        return (
          <div key={i}>
            <div className={"hi-box" + (on ? " hi-box-on" : "")}
              style={{ top: b.top - 4, left: b.left - 4, width: b.width + 8, height: b.height + 8 }} />
            {on && (
              <div className="hi-tag"
                style={{ top: Math.max(4, b.top - 4 - TAG_H), right: Math.max(coveredRight + 4, window.innerWidth - b.left - b.width - 4) }}>
                {b.path}
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}
