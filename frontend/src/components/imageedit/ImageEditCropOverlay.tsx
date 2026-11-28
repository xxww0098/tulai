import { useMemo, type PointerEvent as ReactPointerEvent } from "react";
import { X } from "lucide-react";
import { Tooltip } from "@/components/ui";
import { cn } from "@/lib/cn";
import type { EditCropBoxDTO } from "@/store";

export type CropHandle = "nw" | "n" | "ne" | "e" | "se" | "s" | "sw" | "w";

export const MIN_CROP_SIZE = 8;

/**
 * Clamps a crop box to source-image pixel bounds `[0..srcW, 0..srcH]`
 * while enforcing minimum size `minSize` (matching Go's `editSetCropBox` >= 8px).
 */
export function clampCropBox(
  box: EditCropBoxDTO,
  srcW: number,
  srcH: number,
  minSize = MIN_CROP_SIZE,
): EditCropBoxDTO {
  const safeW = Math.max(1, srcW);
  const safeH = Math.max(1, srcH);
  const effMinW = Math.min(minSize, safeW);
  const effMinH = Math.min(minSize, safeH);

  let x = Number.isFinite(box.x) ? box.x : 0;
  let y = Number.isFinite(box.y) ? box.y : 0;
  let w = Number.isFinite(box.w) ? box.w : effMinW;
  let h = Number.isFinite(box.h) ? box.h : effMinH;

  w = Math.max(effMinW, Math.min(safeW, w));
  h = Math.max(effMinH, Math.min(safeH, h));
  x = Math.max(0, Math.min(safeW - w, x));
  y = Math.max(0, Math.min(safeH - h, y));

  return { x, y, w, h };
}

/**
 * Computes the centered maximum crop rectangle matching `aspect = rw / rh`
 * inside `(srcW, srcH)` (matches Go `processor.go` centered ratio crop).
 */
export function computeCenteredAspectCrop(
  srcW: number,
  srcH: number,
  aspect: number,
): EditCropBoxDTO {
  if (srcW <= 0 || srcH <= 0 || !Number.isFinite(aspect) || aspect <= 0) {
    return { x: 0, y: 0, w: Math.max(0, srcW), h: Math.max(0, srcH) };
  }
  let w = srcW;
  let h = srcH;
  if (srcW / srcH > aspect) {
    h = srcH;
    w = Math.max(1, Math.min(srcW, Math.round(srcH * aspect)));
  } else {
    w = srcW;
    h = Math.max(1, Math.min(srcH, Math.round(srcW / aspect)));
  }
  return {
    x: Math.max(0, Math.round((srcW - w) / 2)),
    y: Math.max(0, Math.round((srcH - h) / 2)),
    w,
    h,
  };
}

export function moveCropBox(
  start: EditCropBoxDTO,
  dx: number,
  dy: number,
  srcW: number,
  srcH: number,
): EditCropBoxDTO {
  const safeW = Math.max(1, srcW);
  const safeH = Math.max(1, srcH);
  const w = Math.max(1, Math.min(safeW, start.w));
  const h = Math.max(1, Math.min(safeH, start.h));
  const x = Math.max(0, Math.min(safeW - w, start.x + dx));
  const y = Math.max(0, Math.min(safeH - h, start.y + dy));
  return { x, y, w, h };
}

export function fitToAspect(
  rawW: number,
  rawH: number,
  maxW: number,
  maxH: number,
  aspect: number,
  minSize: number,
  preferWidth: boolean | null,
): { w: number; h: number } {
  const safeMaxW = Math.max(1, maxW);
  const safeMaxH = Math.max(1, maxH);
  let w = Math.max(1, rawW);
  let h = Math.max(1, rawH);

  if (preferWidth === true) {
    h = w / aspect;
  } else if (preferWidth === false) {
    w = h * aspect;
  } else {
    if (w / Math.max(1, h) > aspect) {
      h = w / aspect;
    } else {
      w = h * aspect;
    }
  }

  // Enforce minimum dimensions while preserving aspect
  const minW = Math.min(safeMaxW, Math.max(minSize, minSize * aspect));
  const minH = Math.min(safeMaxH, Math.max(minSize, minSize / aspect));
  if (w < minW) {
    w = minW;
    h = w / aspect;
  }
  if (h < minH) {
    h = minH;
    w = h * aspect;
  }

  // Clamp to available bounds while preserving aspect
  if (w > safeMaxW) {
    w = safeMaxW;
    h = w / aspect;
  }
  if (h > safeMaxH) {
    h = safeMaxH;
    w = h * aspect;
  }
  if (w > safeMaxW) {
    w = safeMaxW;
  }
  if (h > safeMaxH) {
    h = safeMaxH;
  }

  return { w: Math.max(1, w), h: Math.max(1, h) };
}

/**
 * Resizes a crop box from any of the 8 handles (`nw, n, ne, e, se, s, sw, w`),
 * clamping strictly within `[0..srcW, 0..srcH]` and honoring `aspect > 0`.
 */
export function resizeCropBox(
  start: EditCropBoxDTO,
  handle: CropHandle,
  dx: number,
  dy: number,
  srcW: number,
  srcH: number,
  aspect: number,
  minSize = MIN_CROP_SIZE,
): EditCropBoxDTO {
  const safeW = Math.max(1, srcW);
  const safeH = Math.max(1, srcH);
  const minW = Math.min(minSize, safeW);
  const minH = Math.min(minSize, safeH);

  const left = start.x;
  const top = start.y;
  const right = start.x + start.w;
  const bottom = start.y + start.h;

  const hasW = handle.includes("w");
  const hasE = handle.includes("e");
  const hasN = handle.includes("n");
  const hasS = handle.includes("s");

  // Free resize (no locked aspect ratio)
  if (!Number.isFinite(aspect) || aspect <= 0) {
    let nextL = left;
    let nextR = right;
    let nextT = top;
    let nextB = bottom;

    if (hasW) {
      nextL = Math.max(0, Math.min(right - minW, left + dx));
    }
    if (hasE) {
      nextR = Math.min(safeW, Math.max(left + minW, right + dx));
    }
    if (hasN) {
      nextT = Math.max(0, Math.min(bottom - minH, top + dy));
    }
    if (hasS) {
      nextB = Math.min(safeH, Math.max(top + minH, bottom + dy));
    }

    return clampCropBox(
      { x: nextL, y: nextT, w: nextR - nextL, h: nextB - nextT },
      safeW,
      safeH,
      minSize,
    );
  }

  // Aspect-locked corner handles
  if ((hasW || hasE) && (hasN || hasS)) {
    const anchorX = hasW ? right : left;
    const anchorY = hasN ? bottom : top;
    const maxW = hasW ? anchorX : safeW - anchorX;
    const maxH = hasN ? anchorY : safeH - anchorY;

    const rawW = hasW ? anchorX - (left + dx) : right + dx - anchorX;
    const rawH = hasN ? anchorY - (top + dy) : bottom + dy - anchorY;
    const fitted = fitToAspect(
      Math.max(minW, rawW),
      Math.max(minH, rawH),
      maxW,
      maxH,
      aspect,
      minSize,
      null,
    );

    const x = hasW ? anchorX - fitted.w : anchorX;
    const y = hasN ? anchorY - fitted.h : anchorY;
    return clampCropBox({ x, y, w: fitted.w, h: fitted.h }, safeW, safeH, minSize);
  }

  // Aspect-locked horizontal edge handles (e / w): anchor opposite X edge, center Y
  if (hasW || hasE) {
    const anchorX = hasW ? right : left;
    const centerY = (top + bottom) / 2;
    const maxW = hasW ? anchorX : safeW - anchorX;
    const rawW = hasW ? anchorX - (left + dx) : right + dx - anchorX;

    const fitted = fitToAspect(
      Math.max(minW, rawW),
      Math.max(minH, rawW / aspect),
      maxW,
      safeH,
      aspect,
      minSize,
      true,
    );
    const x = hasW ? anchorX - fitted.w : anchorX;
    const y = Math.max(0, Math.min(safeH - fitted.h, centerY - fitted.h / 2));
    return clampCropBox({ x, y, w: fitted.w, h: fitted.h }, safeW, safeH, minSize);
  }

  // Aspect-locked vertical edge handles (n / s): anchor opposite Y edge, center X
  const anchorY = hasN ? bottom : top;
  const centerX = (left + right) / 2;
  const maxH = hasN ? anchorY : safeH - anchorY;
  const rawH = hasN ? anchorY - (top + dy) : bottom + dy - anchorY;

  const fitted = fitToAspect(
    Math.max(minW, rawH * aspect),
    Math.max(minH, rawH),
    safeW,
    maxH,
    aspect,
    minSize,
    false,
  );
  const x = Math.max(0, Math.min(safeW - fitted.w, centerX - fitted.w / 2));
  const y = hasN ? anchorY - fitted.h : anchorY;
  return clampCropBox({ x, y, w: fitted.w, h: fitted.h }, safeW, safeH, minSize);
}

/**
 * Computes a newly drawn crop box from `(anchorX, anchorY)` to `(curX, curY)`
 * in source-image pixel coordinates, clamped to `[0..srcW, 0..srcH]`.
 */
export function drawCropBox(
  anchorX: number,
  anchorY: number,
  curX: number,
  curY: number,
  srcW: number,
  srcH: number,
  aspect: number,
): EditCropBoxDTO {
  const safeW = Math.max(1, srcW);
  const safeH = Math.max(1, srcH);
  const ax = Math.max(0, Math.min(safeW, anchorX));
  const ay = Math.max(0, Math.min(safeH, anchorY));
  const cx = Math.max(0, Math.min(safeW, curX));
  const cy = Math.max(0, Math.min(safeH, curY));

  const dirX = cx >= ax ? 1 : -1;
  const dirY = cy >= ay ? 1 : -1;
  let w = Math.abs(cx - ax);
  let h = Math.abs(cy - ay);

  if (Number.isFinite(aspect) && aspect > 0 && (w > 0 || h > 0)) {
    const maxW = dirX > 0 ? safeW - ax : ax;
    const maxH = dirY > 0 ? safeH - ay : ay;
    if (w / Math.max(1e-6, h) > aspect) {
      h = w / aspect;
    } else {
      w = h * aspect;
    }
    if (w > maxW) {
      w = maxW;
      h = w / aspect;
    }
    if (h > maxH) {
      h = maxH;
      w = h * aspect;
    }
  }

  const x = dirX > 0 ? ax : Math.max(0, ax - w);
  const y = dirY > 0 ? ay : Math.max(0, ay - h);
  return { x, y, w, h };
}

const HANDLE_CURSORS: Record<CropHandle, string> = {
  nw: "nwse-resize",
  n: "ns-resize",
  ne: "nesw-resize",
  e: "ew-resize",
  se: "nwse-resize",
  s: "ns-resize",
  sw: "nesw-resize",
  w: "ew-resize",
};

const ALL_HANDLES: CropHandle[] = ["nw", "n", "ne", "e", "se", "s", "sw", "w"];

export function ImageEditCropOverlay({
  viewport,
  imgLeft,
  imgTop,
  imgW,
  imgH,
  effectiveSrcW,
  effectiveSrcH,
  activeCropBox,
  cropBox,
  cropRatio,
  spacePanning,
  onStartCropMove,
  onStartCropResize,
  onClearCropBox,
}: {
  viewport: { width: number; height: number };
  imgLeft: number;
  imgTop: number;
  imgW: number;
  imgH: number;
  effectiveSrcW: number;
  effectiveSrcH: number;
  activeCropBox: EditCropBoxDTO | null;
  cropBox?: EditCropBoxDTO;
  cropRatio?: string;
  spacePanning: boolean;
  onStartCropMove: (e: ReactPointerEvent<SVGElement>) => void;
  onStartCropResize: (handle: CropHandle, e: ReactPointerEvent<SVGElement>) => void;
  onClearCropBox: () => void;
}) {
  // Convert active crop box into viewport CSS pixel coordinates (crisp 1:1 handles at all zooms)
  const cropScreenRect = useMemo(() => {
    if (!activeCropBox || effectiveSrcW <= 0 || effectiveSrcH <= 0) return null;
    const x = imgLeft + (activeCropBox.x / effectiveSrcW) * imgW;
    const y = imgTop + (activeCropBox.y / effectiveSrcH) * imgH;
    const w = (activeCropBox.w / effectiveSrcW) * imgW;
    const h = (activeCropBox.h / effectiveSrcH) * imgH;
    return { x, y, w, h };
  }, [activeCropBox, effectiveSrcW, effectiveSrcH, imgLeft, imgTop, imgW, imgH]);

  const handleCoords = useMemo(() => {
    if (!cropScreenRect) return null;
    const { x, y, w, h } = cropScreenRect;
    return {
      nw: { cx: x, cy: y },
      n: { cx: x + w / 2, cy: y },
      ne: { cx: x + w, cy: y },
      e: { cx: x + w, cy: y + h / 2 },
      se: { cx: x + w, cy: y + h },
      s: { cx: x + w / 2, cy: y + h },
      sw: { cx: x, cy: y + h },
      w: { cx: x, cy: y + h / 2 },
    } as Record<CropHandle, { cx: number; cy: number }>;
  }, [cropScreenRect]);

  if (!cropScreenRect || !activeCropBox || activeCropBox.w < 2 || activeCropBox.h < 2) {
    return null;
  }

  return (
    <>
      <svg
        data-testid="edit-crop-overlay"
        width={viewport.width}
        height={viewport.height}
        viewBox={`0 0 ${viewport.width} ${viewport.height}`}
        className="pointer-events-none absolute inset-0 z-20 overflow-visible"
      >
        {/* Exterior Darkened Mask (clipped strictly to artwork bounds) */}
        <path
          d={`M ${imgLeft} ${imgTop} H ${imgLeft + imgW} V ${imgTop + imgH} H ${imgLeft} Z M ${cropScreenRect.x} ${cropScreenRect.y} V ${cropScreenRect.y + cropScreenRect.h} H ${cropScreenRect.x + cropScreenRect.w} V ${cropScreenRect.y} Z`}
          fill="rgba(9, 13, 22, 0.58)"
          fillRule="evenodd"
        />

        {/* Moveable Interior Crop Region */}
        <rect
          data-testid="edit-crop-move"
          x={cropScreenRect.x}
          y={cropScreenRect.y}
          width={cropScreenRect.w}
          height={cropScreenRect.h}
          fill="transparent"
          onPointerDown={onStartCropMove}
          className={cn(
            spacePanning ? "pointer-events-none" : "pointer-events-auto cursor-move",
          )}
        />

        {/* Rule-of-Thirds Grid Hairlines */}
        {cropScreenRect.w >= 36 && cropScreenRect.h >= 36 ? (
          <g stroke="rgba(255,255,255,0.42)" strokeWidth={1}>
            <line
              x1={cropScreenRect.x + cropScreenRect.w / 3}
              y1={cropScreenRect.y}
              x2={cropScreenRect.x + cropScreenRect.w / 3}
              y2={cropScreenRect.y + cropScreenRect.h}
            />
            <line
              x1={cropScreenRect.x + (cropScreenRect.w * 2) / 3}
              y1={cropScreenRect.y}
              x2={cropScreenRect.x + (cropScreenRect.w * 2) / 3}
              y2={cropScreenRect.y + cropScreenRect.h}
            />
            <line
              x1={cropScreenRect.x}
              y1={cropScreenRect.y + cropScreenRect.h / 3}
              x2={cropScreenRect.x + cropScreenRect.w}
              y2={cropScreenRect.y + cropScreenRect.h / 3}
            />
            <line
              x1={cropScreenRect.x}
              y1={cropScreenRect.y + (cropScreenRect.h * 2) / 3}
              x2={cropScreenRect.x + cropScreenRect.w}
              y2={cropScreenRect.y + (cropScreenRect.h * 2) / 3}
            />
          </g>
        ) : null}

        {/* Outer Crisp Border */}
        <rect
          x={cropScreenRect.x}
          y={cropScreenRect.y}
          width={cropScreenRect.w}
          height={cropScreenRect.h}
          fill="none"
          stroke="var(--darkroom-bg)"
          strokeOpacity={0.65}
          strokeWidth={3}
        />
        <rect
          x={cropScreenRect.x}
          y={cropScreenRect.y}
          width={cropScreenRect.w}
          height={cropScreenRect.h}
          fill="none"
          stroke="white"
          strokeWidth={1.5}
        />

        {/* 8 Resize Handles (4 Corners + 4 Edges) */}
        {handleCoords
          ? ALL_HANDLES.map((handle) => {
              const pt = handleCoords[handle];
              const isCorner = handle.length === 2;
              const isHorizEdge = handle === "n" || handle === "s";
              const visualW = isCorner ? 10 : isHorizEdge ? 20 : 6;
              const visualH = isCorner ? 10 : isHorizEdge ? 6 : 20;
              return (
                <g key={handle}>
                  <rect
                    x={pt.cx - visualW / 2}
                    y={pt.cy - visualH / 2}
                    width={visualW}
                    height={visualH}
                    rx={isCorner ? 2.5 : 3}
                    fill="white"
                    stroke="var(--darkroom-accent-strong)"
                    strokeWidth={1.5}
                  />
                  <rect
                    data-testid={`edit-crop-handle-${handle}`}
                    x={pt.cx - 10}
                    y={pt.cy - 10}
                    width={20}
                    height={20}
                    fill="transparent"
                    style={{ cursor: HANDLE_CURSORS[handle] }}
                    onPointerDown={(e) => onStartCropResize(handle, e)}
                    className={spacePanning ? "pointer-events-none" : "pointer-events-auto"}
                  />
                </g>
              );
            })
          : null}
      </svg>

      {/* Floating Live Pixel Size Readout + Clear Crop Action */}
      <div
        data-testid="edit-crop-readout"
        style={{
          left: `${Math.max(12, Math.min(viewport.width - 170, cropScreenRect.x))}px`,
          top: `${Math.max(10, cropScreenRect.y > 36 ? cropScreenRect.y - 30 : cropScreenRect.y + 8)}px`,
        }}
        onPointerDown={(e) => e.stopPropagation()}
        className="tnum absolute z-30 flex items-center gap-1.5 rounded-full border border-white/15 bg-darkroom-bg/88 px-2.5 py-0.5 text-[11px] font-medium text-slate-100 shadow-md backdrop-blur-[2px]"
      >
        <span>
          {`${Math.round(activeCropBox.w)} × ${Math.round(activeCropBox.h)} px`}
        </span>
        {cropRatio ? (
          <span className="rounded bg-darkroom-accent-strong/30 px-1 text-[10px] text-darkroom-accent-tint">
            {cropRatio}
          </span>
        ) : null}
        {cropBox || cropRatio ? (
          <Tooltip content="清除裁剪框" side="top">
            <button
              type="button"
              data-testid="edit-crop-clear"
              aria-label="清除裁剪框"
              onClick={(e) => {
                e.stopPropagation();
                onClearCropBox();
              }}
              className="ml-0.5 inline-flex size-4 cursor-pointer items-center justify-center rounded-full text-slate-300 transition-colors hover:bg-white/15 hover:text-white"
            >
              <X size={11} />
            </button>
          </Tooltip>
        ) : null}
      </div>
    </>
  );
}
