import { useEffect, useRef, useState } from "react";
import { Download, EllipsisVertical, History, House, LoaderCircle, Redo2, Undo2, X } from "lucide-react";
import { BrandLogo } from "@/components/primitives";
import { Dialog } from "@/components/ui";
import { LABELS, type Tool } from "@/lib/batch";
import { Core, ImageEdit, invokeIpc } from "@/lib/ipc";
import { useEscapeHandler } from "@/lib/shortcuts";
import { getLastWorkbenchTab, goTab, type ImageEditStateDTO } from "@/store";
import { editRefresh, Segment } from "./BatchControls";

export function BatchHeader({
  st,
  active,
  commerce,
  onMode,
  onOpenRecipe,
  onSave,
  onSettings,
  onHistory,
  onReset,
  onClear,
  onOpenTool,
  onRecords,
}: {
  st: ImageEditStateDTO;
  active: Tool[];
  commerce: boolean;
  onMode: (commerce: boolean) => void;
  onOpenRecipe: () => void;
  onSave: () => void;
  onSettings: () => void;
  onHistory: (redo: boolean) => void;
  onReset: (id: Tool) => void;
  onClear: () => void;
  onOpenTool: (id: Tool) => void;
  onRecords: () => void;
}) {
  const [open, setOpen] = useState(false);
  const menu = useRef<HTMLDivElement>(null);
  useEscapeHandler("batch-changes", open, () => setOpen(false), 20);
  useEffect(() => {
    if (!active.length || commerce) setOpen(false);
  }, [active.length, commerce]);
  useEffect(() => {
    if (!open) return;
    const close = (e: PointerEvent) => {
      if (!menu.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("pointerdown", close);
    return () => document.removeEventListener("pointerdown", close);
  }, [open]);
  return (
    <header className="batch-header app-drag-region">
      <div className="batch-header-start">
        <div className="batch-brand">
          <BrandLogo size={20} />
          <strong>图来批处理</strong>
        </div>
        <button
          className="batch-icon batch-home app-no-drag"
          title="返回工作台"
          aria-label="返回工作台"
          onClick={() => void goTab(getLastWorkbenchTab())}
        >
          <House size={16} />
        </button>
        <div className="app-no-drag">
          <Segment
            values={["基础编辑", "电商改图"]}
            selected={+commerce}
            onChange={(i) => onMode(!!i)}
          />
        </div>
      </div>
      {!commerce && (
        <div className="batch-header-center app-no-drag">
          <div className="relative" ref={menu}>
            <button
              className="batch-btn"
              disabled={!active.length}
              aria-expanded={open}
              onClick={() => setOpen(!open)}
            >
              已选功能{active.length > 0 && <span className="tnum">{active.length}</span>}
            </button>
            {open && (
              <div className="batch-actions-pop">
                {active.map((id) => (
                  <div className="batch-row" key={id}>
                    <button
                      className="flex-1 truncate text-left"
                      onClick={() => {
                        onOpenTool(id);
                        setOpen(false);
                      }}
                    >
                      {LABELS[id]}
                    </button>
                    <button
                      aria-label={"移除" + LABELS[id]}
                      className="batch-icon"
                      onClick={() => onReset(id)}
                    >
                      <X />
                    </button>
                  </div>
                ))}
                <button
                  className="batch-link"
                  onClick={() => {
                    setOpen(false);
                    onClear();
                  }}
                >
                  重置全部功能
                </button>
              </div>
            )}
          </div>
          <button
            className="batch-icon"
            data-testid="batch-undo"
            aria-label="撤销"
            title="撤销"
            disabled={!st.canUndo}
            onClick={() => onHistory(false)}
          >
            <Undo2 />
          </button>
          <i />
          <button
            className="batch-icon"
            data-testid="batch-redo"
            aria-label="重做"
            title="重做"
            disabled={!st.canRedo}
            onClick={() => onHistory(true)}
          >
            <Redo2 />
          </button>
        </div>
      )}
      <div className="batch-header-end app-no-drag">
        {commerce || st.commerce?.running || st.commerce?.records.length ? (
          <button
            className="batch-btn tnum batch-records"
            aria-label="生成记录"
            title={st.commerce?.running ? `生成记录 ${st.commerce.done}/${st.commerce.total}` : "生成记录"}
            onClick={onRecords}
          >
            {st.commerce?.running ? (
              <LoaderCircle className="animate-spin" size={16} />
            ) : (
              <History size={16} />
            )}
            {st.commerce?.running ? (
              <span className={commerce ? undefined : "batch-record-progress"}>
                {st.commerce.done}/{st.commerce.total}
              </span>
            ) : commerce ? "生成记录" : null}
          </button>
        ) : null}
        {!commerce && (
          <>
            <button
              className="batch-btn batch-save-recipe"
              disabled={!active.length}
              onClick={onOpenRecipe}
            >
              存为配方
            </button>
            <div className="batch-save-group">
              {st.running ? (
                <button
                  className="tnum"
                  onClick={() => void invokeIpc(() => ImageEdit.editCancelBatch(), editRefresh)}
                >
                  停止 {st.progressDone}/{st.progressTotal}
                </button>
              ) : (
                <button
                  className="tnum"
                  data-testid="batch-save"
                  disabled={!st.files.length}
                  onClick={onSave}
                >
                  <Download size={15} />
                  {st.pickedCount ? "保存所选 " + st.pickedCount : "保存全部"}
                </button>
              )}
              <button
                className="batch-more"
                title="保存设置"
                aria-label="保存设置"
                disabled={st.running}
                onClick={onSettings}
              >
                <EllipsisVertical size={15} />
              </button>
            </div>
          </>
        )}
      </div>
    </header>
  );
}

export function SaveDialog({
  st,
  onSave,
  onClose,
}: {
  st: ImageEditStateDTO;
  onSave: () => void;
  onClose: () => void;
}) {
  const [mode, setMode] = useState(st.save?.mode || "custom");
  const [subfolder, setSubfolder] = useState(!!st.save?.subfolder);
  const [dir, setDir] = useState(st.outDir);
  const [suffix, setSuffix] = useState(st.suffix);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const overwrite = mode === "overwrite";
  const blocked =
    overwrite && (st.tools?.rename || (st.formatEnabled && st.format && st.format !== "original"));
  useEscapeHandler("batch-save", true, onClose, 40);
  async function apply(saveNow: boolean) {
    if (busy) return;
    setBusy(true);
    setError("");
    const ok = await invokeIpc(
      () =>
        ImageEdit.editSetSave(
          { mode, subfolder: !overwrite && subfolder },
          dir,
          overwrite ? "" : suffix,
        ),
      { after: editRefresh.after, onError: setError },
    );
    setBusy(false);
    if (ok) {
      onClose();
      if (saveNow) onSave();
    }
  }
  const invalid = busy || !!blocked || (mode === "custom" && !dir.trim());
  return (
    <Dialog
      open
      title="保存设置"
      data-testid="batch-save-settings"
      width={460}
      onOpenChange={(v) => {
        if (!v) onClose();
      }}
      footer={
        <div className="batch-modal flex justify-end gap-2">
          <button className="batch-btn" disabled={invalid} onClick={() => void apply(false)}>
            应用设置
          </button>
          <button
            className="batch-btn primary"
            disabled={invalid || !st.files.length}
            onClick={() => void apply(true)}
          >
            确认并保存
          </button>
        </div>
      }
    >
      <div className="batch-modal batch-stack">
        <h3>保存路径</h3>
        <div className="batch-save-modes">
          {[
            ["custom", "自定义"],
            ["desktop", "桌面"],
            ["overwrite", "覆盖原图"],
            ["copy", "在原文件夹保存副本"],
          ].map(([value, title]) => (
            <label key={value} className="batch-radio">
              <input
                type="radio"
                name="save"
                checked={mode === value}
                onChange={() => {
                  setMode(value);
                  setError("");
                }}
              />
              {title}
            </label>
          ))}
        </div>
        {mode === "custom" && (
          <div className="batch-row">
            <input
              className="batch-input"
              readOnly
              aria-label="保存目录"
              placeholder="请选择文件夹"
              value={dir}
              title={dir}
            />
            {dir && (
              <button
                className="batch-link shrink-0"
                onClick={() => void invokeIpc(() => Core.openPath(dir), { toastOnError: true })}
              >
                打开
              </button>
            )}
            <button
              className="batch-btn shrink-0"
              onClick={() =>
                void invokeIpc(
                  async () => {
                    const [folder] = await ImageEdit.editPickAssets("directory");
                    if (folder) setDir(folder.path);
                  },
                  { onError: setError },
                )
              }
            >
              更改
            </button>
          </div>
        )}
        {!overwrite ? (
          <>
            <label className="batch-radio">
              <input
                type="checkbox"
                checked={subfolder}
                onChange={(e) => setSubfolder(e.currentTarget.checked)}
              />
              新建子文件夹保存
            </label>
            <label className="batch-row">
              <span className="shrink-0">文件名后缀</span>
              <input
                value={suffix}
                className="batch-input"
                placeholder="可留空"
                onChange={(e) => setSuffix(e.currentTarget.value)}
              />
            </label>
            <p className="batch-hint">重名时自动添加序号。</p>
          </>
        ) : (
          <p className="batch-error">
            {blocked
              ? "请先关闭格式转换和重命名，或选择存为副本。"
              : "覆盖原图后无法撤销。每次保存前会再次确认。"}
          </p>
        )}
        {error && (
          <p role="alert" className="batch-error">
            {error}
          </p>
        )}
      </div>
    </Dialog>
  );
}
