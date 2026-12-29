// Floating bar: edit mode, unsaved changes (git status) and Save (commit).
import { Button, ConfigProvider, Popover, Switch, theme } from "antd";
import type { Status } from "./api";
import { t } from "./i18n";

interface Props {
  editMode: boolean;
  onEditMode: (on: boolean) => void;
  status: Status | null;
  saving: boolean;
  onSave: () => void;
}

export function Bar({ editMode, onEditMode, status, saving, onSave }: Props) {
  const n = status?.pending.length ?? 0;
  const text = !status ? "" : !status.git ? t("noGit") : n === 0 ? t("noUnsaved") : n === 1 ? t("unsaved1") : t("unsaved", { n });
  return (
    <ConfigProvider theme={{ algorithm: theme.darkAlgorithm }}>
      <div className="hi-bar" role="toolbar" aria-label="hugo-inline">
        <span className="hi-brand"><span className={"hi-led" + (status?.git ? "" : " hi-led-off")} />hugo-inline</span>
        {n > 0 ? (
          <Popover title={t("pendingFiles")} content={<ul className="hi-files">{status!.pending.map((f) => <li key={f}><code>{f}</code></li>)}</ul>}>
            <span className="hi-bar-status" tabIndex={0}>{text}</span>
          </Popover>
        ) : (
          <span className="hi-bar-status">{text}</span>
        )}
        <label className="hi-bar-toggle">
          <Switch size="small" checked={editMode} onChange={onEditMode} />
          {t("editMode")}
        </label>
        <Button type="primary" disabled={!status?.git || n === 0} loading={saving} onClick={onSave}>
          {t("save")}
        </Button>
      </div>
    </ConfigProvider>
  );
}
