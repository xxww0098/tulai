import { useCallback, useMemo, useRef, useState } from "react";
import { BentoCard, FormRow, InsetPillRow, StatusBadge } from "@/components/primitives";
import { Button, Checkbox, Icon, Progress, Select } from "@/components/ui";
import { cn } from "@/lib/cn";
import { Core, invokeIpc } from "@/lib/ipc";
import { describeUpdateProgress } from "@/lib/updateProgress";
import type { SettingsStateDTO, UpdateStateDTO } from "@/store";
import { SyncedSettingInput, type FlushRegistrar } from "./SyncedSettingInput";

// Matches `internal/update/policy.go` (`MirrorSetting`): "" = auto multi-source race, "off" = GitHub direct, or custom prefix(es)
const BASE_UPDATE_MIRRORS = [
  { value: "", label: "自动（多源测速择优）" },
  { value: "https://edgeone.gh-proxy.org/", label: "EdgeOne 加速 (gh-proxy.org)" },
  { value: "https://cdn.gh-proxy.org/", label: "CDN 加速 (gh-proxy.org)" },
  { value: "https://gh-proxy.org/", label: "镜像加速 (gh-proxy.org)" },
  { value: "https://ghfast.top/", label: "镜像加速 (ghfast.top)" },
  { value: "https://gh-proxy.com/", label: "镜像加速 (gh-proxy.com)" },
  { value: "https://ghproxy.net/", label: "镜像加速 (ghproxy.net)" },
  { value: "off", label: "仅 GitHub 直连" },
];
const CUSTOM_MIRROR_SENTINEL = "__custom__";

export function AboutUpdateTab({
  st,
  upd,
  commitSetting,
  registerFlush,
}: {
  st: SettingsStateDTO;
  upd: UpdateStateDTO;
  commitSetting: (field: string, value: string) => void;
  registerFlush: FlushRegistrar;
}) {
  const rawUpdateMirror = (st.updateMirror || "").trim();
  const matchedPresetMirror = useMemo(() => {
    if (!rawUpdateMirror) return "";
    const norm = rawUpdateMirror.replace(/\/+$/, "").toLowerCase();
    const match = BASE_UPDATE_MIRRORS.find(
      (o) => o.value !== "" && o.value.replace(/\/+$/, "").toLowerCase() === norm,
    );
    return match ? match.value : null;
  }, [rawUpdateMirror]);

  const [customMirrorDraft, setCustomMirrorDraft] = useState(false);
  const customMirrorActive = customMirrorDraft || matchedPresetMirror === null;
  const customMirrorActiveRef = useRef(customMirrorActive);
  customMirrorActiveRef.current = customMirrorActive;

  const updateMirrorOptions = useMemo(
    () => [...BASE_UPDATE_MIRRORS, { value: CUSTOM_MIRROR_SENTINEL, label: "自定义镜像前缀..." }],
    [],
  );

  const selectedMirrorValue = customMirrorActive
    ? CUSTOM_MIRROR_SENTINEL
    : (matchedPresetMirror ?? "");

  const handleMirrorSelect = useCallback(
    (value: string) => {
      if (value === CUSTOM_MIRROR_SENTINEL) {
        customMirrorActiveRef.current = true;
        setCustomMirrorDraft(true);
        return;
      }
      customMirrorActiveRef.current = false;
      setCustomMirrorDraft(false);
      commitSetting("updateMirror", value);
    },
    [commitSetting],
  );

  const handleCustomMirrorCommit = useCallback(
    (field: string, value: string) => {
      if (!customMirrorActiveRef.current) return;
      commitSetting(field, value);
    },
    [commitSetting],
  );

  const updateProg = useMemo(() => describeUpdateProgress(upd), [upd]);
  const updateNoticeVer = (upd.version || st.updateNotice || "").trim();
  const updateErrorText = (upd.err || st.updateErr || "").trim();

  return (
    <div key="settings-tab-3" className="animate-tulai-panel-in flex flex-col gap-3">
      <BentoCard
        compact
        icon="refresh-cw"
        title="关于与版本更新"
        subtitle={`当前版本 v${st.version || upd.current || "dev"} · GitHub Releases 自动校验安装`}
        right={
          <div className="flex items-center gap-2">
            <Button
              data-testid="settings-check-update-btn"
              text={upd.checking ? "检查中..." : "检查更新"}
              size="small"
              icon="refresh-cw"
              variant="outline"
              busy={Boolean(upd.checking)}
              disabled={Boolean(upd.downloading)}
              onClick={() => void invokeIpc(() => Core.updateAction("check"))}
            />
            {upd.version ? (
              <Button
                data-testid="settings-install-update-btn"
                text={
                  upd.downloading
                    ? "更新中..."
                    : upd.deferred
                      ? "等待安装..."
                      : `更新到 v${upd.version}`
                }
                size="small"
                icon="download"
                variant="primary"
                busy={Boolean(upd.downloading)}
                disabled={Boolean(upd.downloading || upd.deferred)}
                onClick={() => void invokeIpc(() => Core.updateAction("install"))}
              />
            ) : null}
          </div>
        }
      >
        <div className="flex flex-col gap-2">
          <InsetPillRow>
            <FormRow label="更新策略">
              <div className="flex flex-wrap items-center gap-4">
                <Checkbox
                  label="启动时自动检查更新"
                  checked={Boolean(st.autoCheck)}
                  onCheckedChange={(checked) =>
                    commitSetting("autoCheck", checked ? "true" : "false")
                  }
                />
                <div className="w-[248px] shrink-0">
                  <Select
                    data-testid="settings-mirror-select"
                    aria-label="更新下载线路"
                    options={updateMirrorOptions}
                    value={selectedMirrorValue}
                    onValueChange={handleMirrorSelect}
                  />
                </div>
              </div>
            </FormRow>
          </InsetPillRow>

          {customMirrorActive ? (
            <InsetPillRow data-testid="settings-custom-mirror-row" className="animate-tulai-banner-in">
              <FormRow label="自定义镜像">
                <SyncedSettingInput
                  field="updateMirror"
                  serverValue={matchedPresetMirror === null ? rawUpdateMirror : ""}
                  syncKey="updateMirror"
                  onCommit={handleCustomMirrorCommit}
                  registerFlush={registerFlush}
                  placeholder="https://your-mirror.example/（支持逗号分隔多个前缀，优先测速）"
                  aria-label="自定义更新镜像地址"
                  className="font-mono-console"
                />
              </FormRow>
            </InsetPillRow>
          ) : null}

          {updateProg.active ? (
            <div
              data-testid="settings-update-progress-card"
              className={cn(
                "animate-tulai-banner-in flex flex-col gap-2 rounded-[12px] border px-3 py-2.5",
                updateProg.tone === "success"
                  ? "border-[var(--status-ok-border)] bg-[var(--status-ok-bg)]"
                  : updateProg.tone === "warn"
                    ? "border-[var(--status-warn-border)] bg-[var(--status-warn-bg)]"
                    : "border-accent-border bg-accent-soft/55 dark:bg-accent-soft/40",
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <div className="flex min-w-0 items-center gap-2">
                  {updateProg.phase === "deferred" ? (
                    <Icon name="clock" size={14} className="text-status-warn" />
                  ) : updateProg.phase === "downloading" ? (
                    <span
                      aria-hidden="true"
                      className="relative flex size-2 shrink-0 items-center justify-center"
                    >
                      {!updateProg.stalled ? (
                        <span className="animate-tulai-live-ring absolute inset-0 rounded-full bg-accent" />
                      ) : null}
                      <span
                        className={cn(
                          "relative size-2 rounded-full",
                          updateProg.stalled ? "bg-status-warn" : "bg-accent",
                        )}
                      />
                    </span>
                  ) : (
                    <Icon
                      name="loader-2"
                      size={14}
                      className={cn(
                        "animate-spin",
                        updateProg.tone === "success"
                          ? "text-status-ok"
                          : "text-accent",
                      )}
                    />
                  )}
                  <span className="truncate text-xs font-semibold text-ink">
                    {updateProg.stageLabel}
                  </span>
                  {updateProg.source ? (
                    <span
                      data-testid="settings-update-source"
                      className="font-mono-console hidden shrink-0 rounded-full border border-hairline bg-card/90 px-2 py-0.5 text-[10px] text-muted sm:inline-flex"
                    >
                      {updateProg.source}
                    </span>
                  ) : null}
                </div>
                <div className="flex shrink-0 items-center gap-2">
                  <span
                    data-testid="settings-update-percent"
                    className={cn(
                      "tnum text-xs font-semibold",
                      updateProg.tone === "success"
                        ? "text-status-ok"
                        : updateProg.tone === "warn"
                          ? "text-status-warn"
                          : "text-accent",
                    )}
                  >
                    {updateProg.percentLabel}
                  </span>
                  {updateProg.cancellable ? (
                    <Button
                      data-testid="settings-cancel-update-btn"
                      text={updateProg.phase === "deferred" ? "取消等待" : "取消"}
                      size="xs"
                      variant="ghost"
                      onClick={() => void invokeIpc(() => Core.updateAction("cancel"))}
                    />
                  ) : null}
                </div>
              </div>

              <Progress
                data-testid="settings-update-progress"
                size="md"
                value={updateProg.fraction}
                indeterminate={updateProg.indeterminate}
                active={updateProg.shimmerActive}
                tone={updateProg.tone}
                aria-label="更新下载进度"
              />

              <div
                data-testid="settings-update-meta"
                className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-[11px] text-muted"
              >
                <span className="min-w-0 truncate">{updateProg.hint}</span>
                {updateProg.transferText ||
                updateProg.speedText ||
                updateProg.etaText ||
                updateProg.stalled ? (
                  <div className="tnum flex shrink-0 items-center gap-2">
                    {updateProg.transferText ? (
                      <span>{updateProg.transferText}</span>
                    ) : null}
                    {updateProg.speedText ? (
                      <span className="font-medium text-ink">
                        {updateProg.speedText}
                      </span>
                    ) : updateProg.stalled ? (
                      <span className="text-status-warn">等待响应 / 切换线路中…</span>
                    ) : null}
                    {updateProg.etaText ? (
                      <span className="text-subtle">{updateProg.etaText}</span>
                    ) : null}
                  </div>
                ) : null}
              </div>
            </div>
          ) : null}

          {upd.installed ? (
            <div className="flex">
              <StatusBadge
                text={`已准备更新 v${upd.installed.replace(/^v/i, "")}`}
                tone="ok"
                dot
              />
            </div>
          ) : !updateProg.active && updateNoticeVer ? (
            <div className="flex">
              <StatusBadge
                text={`发现新版本 v${updateNoticeVer.replace(/^v/i, "")}`}
                tone="info"
                dot
              />
            </div>
          ) : null}

          {updateErrorText ? (
            <div
              data-testid="settings-update-error"
              className="flex items-start gap-2 rounded-[10px] border border-[var(--status-danger-border)] bg-[var(--status-danger-bg)] px-2.5 py-2 text-xs text-status-danger"
            >
              <Icon name="alert-circle" size={14} className="mt-0.5 shrink-0" />
              <p className="select-text leading-relaxed">{updateErrorText}</p>
            </div>
          ) : null}
        </div>
      </BentoCard>

      {upd.notes ? (
        <BentoCard compact icon="book-open" title="更新日志">
          <InsetPillRow>
            <pre className="select-text whitespace-pre-wrap font-sans text-xs leading-relaxed text-ink">
              {upd.notes}
            </pre>
          </InsetPillRow>
        </BentoCard>
      ) : null}
    </div>
  );
}
