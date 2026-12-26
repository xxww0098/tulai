import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { clearHoverPreview } from "@/components/HoverPreview";
import {
  ImageEditBatchGrid,
  ImageEditFilmstrip,
  BATCH_QUEUE_FILTERS,
} from "@/components/imageedit/ImageEditBatchQueue";
import { ImageEditRecipeDialog, ImageEditResultDialog } from "@/components/imageedit/ImageEditDialogs";
import { ImageEditInspector } from "@/components/imageedit/ImageEditInspector";
import { ImageEditCanvasToolbar } from "@/components/imageedit/ImageEditCanvasToolbar";
import {
  ImageEditStage,
  clampSplit,
  clampZoom,
  type LiveAdjustValues,
} from "@/components/imageedit/ImageEditStage";
import { ArtworkHandles } from "@/components/imageedit/BatchArtwork";
import { BatchHeader, SaveDialog } from "@/components/imageedit/BatchHeader";
import { editRefresh, useToolDraft } from "@/components/imageedit/BatchControls";
import {
  CommerceWorkspace,
  GenerationRecords,
  RetouchDialog,
  useCommerceDraft,
} from "@/components/imageedit/BatchCommerce";
import { PageSkeleton } from "@/components/primitives";
import { DropZoneOverlay } from "@/components/ui";
import { pushToast } from "@/components/ui/Toaster";
import { ImageEdit, fireIpc, invokeIpc, useFileDrop } from "@/lib/ipc";
import { isEditableTarget, useEscapeHandler } from "@/lib/shortcuts";
import {
  activeTools,
  EMPTY_TOOLS,
  GROUPS,
  type SliderField as AdjustSliderField,
  type Tool,
} from "@/lib/batch";
import { useViewChoice } from "@/lib/viewOptions";
import { openPdf, pasteImages } from "@/lib/batchImport";
import { useImageEdit, usePageLoading, type ImageEditStateDTO } from "@/store";
import type { EditAssetDTO } from "@/mygo";

type EditViewMode = "darkroom" | "grid";
const CATEGORIES = ["全部", ...GROUPS.map(([name]) => name)] as const;

const EMPTY_IMAGE_EDIT: ImageEditStateDTO = {
  layerAspects: [],
  tools: EMPTY_TOOLS,
  save: { mode: "custom", subfolder: false },
  commerce: { running: false, done: 0, total: 0, message: "", records: [] },
  canUndo: false,
  canRedo: false,
  lastDir: "",
  previewError: "",
  files: [],
  selected: -1,
  pickedCount: 0,
  customCropCount: 0,
  hasSelection: false,
  selectedName: "",
  srcW: 0,
  srcH: 0,
  outW: 0,
  outH: 0,
  origVersion: 0,
  outVersion: 0,
  origUrl: "",
  previewUrl: "",
  showCropUi: false,
  cropAspect: 0,
  previewPending: false,
  zoom: 1,
  compare: false,
  split: 50,
  formatEnabled: false,
  cropEnabled: false,
  adjustEnabled: false,
  formatOpen: false,
  cropOpen: false,
  adjustOpen: false,
  format: "original",
  quality: "",
  uniformCrop: true,
  mode: "crop",
  dimTab: 0,
  ratioTab: 0,
  dimW: "",
  dimH: "",
  cropRatio: "",
  rotate: 0,
  flipH: false,
  flipV: false,
  brightness: 0,
  contrast: 0,
  saturation: 0,
  blur: 0,
  sharpen: false,
  grayscale: false,
  outDir: "",
  suffix: "",
  notice: "",
  running: false,
  progressDone: 0,
  progressTotal: 0,
  progressCurrent: "",
  okCount: 0,
  failCount: 0,
  resultOpen: false,
  recipeOpen: false,
  recipeErr: "",
  chips: [],
  summaryFormat: "转格式 / 压缩品质",
  summaryCrop: "裁剪 / 改尺寸 / 旋转",
  summaryAdjust: "亮度 / 对比 / 饱和 / 锐化",
  sizePresets: [],
  ratioPresets: [],
  myRatios: [],
  mySizes: [],
  recipes: [],
};

const ADJUST_FIELDS: readonly AdjustSliderField[] = ["brightness", "contrast", "saturation", "blur"];

function isSliderOrSpinTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  return target.closest("[role='slider'], [role='spinbutton']") !== null;
}

export function ImageEditPage() {
  const rawState = useImageEdit();
  const isLoading = usePageLoading("imageEdit");
  const st = rawState ?? EMPTY_IMAGE_EDIT;

  const [viewMode, setViewMode] = useViewChoice<EditViewMode>("batchView", ["darkroom", "grid"]);
  const [searchQuery, setSearchQuery] = useState("");
  const [statusFilter, setStatusFilter] = useViewChoice("batchStatus", BATCH_QUEUE_FILTERS);
  const [filmstripCompact, setFilmstripCompact] = useState(false);

  // Local 60fps zoom & split state synced with Go snapshot
  const [localZoom, setLocalZoom] = useState<number>(() => clampZoom(st.zoom || 1));
  const [localSplit, setLocalSplit] = useState<number | null>(null);

  // Local 60fps color adjustment state while dragging sliders
  const [liveAdjust, setLiveAdjust] = useState<LiveAdjustValues>({
    brightness: st.brightness,
    contrast: st.contrast,
    saturation: st.saturation,
    blur: st.blur,
    grayscale: Boolean(st.grayscale),
  });
  const [isLiveAdjusting, setIsLiveAdjusting] = useState(false);

  const sliderTimersRef = useRef<Record<string, ReturnType<typeof setTimeout>>>({});
  const splitTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const pendingAdjustFieldsRef = useRef<Set<string>>(new Set());

  const files = st.files ?? [];
  const { tools, change, flush } = useToolDraft(st.tools);
  const active = activeTools(st, tools);
  const [category, setCategory] = useViewChoice("batchCategory", CATEGORIES);
  const [panel, setPanel] = useState<Tool | null>(null);
  const [previewGeometry, setPreviewGeometry] = useState(false);
  const [manual, setManual] = useState(false);
  const [layerIndex, selectLayer] = useState(-1);
  const [fitScale, setFitScale] = useState(1);
  const [holdOriginal, setHoldOriginal] = useState(false);
  const [commerce, setCommerce] = useState(false);
  const [settings, setSettings] = useState(false);
  const [records, setRecords] = useState(false);
  const [retouch, setRetouch] = useState<Tool | null>(null);
  const session = useCommerceDraft();
  const pdfInput = useRef<HTMLInputElement>(null);
  const pdfAbort = useRef<AbortController | null>(null);
  const [pdfProgress, setPdfProgress] = useState("");
  const modal = !!(st.recipeOpen || st.resultOpen || settings || records || retouch);
  const [resetEpoch, setResetEpoch] = useState(0);
  const lastNotice = useRef("");
  useEffect(() => {
    if (st.notice && st.notice !== lastNotice.current && !st.resultOpen) pushToast(st.notice);
    lastNotice.current = st.notice;
  }, [st.notice, st.resultOpen]);
  useEffect(() => () => pdfAbort.current?.abort(), []);
  const recipes = st.recipes ?? [];
  const selectedFile = st.selected >= 0 && st.selected < files.length ? files[st.selected] : undefined;
  const selectedKey = selectedFile?.path || `${st.selected}:${st.origUrl}`;

  // Return to darkroom and clear filters when the queue becomes empty
  useEffect(() => {
    if (rawState && files.length === 0) {
      setViewMode((prev) => (prev === "grid" ? "darkroom" : prev));
      setSearchQuery("");
      setStatusFilter("all");
    }
  }, [rawState, files.length]);

  // Cleanup pending throttle timers on unmount
  useEffect(() => {
    return () => {
      for (const t of Object.values(sliderTimersRef.current)) {
        clearTimeout(t);
      }
      if (splitTimerRef.current !== null) {
        clearTimeout(splitTimerRef.current);
      }
    };
  }, []);

  // Sync zoom from server snapshot when selection or server zoom changes
  useEffect(() => {
    setLocalZoom(clampZoom(st.zoom || 1));
  }, [st.zoom, selectedKey]);

  // Sync split from server snapshot when idle
  useEffect(() => {
    if (splitTimerRef.current === null) {
      setLocalSplit(null);
    }
  }, [st.split]);

  // Sync color slider state from server snapshot when not actively dragging
  useEffect(() => {
    if (isLiveAdjusting) return;
    setLiveAdjust((prev) => ({
      brightness: pendingAdjustFieldsRef.current.has("brightness") ? prev.brightness : st.brightness,
      contrast: pendingAdjustFieldsRef.current.has("contrast") ? prev.contrast : st.contrast,
      saturation: pendingAdjustFieldsRef.current.has("saturation") ? prev.saturation : st.saturation,
      blur: pendingAdjustFieldsRef.current.has("blur") ? prev.blur : st.blur,
      grayscale: Boolean(st.grayscale),
    }));
  }, [isLiveAdjusting, st.brightness, st.contrast, st.saturation, st.blur, st.grayscale]);

  // Clear pending slider field markers once Go echoes the committed values
  useEffect(() => {
    if (pendingAdjustFieldsRef.current.has("brightness") && st.brightness === liveAdjust.brightness) {
      pendingAdjustFieldsRef.current.delete("brightness");
    }
    if (pendingAdjustFieldsRef.current.has("contrast") && st.contrast === liveAdjust.contrast) {
      pendingAdjustFieldsRef.current.delete("contrast");
    }
    if (pendingAdjustFieldsRef.current.has("saturation") && st.saturation === liveAdjust.saturation) {
      pendingAdjustFieldsRef.current.delete("saturation");
    }
    if (pendingAdjustFieldsRef.current.has("blur") && Math.abs(st.blur - liveAdjust.blur) < 0.01) {
      pendingAdjustFieldsRef.current.delete("blur");
    }
  }, [st.brightness, st.contrast, st.saturation, st.blur, liveAdjust]);

  const clearAdjustTracking = useCallback(() => {
    for (const key of ADJUST_FIELDS) {
      const t = sliderTimersRef.current[key];
      if (t) {
        clearTimeout(t);
        delete sliderTimersRef.current[key];
      }
      pendingAdjustFieldsRef.current.delete(key);
    }
    setIsLiveAdjusting(false);
  }, []);

  const setField = useCallback((key: string, value: string) => {
    void invokeIpc(() => ImageEdit.editSetField(key, value), editRefresh);
  }, []);
  function accept(assets: EditAssetDTO[]) {
    if (commerce) session.add(assets, new Set(assets.map((a) => a.folder)).size > 1);
    else if (assets.length)
      void invokeIpc(() => ImageEdit.editAddPaths(assets.map((a) => a.path)), editRefresh);
  }
  const { isDragging } = useFileDrop({
    enabled: !modal && !st.running,
    onDrop: (paths) => {
      if (!paths.length) return;
      if (commerce)
        void invokeIpc(async () => accept(await ImageEdit.editResolveAssets(paths)), {
          toastOnError: true,
        });
      else void invokeIpc(() => ImageEdit.editAddPaths(paths), editRefresh);
    },
  });
  useEffect(() => {
    if (modal || st.running) return;
    function paste(e: ClipboardEvent) {
      if (isEditableTarget(e.target) || e.defaultPrevented) return;
      const images = Array.from(e.clipboardData?.files ?? []).filter((f) => f.type.startsWith("image/"));
      if (!images.length) return;
      e.preventDefault();
      void invokeIpc(async () => accept(await pasteImages(images)), { toastOnError: true });
    }
    document.addEventListener("paste", paste);
    return () => document.removeEventListener("paste", paste);
  });
  async function importPdf(file: File) {
    if (pdfAbort.current) return;
    const controller = new AbortController();
    pdfAbort.current = controller;
    setPdfProgress("正在打开 PDF");
    await invokeIpc(
      () =>
        openPdf(file, controller.signal, (i, total) =>
          setPdfProgress("正在转换 PDF " + i + "/" + total),
        ),
      editRefresh,
    );
    setPdfProgress("");
    pdfAbort.current = null;
  }
  const closeRecipeDialog = () => setField("recipeOpen", "false");
  const closeResultDialog = () => setField("resultOpen", "false");
  function openRecipe() {
    const pending = flush();
    if (pending) void pending.then(() => setField("recipeOpen", "true"));
    else setField("recipeOpen", "true");
  }
  function changeView(view: EditViewMode) {
    clearHoverPreview();
    setViewMode(view);
  }
  useEscapeHandler("imageedit-recipe-dialog", !!st.recipeOpen, closeRecipeDialog, 40);
  useEscapeHandler("imageedit-result-dialog", !!st.resultOpen, closeResultDialog, 40);
  useEscapeHandler(
    "imageedit-grid-mode",
    !modal && !commerce && viewMode === "grid",
    () => changeView("darkroom"),
    10,
  );
  useEscapeHandler(
    "batch-tool",
    !modal && !commerce && !!panel && viewMode === "darkroom",
    () => setPanel(null),
    10,
  );
  const handleZoomStep = useCallback(
    (factor: number) => {
      const next = clampZoom(localZoom * factor);
      setLocalZoom(next);
      void invokeIpc(() => ImageEdit.editZoomStep(next / (st.zoom || 1)), editRefresh);
    },
    [localZoom, st.zoom],
  );
  const handleResetView = useCallback(() => {
    setLocalZoom(1);
    void invokeIpc(() => ImageEdit.editResetView(), editRefresh);
  }, []);
  // Bidirectional split curtain handlers (normalized 5..95%)
  const effectiveSplit = clampSplit(localSplit ?? st.split ?? 50);

  const handleSplitLive = useCallback((val: number) => {
    const next = Math.round(clampSplit(val));
    setLocalSplit(next);
    if (splitTimerRef.current !== null) clearTimeout(splitTimerRef.current);
    splitTimerRef.current = setTimeout(() => {
      splitTimerRef.current = null;
      fireIpc(() => ImageEdit.editSetField("split", String(next)));
    }, 100);
  }, []);

  const handleSplitCommit = useCallback(
    (val: number) => {
      const next = Math.round(clampSplit(val));
      setLocalSplit(next);
      if (splitTimerRef.current !== null) {
        clearTimeout(splitTimerRef.current);
        splitTimerRef.current = null;
      }
      setField("split", String(next));
    },
    [setField],
  );

  // Color slider handlers: 60fps local preview + throttled Go commit
  const handleAdjustSliderLive = useCallback((field: AdjustSliderField, rawValue: number) => {
    const val = field === "blur" ? Math.round(rawValue * 10) / 10 : Math.round(rawValue);
    setIsLiveAdjusting(true);
    pendingAdjustFieldsRef.current.add(field);
    setLiveAdjust((prev) => ({ ...prev, [field]: val }));

    const existing = sliderTimersRef.current[field];
    if (existing) clearTimeout(existing);
    sliderTimersRef.current[field] = setTimeout(() => {
      delete sliderTimersRef.current[field];
      fireIpc(() => ImageEdit.editSetField(field, String(val)));
    }, 120);
  }, []);

  const handleAdjustSliderCommit = useCallback(
    (field: AdjustSliderField, rawValue: number) => {
      const val = field === "blur" ? Math.round(rawValue * 10) / 10 : Math.round(rawValue);
      const existing = sliderTimersRef.current[field];
      if (existing) {
        clearTimeout(existing);
        delete sliderTimersRef.current[field];
      }
      pendingAdjustFieldsRef.current.add(field);
      setLiveAdjust((prev) => ({ ...prev, [field]: val }));
      setIsLiveAdjusting(false);
      setField(field, String(val));
    },
    [setField],
  );

  function beforeRenderChange() {
    clearAdjustTracking();
    setPreviewGeometry(false);
    return flush();
  }
  function history(redo: boolean) {
    const pending = beforeRenderChange();
    void invokeIpc(
      () => (pending ? pending.then(() => ImageEdit.editHistory(redo)) : ImageEdit.editHistory(redo)),
      editRefresh,
    ).then(() => setResetEpoch((n) => n + 1));
  }
  function resetTool(id: Tool) {
    const pending = beforeRenderChange();
    const key = id === "format" ? "conversion" : id;
    void invokeIpc(
      () =>
        pending ? pending.then(() => ImageEdit.editResetFeature(key)) : ImageEdit.editResetFeature(key),
      editRefresh,
    ).then(() => setResetEpoch((n) => n + 1));
  }
  function resetAll() {
    const pending = beforeRenderChange();
    setPanel(null);
    void invokeIpc(
      () => (pending ? pending.then(() => ImageEdit.editClearAll()) : ImageEdit.editClearAll()),
      editRefresh,
    ).then(() => setResetEpoch((n) => n + 1));
  }
  function applyRecipe(index: number) {
    const pending = beforeRenderChange();
    void invokeIpc(
      () =>
        pending
          ? pending.then(() => ImageEdit.editApplyRecipe(index))
          : ImageEdit.editApplyRecipe(index),
      editRefresh,
    ).then(() => setResetEpoch((n) => n + 1));
  }
  function save() {
    const pending = flush();
    void invokeIpc(
      () => (pending ? pending.then(() => ImageEdit.editRunBatch()) : ImageEdit.editRunBatch()),
      editRefresh,
    );
  }
  function pickFiles() {
    void invokeIpc(() => ImageEdit.editPickFiles(), editRefresh);
  }
  function pickFolder() {
    void invokeIpc(() => ImageEdit.editPickFolder(), editRefresh);
  }
  function addFromSources() {
    void invokeIpc(() => ImageEdit.editAddFromSources(), editRefresh);
  }
  const select = useCallback((index: number) => {
    void invokeIpc(() => ImageEdit.editSelectIndex(index), editRefresh);
  }, []);
  const pick = useCallback((index: number, shift: boolean, cmd: boolean) => {
    void invokeIpc(() => ImageEdit.editTogglePick(index, shift, cmd), editRefresh);
  }, []);
  useEffect(() => {
    if (commerce || modal) return;
    const keydown = (e: KeyboardEvent) => {
      if (
        e.isComposing ||
        e.altKey ||
        e.defaultPrevented ||
        isEditableTarget(e.target) ||
        isSliderOrSpinTarget(e.target)
      )
        return;
      const key = e.key.toLowerCase();
      if (e.metaKey || e.ctrlKey) {
        if (key === "z" || key === "y") {
          e.preventDefault();
          history(key === "y" || e.shiftKey);
        }
        if (key === "s" && files.length && !st.running) {
          e.preventDefault();
          save();
        }
        if (key === "o") {
          e.preventDefault();
          pickFiles();
        }
        return;
      }
      if (key === "g" && files.length) {
        e.preventDefault();
        changeView(viewMode === "grid" ? "darkroom" : "grid");
        return;
      }
      if (!st.hasSelection) return;
      if (key === "p") {
        e.preventDefault();
        pick(st.selected, false, true);
        return;
      }
      if (
        key === "arrowup" ||
        key === "arrowdown" ||
        (viewMode === "darkroom" && (key === "arrowleft" || key === "arrowright"))
      ) {
        const index = st.selected + (key === "arrowup" || key === "arrowleft" ? -1 : 1);
        if (index >= 0 && index < files.length) {
          e.preventDefault();
          select(index);
        }
        return;
      }
      if (viewMode !== "darkroom") return;
      switch (key) {
        case "+":
        case "=":
          handleZoomStep(1.25);
          break;
        case "-":
          handleZoomStep(0.8);
          break;
        case "0":
          handleResetView();
          break;
        case "c":
          setField("compare", String(!st.compare));
          break;
        case "[":
          setPreviewGeometry(true);
          setField("rotateLeft", "1");
          break;
        case "]":
          setPreviewGeometry(true);
          setField("rotateRight", "1");
          break;
        default:
          return;
      }
      e.preventDefault();
    };
    window.addEventListener("keydown", keydown);
    return () => window.removeEventListener("keydown", keydown);
  });
  const serverAdjust = useMemo<LiveAdjustValues>(
    () => ({
      brightness: st.brightness,
      contrast: st.contrast,
      saturation: st.saturation,
      blur: st.blur,
      grayscale: Boolean(st.grayscale),
    }),
    [st.brightness, st.contrast, st.saturation, st.blur, st.grayscale],
  );

  const hasGeometryTransform = Boolean(
    st.cropEnabled &&
    (st.rotate !== 0 ||
      st.flipH ||
      st.flipV ||
      Boolean(st.cropRatio) ||
      Boolean(st.cropBox) ||
      Number(st.dimW) > 0 ||
      Number(st.dimH) > 0),
  );

  if (rawState === null && isLoading) {
    return <PageSkeleton page="imageEdit" />;
  }

  const grid = viewMode === "grid" && !!files.length;
  const queue = {
    files,
    selectedIndex: st.selected,
    pickedCount: st.pickedCount,
    failCount: st.failCount,
    customCropCount: st.customCropCount,
    running: st.running,
    onSelectIndex: select,
    onTogglePick: pick,
    onRemoveIndex: (i: number) => void invokeIpc(() => ImageEdit.editRemoveIndex(i), editRefresh),
    onSelectAllPicks: () => void invokeIpc(() => ImageEdit.editSelectAllPicks(), editRefresh),
    onInvertPicks: () => void invokeIpc(() => ImageEdit.editInvertPicks(), editRefresh),
    onPickByStatus: (status: string) =>
      void invokeIpc(() => ImageEdit.editPickByStatus(status), editRefresh),
    onClearPicks: () => void invokeIpc(() => ImageEdit.editClearPicks(), editRefresh),
    onRemovePicked: () => void invokeIpc(() => ImageEdit.editRemovePicked(), editRefresh),
    onPickFiles: pickFiles,
    searchQuery,
    onSearchQueryChange: setSearchQuery,
    statusFilter,
    onStatusFilterChange: setStatusFilter,
  };
  const failedFiles = files.filter((f) => f.status === "failed");
  const artKind = panel === "watermark" || panel === "sticker" || panel === "text" ? panel : null;
  return (
    <div className="batch-workspace" data-testid="imageedit-page">
      <DropZoneOverlay active={isDragging} label="松开以导入图片" sublabel="支持图片和文件夹" />
      <input
        type="file"
        ref={pdfInput}
        hidden
        accept=".pdf,application/pdf"
        onChange={(e) => {
          const file = e.currentTarget.files?.[0];
          e.currentTarget.value = "";
          if (file) void importPdf(file);
        }}
      />
      <BatchHeader
        st={st}
        active={active}
        commerce={commerce}
        onMode={(on) => {
          setCommerce(on);
          setHoldOriginal(false);
          clearHoverPreview();
        }}
        onOpenRecipe={openRecipe}
        onSave={save}
        onSettings={() => setSettings(true)}
        onHistory={history}
        onReset={resetTool}
        onClear={resetAll}
        onOpenTool={(id) => {
          setCategory("全部");
          setPanel(id);
          setPreviewGeometry(false);
        }}
        onRecords={() => setRecords(true)}
      />
      <div className="batch-body">
        {commerce ? (
          <CommerceWorkspace session={session} view={st.commerce} onRecords={() => setRecords(true)} />
        ) : (
          <>
            <ImageEditInspector
              resetEpoch={resetEpoch}
              previewGeometry={previewGeometry}
              setPreviewGeometry={setPreviewGeometry}
              st={st}
              tools={tools}
              change={change}
              setField={setField}
              panel={panel}
              category={category}
              active={active}
              onPanel={(next) => {
                setPanel(next);
                setPreviewGeometry(false);
              }}
              onCategory={(c) => {
                setCategory(c);
                setPanel(null);
                setPreviewGeometry(false);
              }}
              onReset={resetTool}
              onApplyRecipe={applyRecipe}
              onPdf={() => pdfInput.current?.click()}
              onRetouch={setRetouch}
              manual={manual}
              setManual={setManual}
              layerIndex={layerIndex}
              selectLayer={selectLayer}
              liveAdjust={liveAdjust}
              onAdjustLive={handleAdjustSliderLive}
              onAdjustCommit={handleAdjustSliderCommit}
            />
            <div data-testid="edit-workspace-main" className="batch-main">
              {grid ? (
                <ImageEditBatchGrid
                  {...queue}
                  onInspectFile={(i) => {
                    select(i);
                    changeView("darkroom");
                  }}
                  onExitGrid={() => changeView("darkroom")}
                />
              ) : (
                <section data-testid="edit-canvas" className="batch-canvas">
                  <ImageEditStage
                    hasSelection={Boolean(st.hasSelection)}
                    selectedKey={selectedKey}
                    srcW={st.srcW}
                    srcH={st.srcH}
                    outW={st.outW}
                    outH={st.outH}
                    origUrl={st.origUrl}
                    origVersion={st.origVersion}
                    previewUrl={st.previewUrl}
                    outVersion={st.outVersion}
                    previewPending={Boolean(st.previewPending)}
                    zoom={localZoom}
                    compare={Boolean(st.compare)}
                    split={effectiveSplit}
                    showCropUi={panel === "crop" && st.mode === "crop" && !previewGeometry}
                    cropAspect={st.cropAspect}
                    cropRatio={st.cropRatio}
                    cropBox={st.cropBox}
                    hasGeometryTransform={
                      hasGeometryTransform ||
                      !!(tools.autoErase.length || tools.erase.length) ||
                      !!tools.filter ||
                      !!tools.background ||
                      tools.layers.length > 0 ||
                      !!tools.enhance ||
                      Object.keys(tools.tuning).length > 0
                    }
                    adjustEnabled={Boolean(st.adjustEnabled)}
                    serverAdjust={serverAdjust}
                    liveAdjust={liveAdjust}
                    isLiveAdjusting={isLiveAdjusting}
                    onZoomChange={setLocalZoom}
                    onResetView={handleResetView}
                    onSplitChange={handleSplitLive}
                    onSplitCommit={handleSplitCommit}
                    onCommitCropBox={(x, y, w, h) =>
                      void invokeIpc(() => ImageEdit.editSetCropBox(x, y, w, h), editRefresh)
                    }
                    onClearCropBox={() =>
                      void invokeIpc(() => ImageEdit.editClearCropBox(), editRefresh)
                    }
                    onPickFiles={pickFiles}
                    onPickFolder={pickFolder}
                    onAddFromSources={addFromSources}
                    onFitChange={setFitScale}
                    holdOriginal={holdOriginal}
                    fileName={selectedFile?.name || st.selectedName || undefined}
                    fileIndex={st.selected >= 0 ? st.selected : undefined}
                    totalFiles={files.length}
                    isPicked={Boolean(selectedFile?.picked)}
                    hasCustomCrop={Boolean(selectedFile?.hasCustomCrop)}
                    uniformCrop={Boolean(st.uniformCrop)}
                    onTogglePickCurrent={
                      st.hasSelection && st.selected >= 0 && st.selected < files.length
                        ? () => pick(st.selected, false, true)
                        : undefined
                    }
                    onPrevFile={
                      files.length > 1
                        ? () => {
                            if (st.selected > 0) select(st.selected - 1);
                          }
                        : undefined
                    }
                    onNextFile={
                      files.length > 1
                        ? () => {
                            if (st.selected < files.length - 1) select(st.selected + 1);
                          }
                        : undefined
                    }
                  >
                    <ArtworkHandles
                      kind={artKind}
                      aspects={st.layerAspects}
                      canvasAspect={st.outW && st.outH ? st.outW / st.outH : st.srcW / st.srcH || 1}
                      manual={panel === "erase" && manual}
                      tools={tools}
                      change={change}
                      layerIndex={layerIndex}
                      selectLayer={selectLayer}
                    />
                  </ImageEditStage>
                  {st.hasSelection && (
                    <ImageEditCanvasToolbar
                      localZoom={localZoom}
                      fitScale={fitScale}
                      srcW={st.srcW}
                      srcH={st.srcH}
                      outW={st.outW}
                      outH={st.outH}
                      compare={st.compare}
                      effectiveSplit={effectiveSplit}
                      onZoomStep={handleZoomStep}
                      onResetView={handleResetView}
                      onToggleCompare={(on) => setField("compare", String(on))}
                      onSplitLive={handleSplitLive}
                      onSplitCommit={handleSplitCommit}
                      onEnterGridMode={() => changeView("grid")}
                      onHold={setHoldOriginal}
                    />
                  )}
                  {st.previewError && (
                    <div role="alert" className="batch-preview-error">
                      {st.previewError}
                    </div>
                  )}
                </section>
              )}
              {files.length > 0 && (
                <ImageEditFilmstrip
                  {...queue}
                  compact={filmstripCompact}
                  onToggleCompact={() => setFilmstripCompact((v) => !v)}
                  viewMode={viewMode}
                  onViewModeChange={changeView}
                  onPickFolder={pickFolder}
                  onAddFromSources={addFromSources}
                  onClearFiles={() => {
                    clearHoverPreview();
                    void invokeIpc(() => ImageEdit.editClearFiles(), editRefresh);
                  }}
                />
              )}
            </div>
          </>
        )}
      </div>
      {pdfProgress && (
        <div className="batch-import-progress tnum">
          {pdfProgress}
          <button className="batch-link" onClick={() => pdfAbort.current?.abort()}>
            停止
          </button>
        </div>
      )}
      {settings && <SaveDialog st={st} onClose={() => setSettings(false)} onSave={save} />}
      {records && (
        <GenerationRecords
          view={st.commerce}
          onClose={() => setRecords(false)}
          onOpen={(path) => {
            void invokeIpc(() => ImageEdit.editOpenPath(path), editRefresh);
            setRecords(false);
            setCommerce(false);
            changeView("darkroom");
          }}
        />
      )}
      {retouch && (
        <RetouchDialog
          id={retouch}
          st={st}
          onClose={() => setRetouch(null)}
          onRecords={() => {
            setRetouch(null);
            setRecords(true);
          }}
        />
      )}
      <ImageEditRecipeDialog
        open={!!st.recipeOpen}
        recipes={recipes}
        recipeErr={st.recipeErr}
        onClose={closeRecipeDialog}
        onSaveRecipe={(name) => void invokeIpc(() => ImageEdit.editSaveRecipe(name), editRefresh)}
        onApplyRecipe={applyRecipe}
        onDeleteRecipe={(i) => void invokeIpc(() => ImageEdit.editDeleteRecipe(i), editRefresh)}
      />
      <ImageEditResultDialog
        open={!!st.resultOpen}
        okCount={st.okCount}
        failCount={st.failCount}
        remaining={Math.max(0, st.progressTotal - st.progressDone)}
        outDir={st.lastDir || st.outDir}
        failedFiles={failedFiles}
        running={st.running}
        onClose={closeResultDialog}
        onRetryFailed={() => void invokeIpc(() => ImageEdit.editRetryFailed(), editRefresh)}
        onPickFailed={() => {
          queue.onPickByStatus("failed");
          closeResultDialog();
        }}
        onOpenOutDir={() => fireIpc(() => ImageEdit.editOpenOutDir())}
      />
    </div>
  );
}
