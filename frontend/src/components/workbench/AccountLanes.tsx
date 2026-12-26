import { useRef, useState } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { DeleteAccountDialog } from "@/components/browser/DeleteAccountDialog";
import { AccountListFrame } from "@/components/primitives";
import { Button } from "@/components/ui";
import {
  isDoubaoAccount,
  isGeminiAccount,
  isJimengAccount,
  isQwenAccount,
  summarizeDoubaoPool,
} from "@/lib/accountQuota";
import { cn } from "@/lib/cn";
import { Browser, Settings, fireIpc } from "@/lib/ipc";
import { MAX_CONCURRENCY_MAX, MIN_CONCURRENCY_MAX } from "@/lib/providerCatalog.generated";
import { getProviderMark, getProviderMeta, resolveWorkbenchPlatform } from "@/lib/providers";
import {
  TAB_BROWSER,
  goTab,
  useAppStore,
  useWorkbench,
  type AccountLaneDTO,
  type WorkbenchStateDTO,
} from "@/store";
import {
  AccountLaneRow,
  LANE_COLUMNS_HEADER_HEIGHT,
  LANE_GRID_COLS,
  LANE_ROW_ERR_HEIGHT,
  LANE_ROW_HEIGHT,
  LANE_ROW_QWEN_HEIGHT,
} from "./AccountLaneRow";
import { AccountPoolHeader } from "./AccountPoolHeader";

export function AccountLanes({ wb: propWb }: { wb?: WorkbenchStateDTO } = {}) {
  const [deleteTarget, setDeleteTarget] = useState<AccountLaneDTO | null>(null);
  const storeWb = useWorkbench();
  const wb = propWb ?? storeWb;
  const listScrollRef = useRef<HTMLDivElement | null>(null);

  const platform = resolveWorkbenchPlatform(wb);
  const providerMeta = getProviderMeta(platform);
  const platformLanes = (wb?.lanes ?? []).filter((l) => l.platform === platform);
  const enabledCount = platformLanes.filter((l) => !l.disabled).length;
  const disabledCount = platformLanes.length - enabledCount;
  const busyCount = platformLanes.filter((l) => !l.disabled && l.state === "出图中").length;
  const verifyCount = platformLanes.filter((l) => l.state === "验证码").length;
  const readyCount = platformLanes.filter((l) => !l.disabled && l.state === "空闲").length;
  const collapsed = Boolean(wb?.laneCollapsed);

  const isDoubaoPlatform = platform === "豆包";
  const isQwenPlatform = platform === "千问";
  const isGeminiPlatform = platform === "Gemini";
  const isJimengPlatform = platform === "即梦";
  const isSyncingPlatformStatus = platformLanes.some((l) =>
    Boolean(l.pending && l.pendingOp === "syncing_status"),
  );
  const doubaoSummary = isDoubaoPlatform ? summarizeDoubaoPool(platformLanes) : null;
  const rowBaseHeight =
    isQwenPlatform ||
    isGeminiPlatform ||
    isJimengPlatform ||
    (isDoubaoPlatform && (doubaoSummary?.syncedAccounts ?? 0) > 0)
      ? LANE_ROW_QWEN_HEIGHT
      : LANE_ROW_HEIGHT;
  const listHeight = Math.min(Math.max(platformLanes.length, 1) * rowBaseHeight, 196);

  const useVirtualized = !collapsed && platformLanes.length > 24;

  const virtualizer = useVirtualizer({
    count: useVirtualized ? platformLanes.length : 0,
    getScrollElement: () => listScrollRef.current,
    estimateSize: (idx) => {
      const ln = platformLanes[idx];
      if (!ln) return rowBaseHeight;
      if (ln.usageErr || ln.lastError) return LANE_ROW_ERR_HEIGHT;
      return isQwenAccount(ln) ||
        isGeminiAccount(ln) ||
        isJimengAccount(ln) ||
        (isDoubaoAccount(ln) && ln.creditsSynced)
        ? LANE_ROW_QWEN_HEIGHT
        : LANE_ROW_HEIGHT;
    },
    getItemKey: (idx) => String(platformLanes[idx]?.id ?? idx),
    overscan: 6,
    initialRect: { width: 640, height: listHeight },
  });

  const virtualItems = useVirtualized ? virtualizer.getVirtualItems() : [];
  const renderVirtualized = useVirtualized && virtualItems.length > 0;

  if (!wb) return null;

  const concurrencyAuto = Boolean(wb.concurrencyAuto);
  const concurrencyMax = Math.min(
    MAX_CONCURRENCY_MAX,
    Math.max(MIN_CONCURRENCY_MAX, wb.concurrencyMax || MIN_CONCURRENCY_MAX),
  );

  const updateProviderConcurrencyInStore = (
    cur: ReturnType<typeof useAppStore.getState>,
    patch: Partial<{ concurrencyAuto: boolean; concurrencyMax: number }>,
  ) => ({
    workbench: cur.workbench ? { ...cur.workbench, ...patch } : cur.workbench,
    settings: cur.settings
      ? {
          ...cur.settings,
          providers: {
            ...cur.settings.providers,
            [providerMeta.id]: {
              ...(cur.settings.providers?.[providerMeta.id] ?? {
                concurrencyAuto,
                concurrencyMax,
                dailyCap: providerMeta.defaultDailyCap,
              }),
              ...patch,
            },
          },
        }
      : cur.settings,
  });

  const handleToggleConcurrency = (checked: boolean) => {
    useAppStore.setState((cur) => updateProviderConcurrencyInStore(cur, { concurrencyAuto: checked }));
    fireIpc(() =>
      Settings.setProviderSetting(providerMeta.id, "concurrencyAuto", checked ? "true" : "false"),
    );
  };

  const handleSetConcurrencyMax = (nextRaw: number) => {
    const next = Math.min(MAX_CONCURRENCY_MAX, Math.max(MIN_CONCURRENCY_MAX, nextRaw));
    if (next === concurrencyMax) return;
    useAppStore.setState((cur) => updateProviderConcurrencyInStore(cur, { concurrencyMax: next }));
    fireIpc(() => Settings.setProviderSetting(providerMeta.id, "concurrencyMax", String(next)));
  };

  const summary = [`已启用 ${enabledCount} / ${platformLanes.length}`];
  if (busyCount) summary.push(`出图中 ${busyCount}`);
  if (verifyCount) summary.push(`待验证 ${verifyCount}`);
  summary.push(`就绪 ${readyCount}`);

  return (
    <div className="shrink-0">
      <AccountListFrame
        data-testid="lane-table"
        className="bento-shadow overflow-hidden rounded-[16px] border border-hairline bg-card"
      >
        {platformLanes.length > 0 && (
          <AccountPoolHeader
            platform={platform}
            platformLanes={platformLanes}
            enabledCount={enabledCount}
            disabledCount={disabledCount}
            summary={summary}
            collapsed={collapsed}
            running={Boolean(wb.running)}
            isSyncingPlatformStatus={isSyncingPlatformStatus}
            concurrencyAuto={concurrencyAuto}
            concurrencyMax={concurrencyMax}
            onToggleConcurrency={handleToggleConcurrency}
            onSetConcurrencyMax={handleSetConcurrencyMax}
          />
        )}

        {/* Empty State */}
        {platformLanes.length === 0 ? (
          <div className="app-drag-region flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5">
            <img
              data-testid="lane-platform-icon"
              src={getProviderMark(platform)}
              alt=""
              className="size-4 object-contain"
            />
            <span className="flex-1 text-xs text-muted">{`添加并登录${platform}账号后即可出图`}</span>
            <Button
              data-testid="lanes-go-pool-btn"
              className="app-no-drag"
              text="前往账号池添加"
              size="small"
              variant="outline"
              onClick={() => void goTab(TAB_BROWSER)}
            />
          </div>
        ) : null}

        {/* Hairline Table Account Rows */}
        {!collapsed && platformLanes.length > 0 ? (
          <div
            ref={listScrollRef}
            data-testid="wb-account-list"
            style={{
              // Keep room for the preview in short windows, including the Windows client area.
              maxHeight: `calc(${LANE_COLUMNS_HEADER_HEIGHT}px + min(176px, var(--lane-rows, 4) * ${rowBaseHeight}px))`,
              height: renderVirtualized ? listHeight + LANE_COLUMNS_HEADER_HEIGHT : undefined,
            }}
            className="@container min-h-0 overflow-y-auto [@media(max-height:660px)]:[--lane-rows:2]"
          >
            <div
              data-testid="lane-columns-header"
              className={cn(
                "sticky top-0 z-10 hidden border-b border-divider bg-card-header px-3 py-1.5 text-[11px] font-medium text-subtle select-none",
                LANE_GRID_COLS,
              )}
            >
              <span>账号</span>
              <span>状态</span>
              <span>今日用量</span>
              <span className="text-right">操作</span>
            </div>
            {renderVirtualized ? (
              <div className="relative w-full" style={{ height: `${virtualizer.getTotalSize()}px` }}>
                {virtualItems.map((vRow) => {
                  const lane = platformLanes[vRow.index];
                  if (!lane) return null;
                  return (
                    <div
                      key={vRow.key}
                      data-index={vRow.index}
                      ref={virtualizer.measureElement}
                      style={{
                        position: "absolute",
                        top: 0,
                        left: 0,
                        width: "100%",
                        transform: `translateY(${vRow.start}px)`,
                      }}
                    >
                      <AccountLaneRow
                        lane={lane}
                        onDelete={setDeleteTarget}
                        running={Boolean(wb.running)}
                        isLast={vRow.index === platformLanes.length - 1}
                      />
                    </div>
                  );
                })}
              </div>
            ) : (
              <div className="flex flex-col">
                {platformLanes.map((lane, idx) => (
                  <AccountLaneRow
                    key={lane.id}
                    lane={lane}
                    onDelete={setDeleteTarget}
                    running={Boolean(wb.running)}
                    isLast={idx === platformLanes.length - 1}
                  />
                ))}
              </div>
            )}
          </div>
        ) : null}
      </AccountListFrame>
      {deleteTarget && (
        <DeleteAccountDialog
          target={deleteTarget}
          onClose={() => setDeleteTarget(null)}
          onConfirm={() => {
            setDeleteTarget(null);
            if (!wb.running) fireIpc(() => Browser.browserRowAction(deleteTarget.id, "delete"));
          }}
        />
      )}
    </div>
  );
}
