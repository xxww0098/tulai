import { useEffect, useRef, useState } from "react";
import {
  Check,
  ChevronLeft,
  ChevronRight,
  Columns2,
  LayoutGrid,
  LoaderCircle,
  Minus,
  Plus,
  Scan,
} from "lucide-react";
import { Slider } from "@/components/ui";
import { useEscapeHandler } from "@/lib/shortcuts";
import { Toggle } from "./BatchControls";

export function ImageEditCanvasToolbar({
  localZoom,
  fitScale,
  srcW,
  srcH,
  outW,
  outH,
  compare,
  effectiveSplit,
  onZoomStep,
  onResetView,
  onToggleCompare,
  onSplitLive,
  onSplitCommit,
  onEnterGridMode,
  onHold,
}: {
  localZoom: number;
  fitScale: number;
  srcW: number;
  srcH: number;
  outW: number;
  outH: number;
  compare: boolean;
  effectiveSplit: number;
  onZoomStep: (factor: number) => void;
  onResetView: () => void;
  onToggleCompare: (checked: boolean) => void;
  onSplitLive: (n: number) => void;
  onSplitCommit: (n: number) => void;
  onEnterGridMode: () => void;
  onHold: (on: boolean) => void;
}) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  useEscapeHandler("batch-zoom", open, () => setOpen(false), 20);
  useEffect(() => {
    if (!open) return;
    const close = (e: PointerEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("pointerdown", close);
    return () => document.removeEventListener("pointerdown", close);
  }, [open]);
  useEffect(() => {
    const release = () => onHold(false);
    window.addEventListener("blur", release);
    return () => window.removeEventListener("blur", release);
  }, [onHold]);
  const scale = localZoom * fitScale;
  return (
    <div ref={box} className="batch-zoom tnum" data-testid="edit-zoom">
      {open && (
        <div className="batch-zoom-pop batch-stack">
          <div className="batch-row">
            <button className="batch-icon" aria-label="缩小" onClick={() => onZoomStep(0.8)}>
              <Minus />
            </button>
            <button onClick={() => onZoomStep(1 / scale)}>100%</button>
            <button className="batch-icon" aria-label="放大" onClick={() => onZoomStep(1.25)}>
              <Plus />
            </button>
            <button className="batch-icon" title="适应窗口" onClick={onResetView}>
              <Scan />
            </button>
            <button
              data-testid="edit-canvas-grid-btn"
              className="batch-icon"
              title="网格批览"
              onClick={onEnterGridMode}
            >
              <LayoutGrid />
            </button>
          </div>
          <div data-testid="edit-dims-pill" className="batch-hint text-center">
            {srcW}×{srcH} → {outW || srcW}×{outH || srcH}
          </div>
          <Toggle
            testId="edit-compare-switch"
            checked={compare}
            onChange={onToggleCompare}
            label="分屏对比 (C)"
          />
        </div>
      )}
      {compare && (
        <div className="batch-split">
          <Slider
            data-testid="edit-split-slider"
            aria-label="原图对比比例"
            min={5}
            max={95}
            value={effectiveSplit}
            onValueChange={onSplitLive}
            onValueCommit={onSplitCommit}
          />
          <span data-testid="edit-split-value">{effectiveSplit}%</span>
        </div>
      )}
      <button
        data-testid="edit-zoom-label"
        aria-label="缩放与对比设置"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {Math.max(1, Math.round(scale * 100))}%
      </button>
      <i />
      <button
        className="batch-compare"
        title={compare ? "退出分屏对比" : "按住查看原图，按 C 键切换分屏对比"}
        aria-pressed={compare}
        onPointerDown={(e) => {
          if (!compare && e.button === 0) {
            e.currentTarget.setPointerCapture?.(e.pointerId);
            onHold(true);
          }
        }}
        onPointerUp={() => onHold(false)}
        onLostPointerCapture={() => onHold(false)}
        onPointerCancel={() => onHold(false)}
        onClick={(e) => {
          if (compare || !e.detail) onToggleCompare(!compare);
        }}
      >
        <Columns2 size={13} />
        对比
      </button>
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
  uniformCrop,
  hasCustomCrop,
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
  uniformCrop?: boolean;
  hasCustomCrop?: boolean;
}) {
  return (
    <>
      {!!totalFiles && (
        <div
          className="batch-context tnum"
          data-testid="edit-stage-context-pill"
          onPointerDown={(e) => e.stopPropagation()}
          onDoubleClick={(e) => e.stopPropagation()}
        >
          {onPrevFile && (
            <button
              className="batch-icon"
              aria-label="上一张"
              disabled={!fileIndex}
              onClick={onPrevFile}
            >
              <ChevronLeft />
            </button>
          )}
          <span>
            {(fileIndex ?? 0) + 1}/{totalFiles}
          </span>
          <span className="truncate" title={fileName}>
            {fileName}
          </span>
          {!!hasCustomCrop && <span className="shrink-0">独立裁剪</span>}
          {onNextFile && (
            <button
              className="batch-icon"
              aria-label="下一张"
              disabled={(fileIndex ?? 0) >= totalFiles - 1}
              onClick={onNextFile}
            >
              <ChevronRight />
            </button>
          )}
          <button
            className="batch-icon"
            data-testid="edit-stage-pick-btn"
            aria-pressed={!!isPicked}
            title="多选当前图片 (P)"
            onClick={onTogglePickCurrent}
          >
            <Check />
          </button>
        </div>
      )}
      {previewPending && (
        <span className="batch-pending" role="status" aria-label="正在生成预览">
          <LoaderCircle size={18} className="animate-spin" />
        </span>
      )}
      {(spacePanning || isCropMode) && (
        <span className="batch-canvas-tip">
          {spacePanning
            ? "拖动画布"
            : uniformCrop
              ? "拖动边缘或框选统一裁剪区域"
              : "拖动边缘或框选单图裁剪区域"}
        </span>
      )}
    </>
  );
}
