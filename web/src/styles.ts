// Our own CSS, scoped to the shadow root. antd injects its styles there too.
export const css = `
:host { all: initial; }
.hi-root { font-family: Inter, system-ui, -apple-system, "Segoe UI", sans-serif; font-size: 14px; color: #1F1F1F; line-height: 1.5; }
.hi-root *, .hi-root *::before, .hi-root *::after { box-sizing: border-box; }
.hi-code { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 12px; overflow-wrap: anywhere; }
.hi-strong { font-weight: 600; color: #111827; }
.hi-muted { color: #6B7280; }
.hi-small { font-size: 12px; }

/* overlay */
.hi-box { position: fixed; pointer-events: none; border-radius: 2px; outline: 1.5px dashed #93B4F5; z-index: 1; }
.hi-box-on { outline: 2px solid #2563EB; background: rgba(37, 99, 235, .04); }
.hi-tag { position: fixed; z-index: 2; pointer-events: none; height: 18px; padding: 0 6px; border-radius: 2px; background: #2563EB; color: #fff;
  font: 500 11px/18px ui-monospace, SFMono-Regular, Menlo, monospace; white-space: nowrap; }

/* panel */
.hi-panel { position: fixed; top: 0; right: 0; bottom: 0; width: 440px; z-index: 10; background: #fff; display: flex; flex-direction: column;
  box-shadow: -12px 0 40px rgba(17, 24, 39, .12); }
.hi-panel-head { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 14px 16px 14px 20px; border-bottom: 1px solid #E5E7EB; }
.hi-panel-title { display: flex; flex-direction: column; gap: 2px; min-width: 0; font-size: 12px; }
.hi-scroll { flex: 1; overflow: auto; }
.hi-center { display: flex; justify-content: center; padding: 48px; }
.hi-alert { margin: 12px 16px 0; }
.hi-group { display: block; width: 100%; text-align: left; padding: 14px 20px 6px; font-size: 11px; font-weight: 600; letter-spacing: .08em;
  text-transform: uppercase; color: #6B7280; background: #F9FAFB; border: 0; border-bottom: 1px solid #E5E7EB; }
.hi-group-btn { cursor: pointer; font-family: inherit; }
.hi-group-btn:hover { color: #111827; }
.hi-panel .ant-collapse-item { border-bottom: 1px solid #E5E7EB; border-radius: 0 !important; }
.hi-panel .ant-collapse-header { padding: 14px 20px !important; align-items: center !important; }
.hi-panel .ant-collapse-content-box { padding: 0 20px 20px !important; }
.hi-sec-focus { background: #EFF6FF; }
.hi-sec-label { display: inline-flex; align-items: center; gap: 8px; }
.hi-keys { display: inline-block; max-width: 200px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; vertical-align: middle; }
.hi-dot { width: 7px; height: 7px; border-radius: 50%; background: #F59E0B; }
.hi-sec-body { display: flex; flex-direction: column; gap: 16px; }
.hi-field { display: flex; flex-direction: column; gap: 6px; }
.hi-label { display: flex; justify-content: space-between; align-items: center; gap: 8px; font: 600 12px ui-monospace, SFMono-Regular, Menlo, monospace; color: #374151; }
.hi-type { margin: 0; font-weight: 400; font-size: 11px; }
.hi-mono, .hi-mono textarea { font-family: ui-monospace, SFMono-Regular, Menlo, monospace !important; font-size: 13px !important; }
.hi-md { display: flex; flex-direction: column; gap: 8px; align-items: stretch; }
.hi-md > .ant-segmented { align-self: flex-start; }
.hi-preview { border: 1px solid #D1D5DB; border-radius: 8px; padding: 10px 14px; max-height: 420px; overflow: auto; font-size: 14px; line-height: 1.6; }
.hi-preview p { margin: 0 0 10px; }
.hi-preview h1, .hi-preview h2, .hi-preview h3 { margin: 12px 0 6px; line-height: 1.25; }
.hi-preview img { max-width: 100%; }
.hi-visual { border: 1px solid #D1D5DB; border-radius: 8px; overflow: hidden; }
.hi-visual:focus-within { border-color: #2563EB; }
.hi-toolbar { display: flex; align-items: center; gap: 2px; padding: 4px; border-bottom: 1px solid #E5E7EB; background: #F9FAFB; }
.hi-toolbar-gap { flex: 1; }
.hi-tool-txt { font-weight: 600; font-size: 12px; }
.hi-visual-body { border: 0; border-radius: 0; }
/* ProseMirror basics (Tiptap's own CSS is not injected in the shadow root) */
.hi-visual .ProseMirror { outline: none; min-height: 120px; white-space: pre-wrap; word-wrap: break-word; }
.hi-visual .ProseMirror ul, .hi-visual .ProseMirror ol { padding-left: 22px; margin: 0 0 10px; }
.hi-visual .ProseMirror blockquote { margin: 0 0 10px; padding-left: 12px; border-left: 3px solid #D1D5DB; color: #4B5563; }
.hi-visual .ProseMirror code { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 12px; background: #F3F4F6; padding: 1px 4px; border-radius: 3px; }
.hi-visual .ProseMirror pre { background: #F3F4F6; padding: 8px 10px; border-radius: 4px; }
.hi-pre { margin: 0; padding: 10px 12px; background: #F9FAFB; border: 1px solid #E5E7EB; border-radius: 8px; font: 12px/1.5 ui-monospace, Menlo, monospace; white-space: pre-wrap; }
.hi-image { display: flex; gap: 12px; align-items: center; }
.hi-thumb { width: 96px; height: 72px; flex: none; border-radius: 8px; background: #F3F4F6; display: flex; align-items: center; justify-content: center; overflow: hidden; border: 1px solid #E5E7EB; }
.hi-obj { display: flex; flex-direction: column; gap: 8px; padding: 10px; border: 1px solid #E5E7EB; border-radius: 8px; background: #fff; }
.hi-obj-field { display: flex; flex-direction: column; gap: 4px; }
.hi-thumb-sm { width: 64px; height: 48px; }
.hi-row .hi-image-side .hi-code { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.hi-thumb img { width: 100%; height: 100%; object-fit: cover; }
.hi-image-side { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
.hi-list { display: flex; flex-direction: column; gap: 8px; align-items: stretch; }
.hi-list > .ant-btn-dashed { align-self: flex-start; }
.hi-row { display: flex; gap: 4px; align-items: flex-start; }
.hi-row-moves { display: flex; flex-direction: column; }
.hi-row-main { flex: 1; min-width: 0; }
.hi-subpage { margin: 12px 16px 0; font-size: 12px; }
.hi-panel-foot { display: flex; justify-content: flex-end; gap: 8px; padding: 12px 20px; border-top: 1px solid #E5E7EB; }

/* picker */
.hi-picker { display: flex; flex-direction: column; gap: 16px; padding: 16px 20px; }
.hi-picker-head { display: flex; align-items: center; gap: 10px; }
.hi-picker-group { display: flex; flex-direction: column; gap: 8px; }
.hi-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
.hi-tile { display: flex; flex-direction: column; gap: 6px; padding: 6px; border: 1px solid #E5E7EB; border-radius: 10px; background: #fff; cursor: pointer;
  font: 11px ui-monospace, Menlo, monospace; color: #374151; text-align: left; overflow: hidden; }
.hi-tile img { width: 100%; height: 64px; object-fit: cover; border-radius: 6px; background: #F3F4F6; }
.hi-tile span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.hi-tile:hover, .hi-tile:focus-visible { border-color: #2563EB; outline: none; }
.hi-tile-on { border-color: #2563EB; box-shadow: 0 0 0 2px #BFDBFE; }

/* bar */
.hi-bar { position: fixed; left: 24px; bottom: 24px; z-index: 20; display: flex; align-items: center; gap: 14px; background: #111827; color: #F9FAFB;
  border-radius: 14px; padding: 8px 8px 8px 18px; box-shadow: 0 12px 32px rgba(17, 24, 39, .3); font-size: 13px; }
.hi-brand { display: flex; align-items: center; gap: 8px; font-weight: 600; }
.hi-led { width: 8px; height: 8px; border-radius: 50%; background: #34D399; }
.hi-led-off { background: #9CA3AF; }
.hi-bar-status { color: #D1D5DB; }
.hi-bar-toggle { display: flex; align-items: center; gap: 8px; color: #D1D5DB; cursor: pointer; }
.hi-files { margin: 0; padding-left: 16px; }
`;
