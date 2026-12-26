import { Button, Icon, Tabs, Tooltip } from "@/components/ui";
import { isDoubaoAccount } from "@/lib/accountQuota";
import type { PlatformSyncKind } from "@/lib/accountSync";
import { cn } from "@/lib/cn";
import { Browser, invokeIpc } from "@/lib/ipc";
import { getProviderMark, PROVIDER_OPTIONS } from "@/lib/providers";
import { refreshBrowser, type BrowserRowDTO, type BrowserStateDTO } from "@/store";

export function BrowserPlatformFilter({
  filterPlat,
  onFilterPlatChange,
}: {
  filterPlat: string;
  onFilterPlatChange: (plat: string) => void;
}) {
  return (
    <Tabs
      data-testid="browser-platform-filter"
      aria-label="按平台筛选账号"
      className="mr-1 [&_[role=tab]]:px-1.5"
      variant="segmented"
      size="small"
      options={[
        { value: "全部", label: "全部" },
        ...PROVIDER_OPTIONS.map((opt) => ({
          value: opt.value,
          label: opt.label,
          iconOnly: true,
          tooltip: opt.label,
          iconNode: (
            <span
              className={cn(
                "inline-flex size-[18px] shrink-0 items-center justify-center rounded-[5px] transition-colors",
                filterPlat === opt.value && "bg-white/95",
              )}
            >
              <img
                src={getProviderMark(opt.value)}
                alt=""
                aria-hidden="true"
                className="size-3.5 object-contain"
                draggable={false}
              />
            </span>
          ),
        })),
      ]}
      value={filterPlat}
      onValueChange={onFilterPlatChange}
    />
  );
}

export function BrowserToolbar({
  st,
  checkedVisibleCount,
  rows,
  allRows,
  onStopClearHistory,
  onStopSyncUsernames,
  onStopSyncStatus,
  onStopProbeImage,
  onSyncUsernames,
  onOpenProbeImageDialog,
  onOpenClearHistoryDialog,
  onOpenFingerprints,
  onOpenNewDialog,
}: {
  st: BrowserStateDTO;
  checkedVisibleCount: number;
  rows: BrowserRowDTO[];
  allRows: BrowserRowDTO[];
  onStopClearHistory: () => void;
  onStopSyncUsernames: () => void;
  onStopSyncStatus: (kind: PlatformSyncKind) => void;
  onStopProbeImage: () => void;
  onSyncUsernames: (targets: BrowserRowDTO[]) => void;
  onOpenProbeImageDialog: (targets: BrowserRowDTO[]) => void;
  onOpenClearHistoryDialog: (targets: BrowserRowDTO[]) => void;
  onOpenFingerprints: (targets: BrowserRowDTO[]) => void;
  onOpenNewDialog: () => void;
}) {
  const running = Boolean(st.running);
  const batchActive = Boolean(st.batchActive);
  const clearingActive = batchActive && st.batchKind === "clearing";
  const syncingActive = batchActive && st.batchKind === "syncing";
  const syncingStatusActive = batchActive && st.batchKind === "syncing_status";
  const probingImageActive = batchActive && st.batchKind === "probing_image";

  if (!allRows.length && !batchActive) return null;

  // Batch actions include checked accounts hidden by the current filter.
  const selected = st.checkedCount > 0;
  const targets = selected ? allRows.filter((row) => row.checked) : rows;
  const doubaoTargets = targets.filter(isDoubaoAccount);
  const scope = selected ? "所选" : "当前列表";
  const action = selected ? "batch" : "quick";

  return (
    <div className="flex flex-wrap items-center justify-end gap-x-1 gap-y-1.5">
      {clearingActive ? (
        <Button
          data-testid="browser-stop-clear-history-btn"
          text="停止清理"
          size="small"
          icon="square"
          variant="danger"
          onClick={onStopClearHistory}
        />
      ) : syncingActive ? (
        <Button
          data-testid="browser-stop-sync-names-btn"
          text="停止同步"
          size="small"
          icon="square"
          variant="danger"
          onClick={onStopSyncUsernames}
        />
      ) : syncingStatusActive ? (
        <Button
          data-testid="browser-stop-sync-qwen-btn"
          text="停止同步"
          size="small"
          icon="square"
          variant="danger"
          onClick={() => {
            if (st.batchText.includes("豆包")) {
              onStopSyncStatus("doubao");
            } else if (st.batchText.includes("Gemini")) {
              onStopSyncStatus("gemini");
            } else if (st.batchText.includes("即梦")) {
              onStopSyncStatus("jimeng");
            } else {
              onStopSyncStatus("qwen");
            }
          }}
        />
      ) : probingImageActive ? (
        <Button
          data-testid="browser-stop-probe-image-btn"
          text="停止检测"
          size="small"
          icon="square"
          variant="danger"
          onClick={onStopProbeImage}
        />
      ) : batchActive ? (
        <Button
          data-testid="browser-batch-btn"
          text="停止批量"
          size="small"
          icon="square"
          variant="danger"
          onClick={() => void invokeIpc(() => Browser.runBrowserBatch(true), { after: refreshBrowser })}
        />
      ) : targets.length > 0 ? (
        <>
          {selected && (
            <Tooltip content="取消所有账号的选择" side="bottom">
              <button
                type="button"
                className="tnum inline-flex h-7 cursor-pointer items-center gap-1 whitespace-nowrap rounded-lg px-1.5 text-xs text-accent hover:bg-accent-soft"
                aria-label={`清空已选的 ${st.checkedCount} 个账号`}
                onClick={() =>
                  void invokeIpc(() => Browser.toggleAllBrowserChecks(false), { after: refreshBrowser })
                }
              >
                已选 {st.checkedCount}
                {checkedVisibleCount < st.checkedCount && (
                  <span className="text-status-warn">含隐藏 {st.checkedCount - checkedVisibleCount}</span>
                )}
                <Icon name="x" size={12} />
              </button>
            </Tooltip>
          )}
          <Tooltip
            content={
              running ? "任务运行中，暂不可同步" : `同步${scope} ${targets.length} 个账号的用户名和额度`
            }
            side="bottom"
          >
            <Button
              data-testid={`browser-${action}-sync-names-btn`}
              className="px-1.5"
              text="同步"
              size="small"
              variant="ghost"
              disabled={running}
              onClick={() => onSyncUsernames(targets)}
            />
          </Tooltip>
          {selected && (
            <Button
              data-testid="browser-batch-fingerprint-btn"
              text="指纹设置"
              size="small"
              variant="ghost"
              className="px-1.5"
              onClick={() => onOpenFingerprints(targets)}
            />
          )}
          {doubaoTargets.length > 0 && (
            <Tooltip
              content={
                running
                  ? "任务运行中，暂不可检测生图能力"
                  : `检测${scope} ${doubaoTargets.length} 个豆包账号能否生成图片`
              }
              side="bottom"
            >
              <Button
                data-testid={`browser-${action}-probe-image-btn`}
                className="px-1.5"
                text={
                  selected && doubaoTargets.length !== targets.length
                    ? `检测生图能力 (${doubaoTargets.length})`
                    : "检测生图能力"
                }
                size="small"
                variant="ghost"
                disabled={running}
                onClick={() => onOpenProbeImageDialog(doubaoTargets)}
              />
            </Tooltip>
          )}
          <Tooltip
            content={running ? "任务运行中，暂不可清理" : `清理${scope} ${targets.length} 个账号的网页对话`}
            side="bottom"
          >
            <Button
              data-testid={`browser-${action}-clear-history-btn`}
              className="px-1.5"
              text="清理对话"
              size="small"
              variant="ghost"
              disabled={running}
              onClick={() => onOpenClearHistoryDialog(targets)}
            />
          </Tooltip>
          {selected && (
            <Button
              data-testid="browser-batch-btn"
              text="批量打开"
              size="small"
              variant="ghost"
              className="px-1.5"
              onClick={() => void invokeIpc(() => Browser.runBrowserBatch(false), { after: refreshBrowser })}
            />
          )}
        </>
      ) : null}
      <Tooltip content={running ? "任务运行中，暂不可新建账号" : "添加独立登录的账号"} side="bottom">
        <Button
          data-testid="browser-new-btn"
          text="新建账号"
          size="small"
          icon="plus"
          variant="primary"
          disabled={running}
          onClick={onOpenNewDialog}
        />
      </Tooltip>
    </div>
  );
}
