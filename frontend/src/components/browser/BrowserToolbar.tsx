import { Button, Tabs, Tooltip } from "@/components/ui";
import {
  isDoubaoAccount,
  isGeminiAccount,
  isJimengAccount,
  isQwenAccount,
} from "@/lib/accountQuota";
import { cn } from "@/lib/cn";
import { Browser, invokeIpc } from "@/lib/ipc";
import { getProviderMark, PROVIDER_OPTIONS } from "@/lib/providers";
import { refreshBrowser, type BrowserRowDTO, type BrowserStateDTO } from "@/store";

export type PlatformSyncKind = "doubao" | "gemini" | "jimeng" | "qwen";

export const PLATFORM_SYNC_SPECS: Record<
  PlatformSyncKind,
  {
    filter: (row: BrowserRowDTO) => boolean;
    start: (ids: number[]) => Promise<unknown>;
    stop: () => Promise<unknown>;
    singleToast: (name: string) => string;
    multiToast: (count: number) => string;
    errTitle: string;
  }
> = {
  qwen: {
    filter: isQwenAccount,
    start: (ids) => Browser.syncQwenStatus(ids),
    stop: () => Browser.stopSyncQwenStatus(),
    singleToast: (name) => `正在同步「${name}」的千问积分与刷新状态`,
    multiToast: (n) => `已开始同步 ${n} 个千问账号的积分、刷新时间与并发上限`,
    errTitle: "无法同步千问状态",
  },
  doubao: {
    filter: isDoubaoAccount,
    start: (ids) => Browser.syncAccountStatus(ids),
    stop: () => Browser.stopSyncAccountStatus(),
    singleToast: (name) => `正在同步「${name}」的豆包订阅与限额状态`,
    multiToast: (n) => `已开始同步 ${n} 个豆包账号的订阅方案与实时限额状态`,
    errTitle: "无法同步豆包状态",
  },
  gemini: {
    filter: isGeminiAccount,
    start: (ids) => Browser.syncGeminiStatus(ids),
    stop: () => Browser.stopSyncGeminiStatus(),
    singleToast: (name) => `正在同步「${name}」的 Gemini 剩余额度与账号状态`,
    multiToast: (n) => `已开始同步 ${n} 个 Gemini 账号的剩余额度、刷新时间与套餐`,
    errTitle: "无法同步 Gemini 状态",
  },
  jimeng: {
    filter: isJimengAccount,
    start: (ids) => Browser.syncJimengStatus(ids),
    stop: () => Browser.stopSyncJimengStatus(),
    singleToast: (name) => `正在同步「${name}」的即梦积分与用户名`,
    multiToast: (n) => `已开始同步 ${n} 个即梦账号的实时积分、会员状态与用户名`,
    errTitle: "无法同步即梦状态",
  },
};

export function BrowserToolbar({
  st,
  filterPlat,
  onFilterPlatChange,
  checkedVisibleCount,
  rows,
  allRows,
  checkedDoubaoRows,
  visibleDoubaoRows,
  onStopClearHistory,
  onStopSyncUsernames,
  onStopSyncStatus,
  onStopProbeImage,
  onSyncUsernames,
  onOpenProbeImageDialog,
  onOpenClearHistoryDialog,
  onOpenNewDialog,
}: {
  st: BrowserStateDTO;
  filterPlat: string;
  onFilterPlatChange: (plat: string) => void;
  checkedVisibleCount: number;
  rows: BrowserRowDTO[];
  allRows: BrowserRowDTO[];
  checkedDoubaoRows: BrowserRowDTO[];
  visibleDoubaoRows: BrowserRowDTO[];
  onStopClearHistory: () => void;
  onStopSyncUsernames: () => void;
  onStopSyncStatus: (kind: PlatformSyncKind) => void;
  onStopProbeImage: () => void;
  onSyncUsernames: (targets: BrowserRowDTO[]) => void;
  onOpenProbeImageDialog: (selection: BrowserRowDTO | BrowserRowDTO[] | null) => void;
  onOpenClearHistoryDialog: (selection: BrowserRowDTO | BrowserRowDTO[] | null) => void;
  onOpenNewDialog: () => void;
}) {
  const running = Boolean(st.running);
  const batchActive = Boolean(st.batchActive);
  const clearingActive = batchActive && st.batchKind === "clearing";
  const syncingActive = batchActive && st.batchKind === "syncing";
  const syncingStatusActive = batchActive && st.batchKind === "syncing_status";
  const probingImageActive = batchActive && st.batchKind === "probing_image";

  return (
    <div className="flex flex-wrap items-center gap-2">
      <Tabs
        data-testid="browser-platform-filter"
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
      ) : st.checkedCount > 0 ? (
        <>
          {st.checkedCount > checkedVisibleCount ? (
            <Button
              text={`清空已选 (${st.checkedCount})`}
              size="small"
              variant="ghost"
              onClick={() =>
                void invokeIpc(() => Browser.toggleAllBrowserChecks(false), {
                  after: refreshBrowser,
                })
              }
            />
          ) : null}
          {!batchActive ? (
            <>
              <Tooltip
                content={
                  running
                    ? "任务运行中，暂不可同步"
                    : "自动同步所选账号的用户名与实时额度"
                }
                side="bottom"
              >
                <Button
                  data-testid="browser-batch-sync-names-btn"
                  text={`同步 (${st.checkedCount})`}
                  size="small"
                  icon="refresh-cw"
                  variant="outline"
                  disabled={running}
                  onClick={() =>
                    onSyncUsernames(allRows.filter((r) => Boolean(r.checked)))
                  }
                />
              </Tooltip>
              {checkedDoubaoRows.length > 0 ? (
                <Tooltip
                  content={
                    running
                      ? "任务运行中，暂不可检测生图能力"
                      : `逐个实测所选 ${checkedDoubaoRows.length} 个豆包账号能否正常出图（识别静默降级纯文本）`
                  }
                  side="bottom"
                >
                  <Button
                    data-testid="browser-batch-probe-image-btn"
                    text={`检测生图能力 (${checkedDoubaoRows.length})`}
                    size="small"
                    icon="wand-sparkles"
                    variant="outline"
                    disabled={running}
                    onClick={() => onOpenProbeImageDialog(checkedDoubaoRows)}
                  />
                </Tooltip>
              ) : null}
              <Tooltip
                content={
                  running
                    ? "任务运行中，暂不可清理"
                    : "批量清理所选账号的网页端历史对话"
                }
                side="bottom"
              >
                <Button
                  data-testid="browser-batch-clear-history-btn"
                  text={`批量清理对话 (${st.checkedCount})`}
                  size="small"
                  icon="trash-2"
                  variant="outline"
                  disabled={running}
                  onClick={() => onOpenClearHistoryDialog(null)}
                />
              </Tooltip>
            </>
          ) : null}
          <Button
            data-testid="browser-batch-btn"
            text={batchActive ? "停止批量" : `批量打开 (${st.checkedCount})`}
            size="small"
            icon={batchActive ? "square" : "play"}
            variant={batchActive ? "danger" : "outline"}
            onClick={() =>
              void invokeIpc(
                () => Browser.runBrowserBatch(batchActive),
                { after: refreshBrowser },
              )
            }
          />
        </>
      ) : !batchActive && rows.length > 0 ? (
        <>
          <Tooltip
            content={
              running
                ? "任务运行中，暂不可同步"
                : `自动同步当前列表全部 ${rows.length} 个账号的用户名与实时额度`
            }
            side="bottom"
          >
            <Button
              data-testid="browser-quick-sync-names-btn"
              text="同步"
              size="small"
              icon="refresh-cw"
              variant="outline"
              disabled={running}
              onClick={() => onSyncUsernames(rows)}
            />
          </Tooltip>
          {visibleDoubaoRows.length > 0 ? (
            <Tooltip
              content={
                running
                  ? "任务运行中，暂不可检测生图能力"
                  : `手动实测当前列表 ${visibleDoubaoRows.length} 个豆包账号能否正常出图（不随日常同步执行）`
              }
              side="bottom"
            >
              <Button
                data-testid="browser-quick-probe-image-btn"
                text="检测生图能力"
                size="small"
                icon="wand-sparkles"
                variant="outline"
                disabled={running}
                onClick={() => onOpenProbeImageDialog(visibleDoubaoRows)}
              />
            </Tooltip>
          ) : null}
          <Tooltip
            content={
              running
                ? "任务运行中，暂不可清理"
                : `一键极速清理当前列表全部 ${rows.length} 个账号的网页端聊天历史`
            }
            side="bottom"
          >
            <Button
              data-testid="browser-quick-clear-history-btn"
              text="一键清历史"
              size="small"
              icon="trash-2"
              variant="outline"
              disabled={running}
              onClick={() => onOpenClearHistoryDialog(rows)}
            />
          </Tooltip>
        </>
      ) : null}
      <Tooltip
        content={running ? "任务运行中，暂不可新建账号" : "创建独立账号（登录态彼此隔离）"}
        side="bottom"
      >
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
