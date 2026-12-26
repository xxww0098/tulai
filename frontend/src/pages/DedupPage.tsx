import { memo, useRef, useState } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { HoverPreviewTarget } from "@/components/HoverPreview";
import {
  BentoCard,
  EmptyNotice,
  FlushPane,
  PageSkeleton,
  PageToolbar,
  PaneHeader,
} from "@/components/primitives";
import { Button, DropZoneOverlay, Icon, Progress, Switch, Tabs, Tooltip } from "@/components/ui";
import { toThumbUrl } from "@/lib/assets";
import { cn } from "@/lib/cn";
import { Core, Dedup, invokeIpc, useFileDrop } from "@/lib/ipc";
import { useDedup, usePageLoading, type DedupGroupDTO, type DedupStateDTO, type DedupSigDTO } from "@/store";

const LEVEL_TABS = [
  { value: 0, label: "宽松" },
  { value: 1, label: "均衡" },
  { value: 2, label: "严格" },
  { value: 3, label: "同场景" },
];

const EMPTY_DEDUP_STATE: DedupStateDTO = {
  items: [],
  itemCount: 0,
  level: 1,
  levelHint: "",
  threshold: 0,
  outDir: "",
  resolvedOut: "",
  more: false,
  flatColorOk: false,
  busy: false,
  scanned: 0,
  total: 0,
  note: "",
  err: "",
  hasReport: false,
  unique: 0,
  duplicates: 0,
  groupCount: 0,
  savedDir: "",
  groups: [],
};

function ComparisonImage({ item, keep, testId }: { item: DedupSigDTO; keep: boolean; testId: string }) {
  const label = keep ? "保留" : "重复";
  const thumbnail = toThumbUrl(item.fileUrl, 240);
  const dimensions = item.width && item.height ? `${item.width} × ${item.height}` : "";
  return (
    <HoverPreviewTarget
      previewKey={testId}
      src={item.fileUrl}
      title={item.name}
      subtitle={item.size ? `${dimensions}  ${item.size}` : dimensions}
      badge={label}
      badgeVariant={keep ? "success" : "warn"}
      className="min-w-0"
    >
      <button
        type="button"
        data-testid={testId}
        disabled={!item.path}
        aria-label={`${label}，在文件夹中显示 ${item.name}`}
        onClick={() => void invokeIpc(() => Core.revealPath(item.path), { toastOnError: true })}
        className="group flex w-full cursor-pointer flex-col gap-1.5 rounded-[10px] text-left disabled:cursor-default"
      >
        <div className="flex aspect-[4/3] w-full items-center justify-center overflow-hidden rounded-[10px] bg-sunken dark:bg-media">
          {thumbnail && (
            <img
              src={thumbnail}
              alt={item.name}
              loading="lazy"
              decoding="async"
              draggable={false}
              className="size-full object-contain"
            />
          )}
        </div>
        <div className="flex w-full items-center gap-2 text-xs">
          <span className={cn("shrink-0 font-medium", keep ? "text-status-ok" : "text-status-warn")}>
            {label}
          </span>
          <span className="truncate group-hover:text-accent">{item.name}</span>
        </div>
        <div className="tnum flex w-full flex-wrap items-center gap-x-2 text-[11px] text-muted">
          <span>{dimensions}</span>
          <span>{item.size}</span>
          {item.path && (
            <Icon name="folder-open" size={13} className="ml-auto shrink-0 group-hover:text-accent" />
          )}
        </div>
      </button>
    </HoverPreviewTarget>
  );
}

const DedupGroupCard = memo(function DedupGroupCard({ grp, grpIdx }: { grp: DedupGroupDTO; grpIdx: number }) {
  const groupNum = grp.index > 0 ? grp.index : grpIdx + 1;
  return (
    <section
      data-testid={`dedup-group-${groupNum}`}
      className={cn("space-y-2.5 pb-2", grpIdx > 0 && "border-t border-divider pt-3")}
    >
      <div className="tnum flex items-center gap-3 text-xs">
        <h3 className="font-semibold">相似组 #{groupNum}</h3>
        <span className="text-muted">视觉差异度 {grp.distance}</span>
      </div>
      <div className="grid grid-cols-[repeat(auto-fill,minmax(174px,1fr))] gap-4">
        <ComparisonImage item={grp.keep} keep testId={`dedup-keep-${groupNum}`} />
        {grp.dupes.map((item, i) => (
          <ComparisonImage
            key={item.path || i}
            item={item}
            keep={false}
            testId={`dedup-dupe-${groupNum}-${i}`}
          />
        ))}
      </div>
    </section>
  );
});

const PENDING_POOL_MAX_RENDER = 60;

export function DedupPage() {
  const rawState = useDedup();
  const loading = usePageLoading("dedup");
  const st = rawState ?? EMPTY_DEDUP_STATE;
  const [showInputs, setShowInputs] = useState(false);
  const [poolLimit, setPoolLimit] = useState(PENDING_POOL_MAX_RENDER);
  const groupsScrollRef = useRef<HTMLDivElement | null>(null);

  const items = st.items ?? [];
  const groups = st.groups ?? [];
  const groupVirtualizer = useVirtualizer({
    count: groups.length,
    getScrollElement: () => groupsScrollRef.current,
    estimateSize: () => 220,
    gap: 10,
    overscan: 4,
    initialRect: { width: 1000, height: 600 },
    getItemKey: (idx) => {
      const grp = groups[idx];
      const groupNum = grp.index > 0 ? grp.index : idx + 1;
      return `grp-${groupNum}-${grp.keep.path || idx}`;
    },
  });

  const { isDragging } = useFileDrop({
    enabled: !Boolean(st.busy),
    onDrop: (paths) => {
      if (paths.length > 0) {
        void invokeIpc(() => Dedup.dedupIngestPaths(paths), { toastOnError: true });
      }
    },
  });

  if (!rawState && loading) {
    return <PageSkeleton page="dedup" />;
  }

  const visibleItems = st.more ? items.slice(0, poolLimit) : items.slice(0, 24);
  const hasMorePool = st.more && items.length > poolLimit;
  const poolVisible = !st.hasReport || showInputs;
  const outDirLabel = st.resolvedOut || st.outDir || "自动";

  return (
    <div className="relative flex h-full min-h-0 flex-1 flex-col bg-paper">
      <DropZoneOverlay active={isDragging} label="松开以导入待去重图片" sublabel="支持拖入多张图片或文件夹" />

      {/* 顶部悬浮操作栏：素材导入与启动去重 */}
      <PageToolbar
        left={
          <div className="flex flex-wrap items-center gap-1.5">
            <Button
              text="添加图片"
              size="small"
              icon="plus"
              variant="outline"
              disabled={Boolean(st.busy)}
              onClick={() => void invokeIpc(() => Dedup.dedupAddFiles(), { toastOnError: true })}
            />
            <Button
              text="添加文件夹"
              size="small"
              icon="folder"
              variant="outline"
              disabled={Boolean(st.busy)}
              onClick={() => void invokeIpc(() => Dedup.dedupAddFolder(), { toastOnError: true })}
            />
            {st.itemCount > 0 ? (
              <Button
                text="清空列表"
                size="small"
                variant="ghost"
                disabled={Boolean(st.busy)}
                onClick={() => void invokeIpc(() => Dedup.dedupClear(), { toastOnError: true })}
              />
            ) : null}
          </div>
        }
        right={
          <Button
            data-testid="dedup-start-btn"
            text={st.busy ? "扫描中…" : "开始去重"}
            size="small"
            icon="layers"
            variant="primary"
            busy={Boolean(st.busy)}
            disabled={st.itemCount < 2 || Boolean(st.busy)}
            onClick={() => void invokeIpc(() => Dedup.dedupStart(), { toastOnError: true })}
          />
        }
      />
      <div className="flex min-h-0 flex-1 flex-col gap-3 px-3 pb-3">
        <BentoCard compact className="shrink-0 gap-2">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <div className="flex items-center gap-1.5">
              <Tabs
                size="small"
                value={String(st.level)}
                aria-label="相似度"
                options={LEVEL_TABS.map(({ value, label }) => ({
                  value: String(value),
                  label,
                  disabled: st.busy,
                  "data-testid": `dedup-level-${value}`,
                }))}
                onValueChange={(level) =>
                  void invokeIpc(() => Dedup.dedupSetLevel(Number(level)), { toastOnError: true })
                }
              />
              {st.levelHint && (
                <Tooltip content={st.levelHint}>
                  <button
                    type="button"
                    className="inline-flex size-5 items-center justify-center rounded text-muted hover:text-ink"
                    aria-label="相似度说明"
                  >
                    <Icon name="info" size={14} />
                  </button>
                </Tooltip>
              )}
            </div>
            <Tooltip content="启用后，纯白和纯黑等不同颜色的纯色图也会判为重复">
              <div className="flex items-center">
                <Switch
                  label="纯色图不区分颜色"
                  size="small"
                  checked={Boolean(st.flatColorOk)}
                  disabled={st.busy}
                  onCheckedChange={(value) =>
                    void invokeIpc(() => Dedup.dedupSetFlatColor(value), { toastOnError: true })
                  }
                />
              </div>
            </Tooltip>
            <div className="ml-auto flex min-w-0 flex-[1_1_218px] items-center justify-end gap-2 text-xs">
              <span className="shrink-0 text-muted">输出目录</span>
              <Tooltip content={outDirLabel}>
                <span tabIndex={0} className="truncate select-text">
                  {outDirLabel}
                </span>
              </Tooltip>
              <Button
                text="更改"
                size="xs"
                variant="outline"
                aria-label="更改输出目录"
                disabled={st.busy}
                onClick={() => void invokeIpc(() => Dedup.dedupPickOutDir(), { toastOnError: true })}
              />
              {!st.hasReport && (
                <Button
                  size="xs"
                  text="打开"
                  variant="ghost"
                  aria-label="打开输出目录"
                  onClick={() => void invokeIpc(() => Dedup.dedupOpenOutDir(), { toastOnError: true })}
                />
              )}
            </div>
          </div>
          {(st.busy || st.note || st.err) && (
            <div className="space-y-1.5 text-xs">
              <div
                role={st.err ? "alert" : "status"}
                className="tnum flex items-center justify-between gap-2"
              >
                <span
                  className={cn(
                    "min-w-0 select-text [overflow-wrap:anywhere]",
                    st.err ? "text-status-danger" : "text-muted",
                  )}
                >
                  {st.err || st.note || "正在比对图片…"}
                </span>
                {st.busy && st.total > 0 && (
                  <span>
                    {st.scanned} / {st.total}
                  </span>
                )}
              </div>
              {st.busy && (
                <Progress
                  aria-label="扫描进度"
                  value={st.total > 0 ? st.scanned / st.total : 0}
                  indeterminate={!st.total}
                />
              )}
            </div>
          )}
        </BentoCard>

        <FlushPane
          data-testid="dedup-queue"
          className={cn(st.hasReport ? "max-h-[31%] flex-none" : "min-h-0 flex-1")}
        >
          <div className="flex min-h-[44px] shrink-0 items-center gap-3 border-b border-divider bg-card-header px-3">
            {st.hasReport ? (
              <button
                type="button"
                className="tnum flex flex-1 cursor-pointer items-center justify-between py-2.5 text-[13px] font-semibold"
                onClick={() => setShowInputs(!showInputs)}
                aria-expanded={poolVisible}
                aria-controls="dedup-sources"
              >
                原始图片 ({st.itemCount})
                <Icon name={poolVisible ? "chevron-up" : "chevron-down"} size={15} />
              </button>
            ) : (
              <h2 className="tnum flex-1 text-[13px] font-semibold">
                待扫描图片{st.itemCount > 0 && ` (${st.itemCount})`}
              </h2>
            )}
            {st.itemCount === 1 && !st.hasReport && (
              <span className="text-xs text-muted">还需添加一张图片</span>
            )}
            {poolVisible && st.itemCount > 24 && (
              <Button
                data-testid="dedup-more-btn"
                text={st.more ? "仅显示前 24 张" : "显示更多"}
                size="xs"
                variant="ghost"
                onClick={() => {
                  setPoolLimit(PENDING_POOL_MAX_RENDER);
                  void invokeIpc(() => Dedup.dedupSetMore(!st.more), { toastOnError: true });
                }}
              />
            )}
          </div>
          {poolVisible &&
            (items.length === 0 ? (
              <button
                type="button"
                disabled={st.busy}
                onClick={() => void invokeIpc(() => Dedup.dedupAddFiles(), { toastOnError: true })}
                className="flex min-h-0 flex-1 cursor-pointer flex-col items-center justify-center gap-3 text-[13px] text-muted hover:bg-sunken/50 hover:text-accent"
              >
                <Icon name="images" size={26} />
                选择或拖入至少两张图片进行比对
              </button>
            ) : (
              <div id="dedup-sources" className="min-h-0 overflow-y-auto p-3">
                <div
                  className={cn(
                    "grid gap-3",
                    st.hasReport
                      ? "grid-cols-[repeat(auto-fill,minmax(72px,1fr))]"
                      : "grid-cols-[repeat(auto-fill,minmax(112px,1fr))]",
                  )}
                >
                  {visibleItems.map((item, index) => (
                    <HoverPreviewTarget
                      key={item.path || index}
                      previewKey={`dedup-input-${index}-${item.path}`}
                      src={item.fileUrl}
                      title={item.name}
                      className="min-w-0"
                    >
                      <button
                        type="button"
                        className="flex w-full cursor-pointer flex-col gap-1.5 rounded-[8px] text-left text-muted hover:text-accent"
                        disabled={!item.path}
                        aria-label={`在文件夹中显示 ${item.name}`}
                        onClick={() =>
                          void invokeIpc(() => Core.revealPath(item.path), { toastOnError: true })
                        }
                      >
                        <div className="aspect-square w-full overflow-hidden rounded-[8px] bg-sunken">
                          {item.fileUrl && (
                            <img
                              src={toThumbUrl(item.fileUrl, 240)}
                              alt={item.name}
                              className="size-full object-contain"
                              loading="lazy"
                              decoding="async"
                              draggable={false}
                            />
                          )}
                        </div>
                        <span className="w-full truncate text-xs">{item.name}</span>
                      </button>
                    </HoverPreviewTarget>
                  ))}
                </div>
                {hasMorePool && (
                  <Button
                    text={`再显示 ${Math.min(items.length - poolLimit, PENDING_POOL_MAX_RENDER)} 张`}
                    size="xs"
                    variant="ghost"
                    className="mt-2 w-full"
                    onClick={() => setPoolLimit((n) => n + PENDING_POOL_MAX_RENDER)}
                  />
                )}
              </div>
            ))}
        </FlushPane>

        {st.hasReport && (
          <div data-testid="dedup-report" className="flex min-h-0 flex-1 flex-col">
            <FlushPane>
              <PaneHeader
                title={`去重结果（${groups.length} 组）`}
                right={
                  <div className="tnum flex items-center gap-4 text-xs">
                    <span>保留 {st.unique} 张</span>
                    <span className={st.duplicates ? "text-status-warn" : "text-muted"}>
                      重复 {st.duplicates} 张
                    </span>
                    {st.savedDir && (
                      <Tooltip content={st.savedDir}>
                        <Button
                          text="打开结果目录"
                          icon="folder-open"
                          variant="outline"
                          size="small"
                          onClick={() =>
                            void invokeIpc(() => Dedup.dedupOpenOutDir(), { toastOnError: true })
                          }
                        />
                      </Tooltip>
                    )}
                  </div>
                }
              />
              <div ref={groupsScrollRef} className="min-h-0 flex-1 overflow-y-auto p-3.5">
                {groups.length === 0 ? (
                  <EmptyNotice className="h-full" title="未发现重复图片" />
                ) : (
                  <div className="relative w-full" style={{ height: `${groupVirtualizer.getTotalSize()}px` }}>
                    {groupVirtualizer.getVirtualItems().map((vRow) => {
                      const grpIdx = vRow.index;
                      const grp = groups[grpIdx];
                      return (
                        <div
                          key={vRow.key}
                          data-index={grpIdx}
                          ref={groupVirtualizer.measureElement}
                          style={{
                            position: "absolute",
                            top: 0,
                            left: 0,
                            width: "100%",
                            transform: `translateY(${vRow.start}px)`,
                          }}
                        >
                          <DedupGroupCard grp={grp} grpIdx={grpIdx} />
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            </FlushPane>
          </div>
        )}
      </div>
    </div>
  );
}
