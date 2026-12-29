// Markdown editor with three tabs: rendered preview, visual (WYSIWYG, Tiptap)
// and raw Markdown. The value is always Markdown.
import { useEffect, useRef, useState } from "react";
import { Button, Input, Segmented, Tooltip } from "antd";
import {
  BoldOutlined, ItalicOutlined, OrderedListOutlined, RedoOutlined, UndoOutlined, UnorderedListOutlined,
} from "@ant-design/icons";
import { EditorContent, useEditor, useEditorState } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import { Markdown } from "@tiptap/markdown";
import { marked } from "marked";
import type { Value } from "./api";
import { t } from "./i18n";

type Tab = "rendered" | "visual" | "raw";

interface Props {
  id?: string;
  value: string;
  onChange: (v: Value) => void;
}

export function MarkdownEditor({ id, value, onChange }: Props) {
  const [tab, setTab] = useState<Tab>("visual");
  return (
    <div className="hi-md">
      <Segmented size="small" value={tab} onChange={(v) => setTab(v as Tab)}
        options={[
          { label: t("mdRendered"), value: "rendered" },
          { label: t("mdVisual"), value: "visual" },
          { label: t("mdRaw"), value: "raw" },
        ]} />
      {tab === "rendered" && (
        <div className="hi-preview" dangerouslySetInnerHTML={{ __html: marked.parse(value, { async: false }) as string }} />
      )}
      {tab === "visual" && <VisualEditor value={value} onChange={onChange} />}
      {tab === "raw" && (
        <Input.TextArea id={id} className="hi-mono" value={value} autoSize={{ minRows: 6, maxRows: 24 }}
          onChange={(e) => onChange(e.target.value)} />
      )}
    </div>
  );
}

function VisualEditor({ value, onChange }: { value: string; onChange: (v: Value) => void }) {
  // Last Markdown we produced, to tell our own updates from outside ones.
  const last = useRef(value);
  const editor = useEditor({
    extensions: [StarterKit, Markdown],
    content: value,
    contentType: "markdown",
    injectCSS: false, // the editor lives in our shadow root; its CSS is in styles.ts
    onUpdate: ({ editor }) => {
      let md = editor.getMarkdown();
      if (value.endsWith("\n") && !md.endsWith("\n")) md += "\n";
      last.current = md;
      onChange(md);
    },
  });

  // Outside changes (Cancel, a reload) replace the content.
  useEffect(() => {
    if (editor && value !== last.current) {
      last.current = value;
      editor.commands.setContent(value, { contentType: "markdown", emitUpdate: false });
    }
  }, [editor, value]);

  const state = useEditorState({
    editor,
    selector: ({ editor: e }) => ({
      bold: e.isActive("bold"),
      italic: e.isActive("italic"),
      h2: e.isActive("heading", { level: 2 }),
      h3: e.isActive("heading", { level: 3 }),
      bullets: e.isActive("bulletList"),
      numbers: e.isActive("orderedList"),
      quote: e.isActive("blockquote"),
      undo: e.can().undo(),
      redo: e.can().redo(),
    }),
  });
  if (!editor || !state) return null;

  const tool = (title: string, icon: React.ReactNode, on: boolean, run: () => void, disabled = false) => (
    <Tooltip title={title}>
      <Button size="small" type={on ? "primary" : "text"} icon={icon} aria-label={title} aria-pressed={on}
        disabled={disabled} onMouseDown={(e) => e.preventDefault()} onClick={run} />
    </Tooltip>
  );
  const chain = () => editor.chain().focus();

  return (
    <div className="hi-visual">
      <div className="hi-toolbar">
        {tool(t("mdBold"), <BoldOutlined />, state.bold, () => chain().toggleBold().run())}
        {tool(t("mdItalic"), <ItalicOutlined />, state.italic, () => chain().toggleItalic().run())}
        {tool(t("mdH2"), <span className="hi-tool-txt">H2</span>, state.h2, () => chain().toggleHeading({ level: 2 }).run())}
        {tool(t("mdH3"), <span className="hi-tool-txt">H3</span>, state.h3, () => chain().toggleHeading({ level: 3 }).run())}
        {tool(t("mdBullets"), <UnorderedListOutlined />, state.bullets, () => chain().toggleBulletList().run())}
        {tool(t("mdNumbers"), <OrderedListOutlined />, state.numbers, () => chain().toggleOrderedList().run())}
        {tool(t("mdQuote"), <span className="hi-tool-txt">“</span>, state.quote, () => chain().toggleBlockquote().run())}
        <span className="hi-toolbar-gap" />
        {tool(t("mdUndo"), <UndoOutlined />, false, () => chain().undo().run(), !state.undo)}
        {tool(t("mdRedo"), <RedoOutlined />, false, () => chain().redo().run(), !state.redo)}
      </div>
      <EditorContent editor={editor} className="hi-preview hi-visual-body" />
    </div>
  );
}
