import { BentoCard, FormRow, InsetPillRow } from "@/components/primitives";
import { Button, Select, Switch } from "@/components/ui";
import { PROVIDERS, getProviderSetting } from "@/lib/providers";
import type { SettingsStateDTO } from "@/store";
import { SyncedSettingInput, type FlushRegistrar } from "./SyncedSettingInput";

// Exact Go backend contract (`internal/ui/bridge_settings.go`): "顺序循环" | "随机循环"
const STRATEGY_OPTIONS = [
  { value: "顺序循环", label: "顺序循环" },
  { value: "随机循环", label: "随机循环" },
];

export function AccountsTasksTab({
  st,
  commitSetting,
  commitProviderSetting,
  registerFlush,
}: {
  st: SettingsStateDTO;
  commitSetting: (field: string, value: string) => void;
  commitProviderSetting: (providerId: string, field: string, value: string) => void;
  registerFlush: FlushRegistrar;
}) {
  const strategyValue = STRATEGY_OPTIONS.some((o) => o.value === st.sendStrategy)
    ? st.sendStrategy
    : "顺序循环";

  return (
    <div key="settings-tab-1" className="animate-tulai-panel-in flex flex-col gap-3">
      <BentoCard compact icon="sliders-horizontal" title="队列与发送控制">
        <div className="flex flex-col gap-2">
          <InsetPillRow>
            <FormRow
              label="自动化开关"
              hint="「成功后自动删对话」仅在图片保存成功后清理本次网页对话；发送未确认或失败时会保留供核对"
            >
              <div className="flex flex-wrap items-center gap-4">
                <Switch
                  size="small"
                  label="去结果水印"
                  checked={Boolean(st.removeWatermark)}
                  onCheckedChange={(checked) =>
                    commitSetting("removeWatermark", checked ? "true" : "false")
                  }
                />
                <Switch
                  size="small"
                  label="执行时显示浏览器"
                  checked={Boolean(st.taskBrowserVisible)}
                  onCheckedChange={(checked) =>
                    commitSetting("taskBrowserVisible", checked ? "true" : "false")
                  }
                />
                <Switch
                  data-testid="settings-auto-delete-history-switch"
                  size="small"
                  label="成功后自动删对话"
                  checked={Boolean(st.autoDeleteHistory)}
                  onCheckedChange={(checked) =>
                    commitSetting("autoDeleteHistory", checked ? "true" : "false")
                  }
                />
              </div>
            </FormRow>
          </InsetPillRow>

          <InsetPillRow>
            <FormRow label="账号调度策略">
              <div className="flex flex-wrap items-center gap-2.5">
                <div className="w-[152px] shrink-0">
                  <Select
                    data-testid="settings-strategy-select"
                    aria-label="账号调度策略"
                    options={STRATEGY_OPTIONS}
                    value={strategyValue}
                    onValueChange={(value) => commitSetting("sendStrategy", value)}
                  />
                </div>
                <span className="text-xs text-muted">失败重试</span>
                <SyncedSettingInput
                  field="retryCount"
                  serverValue={String(st.retryCount)}
                  syncKey="retryCount"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  numeric
                  aria-label="任务重试次数"
                  className="w-[62px]"
                />
                <span className="text-xs text-muted">发送间隔(秒)</span>
                <SyncedSettingInput
                  field="sendWait"
                  serverValue={String(st.sendWait)}
                  syncKey="sendWait"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  numeric
                  aria-label="发送间隔秒数"
                  className="w-[62px]"
                />
                <span className="text-xs text-muted">等待超时(秒)</span>
                <SyncedSettingInput
                  field="waitResultSeconds"
                  serverValue={String(st.waitResultSeconds)}
                  syncKey="waitResultSeconds"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  numeric
                  aria-label="等待结果超时秒数"
                  className="w-[70px]"
                />
              </div>
            </FormRow>
          </InsetPillRow>

          <InsetPillRow>
            <FormRow label="风险过滤词" hint="命中关键词时跳过发送；每行或逗号分隔">
              <div className="flex items-center gap-2">
                <SyncedSettingInput
                  field="riskyWords"
                  serverValue={st.riskyWords || ""}
                  syncKey="riskyWords"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  aria-label="风险过滤词"
                  className="flex-1"
                />
                <Button
                  text="恢复默认"
                  size="small"
                  variant="ghost"
                  onClick={() => commitSetting("resetRiskyWords", "1")}
                />
              </div>
            </FormRow>
          </InsetPillRow>
        </div>
      </BentoCard>

      <BentoCard
        compact
        icon="layers"
        title="平台每日出图上限"
        subtitle="防止单一账号单日高频触发风控"
      >
        <InsetPillRow>
          <FormRow label="单日账号上限" hint="填 0 表示不限制">
            <div className="grid grid-cols-[repeat(auto-fit,minmax(130px,1fr))] gap-2">
              {PROVIDERS.map((p) => {
                const ps = getProviderSetting(st.providers, p.id);
                return (
                  <div
                    key={p.id}
                    className="flex flex-col gap-1 rounded-[10px] border border-hairline bg-card p-2"
                  >
                    <span className="text-[11px] font-medium text-muted">{p.name}</span>
                    <SyncedSettingInput
                      field="dailyCap"
                      serverValue={String(ps.dailyCap)}
                      syncKey={`${p.id}:dailyCap`}
                      onCommit={(_, val) => commitProviderSetting(p.id, "dailyCap", val)}
                      registerFlush={registerFlush}
                      numeric
                      aria-label={p.dailyCapLabel}
                    />
                    {p.dailyCapHint ? (
                      <span className="tnum text-[10px] text-subtle">
                        {`${p.dailyCapHint} · ${ps.concurrencyAuto ? `并发上限 ${ps.concurrencyMax}` : "串行 1"}`}
                      </span>
                    ) : null}
                  </div>
                );
              })}
            </div>
          </FormRow>
        </InsetPillRow>
      </BentoCard>
    </div>
  );
}
