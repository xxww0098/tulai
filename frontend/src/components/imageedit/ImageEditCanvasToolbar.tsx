import { Button, Icon, IconButton, Slider, Switch, Tooltip, TooltipGroup } from "@/components/ui";
import { cn } from "@/lib/cn";

export function ImageEditCanvasToolbar({
  hasSelection,
  localZoom,
  srcW,
  srcH,
  outW,
  outH,
  compare,
  effectiveSplit,
  hasFiles,
  onZoomStep,
  onResetView,
  onToggleCompare,
  onSplitLive,
  onSplitCommit,
  onEnterGridMode,
}: {
  hasSelection: boolean;
  localZoom: number;
  srcW: number;
  srcH: number;
  outW: number;
  outH: number;
  compare: boolean;
  effectiveSplit: number;
  hasFiles: boolean;
  onZoomStep: (factor: number) => void;
  onResetView: () => void;
  onToggleCompare: (checked: boolean) => void;
  onSplitLive: (pct: number) => void;
  onSplitCommit: (pct: number) => void;
  onEnterGridMode: () => void;
}) {
  return (
    <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-darkroom-border bg-darkroom-bar px-3.5 py-2">
      <TooltipGroup className="flex flex-wrap items-center gap-1.5">
        <Tooltip content="缩小" shortcut="-" side="bottom">
          <IconButton
            icon="zoom-out"
            size={24}
            variant="ghost"
            aria-label="缩小"
            disabled={!hasSelection}
            onClick={() => onZoomStep(0.8)}
            className="text-slate-300 hover:bg-slate-800 hover:text-white"
          />
        </Tooltip>
        <span
          data-testid="edit-zoom-label"
          className="tnum w-[44px] text-center text-xs font-medium text-slate-200"
        >
          {`${Math.round(localZoom * 100)}%`}
        </span>
        <Tooltip content="放大" shortcut="+" side="bottom">
          <IconButton
            icon="zoom-in"
            size={24}
            variant="ghost"
            aria-label="放大"
            disabled={!hasSelection}
            onClick={() => onZoomStep(1.25)}
            className="text-slate-300 hover:bg-slate-800 hover:text-white"
          />
        </Tooltip>
        <Button
          text="适应"
          size="xs"
          variant="ghost"
          disabled={!hasSelection}
          onClick={onResetView}
          className="text-slate-300 hover:bg-slate-800 hover:text-white"
        />

        {hasSelection ? (
          <span
            data-testid="edit-dims-pill"
            className="tnum rounded-full border border-slate-700/70 bg-darkroom-surface px-2.5 py-0.5 text-[11px] text-slate-300"
          >
            {`${srcW}×${srcH} → ${outW || srcW}×${outH || srcH}`}
          </span>
        ) : null}
      </TooltipGroup>

      <div className="flex items-center gap-2.5">
        <div className="flex items-center gap-1.5">
          <Switch
            size="small"
            data-testid="edit-compare-switch"
            aria-label="原图对比"
            disabled={!hasSelection}
            checked={compare}
            onCheckedChange={onToggleCompare}
          />
          <span className="text-xs text-slate-200 select-none">原图对比</span>
        </div>

        {compare ? (
          <div className="animate-tulai-banner-in flex items-center gap-1.5">
            <div className="w-[96px]">
              <Slider
                data-testid="edit-split-slider"
                aria-label="原图对比比例"
                min={5}
                max={95}
                step={1}
                value={effectiveSplit}
                onValueChange={onSplitLive}
                onValueCommit={onSplitCommit}
              />
            </div>
            <span
              data-testid="edit-split-value"
              className="tnum w-[30px] text-right text-[11px] text-slate-400"
            >
              {`${Math.round(effectiveSplit)}%`}
            </span>
          </div>
        ) : null}

        {hasFiles ? (
          <Tooltip content="网格批览" shortcut="G" side="bottom">
            <Button
              text="网格批览"
              size="xs"
              icon="layout-grid"
              variant="ghost"
              data-testid="edit-canvas-grid-btn"
              aria-label="进入网格批览"
              onClick={onEnterGridMode}
              className="text-slate-300 hover:bg-slate-800 hover:text-white"
            />
          </Tooltip>
        ) : null}
      </div>
    </div>
  );
}

export function ImageEditStageOverlays({
  totalFiles,
  fileIndex,
  fileName,
  isPicked,
  onPrevFile,
  onNextFile,
  onTogglePickCurrent,
  previewPending,
  spacePanning,
  isCropMode,
  hasActiveCropBox,
  uniformCrop,
  hasCustomCrop,
  safeZoom,
}: {
  totalFiles?: number;
  fileIndex?: number;
  fileName?: string;
  isPicked?: boolean;
  onPrevFile?: () => void;
  onNextFile?: () => void;
  onTogglePickCurrent?: () => void;
  previewPending: boolean;
  spacePanning: boolean;
  isCropMode: boolean;
  hasActiveCropBox: boolean;
  uniformCrop?: boolean;
  hasCustomCrop?: boolean;
  safeZoom: number;
}) {
  return (
    <>
      {/* Top-left Floating Batch Context Pill */}
      {totalFiles !== undefined && totalFiles > 0 ? (
        <div
          data-testid="edit-stage-context-pill"
          onPointerDown={(e) => e.stopPropagation()}
          onDoubleClick={(e) => e.stopPropagation()}
          className="absolute top-3 left-3 z-30 flex max-w-[min(380px,calc(100%-120px))] items-center gap-1.5 rounded-full border border-slate-700/80 bg-darkroom-bg/88 px-2.5 py-1 text-[11px] text-slate-200 shadow-md backdrop-blur-[2px]"
        >
          {totalFiles > 1 && (onPrevFile || onNextFile) ? (
            <TooltipGroup className="flex items-center gap-0.5">
              <Tooltip content="上一张" shortcut="←" side="bottom">
                <button
                  type="button"
                  aria-label="上一张"
                  disabled={!onPrevFile || (fileIndex ?? 0) <= 0}
                  onClick={(e) => {
                    e.stopPropagation();
                    onPrevFile?.();
                  }}
                  className="inline-flex size-5 cursor-pointer items-center justify-center rounded-full text-slate-300 transition-colors hover:bg-white/10 hover:text-white disabled:pointer-events-none disabled:opacity-35"
                >
                  <Icon name="chevron-left" size={13} />
                </button>
              </Tooltip>
              <Tooltip content="下一张" shortcut="→" side="bottom">
                <button
                  type="button"
                  aria-label="下一张"
                  disabled={!onNextFile || (fileIndex ?? 0) >= totalFiles - 1}
                  onClick={(e) => {
                    e.stopPropagation();
                    onNextFile?.();
                  }}
                  className="inline-flex size-5 cursor-pointer items-center justify-center rounded-full text-slate-300 transition-colors hover:bg-white/10 hover:text-white disabled:pointer-events-none disabled:opacity-35"
                >
                  <Icon name="chevron-right" size={13} />
                </button>
              </Tooltip>
            </TooltipGroup>
          ) : null}

          <span className="tnum shrink-0 font-semibold text-slate-100">
            {`#${(fileIndex ?? 0) + 1}/${totalFiles}`}
          </span>

          {fileName ? (
            <Tooltip content={fileName} side="bottom">
              <span
                tabIndex={0}
                className="min-w-0 truncate rounded text-slate-300 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]"
              >
                {`· ${fileName}`}
              </span>
            </Tooltip>
          ) : null}

          {onTogglePickCurrent ? (
            <button
              type="button"
              data-testid="edit-stage-pick-btn"
              aria-label={isPicked ? "取消多选当前图片" : "多选当前图片"}
              aria-pressed={Boolean(isPicked)}
              onClick={(e) => {
                e.stopPropagation();
                onTogglePickCurrent();
              }}
              className={cn(
                "ml-0.5 inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-medium transition-colors",
                isPicked
                  ? "border-darkroom-accent/60 bg-darkroom-accent-strong/30 text-darkroom-accent-tint hover:bg-darkroom-accent-strong/40"
                  : "border-slate-600/80 bg-slate-800/80 text-slate-300 hover:border-slate-500 hover:text-white",
              )}
            >
              <Icon name={isPicked ? "circle-check" : "check"} size={11} />
              <span>{isPicked ? "已选" : "多选"}</span>
            </button>
          ) : null}
        </div>
      ) : null}

      {/* Non-blocking Top-Right Render Pending Pill */}
      {previewPending ? (
        <div
          data-testid="edit-preview-pending"
          className="pointer-events-none absolute top-3 right-3 z-30 flex items-center gap-1.5 rounded-full border border-slate-700/80 bg-darkroom-bg/85 px-2.5 py-1 text-[11px] text-slate-200 backdrop-blur-[2px]"
        >
          <span className="size-1.5 animate-pulse rounded-full bg-darkroom-accent" />
          <span>渲染中…</span>
        </div>
      ) : null}

      {/* Subtle Bottom-Left Interaction Hint Pill */}
      {spacePanning ? (
        <div className="pointer-events-none absolute bottom-3 left-3 z-30 rounded-full border border-slate-700/80 bg-darkroom-bg/85 px-2.5 py-1 text-[11px] text-slate-300">
          抓手平移模式 · 拖动移动画布
        </div>
      ) : isCropMode && !hasActiveCropBox ? (
        <div className="pointer-events-none absolute bottom-3 left-3 z-30 rounded-full border border-slate-700/80 bg-darkroom-bg/85 px-2.5 py-1 text-[11px] text-slate-300">
          在画面上拖拽框选裁剪区域 · 按住空格键可拖动画布
        </div>
      ) : null}

      {/* Subtle Bottom-Right Crop Scope & Zoom/Fit Hint */}
      <div
        data-testid="edit-stage-bottom-hint"
        className="pointer-events-none absolute right-3 bottom-3 z-30 flex items-center gap-1.5"
      >
        {isCropMode && uniformCrop !== undefined ? (
          <span
            className={cn(
              "rounded-full border px-2.5 py-1 text-[10.5px] font-medium backdrop-blur-[2px]",
              !uniformCrop && hasCustomCrop
                ? "border-darkroom-accent/50 bg-darkroom-accent-pill/70 text-darkroom-accent-pill-text"
                : "border-slate-700/80 bg-darkroom-bg/85 text-slate-300",
            )}
          >
            {uniformCrop
              ? "全批统一裁剪"
              : hasCustomCrop
                ? "单图独立裁剪 · 已自定义"
                : "单图独立裁剪"}
          </span>
        ) : null}
        <span className="tnum hidden rounded-full border border-slate-700/80 bg-darkroom-bg/85 px-2.5 py-1 text-[10.5px] text-slate-400 backdrop-blur-[2px] sm:inline-flex">
          {Math.round(safeZoom * 100) !== 100
            ? `${Math.round(safeZoom * 100)}% · 双击适应`
            : "滚轮缩放 · 空格拖拽 · 双击适应"}
        </span>
      </div>
    </>
  );
}
