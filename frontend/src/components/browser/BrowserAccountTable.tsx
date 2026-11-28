import { Fragment } from "react";
import { AccountColumnHeader } from "@/components/browser/AccountColumnHeader";
import {
  isColumnFilterActive,
  type AccountColumnKey,
  type AccountFiltersState,
  type AccountSortState,
  type SortDirection,
} from "@/components/browser/accountTableFilterSort";
import type { PlatformSyncKind } from "@/components/browser/BrowserToolbar";
import { AccountViewButton, EmptyNotice, StatusBadge } from "@/components/primitives";
import {
  Button,
  Checkbox,
  Icon,
  IconButton,
  Progress,
  Switch,
  Tooltip,
  TooltipGroup,
} from "@/components/ui";
import {
  buildDoubaoStatusTooltip,
  buildGeminiStatusTooltip,
  buildJimengStatusTooltip,
  buildQwenStatusTooltip,
  doubaoProgressTone,
  doubaoStatusTone,
  formatDoubaoMetaLine,
  formatDoubaoPrimary,
  formatGeminiMetaLine,
  formatGeminiQuotaPrimary,
  formatJimengCreditsPrimary,
  formatJimengMetaLine,
  formatQwenCreditsPrimary,
  formatQwenMetaLine,
  geminiProgressTone,
  geminiQuotaTone,
  isDoubaoAccount,
  isGeminiAccount,
  isJimengAccount,
  isPaidMemberTier,
  isQwenAccount,
  jimengCreditTone,
  jimengProgressTone,
  qwenCreditTone,
  qwenProgressTone,
} from "@/lib/accountQuota";
import { cn } from "@/lib/cn";
import { PROVIDER_MARKS, PROVIDER_OPTIONS } from "@/lib/providers";
import type { BrowserRowDTO, BrowserStateDTO } from "@/store";

function formatPendingOp(op: string): string {
  if (op === "starting") return "打开中";
  if (op === "stopping") return "关闭中";
  if (op === "clearing") return "清理中";
  if (op === "syncing") return "同步中";
  if (op === "syncing_status") return "同步状态中";
  return op;
}

function getPlatformConcurrencyLabel(st: BrowserStateDTO, row: BrowserRowDTO): string | undefined {
  if (isDoubaoAccount(row)) {
    return st.doubaoConcurrencyAuto ? `调度上限 ${st.doubaoConcurrencyMax}` : "串行 1";
  }
  if (isQwenAccount(row)) {
    return st.qianwenConcurrencyAuto ? `调度上限 ${st.qianwenConcurrencyMax}` : "串行 1";
  }
  if (isGeminiAccount(row)) {
    return st.geminiConcurrencyAuto ? `调度上限 ${st.geminiConcurrencyMax}` : "串行 1";
  }
  if (isJimengAccount(row)) {
    return st.jimengConcurrencyAuto ? `调度上限 ${st.jimengConcurrencyMax}` : "串行 1";
  }
  return undefined;
}

const FILTER_CHIP_COLUMNS: { key: AccountColumnKey; label: string }[] = [
  { key: "enabled", label: "启用状态" },
  { key: "account", label: "账号" },
  { key: "platform", label: "平台" },
  { key: "health", label: "状态" },
  { key: "usage", label: "今日用量" },
  { key: "proxy", label: "独立代理" },
];

const HEADER_COLUMNS: { key: AccountColumnKey; label: string; className: string }[] = [
  { key: "enabled", label: "启用", className: "w-[72px] px-2.5 py-2 align-middle whitespace-nowrap" },
  { key: "account", label: "账号", className: "w-[21%] min-w-[156px] px-2.5 py-2 align-middle whitespace-nowrap" },
  { key: "platform", label: "平台", className: "w-[12%] min-w-[96px] px-2.5 py-2 align-middle whitespace-nowrap" },
  { key: "health", label: "状态", className: "w-[12%] min-w-[104px] px-2.5 py-2 align-middle whitespace-nowrap" },
  { key: "usage", label: "今日用量", className: "w-[24%] min-w-[208px] px-2.5 py-2 align-middle whitespace-nowrap" },
  { key: "proxy", label: "独立代理", className: "w-[16%] min-w-[120px] max-w-[200px] px-2.5 py-2 align-middle whitespace-nowrap" },
];

const BASE_PLATFORMS = PROVIDER_OPTIONS.map((o) => o.value);

function AccountTableRows({
  row,
  platformConcurrencyLabel,
  pageRunning,
  clearingBusy,
  syncingStatusBusy,
  probingImageBusy,
  onRequestRename,
  onRequestProxy,
  onRequestFingerprint,
  onToggleCheck,
  onRowAction,
  onSyncStatusRow,
  onProbeDoubaoRow,
  onRequestClearHistory,
  onRequestDelete,
}: {
  row: BrowserRowDTO;
  platformConcurrencyLabel?: string;
  pageRunning: boolean;
  clearingBusy: boolean;
  syncingStatusBusy: boolean;
  probingImageBusy: boolean;
  onRequestRename: (row: BrowserRowDTO) => void;
  onRequestProxy: (row: BrowserRowDTO) => void;
  onRequestFingerprint: (row: BrowserRowDTO) => void;
  onToggleCheck: (id: number, checked: boolean) => void;
  onRowAction: (id: number, action: string) => void;
  onSyncStatusRow: (kind: PlatformSyncKind, row: BrowserRowDTO) => void;
  onProbeDoubaoRow: (row: BrowserRowDTO) => void;
  onRequestClearHistory: (row: BrowserRowDTO) => void;
  onRequestDelete: (row: BrowserRowDTO) => void;
}) {
  const showErrorRow = Boolean(row.lastError);
  const hasSubRows = showErrorRow;
  const platMark = PROVIDER_MARKS[row.platform];
  const isQwen = isQwenAccount(row);
  const isDoubao = isDoubaoAccount(row);
  const isGemini = isGeminiAccount(row);
  const isJimeng = isJimengAccount(row);
  const isQuotaTracked = isQwen || isGemini || isJimeng;
  const creditTone = isQwen
    ? qwenCreditTone(row)
    : isJimeng
      ? jimengCreditTone(row)
      : isGemini
        ? geminiQuotaTone(row)
        : isDoubao
          ? doubaoStatusTone(row)
          : "muted";
  const usageText = row.usageLabel
    ? `${row.todayCount} 次 · ${row.usageLabel}`
    : `${row.todayCount} 次`;
  const creditEstImages =
    (isQwen || isJimeng) && row.creditsSynced && (row.creditsRemain ?? -1) >= 0
      ? Math.floor((row.creditsRemain ?? 0) / Math.max(1, row.creditCost || 1))
      : null;

  return (
    <Fragment>
      <tr
        data-testid={`browser-row-${row.id}`}
        className={cn(
          "transition-colors duration-150",
          row.disabled ? "bg-sunken/40 text-muted" : "hover:bg-sunken/70",
          !hasSubRows && "border-b border-divider",
        )}
      >
        {/* 选择 */}
        <td className="w-[42px] py-2.5 pl-4 pr-2 align-middle">
          <Checkbox
            size="small"
            checked={Boolean(row.checked)}
            aria-label={`选择 ${row.name || row.platform}`}
            onCheckedChange={(checked) => onToggleCheck(row.id, checked)}
          />
        </td>

        {/* 启用/禁用 */}
        <td className="w-[72px] px-2.5 py-2.5 align-middle">
          <div className="flex items-center">
            <Switch
              data-testid={`browser-toggle-${row.id}`}
              size="small"
              checked={!row.disabled}
              aria-label={`启用或禁用 ${row.name || row.platform}`}
              onCheckedChange={() => onRowAction(row.id, "toggleDisabled")}
            />
          </div>
        </td>

        {/* 账号（点击弹窗重命名） */}
        <td className="w-[21%] min-w-[156px] px-2.5 py-2.5 align-middle">
          <div className="flex min-w-0 items-center gap-2">
            <Tooltip content="点击重命名" side="top">
              <button
                type="button"
                onClick={() => onRequestRename(row)}
                className="group/name inline-flex min-w-0 max-w-full cursor-pointer items-center gap-1 rounded-[6px] px-1.5 py-0.5 text-left transition-colors hover:bg-sunken-hover"
              >
                <span
                  className={cn(
                    "truncate text-xs font-semibold transition-colors group-hover/name:text-accent",
                    row.disabled ? "text-muted line-through" : "text-ink",
                  )}
                >
                  {row.name || `账号 #${row.id}`}
                </span>
                {row.email ? (
                  <span className="truncate text-[11px] text-muted">{`(${row.email})`}</span>
                ) : null}
                <Icon
                  name="pencil"
                  size={11}
                  className="touch-visible shrink-0 text-subtle opacity-0 transition-opacity group-focus-within/name:opacity-100 group-hover/name:opacity-100"
                />
              </button>
            </Tooltip>
          </div>
        </td>

        {/* 平台 */}
        <td className="w-[12%] min-w-[96px] px-2.5 py-2.5 align-middle whitespace-nowrap">
          <div className="flex flex-col gap-0.5">
            <div className="inline-flex items-center gap-1.5">
              {platMark ? (
                <img
                  src={platMark}
                  alt=""
                  aria-hidden="true"
                  className="size-3.5 shrink-0 object-contain"
                  draggable={false}
                />
              ) : null}
              <span className="text-xs font-medium text-ink">{row.platform || "未知"}</span>
            </div>
            {platformConcurrencyLabel ? (
              <span
                data-testid={`browser-platform-concurrency-${row.id}`}
                className="tnum text-[10.5px] leading-snug text-subtle"
              >
                {platformConcurrencyLabel}
              </span>
            ) : null}
          </div>
        </td>

        {/* 状态 */}
        <td className="w-[12%] min-w-[104px] px-2.5 py-2.5 align-middle whitespace-nowrap">
          <div className="inline-flex items-center gap-1.5">
            <StatusBadge
              text={row.health || "未知"}
              tone={row.healthTone}
              dot
              pulseDot={Boolean(row.active || row.pending)}
            />
            {row.pendingOp ? (
              <span className="text-[11px] text-muted">{formatPendingOp(row.pendingOp)}</span>
            ) : null}
          </div>
        </td>

        {/* 今日用量 / 千问、即梦与 Gemini 实时额度与刷新 */}
        <td className="w-[24%] min-w-[208px] px-2.5 py-2.5 align-middle">
          {isQuotaTracked ? (
            <Tooltip
              content={
                isQwen
                  ? buildQwenStatusTooltip(row, { todayCount: row.todayCount })
                  : isJimeng
                    ? buildJimengStatusTooltip(row, { todayCount: row.todayCount })
                    : buildGeminiStatusTooltip(row, { todayCount: row.todayCount })
              }
              side="top"
            >
              <div className="flex flex-col gap-1">
                <div className="flex flex-wrap items-center gap-1.5 whitespace-nowrap">
                  <span
                    data-testid={
                      isQwen
                        ? `browser-qwen-credits-${row.id}`
                        : isJimeng
                          ? `browser-jimeng-credits-${row.id}`
                          : `browser-gemini-quota-${row.id}`
                    }
                    className={cn(
                      "tnum text-xs",
                      creditTone === "danger"
                        ? "font-semibold text-status-danger"
                        : creditTone === "warn"
                          ? "font-semibold text-status-warn"
                          : creditTone === "ok"
                            ? "font-medium text-ink"
                            : "text-muted",
                    )}
                  >
                    {isQwen
                      ? formatQwenCreditsPrimary(row)
                      : isJimeng
                        ? formatJimengCreditsPrimary(row)
                        : formatGeminiQuotaPrimary(row)}
                  </span>
                  {creditEstImages !== null ? (
                    <span className="tnum text-[11px] text-muted">{`约 ${creditEstImages} 张`}</span>
                  ) : null}
                  {row.creditsSynced && row.memberLabel ? (
                    <span
                      className={cn(
                        "rounded-full border px-1.5 py-px text-[10px] font-medium leading-tight",
                        isPaidMemberTier(row.memberTier)
                          ? "border-accent-border bg-accent-soft text-accent"
                          : "border-hairline bg-sunken text-muted",
                      )}
                    >
                      {row.memberLabel}
                    </span>
                  ) : null}
                </div>
                {row.creditsSynced && (row.usagePct > 0 || row.creditsTotal > 0) ? (
                  <div className="w-[88px]">
                    <Progress
                      value={
                        row.creditsRemain === 0
                          ? 1
                          : Math.min(1, Math.max(0, row.usagePct) / 100)
                      }
                      tone={
                        isQwen
                          ? qwenProgressTone(row)
                          : isJimeng
                            ? jimengProgressTone(row)
                            : geminiProgressTone(row)
                      }
                      aria-label={isQwen || isJimeng ? `积分已用 ${row.usagePct}%` : `额度已用 ${row.usagePct}%`}
                    />
                  </div>
                ) : null}
                <span
                  data-testid={
                    isQwen
                      ? `browser-qwen-meta-${row.id}`
                      : isJimeng
                        ? `browser-jimeng-meta-${row.id}`
                        : `browser-gemini-meta-${row.id}`
                  }
                  className="tnum text-[10.5px] leading-snug text-subtle"
                >
                  {isQwen
                    ? formatQwenMetaLine(row, row.todayCount)
                    : isJimeng
                      ? formatJimengMetaLine(row, row.todayCount)
                      : formatGeminiMetaLine(row, row.todayCount)}
                  {row.creditsSyncedLabel ? ` · ${row.creditsSyncedLabel}` : ""}
                </span>
              </div>
            </Tooltip>
          ) : isDoubao ? (
            <Tooltip content={buildDoubaoStatusTooltip(row, { todayCount: row.todayCount })} side="top">
              {row.creditsSynced ? (
                <div className="flex flex-col gap-1">
                  <div className="flex flex-wrap items-center gap-1.5 whitespace-nowrap">
                    <span
                      data-testid={`browser-doubao-status-${row.id}`}
                      className={cn(
                        "tnum text-xs",
                        creditTone === "danger"
                          ? "font-semibold text-status-danger"
                          : creditTone === "warn"
                            ? "font-semibold text-status-warn"
                            : creditTone === "ok"
                              ? "font-medium text-ink"
                              : "text-muted",
                      )}
                    >
                      {formatDoubaoPrimary(row)}
                    </span>
                    {row.memberLabel ? (
                      <span
                        className={cn(
                          "rounded-full border px-1.5 py-px text-[10px] font-medium leading-tight",
                          isPaidMemberTier(row.memberTier)
                            ? "border-accent-border bg-accent-soft text-accent"
                            : "border-hairline bg-sunken text-muted",
                        )}
                      >
                        {row.memberLabel}
                      </span>
                    ) : null}
                  </div>
                  {row.platformLimited || row.usagePct > 0 || row.creditsTotal > 0 ? (
                    <div className="w-[88px]">
                      <Progress
                        value={
                          row.platformLimited || row.creditsRemain === 0
                            ? 1
                            : Math.min(1, Math.max(0, row.usagePct) / 100)
                        }
                        tone={doubaoProgressTone(row)}
                        aria-label={`豆包额度已用 ${row.usagePct}%`}
                      />
                    </div>
                  ) : null}
                  <span
                    data-testid={`browser-doubao-meta-${row.id}`}
                    className="tnum text-[10.5px] leading-snug text-subtle"
                  >
                    {formatDoubaoMetaLine(row, row.todayCount)}
                    {(row.resetCardCount ?? 0) === 0 ? " · 重置卡 0 张" : ""}
                    {row.creditsSyncedLabel ? ` · ${row.creditsSyncedLabel}` : ""}
                  </span>
                </div>
              ) : (
                <div className="flex flex-col gap-1 whitespace-nowrap">
                  <span className="tnum text-xs text-ink">{usageText}</span>
                  {row.usagePct > 0 ? (
                    <div className="w-[72px]">
                      <Progress
                        value={Math.min(1, row.usagePct / 100)}
                        tone={row.usagePct >= 95 ? "danger" : row.usagePct >= 80 ? "warn" : "accent"}
                        aria-label={`今日用量 ${row.usagePct}%`}
                      />
                    </div>
                  ) : null}
                  <span
                    data-testid={`browser-doubao-meta-${row.id}`}
                    className="tnum text-[10.5px] leading-snug text-subtle"
                  >
                    免费动态限额 · 待同步
                  </span>
                </div>
              )}
            </Tooltip>
          ) : (
            <div className="flex flex-col gap-1 whitespace-nowrap">
              <span className="tnum text-xs text-ink">{usageText}</span>
              {row.usagePct > 0 ? (
                <div className="w-[72px]">
                  <Progress
                    value={Math.min(1, row.usagePct / 100)}
                    tone={row.usagePct >= 95 ? "danger" : row.usagePct >= 80 ? "warn" : "accent"}
                    aria-label={`今日用量 ${row.usagePct}%`}
                  />
                </div>
              ) : null}
            </div>
          )}
        </td>

        {/* 独立代理 */}
        <td className="w-[16%] min-w-[120px] max-w-[200px] px-2.5 py-2.5 align-middle">
          <Tooltip
            content={
              row.proxy
                ? `点击编辑独立代理：${row.proxy}`
                : "点击配置独立代理（当前跟随全局）"
            }
            side="top"
          >
            <button
              type="button"
              data-testid={`browser-proxy-btn-${row.id}`}
              aria-label={
                row.proxy
                  ? `独立代理 ${row.proxy}，点击修改`
                  : `配置 ${row.name || row.platform} 独立代理`
              }
              onClick={() => onRequestProxy(row)}
              className="group/proxy inline-flex max-w-full cursor-pointer items-center gap-1 rounded-[6px] px-1.5 py-0.5 text-left transition-colors hover:bg-sunken-hover"
            >
              <span
                className={cn(
                  "truncate text-[11px]",
                  row.proxy ? "font-mono-console text-ink" : "text-subtle",
                )}
              >
                {row.proxy || "跟随全局"}
              </span>
              <Icon
                name="pencil"
                size={11}
                className="shrink-0 text-subtle opacity-50 transition-opacity group-hover/proxy:opacity-100"
              />
            </button>
          </Tooltip>
        </td>

        {/* 操作 */}
        <td className="w-[1%] py-2.5 pl-2.5 pr-4 text-right align-middle whitespace-nowrap">
          <TooltipGroup className="inline-flex items-center justify-end gap-1">
            <Tooltip content="指纹设置" side="top">
              <IconButton
                icon="sliders-horizontal"
                size="xs"
                variant="ghost"
                aria-label={`编辑 ${row.name || row.platform} 指纹设置`}
                onClick={() => onRequestFingerprint(row)}
              />
            </Tooltip>
            {isQwen ? (
              <Tooltip
                content={
                  pageRunning
                    ? "任务运行中，完成后会自动刷新千问积分"
                    : "同步该千问账号的用户名、实时积分、刷新时间与会员并发上限"
                }
                side="top"
              >
                <IconButton
                  data-testid={`browser-sync-qwen-row-${row.id}`}
                  icon="refresh-cw"
                  size="xs"
                  variant="ghost"
                  aria-label={`同步 ${row.name || `账号 #${row.id}`} 千问状态`}
                  disabled={Boolean(row.pending || pageRunning || clearingBusy || syncingStatusBusy || probingImageBusy)}
                  className={cn(row.pending && row.pendingOp === "syncing_status" && "animate-spin text-accent")}
                  onClick={() => onSyncStatusRow("qwen", row)}
                />
              </Tooltip>
            ) : isDoubao ? (
              <>
                <Tooltip
                  content={
                    pageRunning
                      ? "任务运行中，完成后会自动刷新豆包状态"
                      : "同步该豆包账号的用户名、订阅方案与实时限额状态"
                  }
                  side="top"
                >
                  <IconButton
                    data-testid={`browser-sync-doubao-row-${row.id}`}
                    icon="refresh-cw"
                    size="xs"
                    variant="ghost"
                    aria-label={`同步 ${row.name || `账号 #${row.id}`} 豆包状态`}
                    disabled={Boolean(row.pending || pageRunning || clearingBusy || syncingStatusBusy || probingImageBusy)}
                    className={cn(row.pending && row.pendingOp === "syncing_status" && "animate-spin text-accent")}
                    onClick={() => onSyncStatusRow("doubao", row)}
                  />
                </Tooltip>
                <Tooltip
                  content={
                    pageRunning
                      ? "任务运行中，暂不可检测生图能力"
                      : row.pending && row.pendingOp === "probing_image"
                        ? "正在检测生图能力..."
                        : "检测生图能力（发 1 条测试文生图并自动清理对话）"
                  }
                  side="top"
                >
                  <IconButton
                    data-testid={`browser-probe-doubao-row-${row.id}`}
                    icon="wand-sparkles"
                    size="xs"
                    variant="ghost"
                    aria-label={`检测 ${row.name || `账号 #${row.id}`} 生图能力`}
                    disabled={Boolean(row.pending || pageRunning || clearingBusy || syncingStatusBusy || probingImageBusy)}
                    busy={Boolean(row.pending && row.pendingOp === "probing_image")}
                    onClick={() => onProbeDoubaoRow(row)}
                  />
                </Tooltip>
              </>
            ) : isGemini ? (
              <Tooltip
                content={
                  pageRunning
                    ? "任务运行中，完成后会自动刷新 Gemini 额度"
                    : "同步该 Gemini 账号的实时剩余额度、刷新时间、套餐与用户名"
                }
                side="top"
              >
                <IconButton
                  data-testid={`browser-sync-gemini-row-${row.id}`}
                  icon="refresh-cw"
                  size="xs"
                  variant="ghost"
                  aria-label={`同步 ${row.name || `账号 #${row.id}`} Gemini 状态`}
                  disabled={Boolean(row.pending || pageRunning || clearingBusy || syncingStatusBusy || probingImageBusy)}
                  className={cn(row.pending && row.pendingOp === "syncing_status" && "animate-spin text-accent")}
                  onClick={() => onSyncStatusRow("gemini", row)}
                />
              </Tooltip>
            ) : isJimeng ? (
              <Tooltip
                content={
                  pageRunning
                    ? "任务运行中，完成后会自动刷新即梦积分"
                    : "同步该即梦账号的用户名、实时积分与会员状态"
                }
                side="top"
              >
                <IconButton
                  data-testid={`browser-sync-jimeng-row-${row.id}`}
                  icon="refresh-cw"
                  size="xs"
                  variant="ghost"
                  aria-label={`同步 ${row.name || `账号 #${row.id}`} 即梦状态`}
                  disabled={Boolean(row.pending || pageRunning || clearingBusy || syncingStatusBusy || probingImageBusy)}
                  className={cn(row.pending && row.pendingOp === "syncing_status" && "animate-spin text-accent")}
                  onClick={() => onSyncStatusRow("jimeng", row)}
                />
              </Tooltip>
            ) : null}
            <AccountViewButton accountId={row.id} name={row.name} iconOnly size="xs" />
            {row.pending && row.pendingOp === "starting" ? (
              <Tooltip content="打开中..." side="top">
                <IconButton
                  icon="play"
                  size="xs"
                  variant={row.isLoggedIn ? "outline" : "primary"}
                  aria-label="打开中"
                  disabled
                  busy
                />
              </Tooltip>
            ) : row.isRunning ? (
              <Tooltip
                content={row.pending && row.pendingOp === "stopping" ? "关闭中..." : "关闭窗口"}
                side="top"
              >
                <IconButton
                  icon="square"
                  size="xs"
                  variant="outline"
                  aria-label={row.pending && row.pendingOp === "stopping" ? "关闭中" : "关闭"}
                  disabled={Boolean(row.pending)}
                  busy={Boolean(row.pending && row.pendingOp === "stopping")}
                  onClick={() => onRowAction(row.id, "stop")}
                />
              </Tooltip>
            ) : (
              <Tooltip content={row.isLoggedIn ? "打开窗口" : "打开登录"} side="top">
                <IconButton
                  icon="play"
                  size="xs"
                  variant={row.isLoggedIn ? "outline" : "primary"}
                  aria-label={row.isLoggedIn ? "打开" : "打开登录"}
                  disabled={Boolean(row.pending)}
                  onClick={() => onRowAction(row.id, "launch")}
                />
              </Tooltip>
            )}

            {row.lastError ? (
              <Tooltip content="清除冷却" side="top">
                <IconButton
                  icon="rotate-ccw"
                  size="xs"
                  variant="outline"
                  aria-label="清除冷却"
                  onClick={() => onRowAction(row.id, "restore")}
                />
              </Tooltip>
            ) : null}

            {row.pending && row.pendingOp === "clearing" ? (
              <Tooltip content="正在清理对话..." side="top">
                <IconButton
                  data-testid={`browser-clear-history-btn-${row.id}`}
                  icon="eraser"
                  size="xs"
                  variant="outline"
                  aria-label="清理中"
                  disabled
                  busy
                />
              </Tooltip>
            ) : (
              <Tooltip
                content={
                  pageRunning
                    ? "任务运行中，暂不可清理"
                    : clearingBusy
                      ? "正在清理其他账号对话，请稍候"
                      : `清理 ${row.platform} 账号「${row.name || `账号 #${row.id}`}」的网页端聊天记录`
                }
                side="top"
              >
                <IconButton
                  data-testid={`browser-clear-history-btn-${row.id}`}
                  icon="eraser"
                  size="xs"
                  variant="ghost"
                  aria-label="清理对话"
                  disabled={Boolean(row.pending || pageRunning || clearingBusy || probingImageBusy)}
                  onClick={() => onRequestClearHistory(row)}
                />
              </Tooltip>
            )}

            <Tooltip content={`删除账号「${row.name || `账号 #${row.id}`}」`} side="top">
              <IconButton
                data-testid={`browser-delete-btn-${row.id}`}
                icon="trash-2"
                size="xs"
                variant="ghost"
                aria-label="删除"
                className="hover:text-status-danger"
                disabled={Boolean(
                  row.pending &&
                    (row.pendingOp === "clearing" ||
                      row.pendingOp === "syncing" ||
                      row.pendingOp === "syncing_status" ||
                      row.pendingOp === "probing_image"),
                )}
                onClick={() => onRequestDelete(row)}
              />
            </Tooltip>
          </TooltipGroup>
        </td>
      </tr>

      {showErrorRow ? (
        <tr className="border-b border-divider">
          <td colSpan={2} />
          <td colSpan={6} className="px-2.5 pb-2 pt-0">
            <div className="inline-flex items-center gap-1.5 rounded-[8px] border border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] px-2 py-1 text-[11px] text-status-warn select-text">
              <Icon name="alert-triangle" size={11} className="shrink-0" />
              <span>{row.lastError}</span>
            </div>
          </td>
        </tr>
      ) : null}
    </Fragment>
  );
}

export function BrowserAccountTable({
  st,
  allRows,
  rows,
  filters,
  hasFilters,
  filterPlat,
  sortState,
  openFilterCol,
  headerCheckState,
  onOpenColChange,
  onCycleSort,
  onSetSort,
  onUpdateFilters,
  onResetColumn,
  onResetAllFilters,
  onToggleAllVisible,
  onOpenNewDialog,
  onRequestRename,
  onRequestProxy,
  onRequestFingerprint,
  onToggleCheck,
  onRowAction,
  onSyncStatusRow,
  onProbeDoubaoRow,
  onRequestClearHistory,
  onRequestDelete,
}: {
  st: BrowserStateDTO;
  allRows: BrowserRowDTO[];
  rows: BrowserRowDTO[];
  filters: AccountFiltersState;
  hasFilters: boolean;
  filterPlat: string;
  sortState: AccountSortState;
  openFilterCol: AccountColumnKey | null;
  headerCheckState: boolean | "indeterminate";
  onOpenColChange: (col: AccountColumnKey | null) => void;
  onCycleSort: (col: AccountColumnKey) => void;
  onSetSort: (col: AccountColumnKey, dir: SortDirection | null) => void;
  onUpdateFilters: React.Dispatch<React.SetStateAction<AccountFiltersState>>;
  onResetColumn: (col: AccountColumnKey) => void;
  onResetAllFilters: () => void;
  onToggleAllVisible: () => void;
  onOpenNewDialog: () => void;
  onRequestRename: (row: BrowserRowDTO) => void;
  onRequestProxy: (row: BrowserRowDTO) => void;
  onRequestFingerprint: (row: BrowserRowDTO) => void;
  onToggleCheck: (id: number, checked: boolean) => void;
  onRowAction: (id: number, action: string) => void;
  onSyncStatusRow: (kind: PlatformSyncKind, row: BrowserRowDTO) => void;
  onProbeDoubaoRow: (row: BrowserRowDTO) => void;
  onRequestClearHistory: (row: BrowserRowDTO) => void;
  onRequestDelete: (row: BrowserRowDTO) => void;
}) {
  const running = Boolean(st.running);
  const clearingActive = Boolean(st.batchActive && st.batchKind === "clearing");
  const syncingStatusActive = Boolean(st.batchActive && st.batchKind === "syncing_status");
  const probingImageActive = Boolean(st.batchActive && st.batchKind === "probing_image");

  if (allRows.length === 0) {
    return (
      <div className="flex flex-1 items-center justify-center p-6">
        <EmptyNotice
          icon="users"
          title="账号池暂无账号"
          subtitle="点击「新建账号」添加豆包、千问、千问国际、Gemini 或即梦账号"
          action={
            <Button
              data-testid="browser-empty-new-btn"
              text="新建账号"
              size="small"
              icon="plus"
              variant="primary"
              disabled={running}
              onClick={onOpenNewDialog}
            />
          }
        />
      </div>
    );
  }

  return (
    <>
      {hasFilters ? (
        <div
          data-testid="browser-active-filters-bar"
          className="animate-tulai-banner-in flex flex-wrap items-center justify-between gap-2 border-b border-divider bg-card-header/70 px-4 py-1.5 text-[11px]"
        >
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="tnum font-medium text-muted">
              {`已显示 ${rows.length} / ${allRows.length} 个账号`}
            </span>
            {FILTER_CHIP_COLUMNS
              .filter((item) => isColumnFilterActive(filters, item.key))
              .map((item) => (
                <button
                  key={item.key}
                  type="button"
                  data-testid={`browser-active-filter-chip-${item.key}`}
                  onClick={() => onResetColumn(item.key)}
                  className="inline-flex cursor-pointer items-center gap-1 rounded-[6px] border border-hairline bg-sunken px-1.5 py-0.5 font-medium text-ink transition-colors hover:bg-sunken-hover"
                >
                  <span>{`筛选：${item.label}`}</span>
                  <Icon name="x" size={10} className="text-muted" />
                </button>
              ))}
          </div>
          <Button
            data-testid="browser-reset-filters-btn"
            text="重置"
            size="xs"
            icon="rotate-ccw"
            variant="ghost"
            onClick={onResetAllFilters}
          />
        </div>
      ) : null}

      <div
        data-testid="browser-account-list"
        className="min-h-0 flex-1 overflow-auto"
      >
        <table
          data-testid="browser-account-table"
          className="w-full border-collapse text-left"
        >
          <thead className="sticky top-0 z-10 border-b border-divider bg-card-header">
            <tr className="h-9 text-[11px] font-semibold text-muted select-none">
              <th scope="col" className="w-[42px] py-2 pl-4 pr-2 align-middle">
                <Checkbox
                  data-testid="browser-select-all"
                  size="small"
                  checked={headerCheckState}
                  disabled={rows.length === 0}
                  aria-label={headerCheckState === true ? "取消全选账号" : "全选账号"}
                  onCheckedChange={onToggleAllVisible}
                />
              </th>
              {HEADER_COLUMNS.map((col) => (
                <AccountColumnHeader
                  key={col.key}
                  colKey={col.key}
                  label={col.label}
                  className={col.className}
                  sortState={sortState}
                  filters={filters}
                  allRows={allRows}
                  basePlatforms={BASE_PLATFORMS}
                  providerMarks={PROVIDER_MARKS}
                  openCol={openFilterCol}
                  onOpenColChange={onOpenColChange}
                  onCycleSort={onCycleSort}
                  onSetSort={onSetSort}
                  onUpdateFilters={onUpdateFilters}
                  onResetColumn={onResetColumn}
                />
              ))}
              <th
                scope="col"
                className="w-[1%] py-2 pl-2.5 pr-4 text-right align-middle whitespace-nowrap"
              >
                操作
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 ? (
              <tr>
                <td colSpan={8} className="px-4 py-12">
                  <EmptyNotice
                    icon="search"
                    title={
                      filterPlat !== "全部" && !isColumnFilterActive(filters, "account")
                        ? `暂无${filterPlat}账号`
                        : "没有符合筛选条件的账号"
                    }
                    subtitle="可调整列筛选条件，或一键重置恢复全部账号视图"
                    action={
                      <div className="flex items-center gap-2">
                        {hasFilters ? (
                          <Button
                            data-testid="browser-empty-reset-filters-btn"
                            text="重置筛选"
                            size="small"
                            icon="rotate-ccw"
                            variant="outline"
                            onClick={onResetAllFilters}
                          />
                        ) : null}
                        <Button
                          data-testid="browser-empty-new-btn"
                          text="新建账号"
                          size="small"
                          icon="plus"
                          variant="primary"
                          disabled={running}
                          onClick={onOpenNewDialog}
                        />
                      </div>
                    }
                  />
                </td>
              </tr>
            ) : (
              rows.map((row) => (
                <AccountTableRows
                  key={row.id}
                  row={row}
                  platformConcurrencyLabel={getPlatformConcurrencyLabel(st, row)}
                  pageRunning={running}
                  clearingBusy={clearingActive}
                  syncingStatusBusy={syncingStatusActive}
                  probingImageBusy={probingImageActive}
                  onRequestRename={onRequestRename}
                  onRequestProxy={onRequestProxy}
                  onRequestFingerprint={onRequestFingerprint}
                  onToggleCheck={onToggleCheck}
                  onRowAction={onRowAction}
                  onSyncStatusRow={onSyncStatusRow}
                  onProbeDoubaoRow={onProbeDoubaoRow}
                  onRequestClearHistory={onRequestClearHistory}
                  onRequestDelete={onRequestDelete}
                />
              ))
            )}
          </tbody>
        </table>
      </div>
    </>
  );
}
