import { Fragment } from "react";
import { AccountColumnHeader } from "@/components/browser/AccountColumnHeader";
import {
  isColumnFilterActive,
  type AccountColumnKey,
  type AccountFiltersState,
  type AccountSortState,
  type SortDirection,
} from "@/components/browser/accountTableFilterSort";
import type { PlatformSyncKind } from "@/lib/accountSync";
import { AccountViewButton, EmptyNotice, StatusBadge } from "@/components/primitives";
import {
  Button,
  Checkbox,
  DropdownMenu,
  Icon,
  IconButton,
  Switch,
  Tooltip,
  TooltipGroup,
} from "@/components/ui";
import { AccountUsage } from "@/components/AccountUsage";
import { quotaFormatFor } from "@/lib/accountQuota";
import { cn } from "@/lib/cn";
import { getProviderMark, PROVIDER_OPTIONS, findProvider, getProviderSetting } from "@/lib/providers";
import type { BrowserRowDTO, BrowserStateDTO } from "@/store";

function formatPendingOp(op: string): string {
  if (op === "starting") return "打开中";
  if (op === "stopping") return "关闭中";
  if (op === "clearing") return "清理中";
  if (op === "syncing") return "同步中";
  if (op === "syncing_status") return "同步状态中";
  if (op === "probing_image") return "检测中";
  return op;
}

function getPlatformConcurrencyLabel(st: BrowserStateDTO, row: BrowserRowDTO): string | undefined {
  const meta = findProvider(row.platform);
  if (!meta) return undefined;
  const ps = getProviderSetting(st.providers, meta.id);
  return ps.concurrencyAuto ? `调度上限 ${ps.concurrencyMax}` : "串行 1";
}

const FILTER_CHIP_COLUMNS: { key: AccountColumnKey; label: string }[] = [
  { key: "enabled", label: "启用状态" },
  { key: "account", label: "账号" },
  { key: "platform", label: "平台" },
  { key: "health", label: "状态" },
  { key: "usage", label: "今日用量" },
  { key: "proxy", label: "独立代理" },
];

// The account column uses the remaining width. Keep row actions visible
// even at the minimum window size with the navigation rail expanded.
const HEADER_COLUMNS: { key: AccountColumnKey; label: string; className: string }[] = [
  { key: "enabled", label: "启用", className: "w-[64px]" },
  { key: "account", label: "账号", className: "" },
  { key: "platform", label: "平台", className: "w-[76px] @[768px]:w-[11%]" },
  { key: "health", label: "状态", className: "w-[72px] @[768px]:w-[10%]" },
  { key: "usage", label: "今日用量", className: "w-[22%] @[768px]:w-[24%]" },
  { key: "proxy", label: "独立代理", className: "w-[94px] @[768px]:w-[13%]" },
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
  const syncBlocked = Boolean(
    row.pending || pageRunning || clearingBusy || syncingStatusBusy || probingImageBusy,
  );
  const accountName = row.name || `账号 #${row.id}`;
  const platMark = getProviderMark(row.platform);
  const syncKind = quotaFormatFor(row)?.kind;
  const isDoubao = syncKind === "doubao";

  return (
    <Fragment>
      <tr
        data-testid={`browser-row-${row.id}`}
        aria-selected={Boolean(row.checked)}
        onClick={(event) => {
          const target = event.target;
          if (!(target instanceof Element) || !event.currentTarget.contains(target)) return;
          if (target.closest("button, input, a, label")) return;
          onToggleCheck(row.id, !row.checked);
        }}
        className={cn(
          "cursor-pointer transition-colors",
          row.checked ? "bg-accent-soft" : row.disabled ? "bg-sunken/40 text-muted" : "hover:bg-sunken/70",
          !showErrorRow && "border-b border-divider",
        )}
      >
        {/* 选择 */}
        <td className="py-2.5 pl-3">
          <Checkbox
            size="small"
            checked={Boolean(row.checked)}
            aria-label={`选择 ${row.name || row.platform}`}
            onCheckedChange={(checked) => onToggleCheck(row.id, checked)}
          />
        </td>

        {/* 启用/禁用 */}
        <td className="px-1 py-2.5">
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
        <td className="px-1 py-2.5">
          <div className="flex min-w-0 items-center gap-2">
            <Tooltip content={`重命名 ${accountName}${row.email ? "（" + row.email + "）" : ""}`} side="top">
              <button
                type="button"
                onClick={() => onRequestRename(row)}
                className="group/name inline-flex min-w-0 max-w-full cursor-pointer items-center gap-1 rounded-[6px] px-0.5 py-0.5 text-left transition-colors hover:bg-sunken-hover"
              >
                <span className="flex min-w-0 flex-col gap-0.5">
                  <span
                    className={cn(
                      "truncate text-xs font-semibold group-hover/name:text-accent",
                      row.disabled ? "text-muted line-through" : "text-ink",
                    )}
                  >
                    {accountName}
                  </span>
                  {row.email && <span className="truncate text-[11px] text-muted">{row.email}</span>}
                </span>
                <Icon name="pencil" size={11} className="shrink-0 text-subtle group-hover/name:text-accent" />
              </button>
            </Tooltip>
          </div>
        </td>

        {/* 平台 */}
        <td className="px-1 py-2.5">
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
                className="tnum text-[11px] leading-snug text-muted"
              >
                {platformConcurrencyLabel}
              </span>
            ) : null}
          </div>
        </td>

        {/* 状态 */}
        <td className="px-1 py-2.5">
          <div className="flex flex-col items-start gap-1">
            <StatusBadge text={row.health || "未知"} tone={row.healthTone} dot />
            {row.pendingOp ? (
              <span className="text-[11px] text-muted">{formatPendingOp(row.pendingOp)}</span>
            ) : null}
          </div>
        </td>

        <td className="px-1 py-2.5">
          <AccountUsage item={row} />
        </td>

        {/* 独立代理 */}
        <td className="px-1 py-2.5">
          <Tooltip
            content={row.proxy ? `点击编辑独立代理：${row.proxy}` : "点击配置独立代理（当前跟随全局）"}
            side="top"
          >
            <button
              type="button"
              data-testid={`browser-proxy-btn-${row.id}`}
              aria-label={
                row.proxy ? `独立代理 ${row.proxy}，点击修改` : `配置 ${row.name || row.platform} 独立代理`
              }
              onClick={() => onRequestProxy(row)}
              className="group/proxy inline-flex max-w-full cursor-pointer items-center gap-1 rounded-[6px] px-0.5 py-0.5 text-left transition-colors hover:bg-sunken-hover"
            >
              <span
                className={cn(
                  "truncate text-[11px]",
                  row.proxy ? "font-mono-console text-ink" : "text-subtle",
                )}
              >
                {row.proxy || "跟随全局"}
              </span>
              <Icon name="pencil" size={11} className="shrink-0 text-subtle group-hover/proxy:text-accent" />
            </button>
          </Tooltip>
        </td>

        {/* 操作 */}
        <td className="py-2.5 pr-2 text-right whitespace-nowrap">
          <TooltipGroup className="inline-flex items-center justify-end gap-0.5">
            {syncKind && (
              <Tooltip content={pageRunning ? "任务运行中，暂不可同步" : "同步用户名与额度"} side="top">
                <IconButton
                  data-testid={`browser-sync-${syncKind}-row-${row.id}`}
                  icon="refresh-cw"
                  size="xs"
                  variant="ghost"
                  aria-label={`同步 ${accountName} ${row.platform}状态`}
                  disabled={syncBlocked}
                  busy={Boolean(row.pending && row.pendingOp === "syncing_status")}
                  onClick={() => onSyncStatusRow(syncKind, row)}
                />
              </Tooltip>
            )}
            <AccountViewButton accountId={row.id} name={row.name} iconOnly size="xs" />
            {row.pending && row.pendingOp === "starting" ? (
              <Tooltip content="打开中…" side="top">
                <IconButton
                  icon="play"
                  size="xs"
                  variant={row.isLoggedIn ? "ghost" : "secondary"}
                  aria-label="打开中"
                  disabled
                  busy
                />
              </Tooltip>
            ) : row.isRunning ? (
              <Tooltip
                content={row.pending && row.pendingOp === "stopping" ? "关闭中…" : "关闭窗口"}
                side="top"
              >
                <IconButton
                  icon="square"
                  size="xs"
                  variant="ghost"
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
                  variant={row.isLoggedIn ? "ghost" : "secondary"}
                  aria-label={row.isLoggedIn ? "打开" : "打开登录"}
                  disabled={Boolean(row.pending)}
                  onClick={() => onRowAction(row.id, "launch")}
                />
              </Tooltip>
            )}

            <DropdownMenu
              trigger={
                <IconButton
                  data-testid={`browser-more-${row.id}`}
                  icon="ellipsis"
                  size="xs"
                  variant="ghost"
                  aria-label={`${accountName}的更多操作`}
                />
              }
              items={[
                {
                  label: "指纹设置",
                  icon: "sliders-horizontal",
                  onSelect: () => onRequestFingerprint(row),
                },
                ...(isDoubao
                  ? [
                      {
                        "data-testid": `browser-probe-doubao-row-${row.id}`,
                        label: "检测生图能力",
                        icon: "file-image",
                        disabled: syncBlocked,
                        onSelect: () => onProbeDoubaoRow(row),
                      },
                    ]
                  : []),
                {
                  "data-testid": `browser-clear-history-btn-${row.id}`,
                  label: "清理对话",
                  icon: "eraser",
                  disabled: Boolean(row.pending || pageRunning || clearingBusy || probingImageBusy),
                  onSelect: () => onRequestClearHistory(row),
                },
                { type: "separator" },
                {
                  "data-testid": `browser-delete-btn-${row.id}`,
                  label: "删除账号",
                  icon: "trash-2",
                  danger: true,
                  disabled: Boolean(
                    row.pending &&
                    ["clearing", "syncing", "syncing_status", "probing_image"].includes(row.pendingOp),
                  ),
                  onSelect: () => onRequestDelete(row),
                },
              ]}
            />
          </TooltipGroup>
        </td>
      </tr>

      {showErrorRow ? (
        <tr className="border-b border-divider">
          <td colSpan={2} />
          <td colSpan={6} className="px-2.5 pb-2 pt-0">
            <div className="flex items-center gap-2 pr-1 text-xs text-status-warn">
              <Icon name="alert-triangle" size={13} className="shrink-0" />
              <span className="min-w-0 flex-1 select-text [overflow-wrap:anywhere]">{row.lastError}</span>
              <Button
                icon="rotate-ccw"
                text="清除冷却"
                size="xs"
                variant="ghost"
                onClick={() => onRowAction(row.id, "restore")}
              />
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
          title="添加账号后即可分配生图任务"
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
          className="flex flex-wrap items-center justify-between gap-2 border-b border-divider bg-card-header/70 px-4 py-1.5 text-[11px]"
        >
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="tnum font-medium text-muted">
              {`已显示 ${rows.length} / ${allRows.length} 个账号`}
            </span>
            {FILTER_CHIP_COLUMNS.filter((item) => isColumnFilterActive(filters, item.key)).map((item) => (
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

      <div data-testid="browser-account-list" className="@container min-h-0 flex-1 overflow-auto">
        <table data-testid="browser-account-table" className="w-full table-fixed border-collapse text-left">
          <thead className="sticky top-0 z-10 border-b border-divider bg-card-header">
            <tr className="h-9 text-[11px] font-medium text-muted select-none">
              <th scope="col" className="w-9 pl-3">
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
                  className={cn("px-1 py-2 whitespace-nowrap", col.className)}
                  sortState={sortState}
                  filters={filters}
                  allRows={allRows}
                  basePlatforms={BASE_PLATFORMS}
                  openCol={openFilterCol}
                  onOpenColChange={onOpenColChange}
                  onCycleSort={onCycleSort}
                  onSetSort={onSetSort}
                  onUpdateFilters={onUpdateFilters}
                  onResetColumn={onResetColumn}
                />
              ))}
              <th scope="col" className="w-[116px] pr-3 text-right">
                操作
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 ? (
              <tr>
                <td colSpan={8} className="px-4 py-12">
                  <EmptyNotice
                    title={
                      filterPlat !== "全部" && !isColumnFilterActive(filters, "account")
                        ? `暂无${filterPlat}账号`
                        : "没有符合筛选条件的账号"
                    }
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
