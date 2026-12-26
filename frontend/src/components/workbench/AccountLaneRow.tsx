import { memo } from "react";
import { AccountUsage } from "@/components/AccountUsage";
import { AccountViewButton } from "@/components/primitives";
import { Button, DropdownMenu, IconButton, Switch, Tooltip } from "@/components/ui";
import { quotaFormatFor } from "@/lib/accountQuota";
import { PLATFORM_SYNC_SPECS } from "@/lib/accountSync";
import { cn } from "@/lib/cn";
import { Browser, fireIpc, formatCallError, isMyGoRuntime } from "@/lib/ipc";
import { refreshWorkbench, showToast, type AccountLaneDTO } from "@/store";

export const LANE_ROW_HEIGHT = 41;
export const LANE_ROW_QWEN_HEIGHT = 56;
export const LANE_ROW_ERR_HEIGHT = 68;
export const LANE_COLUMNS_HEADER_HEIGHT = 28;
export const LANE_GRID_COLS =
  "@[384px]:grid @[384px]:grid-cols-[minmax(104px,1fr)_minmax(54px,0.48fr)_minmax(0,1.4fr)_136px] @[384px]:items-center @[384px]:gap-1 @[500px]:gap-2";

export async function triggerAccountStatusSync(label: string, call: () => Promise<void>): Promise<void> {
  try {
    await call();
    if (isMyGoRuntime()) {
      void refreshWorkbench();
    }
  } catch (err) {
    if (!isMyGoRuntime()) return;
    showToast(`无法同步${label}状态`, "error", formatCallError(err));
  }
}

function LaneState({ lane }: { lane: AccountLaneDTO }) {
  const busy = lane.state === "出图中";
  const state = lane.disabled && !busy && lane.state !== "验证码" ? "已停用" : lane.state || "未知";
  const warning = ["验证码", "需要登录", "冷却中"].includes(state);
  const blocked = ["今日已满", "额度不足", "离线"].includes(state);
  return (
    <div className="tnum flex min-w-0 flex-col text-[11px] font-medium">
      <span
        className={cn(
          busy ? "text-accent" : warning ? "text-status-warn" : blocked ? "text-status-danger" : "text-muted",
        )}
      >
        {state}
      </span>
      {busy && lane.disabled && <span className="text-status-warn">完成后停用</span>}
      {state === "冷却中" && lane.cooldownAt && <span className="text-muted">{lane.cooldownAt}</span>}
      {state === "等待间隔" && lane.readyInSec > 0 && (
        <span className="text-muted">{lane.readyInSec} 秒</span>
      )}
    </div>
  );
}

function areAccountLanesEqual(a: AccountLaneDTO, b: AccountLaneDTO): boolean {
  if (a === b) return true;
  if (
    a.id !== b.id ||
    a.platform !== b.platform ||
    a.title !== b.title ||
    a.state !== b.state ||
    a.action !== b.action ||
    a.usedToday !== b.usedToday ||
    a.successToday !== b.successToday ||
    a.failedToday !== b.failedToday ||
    a.cap !== b.cap ||
    a.readyInSec !== b.readyInSec ||
    a.cooldownAt !== b.cooldownAt ||
    a.coolUntil !== b.coolUntil ||
    a.usagePct !== b.usagePct ||
    a.usageLabel !== b.usageLabel ||
    a.usageErr !== b.usageErr ||
    a.hasJob !== b.hasJob ||
    a.disabled !== b.disabled ||
    a.isRunning !== b.isRunning ||
    a.isLoggedIn !== b.isLoggedIn ||
    a.pending !== b.pending ||
    a.pendingOp !== b.pendingOp ||
    a.lastError !== b.lastError ||
    a.creditsSynced !== b.creditsSynced ||
    a.creditsRemain !== b.creditsRemain ||
    a.creditsTotal !== b.creditsTotal ||
    a.creditCost !== b.creditCost ||
    a.creditsResetAt !== b.creditsResetAt ||
    a.creditsResetLabel !== b.creditsResetLabel ||
    a.creditsCycle !== b.creditsCycle ||
    a.creditsCycleLabel !== b.creditsCycleLabel ||
    a.memberTier !== b.memberTier ||
    a.memberLabel !== b.memberLabel ||
    a.concurrencyLimit !== b.concurrencyLimit ||
    a.concurrencyLabel !== b.concurrencyLabel ||
    a.watermarkFree !== b.watermarkFree ||
    a.usagePercent !== b.usagePercent ||
    a.platformLimited !== b.platformLimited ||
    a.limitTips !== b.limitTips ||
    a.resetCardCount !== b.resetCardCount ||
    a.creditsSyncedAt !== b.creditsSyncedAt ||
    a.creditsSyncedLabel !== b.creditsSyncedLabel
  ) {
    return false;
  }
  if (!a.hasJob && !b.hasJob) return true;
  const aj = a.job;
  const bj = b.job;
  if (aj === bj) return true;
  if (!aj || !bj) return false;
  return (
    aj.taskIndex === bj.taskIndex &&
    aj.prompt === bj.prompt &&
    aj.sourceUrl === bj.sourceUrl &&
    aj.status === bj.status &&
    aj.elapsed === bj.elapsed
  );
}

export const AccountLaneRow = memo(
  function AccountLaneRow({
    lane,
    running,
    onDelete,
    isLast = false,
  }: {
    lane: AccountLaneDTO;
    running: boolean;
    onDelete: (lane: AccountLaneDTO) => void;
    isLast?: boolean;
  }) {
    const showClearCool =
      lane.state === "冷却中" ||
      lane.state === "今日已满" ||
      lane.state === "额度不足" ||
      Boolean(lane.lastError);
    const needsLogin = lane.state === "需要登录" || !lane.isLoggedIn;
    const kind = quotaFormatFor(lane)?.kind;
    const isSyncingStatus = Boolean(lane.pending && lane.pendingOp === "syncing_status");
    const name = lane.title || `账号 #${lane.id}`;

    return (
      <div
        data-testid={`lane-row-${lane.id}`}
        className={cn(
          "flex flex-col gap-1 px-3 py-2 transition-colors",
          !isLast && "border-b border-divider",
          lane.disabled ? "bg-sunken/40 text-muted" : "bg-card hover:bg-sunken/70",
        )}
      >
        {/* Primary Horizontal Row */}
        <div className={cn("grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2", LANE_GRID_COLS)}>
          {/* Account Toggle & Name */}
          <div className="flex min-w-0 items-center gap-1.5">
            <Switch
              data-testid={`lane-toggle-${lane.id}`}
              size="small"
              checked={!lane.disabled}
              aria-label={`启用或停用 ${lane.title || `账号 #${lane.id}`}`}
              onCheckedChange={() => fireIpc(() => Browser.browserRowAction(lane.id, "toggleDisabled"))}
            />
            <div className="min-w-0">
              <span
                title={name}
                className={cn(
                  "block truncate text-xs font-medium",
                  lane.disabled ? "text-muted line-through" : "text-ink",
                )}
              >
                {name}
              </span>
              {lane.creditsSynced && lane.memberLabel && (
                <span className="block truncate text-[11px] text-muted" title={lane.memberLabel}>
                  {lane.memberLabel}
                </span>
              )}
            </div>
          </div>
          <LaneState lane={lane} />
          <AccountUsage item={lane} />
          <div
            data-testid={`lane-actions-${lane.id}`}
            className="flex items-center justify-end gap-0.5 [&>button]:px-1"
          >
            {kind && (
              <Tooltip content="同步用户名与额度" side="top">
                <IconButton
                  data-testid={`lane-sync-${kind}-${lane.id}`}
                  icon="refresh-cw"
                  size="xs"
                  variant="ghost"
                  disabled={Boolean(lane.pending) || running}
                  aria-label={`同步 ${name} ${lane.platform}状态`}
                  busy={isSyncingStatus}
                  onClick={() =>
                    void triggerAccountStatusSync(lane.platform, () =>
                      PLATFORM_SYNC_SPECS[kind].start([lane.id]),
                    )
                  }
                />
              </Tooltip>
            )}
            <AccountViewButton accountId={lane.id} name={lane.title} iconOnly size="xs" />
            {lane.state === "验证码" ? (
              <Button
                text="去验证"
                size="xs"
                variant="secondary"
                className="text-status-warn"
                onClick={() => fireIpc(() => Browser.openBrowserDrawer(lane.id))}
              />
            ) : lane.pending && lane.pendingOp === "starting" ? (
              <Button text="打开中" size="xs" variant="ghost" disabled busy />
            ) : lane.isRunning ? (
              <Button
                text={lane.pending && lane.pendingOp === "stopping" ? "关闭中" : "关闭"}
                size="xs"
                variant="ghost"
                disabled={Boolean(lane.pending) || running}
                busy={Boolean(lane.pending && lane.pendingOp === "stopping")}
                onClick={() => fireIpc(() => Browser.browserRowAction(lane.id, "stop"))}
              />
            ) : needsLogin ? (
              <Button
                text="打开登录"
                size="xs"
                variant="ghost"
                disabled={Boolean(lane.pending) || running}
                onClick={() => fireIpc(() => Browser.browserRowAction(lane.id, "launch"))}
              />
            ) : (
              <Button
                text="打开"
                size="xs"
                variant="ghost"
                disabled={Boolean(lane.pending) || running}
                onClick={() => fireIpc(() => Browser.browserRowAction(lane.id, "launch"))}
              />
            )}

            {(showClearCool || !running) && (
              <DropdownMenu
                trigger={
                  <IconButton
                    data-testid={`lane-more-${lane.id}`}
                    aria-label={`${name}的更多操作`}
                    size="xs"
                    variant="ghost"
                    icon="ellipsis"
                  />
                }
                items={[
                  ...(showClearCool
                    ? [
                        {
                          label: "清除冷却",
                          icon: "rotate-ccw",
                          onSelect: () => fireIpc(() => Browser.browserRowAction(lane.id, "restore")),
                        },
                      ]
                    : []),
                  ...(!running
                    ? [
                        {
                          label: "删除账号",
                          icon: "trash-2",
                          danger: true,
                          disabled: Boolean(lane.pending),
                          onSelect: () => onDelete(lane),
                        },
                      ]
                    : []),
                ]}
              />
            )}
          </div>
        </div>

        {lane.usageErr || lane.lastError ? (
          <div className="select-text truncate pl-9 text-[11px] text-status-warn">
            {lane.usageErr || lane.lastError}
          </div>
        ) : null}
      </div>
    );
  },
  (prev, next) =>
    prev.running === next.running &&
    prev.isLast === next.isLast &&
    prev.onDelete === next.onDelete &&
    areAccountLanesEqual(prev.lane, next.lane),
);

export const CollapsedLanePill = memo(
  function CollapsedLanePill({ lane }: { lane: AccountLaneDTO }) {
    const isVerify = lane.state === "验证码";
    const isWorking = !lane.disabled && lane.state === "出图中";
    const format = quotaFormatFor(lane);
    const pillCredits = format?.compact(lane);
    const creditTone = format?.tone(lane);
    const dotClass = isVerify
      ? "bg-status-warn"
      : lane.disabled
        ? "bg-subtle"
        : isWorking
          ? "bg-accent"
          : creditTone === "danger"
            ? "bg-status-danger"
            : lane.state === "空闲"
              ? "bg-status-ok"
              : ["今日已满", "额度不足", "离线"].includes(lane.state)
                ? "bg-status-danger"
                : "bg-status-warn";

    const tooltipText = isVerify
      ? "打开浏览器完成验证"
      : format?.tooltip(lane, { todayCount: lane.usedToday, successToday: lane.successToday });

    return (
      <Tooltip content={tooltipText || lane.state} disabled={!tooltipText} side="top">
        <button
          type="button"
          data-testid={`lane-pill-${lane.id}`}
          aria-pressed={isVerify ? undefined : !lane.disabled}
          aria-label={`${lane.title}，${isVerify ? "去验证" : lane.disabled ? "启用账号" : "停用账号"}`}
          onClick={() =>
            isVerify
              ? fireIpc(() => Browser.openBrowserDrawer(lane.id))
              : fireIpc(() => Browser.browserRowAction(lane.id, "toggleDisabled"))
          }
          className={cn(
            "inline-flex shrink-0 cursor-pointer items-center gap-1.5 rounded-[8px] border px-2 py-1 transition-[background-color,border-color,transform] duration-150 select-none active:scale-[0.97]",
            isVerify
              ? "border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] hover:brightness-95"
              : isWorking
                ? "border-accent-border bg-accent-soft hover:bg-accent-border/40"
                : !lane.disabled
                  ? "border-hairline bg-sunken hover:bg-sunken-hover"
                  : "border-hairline/70 bg-sunken/60 opacity-70 hover:bg-sunken-hover/70",
          )}
        >
          <span className={cn("size-1.5 shrink-0 rounded-full", dotClass)} />
          <span
            className={cn(
              "max-w-[140px] truncate text-[11px] font-medium",
              isVerify ? "text-status-warn" : lane.disabled ? "text-subtle line-through" : "text-ink",
            )}
          >
            {lane.title || `账号 #${lane.id}`}
          </span>
          {isVerify ? (
            <span className="text-[11px] font-semibold text-status-warn">去验证</span>
          ) : isWorking && lane.hasJob ? (
            <span className="tnum text-[11px] font-semibold text-accent">
              #{Math.max(lane.job.taskIndex, 1)} {lane.job.elapsed}
            </span>
          ) : pillCredits ? (
            <span
              className={cn(
                "tnum text-[11px] font-semibold",
                creditTone === "danger"
                  ? "text-status-danger"
                  : creditTone === "warn"
                    ? "text-status-warn"
                    : "text-muted",
              )}
            >
              {pillCredits}
            </span>
          ) : null}
          {!isVerify && lane.disabled ? <span className="text-[11px] text-subtle">已停用</span> : null}
        </button>
      </Tooltip>
    );
  },
  (prev, next) => areAccountLanesEqual(prev.lane, next.lane),
);
