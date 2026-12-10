import { useCallback, useEffect, useMemo, useState } from "react";
import {
  BentoCard,
  FormRow,
  InsetPillRow,
  OutlineBadge,
  StatusBadge,
} from "@/components/primitives";
import { Button, Checkbox, Progress, Select, Switch } from "@/components/ui";
import { formatBytes, normalizeInstallProgress } from "@/lib/browserRuntime";
import { Browser, invokeIpc, isMyGoRuntime } from "@/lib/ipc";
import type { BrowserRuntimeUpdateDTO } from "@/mygo";
import { refreshBrowser, type BrowserStateDTO, type SettingsStateDTO } from "@/store";
import { McpServiceCard } from "./McpServiceCard";
import { SyncedSettingInput, type FlushRegistrar } from "./SyncedSettingInput";

// Exact Go backend contract (`internal/ui/bridge_settings.go:201`): "free" | "custom" | "ikunocr"
const CAPTCHA_BACKENDS = [
  { value: "free", label: "内置离线识别" },
  { value: "custom", label: "自定义视觉 API" },
  { value: "ikunocr", label: "iKunOCR 服务" },
];

export function NetworkAdvancedTab({
  st,
  browserSt,
  commitSetting,
  registerFlush,
}: {
  st: SettingsStateDTO;
  browserSt: BrowserStateDTO;
  commitSetting: (field: string, value: string) => void;
  registerFlush: FlushRegistrar;
}) {
  const [kernelUpdate, setKernelUpdate] = useState<BrowserRuntimeUpdateDTO | null>(null);
  const [kernelCheck, setKernelCheck] = useState(0);

  useEffect(() => {
    if (!browserSt.ready || browserSt.busy || !isMyGoRuntime()) return;
    let active = true;
    void Browser.previewBrowserRuntimeUpdate()
      .then((release) => {
        if (active) setKernelUpdate(release.id ? release : null);
      })
      .catch(() => {
        if (active) setKernelUpdate(null);
      });
    return () => {
      active = false;
    };
  }, [browserSt.ready, browserSt.busy, kernelCheck]);

  const installProg = normalizeInstallProgress(browserSt.percent);
  const installTransferMeta = useMemo(() => {
    const parts: string[] = [];
    if (browserSt.done > 0 && browserSt.total > 0) {
      parts.push(`${formatBytes(browserSt.done)} / ${formatBytes(browserSt.total)}`);
    } else if (browserSt.done > 0) {
      parts.push(formatBytes(browserSt.done));
    }
    if (browserSt.speed > 0) {
      parts.push(`${formatBytes(browserSt.speed)}/s`);
    }
    return parts.join(" · ");
  }, [browserSt.done, browserSt.total, browserSt.speed]);

  const handleInstallRuntime = useCallback(() => {
    void invokeIpc(() => Browser.installBrowserRuntime(), { after: refreshBrowser });
  }, []);

  const handleRefreshBrowser = useCallback(() => {
    void invokeIpc(() => Browser.refreshBrowsers(), { after: refreshBrowser });
  }, []);

  const captchaValue = CAPTCHA_BACKENDS.some((o) => o.value === st.captchaBackend)
    ? st.captchaBackend
    : "free";

  return (
    <div key="settings-tab-2" className="animate-tulai-panel-in flex flex-col gap-3">
      <BentoCard
        compact
        data-testid="settings-browser-runtime-card"
        icon="download"
        title="内置浏览器"
        subtitle={
          browserSt.detail || "内置独立指纹浏览器内核 (Fingerprint)，与系统浏览器完全隔离"
        }
        right={
          <div className="flex flex-wrap items-center gap-1.5">
            <OutlineBadge text={browserSt.backendLabel || "Fingerprint"} />
            <StatusBadge
              text={browserSt.badgeLabel || (browserSt.ready ? "已安装" : "未就绪")}
              tone={browserSt.badgeTone}
              dot
            />
            <Button
              text="刷新状态"
              size="small"
              icon="refresh-cw"
              variant="outline"
              onClick={handleRefreshBrowser}
            />
            {browserSt.ready ? (
              <Button
                size="small"
                variant="outline"
                icon="download"
                text={kernelUpdate ? `更新到 ${kernelUpdate.version}` : "检查并更新内核"}
                disabled={browserSt.busy || browserSt.running}
                onClick={async () => {
                  if (kernelUpdate) {
                    const ok = await invokeIpc(
                      () => Browser.applyBrowserRuntimeUpdate(kernelUpdate.id),
                      { after: refreshBrowser },
                    );
                    if (!ok) setKernelCheck((n) => n + 1);
                  } else {
                    await invokeIpc(() => Browser.updateBrowserRuntime(), {
                      after: refreshBrowser,
                    });
                  }
                }}
              />
            ) : null}
            {!browserSt.ready && !browserSt.busy ? (
              <Button
                data-testid="browser-install-btn"
                text={`下载安装 ${browserSt.backendLabel || "Fingerprint"}`}
                size="small"
                icon="download"
                variant="primary"
                disabled={!browserSt.supported}
                onClick={handleInstallRuntime}
              />
            ) : null}
          </div>
        }
      >
        <div className="flex flex-col gap-2">
          <InsetPillRow>
            <Checkbox
              label="自动更新已安装的浏览器内核"
              checked={st.kernelAutoUpdate}
              onCheckedChange={(enabled) => commitSetting("kernelAutoUpdate", String(enabled))}
            />
          </InsetPillRow>
          {browserSt.busy ? (
            <InsetPillRow className="gap-1.5">
              <div className="flex items-center justify-between gap-2">
                <span className="tnum truncate text-xs text-ink">
                  {installProg.indeterminate
                    ? browserSt.status || "正在下载内置浏览器..."
                    : `${browserSt.status || "正在下载内置浏览器"} · ${installProg.labelPct}%`}
                </span>
                {installTransferMeta ? (
                  <span className="tnum shrink-0 text-[11px] text-muted">
                    {installTransferMeta}
                  </span>
                ) : null}
              </div>
              <Progress
                value={installProg.fraction}
                indeterminate={installProg.indeterminate}
                active={!installProg.indeterminate && browserSt.speed > 0}
                aria-label="内置浏览器下载进度"
              />
            </InsetPillRow>
          ) : (
            <InsetPillRow>
              <FormRow
                label="内核状态"
                hint={
                  !browserSt.supported
                    ? "当前系统架构暂不支持自动下载 Fingerprint"
                    : undefined
                }
              >
                <span className="text-xs text-ink">
                  {browserSt.status ||
                    (browserSt.ready ? "Fingerprint 已就绪" : "尚未安装内置浏览器")}
                </span>
              </FormRow>
            </InsetPillRow>
          )}
        </div>
      </BentoCard>

      <BentoCard
        compact
        icon="globe"
        title="代理设置"
        subtitle="同时作用于内置浏览器与网页下载（关闭时直连）"
      >
        <div className="flex flex-col gap-2">
          <InsetPillRow>
            <FormRow label="自定义代理">
              <Switch
                size="small"
                label="启用自定义代理"
                checked={Boolean(st.proxyCustom)}
                onCheckedChange={(checked) =>
                  commitSetting("proxyCustom", checked ? "true" : "false")
                }
              />
            </FormRow>
          </InsetPillRow>

          <InsetPillRow>
            <FormRow label="代理地址">
              <SyncedSettingInput
                field="proxyUrl"
                serverValue={st.proxyUrl || ""}
                syncKey="proxyUrl"
                onCommit={commitSetting}
                registerFlush={registerFlush}
                placeholder="http://127.0.0.1:7890 或 socks5://127.0.0.1:7891"
                disabled={!st.proxyCustom}
                aria-label="全局代理地址"
                className="font-mono-console"
              />
            </FormRow>
          </InsetPillRow>
        </div>
      </BentoCard>

      <BentoCard
        compact
        icon="eye"
        title="验证码自动识别（高级）"
        subtitle="开启后可辅助识别滑块或点选验证码"
      >
        <div className="flex flex-col gap-2">
          <InsetPillRow>
            <FormRow label="识别方式">
              <div className="flex flex-wrap items-center gap-3">
                <Switch
                  size="small"
                  label="启用自动识别"
                  checked={Boolean(st.captchaEnabled)}
                  onCheckedChange={(checked) =>
                    commitSetting("captchaEnabled", checked ? "true" : "false")
                  }
                />
                <div className="w-[196px] shrink-0">
                  <Select
                    data-testid="settings-captcha-select"
                    aria-label="验证码识别后端"
                    options={CAPTCHA_BACKENDS}
                    value={captchaValue}
                    onValueChange={(value) =>
                      commitSetting("captchaBackend", value)
                    }
                  />
                </div>
              </div>
            </FormRow>
          </InsetPillRow>

          {captchaValue === "custom" ? (
            <InsetPillRow data-testid="settings-captcha-custom-fields" className="animate-tulai-banner-in">
              <FormRow label="自定义视觉接口">
                <div className="flex flex-col gap-2">
                  <SyncedSettingInput
                    field="customUrl"
                    serverValue={st.customUrl || ""}
                    syncKey="customUrl"
                    onCommit={commitSetting}
                    registerFlush={registerFlush}
                    placeholder="视觉 API Base URL"
                    aria-label="视觉 API 地址"
                    className="font-mono-console"
                  />
                  <div className="flex flex-wrap items-center gap-2">
                    <SyncedSettingInput
                      field="customKey"
                      serverValue={st.customKey || ""}
                      syncKey="customKey"
                      onCommit={commitSetting}
                      registerFlush={registerFlush}
                      placeholder="API Key"
                      aria-label="视觉 API 密钥"
                      masked
                      wrapperClassName="min-w-[160px] flex-1"
                    />
                    <SyncedSettingInput
                      field="customModel"
                      serverValue={st.customModel || ""}
                      syncKey="customModel"
                      onCommit={commitSetting}
                      registerFlush={registerFlush}
                      placeholder="模型名称"
                      aria-label="视觉模型名称"
                      className="w-[180px]"
                    />
                  </div>
                </div>
              </FormRow>
            </InsetPillRow>
          ) : null}

          {captchaValue === "ikunocr" ? (
            <InsetPillRow data-testid="settings-captcha-ikunocr-fields" className="animate-tulai-banner-in">
              <FormRow label="iKunOCR 密钥">
                <SyncedSettingInput
                  field="ikunocrKey"
                  serverValue={st.ikunocrKey || ""}
                  syncKey="ikunocrKey"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  placeholder="iKunOCR Token"
                  aria-label="iKunOCR 密钥"
                  masked
                />
              </FormRow>
            </InsetPillRow>
          ) : null}
        </div>
      </BentoCard>

      <McpServiceCard st={st} commitSetting={commitSetting} registerFlush={registerFlush} />
    </div>
  );
}
