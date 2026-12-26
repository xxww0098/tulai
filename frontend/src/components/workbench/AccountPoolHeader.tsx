import { Button, Icon, IconButton, Switch, Tooltip, TooltipGroup } from "@/components/ui";
import {
  quotaFormatFor,
  summarizeDoubaoPool,
  summarizeGeminiPool,
  summarizeJimengPool,
  summarizeQwenPool,
} from "@/lib/accountQuota";
import { PLATFORM_SYNC_SPECS } from "@/lib/accountSync";
import { cn } from "@/lib/cn";
import { Browser, Workbench, fireIpc } from "@/lib/ipc";
import { MAX_CONCURRENCY_MAX, MIN_CONCURRENCY_MAX } from "@/lib/providerCatalog.generated";
import { getProviderMark } from "@/lib/providers";
import { TAB_BROWSER, goTab, type AccountLaneDTO } from "@/store";
import { CollapsedLanePill, triggerAccountStatusSync } from "./AccountLaneRow";

function poolSummary(lanes: AccountLaneDTO[], syncing: boolean) {
  const kind = lanes[0] && quotaFormatFor(lanes[0])?.kind;
  if (!kind) return null;
  if (kind === "doubao") {
    const stats = summarizeDoubaoPool(lanes);
    if (!stats.syncedAccounts) return null;
    const { limitedCount, resetCardSum, maxUsagePercent, paidRemainSum, paidTotalSum } = stats;
    const label = stats.vipCount
      ? `余 ${paidRemainSum}${paidTotalSum > 0 ? "/" + paidTotalSum : ""} 额度`
      : limitedCount
        ? `已限额 ${limitedCount} 个`
        : maxUsagePercent
          ? `窗口最高 ${maxUsagePercent}%`
          : "额度正常";
    return {
      label,
      detail: syncing
        ? "同步中…"
        : stats.earliestResetLabel || (resetCardSum ? `重置卡 ${resetCardSum} 张` : ""),
      danger: limitedCount > 0,
      warn: maxUsagePercent >= 80,
      tooltip: `已同步 ${stats.syncedAccounts} 个账号，${limitedCount} 个已限额，重置卡 ${resetCardSum} 张`,
    };
  }
  if (kind === "gemini") {
    const stats = summarizeGeminiPool(lanes);
    if (!stats.syncedAccounts) return null;
    return {
      label: stats.meteredAccounts
        ? `${stats.meteredAccounts === 1 ? "余" : "均余"} ${stats.avgRemainPct}%`
        : stats.aiCreditsSum > 0
          ? `余 ${stats.aiCreditsSum} AI积分`
          : `已同步 ${stats.syncedAccounts} 个`,
      detail: syncing ? "同步中…" : stats.earliestResetLabel,
      danger: stats.meteredAccounts > 0 && stats.avgRemainPct === 0,
      warn: stats.exhaustedCount > 0,
      tooltip: `已同步 ${stats.syncedAccounts} 个账号，${stats.exhaustedCount} 个额度已耗尽`,
    };
  }
  const stats = kind === "jimeng" ? summarizeJimengPool(lanes) : summarizeQwenPool(lanes);
  if (!stats.syncedAccounts) return null;
  return {
    label: `余 ${stats.remainSum}${stats.totalSum ? "/" + stats.totalSum : ""} 积分`,
    detail: syncing ? "同步中…" : stats.earliestResetLabel,
    danger: stats.remainSum === 0,
    warn: stats.exhaustedCount > 0,
    tooltip: `已同步 ${stats.syncedAccounts} 个账号，预计可生成 ${stats.estImages} 张图片，每张 ${stats.costPerImage} 积分`,
  };
}

export function AccountPoolHeader({
  platform,
  platformLanes,
  enabledCount,
  disabledCount,
  summary,
  collapsed,
  running,
  isSyncingPlatformStatus,
  concurrencyAuto,
  concurrencyMax,
  onToggleConcurrency,
  onSetConcurrencyMax,
}: {
  platform: string;
  platformLanes: AccountLaneDTO[];
  enabledCount: number;
  disabledCount: number;
  summary: string[];
  collapsed: boolean;
  running: boolean;
  isSyncingPlatformStatus: boolean;
  concurrencyAuto: boolean;
  concurrencyMax: number;
  onToggleConcurrency: (checked: boolean) => void;
  onSetConcurrencyMax: (nextRaw: number) => void;
}) {
  const platformMark = getProviderMark(platform);
  const kind = quotaFormatFor({ platform })?.kind;
  const isQwenPlatform = kind === "qwen";
  const quota = poolSummary(platformLanes, isSyncingPlatformStatus);

  return (
    <div
      data-testid="lane-table-header"
      className="app-drag-region flex flex-wrap items-center gap-x-3 gap-y-1.5 border-b border-divider bg-card-header px-3 py-2"
    >
      <div className="tnum flex min-w-0 flex-auto flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-muted">
        {platformMark && (
          <img
            src={platformMark}
            alt={`${platform}账号`}
            data-testid="lane-platform-icon"
            className="size-4 shrink-0 object-contain"
            draggable={false}
          />
        )}
        {summary.map((text) => (
          <span key={text}>{text}</span>
        ))}
        {kind && quota && (
          <Tooltip content={quota.tooltip} side="bottom">
            <span
              data-testid={`lanes-${kind}-summary`}
              className={cn(
                "text-[11px] font-medium",
                quota.danger ? "text-status-danger" : quota.warn ? "text-status-warn" : "text-ink",
              )}
            >
              {quota.label} {quota.detail && <span className="text-muted">{quota.detail}</span>}
            </span>
          </Tooltip>
        )}
      </div>
      <div
        data-testid="lanes-concurrency-control"
        className="app-no-drag ml-auto inline-flex h-7 shrink-0 items-center gap-1.5"
      >
        <Tooltip
          content={
            concurrencyAuto
              ? isQwenPlatform
                ? `千问已开启自动并发，最多同时运行 ${concurrencyMax} 个千问账号（免费单号突发上限 6、建议 ≤2；会员不限并发；运行中也可实时调整）`
                : `${platform}已开启自动并发，最多同时运行 ${concurrencyMax} 个${platform}账号，运行时仍可调整`
              : `${platform}已关闭自动并发，每次运行一批任务`
          }
          side="bottom"
        >
          <div className="inline-flex items-center">
            <Switch
              data-testid="lanes-concurrency-switch"
              size="small"
              label="自动并发"
              checked={concurrencyAuto}
              onCheckedChange={onToggleConcurrency}
              className="gap-1.5 text-[11.5px] font-medium"
            />
          </div>
        </Tooltip>
        {concurrencyAuto ? (
          <>
            <span className="h-3.5 w-px bg-accent-border/80" aria-hidden="true" />
            <Tooltip
              content={
                isQwenPlatform
                  ? `千问调度并发上限（${MIN_CONCURRENCY_MAX}–${MAX_CONCURRENCY_MAX}）；免费单号突发上限 6（建议 1–2），创作会员不限并发`
                  : `${platform}并发上限（${MIN_CONCURRENCY_MAX}–${MAX_CONCURRENCY_MAX}，与其他平台独立，运行中也可实时调整）`
              }
              side="bottom"
            >
              <div
                data-testid="lanes-concurrency-stepper"
                className="inline-flex items-center gap-0.5 rounded-[7px] bg-sunken px-1 py-0.5"
              >
                <span className="mr-0.5 text-[11px] text-muted select-none">上限</span>
                <button
                  type="button"
                  data-testid="lanes-concurrency-dec"
                  aria-label={`减少${platform}并发上限`}
                  disabled={concurrencyMax <= MIN_CONCURRENCY_MAX}
                  onClick={() => onSetConcurrencyMax(concurrencyMax - 1)}
                  className="inline-flex size-5 cursor-pointer items-center justify-center rounded-[6px] text-xs font-medium text-ink transition-colors hover:bg-card/90 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)] active:scale-[0.95] disabled:pointer-events-none disabled:opacity-35"
                >
                  −
                </button>
                <span
                  data-testid="lanes-concurrency-max"
                  className="tnum min-w-[14px] text-center text-xs font-semibold text-accent select-none"
                >
                  {concurrencyMax}
                </span>
                <button
                  type="button"
                  data-testid="lanes-concurrency-inc"
                  aria-label={`增加${platform}并发上限`}
                  disabled={concurrencyMax >= MAX_CONCURRENCY_MAX}
                  onClick={() => onSetConcurrencyMax(concurrencyMax + 1)}
                  className="inline-flex size-5 cursor-pointer items-center justify-center rounded-[6px] text-xs font-medium text-ink transition-colors hover:bg-card/90 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)] active:scale-[0.95] disabled:pointer-events-none disabled:opacity-35"
                >
                  +
                </button>
              </div>
            </Tooltip>
          </>
        ) : null}
      </div>
      <TooltipGroup className="app-no-drag ml-auto flex max-w-full flex-wrap items-center justify-end gap-1">
        {disabledCount > 0 ? (
          <Button
            data-testid="lanes-enable-all"
            text="全部启用"
            size="xs"
            variant="ghost"
            onClick={() => fireIpc(() => Browser.setPlatformAccountsDisabled(platform, false))}
          />
        ) : null}
        {enabledCount > 0 ? (
          <Button
            data-testid="lanes-disable-all"
            text="全部停用"
            size="xs"
            variant="ghost"
            onClick={() => fireIpc(() => Browser.setPlatformAccountsDisabled(platform, true))}
          />
        ) : null}
        {kind && (
          <Tooltip
            content={running ? "任务结束后自动刷新" : `同步${platform}账号的用户名和额度`}
            side="bottom"
          >
            <Button
              data-testid={`lanes-sync-${kind}-btn`}
              text={isSyncingPlatformStatus ? "同步中" : "同步"}
              size="xs"
              variant="ghost"
              busy={isSyncingPlatformStatus}
              disabled={running || isSyncingPlatformStatus}
              onClick={() =>
                void triggerAccountStatusSync(platform, () =>
                  PLATFORM_SYNC_SPECS[kind].start(platformLanes.map((l) => l.id)),
                )
              }
            />
          </Tooltip>
        )}
        <Tooltip content="刷新账号状态" side="bottom">
          <IconButton
            icon="refresh-cw"
            size={24}
            variant="ghost"
            aria-label="刷新账号"
            onClick={() => fireIpc(() => Browser.refreshBrowsers())}
          />
        </Tooltip>
        <Button text="账号池" size="xs" variant="ghost" onClick={() => void goTab(TAB_BROWSER)} />
        <IconButton
          icon={
            <Icon
              name="chevron-up"
              size={14}
              className={cn(
                "transition-transform duration-180 ease-[cubic-bezier(0.16,1,0.3,1)]",
                collapsed && "rotate-180",
              )}
            />
          }
          variant="ghost"
          size={24}
          aria-label={collapsed ? "展开账号列表" : "收起账号列表"}
          aria-expanded={!collapsed}
          onClick={() =>
            fireIpc(() => Workbench.setWorkbenchField("laneCollapsed", collapsed ? "false" : "true"))
          }
        />
      </TooltipGroup>
      {collapsed && (
        <div className="app-no-drag flex w-full items-center gap-1.5 overflow-x-auto py-0.5">
          {platformLanes.map((lane) => (
            <CollapsedLanePill key={lane.id} lane={lane} />
          ))}
        </div>
      )}
    </div>
  );
}
