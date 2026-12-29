// One editor per field type.
import { useState } from "react";
import { Button, Checkbox, Input, InputNumber, Segmented, Space, Tag, Typography } from "antd";
import { ArrowDownOutlined, ArrowUpOutlined, DeleteOutlined, PictureOutlined } from "@ant-design/icons";
import type { Field, FieldType, Value } from "./api";
import { t } from "./i18n";
import { MarkdownEditor } from "./MarkdownEditor";

interface EditorProps {
  field: Field;
  value: Value;
  preview?: string;
  onChange: (v: Value) => void;
  onPickImage: () => void;
}

export function FieldEditor({ field, value, preview, onChange, onPickImage }: EditorProps) {
  const id = "hi-f-" + field.path.replace(/[^\w-]/g, "_");
  return (
    <div className="hi-field" data-path={field.path}>
      <label className="hi-label" htmlFor={id}>
        <span>{field.path}</span>
        <Tag variant="filled" className="hi-type">
          {field.type === "list" ? `list · ${field.itemType}` : field.type}
        </Tag>
      </label>
      <Editor id={id} type={field.type} itemType={field.itemType} value={value} preview={preview}
        onChange={onChange} onPickImage={onPickImage} />
    </div>
  );
}

interface InnerProps {
  id?: string;
  type: FieldType;
  itemType?: FieldType;
  value: Value;
  preview?: string;
  onChange: (v: Value) => void;
  onPickImage?: () => void;
}

function Editor({ id, type, itemType, value, preview, onChange, onPickImage }: InnerProps) {
  const str = value === null || value === undefined ? "" : String(value);
  switch (type) {
    case "textarea":
      return <Input.TextArea id={id} value={str} autoSize={{ minRows: 2, maxRows: 14 }} onChange={(e) => onChange(e.target.value)} />;
    case "markdown":
      return <MarkdownEditor id={id} value={str} onChange={onChange} />;
    case "number":
      return (
        <InputNumber id={id} style={{ width: "100%" }} value={typeof value === "number" ? value : null}
          onChange={(v) => onChange(v === null || v === undefined ? null : Number(v))} />
      );
    case "bool":
      return <Checkbox id={id} checked={value === true} onChange={(e) => onChange(e.target.checked)}>{String(value === true)}</Checkbox>;
    case "date":
      return <DateEditor id={id} value={str} onChange={onChange} />;
    case "image":
      return <ImageEditor value={str} preview={preview} onChange={onChange} onPick={onPickImage!} />;
    case "list":
      return <ListEditor itemType={itemType || "text"} value={Array.isArray(value) ? value : []} onChange={onChange} />;
    case "readonly":
      return (
        <div>
          <pre className="hi-pre">{str}</pre>
          <Typography.Text type="secondary" className="hi-small">{t("readonly")}</Typography.Text>
        </div>
      );
    default:
      return <Input id={id} value={str} onChange={(e) => onChange(e.target.value)} />;
  }
}

// Dates keep their original format: only the date and hh:mm parts are edited,
// seconds and time zone are kept as they were.
const DATE_RE = /^(\d{4}-\d{2}-\d{2})(?:([Tt ])(\d{2}:\d{2})(:\d{2}(?:\.\d+)?)?(.*))?$/;

function DateEditor({ id, value, onChange }: { id?: string; value: string; onChange: (v: Value) => void }) {
  const m = DATE_RE.exec(value);
  if (!m) return <Input id={id} value={value} placeholder="YYYY-MM-DD" onChange={(e) => onChange(e.target.value)} />;
  const [, date, sep, hm, sec = "", tz = ""] = m;
  return (
    <Space.Compact style={{ width: "100%" }}>
      <Input id={id} type="date" aria-label={t("date")} value={date}
        onChange={(e) => e.target.value && onChange(e.target.value + (sep ? sep + hm + sec + tz : ""))} />
      {sep && (
        <Input type="time" aria-label={t("time")} value={hm}
          onChange={(e) => e.target.value && onChange(date + sep + e.target.value + sec + tz)} />
      )}
      {tz && <Input value={tz} disabled style={{ maxWidth: 90 }} />}
    </Space.Compact>
  );
}

function ImageEditor({ value, preview, onChange, onPick }: { value: string; preview?: string; onChange: (v: Value) => void; onPick: () => void }) {
  return (
    <div className="hi-image">
      <div className="hi-thumb">
        {value && preview ? <img src={preview} alt="" /> : <PictureOutlined style={{ fontSize: 22, color: "#9CA3AF" }} />}
      </div>
      <div className="hi-image-side">
        <code className="hi-code">{value || t("noImage")}</code>
        <Space>
          <Button size="small" onClick={onPick}>{t("change")}</Button>
          <Button size="small" disabled={!value} onClick={() => onChange("")}>{t("clear")}</Button>
        </Space>
      </div>
    </div>
  );
}

function ListEditor({ itemType, value, onChange }: { itemType: FieldType; value: Value[]; onChange: (v: Value) => void }) {
  const set = (i: number, v: Value) => onChange(value.map((x, j) => (j === i ? v : x)));
  const move = (i: number, d: number) => {
    const next = [...value];
    [next[i], next[i + d]] = [next[i + d], next[i]];
    onChange(next);
  };
  const empty: Value = itemType === "number" ? 0 : "";
  return (
    <div className="hi-list">
      {value.map((item, i) => (
        <div className="hi-row" key={i}>
          <div className="hi-row-moves">
            <Button size="small" type="text" icon={<ArrowUpOutlined />} aria-label={t("moveUp")} disabled={i === 0} onClick={() => move(i, -1)} />
            <Button size="small" type="text" icon={<ArrowDownOutlined />} aria-label={t("moveDown")} disabled={i === value.length - 1} onClick={() => move(i, 1)} />
          </div>
          <div className="hi-row-main">
            {itemType === "number" ? (
              <InputNumber style={{ width: "100%" }} value={typeof item === "number" ? item : null} onChange={(v) => set(i, v === null ? 0 : Number(v))} />
            ) : itemType === "textarea" ? (
              <Input.TextArea value={String(item ?? "")} autoSize={{ minRows: 1, maxRows: 8 }} onChange={(e) => set(i, e.target.value)} />
            ) : (
              <Input value={String(item ?? "")} onChange={(e) => set(i, e.target.value)} />
            )}
          </div>
          <Button size="small" type="text" danger icon={<DeleteOutlined />} aria-label={t("remove")}
            onClick={() => onChange(value.filter((_, j) => j !== i))} />
        </div>
      ))}
      <Button size="small" type="dashed" onClick={() => onChange([...value, empty])}>{t("add")}</Button>
    </div>
  );
}
