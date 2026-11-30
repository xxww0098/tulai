import { Button, Icon, IconButton, Switch, Tooltip, TooltipGroup } from "@/components/ui";
import {
  summarizeDoubaoPool,
  summarizeGeminiPool,
  summarizeJimengPool,
  summarizeQwenPool,
} from "@/lib/accountQuota";
import { cn } from "@/lib/cn";
import { Browser, Workbench, fireIpc } from "@/lib/ipc";
import { MAX_CONCURRENCY_MAX, MIN_CONCURRENCY_MAX } from "@/lib/providerCatalog.generated";
import { getProviderMark } from "@/lib/providers";
import { TAB_BROWSER, goTab, type AccountLaneDTO } from "@/store";
import {
  CollapsedLanePill,
  triggerAccountStatusSync,
} from "./AccountLaneRow";

export function AccountPoolHeader({
  platform,
  platformLanes,
  enabledCount,
  disabledCount,
  summaryText,
  collapsed,
  inlineCollapsedPills,
  running,
  isSyncingPlatformStatus,
  concurrencyAuto,
  concurrencyMax,
  onToggleConcurrency,
  onSetConcurrencyMax,
}: {
  platform: string;
  platformLanes: AccountLaneDTO[];
  enabledCount: number;
  disabledCount: number;
  summaryText: string;
  collapsed: boolean;
  inlineCollapsedPills: boolean;
  running: boolean;
  isSyncingPlatformStatus: boolean;
  concurrencyAuto: boolean;
  concurrencyMax: number;
  onToggleConcurrency: (checked: boolean) => void;
  onSetConcurrencyMax: (nextRaw: number) => void;
}) {
  const platformMark = getProviderMark(platform);
  const isDoubaoPlatform = platform === "豆包";
  const isQwenPlatform = platform === "千问";
  const isGeminiPlatform = platform === "Gemini";
  const isJimengPlatform = platform === "即梦";
  const doubaoSummary = isDoubaoPlatform ? summarizeDoubaoPool(platformLanes) : null;
  const qwenSummary = isQwenPlatform ? summarizeQwenPool(platformLanes) : null;
  const geminiSummary = isGeminiPlatform ? summarizeGeminiPool(platformLanes) : null;
  const jimengSummary = isJimengPlatform ? summarizeJimengPool(platformLanes) : null;

  return (
    <div
      data-testid="lane-table-header"
      className="flex flex-wrap items-center justify-between gap-2 border-b border-divider bg-card-header px-3.5 py-2"
    >
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
        {platformMark ? (
          <img
            src={platformMark}
            alt={`${platform}账号`}
            data-testid="lane-platform-icon"
            className="size-3.5 shrink-0 object-contain"
            draggable={false}
          />
        ) : (
          <Icon name="users" size={14} className="text-subtle" />
        )}
        <span className="tnum shrink-0 text-[11px] text-muted">{summaryText}</span>
        {isDoubaoPlatform && doubaoSummary && doubaoSummary.totalAccounts > 0 ? (
          <Tooltip
            content={
              doubaoSummary.syncedAccounts > 0
                ? doubaoSummary.vipCount > 0
                  ? `已同步 ${doubaoSummary.syncedAccounts}/${doubaoSummary.enabledAccounts || doubaoSummary.totalAccounts} 个豆包账号 · 订阅余 ${doubaoSummary.paidRemainSum}${doubaoSummary.paidTotalSum > 0 ? `/${doubaoSummary.paidTotalSum}` : ""} 额度${doubaoSummary.limitedCount > 0 ? ` · ${doubaoSummary.limitedCount} 个限额` : ""}${doubaoSummary.resetCardSum > 0 ? ` · 重置卡 ${doubaoSummary.resetCardSum} 张` : ""}`
                  : `已同步 ${doubaoSummary.syncedAccounts}/${doubaoSummary.enabledAccounts || doubaoSummary.totalAccounts} 个豆包账号（免费动态限额）${doubaoSummary.limitedCount > 0 ? ` · ${doubaoSummary.limitedCount} 个已触发限额` : doubaoSummary.maxUsagePercent > 0 ? ` · 窗口最高已用 ${doubaoSummary.maxUsagePercent}%` : " · 额度正常"}${doubaoSummary.resetCardSum > 0 ? ` · 重置卡 ${doubaoSummary.resetCardSum} 张` : ""}`
                : "豆包实时状态尚未同步，点击右侧「同步」读取用户名、订阅方案与限额状态"
            }
            side="bottom"
          >
            <span
              data-testid="lanes-doubao-summary"
              className={cn(
                "tnum inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-medium",
                doubaoSummary.syncedAccounts === 0
                  ? "border-hairline bg-sunken text-muted"
                  : doubaoSummary.limitedCount > 0
                    ? "border-[var(--status-danger-border)] bg-[var(--status-danger-bg)] text-status-danger"
                    : doubaoSummary.maxUsagePercent >= 80
                      ? "border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] text-status-warn"
                      : "border-accent-border bg-accent-soft text-accent",
              )}
            >
              {isSyncingPlatformStatus
                ? doubaoSummary.syncedAccounts === 0
                  ? "正在同步豆包状态…"
                  : doubaoSummary.vipCount > 0
                    ? `余 ${doubaoSummary.paidRemainSum}${doubaoSummary.paidTotalSum > 0 ? `/${doubaoSummary.paidTotalSum}` : ""} 额度 · 同步中…`
                    : "豆包状态同步中…"
                : doubaoSummary.syncedAccounts === 0
                  ? "豆包状态待同步"
                  : doubaoSummary.vipCount > 0
                    ? `余 ${doubaoSummary.paidRemainSum}${doubaoSummary.paidTotalSum > 0 ? `/${doubaoSummary.paidTotalSum}` : ""} 额度${doubaoSummary.earliestResetLabel ? ` · ${doubaoSummary.earliestResetLabel}` : ""}`
                    : doubaoSummary.limitedCount > 0
                      ? `已限额 ${doubaoSummary.limitedCount} 个${doubaoSummary.earliestResetLabel ? ` · ${doubaoSummary.earliestResetLabel}` : ""}`
                      : doubaoSummary.maxUsagePercent > 0
                        ? `窗口最高 ${doubaoSummary.maxUsagePercent}%${doubaoSummary.resetCardSum > 0 ? ` · 重置卡 ${doubaoSummary.resetCardSum}` : ""}`
                        : `额度正常${doubaoSummary.resetCardSum > 0 ? ` · 重置卡 ${doubaoSummary.resetCardSum}` : ""}`}
            </span>
          </Tooltip>
        ) : null}
        {isQwenPlatform && qwenSummary && qwenSummary.totalAccounts > 0 ? (
          <Tooltip
            content={
              qwenSummary.syncedAccounts > 0
                ? `已同步 ${qwenSummary.syncedAccounts}/${qwenSummary.enabledAccounts || qwenSummary.totalAccounts} 个千问账号 · 总剩余 ${qwenSummary.remainSum} 积分（约可生图 ${qwenSummary.estImages} 张，${qwenSummary.costPerImage} 积分/张）${qwenSummary.earliestResetLabel ? ` · 最近刷新 ${qwenSummary.earliestResetLabel}` : ""}`
                : "千问积分尚未同步，点击右侧「同步」读取用户名、实时积分、刷新时间与会员并发上限"
            }
            side="bottom"
          >
            <span
              data-testid="lanes-qwen-summary"
              className={cn(
                "tnum inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-medium",
                qwenSummary.syncedAccounts === 0
                  ? "border-hairline bg-sunken text-muted"
                  : qwenSummary.remainSum === 0
                    ? "border-[var(--status-danger-border)] bg-[var(--status-danger-bg)] text-status-danger"
                    : "border-accent-border bg-accent-soft text-accent",
              )}
            >
              {isSyncingPlatformStatus
                ? qwenSummary.syncedAccounts > 0
                  ? `余 ${qwenSummary.remainSum}${qwenSummary.totalSum > 0 ? `/${qwenSummary.totalSum}` : ""} 积分 · 同步中…`
                  : "正在同步千问积分…"
                : qwenSummary.syncedAccounts > 0
                  ? `余 ${qwenSummary.remainSum}${qwenSummary.totalSum > 0 ? `/${qwenSummary.totalSum}` : ""} 积分${qwenSummary.earliestResetLabel ? ` · ${qwenSummary.earliestResetLabel}` : ""}`
                  : "千问积分待同步"}
            </span>
          </Tooltip>
        ) : null}
        {isGeminiPlatform && geminiSummary && geminiSummary.totalAccounts > 0 ? (
          <Tooltip
            content={
              geminiSummary.syncedAccounts > 0
                ? geminiSummary.meteredAccounts > 0
                  ? `已同步 ${geminiSummary.syncedAccounts}/${geminiSummary.enabledAccounts || geminiSummary.totalAccounts} 个 Gemini 账号 · 剩余额度均值 ${geminiSummary.avgRemainPct}%${geminiSummary.exhaustedCount > 0 ? `（${geminiSummary.exhaustedCount} 个已耗尽）` : ""}${geminiSummary.earliestResetLabel ? ` · 最近刷新 ${geminiSummary.earliestResetLabel}` : ""}`
                  : geminiSummary.aiCreditsSum > 0
                    ? `已同步 ${geminiSummary.syncedAccounts} 个 Gemini 账号 · 剩余 ${geminiSummary.aiCreditsSum} AI积分`
                    : `已同步 ${geminiSummary.syncedAccounts} 个 Gemini 账号状态`
                : "Gemini 额度尚未同步，点击右侧「同步」读取用户名、实时剩余额度、刷新时间与套餐"
            }
            side="bottom"
          >
            <span
              data-testid="lanes-gemini-summary"
              className={cn(
                "tnum inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-medium",
                geminiSummary.syncedAccounts === 0
                  ? "border-hairline bg-sunken text-muted"
                  : geminiSummary.meteredAccounts > 0 && geminiSummary.avgRemainPct === 0
                    ? "border-[var(--status-danger-border)] bg-[var(--status-danger-bg)] text-status-danger"
                    : "border-accent-border bg-accent-soft text-accent",
              )}
            >
              {isSyncingPlatformStatus
                ? geminiSummary.meteredAccounts > 0
                  ? `${geminiSummary.meteredAccounts === 1 ? "余" : "均余"} ${geminiSummary.avgRemainPct}% · 同步中…`
                  : geminiSummary.aiCreditsSum > 0
                    ? `余 ${geminiSummary.aiCreditsSum} AI积分 · 同步中…`
                    : "正在同步 Gemini 额度…"
                : geminiSummary.meteredAccounts > 0
                  ? `${geminiSummary.meteredAccounts === 1 ? "余" : "均余"} ${geminiSummary.avgRemainPct}%${geminiSummary.earliestResetLabel ? ` · ${geminiSummary.earliestResetLabel}` : ""}`
                  : geminiSummary.aiCreditsSum > 0
                    ? `余 ${geminiSummary.aiCreditsSum} AI积分`
                    : geminiSummary.syncedAccounts > 0
                      ? `已同步 ${geminiSummary.syncedAccounts} 个`
                      : "Gemini 额度待同步"}
            </span>
          </Tooltip>
        ) : null}
        {isJimengPlatform && jimengSummary && jimengSummary.totalAccounts > 0 ? (
          <Tooltip
            content={
              jimengSummary.syncedAccounts > 0
                ? `已同步 ${jimengSummary.syncedAccounts}/${jimengSummary.enabledAccounts || jimengSummary.totalAccounts} 个即梦账号 · 总剩余 ${jimengSummary.remainSum} 积分（约可生图 ${jimengSummary.estImages} 张，${jimengSummary.costPerImage} 积分/张）${jimengSummary.earliestResetLabel ? ` · 最近刷新 ${jimengSummary.earliestResetLabel}` : ""}`
                : "即梦积分尚未同步，点击右侧「同步」读取用户名、实时积分与会员状态"
            }
            side="bottom"
          >
            <span
              data-testid="lanes-jimeng-summary"
              className={cn(
                "tnum inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-medium",
                jimengSummary.syncedAccounts === 0
                  ? "border-hairline bg-sunken text-muted"
                  : jimengSummary.remainSum === 0
                    ? "border-[var(--status-danger-border)] bg-[var(--status-danger-bg)] text-status-danger"
                    : "border-accent-border bg-accent-soft text-accent",
              )}
            >
              {isSyncingPlatformStatus
                ? jimengSummary.syncedAccounts > 0
                  ? `余 ${jimengSummary.remainSum}${jimengSummary.totalSum > 0 ? `/${jimengSummary.totalSum}` : ""} 积分 · 同步中…`
                  : "正在同步即梦积分…"
                : jimengSummary.syncedAccounts > 0
                  ? `余 ${jimengSummary.remainSum}${jimengSummary.totalSum > 0 ? `/${jimengSummary.totalSum}` : ""} 积分${jimengSummary.earliestResetLabel ? ` · ${jimengSummary.earliestResetLabel}` : ""}`
                  : "即梦积分待同步"}
            </span>
          </Tooltip>
        ) : null}
        {inlineCollapsedPills ? (
          <div className="flex flex-wrap items-center gap-1.5">
            {platformLanes.map((lane) => (
              <CollapsedLanePill key={lane.id} lane={lane} />
            ))}
          </div>
        ) : null}
      </div>

      <TooltipGroup className="flex shrink-0 flex-wrap items-center justify-end gap-1">
        <div
          data-testid="lanes-concurrency-control"
          className={cn(
            "inline-flex h-7 shrink-0 items-center gap-1.5 rounded-[9px] border px-2 transition-colors duration-150",
            concurrencyAuto
              ? "border-accent-border bg-accent-soft/75"
              : "border-hairline bg-sunken",
          )}
        >
          <Tooltip
            content={
              concurrencyAuto
                ? isQwenPlatform
                  ? `千问已开启自动并发，最多同时运行 ${concurrencyMax} 个千问账号（免费单号突发上限 6、建议 ≤2；会员不限并发；运行中也可实时调整）`
                  : `${platform}已开启自动并发，最多同时运行 ${concurrencyMax} 个${platform}账号（与其他平台独立，运行中也可实时调整）`
                : `${platform}已关闭自动并发，一次串行运行 1 批任务（与其他平台独立，运行中也可实时调整）`
            }
            side="bottom"
          >
            <div className="inline-flex items-center">
              <Switch
                data-testid="lanes-concurrency-switch"
                size="small"
                label="自动并发"
                checked={concurrencyAuto}
                onCheckedChange={onToggleConcurrency}
                className="gap-1.5 text-[11.5px] font-medium"
              />
            </div>
          </Tooltip>
          {concurrencyAuto ? (
            <>
              <span className="h-3.5 w-px bg-accent-border/80" aria-hidden="true" />
              <Tooltip
                content={
                  isQwenPlatform
                    ? `千问调度并发上限（${MIN_CONCURRENCY_MAX}–${MAX_CONCURRENCY_MAX}）；免费单号突发上限 6（建议 1–2），创作会员不限并发`
                    : `${platform}并发上限（${MIN_CONCURRENCY_MAX}–${MAX_CONCURRENCY_MAX}，与其他平台独立，运行中也可实时调整）`
                }
                side="bottom"
              >
                <div
                  data-testid="lanes-concurrency-stepper"
                  className="inline-flex items-center gap-0.5"
                >
                  <span className="mr-0.5 text-[11px] text-muted select-none">上限</span>
                  <button
                    type="button"
                    data-testid="lanes-concurrency-dec"
                    aria-label={`减少${platform}并发上限`}
                    disabled={concurrencyMax <= MIN_CONCURRENCY_MAX}
                    onClick={() => onSetConcurrencyMax(concurrencyMax - 1)}
                    className="inline-flex size-5 cursor-pointer items-center justify-center rounded-[6px] text-xs font-medium text-ink transition-colors hover:bg-card/90 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)] active:scale-[0.95] disabled:pointer-events-none disabled:opacity-35"
                  >
                    −
                  </button>
                  <span
                    data-testid="lanes-concurrency-max"
                    className="tnum min-w-[14px] text-center text-xs font-semibold text-accent select-none"
                  >
                    {concurrencyMax}
                  </span>
                  <button
                    type="button"
                    data-testid="lanes-concurrency-inc"
                    aria-label={`增加${platform}并发上限`}
                    disabled={concurrencyMax >= MAX_CONCURRENCY_MAX}
                    onClick={() => onSetConcurrencyMax(concurrencyMax + 1)}
                    className="inline-flex size-5 cursor-pointer items-center justify-center rounded-[6px] text-xs font-medium text-ink transition-colors hover:bg-card/90 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)] active:scale-[0.95] disabled:pointer-events-none disabled:opacity-35"
                  >
                    +
                  </button>
                </div>
              </Tooltip>
            </>
          ) : null}
        </div>
        <span className="mx-0.5 h-3.5 w-px bg-divider" aria-hidden="true" />
        {platformLanes.length > 0 && disabledCount > 0 ? (
          <Button
            data-testid="lanes-enable-all"
            text="全部启用"
            size="small"
            variant="outline"
            onClick={() => fireIpc(() => Browser.setPlatformAccountsDisabled(platform, false))}
          />
        ) : null}
        {platformLanes.length > 0 && enabledCount > 0 ? (
          <Button
            data-testid="lanes-disable-all"
            text="全部停用"
            size="small"
            variant="ghost"
            onClick={() => fireIpc(() => Browser.setPlatformAccountsDisabled(platform, true))}
          />
        ) : null}
        {isDoubaoPlatform && platformLanes.length > 0 ? (
          <Tooltip
            content={
              running
                ? "任务运行中，完成后会自动刷新豆包状态"
                : isSyncingPlatformStatus
                  ? "正在同步豆包账号状态…"
                  : "同步豆包账号的用户名、订阅方案、剩余额度 / 窗口占用与限额状态"
            }
            side="bottom"
          >
            <Button
              data-testid="lanes-sync-doubao-btn"
              text={isSyncingPlatformStatus ? "同步中" : "同步"}
              size="small"
              variant="ghost"
              busy={isSyncingPlatformStatus}
              disabled={running || isSyncingPlatformStatus}
              onClick={() =>
                void triggerAccountStatusSync("豆包", () =>
                  Browser.syncAccountStatus(platformLanes.map((l) => l.id)),
                )
              }
            />
          </Tooltip>
        ) : isQwenPlatform && platformLanes.length > 0 ? (
          <Tooltip
            content={
              running
                ? "任务运行中，完成后会自动刷新千问积分"
                : isSyncingPlatformStatus
                  ? "正在同步千问账号积分与状态…"
                  : "同步千问账号的用户名、实时积分、刷新时间、会员套餐与并发上限"
            }
            side="bottom"
          >
            <Button
              data-testid="lanes-sync-qwen-btn"
              text={isSyncingPlatformStatus ? "同步中" : "同步"}
              size="small"
              variant="ghost"
              busy={isSyncingPlatformStatus}
              disabled={running || isSyncingPlatformStatus}
              onClick={() =>
                void triggerAccountStatusSync("千问", () =>
                  Browser.syncQwenStatus(platformLanes.map((l) => l.id)),
                )
              }
            />
          </Tooltip>
        ) : isGeminiPlatform && platformLanes.length > 0 ? (
          <Tooltip
            content={
              running
                ? "任务运行中，完成后会自动刷新 Gemini 额度"
                : isSyncingPlatformStatus
                  ? "正在同步 Gemini 账号剩余额度与状态…"
                  : "同步 Gemini 账号的用户名、实时剩余额度、刷新时间与订阅套餐"
            }
            side="bottom"
          >
            <Button
              data-testid="lanes-sync-gemini-btn"
              text={isSyncingPlatformStatus ? "同步中" : "同步"}
              size="small"
              variant="ghost"
              busy={isSyncingPlatformStatus}
              disabled={running || isSyncingPlatformStatus}
              onClick={() =>
                void triggerAccountStatusSync("Gemini", () =>
                  Browser.syncGeminiStatus(platformLanes.map((l) => l.id)),
                )
              }
            />
          </Tooltip>
        ) : isJimengPlatform && platformLanes.length > 0 ? (
          <Tooltip
            content={
              running
                ? "任务运行中，完成后会自动刷新即梦积分"
                : isSyncingPlatformStatus
                  ? "正在同步即梦账号积分与状态…"
                  : "同步即梦账号的用户名、实时积分与会员套餐"
            }
            side="bottom"
          >
            <Button
              data-testid="lanes-sync-jimeng-btn"
              text={isSyncingPlatformStatus ? "同步中" : "同步"}
              size="small"
              variant="ghost"
              busy={isSyncingPlatformStatus}
              disabled={running || isSyncingPlatformStatus}
              onClick={() =>
                void triggerAccountStatusSync("即梦", () =>
                  Browser.syncJimengStatus(platformLanes.map((l) => l.id)),
                )
              }
            />
          </Tooltip>
        ) : null}
        <Tooltip content="刷新账号状态" side="bottom">
          <IconButton
            icon="refresh-cw"
            size={24}
            variant="ghost"
            aria-label="刷新账号"
            onClick={() => fireIpc(() => Browser.refreshBrowsers())}
          />
        </Tooltip>
        <Button
          text="账号池"
          size="small"
          variant="ghost"
          onClick={() => void goTab(TAB_BROWSER)}
        />
        <IconButton
          icon={
            <Icon
              name="chevron-up"
              size={14}
              className={cn(
                "transition-transform duration-180 ease-[cubic-bezier(0.16,1,0.3,1)]",
                collapsed && "rotate-180",
              )}
            />
          }
          variant="ghost"
          size={24}
          aria-label={collapsed ? "展开账号列表" : "收起账号列表"}
          aria-expanded={!collapsed}
          onClick={() =>
            fireIpc(() =>
              Workbench.setWorkbenchField("laneCollapsed", collapsed ? "false" : "true"),
            )
          }
        />
      </TooltipGroup>
    </div>
  );
}
