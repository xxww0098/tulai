import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type PointerEvent as ReactPointerEvent,
  type WheelEvent as ReactWheelEvent,
} from "react";
import { MoveHorizontal } from "lucide-react";
import { Button, Icon } from "@/components/ui";
import { getEditOrigUrl, getEditPreviewUrl } from "@/lib/assets";
import { cn } from "@/lib/cn";
import type { EditCropBoxDTO } from "@/store";
import { ImageEditStageOverlays } from "./ImageEditCanvasToolbar";
import {
  ImageEditCropOverlay,
  MIN_CROP_SIZE,
  clampCropBox,
  computeCenteredAspectCrop,
  drawCropBox,
  fitToAspect,
  moveCropBox,
  resizeCropBox,
  type CropHandle,
} from "./ImageEditCropOverlay";

export {
  MIN_CROP_SIZE,
  clampCropBox,
  computeCenteredAspectCrop,
  drawCropBox,
  fitToAspect,
  moveCropBox,
  resizeCropBox,
  type CropHandle,
};

export interface LiveAdjustValues {
  brightness: number;
  contrast: number;
  saturation: number;
  blur: number;
  grayscale: boolean;
}

export interface ImageEditStageProps {
  hasSelection: boolean;
  selectedKey: string;
  srcW: number;
  srcH: number;
  outW: number;
  outH: number;
  origUrl: string;
  origVersion: number;
  previewUrl: string;
  outVersion: number;
  previewPending: boolean;
  zoom: number;
  compare: boolean;
  split: number;
  showCropUi: boolean;
  cropAspect: number;
  cropRatio?: string;
  cropBox?: EditCropBoxDTO;
  hasGeometryTransform: boolean;
  adjustEnabled: boolean;
  serverAdjust: LiveAdjustValues;
  liveAdjust: LiveAdjustValues;
  isLiveAdjusting: boolean;
  onZoomChange: (nextZoom: number) => void;
  onResetView: () => void;
  onSplitChange: (pct: number) => void;
  onSplitCommit: (pct: number) => void;
  onCommitCropBox: (x: number, y: number, w: number, h: number) => void;
  onClearCropBox: () => void;
  onPickFiles?: () => void;
  fileName?: string;
  fileIndex?: number;
  totalFiles?: number;
  isPicked?: boolean;
  hasCustomCrop?: boolean;
  uniformCrop?: boolean;
  onTogglePickCurrent?: () => void;
  onPrevFile?: () => void;
  onNextFile?: () => void;
  className?: string;
}

export const MIN_ZOOM = 0.1;
export const MAX_ZOOM = 8.0;
export const MIN_SPLIT = 5;
export const MAX_SPLIT = 95;

const STAGE_PADDING = 24;

export function clampZoom(zoom: number): number {
  if (!Number.isFinite(zoom) || zoom <= 0) return 1;
  return Math.max(MIN_ZOOM, Math.min(MAX_ZOOM, zoom));
}

export function clampSplit(pct: number): number {
  if (!Number.isFinite(pct)) return 50;
  return Math.max(MIN_SPLIT, Math.min(MAX_SPLIT, pct));
}

/**
 * Builds a CSS `filter` string closely matching `internal/imageedit/tone.go`.
 * When `baked` is provided, computes a safe delta filter over an already-rendered preview.
 */
export function buildCssFilter(
  values: LiveAdjustValues,
  baked?: LiveAdjustValues | null,
): string {
  const parts: string[] = [];

  if (!baked) {
    if (values.brightness !== 0) {
      parts.push(`brightness(${Math.max(0, 1 + values.brightness / 100).toFixed(3)})`);
    }
    if (values.saturation !== 0) {
      parts.push(`saturate(${Math.max(0, 1 + values.saturation / 100).toFixed(3)})`);
    }
    if (values.contrast !== 0) {
      parts.push(`contrast(${Math.max(0, 1 + values.contrast / 100).toFixed(3)})`);
    }
    if (values.blur > 0) {
      parts.push(`blur(${Math.min(24, values.blur).toFixed(2)}px)`);
    }
    if (values.grayscale) {
      parts.push("grayscale(1)");
    }
    return parts.join(" ");
  }

  if (values.brightness !== baked.brightness) {
    const baseF = Math.max(0.1, 1 + baked.brightness / 100);
    const targetF = Math.max(0, 1 + values.brightness / 100);
    parts.push(`brightness(${(targetF / baseF).toFixed(3)})`);
  }
  if (values.saturation !== baked.saturation) {
    const baseF = Math.max(0.1, 1 + baked.saturation / 100);
    const targetF = Math.max(0, 1 + values.saturation / 100);
    parts.push(`saturate(${(targetF / baseF).toFixed(3)})`);
  }
  if (values.contrast !== baked.contrast) {
    const baseF = Math.max(0.1, 1 + baked.contrast / 100);
    const targetF = Math.max(0, 1 + values.contrast / 100);
    parts.push(`contrast(${(targetF / baseF).toFixed(3)})`);
  }
  if (values.blur > baked.blur) {
    parts.push(`blur(${Math.min(24, values.blur - baked.blur).toFixed(2)}px)`);
  }
  if (values.grayscale && !baked.grayscale) {
    parts.push("grayscale(1)");
  }
  return parts.join(" ");
}

interface CropDragSession {
  kind: "move" | "draw" | "resize";
  handle?: CropHandle;
  startClientX: number;
  startClientY: number;
  anchorImgX: number;
  anchorImgY: number;
  startBox: EditCropBoxDTO;
}

interface PanDragSession {
  startClientX: number;
  startClientY: number;
  originPanX: number;
  originPanY: number;
}

export function ImageEditStage({
  hasSelection,
  selectedKey,
  srcW,
  srcH,
  outW,
  outH,
  origUrl,
  origVersion,
  previewUrl,
  outVersion,
  previewPending,
  zoom,
  compare,
  split,
  showCropUi,
  cropAspect,
  cropRatio,
  cropBox,
  hasGeometryTransform,
  adjustEnabled,
  serverAdjust,
  liveAdjust,
  isLiveAdjusting,
  onZoomChange,
  onResetView,
  onSplitChange,
  onSplitCommit,
  onCommitCropBox,
  onClearCropBox,
  onPickFiles,
  fileName,
  fileIndex,
  totalFiles,
  isPicked,
  hasCustomCrop,
  uniformCrop,
  onTogglePickCurrent,
  onPrevFile,
  onNextFile,
  className,
}: ImageEditStageProps) {
  const stageRef = useRef<HTMLDivElement | null>(null);
  const [viewport, setViewport] = useState({ width: 720, height: 520 });
  const [pan, setPan] = useState({ x: 0, y: 0 });
  const [spacePanning, setSpacePanning] = useState(false);
  const [isPanning, setIsPanning] = useState(false);
  const [isDraggingSplit, setIsDraggingSplit] = useState(false);

  // Zero-flicker double-buffered image URLs
  const resolvedOrigUrl = useMemo(
    () => getEditOrigUrl(origUrl, origVersion),
    [origUrl, origVersion],
  );
  const resolvedPreviewUrl = useMemo(
    () => getEditPreviewUrl(previewUrl, outVersion),
    [previewUrl, outVersion],
  );

  const [committedOrigUrl, setCommittedOrigUrl] = useState<string>(resolvedOrigUrl);
  const [committedPreviewUrl, setCommittedPreviewUrl] = useState<string>(resolvedPreviewUrl);
  const [naturalOrig, setNaturalOrig] = useState<{ w: number; h: number }>({ w: 0, h: 0 });
  const [naturalPreview, setNaturalPreview] = useState<{ w: number; h: number }>({ w: 0, h: 0 });

  // Reset pan & buffered preview when switching to a different image file
  const lastSelectedKeyRef = useRef(selectedKey);
  useEffect(() => {
    if (lastSelectedKeyRef.current !== selectedKey) {
      lastSelectedKeyRef.current = selectedKey;
      setPan({ x: 0, y: 0 });
      setCommittedOrigUrl(resolvedOrigUrl);
      setCommittedPreviewUrl(resolvedPreviewUrl);
      setNaturalOrig({ w: 0, h: 0 });
      setNaturalPreview({ w: 0, h: 0 });
    }
  }, [selectedKey, resolvedOrigUrl, resolvedPreviewUrl]);

  // Keep committed URLs initialized if they were empty
  useEffect(() => {
    if (!committedOrigUrl && resolvedOrigUrl) {
      setCommittedOrigUrl(resolvedOrigUrl);
    }
    if (!resolvedOrigUrl) {
      setCommittedOrigUrl("");
    }
  }, [committedOrigUrl, resolvedOrigUrl]);

  useEffect(() => {
    if (!committedPreviewUrl && resolvedPreviewUrl) {
      setCommittedPreviewUrl(resolvedPreviewUrl);
    }
    if (!resolvedPreviewUrl) {
      setCommittedPreviewUrl("");
    }
  }, [committedPreviewUrl, resolvedPreviewUrl]);

  // Measure viewport via ResizeObserver
  useEffect(() => {
    const el = stageRef.current;
    if (!el) return;

    const update = () => {
      const rect = el.getBoundingClientRect();
      if (rect.width > 0 && rect.height > 0) {
        setViewport((prev) =>
          Math.abs(prev.width - rect.width) > 0.5 || Math.abs(prev.height - rect.height) > 0.5
            ? { width: rect.width, height: rect.height }
            : prev,
        );
      }
    };
    update();

    if (typeof ResizeObserver !== "undefined") {
      const ro = new ResizeObserver(() => update());
      ro.observe(el);
      return () => ro.disconnect();
    }
    window.addEventListener("resize", update);
    return () => window.removeEventListener("resize", update);
  }, []);

  // Spacebar temporary pan mode (even while crop box is active)
  useEffect(() => {
    const isEditable = (target: EventTarget | null) => {
      if (!(target instanceof HTMLElement)) return false;
      const tag = target.tagName;
      return tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || target.isContentEditable;
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.code === "Space" && !e.repeat && !isEditable(e.target)) {
        setSpacePanning(true);
      }
    };
    const onKeyUp = (e: KeyboardEvent) => {
      if (e.code === "Space") {
        setSpacePanning(false);
      }
    };
    const onBlur = () => setSpacePanning(false);
    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("keyup", onKeyUp);
    window.addEventListener("blur", onBlur);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("keyup", onKeyUp);
      window.removeEventListener("blur", onBlur);
    };
  }, []);

  // Reset pan when zoom resets to 1 via external reset
  const prevZoomRef = useRef(zoom);
  useEffect(() => {
    if (zoom === 1 && prevZoomRef.current !== 1) {
      setPan({ x: 0, y: 0 });
    }
    prevZoomRef.current = zoom;
  }, [zoom]);

  const isCropMode = Boolean(hasSelection && showCropUi && !compare);
  const safeZoom = clampZoom(zoom);
  const safeSplit = clampSplit(split);

  const effectiveSrcW = srcW > 0 ? srcW : naturalOrig.w || outW || 1000;
  const effectiveSrcH = srcH > 0 ? srcH : naturalOrig.h || outH || 1000;
  const effectiveOutW = outW > 0 ? outW : naturalPreview.w || effectiveSrcW;
  const effectiveOutH = outH > 0 ? outH : naturalPreview.h || effectiveSrcH;

  const artW = isCropMode ? effectiveSrcW : effectiveOutW;
  const artH = isCropMode ? effectiveSrcH : effectiveOutH;

  // Compute fitted base size & screen-space artwork rect
  const { baseW, baseH, imgLeft, imgTop, imgW, imgH } = useMemo(() => {
    const availW = Math.max(60, viewport.width - STAGE_PADDING * 2);
    const availH = Math.max(60, viewport.height - STAGE_PADDING * 2);
    const safeArtW = Math.max(1, artW);
    const safeArtH = Math.max(1, artH);
    const fitScale = Math.min(availW / safeArtW, availH / safeArtH);
    const bW = safeArtW * fitScale;
    const bH = safeArtH * fitScale;
    const w = bW * safeZoom;
    const h = bH * safeZoom;
    const left = (viewport.width - w) / 2 + pan.x;
    const top = (viewport.height - h) / 2 + pan.y;
    return { baseW: bW, baseH: bH, imgLeft: left, imgTop: top, imgW: w, imgH: h };
  }, [viewport.width, viewport.height, artW, artH, safeZoom, pan.x, pan.y]);

  const clampPanOffset = useCallback(
    (px: number, py: number, nextZoom: number) => {
      const maxX = Math.max(0, viewport.width / 2 + (baseW * nextZoom) / 2 - 48);
      const maxY = Math.max(0, viewport.height / 2 + (baseH * nextZoom) / 2 - 48);
      return {
        x: Math.max(-maxX, Math.min(maxX, px)),
        y: Math.max(-maxY, Math.min(maxY, py)),
      };
    },
    [viewport.width, viewport.height, baseW, baseH],
  );

  // ---- Interactive Crop Box State ----
  const [draftCrop, setDraftCrop] = useState<EditCropBoxDTO | null>(null);
  const draftCropRef = useRef<EditCropBoxDTO | null>(null);
  draftCropRef.current = draftCrop;

  const cropDragRef = useRef<CropDragSession | null>(null);
  const panDragRef = useRef<PanDragSession | null>(null);
  const splitDragActiveRef = useRef(false);

  // Effective crop box to render: local live drag > server cropBox > centered aspect preset
  const activeCropBox = useMemo<EditCropBoxDTO | null>(() => {
    if (!isCropMode) return null;
    if (draftCrop) return draftCrop;
    if (cropBox && cropBox.w > 0 && cropBox.h > 0) {
      return clampCropBox(cropBox, effectiveSrcW, effectiveSrcH);
    }
    if (cropAspect > 0) {
      return computeCenteredAspectCrop(effectiveSrcW, effectiveSrcH, cropAspect);
    }
    return null;
  }, [isCropMode, draftCrop, cropBox, cropAspect, effectiveSrcW, effectiveSrcH]);

  // Clear local draft when server cropBox updates cleanly after commit
  useEffect(() => {
    if (!cropDragRef.current) {
      setDraftCrop(null);
    }
  }, [cropBox?.x, cropBox?.y, cropBox?.w, cropBox?.h, selectedKey, showCropUi]);

  // ---- Cursor-Anchored Wheel Zoom ----
  const handleWheel = useCallback(
    (e: ReactWheelEvent<HTMLDivElement>) => {
      if (!hasSelection) return;
      e.preventDefault();
      const el = stageRef.current;
      if (!el) return;
      const rect = el.getBoundingClientRect();
      const cx = e.clientX - rect.left - viewport.width / 2;
      const cy = e.clientY - rect.top - viewport.height / 2;
      const factor = Math.exp(-e.deltaY * 0.0018);
      const nextZoom = clampZoom(safeZoom * factor);
      const ratio = nextZoom / safeZoom;
      const rawPanX = pan.x + (cx - pan.x) * (1 - ratio);
      const rawPanY = pan.y + (cy - pan.y) * (1 - ratio);
      setPan(clampPanOffset(rawPanX, rawPanY, nextZoom));
      onZoomChange(nextZoom);
    },
    [hasSelection, viewport.width, viewport.height, safeZoom, pan.x, pan.y, clampPanOffset, onZoomChange],
  );

  // ---- Split Curtain Drag ----
  const clientXToSplitPct = useCallback(
    (clientX: number): number => {
      const el = stageRef.current;
      if (!el || imgW <= 0) return safeSplit;
      const rect = el.getBoundingClientRect();
      const localX = clientX - rect.left - imgLeft;
      const pct = (localX / imgW) * 100;
      return Math.round(clampSplit(pct));
    },
    [imgLeft, imgW, safeSplit],
  );

  const startSplitDrag = useCallback(
    (e: ReactPointerEvent<HTMLElement>) => {
      e.preventDefault();
      e.stopPropagation();
      splitDragActiveRef.current = true;
      setIsDraggingSplit(true);
      e.currentTarget.setPointerCapture?.(e.pointerId);
      onSplitChange(clientXToSplitPct(e.clientX));
    },
    [clientXToSplitPct, onSplitChange],
  );

  // ---- Helper: convert viewport client coords to source-image pixels ----
  const clientToSourcePixel = useCallback(
    (clientX: number, clientY: number): { sx: number; sy: number } => {
      const el = stageRef.current;
      const rect = el?.getBoundingClientRect() ?? { left: 0, top: 0 };
      const vx = clientX - rect.left;
      const vy = clientY - rect.top;
      const sx = imgW > 0 ? ((vx - imgLeft) / imgW) * effectiveSrcW : 0;
      const sy = imgH > 0 ? ((vy - imgTop) / imgH) * effectiveSrcH : 0;
      return { sx, sy };
    },
    [imgLeft, imgTop, imgW, imgH, effectiveSrcW, effectiveSrcH],
  );

  // ---- Crop Drag Start (move / resize / draw) ----
  const startCropMove = useCallback(
    (e: ReactPointerEvent<SVGElement>) => {
      if (spacePanning || e.button !== 0 || !activeCropBox) return;
      e.preventDefault();
      e.stopPropagation();
      cropDragRef.current = {
        kind: "move",
        startClientX: e.clientX,
        startClientY: e.clientY,
        anchorImgX: 0,
        anchorImgY: 0,
        startBox: activeCropBox,
      };
      draftCropRef.current = activeCropBox;
      setDraftCrop(activeCropBox);
    },
    [spacePanning, activeCropBox],
  );

  const startCropResize = useCallback(
    (handle: CropHandle, e: ReactPointerEvent<SVGElement>) => {
      if (spacePanning || e.button !== 0 || !activeCropBox) return;
      e.preventDefault();
      e.stopPropagation();
      cropDragRef.current = {
        kind: "resize",
        handle,
        startClientX: e.clientX,
        startClientY: e.clientY,
        anchorImgX: 0,
        anchorImgY: 0,
        startBox: activeCropBox,
      };
      draftCropRef.current = activeCropBox;
      setDraftCrop(activeCropBox);
    },
    [spacePanning, activeCropBox],
  );

  // ---- Stage Background Pointer Down (Pan or Draw New Crop Box) ----
  const handleStagePointerDown = useCallback(
    (e: ReactPointerEvent<HTMLDivElement>) => {
      if (!hasSelection) return;

      // Middle click or Space+Left click always pans
      if (e.button === 1 || (e.button === 0 && spacePanning)) {
        e.preventDefault();
        panDragRef.current = {
          startClientX: e.clientX,
          startClientY: e.clientY,
          originPanX: pan.x,
          originPanY: pan.y,
        };
        setIsPanning(true);
        e.currentTarget.setPointerCapture?.(e.pointerId);
        return;
      }

      if (e.button !== 0) return;

      // In crop mode, dragging on the image draws a new crop rectangle
      if (isCropMode) {
        const { sx, sy } = clientToSourcePixel(e.clientX, e.clientY);
        const insideImage = sx >= 0 && sx <= effectiveSrcW && sy >= 0 && sy <= effectiveSrcH;
        if (insideImage) {
          e.preventDefault();
          const initial: EditCropBoxDTO = { x: sx, y: sy, w: 0, h: 0 };
          cropDragRef.current = {
            kind: "draw",
            startClientX: e.clientX,
            startClientY: e.clientY,
            anchorImgX: sx,
            anchorImgY: sy,
            startBox: initial,
          };
          draftCropRef.current = initial;
          setDraftCrop(initial);
          return;
        }
      }

      // Otherwise pan the canvas
      e.preventDefault();
      panDragRef.current = {
        startClientX: e.clientX,
        startClientY: e.clientY,
        originPanX: pan.x,
        originPanY: pan.y,
      };
      setIsPanning(true);
      e.currentTarget.setPointerCapture?.(e.pointerId);
    },
    [
      hasSelection,
      spacePanning,
      pan.x,
      pan.y,
      isCropMode,
      clientToSourcePixel,
      effectiveSrcW,
      effectiveSrcH,
    ],
  );

  // ---- Global Pointer Move & Up Listeners for smooth drag sessions ----
  useEffect(() => {
    const onPointerMove = (e: PointerEvent) => {
      if (splitDragActiveRef.current) {
        onSplitChange(clientXToSplitPct(e.clientX));
        return;
      }

      if (panDragRef.current) {
        const s = panDragRef.current;
        const nextPan = clampPanOffset(
          s.originPanX + (e.clientX - s.startClientX),
          s.originPanY + (e.clientY - s.startClientY),
          safeZoom,
        );
        setPan(nextPan);
        return;
      }

      if (cropDragRef.current) {
        const s = cropDragRef.current;
        const scaleX = imgW > 0 ? effectiveSrcW / imgW : 1;
        const scaleY = imgH > 0 ? effectiveSrcH / imgH : 1;
        const dx = (e.clientX - s.startClientX) * scaleX;
        const dy = (e.clientY - s.startClientY) * scaleY;

        let next: EditCropBoxDTO;
        if (s.kind === "move") {
          next = moveCropBox(s.startBox, dx, dy, effectiveSrcW, effectiveSrcH);
        } else if (s.kind === "resize" && s.handle) {
          next = resizeCropBox(
            s.startBox,
            s.handle,
            dx,
            dy,
            effectiveSrcW,
            effectiveSrcH,
            cropAspect,
          );
        } else {
          const { sx, sy } = clientToSourcePixel(e.clientX, e.clientY);
          next = drawCropBox(
            s.anchorImgX,
            s.anchorImgY,
            sx,
            sy,
            effectiveSrcW,
            effectiveSrcH,
            cropAspect,
          );
        }
        draftCropRef.current = next;
        setDraftCrop(next);
      }
    };

    const onPointerUp = (e: PointerEvent) => {
      if (splitDragActiveRef.current) {
        splitDragActiveRef.current = false;
        setIsDraggingSplit(false);
        onSplitCommit(clientXToSplitPct(e.clientX));
        return;
      }

      if (panDragRef.current) {
        panDragRef.current = null;
        setIsPanning(false);
        return;
      }

      if (cropDragRef.current) {
        const session = cropDragRef.current;
        cropDragRef.current = null;
        const latest = draftCropRef.current;
        if (latest && latest.w >= MIN_CROP_SIZE && latest.h >= MIN_CROP_SIZE) {
          const clamped = clampCropBox(latest, effectiveSrcW, effectiveSrcH);
          const rx = Math.min(
            Math.round(clamped.x),
            Math.max(0, effectiveSrcW - MIN_CROP_SIZE),
          );
          const ry = Math.min(
            Math.round(clamped.y),
            Math.max(0, effectiveSrcH - MIN_CROP_SIZE),
          );
          const rw = Math.max(MIN_CROP_SIZE, Math.round(clamped.w));
          const rh = Math.max(MIN_CROP_SIZE, Math.round(clamped.h));
          const finalW = Math.min(rw, Math.max(MIN_CROP_SIZE, effectiveSrcW - rx));
          const finalH = Math.min(rh, Math.max(MIN_CROP_SIZE, effectiveSrcH - ry));
          onCommitCropBox(rx, ry, finalW, finalH);
        } else if (session.kind === "draw") {
          // Tiny accidental click on empty area: discard draft without clearing existing box
          setDraftCrop(null);
        }
      }
    };

    window.addEventListener("pointermove", onPointerMove);
    window.addEventListener("pointerup", onPointerUp);
    return () => {
      window.removeEventListener("pointermove", onPointerMove);
      window.removeEventListener("pointerup", onPointerUp);
    };
  }, [
    clientXToSplitPct,
    clampPanOffset,
    safeZoom,
    imgW,
    imgH,
    effectiveSrcW,
    effectiveSrcH,
    cropAspect,
    clientToSourcePixel,
    onSplitChange,
    onSplitCommit,
    onCommitCropBox,
  ]);

  const handleDoubleClick = useCallback(() => {
    if (!hasSelection) return;
    setPan({ x: 0, y: 0 });
    onResetView();
  }, [hasSelection, onResetView]);

  // ---- Live 60fps CSS Filter Computation ----
  const effectiveLiveAdjust: LiveAdjustValues = adjustEnabled
    ? liveAdjust
    : {
        brightness: 0,
        contrast: 0,
        saturation: 0,
        blur: 0,
        grayscale: liveAdjust.grayscale,
      };

  const effectiveServerAdjust: LiveAdjustValues = adjustEnabled
    ? serverAdjust
    : {
        brightness: 0,
        contrast: 0,
        saturation: 0,
        blur: 0,
        grayscale: serverAdjust.grayscale,
      };

  const adjustDiffers =
    effectiveLiveAdjust.brightness !== effectiveServerAdjust.brightness ||
    effectiveLiveAdjust.contrast !== effectiveServerAdjust.contrast ||
    effectiveLiveAdjust.saturation !== effectiveServerAdjust.saturation ||
    effectiveLiveAdjust.blur !== effectiveServerAdjust.blur ||
    effectiveLiveAdjust.grayscale !== effectiveServerAdjust.grayscale;

  const useDirectOrigForLiveAdjust =
    !hasGeometryTransform && (isLiveAdjusting || (adjustDiffers && previewPending));

  const previewCssFilter = useMemo(() => {
    if (isCropMode) {
      return buildCssFilter(effectiveLiveAdjust, null);
    }
    if (useDirectOrigForLiveAdjust) {
      return buildCssFilter(effectiveLiveAdjust, null);
    }
    if (isLiveAdjusting || adjustDiffers) {
      return buildCssFilter(effectiveLiveAdjust, effectiveServerAdjust);
    }
    return "";
  }, [
    isCropMode,
    useDirectOrigForLiveAdjust,
    isLiveAdjusting,
    adjustDiffers,
    effectiveLiveAdjust,
    effectiveServerAdjust,
  ]);

  const activeOrigSrc = committedOrigUrl || resolvedOrigUrl;
  const activePreviewSrc = useDirectOrigForLiveAdjust
    ? activeOrigSrc
    : committedPreviewUrl || resolvedPreviewUrl || activeOrigSrc;

  const needsOrigPreload = Boolean(resolvedOrigUrl && resolvedOrigUrl !== committedOrigUrl);
  const needsPreviewPreload = Boolean(
    resolvedPreviewUrl && resolvedPreviewUrl !== committedPreviewUrl,
  );

  const stageCursor = isPanning
    ? "cursor-grabbing"
    : spacePanning
      ? "cursor-grab"
      : isCropMode
        ? "cursor-crosshair"
        : hasSelection
          ? "cursor-grab"
          : "cursor-default";

  return (
    <div
      ref={stageRef}
      data-testid="image-edit-stage"
      onWheel={handleWheel}
      onPointerDown={handleStagePointerDown}
      onDoubleClick={handleDoubleClick}
      className={cn(
        "relative min-h-0 w-full flex-1 overflow-hidden bg-darkroom-bg select-none",
        stageCursor,
        className,
      )}
    >
      {/* Hidden double-buffer preloaders for zero-flicker swap on new Go renders */}
      {needsOrigPreload ? (
        <img
          src={resolvedOrigUrl}
          alt=""
          aria-hidden="true"
          className="hidden"
          onLoad={(e) => {
            const el = e.currentTarget;
            if (el.naturalWidth > 0 && el.naturalHeight > 0) {
              setNaturalOrig({ w: el.naturalWidth, h: el.naturalHeight });
            }
            setCommittedOrigUrl(resolvedOrigUrl);
          }}
          onError={() => setCommittedOrigUrl(resolvedOrigUrl)}
        />
      ) : null}
      {needsPreviewPreload ? (
        <img
          src={resolvedPreviewUrl}
          alt=""
          aria-hidden="true"
          className="hidden"
          onLoad={(e) => {
            const el = e.currentTarget;
            if (el.naturalWidth > 0 && el.naturalHeight > 0) {
              setNaturalPreview({ w: el.naturalWidth, h: el.naturalHeight });
            }
            setCommittedPreviewUrl(resolvedPreviewUrl);
          }}
          onError={() => setCommittedPreviewUrl(resolvedPreviewUrl)}
        />
      ) : null}

      {!hasSelection ? (
        <div
          data-testid="edit-stage-empty"
          className="flex h-full w-full flex-col items-center justify-center gap-3.5 p-6 text-center"
        >
          <div className="flex size-12 items-center justify-center rounded-2xl border border-slate-700/80 bg-slate-800/70 text-slate-300">
            <Icon name="wand-sparkles" size={22} />
          </div>
          <div className="flex max-w-[440px] flex-col gap-1.5">
            <div className="text-[13px] font-semibold text-slate-200">
              选择、导入或拖入图片开始精修
            </div>
            <div className="text-[11px] leading-relaxed text-slate-400">
              单次最多导入 5000 张图片或文件夹 · 网格批览 · 统一或单图独立裁剪 · 实时调色
            </div>
            <div className="tnum mt-0.5 flex flex-wrap items-center justify-center gap-1.5 text-[10.5px] text-slate-400">
              <span className="rounded-full border border-slate-700/80 bg-slate-800/70 px-2 py-0.5">
                ← / → 切换图片
              </span>
              <span className="rounded-full border border-slate-700/80 bg-slate-800/70 px-2 py-0.5">
                C 原图对比
              </span>
              <span className="rounded-full border border-slate-700/80 bg-slate-800/70 px-2 py-0.5">
                [ / ] 旋转
              </span>
              <span className="rounded-full border border-slate-700/80 bg-slate-800/70 px-2 py-0.5">
                滚轮缩放 · 双击适应
              </span>
            </div>
          </div>
          {onPickFiles ? (
            <Button
              size="small"
              variant="primary"
              icon="plus"
              text="选择图片"
              onClick={(e) => {
                e.stopPropagation();
                onPickFiles();
              }}
            />
          ) : null}
        </div>
      ) : (
        <>
          {/* Artwork Matte Frame */}
          <div
            data-testid="edit-stage-artwork"
            style={{
              left: `${imgLeft}px`,
              top: `${imgTop}px`,
              width: `${imgW}px`,
              height: `${imgH}px`,
            }}
            className="bg-checkerboard-dark absolute overflow-hidden rounded-[2px] shadow-[0_10px_34px_rgba(0,0,0,0.5)] ring-1 ring-white/10"
          >
            {isCropMode ? (
              activeOrigSrc ? (
                <img
                  data-testid="edit-stage-orig-img"
                  data-live-filter={previewCssFilter || undefined}
                  src={activeOrigSrc}
                  alt="待裁剪原图"
                  draggable={false}
                  style={previewCssFilter ? { filter: previewCssFilter } : undefined}
                  onLoad={(e) => {
                    const el = e.currentTarget;
                    if (el.naturalWidth > 0 && el.naturalHeight > 0) {
                      setNaturalOrig({ w: el.naturalWidth, h: el.naturalHeight });
                    }
                  }}
                  className="pointer-events-none h-full w-full object-fill select-none"
                />
              ) : null
            ) : (
              <>
                {/* Processed Preview Image (Full Layer) */}
                {activePreviewSrc ? (
                  <img
                    data-testid="edit-stage-preview-img"
                    data-live-filter={previewCssFilter || undefined}
                    src={activePreviewSrc}
                    alt="编辑预览图"
                    draggable={false}
                    style={previewCssFilter ? { filter: previewCssFilter } : undefined}
                    onLoad={(e) => {
                      const el = e.currentTarget;
                      if (el.naturalWidth > 0 && el.naturalHeight > 0) {
                        setNaturalPreview({ w: el.naturalWidth, h: el.naturalHeight });
                      }
                    }}
                    className="pointer-events-none h-full w-full object-fill select-none"
                  />
                ) : null}

                {/* Before/After Compare Split Overlay (Original Image clipped on Left) */}
                {compare && activeOrigSrc ? (
                  <>
                    <div
                      data-testid="edit-compare-orig-clip"
                      style={{ clipPath: `inset(0 ${100 - safeSplit}% 0 0)` }}
                      className="pointer-events-none absolute inset-0"
                    >
                      <img
                        data-testid="edit-stage-compare-orig-img"
                        src={activeOrigSrc}
                        alt="原图对比"
                        draggable={false}
                        className="h-full w-full object-contain select-none"
                      />
                    </div>

                    {/* Floating Original / Output micro-tags */}
                    <span className="pointer-events-none absolute top-2.5 left-2.5 z-10 rounded-full border border-white/15 bg-darkroom-bg/80 px-2 py-0.5 text-[10px] font-medium text-slate-200 backdrop-blur-[2px]">
                      原图
                    </span>
                    <span className="pointer-events-none absolute top-2.5 right-2.5 z-10 rounded-full border border-white/15 bg-darkroom-bg/80 px-2 py-0.5 text-[10px] font-medium text-slate-200 backdrop-blur-[2px]">
                      成图
                    </span>

                    {/* Draggable Split Divider & Grab Pill */}
                    <div
                      data-testid="edit-split-divider"
                      style={{ left: `${safeSplit}%` }}
                      onPointerDown={startSplitDrag}
                      className="group absolute top-0 bottom-0 z-20 w-5 -translate-x-1/2 cursor-ew-resize"
                    >
                      <div
                        className={cn(
                          "pointer-events-none absolute top-0 bottom-0 left-1/2 w-[2px] -translate-x-1/2 shadow-[0_0_0_1px_rgba(15,23,42,0.55)] transition-colors",
                          isDraggingSplit
                            ? "bg-darkroom-accent"
                            : "bg-darkroom-accent-mid group-hover:bg-darkroom-accent",
                        )}
                      />
                      <button
                        type="button"
                        data-testid="edit-split-handle"
                        aria-label="拖动原图对比分割线"
                        onPointerDown={startSplitDrag}
                        className={cn(
                          "absolute top-1/2 left-1/2 flex size-8 -translate-x-1/2 -translate-y-1/2 cursor-ew-resize items-center justify-center rounded-full border-2 border-darkroom-accent bg-darkroom-bg/95 text-white shadow-[0_2px_10px_rgba(0,0,0,0.45)] transition-transform",
                          isDraggingSplit ? "scale-105" : "group-hover:scale-105",
                        )}
                      >
                        <MoveHorizontal size={14} />
                      </button>
                    </div>
                  </>
                ) : null}
              </>
            )}
          </div>

          {isCropMode ? (
            <ImageEditCropOverlay
              viewport={viewport}
              imgLeft={imgLeft}
              imgTop={imgTop}
              imgW={imgW}
              imgH={imgH}
              effectiveSrcW={effectiveSrcW}
              effectiveSrcH={effectiveSrcH}
              activeCropBox={activeCropBox}
              cropBox={cropBox}
              cropRatio={cropRatio}
              spacePanning={spacePanning}
              onStartCropMove={startCropMove}
              onStartCropResize={startCropResize}
              onClearCropBox={() => {
                setDraftCrop(null);
                onClearCropBox();
              }}
            />
          ) : null}

          <ImageEditStageOverlays
            totalFiles={totalFiles}
            fileIndex={fileIndex}
            fileName={fileName}
            isPicked={isPicked}
            onPrevFile={onPrevFile}
            onNextFile={onNextFile}
            onTogglePickCurrent={onTogglePickCurrent}
            previewPending={previewPending}
            spacePanning={spacePanning}
            isCropMode={isCropMode}
            hasActiveCropBox={Boolean(activeCropBox)}
            uniformCrop={uniformCrop}
            hasCustomCrop={hasCustomCrop}
            safeZoom={safeZoom}
          />
        </>
      )}
    </div>
  );
}
