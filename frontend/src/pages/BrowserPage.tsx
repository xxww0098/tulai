import { useCallback, useMemo, useState } from "react";
import { BrowserAccountDialogs } from "@/components/browser/BrowserAccountDialogs";
import { BrowserAccountTable } from "@/components/browser/BrowserAccountTable";
import {
  BrowserRuntimeCard,
  BrowserSharedExitHintBar,
} from "@/components/browser/BrowserRuntimeCard";
import {
  BrowserToolbar,
  PLATFORM_SYNC_SPECS,
  type PlatformSyncKind,
} from "@/components/browser/BrowserToolbar";
import {
  DEFAULT_ACCOUNT_FILTERS,
  DEFAULT_ACCOUNT_SORT,
  filterAccountRows,
  hasActiveAccountFilters,
  resetColumnFilter,
  sortAccountRows,
  type AccountColumnKey,
  type AccountFiltersState,
  type AccountSortState,
  type SortDirection,
} from "@/components/browser/accountTableFilterSort";
import { AccountListFrame, FlushPane, PaneHeader } from "@/components/primitives";
import { isDoubaoAccount } from "@/lib/accountQuota";
import { DEFAULT_BROWSER_STATE } from "@/lib/browserRuntime";
import { Browser, formatCallError, invokeIpc } from "@/lib/ipc";
import { PROVIDER_OPTIONS } from "@/lib/providers";
import { useEscapeHandler } from "@/lib/shortcuts";
import {
  TAB_SETTINGS,
  dismissSharedExitHints,
  goTab,
  refreshBrowser,
  showToast,
  updateSettingField,
  useBrowser,
  useDismissedSharedExitHints,
  usePageLoading,
  type BrowserRowDTO,
} from "@/store";

export function BrowserPage() {
  const browserSlice = useBrowser();
  const loading = usePageLoading("browser");
  const st = browserSlice ?? DEFAULT_BROWSER_STATE;

  const [newOpen, setNewOpen] = useState(false);
  const [newPlatform, setNewPlatform] = useState("豆包");
  const [renameTarget, setRenameTarget] = useState<BrowserRowDTO | null>(null);
  const [renameOpenSeq, setRenameOpenSeq] = useState(0);
  const [deleteTarget, setDeleteTarget] = useState<BrowserRowDTO | null>(null);
  const [clearHistoryTargets, setClearHistoryTargets] = useState<BrowserRowDTO[] | null>(null);
  const [clearKeepRecent, setClearKeepRecent] = useState("0");
  const [clearFastMode, setClearFastMode] = useState(true);
  const [clearSubmitting, setClearSubmitting] = useState(false);
  const [probeImageTargets, setProbeImageTargets] = useState<BrowserRowDTO[] | null>(null);
  const [probeImageSubmitting, setProbeImageSubmitting] = useState(false);
  const [filters, setFilters] = useState<AccountFiltersState>(DEFAULT_ACCOUNT_FILTERS);
  const [sortState, setSortState] = useState<AccountSortState>(DEFAULT_ACCOUNT_SORT);
  const [openFilterCol, setOpenFilterCol] = useState<AccountColumnKey | null>(null);

  const filterPlat =
    filters.platforms.length === 1 &&
    PROVIDER_OPTIONS.some((opt) => opt.value === filters.platforms[0])
      ? filters.platforms[0]
      : "全部";

  const setFilterPlat = useCallback((nextPlat: string) => {
    setFilters((prev) => ({
      ...prev,
      platforms: nextPlat === "全部" ? [] : [nextPlat],
    }));
  }, []);

  const [fingerprintTarget, setFingerprintTarget] = useState<BrowserRowDTO | null>(null);
  const [proxyTarget, setProxyTarget] = useState<BrowserRowDTO | null>(null);
  const [proxyOpenSeq, setProxyOpenSeq] = useState(0);
  const [proxyError, setProxyError] = useState("");
  const [proxySaving, setProxySaving] = useState(false);

  const closeNewDialog = useCallback(() => setNewOpen(false), []);
  const closeRenameDialog = useCallback(() => setRenameTarget(null), []);
  const closeProxyDialog = useCallback(() => {
    if (proxySaving) return;
    setProxyTarget(null);
    setProxyError("");
  }, [proxySaving]);
  const closeDeleteDialog = useCallback(() => setDeleteTarget(null), []);
  const closeClearHistoryDialog = useCallback(() => setClearHistoryTargets(null), []);
  const closeProbeImageDialog = useCallback(() => {
    if (probeImageSubmitting) return;
    setProbeImageTargets(null);
  }, [probeImageSubmitting]);

  useEscapeHandler("browser-new-dialog", newOpen, closeNewDialog, 40);
  useEscapeHandler("browser-rename-dialog", Boolean(renameTarget), closeRenameDialog, 40);
  useEscapeHandler("browser-proxy-dialog", Boolean(proxyTarget), closeProxyDialog, 40);
  useEscapeHandler("browser-delete-dialog", Boolean(deleteTarget), closeDeleteDialog, 40);
  useEscapeHandler("browser-clear-history-dialog", Boolean(clearHistoryTargets), closeClearHistoryDialog, 40);
  useEscapeHandler("browser-probe-image-dialog", Boolean(probeImageTargets), closeProbeImageDialog, 40);

  const openNewDialog = useCallback(() => {
    setNewPlatform(filterPlat !== "全部" ? filterPlat : "豆包");
    setNewOpen(true);
  }, [filterPlat]);

  const openRenameDialog = useCallback((row: BrowserRowDTO) => {
    setRenameOpenSeq((n) => n + 1);
    setRenameTarget(row);
  }, []);

  const openProxyDialog = useCallback((row: BrowserRowDTO) => {
    setProxyError("");
    setProxyOpenSeq((n) => n + 1);
    setProxyTarget(row);
  }, []);

  const allRows = st.rows ?? [];
  const filteredRows = useMemo(() => filterAccountRows(allRows, filters), [allRows, filters]);
  const rows = useMemo(() => sortAccountRows(filteredRows, sortState), [filteredRows, sortState]);
  const hasFilters = hasActiveAccountFilters(filters);

  const dismissedSharedExitHints = useDismissedSharedExitHints();
  const visibleSharedExitHints = useMemo(() => {
    const hints = st.sharedExitHints ?? [];
    return hints.filter((h) => {
      if (filters.platforms.length > 0 && !filters.platforms.includes(h.platform)) {
        return false;
      }
      return dismissedSharedExitHints[h.platform] !== h.message;
    });
  }, [st.sharedExitHints, filters.platforms, dismissedSharedExitHints]);

  const checkedVisibleCount = useMemo(() => rows.filter((r) => r.checked).length, [rows]);
  const headerCheckState: boolean | "indeterminate" =
    rows.length > 0 && checkedVisibleCount === rows.length
      ? true
      : checkedVisibleCount > 0
        ? "indeterminate"
        : false;

  const handleCycleSort = useCallback((col: AccountColumnKey) => {
    setSortState((prev) => {
      if (prev.key !== col) return { key: col, dir: "asc" };
      if (prev.dir === "asc") return { key: col, dir: "desc" };
      return DEFAULT_ACCOUNT_SORT;
    });
  }, []);

  const handleSetSort = useCallback((col: AccountColumnKey, dir: SortDirection | null) => {
    setSortState(dir ? { key: col, dir } : DEFAULT_ACCOUNT_SORT);
  }, []);

  const handleResetColumn = useCallback((col: AccountColumnKey) => {
    setFilters((prev) => resetColumnFilter(prev, col));
  }, []);

  const handleResetAllFilters = useCallback(() => {
    setFilters(DEFAULT_ACCOUNT_FILTERS);
    setSortState(DEFAULT_ACCOUNT_SORT);
  }, []);

  const handleOpenBrowserSettings = useCallback(() => {
    void goTab(TAB_SETTINGS);
    void updateSettingField("tab", "2");
  }, []);

  const handleOpenSendIntervalSettings = useCallback(() => {
    void goTab(TAB_SETTINGS);
    void updateSettingField("tab", "1");
  }, []);

  const handleDismissSharedExitHints = useCallback(() => {
    dismissSharedExitHints(visibleSharedExitHints);
  }, [visibleSharedExitHints]);

  const handleCreateBrowser = useCallback(() => {
    setNewOpen(false);
    void invokeIpc(() => Browser.createBrowser(newPlatform, ""), { after: refreshBrowser });
  }, [newPlatform]);

  const handleToggleAllVisible = useCallback(() => {
    const next = headerCheckState !== true;
    if (!hasFilters) {
      void invokeIpc(() => Browser.toggleAllBrowserChecks(next), { after: refreshBrowser });
      return;
    }
    const targets = rows.filter((r) => Boolean(r.checked) !== next);
    if (targets.length === 0) return;
    void invokeIpc(
      () => Promise.all(targets.map((r) => Browser.toggleBrowserCheck(r.id, next))),
      { after: refreshBrowser },
    );
  }, [hasFilters, headerCheckState, rows]);

  const handleCommitRename = useCallback((id: number, value: string) => {
    setRenameTarget(null);
    void invokeIpc(() => Browser.commitBrowserRename(id, value), { after: refreshBrowser });
  }, []);

  const handleSaveProxy = useCallback(async (id: number, value: string) => {
    setProxySaving(true);
    setProxyError("");
    try {
      await Browser.saveAccountProxy(id, value);
      setProxyTarget(null);
      showToast(value.trim() ? "账号专属代理已保存" : "已清除专属代理（跟随全局）", "success");
      void refreshBrowser();
    } catch (err) {
      const msg = formatCallError(err);
      setProxyError(msg);
      showToast("保存代理失败", "error", msg);
    } finally {
      setProxySaving(false);
    }
  }, []);

  const handleToggleCheck = useCallback((id: number, checked: boolean) => {
    void invokeIpc(() => Browser.toggleBrowserCheck(id, checked), { after: refreshBrowser });
  }, []);

  const handleRowAction = useCallback((id: number, action: string) => {
    void invokeIpc(() => Browser.browserRowAction(id, action), { after: refreshBrowser });
  }, []);

  const handleConfirmDelete = useCallback(() => {
    if (!deleteTarget) return;
    const id = deleteTarget.id;
    setDeleteTarget(null);
    setRenameTarget((cur) => (cur?.id === id ? null : cur));
    setProxyTarget((cur) => {
      if (cur?.id === id) {
        setProxyError("");
        return null;
      }
      return cur;
    });
    void invokeIpc(() => Browser.browserRowAction(id, "delete"), { after: refreshBrowser });
  }, [deleteTarget]);

  const checkedDoubaoRows = useMemo(
    () => allRows.filter((r) => Boolean(r.checked) && isDoubaoAccount(r)),
    [allRows],
  );
  const visibleDoubaoRows = useMemo(() => rows.filter(isDoubaoAccount), [rows]);

  const openClearHistoryDialog = useCallback(
    (selection: BrowserRowDTO | BrowserRowDTO[] | null) => {
      const targets = Array.isArray(selection)
        ? selection
        : selection
          ? [selection]
          : allRows.filter((r) => Boolean(r.checked));
      if (targets.length === 0) return;
      setClearKeepRecent("0");
      setClearFastMode(true);
      setClearHistoryTargets(targets);
    },
    [allRows],
  );

  const handleConfirmClearHistory = useCallback(async () => {
    if (!clearHistoryTargets || clearHistoryTargets.length === 0) return;
    const ids = clearHistoryTargets.map((r) => r.id);
    const parsed = Number.parseInt(clearKeepRecent.trim(), 10);
    const keepRecent = Number.isFinite(parsed) && parsed > 0 ? Math.min(500, parsed) : 0;
    const fast = clearFastMode;
    setClearSubmitting(true);
    try {
      await Browser.clearBrowserHistory(ids, keepRecent, fast);
      setClearHistoryTargets(null);
      const modeLabel = fast ? "极速清理" : "清理";
      showToast(
        ids.length === 1
          ? `已开始${modeLabel}该账号聊天历史`
          : `已开始批量${modeLabel} ${ids.length} 个账号聊天历史`,
        "info",
      );
      void refreshBrowser();
    } catch (err) {
      showToast("无法开始清理聊天历史", "error", formatCallError(err));
    } finally {
      setClearSubmitting(false);
    }
  }, [clearHistoryTargets, clearKeepRecent, clearFastMode]);

  const handleStopClearHistory = useCallback(() => {
    void invokeIpc(() => Browser.stopClearBrowserHistory(), { after: refreshBrowser });
  }, []);

  const runBatchSync = useCallback(
    async (
      targets: BrowserRowDTO[],
      call: (ids: number[]) => Promise<unknown>,
      singleToast: (name: string) => string,
      multiToast: (count: number) => string,
      errTitle: string,
    ) => {
      if (targets.length === 0) return;
      const ids = targets.map((r) => r.id);
      try {
        await call(ids);
        showToast(
          ids.length === 1
            ? singleToast(targets[0].name || `账号 #${targets[0].id}`)
            : multiToast(ids.length),
          "info",
        );
        void refreshBrowser();
      } catch (err) {
        showToast(errTitle, "error", formatCallError(err));
      }
    },
    [],
  );

  const handleSyncUsernames = useCallback(
    (targets: BrowserRowDTO[]) =>
      runBatchSync(
        targets,
        (ids) => Browser.syncAccountUsernames(ids),
        (name) => `正在同步「${name}」的用户名与实时额度`,
        (n) => `已开始批量同步 ${n} 个账号的用户名与实时额度`,
        "无法同步账号",
      ),
    [runBatchSync],
  );

  const handleStopSyncUsernames = useCallback(() => {
    void invokeIpc(() => Browser.stopSyncAccountUsernames(), { after: refreshBrowser });
  }, []);

  const handleSyncStatusRow = useCallback(
    (kind: PlatformSyncKind, row: BrowserRowDTO) => {
      const spec = PLATFORM_SYNC_SPECS[kind];
      void runBatchSync(
        [row].filter(spec.filter),
        spec.start,
        spec.singleToast,
        spec.multiToast,
        spec.errTitle,
      );
    },
    [runBatchSync],
  );

  const handleStopSyncStatus = useCallback((kind: PlatformSyncKind) => {
    void invokeIpc(PLATFORM_SYNC_SPECS[kind].stop, { after: refreshBrowser });
  }, []);

  const openProbeImageDialog = useCallback(
    (selection: BrowserRowDTO | BrowserRowDTO[] | null) => {
      const rawTargets = Array.isArray(selection)
        ? selection
        : selection
          ? [selection]
          : allRows.filter((r) => Boolean(r.checked));
      const doubaoTargets = rawTargets.filter(isDoubaoAccount);
      if (doubaoTargets.length === 0) return;
      setProbeImageTargets(doubaoTargets);
    },
    [allRows],
  );

  const handleConfirmProbeImage = useCallback(async () => {
    if (!probeImageTargets || probeImageTargets.length === 0) return;
    const ids = probeImageTargets.map((r) => r.id);
    setProbeImageSubmitting(true);
    try {
      await Browser.probeDoubaoImageCapability(ids);
      setProbeImageTargets(null);
      showToast(
        ids.length === 1
          ? `已开始检测「${probeImageTargets[0].name || `账号 #${probeImageTargets[0].id}`}」的生图能力`
          : `已开始检测 ${ids.length} 个豆包账号的生图能力`,
        "info",
      );
      void refreshBrowser();
    } catch (err) {
      showToast("无法开始检测生图能力", "error", formatCallError(err));
    } finally {
      setProbeImageSubmitting(false);
    }
  }, [probeImageTargets]);

  const handleStopProbeImage = useCallback(() => {
    void invokeIpc(() => Browser.stopProbeDoubaoImageCapability(), { after: refreshBrowser });
  }, []);

  const showTopNotice = !st.ready || Boolean(st.missingHint);

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-paper">
      <BrowserRuntimeCard
        ready={Boolean(st.ready)}
        busy={Boolean(st.busy)}
        missingHint={st.missingHint}
        onOpenBrowserSettings={handleOpenBrowserSettings}
      />

      {loading && !browserSlice ? (
        <div className="flex min-h-0 flex-1 flex-col px-3 pb-3">
          {!showTopNotice ? <div className="app-drag-region h-2.5 shrink-0" /> : null}
          <div className="min-h-0 flex-1 animate-pulse rounded-[16px] border border-hairline bg-card" />
        </div>
      ) : (
        <div className="flex min-h-0 flex-1 flex-col px-3 pb-3">
          {!showTopNotice ? <div className="app-drag-region h-2.5 shrink-0" /> : null}
          <FlushPane className="min-h-0 flex-1">
            <PaneHeader
              dragRegion={!showTopNotice}
              icon="users"
              title="账号池"
              subtitle={
                st.batchActive
                  ? st.batchText
                  : "点击名称可重命名 · 点击代理可独立配置 · 眼睛图标查看实时画面"
              }
              right={
                <BrowserToolbar
                  st={st}
                  filterPlat={filterPlat}
                  onFilterPlatChange={setFilterPlat}
                  checkedVisibleCount={checkedVisibleCount}
                  rows={rows}
                  allRows={allRows}
                  checkedDoubaoRows={checkedDoubaoRows}
                  visibleDoubaoRows={visibleDoubaoRows}
                  onStopClearHistory={handleStopClearHistory}
                  onStopSyncUsernames={handleStopSyncUsernames}
                  onStopSyncStatus={handleStopSyncStatus}
                  onStopProbeImage={handleStopProbeImage}
                  onSyncUsernames={(targets) => void handleSyncUsernames(targets)}
                  onOpenProbeImageDialog={openProbeImageDialog}
                  onOpenClearHistoryDialog={openClearHistoryDialog}
                  onOpenNewDialog={openNewDialog}
                />
              }
            />

            <AccountListFrame className="flex min-h-0 flex-1 flex-col overflow-hidden">
              <BrowserAccountTable
                st={st}
                allRows={allRows}
                rows={rows}
                filters={filters}
                hasFilters={hasFilters}
                filterPlat={filterPlat}
                sortState={sortState}
                openFilterCol={openFilterCol}
                headerCheckState={headerCheckState}
                onOpenColChange={setOpenFilterCol}
                onCycleSort={handleCycleSort}
                onSetSort={handleSetSort}
                onUpdateFilters={setFilters}
                onResetColumn={handleResetColumn}
                onResetAllFilters={handleResetAllFilters}
                onToggleAllVisible={handleToggleAllVisible}
                onOpenNewDialog={openNewDialog}
                onRequestRename={openRenameDialog}
                onRequestProxy={openProxyDialog}
                onRequestFingerprint={setFingerprintTarget}
                onToggleCheck={handleToggleCheck}
                onRowAction={handleRowAction}
                onSyncStatusRow={handleSyncStatusRow}
                onProbeDoubaoRow={openProbeImageDialog}
                onRequestClearHistory={openClearHistoryDialog}
                onRequestDelete={setDeleteTarget}
              />

              <BrowserSharedExitHintBar
                hints={visibleSharedExitHints}
                onOpenSendIntervalSettings={handleOpenSendIntervalSettings}
                onDismiss={handleDismissSharedExitHints}
              />
            </AccountListFrame>
          </FlushPane>
        </div>
      )}

      <BrowserAccountDialogs
        ready={Boolean(st.ready)}
        busy={Boolean(st.busy)}
        running={Boolean(st.running)}
        batchActive={Boolean(st.batchActive)}
        newOpen={newOpen}
        newPlatform={newPlatform}
        onNewOpenChange={setNewOpen}
        onNewPlatformChange={setNewPlatform}
        onCloseNewDialog={closeNewDialog}
        onCreateBrowser={handleCreateBrowser}
        renameTarget={renameTarget}
        renameOpenSeq={renameOpenSeq}
        onCloseRenameDialog={closeRenameDialog}
        onCommitRename={handleCommitRename}
        onSyncRenameUsername={(row) => {
          closeRenameDialog();
          void handleSyncUsernames([row]);
        }}
        fingerprintTarget={fingerprintTarget}
        onCloseFingerprint={() => setFingerprintTarget(null)}
        proxyTarget={proxyTarget}
        proxyOpenSeq={proxyOpenSeq}
        proxyError={proxyError}
        proxySaving={proxySaving}
        onCloseProxyDialog={closeProxyDialog}
        onSaveProxy={(id, val) => void handleSaveProxy(id, val)}
        deleteTarget={deleteTarget}
        onCloseDeleteDialog={closeDeleteDialog}
        onConfirmDelete={handleConfirmDelete}
        clearHistoryTargets={clearHistoryTargets}
        clearKeepRecent={clearKeepRecent}
        clearFastMode={clearFastMode}
        clearSubmitting={clearSubmitting}
        onClearKeepRecentChange={setClearKeepRecent}
        onClearFastModeChange={setClearFastMode}
        onCloseClearHistoryDialog={closeClearHistoryDialog}
        onConfirmClearHistory={() => void handleConfirmClearHistory()}
        probeImageTargets={probeImageTargets}
        probeImageSubmitting={probeImageSubmitting}
        onCloseProbeImageDialog={closeProbeImageDialog}
        onConfirmProbeImage={() => void handleConfirmProbeImage()}
      />
    </div>
  );
}
