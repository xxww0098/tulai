import { BentoCard, FormRow } from "@/components/primitives";
import { Button, Select, Switch, Tooltip } from "@/components/ui";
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
    <div key="settings-tab-1" className="flex flex-col gap-3">
      <BentoCard title="任务执行">
        <div className="flex flex-col gap-4">
          <FormRow
            label="浏览器"
            hint="验证码未显示时，可在独立窗口中查看。对话仅在图片保存成功后删除，发送未确认或失败时会保留。"
          >
            <div className="flex flex-wrap items-center gap-4">
              <Switch
                size="small"
                label="执行时显示浏览器"
                checked={Boolean(st.taskBrowserVisible)}
                onCheckedChange={(checked) => commitSetting("taskBrowserVisible", checked ? "true" : "false")}
              />
              <Switch
                data-testid="settings-auto-delete-history-switch"
                size="small"
                label="成功后自动删对话"
                checked={Boolean(st.autoDeleteHistory)}
                onCheckedChange={(checked) => commitSetting("autoDeleteHistory", checked ? "true" : "false")}
              />
            </div>
          </FormRow>

          <FormRow label="账号调度">
            <div className="flex flex-wrap items-center gap-3">
              <div className="w-[152px] shrink-0">
                <Select
                  data-testid="settings-strategy-select"
                  aria-label="账号调度策略"
                  options={STRATEGY_OPTIONS}
                  value={strategyValue}
                  onValueChange={(value) => commitSetting("sendStrategy", value)}
                />
              </div>
            </div>
          </FormRow>
          <FormRow label="失败与超时">
            <div className="flex flex-wrap items-center gap-4">
              <label className="flex items-center gap-2 text-xs">
                重试次数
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
              </label>
              <label className="flex items-center gap-2 text-xs">
                发送间隔（秒）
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
              </label>
              <label className="flex items-center gap-2 text-xs">
                等待超时（秒）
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
              </label>
            </div>
          </FormRow>

          <FormRow label="风险过滤词" hint="包含这些词的任务会跳过发送。多个词用逗号或换行分隔。">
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
        </div>
      </BentoCard>

      <BentoCard
        title="每个账号的每日出图上限"
        right={<span className="tnum text-xs text-muted">填 0 不限量</span>}
      >
        <div className="grid grid-cols-5 gap-3">
          {PROVIDERS.map((p) => {
            const ps = getProviderSetting(st.providers, p.id);
            return (
              <label key={p.id} className="flex min-w-0 flex-col gap-2">
                <Tooltip
                  content={[p.dailyCapHint, ps.concurrencyAuto ? `并发上限 ${ps.concurrencyMax}` : "串行执行"]
                    .filter(Boolean)
                    .join("，")}
                >
                  <span className="flex items-center gap-1.5 text-xs font-medium">
                    <img src={p.mark} alt="" className="size-4 object-contain" />
                    {p.name}
                  </span>
                </Tooltip>
                <SyncedSettingInput
                  field="dailyCap"
                  serverValue={String(ps.dailyCap)}
                  syncKey={`${p.id}:dailyCap`}
                  onCommit={(_, val) => commitProviderSetting(p.id, "dailyCap", val)}
                  registerFlush={registerFlush}
                  numeric
                  aria-label={p.dailyCapLabel}
                />
              </label>
            );
          })}
        </div>
      </BentoCard>
    </div>
  );
}
