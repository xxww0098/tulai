import { memo } from "react";
import { AccountViewButton } from "@/components/primitives";
import { Badge, Button, IconButton, Progress, Switch, Tooltip } from "@/components/ui";
import {
  buildDoubaoStatusTooltip,
  buildGeminiStatusTooltip,
  buildJimengStatusTooltip,
  buildQwenStatusTooltip,
  doubaoProgressTone,
  doubaoStatusTone,
  formatDoubaoCompactPill,
  formatDoubaoMetaLine,
  formatDoubaoPrimary,
  formatGeminiCompactPillQuota,
  formatGeminiMetaLine,
  formatGeminiQuotaPrimary,
  formatJimengCompactPillCredits,
  formatJimengCreditsPrimary,
  formatJimengMetaLine,
  formatQwenCompactPillCredits,
  formatQwenCreditsPrimary,
  formatQwenMetaLine,
  geminiProgressTone,
  geminiQuotaTone,
  isDoubaoAccount,
  isGeminiAccount,
  isJimengAccount,
  isPaidMemberTier,
  isQwenAccount,
  jimengCreditTone,
  jimengProgressTone,
  qwenCreditTone,
  qwenProgressTone,
} from "@/lib/accountQuota";
import { cn } from "@/lib/cn";
import { Browser, fireIpc, formatCallError, isMyGoRuntime } from "@/lib/ipc";
import { refreshWorkbench, showToast, type AccountLaneDTO } from "@/store";

export const MIN_CONCURRENCY_MAX = 2;
export const MAX_CONCURRENCY_MAX = 8;
export const LANE_ROW_HEIGHT = 41;
export const LANE_ROW_QWEN_HEIGHT = 56;
export const LANE_ROW_ERR_HEIGHT = 68;
export const LANE_COLUMNS_HEADER_HEIGHT = 28;
export const LANE_GRID_COLS =
  "@[560px]:grid @[560px]:grid-cols-[minmax(0,1fr)_minmax(0,0.75fr)_minmax(0,1.45fr)_minmax(164px,1fr)] @[560px]:items-center @[560px]:gap-3";

export async function triggerAccountStatusSync(
  label: string,
  call: () => Promise<void>,
): Promise<void> {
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

function isLaneWorking(state?: string): boolean {
  return state === "出图中";
}

function laneTone(state?: string): "success" | "accent" {
  return isLaneWorking(state) ? "accent" : "success";
}

function formatJobOrder(taskIndex: number): string {
  const num = taskIndex > 0 ? taskIndex : 1;
  return `#${String(num).padStart(2, "0")}`;
}

function laneStateText(ln: AccountLaneDTO): "工作" | "空闲" {
  return isLaneWorking(ln.state) ? "工作" : "空闲";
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
    a.engine !== b.engine ||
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
    isLast = false,
  }: {
    lane: AccountLaneDTO;
    running: boolean;
    isLast?: boolean;
  }) {
    const showClearCool =
      lane.state === "冷却中" ||
      lane.state === "今日已满" ||
      lane.state === "额度不足" ||
      Boolean(lane.lastError);
    const needsLogin = lane.state === "需要登录" || !lane.isLoggedIn;
    const isQwen = isQwenAccount(lane);
    const isDoubao = isDoubaoAccount(lane);
    const isGemini = isGeminiAccount(lane);
    const isJimeng = isJimengAccount(lane);
    const isQuotaTracked = isQwen || isGemini || isJimeng;
    const creditTone = isQwen
      ? qwenCreditTone(lane)
      : isJimeng
        ? jimengCreditTone(lane)
        : isGemini
          ? geminiQuotaTone(lane)
          : isDoubao
            ? doubaoStatusTone(lane)
            : "muted";
    const usageProgress =
      lane.usagePct > 0
        ? Math.min(1, lane.usagePct / 100)
        : isQuotaTracked && lane.creditsSynced && lane.creditsRemain === 0
          ? 1
          : isDoubao && lane.creditsSynced && (lane.platformLimited || lane.creditsRemain === 0)
            ? 1
            : lane.cap > 0
              ? Math.min(1, lane.usedToday / lane.cap)
              : 0;
    const quotaTooltip = isQwen
      ? buildQwenStatusTooltip(lane, {
          todayCount: lane.usedToday,
          successToday: lane.successToday,
          failedToday: lane.failedToday,
          cooldownAt: lane.cooldownAt,
        })
      : isJimeng
        ? buildJimengStatusTooltip(lane, {
            todayCount: lane.usedToday,
            successToday: lane.successToday,
            failedToday: lane.failedToday,
            cooldownAt: lane.cooldownAt,
          })
        : isGemini
          ? buildGeminiStatusTooltip(lane, {
              todayCount: lane.usedToday,
              successToday: lane.successToday,
              failedToday: lane.failedToday,
              cooldownAt: lane.cooldownAt,
            })
          : isDoubao
            ? buildDoubaoStatusTooltip(lane, {
                todayCount: lane.usedToday,
                successToday: lane.successToday,
                failedToday: lane.failedToday,
                cooldownAt: lane.cooldownAt,
              })
            : "";
    const isSyncingStatus = Boolean(lane.pending && lane.pendingOp === "syncing_status");
    const quotaMeta = isSyncingStatus
      ? "正在同步最新状态…"
      : isQwen
        ? formatQwenMetaLine(lane, lane.usedToday)
        : isJimeng
          ? formatJimengMetaLine(lane, lane.usedToday)
          : isGemini
            ? formatGeminiMetaLine(lane, lane.usedToday)
            : isDoubao
              ? formatDoubaoMetaLine(lane, lane.usedToday)
              : "";

    return (
      <div
        data-testid={`lane-row-${lane.id}`}
        className={cn(
          "flex flex-col gap-1 px-3.5 py-2 transition-colors duration-150",
          !isLast && "border-b border-divider",
          lane.disabled ? "bg-sunken/40 text-muted opacity-75" : "bg-card hover:bg-sunken/70",
        )}
      >
        {/* Primary Horizontal Row */}
        <div className={cn("flex flex-wrap items-center justify-between gap-2", LANE_GRID_COLS)}>
          {/* Account Toggle & Name */}
          <div className="flex min-w-0 items-center gap-2">
            <Switch
              data-testid={`lane-toggle-${lane.id}`}
              size="small"
              checked={!lane.disabled}
              aria-label={`启用或停用 ${lane.title || `账号 #${lane.id}`}`}
              onCheckedChange={() =>
                fireIpc(() => Browser.browserRowAction(lane.id, "toggleDisabled"))
              }
            />
            <span
              className={cn(
                "min-w-0 max-w-[180px] truncate text-xs font-medium @[560px]:max-w-none",
                lane.disabled ? "text-subtle line-through" : "text-ink",
              )}
            >
              {lane.title || `账号 #${lane.id}`}
            </span>
            {(isQuotaTracked || isDoubao) && lane.creditsSynced && lane.memberLabel ? (
              <span
                className={cn(
                  "shrink-0 rounded-full border px-1.5 py-px text-[10px] font-medium leading-tight",
                  isPaidMemberTier(lane.memberTier)
                    ? "border-accent-border bg-accent-soft text-accent"
                    : "border-hairline bg-sunken text-muted",
                )}
              >
                {lane.memberLabel}
              </span>
            ) : null}
          </div>

          {/* Account Status */}
          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
            <Badge
              text={laneStateText(lane)}
              variant={laneTone(lane.state)}
              dot={isLaneWorking(lane.state)}
              pulseDot={isLaneWorking(lane.state)}
            />
            {lane.disabled && lane.state === "出图中" ? (
              <span className="text-[11px] text-status-warn">本单完成后停用</span>
            ) : null}
          </div>

          {/* Today Usage, Qwen/Jimeng/Gemini Credits/Refresh/Concurrency & Active Job */}
          {isQuotaTracked ? (
            <Tooltip content={quotaTooltip} side="top">
              <div className="flex min-w-0 flex-col gap-0.5">
                <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
                  <span
                    data-testid={
                      isQwen
                        ? `lane-qwen-credits-${lane.id}`
                        : isJimeng
                          ? `lane-jimeng-credits-${lane.id}`
                          : `lane-gemini-quota-${lane.id}`
                    }
                    className={cn(
                      "tnum max-w-full truncate text-[11px]",
                      creditTone === "danger"
                        ? "font-semibold text-status-danger"
                        : creditTone === "warn"
                          ? "font-semibold text-status-warn"
                          : creditTone === "ok"
                            ? "font-medium text-ink"
                            : "text-muted",
                    )}
                  >
                    {isQwen
                      ? formatQwenCreditsPrimary(lane)
                      : isJimeng
                        ? formatJimengCreditsPrimary(lane)
                        : formatGeminiQuotaPrimary(lane)}
                  </span>
                  {lane.creditsSynced && (lane.usagePct > 0 || lane.creditsTotal > 0) ? (
                    <div className="w-[56px] shrink-0">
                      <Progress
                        value={usageProgress}
                        tone={
                          isQwen
                            ? qwenProgressTone(lane)
                            : isJimeng
                              ? jimengProgressTone(lane)
                              : geminiProgressTone(lane)
                        }
                      />
                    </div>
                  ) : null}
                  {lane.hasJob ? (
                    <span className="tnum shrink-0 truncate text-[11px] font-medium text-accent">
                      {`${formatJobOrder(lane.job.taskIndex)}${lane.job.elapsed ? ` · ${lane.job.elapsed}` : ""}`}
                    </span>
                  ) : null}
                </div>
                <span
                  data-testid={
                    isQwen
                      ? `lane-qwen-meta-${lane.id}`
                      : isJimeng
                        ? `lane-jimeng-meta-${lane.id}`
                        : `lane-gemini-meta-${lane.id}`
                  }
                  className="tnum truncate text-[10.5px] text-subtle"
                >
                  {quotaMeta}
                </span>
              </div>
            </Tooltip>
          ) : isDoubao && lane.creditsSynced ? (
            <Tooltip content={quotaTooltip} side="top">
              <div className="flex min-w-0 flex-col gap-0.5">
                <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
                  <span
                    data-testid={`lane-doubao-status-${lane.id}`}
                    className={cn(
                      "tnum max-w-full truncate text-[11px]",
                      creditTone === "danger"
                        ? "font-semibold text-status-danger"
                        : creditTone === "warn"
                          ? "font-semibold text-status-warn"
                          : creditTone === "ok"
                            ? "font-medium text-ink"
                            : "text-muted",
                    )}
                  >
                    {formatDoubaoPrimary(lane)}
                  </span>
                  {lane.platformLimited || lane.usagePct > 0 || lane.creditsTotal > 0 ? (
                    <div className="w-[56px] shrink-0">
                      <Progress value={usageProgress} tone={doubaoProgressTone(lane)} />
                    </div>
                  ) : null}
                  {lane.hasJob ? (
                    <span className="tnum shrink-0 truncate text-[11px] font-medium text-accent">
                      {`${formatJobOrder(lane.job.taskIndex)}${lane.job.elapsed ? ` · ${lane.job.elapsed}` : ""}`}
                    </span>
                  ) : null}
                </div>
                <span
                  data-testid={`lane-doubao-meta-${lane.id}`}
                  className="tnum truncate text-[10.5px] text-subtle"
                >
                  {quotaMeta}
                </span>
              </div>
            </Tooltip>
          ) : (
            <Tooltip content={quotaTooltip} disabled={!quotaTooltip} side="top">
              <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
                <span className="tnum max-w-full truncate text-[11px] text-muted">
                  {lane.usageLabel
                    ? lane.usageLabel
                    : lane.cap > 0
                      ? `今日 ${lane.usedToday}/${lane.cap} · 成功 ${lane.successToday}`
                      : `今日 ${lane.usedToday} 次 · 成功 ${lane.successToday}`}
                </span>
                {lane.usagePct > 0 || lane.cap > 0 ? (
                  <div className="w-[64px] shrink-0">
                    <Progress value={usageProgress} />
                  </div>
                ) : null}
                {lane.hasJob ? (
                  <span className="tnum shrink-0 truncate text-[11px] font-medium text-accent">
                    {`${formatJobOrder(lane.job.taskIndex)}${lane.job.elapsed ? ` · ${lane.job.elapsed}` : ""}`}
                  </span>
                ) : null}
              </div>
            </Tooltip>
          )}

          {/* Quick Actions */}
          <div
            data-testid={`lane-actions-${lane.id}`}
            className="flex shrink-0 flex-wrap items-center justify-end gap-1"
          >
            {isQwen ? (
              <Tooltip content="同步该千问账号的用户名、实时积分、刷新时间与会员状态" side="top">
                <IconButton
                  data-testid={`lane-sync-qwen-${lane.id}`}
                  icon="refresh-cw"
                  size={24}
                  variant="ghost"
                  disabled={Boolean(lane.pending) || running}
                  aria-label={`同步 ${lane.title || `账号 #${lane.id}`} 千问状态`}
                  className={cn(isSyncingStatus && "animate-spin text-accent")}
                  onClick={() => void triggerAccountStatusSync("千问", () => Browser.syncQwenStatus([lane.id]))}
                />
              </Tooltip>
            ) : isDoubao ? (
              <Tooltip content="同步该豆包账号的用户名、订阅方案、剩余额度与限额状态" side="top">
                <IconButton
                  data-testid={`lane-sync-doubao-${lane.id}`}
                  icon="refresh-cw"
                  size={24}
                  variant="ghost"
                  disabled={Boolean(lane.pending) || running}
                  aria-label={`同步 ${lane.title || `账号 #${lane.id}`} 豆包状态`}
                  className={cn(isSyncingStatus && "animate-spin text-accent")}
                  onClick={() => void triggerAccountStatusSync("豆包", () => Browser.syncAccountStatus([lane.id]))}
                />
              </Tooltip>
            ) : isGemini ? (
              <Tooltip content="同步该 Gemini 账号的实时剩余额度、刷新时间、套餐与用户名" side="top">
                <IconButton
                  data-testid={`lane-sync-gemini-${lane.id}`}
                  icon="refresh-cw"
                  size={24}
                  variant="ghost"
                  disabled={Boolean(lane.pending) || running}
                  aria-label={`同步 ${lane.title || `账号 #${lane.id}`} Gemini 状态`}
                  className={cn(isSyncingStatus && "animate-spin text-accent")}
                  onClick={() => void triggerAccountStatusSync("Gemini", () => Browser.syncGeminiStatus([lane.id]))}
                />
              </Tooltip>
            ) : isJimeng ? (
              <Tooltip content="同步该即梦账号的用户名、实时积分与会员状态" side="top">
                <IconButton
                  data-testid={`lane-sync-jimeng-${lane.id}`}
                  icon="refresh-cw"
                  size={24}
                  variant="ghost"
                  disabled={Boolean(lane.pending) || running}
                  aria-label={`同步 ${lane.title || `账号 #${lane.id}`} 即梦状态`}
                  className={cn(isSyncingStatus && "animate-spin text-accent")}
                  onClick={() => void triggerAccountStatusSync("即梦", () => Browser.syncJimengStatus([lane.id]))}
                />
              </Tooltip>
            ) : null}
            <AccountViewButton accountId={lane.id} name={lane.title} iconOnly />
            {lane.state === "验证码" ? (
              <Button
                text="去验证"
                size="small"
                variant="primary"
                onClick={() => fireIpc(() => Browser.openBrowserDrawer(lane.id))}
              />
            ) : lane.pending && lane.pendingOp === "starting" ? (
              <Button text="打开中" size="small" variant="ghost" disabled busy />
            ) : lane.isRunning ? (
              <Button
                text={lane.pending && lane.pendingOp === "stopping" ? "关闭中" : "关闭"}
                size="small"
                variant="outline"
                disabled={Boolean(lane.pending) || running}
                busy={Boolean(lane.pending && lane.pendingOp === "stopping")}
                onClick={() => fireIpc(() => Browser.browserRowAction(lane.id, "stop"))}
              />
            ) : needsLogin ? (
              <Button
                text="打开登录"
                size="small"
                variant="outline"
                disabled={Boolean(lane.pending) || running}
                onClick={() => fireIpc(() => Browser.browserRowAction(lane.id, "launch"))}
              />
            ) : (
              <Button
                text="打开"
                size="small"
                variant="ghost"
                disabled={Boolean(lane.pending) || running}
                onClick={() => fireIpc(() => Browser.browserRowAction(lane.id, "launch"))}
              />
            )}

            {showClearCool ? (
              <Button
                text="清除冷却"
                size="small"
                variant="outline"
                onClick={() => fireIpc(() => Browser.browserRowAction(lane.id, "restore"))}
              />
            ) : null}

            {!running ? (
              <Button
                text="删除"
                size="small"
                variant="ghost"
                onClick={() => fireIpc(() => Browser.browserRowAction(lane.id, "delete"))}
              />
            ) : null}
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
    areAccountLanesEqual(prev.lane, next.lane),
);

export const CollapsedLanePill = memo(
  function CollapsedLanePill({ lane }: { lane: AccountLaneDTO }) {
    const isVerify = lane.state === "验证码";
    const isWorking = !lane.disabled && lane.state === "出图中";
    const isQwen = isQwenAccount(lane);
    const isDoubao = isDoubaoAccount(lane);
    const isGemini = isGeminiAccount(lane);
    const isJimeng = isJimengAccount(lane);
    const isQuotaTracked = isQwen || isGemini || isJimeng;
    const pillCredits = isQwen
      ? formatQwenCompactPillCredits(lane)
      : isJimeng
        ? formatJimengCompactPillCredits(lane)
        : isGemini
          ? formatGeminiCompactPillQuota(lane)
          : isDoubao
            ? formatDoubaoCompactPill(lane)
            : "";
    const creditTone = isQwen
      ? qwenCreditTone(lane)
      : isJimeng
        ? jimengCreditTone(lane)
        : isGemini
          ? geminiQuotaTone(lane)
          : isDoubao
            ? doubaoStatusTone(lane)
            : "muted";
    const dotClass = isVerify
      ? "bg-status-warn"
      : lane.disabled
        ? "bg-subtle"
        : isWorking
          ? "bg-accent"
          : isQuotaTracked && lane.creditsSynced && lane.creditsRemain === 0
            ? "bg-status-danger"
            : isDoubao && lane.creditsSynced && (lane.platformLimited || lane.creditsRemain === 0)
              ? "bg-status-danger"
              : lane.state === "空闲"
                ? "bg-status-ok"
                : lane.state === "今日已满" || lane.state === "额度不足" || lane.state === "离线"
                  ? "bg-status-danger"
                  : "bg-status-warn";

    const tooltipText = isVerify
      ? "点击打开内置浏览器完成验证"
      : isQwen
        ? buildQwenStatusTooltip(lane, { todayCount: lane.usedToday, successToday: lane.successToday })
        : isJimeng
          ? buildJimengStatusTooltip(lane, { todayCount: lane.usedToday, successToday: lane.successToday })
          : isGemini
            ? buildGeminiStatusTooltip(lane, { todayCount: lane.usedToday, successToday: lane.successToday })
            : isDoubao
              ? buildDoubaoStatusTooltip(lane, { todayCount: lane.usedToday, successToday: lane.successToday })
              : "";

    return (
      <Tooltip content={tooltipText} disabled={!tooltipText} side="top">
        <button
          type="button"
          data-testid={`lane-pill-${lane.id}`}
          onClick={() =>
            isVerify
              ? fireIpc(() => Browser.openBrowserDrawer(lane.id))
              : fireIpc(() => Browser.browserRowAction(lane.id, "toggleDisabled"))
          }
          className={cn(
            "inline-flex cursor-pointer items-center gap-1.5 rounded-full border px-2 py-0.5 transition-[background-color,border-color,transform] duration-150 select-none active:scale-[0.97]",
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
            <span className="text-[10px] font-semibold text-status-warn">去验证</span>
          ) : isWorking && lane.hasJob ? (
            <span className="tnum text-[10px] font-semibold text-accent">
              {`${formatJobOrder(lane.job.taskIndex)}${lane.job.elapsed ? ` ${lane.job.elapsed}` : ""}`}
            </span>
          ) : pillCredits ? (
            <span
              className={cn(
                "tnum text-[10px] font-semibold",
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
          {!isVerify && lane.disabled ? <span className="text-[10px] text-subtle">已停用</span> : null}
        </button>
      </Tooltip>
    );
  },
  (prev, next) => areAccountLanesEqual(prev.lane, next.lane),
);
