import { useCallback, useEffect, useMemo, useState } from "react";
import { BentoCard, FormRow, StatusBadge } from "@/components/primitives";
import { Button, Checkbox, Progress, Select, Switch, Tooltip } from "@/components/ui";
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
  }, [browserSt.ready, browserSt.busy, browserSt.kernelVersion, kernelCheck]);

  const major = browserSt.kernelVersion.split(".")[0];
  const kernelLabel = major ? `Chromium ${major}` : "Chromium";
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
    return parts;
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
    <div key="settings-tab-2" className="flex flex-col gap-3">
      <BentoCard
        compact
        data-testid="settings-browser-runtime-card"
        title="内置浏览器"
        right={
          <div className="flex flex-wrap items-center gap-1.5">
            <Tooltip content={[browserSt.status, browserSt.detail].filter(Boolean).join("\n")}>
              <span tabIndex={0} className="tnum rounded text-xs text-muted">
                {kernelLabel}
              </span>
            </Tooltip>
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
                    const ok = await invokeIpc(() => Browser.applyBrowserRuntimeUpdate(kernelUpdate.id), {
                      after: refreshBrowser,
                    });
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
                text={`下载安装 ${kernelLabel}`}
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
          <Checkbox
            label="自动更新已安装的浏览器内核"
            checked={st.kernelAutoUpdate}
            onCheckedChange={(enabled) => commitSetting("kernelAutoUpdate", String(enabled))}
          />
          {browserSt.busy ? (
            <div className="flex flex-col gap-1.5" role="status">
              <div className="flex items-center justify-between gap-2">
                <span className="tnum truncate text-xs text-ink">
                  {installProg.indeterminate
                    ? browserSt.status || "正在下载内置浏览器…"
                    : `${browserSt.status || "正在下载内置浏览器"} ${installProg.labelPct}%`}
                </span>
                {installTransferMeta.length > 0 ? (
                  <span className="tnum flex shrink-0 gap-3 text-xs text-muted">
                    {installTransferMeta.map((part) => (
                      <span key={part}>{part}</span>
                    ))}
                  </span>
                ) : null}
              </div>
              <Progress
                value={installProg.fraction}
                indeterminate={installProg.indeterminate}
                aria-label="内置浏览器下载进度"
              />
            </div>
          ) : !browserSt.ready || browserSt.badgeTone === "danger" || browserSt.badgeTone === "warn" ? (
            <p role="status" className="text-xs text-status-warn">
              {!browserSt.supported ? "当前系统不支持内置浏览器" : browserSt.status || "尚未安装内置浏览器"}
            </p>
          ) : null}
        </div>
      </BentoCard>

      <BentoCard
        title="网络代理"
        compact
        right={
          <Switch
            size="small"
            label="启用自定义代理"
            checked={Boolean(st.proxyCustom)}
            onCheckedChange={(checked) => commitSetting("proxyCustom", checked ? "true" : "false")}
          />
        }
      >
        {st.proxyCustom && (
          <FormRow label="代理地址" hint="用于内置浏览器和网络请求，关闭后直连。">
            <SyncedSettingInput
              field="proxyUrl"
              serverValue={st.proxyUrl || ""}
              syncKey="proxyUrl"
              onCommit={commitSetting}
              registerFlush={registerFlush}
              placeholder="http://127.0.0.1:7890 或 socks5://127.0.0.1:7891"
              aria-label="全局代理地址"
              className="font-mono-console"
            />
          </FormRow>
        )}
      </BentoCard>

      <BentoCard
        compact
        title="验证码识别"
        right={
          <Switch
            size="small"
            label="启用自动识别"
            checked={Boolean(st.captchaEnabled)}
            onCheckedChange={(checked) => commitSetting("captchaEnabled", checked ? "true" : "false")}
          />
        }
      >
        {st.captchaEnabled && (
          <div className="flex flex-col gap-3">
            <FormRow label="识别方式">
              <div className="w-[196px]">
                <Select
                  data-testid="settings-captcha-select"
                  aria-label="验证码识别后端"
                  options={CAPTCHA_BACKENDS}
                  value={captchaValue}
                  onValueChange={(value) => commitSetting("captchaBackend", value)}
                />
              </div>
            </FormRow>

            {captchaValue === "custom" ? (
              <div data-testid="settings-captcha-custom-fields">
                <FormRow label="自定义视觉接口">
                  <div className="flex flex-col gap-2">
                    <SyncedSettingInput
                      field="customUrl"
                      serverValue={st.customUrl || ""}
                      syncKey="customUrl"
                      onCommit={commitSetting}
                      registerFlush={registerFlush}
                      placeholder="接口地址"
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
                        placeholder="API 密钥"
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
              </div>
            ) : null}

            {captchaValue === "ikunocr" ? (
              <div data-testid="settings-captcha-ikunocr-fields">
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
              </div>
            ) : null}
          </div>
        )}
      </BentoCard>

      <McpServiceCard st={st} commitSetting={commitSetting} registerFlush={registerFlush} />
    </div>
  );
}
