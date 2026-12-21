import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
} from "react";
import { clearHoverPreview } from "@/components/HoverPreview";
import { DotMatrixImageBox } from "@/components/dotmatrix/DotMatrixImageBox";
import { BentoCard, EmptyNotice, FlushPane, PaneHeader } from "@/components/primitives";
import { Button, Tabs, Tooltip } from "@/components/ui";
import { cn } from "@/lib/cn";
import { getBatchStaggerDelay } from "@/lib/dotmatrix/config";
import { Workbench, fireIpc, invokeIpc } from "@/lib/ipc";
import { resolveWorkbenchPlatform } from "@/lib/providers";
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

export function ResultGrid({ wb: propWb, starting = false }: { wb?: WorkbenchStateDTO; starting?: boolean } = {}) {
  const storeWb = useWorkbench();
  const wb = propWb ?? storeWb;
  const [density, setDensity] = useState<"sm" | "md">("sm");
  const [doneLimit, setDoneLimit] = useState(30);
  const [pendingExpanded, setPendingExpanded] = useState(false);
  const [doneCollapsed, setDoneCollapsed] = useState(false);
  const [selectMode, setSelectMode] = useState(false);
  const [selectedDone, setSelectedDone] = useState<number[]>([]);

  const lastAnchorRef = useRef<number | null>(null);
  const lastContextKeyRef = useRef<string | null>(null);
  const seenDoneKeysRef = useRef<Set<string>>(new Set());
  const arrivalMetaRef = useRef<Map<string, { initialSettled: boolean; staggerDelayMs: number }>>(
    new Map(),
  );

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
            !revealedDoneKeysGlobal.has(k) &&
            (liveRun || previousLiveScope.current === scopeKey);
          revealedDoneKeysGlobal.add(k);
          arrivalMetaRef.current.set(k, {
            initialSettled: !cameFromLiveGeneration,
            staggerDelayMs:
              cameFromLiveGeneration && newlyArrived.length > 1
                ? getBatchStaggerDelay(revealIdx++)
                : 0,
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

  if (!wb) return null;

  const showDone =
    !doneCollapsed &&
    (Boolean(wb.resultsDoneOpen) ||
      (activeRows.length === 0 && pendingTiles.length === 0 && issueRows.length === 0));

  const queuedForRun = starting || runOnPage;
  const liveSlots = [
    ...activeTiles.map((tile) => ({ tile, kind: "active" as const })),
    ...(!isWash && queuedForRun
      ? pendingTiles.map((tile) => ({ tile, kind: "queued" as const }))
      : []),
  ];
  const waitingForQueue = liveSlots.length === 0 && starting;
  const showPendingQueueCard = !isWash && !queuedForRun && pendingTiles.length > 0;
  const showWashLiveSummary = isWash && (liveRun || pendingTiles.length > 0);
  // Keep one position per task even when an earlier task returns several images.
  type ResultSlot = { tile: ResultTileDTO; kind: "active" | "queued" | "done"; key: string };
  const slots: ResultSlot[] = liveSlots.map((slot) => ({
    ...slot,
    key: `${scopeKey}:task:${slot.tile.taskIndex}`,
  }));
  const extraOutputs: ResultSlot[] = [];
  const seenTasks = new Set<number>();
  if (showDone) {
    for (const tile of doneTiles) {
      if (seenTasks.has(tile.taskIndex)) {
        extraOutputs.push({ tile, kind: "done", key: tileIdentity(tile) });
      } else {
        slots.push({ tile, kind: "done", key: `${scopeKey}:task:${tile.taskIndex}` });
        seenTasks.add(tile.taskIndex);
      }
    }
  }
  slots.sort((a, b) => a.tile.taskIndex - b.tile.taskIndex);
  for (const slot of extraOutputs) slots.push(slot);
  const hasPipelineWork =
    waitingForQueue ||
    showWashLiveSummary ||
    total > 0 ||
    activeRows.length > 0 ||
    pendingTiles.length > 0 ||
    issueRows.length > 0 ||
    doneTiles.length > 0;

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
        icon="layout-grid"
        title={wb.mode === "wash" || !wb.mode ? "洗图结果" : "生成结果"}
        subtitle={showTotalSubtitle ? `共 ${total} 个任务` : undefined}
        className="bg-card-header px-3.5 py-2"
        right={
          <div className="flex shrink-0 flex-wrap items-center gap-1.5">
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
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto p-3">
        {!hasPipelineWork ? (
          wb.mode === "free" && wb.batchMode === 0 ? (
            wb.plannedTasks > 0 ? (
              <EmptyNotice
                icon="sparkles"
                title={`已就绪，共 ${wb.plannedTasks} 个文生图任务`}
                subtitle="确认提示词、输出尺寸与可用账号后，点击左下角「开始文生图」"
                className="min-h-full w-full flex-1"
              />
            ) : (
              <EmptyNotice
                icon="sparkles"
                title="暂无文生图结果"
                subtitle="在左侧输入提示词（每行一条）或导入 TXT，再点击「开始文生图」"
                className="min-h-full w-full flex-1"
                action={
                  <Button
                    text="导入 TXT"
                    size="small"
                    icon="upload"
                    variant="outline"
                    onClick={() => fireIpc(() => Workbench.pickPromptTextFile())}
                  />
                }
              />
            )
          ) : stagedSources.length > 0 ? (
            wb.mode === "wash" &&
            wb.washedCount > 0 &&
            wb.washedCount >= (wb.sourcesTotal || stagedSources.length) ? (
              <EmptyNotice
                icon="sparkles"
                title="当前素材已全部洗完"
                subtitle="结果列表为空，可移除已洗素材或导入新图片继续洗图"
                className="min-h-full w-full flex-1"
                action={
                  <div className="flex items-center gap-2">
                    {!wb.running ? (
                      <Button
                        data-testid="wb-empty-clear-washed-btn"
                        text="移除已洗素材"
                        size="small"
                        icon="trash"
                        variant="outline"
                        onClick={() => fireIpc(() => Workbench.clearWashedWorkbenchSources())}
                      />
                    ) : null}
                    <Button
                      text="选择图片"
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
                }
              />
            ) : (
              <EmptyNotice
                icon="sparkles"
                title={
                  wb.mode === "free" && wb.batchMode === 1
                    ? `已导入 ${wb.sourcesTotal || stagedSources.length} 张参考图，等待开始`
                    : `已导入 ${wb.sourcesTotal || stagedSources.length} 张素材，等待开始`
                }
                subtitle={
                  wb.mode === "free" && wb.batchMode === 1
                    ? "确认改图描述、输出尺寸与可用账号后，点击左下角「开始图生图」"
                    : "确认左侧参数与可用账号后，点击左下角开始按钮"
                }
                className="min-h-full w-full flex-1"
              />
            )
          ) : (
            <EmptyNotice
              icon="sparkles"
              title={wb.mode === "free" && wb.batchMode === 1 ? "暂无图生图结果" : "暂无生成结果"}
              subtitle={
                wb.mode === "free" && wb.batchMode === 1
                  ? "在左侧添加或拖入参考图并填写改图要求，再点击「开始图生图」"
                  : "在左侧配置提示词与参考图后，点击左下角开始按钮"
              }
              className="min-h-full w-full flex-1"
              action={
                <Button
                  text={wb.mode === "free" && wb.batchMode === 1 ? "选择参考图" : "选择图片"}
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
              }
            />
          )
        ) : (
          <div className="flex flex-col gap-3">
            {/* Queued items before a run (hidden in wash mode) */}
            {showPendingQueueCard ? (
              <BentoCard
                data-testid="wb-pending-queue"
                compact
                className="rounded-[14px] shadow-none"
              >
                <div className="flex flex-col gap-2.5">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <span className="size-2 shrink-0 rounded-full bg-subtle" />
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
              </BentoCard>
            ) : null}

            {/* Live result slots and completed gallery */}
            {waitingForQueue || liveSlots.length > 0 || showWashLiveSummary || doneTiles.length > 0 ? (
              <BentoCard compact className="rounded-[14px] shadow-none">
                <div className="flex flex-col gap-2.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <span className="relative inline-flex size-2 shrink-0 items-center justify-center">
                        {liveSlots.length > 0 || waitingForQueue ? (
                          <span
                            aria-hidden="true"
                            className="animate-tulai-live-ring absolute inset-0 rounded-full bg-status-ok"
                          />
                        ) : null}
                        <span
                          className={cn(
                            "relative size-2 rounded-full",
                            isWash && !liveRun && doneTiles.length === 0
                              ? "bg-subtle"
                              : "bg-status-ok",
                          )}
                        />
                      </span>
                      <span
                        data-testid="wb-results-status-summary"
                        className={cn(
                          "tnum text-[13px] font-semibold",
                          isWash && !liveRun && doneTiles.length === 0
                            ? "text-muted"
                            : "text-status-ok",
                        )}
                      >
                        {liveSlots.length > 0 || waitingForQueue || (isWash && liveRun)
                          ? `进行中 (${activeTiles.length}) · 排队 (${isWash || queuedForRun ? pendingTiles.length : 0}) · 已完成 (${doneTiles.length})`
                          : isWash && pendingTiles.length > 0
                            ? `排队 (${pendingTiles.length}) · 已完成 (${doneTiles.length} 张)`
                            : wb.doneTasks > 0 && wb.doneTasks !== doneTiles.length
                              ? `已完成 (${doneTiles.length} 张 / ${wb.doneTasks} 任务)`
                              : `已完成 (${doneTiles.length} 张)`}
                      </span>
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
                      {doneTiles.length > 0 && <Button
                        text={showDone ? "收起已完成" : "展开已完成"}
                        size="small"
                        variant="ghost"
                        onClick={() => {
                          const collapse = showDone;
                          setDoneCollapsed(collapse);
                          fireIpc(() => Workbench.setResultsDoneOpen(!collapse));
                        }}
                      />}
                    </div>
                  </div>

                  {showDone && selectableDoneIndices.length > 0 && (selectMode || selectedDone.length > 0) ? (
                    <div className="animate-tulai-banner-in flex flex-wrap items-center justify-between gap-2 rounded-[12px] border border-accent-border bg-accent-soft px-3 py-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="tnum text-xs font-medium text-accent">
                          {`已选 ${selectedDone.length} 张成图`}
                        </span>
                        <span className="text-[11px] text-muted">
                          Shift+点击可连续范围选择
                        </span>
                      </div>
                      <div className="flex items-center gap-1.5">
                        <Button
                          data-testid="batch-rewash-btn"
                          text={`放回待洗 · 二次洗 (${selectedDone.length})`}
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
                        <Button
                          text="取消"
                          size="small"
                          variant="ghost"
                          onClick={exitSelectMode}
                        />
                      </div>
                    </div>
                  ) : null}

                  {slots.length > 0 || waitingForQueue ? (
                    <div className="flex flex-col gap-2.5">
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
                        {slots.slice(0, doneLimit).map(({ tile, kind, key }) => {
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
              </BentoCard>
            ) : null}
            {/* Issues / Needs Attention */}
            {issueTiles.length > 0 ? (
              <BentoCard compact className="rounded-[14px] shadow-none">
                <div className="flex flex-col gap-2.5">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <span className="size-2 shrink-0 rounded-full bg-status-warn" />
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
              </BentoCard>
            ) : null}
          </div>
        )}
      </div>
    </FlushPane>
  );
}
