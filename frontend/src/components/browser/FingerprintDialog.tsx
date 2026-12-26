import { useCallback, useEffect, useState } from "react";
import { Button, Dialog, Tabs } from "@/components/ui";
import { Browser, formatCallError } from "@/lib/ipc";
import { useEscapeHandler } from "@/lib/shortcuts";
import type { BrowserFingerprintInfoDTO, BrowserRowDTO, Exit, FingerprintCatalogDTO } from "@/mygo";
import { BasicSettings, DeviceFields, DevicePreview } from "./fingerprint/DeviceFields";
import { ExitPanel, InspectionPanel } from "./fingerprint/Diagnostics";
import { NetworkFields, PrivacyFields } from "./fingerprint/PrivacyFields";
import { TemplatePanel } from "./fingerprint/TemplatePanel";
import { useFingerprintDraft, type Settings } from "./fingerprint/useFingerprintDraft";

type Props = {
  targets: Pick<BrowserRowDTO, "id" | "name" | "platform">[];
  onClose: () => void;
};

const sections = [
  { value: "basic", label: "基本" },
  { value: "device", label: "设备与内核" },
  { value: "privacy", label: "隐私" },
  { value: "network", label: "网络" },
  { value: "report", label: "实测" },
  { value: "templates", label: "模板" },
];

export function FingerprintDialog({ targets, onClose }: Props) {
  const batch = targets.length > 1;
  const account = targets[0];
  const [hasDraft, setHasDraft] = useState(!batch);
  const [section, setSection] = useState(batch ? "templates" : "basic");
  const [info, setInfo] = useState<BrowserFingerprintInfoDTO | null>(batch ? { preferences: {} } : null);
  const [catalog, setCatalog] = useState<FingerprintCatalogDTO | null>(null);
  const [catalogError, setCatalogError] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [exit, setExit] = useState<Exit | null>(null);
  const [confirm, setConfirm] = useState(false);
  const draft = useFingerprintDraft(info?.preferences ?? {});
  const system = catalog?.systems.find(item => item.platform === (draft.prefs.platform ?? ""));
  const edition = catalog?.kernels.find(k => draft.prefs.kernelVersion ? k.version === draft.prefs.kernelVersion : k.active);
  const label = (row: Props["targets"][number]) => row.name || row.platform;
  const handleEscapeClose = useCallback(() => {
    if (busy) return;
    if (confirm) setConfirm(false);
    else onClose();
  }, [busy, confirm, onClose]);
  useEscapeHandler("browser-fingerprint-dialog", true, handleEscapeClose, 40);

  useEffect(() => {
    let active = true;
    if (!batch) {
      Browser.getAccountFingerprint(account.id).then(data => {
        if (active) {
          setInfo(data);
          draft.replace(data.preferences);
        }
      }).catch(err => { if (active) setError(formatCallError(err)); });
    }
    Browser.getFingerprintCatalog().then(data => {
      if (active && data) setCatalog(data);
    }).catch(err => { if (active) setCatalogError(formatCallError(err)); });
    return () => { active = false; };
  }, [account.id, batch]);

  function switchSection(next: string) {
    setSection(next);
    setNotice("");
    setError("");
  }

  function apply(next: Settings, text: string) {
    draft.replace(next);
    setHasDraft(true);
    setError("");
    setSection("basic");
    setNotice(text);
  }

  async function perform(action: string, work: () => Promise<void>) {
    if (busy) return;
    setBusy(action);
    setError("");
    setNotice("");
    try {
      await work();
    } catch (err) {
      setConfirm(false);
      setError(formatCallError(err));
    } finally {
      setBusy("");
    }
  }

  function save() {
    if (!info || (!hasDraft && !draft.dirty)) return;
    let next: Settings;
    try {
      next = draft.validated();
    } catch (err) {
      setError(formatCallError(err));
      return;
    }
    void perform("save", async () => {
      if (batch) {
        if (!confirm) {
          setConfirm(true);
          return;
        }
        await Browser.applyAccountFingerprints(targets.map(row => row.id), next);
      } else {
        await Browser.saveAccountFingerprint(account.id, next);
      }
      onClose();
    });
  }

  const catalogUnavailable = !catalog && (
    <p className="text-muted" role="status">{catalogError || "正在读取设备与内核…"}</p>
  );
  return (
    <Dialog
      open
      title={batch ? "批量指纹设置" : "指纹设置"}
      description={batch
        ? `已选 ${targets.length} 个账号 · 每个账号保留独立设备身份，下次启动时生效。`
        : `${label(account)} · 下次启动 Chromium 时生效。`}
      width={650}
      className="h-[550px]"
      bodyClassName="flex flex-col gap-4 overflow-hidden text-xs"
      closeOnBackdrop={!busy && !confirm}
      closeOnEscape={!busy && !confirm}
      onOpenChange={open => { if (!open && !busy) onClose(); }}
      footer={
        <>
          <div className="min-w-0 flex-1 text-xs [overflow-wrap:anywhere]">
            {error ? <p role="alert" className="text-status-danger">{error}</p>
              : notice ? <p role="status" className="text-muted">{notice}</p>
              : !hasDraft && !draft.dirty ? <span className="text-muted">选择模板或编辑设置后即可应用</span>
              : draft.dirty && !confirm ? <span className="text-muted">有未保存的修改</span> : null}
          </div>
          <Button text={confirm ? "返回编辑" : "取消"} size="small" variant="ghost" disabled={!!busy} onClick={handleEscapeClose} />
          <Button text={batch ? (confirm ? "确认应用" : `应用到 ${targets.length} 个账号`) : "保存"} size="small"
            variant="primary" disabled={!info || !!busy || (!hasDraft && !draft.dirty)} busy={busy === "save"} onClick={save} />
        </>
      }
    >
      {!info && !error && <span role="status">正在读取…</span>}
      {info && confirm && (
        <div className="grid min-h-0 gap-3 overflow-y-auto">
          <p className="leading-relaxed">将完整替换以下账号的指纹设置，包含其他筛选条件下已勾选的账号。登录资料和代理不变。</p>
          <DevicePreview draft={draft} system={system} />
          <ul className="tnum max-h-44 overflow-y-auto rounded-[10px] bg-sunken p-3">
            {targets.map(row => <li key={row.id} className="break-words py-0.5">{row.platform} · {label(row)}</li>)}
          </ul>
          {draft.prefs.geolocation === "custom" && <p className="text-status-warn">所选账号将使用相同的自定义定位坐标。</p>}
          {draft.prefs.followExit && <p className="text-status-warn">这些账号每次启动时将连接 api.ip.sb 匹配地区。</p>}
        </div>
      )}
      {info && !confirm && (
        <>
          <Tabs fullWidth aria-label="指纹设置分类" size="small"
            options={sections.filter(s => !batch || s.value !== "report").map(s => ({ ...s, disabled: !!busy }))}
            value={section} onValueChange={switchSection} />
          <fieldset key={section} disabled={!!busy} className="min-h-0 min-w-0 flex-1 overflow-y-auto px-0.5 pb-1">
            {section === "basic" && <BasicSettings draft={draft} device={info.device} system={system} batch={batch} />}
            {section === "device" && (catalog
              ? <DeviceFields catalog={catalog} edition={edition} draft={draft} system={system} />
              : catalogUnavailable)}
            {section === "privacy" && (catalog
              ? <PrivacyFields draft={draft} system={system} edition={edition} />
              : catalogUnavailable)}
            {section === "network" && (
              <div className="grid gap-4">
                <NetworkFields draft={draft} batch={batch} />
                {!batch && <ExitPanel
                  result={exit} busy={busy === "exit"}
                  onCheck={() => void perform("exit", async () => {
                    setExit(null);
                    setExit(await Browser.checkAccountExit(account.id));
                  })}
                  onUse={result => {
                    draft.lang.set(result.language, true);
                    draft.timezone.set(result.timezone, true);
                    draft.update({ followExit: false });
                    switchSection("basic");
                    setNotice("已填入本次地区建议，保存后生效。");
                  }}
                />}
              </div>
            )}
            {section === "report" && !batch && <InspectionPanel report={info.report} busy={busy === "report"} dirty={draft.dirty}
              onInspect={() => void perform("report", async () => {
                const next = await Browser.inspectAccountFingerprint(account.id);
                setInfo({ ...info, device: next.device, report: next.report });
              })} />}
            {section === "templates" && (catalog ? (
              <TemplatePanel
                templates={catalog.templates}
                problem={catalog.templateProblem}
                onUse={t => apply(t.preferences, `已套用「${t.name}」，保存后生效。`)}
                onSave={name => void perform("template", async () => {
                  const templates = await Browser.saveFingerprintTemplate(name, draft.validated());
                  setCatalog({ ...catalog, templates });
                  setNotice("模板已保存到本机。");
                })}
                onRemove={name => void perform("remove", async () => {
                  const templates = await Browser.deleteFingerprintTemplate(name);
                  setCatalog({ ...catalog, templates });
                  setNotice("已删除模板。");
                })}
                onImport={() => void perform("import", async () => {
                  const next = await Browser.importFingerprint();
                  if (next) apply(next, "已导入草稿，保存后生效。");
                })}
                onExport={() => void perform("export", async () => {
                  if (await Browser.exportFingerprint(draft.validated())) setNotice("指纹配置已导出。");
                })}
              />
            ) : catalogUnavailable)}
          </fieldset>
        </>
      )}
    </Dialog>
  );
}
