import { useRef } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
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
import { Settings, fireIpc } from "@/lib/ipc";
import { MAX_CONCURRENCY_MAX, MIN_CONCURRENCY_MAX } from "@/lib/providerCatalog.generated";
import { getProviderMeta, resolveWorkbenchPlatform } from "@/lib/providers";
import {
  TAB_BROWSER,
  goTab,
  useAppStore,
  useWorkbench,
  type WorkbenchStateDTO,
} from "@/store";
import {
  AccountLaneRow,
  CollapsedLanePill,
  LANE_COLUMNS_HEADER_HEIGHT,
  LANE_GRID_COLS,
  LANE_ROW_ERR_HEIGHT,
  LANE_ROW_HEIGHT,
  LANE_ROW_QWEN_HEIGHT,
} from "./AccountLaneRow";
import { AccountPoolHeader } from "./AccountPoolHeader";

export function AccountLanes({ wb: propWb }: { wb?: WorkbenchStateDTO } = {}) {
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
  const readyCount = platformLanes.filter((l) => l.state === "空闲").length;
  const collapsed = Boolean(wb?.laneCollapsed);
  const inlineCollapsedPills =
    collapsed && platformLanes.length > 0 && platformLanes.length <= 4;

  const isDoubaoPlatform = platform === "豆包";
  const isQwenPlatform = platform === "千问";
  const isGeminiPlatform = platform === "Gemini";
  const isJimengPlatform = platform === "即梦";
  const isSyncingPlatformStatus = platformLanes.some(
    (l) => Boolean(l.pending && l.pendingOp === "syncing_status"),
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
    useAppStore.setState((cur) =>
      updateProviderConcurrencyInStore(cur, { concurrencyAuto: checked }),
    );
    fireIpc(() =>
      Settings.setProviderSetting(providerMeta.id, "concurrencyAuto", checked ? "true" : "false"),
    );
  };

  const handleSetConcurrencyMax = (nextRaw: number) => {
    const next = Math.min(MAX_CONCURRENCY_MAX, Math.max(MIN_CONCURRENCY_MAX, nextRaw));
    if (next === concurrencyMax) return;
    useAppStore.setState((cur) =>
      updateProviderConcurrencyInStore(cur, { concurrencyMax: next }),
    );
    fireIpc(() => Settings.setProviderSetting(providerMeta.id, "concurrencyMax", String(next)));
  };

  const summaryText = (() => {
    const total = platformLanes.length;
    if (total === 0) return "暂无账号";
    const parts = [`已启用 ${enabledCount} / ${total}`];
    if (busyCount > 0) parts.push(`出图中 ${busyCount}`);
    if (verifyCount > 0) parts.push(`待验证 ${verifyCount}`);
    parts.push(`就绪 ${readyCount}`);
    return parts.join(" · ");
  })();

  return (
    <div className="shrink-0">
      <AccountListFrame
        data-testid="lane-table"
        className="bento-shadow overflow-hidden rounded-[16px] border border-hairline bg-card"
      >
        <AccountPoolHeader
          platform={platform}
          platformLanes={platformLanes}
          enabledCount={enabledCount}
          disabledCount={disabledCount}
          summaryText={summaryText}
          collapsed={collapsed}
          inlineCollapsedPills={inlineCollapsedPills}
          running={Boolean(wb.running)}
          isSyncingPlatformStatus={isSyncingPlatformStatus}
          concurrencyAuto={concurrencyAuto}
          concurrencyMax={concurrencyMax}
          onToggleConcurrency={handleToggleConcurrency}
          onSetConcurrencyMax={handleSetConcurrencyMax}
        />

        {/* Empty State */}
        {!collapsed && platformLanes.length === 0 ? (
          <div className="animate-tulai-banner-in flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5">
            <span className="flex-1 text-xs text-muted">
              {`当前「${platform}」暂无可用账号，请前往账号池新建并登录`}
            </span>
            <Button
              data-testid="lanes-go-pool-btn"
              text="前往账号池添加"
              size="small"
              icon="users"
              variant="primary"
              onClick={() => void goTab(TAB_BROWSER)}
            />
          </div>
        ) : null}

        {/* Collapsed Pills (> 4 accounts) */}
        {collapsed && platformLanes.length > 4 ? (
          <div className="animate-tulai-banner-in flex flex-wrap gap-1.5 px-3.5 py-2.5">
            {platformLanes.map((lane) => (
              <CollapsedLanePill key={lane.id} lane={lane} />
            ))}
          </div>
        ) : null}

        {/* Hairline Table Account Rows */}
        {!collapsed && platformLanes.length > 0 ? (
          <div
            ref={listScrollRef}
            data-testid="wb-account-list"
            style={{
              maxHeight: 176 + LANE_COLUMNS_HEADER_HEIGHT,
              height: renderVirtualized ? listHeight + LANE_COLUMNS_HEADER_HEIGHT : undefined,
            }}
            className="animate-tulai-banner-in @container min-h-0 overflow-y-auto"
          >
            <div
              data-testid="lane-columns-header"
              className={cn(
                "sticky top-0 z-10 hidden border-b border-divider bg-card-header px-3.5 py-1.5 text-[11px] font-medium text-subtle select-none",
                LANE_GRID_COLS,
              )}
            >
              <span>账号</span>
              <span>状态</span>
              <span>今日用量</span>
              <span className="text-right">操作</span>
            </div>
            {renderVirtualized ? (
              <div
                className="relative w-full"
                style={{ height: `${virtualizer.getTotalSize()}px` }}
              >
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
                    running={Boolean(wb.running)}
                    isLast={idx === platformLanes.length - 1}
                  />
                ))}
              </div>
            )}
          </div>
        ) : null}
      </AccountListFrame>
    </div>
  );
}
