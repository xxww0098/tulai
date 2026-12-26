import { memo, useMemo, type MouseEvent as ReactMouseEvent } from "react";
import { HoverPreviewTarget, clearHoverPreview } from "@/components/HoverPreview";
import { DotMatrixImageBox } from "@/components/dotmatrix/DotMatrixImageBox";
import { Badge, Button, ContextMenu, Icon, Tooltip, type MenuActionItem } from "@/components/ui";
import { toThumbUrl } from "@/lib/assets";
import { cn } from "@/lib/cn";
import { Browser, Core, Workbench, fireIpc, isMyGoRuntime } from "@/lib/ipc";
import {
  deleteWorkbenchResult,
  openInImageEdit,
  requeueWorkbenchDone,
  showToast,
  type ResultTileDTO,
} from "@/store";
import { GenerationStageCard, areResultTilesEqual } from "./GenerationStageCard";

async function copyTileImage(path: string): Promise<void> {
  if (!path || !isMyGoRuntime()) return;
  try {
    await Core.copyImage(path);
    showToast("已复制图片到剪贴板", "success");
  } catch (err) {
    showToast("复制图片失败", "error", err instanceof Error ? err.message : undefined);
  }
}

export function formatOrderNo(taskIndex: number): string {
  const num = taskIndex > 0 ? taskIndex : 1;
  return `#${num}`;
}

function tileBadgeVariant(status?: string): "success" | "warn" | "danger" | "accent" | "neutral" {
  switch (status) {
    case "完成":
    case "已完成":
      return "success";
    case "进行中":
    case "生成中":
    case "排队中":
    case "重试中":
      return "accent";
    case "需要人工验证":
    case "需核对":
    case "待验证":
      return "warn";
    case "失败":
    case "已取消":
      return "danger";
    default:
      return "neutral";
  }
}

interface TileMenuContext {
  running: boolean;
  mode: string;
  batchMode: number;
}

function buildTileMenuItems(tile: ResultTileDTO, ctx: TileMenuContext): MenuActionItem[] {
  const groups: MenuActionItem[][] = [];
  const promptText = (tile.prompt || "").trim();

  if (tile.path) {
    groups.push([
      {
        id: "open",
        label: "系统默认打开",
        icon: "external-link",
        onSelect: () => {
          if (tile.path) fireIpc(() => Core.openPath(tile.path));
        },
      },
      {
        id: "reveal",
        label: "在文件夹中显示",
        icon: "folder-open",
        onSelect: () => {
          if (tile.path) fireIpc(() => Core.revealPath(tile.path));
        },
      },
    ]);
  }

  const copyGroup: MenuActionItem[] = [];
  if (tile.path) {
    copyGroup.push(
      {
        id: "copy-image",
        label: "复制图片",
        icon: "image",
        onSelect: () => {
          clearHoverPreview();
          if (tile.path) void copyTileImage(tile.path);
        },
      },
      {
        id: "copy-path",
        label: "复制路径",
        icon: "copy",
        onSelect: () => {
          if (!tile.path) return;
          fireIpc(() => Core.copyText(tile.path));
          showToast("已复制图片路径", "success");
        },
      },
    );
  }
  if (promptText) {
    copyGroup.push({
      id: "copy-prompt",
      label: "复制提示词",
      icon: "file-text",
      onSelect: () => {
        fireIpc(() => Core.copyText(promptText));
        showToast("已复制提示词", "success");
      },
    });
  }
  if (copyGroup.length > 0) groups.push(copyGroup);

  const workflowGroup: MenuActionItem[] = [];
  if (tile.path && !ctx.running && ctx.mode !== "wash") {
    const isFission = ctx.mode === "fission";
    workflowGroup.push({
      id: "use-as-source",
      label: isFission ? "作为裂变母图" : "作为参考图",
      icon: "rotate-ccw",
      onSelect: () => {
        clearHoverPreview();
        if (!tile.path) return;
        fireIpc(() => Workbench.addWorkbenchSources([tile.path]));
        if (isFission || ctx.batchMode === 1) {
          showToast(isFission ? "已加入裂变母图" : "已加入参考图", "success");
        }
      },
    });
  }
  if (tile.canRewash) {
    workflowGroup.push({
      id: "rewash",
      label: "放回待洗",
      icon: "rotate-ccw",
      onSelect: () => {
        clearHoverPreview();
        void requeueWorkbenchDone([tile.taskIndex]);
      },
    });
  }
  if (tile.path) {
    workflowGroup.push({
      id: "send-to-edit",
      label: "发送到批处理",
      icon: "sliders-horizontal",
      onSelect: () => {
        clearHoverPreview();
        if (tile.path) void openInImageEdit(tile.path);
      },
    });
  }
  if (tile.canReplace) {
    workflowGroup.push({
      id: "replace",
      label: "替换原图",
      icon: "replace",
      onSelect: () => {
        fireIpc(() => Workbench.replaceResultImage(tile.taskIndex));
      },
    });
  }
  if (tile.actionText) {
    workflowGroup.push({
      id: "retry",
      label: tile.actionText,
      icon: "refresh-cw",
      onSelect: () => {
        fireIpc(() => Workbench.applyResultAction(tile.taskIndex, tile.actionKey));
      },
    });
  }
  if (workflowGroup.length > 0) groups.push(workflowGroup);

  if (!ctx.running) {
    groups.push([
      {
        id: "remove-from-list",
        label: "移除",
        icon: "x",
        danger: true,
        onSelect: () => {
          clearHoverPreview();
          void deleteWorkbenchResult(tile.taskIndex, tile.path || "", false);
        },
      },
    ]);
  }

  const items: MenuActionItem[] = [];
  for (let i = 0; i < groups.length; i++) {
    if (i > 0) items.push({ type: "separator", id: `sep-${i}` });
    items.push(...groups[i]);
  }
  return items;
}

export const ResultTileCard = memo(
  function ResultTileCard({
    tile,
    kind = "done",
    activePlatform,
    running = false,
    mode = "wash",
    batchMode = 0,
    selectMode = false,
    selected = false,
    initialSettled = true,
    staggerDelayMs = 0,
    onToggleSelect,
  }: {
    tile: ResultTileDTO;
    kind?: "done" | "issue" | "active" | "queued";
    activePlatform?: string;
    running?: boolean;
    mode?: string;
    batchMode?: number;
    selectMode?: boolean;
    selected?: boolean;
    initialSettled?: boolean;
    staggerDelayMs?: number;
    onToggleSelect?: (taskIndex: number, shiftKey: boolean) => void;
  }) {
    const isDoneTile = kind === "done";
    const live = kind === "active" || kind === "queued";
    const rawImgSrc = live || (kind === "issue" && !tile.fileUrl) ? tile.srcUrl : tile.fileUrl;
    const thumbSrc = toThumbUrl(rawImgSrc, 360);
    const isIssueWithoutOutput = kind === "issue" && !tile.fileUrl;
    const menuItems = useMemo(
      () => buildTileMenuItems(tile, { running, mode, batchMode }),
      [tile, running, mode, batchMode],
    );
    const hasContextActions = !live && menuItems.length > 0;
    // Issue cards without output render their reason & action inside the dot-matrix
    // error overlay, so the footer must not repeat the same copy.
    const stageOwnsIssueCopy = isIssueWithoutOutput;
    const footerActionText = stageOwnsIssueCopy ? "" : tile.actionText;
    const hasFooterActions = Boolean(footerActionText || (kind === "active" && tile.accountId > 0));

    const subtitleText = [
      tile.accountName || tile.platform,
      tile.platform && tile.accountName && tile.platform !== activePlatform ? tile.platform : "",
      tile.elapsed,
    ]
      .filter(Boolean)
      .join("  ");
    const metaText = [
      tile.accountName,
      tile.elapsed,
      tile.platform && tile.platform !== activePlatform ? tile.platform : "",
    ]
      .filter(Boolean)
      .join("  ");

    const handleArtworkClick = (e: ReactMouseEvent<HTMLDivElement>) => {
      clearHoverPreview();
      if (kind === "done" && tile.canRewash && (selectMode || e.shiftKey) && onToggleSelect) {
        e.preventDefault();
        onToggleSelect(tile.taskIndex, e.shiftKey);
        return;
      }
      if (!live && tile.path) {
        fireIpc(() => Workbench.setPreviewPath(tile.path));
      }
    };

    const cardBody = (
      <HoverPreviewTarget
        previewKey={`tile-${kind}-${tile.taskIndex}-${tile.path || ""}`}
        src={rawImgSrc}
        title={tile.title || `任务 ${formatOrderNo(tile.taskIndex)}`}
        subtitle={subtitleText}
        note={isDoneTile ? tile.qualityNote : tile.reason || tile.qualityNote}
        badge={
          live ? "输入源图" : kind === "issue"
            ? tile.status || "异常"
            : tile.qualityNote
              ? "质检提醒"
              : "已出图"
        }
        badgeVariant={live ? "neutral" : kind === "issue" || tile.qualityNote ? "warn" : "success"}
        className="min-w-0"
      >
        <div
          data-testid={`result-tile-card-${tile.taskIndex}`}
          className={cn(
            "group overflow-hidden rounded-[12px] border transition-[border-color,background-color] duration-150",
            selected
              ? "border-accent bg-accent-soft"
              : "border-hairline bg-card-header hover:border-strong dark:bg-sunken",
          )}
        >
          {/* Square compact artwork stage */}
          <div className="relative aspect-square w-full overflow-hidden bg-sunken dark:bg-media">
            <div
              role={(!live && tile.path) || selectMode ? "button" : undefined}
              tabIndex={(!live && tile.path) || selectMode ? 0 : undefined}
              onClick={handleArtworkClick}
              onKeyDown={(e) => {
                if (e.currentTarget !== e.target || e.nativeEvent.isComposing) return;
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  clearHoverPreview();
                  if (kind === "done" && tile.canRewash && selectMode && onToggleSelect) {
                    onToggleSelect(tile.taskIndex, e.shiftKey);
                  } else if (!live && tile.path) {
                    fireIpc(() => Workbench.setPreviewPath(tile.path));
                  }
                }
              }}
              className={cn(
                "flex h-full w-full items-center justify-center p-1",
                (!live && tile.path) || selectMode ? "cursor-pointer" : "cursor-default",
              )}
            >
              {live ? (
                <GenerationStageCard tile={tile} />
              ) : isIssueWithoutOutput ? (
                <DotMatrixImageBox
                  status="error"
                  errorText={tile.reason || tile.status || "生成失败"}
                  onRetry={
                    tile.actionText
                      ? () => fireIpc(() => Workbench.applyResultAction(tile.taskIndex, tile.actionKey))
                      : undefined
                  }
                  retryLabel={tile.actionText || "重试"}
                  cornerRadius={10}
                  className="h-full w-full"
                  boxClassName="h-full w-full"
                  data-testid={`issue-dotmatrix-${tile.taskIndex}`}
                />
              ) : thumbSrc ? (
                <DotMatrixImageBox
                  src={thumbSrc}
                  alt={tile.title || `任务 ${formatOrderNo(tile.taskIndex)}`}
                  initialSettled={initialSettled}
                  forceReveal={!initialSettled}
                  staggerDelayMs={staggerDelayMs}
                  cornerRadius={10}
                  fit="contain"
                  transparentWhenSettled
                  className="h-full w-full"
                  boxClassName="h-full w-full"
                  imgTestId={`result-tile-image-${tile.taskIndex}`}
                  data-testid={`done-dotmatrix-${tile.taskIndex}`}
                />
              ) : (
                <Icon name="image" size={22} className="text-subtle" />
              )}
            </div>

            {/* Top-left issue badge on issue tiles */}
            {kind === "issue" ? (
              <div className="absolute top-1 left-1 z-10">
                <Badge text={tile.status || "-"} variant={tileBadgeVariant(tile.status)} />
              </div>
            ) : null}
          </div>

          {/* Done thumbnails render image-only; live/issue cards keep compact status & action footer */}
          {!isDoneTile ? (
            <div className="flex items-center justify-between gap-1 border-t border-divider px-2.5 py-1.5">
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="truncate text-[11px] font-medium text-ink">
                  {live ? `${formatOrderNo(tile.taskIndex)} ${tile.title || tile.prompt || "生成任务"}` : tile.title || `任务 ${formatOrderNo(tile.taskIndex)}`}
                </span>
                {metaText ? (
                  <span className="tnum truncate text-[11px] text-subtle">{metaText}</span>
                ) : null}
                {tile.reason && !stageOwnsIssueCopy ? (
                  <span className="select-text truncate text-[11px] text-status-danger">
                    {tile.reason}
                  </span>
                ) : tile.qualityNote ? (
                  <Tooltip content={tile.qualityNote} side="top">
                    <span
                      tabIndex={0}
                      data-testid={`quality-note-${tile.taskIndex}`}
                      className="select-text truncate rounded text-[11px] text-status-warn focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]"
                    >
                      {tile.qualityNote}
                    </span>
                  </Tooltip>
                ) : null}
              </div>

              {hasFooterActions ? (
                <div className="flex shrink-0 items-center gap-0.5">
                  {footerActionText ? (
                    <Button
                      text={footerActionText}
                      size="xs"
                      variant="outline"
                      onClick={() => fireIpc(() => Workbench.applyResultAction(tile.taskIndex, tile.actionKey))}
                    />
                  ) : null}
                  {kind === "active" && tile.accountId > 0 ? (
                    <Button
                      text={tile.status === "需要人工验证" ? "去验证" : "查看画面"}
                      size="xs"
                      variant="ghost"
                      onClick={() => fireIpc(() => Browser.openBrowserDrawer(tile.accountId))}
                    />
                  ) : null}
                </div>
              ) : null}
            </div>
          ) : null}
        </div>
      </HoverPreviewTarget>
    );

    return (
      <div className="min-w-0" data-testid={`result-slot-${tile.taskIndex}`}>
        <ContextMenu key={tile.actionKey || tile.key} disabled={!hasContextActions} items={menuItems}>
          {cardBody}
        </ContextMenu>
      </div>
    );
  },
  (prev, next) =>
    prev.kind === next.kind &&
    prev.activePlatform === next.activePlatform &&
    prev.running === next.running &&
    prev.mode === next.mode &&
    prev.batchMode === next.batchMode &&
    prev.selectMode === next.selectMode &&
    prev.selected === next.selected &&
    prev.initialSettled === next.initialSettled &&
    prev.staggerDelayMs === next.staggerDelayMs &&
    prev.onToggleSelect === next.onToggleSelect &&
    areResultTilesEqual(prev.tile, next.tile),
);

export const PendingQueueTile = memo(
  function PendingQueueTile({ tile }: { tile: ResultTileDTO }) {
    const thumbSrc = toThumbUrl(tile.srcUrl, 360);
    const rewashCount = tile.rewashCount ?? 0;

    return (
      <HoverPreviewTarget
        previewKey={`pending-${tile.taskIndex}-${tile.srcUrl || ""}`}
        src={tile.srcUrl}
        title={tile.title || `任务 ${formatOrderNo(tile.taskIndex)}`}
        subtitle={
          rewashCount > 0
            ? `二次清洗（第 ${rewashCount + 1} 次排队）`
            : "排队等待空闲账号"
        }
        badge={rewashCount > 0 ? "二次洗" : "排队中"}
        badgeVariant={rewashCount > 0 ? "warn" : "neutral"}
        className="min-w-0"
      >
        <div
          data-testid={`pending-tile-${tile.taskIndex}`}
          className="group overflow-hidden rounded-[12px] border border-dashed border-strong/80 bg-card-header transition-colors duration-150 hover:border-strong dark:bg-sunken"
        >
          <div className="relative aspect-square w-full overflow-hidden bg-sunken dark:bg-media">
            <div className="flex h-full w-full items-center justify-center p-1">
              {thumbSrc ? (
                <img
                  src={thumbSrc}
                  alt={tile.title || `任务 ${formatOrderNo(tile.taskIndex)}`}
                  loading="lazy"
                  decoding="async"
                  className="h-full w-full object-contain opacity-90 transition-transform duration-200 ease-[cubic-bezier(0.16,1,0.3,1)] group-hover:scale-[1.03]"
                />
              ) : (
                <div className="flex flex-col items-center gap-1 px-1">
                  <Icon name="clock" size={14} className="text-subtle" />
                  {tile.prompt ? (
                    <span className="line-clamp-2 text-center text-[11px] leading-tight text-muted">
                      {tile.prompt}
                    </span>
                  ) : null}
                </div>
              )}
            </div>

            <span className="tnum absolute top-[3px] left-[3px] rounded bg-slate-900/75 px-1 py-0.5 text-[11px] font-semibold leading-none text-white">
              {formatOrderNo(tile.taskIndex)}
            </span>

            {rewashCount > 0 ? (
              <span className="absolute bottom-[3px] left-[3px] rounded bg-amber-600/95 px-1 py-0.5 text-[10px] font-semibold leading-none text-white">
                二次洗
              </span>
            ) : null}
          </div>

          <div className="truncate border-t border-divider px-1.5 py-0.5 text-[11px] text-muted">
            {tile.title || `任务 ${formatOrderNo(tile.taskIndex)}`}
          </div>
        </div>
      </HoverPreviewTarget>
    );
  },
  (prev, next) => areResultTilesEqual(prev.tile, next.tile),
);
