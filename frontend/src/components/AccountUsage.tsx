import { Progress, Tooltip } from "@/components/ui";
import { quotaFormatFor } from "@/lib/accountQuota";
import { cn } from "@/lib/cn";
import type { AccountLaneDTO, BrowserRowDTO } from "@/store";

/** Keep quota, refresh time and usage identical across the pool and workbench. */
export function AccountUsage({ item }: { item: AccountLaneDTO | BrowserRowDTO }) {
  const lane = "usedToday" in item ? item : null;
  const today = "usedToday" in item ? item.usedToday : item.todayCount;
  const format = quotaFormatFor(item);
  const kind = format?.kind;
  const prefix = lane ? "lane" : "browser";
  const unit = kind === "doubao" ? "status" : kind === "gemini" ? "quota" : "credits";
  const showQuota = format && (kind !== "doubao" || item.creditsSynced);
  const tone = showQuota ? format.tone(item) : "muted";
  const summary = showQuota
    ? format.primary(item)
    : lane
      ? `今日 ${today}${lane.cap > 0 ? "/" + lane.cap : " 次"}`
      : item.usageLabel || `${today} 次`;
  const details = showQuota ? format.details(item, today) : [];
  if (!lane) {
    if (kind === "doubao" && !item.creditsSynced) details.push("免费动态限额待同步");
    if (kind === "doubao" && item.creditsSynced && !item.resetCardCount) details.push("重置卡 0 张");
    if (item.creditsSyncedLabel) details.push(item.creditsSyncedLabel);
  } else if (item.pending && item.pendingOp === "syncing_status") {
    details.splice(0, details.length, "正在同步最新状态…");
  }
  const estimate =
    !lane && (kind === "qwen" || kind === "jimeng") && item.creditsSynced && item.creditsRemain >= 0
      ? Math.floor(item.creditsRemain / Math.max(1, item.creditCost || 1))
      : null;
  const exhausted = item.creditsSynced && (item.creditsRemain === 0 || item.platformLimited);
  const progress = exhausted
    ? 1
    : item.usagePct > 0
      ? item.usagePct / 100
      : lane && lane.cap > 0
        ? today / lane.cap
        : 0;
  const hasProgress = showQuota
    ? item.creditsSynced && (item.platformLimited || item.usagePct > 0 || item.creditsTotal > 0)
    : progress > 0;
  const tip = format?.tooltip(item, {
    todayCount: today,
    successToday: lane?.successToday,
    failedToday: lane?.failedToday,
    cooldownAt: lane?.cooldownAt,
  });
  return (
    <Tooltip content={tip || summary} side="top">
      <div className="tnum flex min-w-0 flex-col gap-1 [overflow-wrap:anywhere]">
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
          <span
            data-testid={showQuota ? `${prefix}-${kind}-${unit}-${item.id}` : undefined}
            className={cn(
              "text-xs",
              tone === "danger"
                ? "font-medium text-status-danger"
                : tone === "warn"
                  ? "font-medium text-status-warn"
                  : "text-ink",
            )}
          >
            {summary}
          </span>
          {lane && !showQuota && <span className="hidden text-[11px] text-muted @[480px]:inline">成功 {lane.successToday}</span>}
          {estimate !== null && <span className="text-[11px] text-muted">约 {estimate} 张</span>}
          {!lane && item.creditsSynced && item.memberLabel && !summary.includes(item.memberLabel) && (
            <span className="text-[11px] text-muted">{item.memberLabel}</span>
          )}
          {lane?.hasJob && (
            <span className="text-[11px] font-medium text-accent">
              #{Math.max(1, lane.job.taskIndex)} {lane.job.elapsed}
            </span>
          )}
        </div>
        {hasProgress && (
          <Progress
            className="max-w-[112px]"
            size="xs"
            value={progress}
            tone={
              format?.progress(item) ?? (progress >= 0.95 ? "danger" : progress >= 0.8 ? "warn" : "accent")
            }
            aria-label={showQuota ? "额度已用" : "今日用量"}
          />
        )}
        {details.length > 0 && (
          <div
            data-testid={`${prefix}-${kind}-meta-${item.id}`}
            className={cn(
              "text-[11px] leading-snug text-muted",
              lane ? "truncate" : "flex flex-wrap gap-x-2",
            )}
          >
            {details.map((detail, i) => (
              <span key={i} className={lane ? "mr-1.5" : undefined}>
                {detail}{" "}
              </span>
            ))}
          </div>
        )}
      </div>
    </Tooltip>
  );
}
