// Picker view inside the panel: upload a new image or pick an existing one.
import { useEffect, useState } from "react";
import { App, Button, Empty, Spin, Typography, Upload } from "antd";
import { ArrowLeftOutlined, InboxOutlined } from "@ant-design/icons";
import { api, type Images } from "./api";
import { t } from "./i18n";

interface Props {
  file: string;
  path: string;
  current: string;
  onPick: (value: string, url: string) => void;
  onBack: () => void;
}

export function ImagePicker({ file, path, current, onPick, onBack }: Props) {
  const { message } = App.useApp();
  const [data, setData] = useState<Images | null>(null);

  useEffect(() => {
    api.images(file, path).then(setData).catch((e) => message.error(e.message));
  }, [file, path]);

  // Group images by folder, keeping the server's order.
  const groups: [string, Images["images"]][] = [];
  for (const img of data?.images ?? []) {
    const g = groups.find(([d]) => d === img.dir);
    if (g) g[1].push(img);
    else groups.push([img.dir, [img]]);
  }

  return (
    <div className="hi-picker">
      <div className="hi-picker-head">
        <Button icon={<ArrowLeftOutlined />} onClick={onBack}>{t("back")}</Button>
        <strong>{t("chooseImage")} · <code className="hi-code">{path}</code></strong>
      </div>

      <Upload.Dragger
        name="file"
        action={api.uploadURL(file, path)}
        accept=".jpg,.jpeg,.png,.webp,image/jpeg,image/png,image/webp"
        multiple={false}
        maxCount={1}
        onChange={(info) => {
          const f = info.file;
          if (f.status === "done" && f.response?.value) onPick(f.response.value, f.response.url);
          if (f.status === "error") message.error(f.response?.error || t("error"));
        }}
      >
        <p className="ant-upload-drag-icon"><InboxOutlined /></p>
        <p className="ant-upload-text">{t("dropHere")}</p>
        <p className="ant-upload-hint">{t("orPick")}</p>
        <p className="ant-upload-hint hi-small">{t("imageTypes")}</p>
      </Upload.Dragger>

      {data && (
        <Typography.Text type="secondary" className="hi-small">
          {t("uploadDir", { dir: data.uploadDir + "/" })}
        </Typography.Text>
      )}

      <strong>{t("existing")}</strong>
      {!data ? (
        <Spin />
      ) : data.images.length === 0 ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} />
      ) : (
        groups.map(([dir, imgs]) => (
          <div key={dir} className="hi-picker-group">
            <code className="hi-code hi-muted">{dir}/</code>
            <div className="hi-grid">
              {imgs.map((img) => (
                <button key={img.value} type="button" title={img.value}
                  className={"hi-tile" + (img.value === current ? " hi-tile-on" : "")}
                  onClick={() => onPick(img.value, img.url)}>
                  <img src={img.url} alt="" loading="lazy" />
                  <span>{img.name}</span>
                </button>
              ))}
            </div>
          </div>
        ))
      )}
    </div>
  );
}
