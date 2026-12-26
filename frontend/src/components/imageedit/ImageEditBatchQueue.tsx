import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Filter,
  FolderPlus,
  Images,
  LayoutGrid,
  Plus,
  X,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState, type MouseEvent as ReactMouseEvent } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { HoverPreviewTarget, clearHoverPreview } from "@/components/HoverPreview";
import { EmptyNotice } from "@/components/primitives";
import { Button, Icon, IconButton, Input, Tooltip, TooltipGroup } from "@/components/ui";
import { toThumbUrl } from "@/lib/assets";
import { cn } from "@/lib/cn";
import type { EditFileDTO } from "@/store";

export type BatchEditFile = EditFileDTO & { hasCustomCrop?: boolean };

export const BATCH_QUEUE_FILTERS = ["all", "picked", "failed", "ok", "customCrop"] as const;
export type BatchQueueFilter = (typeof BATCH_QUEUE_FILTERS)[number];

export type BatchPickStatus = "pending" | "ok" | "failed" | "customCrop";

export interface ImageEditFilmstripProps {
  onPickFiles: () => void;
  onPickFolder: () => void;
  onClearFiles: () => void;
  onAddFromSources: () => void;
  compact: boolean;
  onToggleCompact: () => void;
  viewMode: "darkroom" | "grid";
  onViewModeChange: (mode: "darkroom" | "grid") => void;
  files: BatchEditFile[];
  selectedIndex: number;
  pickedCount: number;
  failCount: number;
  customCropCount: number;
  running: boolean;
  onSelectIndex: (idx: number) => void;
  onTogglePick: (idx: number, shift: boolean, cmd: boolean) => void;
  onRemoveIndex: (idx: number) => void;
  onSelectAllPicks: () => void;
  onInvertPicks: () => void;
  onPickByStatus: (status: BatchPickStatus) => void;
  onClearPicks: () => void;
  onRemovePicked: () => void;
  searchQuery?: string;
  onSearchQueryChange?: (query: string) => void;
  statusFilter?: BatchQueueFilter;
  onStatusFilterChange?: (filter: BatchQueueFilter) => void;
  className?: string;
}

export interface ImageEditBatchGridProps {
  files: BatchEditFile[];
  selectedIndex: number;
  pickedCount: number;
  failCount: number;
  customCropCount: number;
  running: boolean;
  onSelectIndex: (idx: number) => void;
  onInspectFile: (idx: number) => void;
  onTogglePick: (idx: number, shift: boolean, cmd: boolean) => void;
  onRemoveIndex: (idx: number) => void;
  onSelectAllPicks: () => void;
  onInvertPicks: () => void;
  onPickByStatus: (status: BatchPickStatus) => void;
  onClearPicks: () => void;
  onRemovePicked: () => void;
  onExitGrid: () => void;
  onPickFiles?: () => void;
  searchQuery?: string;
  onSearchQueryChange?: (query: string) => void;
  statusFilter?: BatchQueueFilter;
  onStatusFilterChange?: (filter: BatchQueueFilter) => void;
  className?: string;
}

function fileStatusMeta(status?: string): { label: string; tone: string } | null {
  switch (status) {
    case "ok":
      return { label: "已导出", tone: "ok" };
    case "failed":
      return { label: "失败", tone: "failed" };
    case "pending":
      return null;
    default:
      return status ? { label: status, tone: "neutral" } : null;
  }
}

function useQueueFilters(
  files: BatchEditFile[],
  pickedCount: number,
  failCount: number,
  customCropCount: number,
  controlledQuery?: string,
  onControlledQueryChange?: (query: string) => void,
  controlledStatus?: BatchQueueFilter,
  onControlledStatusChange?: (filter: BatchQueueFilter) => void,
) {
  const [internalQuery, setInternalQuery] = useState("");
  const [internalStatus, setInternalStatus] = useState<BatchQueueFilter>("all");

  const query = controlledQuery !== undefined ? controlledQuery : internalQuery;
  const statusFilter = controlledStatus !== undefined ? controlledStatus : internalStatus;

  const setQuery = useCallback(
    (next: string) => {
      if (onControlledQueryChange) {
        onControlledQueryChange(next);
      } else {
        setInternalQuery(next);
      }
    },
    [onControlledQueryChange],
  );

  const setStatusFilter = useCallback(
    (next: BatchQueueFilter) => {
      if (onControlledStatusChange) {
        onControlledStatusChange(next);
      } else {
        setInternalStatus(next);
      }
    },
    [onControlledStatusChange],
  );

  const clearFilters = useCallback(() => {
    setQuery("");
    setStatusFilter("all");
  }, [setQuery, setStatusFilter]);

  const counts = useMemo(() => {
    let ok = 0;
    let failed = 0;
    let picked = 0;
    let customCrop = 0;
    for (const f of files) {
      if (f.status === "ok") ok++;
      else if (f.status === "failed") failed++;
      if (f.picked) picked++;
      if (f.hasCustomCrop) customCrop++;
    }
    return {
      all: files.length,
      ok,
      failed: failCount > 0 ? failCount : failed,
      picked: pickedCount > 0 ? pickedCount : picked,
      customCrop: customCropCount > 0 ? customCropCount : customCrop,
    };
  }, [files, failCount, pickedCount, customCropCount]);

  const filteredFiles = useMemo(() => {
    const q = query.trim().toLowerCase();
    const isIndexLookup = q.startsWith("#") && q.length > 1;
    const indexTarget = isIndexLookup ? q.slice(1) : "";

    if (!q && statusFilter === "all") return files;

    return files.filter((f) => {
      if (statusFilter === "picked" && !f.picked) return false;
      if (statusFilter === "failed" && f.status !== "failed") return false;
      if (statusFilter === "ok" && f.status !== "ok") return false;
      if (statusFilter === "customCrop" && !f.hasCustomCrop) return false;
      if (q) {
        if (isIndexLookup) {
          if (String(f.index + 1) !== indexTarget) return false;
        } else if (!f.name.toLowerCase().includes(q)) {
          return false;
        }
      }
      return true;
    });
  }, [files, query, statusFilter]);

  const filterPills = useMemo(() => {
    const items: Array<{ key: BatchQueueFilter; label: string; count: number }> = [
      { key: "all", label: "全部", count: counts.all },
      { key: "picked", label: "已选", count: counts.picked },
      { key: "failed", label: "失败", count: counts.failed },
      { key: "ok", label: "已导出", count: counts.ok },
      { key: "customCrop", label: "独立裁剪", count: counts.customCrop },
    ];
    return items.filter((item) => item.key === "all" || item.count > 0 || statusFilter === item.key);
  }, [counts, statusFilter]);

  return {
    query,
    setQuery,
    statusFilter,
    setStatusFilter,
    clearFilters,
    counts,
    filteredFiles,
    filterPills,
    hasActiveFilter: Boolean(query.trim() || statusFilter !== "all"),
  };
}

function handleFileClick(
  e: ReactMouseEvent<HTMLElement>,
  fileIndex: number,
  onSelectIndex: (idx: number) => void,
  onTogglePick: (idx: number, shift: boolean, cmd: boolean) => void,
) {
  clearHoverPreview();
  if (e.shiftKey || e.metaKey || e.ctrlKey) {
    onTogglePick(fileIndex, e.shiftKey, e.metaKey || e.ctrlKey);
  } else {
    onSelectIndex(fileIndex);
  }
}

function FilterPillButton({
  label,
  count,
  active,
  danger,
  onClick,
}: {
  label: string;
  count: number;
  active: boolean;
  danger?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={cn(
        "tnum inline-flex h-6 cursor-pointer items-center gap-1 rounded-[7px] border px-2 text-xs font-medium transition-colors select-none",
        active
          ? danger
            ? "border-[var(--status-danger-border)] bg-[var(--status-danger-bg)] text-status-danger"
            : "border-accent-border bg-accent-soft text-accent"
          : "border-transparent text-muted hover:bg-sunken hover:text-ink",
      )}
    >
      <span>{label}</span>
      <span>{count}</span>
    </button>
  );
}

const CAROUSEL_CARD_W = 60;
const CAROUSEL_CARD_GAP = 10;

/**
 * Collapsible horizontal virtualized bottom carousel (`data-testid="edit-files"`)
 * with left/right scrolling controls, filename/status filtering, direct pick checkboxes,
 * and grid view switcher.
 */
export function ImageEditFilmstrip({
  onPickFiles,
  onPickFolder,
  onClearFiles,
  onAddFromSources,
  compact,
  onToggleCompact,
  viewMode,
  onViewModeChange,
  files,
  selectedIndex,
  pickedCount,
  failCount,
  customCropCount,
  running,
  onSelectIndex,
  onTogglePick,
  onRemoveIndex,
  onSelectAllPicks,
  onInvertPicks,
  onPickByStatus,
  onClearPicks,
  onRemovePicked,
  searchQuery,
  onSearchQueryChange,
  statusFilter: controlledStatusFilter,
  onStatusFilterChange,
  className,
}: ImageEditFilmstripProps) {
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const [scrollMetrics, setScrollMetrics] = useState({
    canScrollLeft: false,
    canScrollRight: false,
    hasOverflow: false,
  });

  const {
    query,
    setQuery,
    statusFilter,
    setStatusFilter,
    clearFilters,
    counts,
    filteredFiles,
    filterPills,
    hasActiveFilter,
  } = useQueueFilters(
    files,
    pickedCount,
    failCount,
    customCropCount,
    searchQuery,
    onSearchQueryChange,
    controlledStatusFilter,
    onStatusFilterChange,
  );

  const colVirtualizer = useVirtualizer({
    horizontal: true,
    count: filteredFiles.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => CAROUSEL_CARD_W,
    getItemKey: (index) => filteredFiles[index]?.path || String(filteredFiles[index]?.index ?? index),
    overscan: 6,
    gap: CAROUSEL_CARD_GAP,
    initialRect: { width: 720, height: 100 },
  });

  const updateScrollButtons = useCallback(() => {
    const el = scrollRef.current;
    if (!el) {
      setScrollMetrics({ canScrollLeft: false, canScrollRight: false, hasOverflow: false });
      return;
    }
    const maxScroll = Math.max(0, el.scrollWidth - el.clientWidth);
    const hasOverflow = maxScroll > 2;
    const canScrollLeft = hasOverflow && el.scrollLeft > 2;
    const canScrollRight = hasOverflow && el.scrollLeft < maxScroll - 2;
    setScrollMetrics((prev) =>
      prev.canScrollLeft === canScrollLeft &&
      prev.canScrollRight === canScrollRight &&
      prev.hasOverflow === hasOverflow
        ? prev
        : { canScrollLeft, canScrollRight, hasOverflow },
    );
  }, []);

  useEffect(() => {
    if (compact) return;
    updateScrollButtons();
    const el = scrollRef.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(() => updateScrollButtons());
    ro.observe(el);
    return () => ro.disconnect();
  }, [compact, filteredFiles.length, updateScrollButtons]);

  // Keep selected thumbnail scrolled into view on keyboard or stage navigation
  useEffect(() => {
    if (compact || selectedIndex < 0) return;
    const visualIdx = filteredFiles.findIndex((f) => f.index === selectedIndex);
    if (visualIdx < 0) return;
    const el = scrollRef.current;
    if (el && typeof el.scrollTo === "function") {
      colVirtualizer.scrollToIndex(visualIdx, { align: "auto" });
    }
  }, [compact, selectedIndex, filteredFiles, colVirtualizer]);

  const curVisualIdx = useMemo(
    () => filteredFiles.findIndex((f) => f.index === selectedIndex),
    [filteredFiles, selectedIndex],
  );

  const prevDisabled = scrollMetrics.hasOverflow
    ? !scrollMetrics.canScrollLeft
    : filteredFiles.length <= 1 || curVisualIdx <= 0;
  const nextDisabled = scrollMetrics.hasOverflow
    ? !scrollMetrics.canScrollRight
    : filteredFiles.length <= 1 || curVisualIdx < 0 || curVisualIdx >= filteredFiles.length - 1;

  const handleCarouselStep = useCallback(
    (direction: -1 | 1) => {
      clearHoverPreview();
      const el = scrollRef.current;
      if (el && el.scrollWidth > el.clientWidth + 2) {
        const step = Math.max(240, Math.round((el.clientWidth || 480) * 0.72));
        if (typeof el.scrollBy === "function") {
          el.scrollBy({ left: direction * step, behavior: "smooth" });
        } else {
          el.scrollLeft += direction * step;
          updateScrollButtons();
        }
        return;
      }
      if (filteredFiles.length > 1) {
        const base = curVisualIdx >= 0 ? curVisualIdx : 0;
        const targetIdx = Math.max(0, Math.min(filteredFiles.length - 1, base + direction));
        const target = filteredFiles[targetIdx];
        if (target && target.index !== selectedIndex) {
          onSelectIndex(target.index);
        }
      }
    },
    [curVisualIdx, filteredFiles, onSelectIndex, selectedIndex, updateScrollButtons],
  );

  const nextViewMode = viewMode === "grid" ? "darkroom" : "grid";

  const [filtersOpen, setFiltersOpen] = useState(false);
  const visibleFilters = filtersOpen || hasActiveFilter;
  return (
    <aside
      data-testid="edit-files"
      data-selecting={visibleFilters || pickedCount > 0}
      className={cn("batch-film", className)}
    >
      <div className="batch-film-head">
        <div className="batch-import">
          <button onClick={onPickFiles} disabled={running}>
            <Images size={14} />
            打开图片
          </button>
          <i />
          <button onClick={onPickFolder} disabled={running}>
            <FolderPlus size={15} />
            打开文件夹
          </button>
          <div className="batch-film-options">
            <button
              className="batch-icon"
              data-testid="edit-mode-grid"
              aria-label={viewMode === "grid" ? "返回画布" : "网格批览"}
              aria-pressed={viewMode === "grid"}
              title={viewMode === "grid" ? "返回画布 (G)" : "网格批览 (G)"}
              disabled={!files.length}
              onClick={() => onViewModeChange(nextViewMode)}
            >
              <LayoutGrid />
            </button>
            <button
              className="batch-icon"
              aria-label="筛选与多选"
              title="筛选与多选"
              aria-expanded={visibleFilters}
              aria-pressed={visibleFilters}
              onClick={() => {
                if (visibleFilters) clearFilters();
                setFiltersOpen(!visibleFilters);
              }}
            >
              <Filter />
            </button>
            <button
              className="batch-icon"
              aria-label="从工作台导入"
              title="从工作台导入"
              onClick={onAddFromSources}
              disabled={running}
            >
              <Plus />
            </button>
            <button
              className="batch-icon"
              aria-label={compact ? "展开胶片列表" : "折叠胶片列表"}
              title={compact ? "展开胶片列表" : "折叠胶片列表"}
              onClick={onToggleCompact}
            >
              <ChevronDown className={compact ? "rotate-180" : ""} />
            </button>
          </div>
        </div>
        <div className="batch-film-hint tnum">
          {pickedCount > 0 ? (
            <button className="batch-link flex items-center gap-2" onClick={onClearPicks}>
              <span className="text-muted">仅导出已选 {pickedCount} 张</span>
              <span>取消选择</span>
            </button>
          ) : (
            <>
              {viewMode !== "grid" && curVisualIdx >= 0 && (
                <span className="truncate" title={filteredFiles[curVisualIdx].name}>
                  {filteredFiles[curVisualIdx].name}
                </span>
              )}
              {viewMode !== "grid" && <span>共 {files.length} 张</span>}
            </>
          )}
        </div>
        <button className="batch-film-clear shrink-0" disabled={running} onClick={onClearFiles}>
          清空列表
        </button>
      </div>
      {visibleFilters && (
        <div className="batch-filter-bar flex flex-wrap items-center gap-1">
          <Input
            size="small"
            leftIcon="search"
            aria-label="筛选文件名"
            placeholder="筛选文件名"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            wrapperClassName="w-[144px] shrink-0"
            rightSlot={
              query ? (
                <button
                  type="button"
                  aria-label="清空筛选关键词"
                  onClick={() => setQuery("")}
                  className="flex size-4 cursor-pointer items-center justify-center rounded text-subtle hover:bg-sunken hover:text-ink"
                >
                  <Icon name="x" size={11} />
                </button>
              ) : undefined
            }
          />

          {filterPills.length > 1 ? (
            <div className="flex flex-wrap items-center gap-1">
              {filterPills.map((pill) => (
                <FilterPillButton
                  key={pill.key}
                  label={pill.label}
                  count={pill.count}
                  active={statusFilter === pill.key}
                  danger={pill.key === "failed"}
                  onClick={() => setStatusFilter(pill.key)}
                />
              ))}
            </div>
          ) : null}
          <Button size="xs" variant="ghost" text="全选" onClick={onSelectAllPicks} />
          <Button size="xs" variant="ghost" text="反选" onClick={onInvertPicks} />
          {counts.failed > 0 ? (
            <Button size="xs" variant="ghost" text="选中失败" onClick={() => onPickByStatus("failed")} />
          ) : null}
          {counts.picked > 0 ? (
            <Button size="xs" variant="ghost" text="清空选区" onClick={onClearPicks} />
          ) : null}
          {counts.picked > 0 && !running ? (
            <Button
              size="xs"
              variant="ghost"
              text="移除已选"
              className="text-status-danger hover:text-status-danger"
              onClick={onRemovePicked}
            />
          ) : null}
        </div>
      )}
      {!compact && (
        <div className="batch-film-body">
          <button
            className="batch-page-step"
            aria-label="向左轮播"
            data-testid="edit-carousel-prev"
            disabled={prevDisabled}
            onClick={() => handleCarouselStep(-1)}
          >
            <ChevronLeft size={19} />
          </button>
          <div
            ref={scrollRef}
            data-testid="edit-filmstrip-list"
            className="batch-film-scroll"
            onScroll={() => {
              clearHoverPreview();
              updateScrollButtons();
            }}
            onWheel={(e) => {
              const el = e.currentTarget;
              if (el.scrollWidth > el.clientWidth + 2 && Math.abs(e.deltaY) > Math.abs(e.deltaX)) {
                el.scrollLeft += e.deltaY;
                updateScrollButtons();
              }
            }}
          >
            {!filteredFiles.length ? (
              <div className="batch-row h-full justify-center">
                没有符合筛选条件的图片
                <button className="batch-link" onClick={clearFilters}>
                  清空筛选
                </button>
              </div>
            ) : (
              <div className="relative h-full" style={{ width: colVirtualizer.getTotalSize() }}>
                {colVirtualizer.getVirtualItems().map((column) => {
                  const file = filteredFiles[column.index];
                  if (!file) return null;
                  const active = file.index === selectedIndex;
                  const status = fileStatusMeta(file.status);
                  return (
                    <div
                      key={column.key}
                      data-index={column.index}
                      className="absolute top-0 left-0 h-full"
                      style={{ width: CAROUSEL_CARD_W, transform: "translateX(" + column.start + "px)" }}
                    >
                      <HoverPreviewTarget
                        previewKey={"edit-file-" + file.path}
                        src={file.fileUrl}
                        title={file.name}
                        subtitle={file.err || file.output || undefined}
                        badge={status?.label}
                        className="h-full w-full"
                      >
                        <div
                          role="button"
                          tabIndex={0}
                          className="batch-thumb bg-checkerboard"
                          data-testid={"edit-file-item-" + file.index}
                          aria-label={file.name}
                          aria-current={active ? "true" : undefined}
                          data-picked={file.picked}
                          onKeyDown={(e) => {
                            if (
                              !e.nativeEvent.isComposing &&
                              e.target === e.currentTarget &&
                              (e.key === "Enter" || e.key === " ")
                            ) {
                              e.preventDefault();
                              onSelectIndex(file.index);
                            }
                          }}
                          onClick={(e) => handleFileClick(e, file.index, onSelectIndex, onTogglePick)}
                        >
                          <img
                            alt={file.name}
                            draggable={false}
                            src={toThumbUrl(file.fileUrl, 150)}
                            className="h-full w-full object-cover"
                          />
                          <button
                            className="batch-pick"
                            aria-label={file.picked ? "取消多选" : "多选此图"}
                            aria-pressed={!!file.picked}
                            onClick={(e) => {
                              e.stopPropagation();
                              clearHoverPreview();
                              onTogglePick(file.index, e.shiftKey, true);
                            }}
                          >
                            {file.picked && <Icon name="check" size={12} />}
                          </button>
                          <button
                            className="batch-remove"
                            aria-label="移除"
                            disabled={running}
                            onClick={(e) => {
                              e.stopPropagation();
                              clearHoverPreview();
                              onRemoveIndex(file.index);
                            }}
                          >
                            <X size={12} />
                          </button>
                          {file.hasCustomCrop && <span className="batch-file-tag">独立</span>}
                          {status && (
                            <span className={"batch-status " + status.tone} title={file.err || status.label}>
                              {status.label}
                            </span>
                          )}
                        </div>
                      </HoverPreviewTarget>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
          <button
            className="batch-page-step"
            aria-label="向右轮播"
            data-testid="edit-carousel-next"
            disabled={nextDisabled}
            onClick={() => handleCarouselStep(1)}
          >
            <ChevronRight size={19} />
          </button>
        </div>
      )}
    </aside>
  );
}

const GRID_HORIZONTAL_PAD = 24;
const GRID_GAP = 10;
const GRID_MIN_CARD_W = 152;
const GRID_CARD_FOOTER_H = 54;

/**
 * Row-virtualized multi-column Batch Contact Sheet (`data-testid="edit-batch-grid"`)
 * built for smooth 60fps browsing and multi-selection across 50-5000 images.
 */
export function ImageEditBatchGrid({
  files,
  selectedIndex,
  pickedCount,
  failCount,
  customCropCount,
  running,
  onSelectIndex,
  onInspectFile,
  onTogglePick,
  onRemoveIndex,
  onSelectAllPicks,
  onInvertPicks,
  onPickByStatus,
  onClearPicks,
  onRemovePicked,
  onExitGrid,
  onPickFiles,
  searchQuery,
  onSearchQueryChange,
  statusFilter: controlledStatusFilter,
  onStatusFilterChange,
  className,
}: ImageEditBatchGridProps) {
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const [gridWidth, setGridWidth] = useState(720);

  const {
    query,
    setQuery,
    statusFilter,
    setStatusFilter,
    clearFilters,
    counts,
    filteredFiles,
    filterPills,
    hasActiveFilter,
  } = useQueueFilters(
    files,
    pickedCount,
    failCount,
    customCropCount,
    searchQuery,
    onSearchQueryChange,
    controlledStatusFilter,
    onStatusFilterChange,
  );

  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;

    const update = () => {
      const next = el.clientWidth || el.getBoundingClientRect().width;
      if (next > 0) {
        setGridWidth((prev) => (Math.abs(prev - next) > 1 ? next : prev));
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

  const innerWidth = Math.max(240, gridWidth - GRID_HORIZONTAL_PAD);
  const cols = Math.max(2, Math.min(6, Math.floor((innerWidth + GRID_GAP) / (GRID_MIN_CARD_W + GRID_GAP))));
  const cardWidth = Math.max(120, (innerWidth - GRID_GAP * (cols - 1)) / cols);
  const previewHeight = Math.round(cardWidth * 0.78);
  const rowHeight = previewHeight + GRID_CARD_FOOTER_H;
  const rowCount = Math.ceil(filteredFiles.length / cols);

  const rowVirtualizer = useVirtualizer({
    count: rowCount,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => rowHeight,
    overscan: 3,
    gap: GRID_GAP,
    initialRect: { width: 720, height: 520 },
  });

  useEffect(() => {
    rowVirtualizer.measure();
  }, [rowVirtualizer, rowHeight, cols]);

  return (
    <section
      data-testid="edit-batch-grid"
      className={cn(
        "bento-shadow flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-[16px] border border-hairline bg-card",
        className,
      )}
    >
      {/* Top Bar */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-divider bg-card-header px-3.5 py-2.5">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <span className="text-[13px] font-semibold text-ink">网格批览</span>
          <span className="tnum text-xs text-muted">
            {hasActiveFilter ? `显示 ${filteredFiles.length} / ${files.length} 张` : `共 ${files.length} 张`}
          </span>
        </div>

        <Button
          text="返回画布"
          size="small"
          variant="outline"
          onClick={() => {
            clearHoverPreview();
            onExitGrid();
          }}
        />
      </div>

      {/* Filter & Batch Operation Bar */}
      {files.length > 0 ? (
        <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-divider bg-card px-3.5 py-2">
          <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1.5">
            <Input
              size="small"
              leftIcon="search"
              aria-label="批览筛选文件名"
              placeholder="筛选文件名"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              wrapperClassName="w-[180px] shrink-0"
              rightSlot={
                query ? (
                  <button
                    type="button"
                    aria-label="清空批览搜索"
                    onClick={() => setQuery("")}
                    className="flex size-4 cursor-pointer items-center justify-center rounded text-subtle hover:bg-sunken hover:text-ink"
                  >
                    <Icon name="x" size={11} />
                  </button>
                ) : undefined
              }
            />

            <div className="flex flex-wrap items-center gap-1">
              {filterPills.map((pill) => (
                <FilterPillButton
                  key={pill.key}
                  label={pill.label}
                  count={pill.count}
                  active={statusFilter === pill.key}
                  danger={pill.key === "failed"}
                  onClick={() => setStatusFilter(pill.key)}
                />
              ))}
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-1.5">
            <Button text="全选" size="xs" variant="outline" onClick={onSelectAllPicks} />
            <Button text="反选" size="xs" variant="outline" onClick={onInvertPicks} />
            {counts.failed > 0 ? (
              <Button text="选中失败" size="xs" variant="outline" onClick={() => onPickByStatus("failed")} />
            ) : null}
            {counts.customCrop > 0 ? (
              <Button
                text="选中独立裁剪"
                size="xs"
                variant="outline"
                onClick={() => onPickByStatus("customCrop")}
              />
            ) : null}
            {counts.picked > 0 ? (
              <Button text="清空选区" size="xs" variant="ghost" onClick={onClearPicks} />
            ) : null}
            {counts.picked > 0 ? (
              <Button
                text="移除已选"
                size="xs"
                variant="danger"
                disabled={running}
                onClick={onRemovePicked}
              />
            ) : null}
          </div>
        </div>
      ) : null}

      {/* Virtualized Grid Viewport */}
      {files.length === 0 ? (
        <div className="flex min-h-0 flex-1 items-center justify-center p-6">
          <EmptyNotice
            title="暂无待处理图片"
            subtitle="拖入图片或文件夹，每次最多导入 5000 张"
            action={
              onPickFiles ? (
                <Button size="small" variant="primary" icon="plus" text="选择图片" onClick={onPickFiles} />
              ) : undefined
            }
          />
        </div>
      ) : filteredFiles.length === 0 ? (
        <div className="flex min-h-0 flex-1 items-center justify-center p-6">
          <EmptyNotice
            title="没有符合筛选条件的图片"
            subtitle="请调整文件名关键词或切换状态筛选"
            action={<Button size="small" variant="outline" text="清空筛选" onClick={clearFilters} />}
          />
        </div>
      ) : (
        <div
          ref={scrollRef}
          data-testid="edit-batch-grid-scroll"
          className="scroll-gutter min-h-0 flex-1 overflow-y-auto p-3"
        >
          <div className="relative w-full" style={{ height: `${rowVirtualizer.getTotalSize()}px` }}>
            {rowVirtualizer.getVirtualItems().map((vRow) => {
              const startIdx = vRow.index * cols;
              const rowFiles = filteredFiles.slice(startIdx, startIdx + cols);
              return (
                <div
                  key={vRow.key}
                  style={{
                    position: "absolute",
                    top: 0,
                    left: 0,
                    width: "100%",
                    height: `${rowHeight}px`,
                    transform: `translateY(${vRow.start}px)`,
                    display: "grid",
                    gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))`,
                    gridTemplateRows: "minmax(0, 1fr)",
                    gap: `${GRID_GAP}px`,
                    overflow: "hidden",
                  }}
                >
                  {rowFiles.map((file) => {
                    const active = file.index === selectedIndex;
                    const statusMeta = fileStatusMeta(file.status);
                    const thumbSrc = toThumbUrl(file.fileUrl, 240);

                    return (
                      <HoverPreviewTarget
                        key={file.path || file.index}
                        previewKey={`edit-grid-${file.index}-${file.path}`}
                        src={file.fileUrl}
                        title={file.name}
                        subtitle={file.err || (file.output ? `已输出至 ${file.output}` : undefined)}
                        badge={statusMeta?.label}
                        badgeVariant={
                          statusMeta?.tone === "ok"
                            ? "success"
                            : statusMeta?.tone === "failed"
                              ? "danger"
                              : "neutral"
                        }
                        className="h-full min-h-0 min-w-0"
                      >
                        <div
                          role="button"
                          tabIndex={0}
                          data-testid={`edit-grid-item-${file.index}`}
                          aria-current={active ? "true" : undefined}
                          onClick={(e) => handleFileClick(e, file.index, onSelectIndex, onTogglePick)}
                          onDoubleClick={(e) => {
                            e.stopPropagation();
                            clearHoverPreview();
                            onInspectFile(file.index);
                          }}
                          onKeyDown={(e) => {
                            if (e.target !== e.currentTarget || e.nativeEvent.isComposing) return;
                            if (e.key === "Enter") {
                              e.preventDefault();
                              clearHoverPreview();
                              onInspectFile(file.index);
                            } else if (e.key === " ") {
                              e.preventDefault();
                              onSelectIndex(file.index);
                            }
                          }}
                          className={cn(
                            "group flex h-full min-h-0 cursor-pointer flex-col overflow-hidden rounded-[12px] border transition-[border-color,background-color] duration-150 select-none",
                            active
                              ? "border-accent bg-accent-soft ring-1 ring-accent/30"
                              : file.picked
                                ? "border-accent-border bg-accent-soft/40 hover:bg-accent-soft/65"
                                : "border-hairline bg-sunken/70 hover:border-strong hover:bg-sunken",
                          )}
                        >
                          {/* Preview Thumbnail */}
                          <div className="bg-checkerboard relative min-h-0 flex-1 overflow-hidden">
                            {thumbSrc ? (
                              <img
                                src={thumbSrc}
                                alt={file.name}
                                loading="lazy"
                                decoding="async"
                                draggable={false}
                                className="absolute inset-0 h-full w-full object-contain p-1 select-none"
                              />
                            ) : null}

                            {/* Top-left Pick Toggle Checkbox */}
                            <button
                              type="button"
                              aria-label={file.picked ? "取消多选" : "多选此图"}
                              aria-pressed={Boolean(file.picked)}
                              onClick={(e) => {
                                e.stopPropagation();
                                clearHoverPreview();
                                onTogglePick(file.index, e.shiftKey, true);
                              }}
                              className={cn(
                                "absolute top-1.5 left-1.5 z-10 flex size-5 cursor-pointer items-center justify-center rounded-[6px] border shadow-xs transition-all",
                                file.picked
                                  ? "border-accent bg-accent text-on-accent opacity-100"
                                  : "border-strong bg-card/90 text-transparent opacity-85 hover:border-accent hover:opacity-100",
                              )}
                            >
                              <Icon name="check" size={12} strokeWidth={2.6} />
                            </button>

                            {file.hasCustomCrop && (
                              <span className="absolute right-1.5 top-1.5 rounded-md bg-card px-1.5 py-0.5 text-[11px] text-ink">
                                独立裁剪
                              </span>
                            )}
                          </div>

                          {/* Card Footer */}
                          <div className="flex h-[54px] shrink-0 flex-col justify-center gap-1 border-t border-divider bg-card px-2 py-1.5">
                            <div className="flex min-w-0 items-center gap-1">
                              <span className="tnum shrink-0 text-xs text-subtle">{file.index + 1}</span>
                              <span className="min-w-0 flex-1 truncate text-xs font-medium text-ink">
                                {file.name}
                              </span>
                            </div>
                            <div className="flex items-center justify-between gap-1">
                              <span
                                className={cn(
                                  "min-w-0 flex-1 truncate text-[11px]",
                                  file.err || statusMeta?.tone === "failed"
                                    ? "text-status-danger"
                                    : statusMeta?.tone === "ok"
                                      ? "text-status-ok"
                                      : "text-muted",
                                )}
                                title={file.err || undefined}
                              >
                                {file.err || statusMeta?.label}
                              </span>
                              <TooltipGroup className="flex shrink-0 items-center gap-1">
                                <Button
                                  size="xs"
                                  variant="ghost"
                                  text="精修"
                                  onClick={(e) => {
                                    e.stopPropagation();
                                    clearHoverPreview();
                                    onInspectFile(file.index);
                                  }}
                                />
                                <Tooltip content="移除" side="top">
                                  <IconButton
                                    icon="x"
                                    size={24}
                                    variant="ghost"
                                    disabled={running}
                                    aria-label="移除"
                                    onClick={(e) => {
                                      e.stopPropagation();
                                      clearHoverPreview();
                                      onRemoveIndex(file.index);
                                    }}
                                  />
                                </Tooltip>
                              </TooltipGroup>
                            </div>
                          </div>
                        </div>
                      </HoverPreviewTarget>
                    );
                  })}
                </div>
              );
            })}
          </div>
        </div>
      )}
    </section>
  );
}
