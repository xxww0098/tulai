import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { clearHoverPreview } from "@/components/HoverPreview";
import { DotMatrixImageBox } from "@/components/dotmatrix/DotMatrixImageBox";
import { EmptyNotice, FlushPane, PaneHeader } from "@/components/primitives";
import { Button, IconButton, Tabs, Tooltip } from "@/components/ui";
import { toThumbUrl } from "@/lib/assets";
import { getBatchStaggerDelay } from "@/lib/dotmatrix/config";
import { Workbench, fireIpc, invokeIpc } from "@/lib/ipc";
import { resolveWorkbenchPlatform } from "@/lib/providers";
import { useViewChoice } from "@/lib/viewOptions";
import { useEscapeHandler } from "@/lib/shortcuts";
import {
  clearWorkbenchResults,
  refreshWorkbench,
  requeueWorkbenchDone,
  undoWorkbenchRequeue,
  useWorkbench,
  type ResultTileDTO,
  type WorkbenchStateDTO,
} from "@/store";
import { PendingQueueTile, ResultTileCard } from "./ResultTileCard";

// Persisted across tab unmounts so switching pages never replays dot-matrix reveals on old tiles
const revealedDoneKeysGlobal = new Set<string>();

export function resetResultGridArrivalForTests(): void {
  revealedDoneKeysGlobal.clear();
}

const DENSITY_OPTIONS = [
  { value: "sm", label: "小图" },
  { value: "md", label: "中图" },
];

const PENDING_GRID_STYLE: CSSProperties = {
  display: "grid",
  gridTemplateColumns: "repeat(auto-fill, minmax(68px, 1fr))",
  gap: 6,
};

const ISSUE_GRID_STYLE: CSSProperties = {
  display: "grid",
  gridTemplateColumns: "repeat(auto-fill, minmax(112px, 1fr))",
  gap: 8,
};

const DONE_GRID_SM_STYLE: CSSProperties = {
  display: "grid",
  gridTemplateColumns: "repeat(auto-fill, minmax(104px, 1fr))",
  gap: 8,
};

const DONE_GRID_MD_STYLE: CSSProperties = {
  display: "grid",
  gridTemplateColumns: "repeat(auto-fill, minmax(156px, 1fr))",
  gap: 8,
};

function SourcePreviewImage({ src, alt }: { src: string; alt: string }) {
  const [failed, setFailed] = useState(false);
  if (!src || failed) {
    return <p className="grid h-full place-items-center text-xs text-muted" role="status">无法预览，请检查原文件</p>;
  }
  return (
    <img src={toThumbUrl(src, 1200)} alt={alt} onError={() => setFailed(true)}
      className="absolute inset-0 size-full object-contain" draggable={false} />
  );
}

export function ResultGrid({
  wb: propWb,
  starting = false,
}: { wb?: WorkbenchStateDTO; starting?: boolean } = {}) {
  const storeWb = useWorkbench();
  const wb = propWb ?? storeWb;
  const [density, setDensity] = useViewChoice("density", ["sm", "md"]);
  const [doneLimit, setDoneLimit] = useState(30);
  const [pendingExpanded, setPendingExpanded] = useState(false);
  const [doneCollapsed, setDoneCollapsed] = useState(false);
  const [selectMode, setSelectMode] = useState(false);
  const [selectedDone, setSelectedDone] = useState<number[]>([]);

  const lastAnchorRef = useRef<number | null>(null);
  const lastContextKeyRef = useRef<string | null>(null);
  const seenDoneKeysRef = useRef<Set<string>>(new Set());
  const arrivalMetaRef = useRef<Map<string, { initialSettled: boolean; staggerDelayMs: number }>>(new Map());

  const activeRows = wb?.activeRows ?? [];
  const pendingTiles = wb?.pendingTiles ?? [];
  const issueRows = wb?.issueRows ?? [];
  const doneTiles = wb?.doneTiles ?? [];
  const stagedSources = wb?.sources ?? [];
  const total = wb?.totalCount ?? 0;

  const activeTiles = useMemo(() => {
    const out: ResultTileDTO[] = [];
    let rowAcct = "";
    for (const r of activeRows) {
      if (r.header && r.title) rowAcct = r.title;
      for (const t of r.tiles ?? []) {
        out.push(t.accountName ? t : { ...t, accountName: rowAcct });
      }
    }
    return out;
  }, [activeRows]);

  const issueTiles = useMemo(() => {
    const out: ResultTileDTO[] = [];
    for (const r of issueRows) {
      for (const t of r.tiles ?? []) out.push(t);
    }
    return out;
  }, [issueRows]);

  const mode = wb?.mode || "wash";
  const isWash = mode === "wash";
  const activePlatform = resolveWorkbenchPlatform(wb);
  const scopeKey = `${activePlatform}:${mode}`;

  const runOnPage = Boolean(wb?.running && wb.runPage === wb.page);
  const liveRun = starting || runOnPage || activeTiles.length > 0;
  const previousLiveScope = useRef<string | null>(null);
  useEffect(() => {
    previousLiveScope.current = liveRun ? scopeKey : null;
  }, [liveRun, scopeKey]);

  // Only reveal tiles that just finished downloading live in the current view;
  // mounting, switching sidebar tabs, switching workbench mode or platform NEVER triggers dot-matrix reveal.
  const tileIdentity = (t: ResultTileDTO) => `${scopeKey}:${t.taskIndex}:${t.key}:${t.fileUrl}`;
  if (wb) {
    if (lastContextKeyRef.current !== scopeKey) {
      lastContextKeyRef.current = scopeKey;
      seenDoneKeysRef.current = new Set();
      arrivalMetaRef.current.clear();
      lastAnchorRef.current = null;
      for (const t of doneTiles) {
        const k = tileIdentity(t);
        seenDoneKeysRef.current.add(k);
        revealedDoneKeysGlobal.add(k);
        arrivalMetaRef.current.set(k, { initialSettled: true, staggerDelayMs: 0 });
      }
    } else if (doneTiles.length === 0) {
      for (const k of seenDoneKeysRef.current) {
        revealedDoneKeysGlobal.delete(k);
      }
      seenDoneKeysRef.current.clear();
      arrivalMetaRef.current.clear();
    } else {
      const newlyArrived: ResultTileDTO[] = [];
      for (const t of doneTiles) {
        const k = tileIdentity(t);
        if (!seenDoneKeysRef.current.has(k)) {
          seenDoneKeysRef.current.add(k);
          newlyArrived.push(t);
        }
      }
      if (newlyArrived.length > 0) {
        let revealIdx = 0;
        for (const t of newlyArrived) {
          const k = tileIdentity(t);
          const cameFromLiveGeneration =
            !revealedDoneKeysGlobal.has(k) && (liveRun || previousLiveScope.current === scopeKey);
          revealedDoneKeysGlobal.add(k);
          arrivalMetaRef.current.set(k, {
            initialSettled: !cameFromLiveGeneration,
            staggerDelayMs:
              cameFromLiveGeneration && newlyArrived.length > 1 ? getBatchStaggerDelay(revealIdx++) : 0,
          });
        }
      }
    }
  }

  // Reset per-view selection and pagination state when switching between Doubao / Qwen or modes
  useEffect(() => {
    setSelectMode(false);
    setSelectedDone([]);
    setDoneCollapsed(false);
    setDoneLimit(30);
    setPendingExpanded(false);
    lastAnchorRef.current = null;
  }, [scopeKey]);

  const selectedSet = useMemo(() => new Set(selectedDone), [selectedDone]);
  const selectableDoneIndices = useMemo(
    () => doneTiles.filter((t) => Boolean(t.canRewash)).map((t) => t.taskIndex),
    [doneTiles],
  );
  const selectableDoneSet = useMemo(() => new Set(selectableDoneIndices), [selectableDoneIndices]);

  // Keep selections valid when doneTiles or canRewash changes
  useEffect(() => {
    setSelectedDone((prev) => {
      const next = prev.filter((idx) => selectableDoneSet.has(idx));
      return next.length === prev.length ? prev : next;
    });
    if (doneTiles.length === 0) {
      setSelectMode(false);
      setDoneCollapsed(false);
      lastAnchorRef.current = null;
    }
  }, [doneTiles, selectableDoneSet]);

  useEffect(() => {
    if (pendingTiles.length === 0) {
      setPendingExpanded(false);
    }
  }, [pendingTiles.length]);

  // Priority 10 Escape closes multi-select mode
  const exitSelectMode = useCallback(() => {
    setSelectedDone([]);
    setSelectMode(false);
    lastAnchorRef.current = null;
  }, []);

  useEscapeHandler("wb-multi-select", selectMode || selectedDone.length > 0, exitSelectMode, 10);

  useEffect(() => {
    if (selectableDoneIndices.length === 0) {
      setSelectMode(false);
      setSelectedDone([]);
      lastAnchorRef.current = null;
    }
  }, [selectableDoneIndices.length]);

  const doneTilesRef = useRef(doneTiles);
  doneTilesRef.current = doneTiles;
  const selectableDoneSetRef = useRef(selectableDoneSet);
  selectableDoneSetRef.current = selectableDoneSet;

  const toggleDoneSelect = useCallback((taskIndex: number, shiftKey = false) => {
    if (!selectableDoneSetRef.current.has(taskIndex)) return;
    if (shiftKey && lastAnchorRef.current !== null) {
      const currentDoneTiles = doneTilesRef.current;
      const anchorPos = currentDoneTiles.findIndex((t) => t.taskIndex === lastAnchorRef.current);
      const targetPos = currentDoneTiles.findIndex((t) => t.taskIndex === taskIndex);
      if (anchorPos >= 0 && targetPos >= 0) {
        const start = Math.min(anchorPos, targetPos);
        const end = Math.max(anchorPos, targetPos);
        const rangeIndices = currentDoneTiles
          .slice(start, end + 1)
          .filter((t) => Boolean(t.canRewash))
          .map((t) => t.taskIndex);
        setSelectedDone((prev) => {
          const set = new Set(prev);
          for (const idx of rangeIndices) set.add(idx);
          return Array.from(set);
        });
        setSelectMode(true);
        lastAnchorRef.current = taskIndex;
        return;
      }
    }

    setSelectedDone((prev) => {
      const set = new Set(prev);
      if (set.has(taskIndex)) set.delete(taskIndex);
      else set.add(taskIndex);
      return Array.from(set);
    });
    lastAnchorRef.current = taskIndex;
  }, []);

  const scrollRef = useRef<HTMLDivElement | null>(null);
  const gridContainerRef = useRef<HTMLDivElement | null>(null);
  const [gridWidth, setGridWidth] = useState(960);

  useEffect(() => {
    const el = gridContainerRef.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const update = () => {
      if (el.clientWidth > 0) setGridWidth(el.clientWidth);
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const showDone =
    Boolean(wb) &&
    !doneCollapsed &&
    (Boolean(wb?.resultsDoneOpen) ||
      (activeRows.length === 0 && pendingTiles.length === 0 && issueRows.length === 0));

  const queuedForRun = starting || runOnPage;
  type ResultSlot = { tile: ResultTileDTO; kind: "active" | "queued" | "done"; key: string };
  const liveSlots = useMemo(
    () => [
      ...activeTiles.map((tile) => ({ tile, kind: "active" as const })),
      ...(!isWash && queuedForRun ? pendingTiles.map((tile) => ({ tile, kind: "queued" as const })) : []),
    ],
    [activeTiles, isWash, queuedForRun, pendingTiles],
  );
  const slots = useMemo(() => {
    const out: ResultSlot[] = liveSlots.map((slot) => ({
      ...slot,
      key: `${scopeKey}:task:${slot.tile.taskIndex}`,
    }));
    const extraOutputs: ResultSlot[] = [];
    const seenTasks = new Set<number>();
    if (showDone) {
      for (const tile of doneTiles) {
        const id = `${scopeKey}:${tile.taskIndex}:${tile.key}:${tile.fileUrl}`;
        if (seenTasks.has(tile.taskIndex)) {
          extraOutputs.push({ tile, kind: "done", key: id });
        } else {
          out.push({ tile, kind: "done", key: `${scopeKey}:task:${tile.taskIndex}` });
          seenTasks.add(tile.taskIndex);
        }
      }
    }
    out.sort((a, b) => a.tile.taskIndex - b.tile.taskIndex);
    for (const slot of extraOutputs) out.push(slot);
    return out;
  }, [liveSlots, showDone, doneTiles, scopeKey]);

  const visibleSlots = useMemo(() => slots.slice(0, doneLimit), [slots, doneLimit]);
  const useVirtualizedGrid = visibleSlots.length > 60;
  const colMinWidth = density === "md" ? 156 : 104;
  const gapPx = 8;
  const cols = Math.max(1, Math.floor((gridWidth + gapPx) / (colMinWidth + gapPx)));
  const rowCount = useVirtualizedGrid ? Math.ceil(visibleSlots.length / cols) : 0;
  const estRowHeight = density === "md" ? 210 : 156;
  const rowVirtualizer = useVirtualizer({
    count: rowCount,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => estRowHeight,
    gap: gapPx,
    overscan: 3,
    initialRect: { width: 960, height: 600 },
  });

  if (!wb) return null;

  const waitingForQueue = liveSlots.length === 0 && starting;
  const showPendingQueueCard = !isWash && !queuedForRun && pendingTiles.length > 0;
  const showWashLiveSummary = isWash && (liveRun || pendingTiles.length > 0);
  const hasPipelineWork =
    waitingForQueue ||
    showWashLiveSummary ||
    total > 0 ||
    activeRows.length > 0 ||
    pendingTiles.length > 0 ||
    issueRows.length > 0 ||
    doneTiles.length > 0;

  const textOnly = (wb.mode === "free" && wb.batchMode === 0) || (wb.mode === "fission" && wb.skipImages);
  const allWashed =
    isWash && wb.washedCount > 0 && wb.washedCount >= (wb.sourcesTotal || stagedSources.length);
  // The compact DTO only contains the first 24 items. A selection outside
  // that slice can be inspected in the full gallery.
  const previewable = !hasPipelineWork && !textOnly && !allWashed;
  const preview = !previewable ? undefined : wb.selectedSource >= 0
    ? stagedSources.find((source) => source.index === wb.selectedSource)
    : stagedSources.find((source) => source.selected) ?? stagedSources[0];
  const outsidePreview = previewable && !preview && wb.sourcesTotal > stagedSources.length;
  const visiblePending = pendingExpanded ? pendingTiles : pendingTiles.slice(0, 18);

  const showTotalSubtitle =
    total > 0 &&
    doneTiles.length === 0 &&
    activeTiles.length === 0 &&
    pendingTiles.length === 0 &&
    issueTiles.length === 0;

  return (
    <FlushPane data-testid="wb-result-gallery">
      {/* Unified Flush Pane Header matching AccountLanes */}
      <PaneHeader
        title={preview ? "原图预览" : isWash ? "洗图结果" : "生成结果"}
        subtitle={showTotalSubtitle ? `共 ${total} 个任务` : undefined}
        className="bg-card-header px-3.5 py-2"
        right={
          <div className="flex min-w-0 flex-wrap items-center justify-end gap-1.5">
            {wb.canUndoRewash ? (
              <Button
                data-testid="wb-undo-rewash-btn"
                text={`撤销放回 (${wb.rewashUndoCount || 1})`}
                size="small"
                icon="undo-2"
                variant="outline"
                onClick={() => void undoWorkbenchRequeue()}
              />
            ) : null}
            {issueTiles.length === 0 && wb.batchRetryKey ? (
              <Button
                text="重试失败"
                size="small"
                icon="refresh-cw"
                variant="outline"
                onClick={() => fireIpc(() => Workbench.applyResultAction(0, wb.batchRetryKey))}
              />
            ) : null}
            {hasPipelineWork && !wb.running && !starting ? (
              <Tooltip content="清空当前结果列表（不删除本地图片文件）" side="bottom">
                <Button
                  data-testid="wb-clear-results-btn"
                  text="清空结果"
                  size="small"
                  icon="trash"
                  variant="ghost"
                  onClick={() => {
                    clearHoverPreview();
                    exitSelectMode();
                    setDoneCollapsed(false);
                    setDoneLimit(30);
                    setPendingExpanded(false);
                    void clearWorkbenchResults();
                  }}
                />
              </Tooltip>
            ) : null}
            <Button
              text="打开输出目录"
              size="small"
              icon="folder-open"
              variant="outline"
              onClick={() => fireIpc(() => Workbench.openOutputFolder())}
            />
          </div>
        }
      />

      {/* Full-Height Pipeline & Completed Gallery Body */}
      <div ref={scrollRef} className="flex min-h-0 flex-1 flex-col overflow-y-auto p-3">
        {preview ? (
          <figure data-testid="wb-source-preview" className="flex min-h-0 flex-1 flex-col gap-2">
            <div className="relative min-h-0 flex-1 overflow-hidden rounded-[10px] bg-sunken">
              <SourcePreviewImage
                key={preview.fileUrl}
                src={preview.fileUrl}
                alt={preview.name || `素材 ${preview.index + 1}`}
              />
            </div>
            <figcaption className="flex min-w-0 items-center gap-2 text-xs text-muted">
              <span className="min-w-0 flex-1 truncate select-text" title={preview.name}>
                {preview.name}
              </span>
              {stagedSources.length > 1 && wb.sourcesTotal <= stagedSources.length && (
                <>
                  <IconButton
                    icon="chevron-left"
                    size="xs"
                    variant="ghost"
                    aria-label="上一张素材"
                    disabled={preview.index === 0}
                    onClick={() => fireIpc(() => Workbench.selectWorkbenchSource(preview.index - 1))}
                  />
                  <span className="tnum">
                    {preview.index + 1} / {stagedSources.length}
                  </span>
                  <IconButton
                    icon="chevron-right"
                    size="xs"
                    variant="ghost"
                    aria-label="下一张素材"
                    disabled={preview.index >= stagedSources.length - 1}
                    onClick={() => fireIpc(() => Workbench.selectWorkbenchSource(preview.index + 1))}
                  />
                </>
              )}
            </figcaption>
          </figure>
        ) : outsidePreview ? (
          <EmptyNotice
            className="min-h-full flex-1"
            title="已选图片在完整素材列表中"
            action={<Button text="查看全部素材" variant="outline" size="small" onClick={() => fireIpc(() => Workbench.setGalleryOpen(true))} />}
          />
        ) : !hasPipelineWork ? (
          <EmptyNotice
            className="min-h-full w-full flex-1"
            title={
              allWashed
                ? "当前素材已全部洗完"
                : textOnly
                  ? wb.plannedTasks > 0
                    ? wb.canStart ? "任务已就绪" : "图片将在生成后显示"
                    : wb.mode === "fission"
                      ? "输入主题后可生成多组裂变图"
                      : "输入提示词后即可生成图片"
                  : wb.mode === "free"
                    ? "添加参考图后可预览原图"
                    : "拖入图片或文件夹预览原图"
            }
            action={
              !textOnly && (
                <div className="flex items-center gap-2">
                  {allWashed && !wb.running && (
                    <Button
                      data-testid="wb-empty-clear-washed-btn"
                      text="移除已洗素材"
                      size="small"
                      variant="ghost"
                      onClick={() => fireIpc(() => Workbench.clearWashedWorkbenchSources())}
                    />
                  )}
                  <Button
                    text={wb.mode === "free" ? "选择参考图" : "选择图片"}
                    size="small"
                    icon="plus"
                    variant="outline"
                    onClick={() =>
                      void invokeIpc(() => Workbench.pickWorkbenchFiles(), {
                        after: () => refreshWorkbench(),
                        toastOnError: true,
                      })
                    }
                  />
                </div>
              )
            }
          />
        ) : (
          <div className="flex flex-col gap-4">
            {/* Queued items before a run (hidden in wash mode) */}
            {showPendingQueueCard ? (
              <section data-testid="wb-pending-queue">
                <div className="flex flex-col gap-2.5">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <span className="tnum text-[13px] font-semibold text-ink">
                        {`排队中 (${pendingTiles.length})`}
                      </span>
                    </div>
                    {pendingTiles.length > 18 ? (
                      <Button
                        text={pendingExpanded ? "收起" : "展开全部"}
                        size="small"
                        variant="ghost"
                        onClick={() => setPendingExpanded((prev) => !prev)}
                      />
                    ) : null}
                  </div>

                  <div style={PENDING_GRID_STYLE}>
                    {visiblePending.map((tile) => (
                      <PendingQueueTile key={tile.key || String(tile.taskIndex)} tile={tile} />
                    ))}
                  </div>
                </div>
              </section>
            ) : null}

            {/* Live result slots and completed gallery */}
            {waitingForQueue || liveSlots.length > 0 || showWashLiveSummary || doneTiles.length > 0 ? (
              <section>
                <div className="flex flex-col gap-2.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div
                      role="status"
                      data-testid="wb-results-status-summary"
                      className="tnum flex flex-wrap items-center gap-x-3 gap-y-1 text-xs font-medium"
                    >
                      {liveSlots.length > 0 || waitingForQueue || (isWash && liveRun) ? (
                        <>
                          <span className={activeTiles.length > 0 ? "text-accent" : "text-muted"}>
                            进行中 ({activeTiles.length})
                          </span>{" "}
                          <span className="text-muted">
                            排队 ({isWash || queuedForRun ? pendingTiles.length : 0})
                          </span>{" "}
                          <span>已完成 ({doneTiles.length})</span>
                        </>
                      ) : (
                        <>
                          {isWash && pendingTiles.length > 0 && (
                            <span className="text-muted">排队 ({pendingTiles.length}) </span>
                          )}
                          <span>
                            {wb.doneTasks > 0 && wb.doneTasks !== doneTiles.length
                              ? `已完成 (${doneTiles.length} 张 / ${wb.doneTasks} 任务)`
                              : `已完成 (${doneTiles.length} 张)`}
                          </span>
                        </>
                      )}
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      {slots.length > 0 ? (
                        <Tabs
                          data-testid="wb-density-tabs"
                          variant="segmented"
                          size="small"
                          options={DENSITY_OPTIONS}
                          value={density}
                          onValueChange={(value) => setDensity(value === "md" ? "md" : "sm")}
                        />
                      ) : null}
                      {showDone && selectableDoneIndices.length > 0 ? (
                        <Button
                          data-testid="wb-batch-select-toggle"
                          text={selectMode ? "退出多选" : "批量选择"}
                          size="small"
                          variant={selectMode ? "outline" : "ghost"}
                          onClick={() => {
                            const next = !selectMode;
                            setSelectMode(next);
                            if (!next) {
                              setSelectedDone([]);
                              lastAnchorRef.current = null;
                            }
                          }}
                        />
                      ) : null}
                      {doneTiles.length > 0 && (
                        <Button
                          text={showDone ? "收起已完成" : "展开已完成"}
                          size="small"
                          variant="ghost"
                          onClick={() => {
                            const collapse = showDone;
                            setDoneCollapsed(collapse);
                            fireIpc(() => Workbench.setResultsDoneOpen(!collapse));
                          }}
                        />
                      )}
                    </div>
                  </div>

                  {showDone && selectableDoneIndices.length > 0 && (selectMode || selectedDone.length > 0) ? (
                    <div className="flex flex-wrap items-center justify-between gap-2 rounded-[12px] border border-accent-border bg-accent-soft px-3 py-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="tnum text-xs font-medium text-accent">
                          {`已选 ${selectedDone.length} 张成图`}
                        </span>
                        <span className="text-[11px] text-muted">Shift+点击可连续范围选择</span>
                      </div>
                      <div className="flex items-center gap-1.5">
                        <Button
                          data-testid="batch-rewash-btn"
                          text={`放回待洗 (${selectedDone.length})`}
                          size="small"
                          icon="rotate-ccw"
                          variant="primary"
                          disabled={Boolean(wb.running) || selectedDone.length === 0}
                          onClick={() => {
                            const picks = [...selectedDone];
                            if (picks.length === 0) return;
                            void requeueWorkbenchDone(picks);
                            setSelectedDone([]);
                            setSelectMode(false);
                            lastAnchorRef.current = null;
                          }}
                        />
                        <Button
                          text="全选"
                          size="small"
                          variant="outline"
                          onClick={() => setSelectedDone(selectableDoneIndices)}
                        />
                        <Button text="取消" size="small" variant="ghost" onClick={exitSelectMode} />
                      </div>
                    </div>
                  ) : null}

                  {slots.length > 0 || waitingForQueue ? (
                    <div ref={gridContainerRef} className="flex flex-col gap-2.5">
                      {useVirtualizedGrid ? (
                        <div
                          className="relative w-full"
                          style={{ height: `${rowVirtualizer.getTotalSize()}px` }}
                        >
                          {rowVirtualizer.getVirtualItems().map((vRow) => {
                            const startIdx = vRow.index * cols;
                            const rowSlots = visibleSlots.slice(startIdx, startIdx + cols);
                            return (
                              <div
                                key={vRow.key}
                                data-index={vRow.index}
                                ref={rowVirtualizer.measureElement}
                                style={{
                                  position: "absolute",
                                  top: 0,
                                  left: 0,
                                  width: "100%",
                                  transform: `translateY(${vRow.start}px)`,
                                  display: "grid",
                                  gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))`,
                                  gap: gapPx,
                                }}
                              >
                                {rowSlots.map(({ tile, kind, key }) => {
                                  const arrival = arrivalMetaRef.current.get(tileIdentity(tile));
                                  return (
                                    <ResultTileCard
                                      key={key}
                                      tile={tile}
                                      kind={kind}
                                      activePlatform={activePlatform}
                                      running={Boolean(wb.running)}
                                      mode={wb.mode || "wash"}
                                      batchMode={wb.batchMode ?? 0}
                                      selectMode={selectMode}
                                      selected={selectedSet.has(tile.taskIndex)}
                                      initialSettled={arrival ? arrival.initialSettled : true}
                                      staggerDelayMs={arrival ? arrival.staggerDelayMs : 0}
                                      onToggleSelect={toggleDoneSelect}
                                    />
                                  );
                                })}
                              </div>
                            );
                          })}
                        </div>
                      ) : (
                        <div style={density === "md" ? DONE_GRID_MD_STYLE : DONE_GRID_SM_STYLE}>
                          {waitingForQueue ? (
                            <DotMatrixImageBox
                              data-testid="wb-starting-animation"
                              status="loading"
                              statusText="正在准备任务…"
                              showStatusLine
                              boxClassName="aspect-square"
                            />
                          ) : null}
                          {visibleSlots.map(({ tile, kind, key }) => {
                            const arrival = arrivalMetaRef.current.get(tileIdentity(tile));
                            return (
                              <ResultTileCard
                                key={key}
                                tile={tile}
                                kind={kind}
                                activePlatform={activePlatform}
                                running={Boolean(wb.running)}
                                mode={wb.mode || "wash"}
                                batchMode={wb.batchMode ?? 0}
                                selectMode={selectMode}
                                selected={selectedSet.has(tile.taskIndex)}
                                initialSettled={arrival ? arrival.initialSettled : true}
                                staggerDelayMs={arrival ? arrival.staggerDelayMs : 0}
                                onToggleSelect={toggleDoneSelect}
                              />
                            );
                          })}
                        </div>
                      )}
                      {slots.length > doneLimit ? (
                        <div className="flex items-center gap-2 pt-1">
                          <Button
                            text="显示更多 (+30)"
                            size="small"
                            variant="outline"
                            onClick={() => setDoneLimit((n) => n + 30)}
                          />
                          <Button
                            text="展开全部"
                            size="small"
                            variant="ghost"
                            onClick={() => setDoneLimit(slots.length)}
                          />
                        </div>
                      ) : null}
                    </div>
                  ) : null}
                </div>
              </section>
            ) : null}
            {/* Issues / Needs Attention */}
            {issueTiles.length > 0 ? (
              <section>
                <div className="flex flex-col gap-2.5">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <span className="tnum text-[13px] font-semibold text-status-warn">
                        {`需处理 (${issueTiles.length})`}
                      </span>
                    </div>
                    {wb.batchRetryKey ? (
                      <Button
                        text="重试失败"
                        size="small"
                        icon="refresh-cw"
                        variant="outline"
                        onClick={() => fireIpc(() => Workbench.applyResultAction(0, wb.batchRetryKey))}
                      />
                    ) : null}
                  </div>
                  <div style={ISSUE_GRID_STYLE}>
                    {issueTiles.map((tile) => (
                      <ResultTileCard
                        key={tile.key || String(tile.taskIndex)}
                        tile={tile}
                        kind="issue"
                        activePlatform={activePlatform}
                        running={Boolean(wb.running)}
                        mode={wb.mode || "wash"}
                        batchMode={wb.batchMode ?? 0}
                      />
                    ))}
                  </div>
                </div>
              </section>
            ) : null}
          </div>
        )}
      </div>
    </FlushPane>
  );
}
