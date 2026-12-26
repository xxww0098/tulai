import { IconButton, Progress, Tooltip } from "@/components/ui";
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
  if (!(update.visible && update.version) && !update.deferred) return null;

  const progress = describeUpdateProgress(update);
  const label = update.deferred ? "等待更新" : `${progress.active ? "更新" : "新版本"} v${update.version}`;
  const details = progress.active
    ? [progress.stageLabel, progress.percentLabel, progress.speedText, progress.etaText].filter(Boolean)
    : [label];
  const tone =
    progress.tone === "warn"
      ? "text-status-warn"
      : progress.tone === "success"
        ? "text-status-ok"
        : "text-accent";

  return (
    <div className="mb-1 flex w-full items-center gap-1 rounded-[10px] bg-rail-hover">
      <Tooltip content={details.join("，")} side="right">
        <button
          type="button"
          data-testid="sidebar-update-card"
          aria-label={`查看更新，${details.join("，")}`}
          onClick={onOpenSettings}
          className={cn(
            "tnum flex min-w-0 flex-1 cursor-pointer flex-col gap-1.5 rounded-[10px] py-2 text-left text-xs font-medium hover:bg-rail-active",
            folded ? "items-center px-0.5 text-[11px]" : "px-2.5",
          )}
        >
          <span
            className={cn("flex w-full items-center gap-1", folded ? "justify-center" : "justify-between")}
          >
            {!folded && <span className="truncate text-ink">{label}</span>}
            {progress.active ? (
              <span data-testid="sidebar-update-percent" className={tone}>
                {progress.compactPercent}
              </span>
            ) : folded ? (
              <span className={tone}>更新</span>
            ) : null}
          </span>
          {progress.active && (
            <>
              <Progress
                data-testid="sidebar-update-progress"
                size="xs"
                value={progress.fraction}
                indeterminate={progress.indeterminate}
                tone={progress.tone}
                aria-label="侧边栏更新进度"
              />
              {!folded && (
                <span className="flex w-full flex-wrap justify-between gap-x-1 text-[11px] font-normal text-muted">
                  {progress.speedText ? (
                    <>
                      <span>{progress.speedText}</span>
                      {progress.etaText && <span>{progress.etaText}</span>}
                    </>
                  ) : (
                    <span>{progress.stalled ? "等待响应…" : progress.stageLabel}</span>
                  )}
                </span>
              )}
            </>
          )}
        </button>
      </Tooltip>
      {!folded && !progress.active && (
        <Tooltip content="忽略此版本" side="right">
          <IconButton
            icon="x"
            size="xs"
            variant="ghost"
            aria-label="忽略"
            onClick={() => fireIpc(() => Core.updateAction("dismiss"))}
          />
        </Tooltip>
      )}
    </div>
  );
}
