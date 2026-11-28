import { Button, Progress, Tooltip } from "@/components/ui";
import { cn } from "@/lib/cn";
import { Core, fireIpc } from "@/lib/ipc";
import { describeUpdateProgress } from "@/lib/updateProgress";
import type { UpdateStateDTO } from "@/store";

export function UpdateNoticeBanner({
  update,
  folded,
  onOpenSettings,
}: {
  update: UpdateStateDTO;
  folded: boolean;
  onOpenSettings: () => void;
}) {
  const showSidebarUpdate = Boolean((update.visible && update.version) || update.deferred);
  if (!showSidebarUpdate) return null;

  const updateProg = describeUpdateProgress(update);
  const sidebarUpdateTooltip = updateProg.active
    ? [
        updateProg.stageLabel,
        updateProg.percentLabel,
        updateProg.speedText,
        updateProg.etaText,
      ]
        .filter(Boolean)
        .join(" · ")
    : `发现新版本 v${update.version}`;

  const card = (
    <div
      role="button"
      tabIndex={0}
      data-testid="sidebar-update-card"
      onClick={onOpenSettings}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          onOpenSettings();
        }
      }}
      className={cn(
        "animate-tulai-banner-in mb-1 flex cursor-pointer flex-col gap-1.5 rounded-[12px] border p-2 transition-colors",
        updateProg.tone === "warn"
          ? "border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] hover:opacity-90"
          : updateProg.tone === "success"
            ? "border-[var(--status-ok-border)] bg-[var(--status-ok-bg)] hover:opacity-90"
            : "border-accent-border bg-accent-soft hover:bg-accent-border/35",
        folded && "w-full items-center px-1.5 py-1.5",
      )}
    >
      {updateProg.active ? (
        folded ? (
          <>
            <span
              className={cn(
                "tnum text-[10px] leading-none font-semibold",
                updateProg.tone === "warn"
                  ? "text-status-warn"
                  : updateProg.tone === "success"
                    ? "text-status-ok"
                    : "text-accent",
              )}
            >
              {updateProg.compactPercent}
            </span>
            <Progress
              size="xs"
              value={updateProg.fraction}
              indeterminate={updateProg.indeterminate}
              active={updateProg.shimmerActive}
              tone={updateProg.tone}
              aria-label="侧边栏更新进度"
            />
          </>
        ) : (
          <>
            <div className="flex items-center justify-between gap-1">
              <span
                className={cn(
                  "min-w-0 truncate text-[11px] font-medium",
                  updateProg.tone === "warn"
                    ? "text-status-warn"
                    : updateProg.tone === "success"
                      ? "text-status-ok"
                      : "text-accent",
                )}
              >
                {updateProg.phase === "deferred"
                  ? "等待更新"
                  : update.version
                    ? `更新 v${update.version}`
                    : "正在更新"}
              </span>
              <span
                data-testid="sidebar-update-percent"
                className={cn(
                  "tnum shrink-0 text-[10px] font-semibold",
                  updateProg.tone === "warn"
                    ? "text-status-warn"
                    : updateProg.tone === "success"
                      ? "text-status-ok"
                      : "text-accent",
                )}
              >
                {updateProg.compactPercent}
              </span>
            </div>
            <Progress
              data-testid="sidebar-update-progress"
              size="xs"
              value={updateProg.fraction}
              indeterminate={updateProg.indeterminate}
              active={updateProg.shimmerActive}
              tone={updateProg.tone}
              aria-label="侧边栏更新进度"
            />
            <span className="tnum truncate text-[10px] text-muted">
              {updateProg.speedText
                ? updateProg.etaText
                  ? `${updateProg.speedText} · ${updateProg.etaText}`
                  : updateProg.speedText
                : updateProg.stalled
                  ? "等待响应中…"
                  : updateProg.stageLabel}
            </span>
          </>
        )
      ) : (
        <>
          <span className="tnum text-[11px] font-medium text-accent">
            {folded ? "更新" : `新版本 v${update.version}`}
          </span>
          {!folded ? (
            <div className="flex items-center gap-1">
              <Button
                text="查看"
                size="xs"
                variant="ghost"
                onClick={(e) => {
                  e.stopPropagation();
                  onOpenSettings();
                }}
              />
              <Button
                text="忽略"
                size="xs"
                variant="ghost"
                onClick={(e) => {
                  e.stopPropagation();
                  fireIpc(() => Core.updateAction("dismiss"));
                }}
              />
            </div>
          ) : null}
        </>
      )}
    </div>
  );

  return folded ? (
    <Tooltip content={sidebarUpdateTooltip} side="right">
      {card}
    </Tooltip>
  ) : (
    card
  );
}
