import { useCallback, useEffect, useRef, useState } from "react";
import { PageToolbar, StatusBadge } from "@/components/primitives";
import { Icon, Tabs } from "@/components/ui";
import { AboutUpdateTab } from "@/components/settings/AboutUpdateTab";
import { AccountsTasksTab } from "@/components/settings/AccountsTasksTab";
import { GeneralOutputTab } from "@/components/settings/GeneralOutputTab";
import { NetworkAdvancedTab } from "@/components/settings/NetworkAdvancedTab";
import {
  DEFAULT_SETTINGS_STATE,
  SETTINGS_TABS,
  type FlushRegistrar,
} from "@/components/settings/SyncedSettingInput";
import { DEFAULT_BROWSER_STATE } from "@/lib/browserRuntime";
import { cn } from "@/lib/cn";
import {
  getDotMatrixEffectSpec,
  useDotMatrixStore,
  type LoadingPatternId,
} from "@/lib/dotmatrix/config";
import { Settings, invokeIpc } from "@/lib/ipc";
import {
  refreshSettings,
  useAppStore,
  useBrowser,
  usePageLoading,
  useSettings,
  useShell,
} from "@/store";

export function SettingsPage() {
  const settingsSlice = useSettings();
  const browserSlice = useBrowser();
  const loading = usePageLoading("settings");
  const sh = useShell();
  const st = settingsSlice ?? DEFAULT_SETTINGS_STATE;
  const browserSt = browserSlice ?? DEFAULT_BROWSER_STATE;
  const upd = sh.update;

  const [winWidth, setWinWidth] = useState(() =>
    typeof window !== "undefined" ? window.innerWidth : 1160,
  );
  useEffect(() => {
    const onResize = () => setWinWidth(window.innerWidth || 1160);
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);

  const wide = winWidth >= 1120;

  // Flush registry ensures tab switches, unmount, and page hide commit any pending debounced drafts
  const flushersRef = useRef<Set<() => void>>(new Set());
  const registerFlush = useCallback<FlushRegistrar>((fn) => {
    flushersRef.current.add(fn);
    return () => {
      flushersRef.current.delete(fn);
    };
  }, []);

  const flushAllDrafts = useCallback(() => {
    for (const fn of flushersRef.current) {
      fn();
    }
  }, []);

  const [saveState, setSaveState] = useState<"idle" | "saving" | "saved">("idle");
  const saveTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    const onPageHide = () => flushAllDrafts();
    window.addEventListener("pagehide", onPageHide);
    window.addEventListener("beforeunload", onPageHide);
    return () => {
      mountedRef.current = false;
      window.removeEventListener("pagehide", onPageHide);
      window.removeEventListener("beforeunload", onPageHide);
      if (saveTimerRef.current !== null) {
        clearTimeout(saveTimerRef.current);
        saveTimerRef.current = null;
      }
      flushAllDrafts();
    };
  }, [flushAllDrafts]);

  const runSettingSave = useCallback((action: () => Promise<void>) => {
    if (saveTimerRef.current !== null) {
      clearTimeout(saveTimerRef.current);
      saveTimerRef.current = null;
    }
    setSaveState("saving");
    void invokeIpc(action, { after: refreshSettings }).then((ok) => {
      if (!mountedRef.current) return;
      if (!ok) {
        setSaveState("idle");
        return;
      }
      setSaveState("saved");
      saveTimerRef.current = setTimeout(() => {
        saveTimerRef.current = null;
        if (mountedRef.current) {
          setSaveState("idle");
        }
      }, 1800);
    });
  }, []);

  const commitSetting = useCallback(
    (field: string, value: string) => runSettingSave(() => Settings.setSettingField(field, value)),
    [runSettingSave],
  );

  const commitProviderSetting = useCallback(
    (providerId: string, field: string, value: string) =>
      runSettingSave(() => Settings.setProviderSetting(providerId, field, value)),
    [runSettingSave],
  );

  const activeDotEffect = getDotMatrixEffectSpec(
    settingsSlice ? st.dotMatrixEffect : sh.dotMatrixEffect,
  );

  useEffect(() => {
    useDotMatrixStore.getState().setEffect(activeDotEffect.id);
  }, [activeDotEffect.id]);

  const handleSelectDotMatrixEffect = useCallback(
    (effectId: LoadingPatternId) => {
      useDotMatrixStore.getState().setEffect(effectId);
      useAppStore.setState((cur) => ({
        shell: { ...cur.shell, dotMatrixEffect: effectId },
        settings: cur.settings
          ? { ...cur.settings, dotMatrixEffect: effectId }
          : { ...DEFAULT_SETTINGS_STATE, dotMatrixEffect: effectId },
      }));
      commitSetting("dotMatrixEffect", effectId);
    },
    [commitSetting],
  );

  const handleTabChange = useCallback(
    (value: string) => {
      flushAllDrafts();
      const tabNum = Math.max(0, Math.min(3, Number(value) || 0));
      // Optimistic local tab switch for instant perceived response and non-MyGo preview/test parity
      useAppStore.setState((cur) => ({
        settings: cur.settings ? { ...cur.settings, tab: tabNum } : { ...DEFAULT_SETTINGS_STATE, tab: tabNum },
      }));
      void invokeIpc(() => Settings.setSettingField("tab", String(tabNum)), { after: refreshSettings });
    },
    [flushAllDrafts],
  );

  const handlePickDir = useCallback((field: "outputPath" | "dlDir") => {
    void invokeIpc(() => Settings.pickSettingDir(field), { after: refreshSettings });
  }, []);

  const activeTab = Math.max(0, Math.min(3, st.tab ?? 0));

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-paper">
      <PageToolbar
        left={
          !wide ? (
            <Tabs
              data-testid="settings-tabs"
              variant="segmented"
              size="small"
              options={SETTINGS_TABS.map(({ value, label }) => ({ value, label }))}
              value={String(activeTab)}
              onValueChange={handleTabChange}
            />
          ) : (
            <span className="text-xs font-medium text-muted">
              全局输出、账号调度与网络设置 · 修改后自动保存
            </span>
          )
        }
        right={
          saveState !== "idle" ? (
            <span data-testid="settings-autosave-status" className="animate-tulai-banner-in inline-flex">
              <StatusBadge
                text={saveState === "saving" ? "保存中..." : "已自动保存"}
                tone={saveState === "saving" ? "info" : "ok"}
                dot
                pulseDot={saveState === "saving"}
              />
            </span>
          ) : undefined
        }
      />

      {loading && !settingsSlice ? (
        <div className="flex min-h-0 flex-1 gap-3 px-3 pb-3">
          {wide ? (
            <div className="h-full w-[196px] shrink-0 animate-pulse rounded-[16px] border border-hairline bg-card" />
          ) : null}
          <div className="flex min-h-0 flex-1 flex-col items-center gap-3">
            <div className="h-[110px] w-full max-w-[840px] animate-pulse rounded-[16px] border border-hairline bg-card" />
            <div className="h-[220px] w-full max-w-[840px] animate-pulse rounded-[16px] border border-hairline bg-card" />
          </div>
        </div>
      ) : (
        <div className="flex min-h-0 flex-1 gap-3 px-3 pb-3">
          {/* 宽屏左侧独立 Bento 分类卡 */}
          {wide ? (
            <aside
              data-testid="settings-rail"
              className="bento-shadow flex h-full w-[196px] shrink-0 flex-col gap-1 rounded-[16px] border border-hairline bg-card p-2.5"
            >
              <div className="px-2.5 pt-1 pb-1.5 text-[11px] font-semibold text-subtle">
                设置分类
              </div>
              {SETTINGS_TABS.map((item) => {
                const active = String(activeTab) === item.value;
                return (
                  <button
                    key={item.value}
                    type="button"
                    data-testid={`settings-rail-tab-${item.value}`}
                    aria-current={active ? "page" : undefined}
                    onClick={() => handleTabChange(item.value)}
                    className={cn(
                      "flex w-full cursor-pointer items-center gap-2.5 rounded-[12px] border px-3 py-2.5 text-left transition-[background-color,border-color,color,transform] duration-150 select-none active:scale-[0.98]",
                      active
                        ? "border-accent-border bg-accent-soft text-accent"
                        : "border-transparent bg-transparent text-muted hover:bg-sunken hover:text-ink",
                    )}
                  >
                    {active ? (
                      <span className="animate-tulai-indicator-in -ml-1 h-3.5 w-[3px] shrink-0 rounded-full bg-accent" />
                    ) : null}
                    <Icon
                      name={item.icon}
                      size={14}
                      className={active ? "text-accent" : "text-subtle"}
                    />
                    <span className={cn("text-xs", active ? "font-semibold" : "font-medium")}>
                      {item.label}
                    </span>
                  </button>
                );
              })}
            </aside>
          ) : null}

          <div className="scroll-gutter flex min-h-0 min-w-0 flex-1 flex-col items-center overflow-y-auto pb-6">
            <div className="flex w-full max-w-[840px] flex-col gap-3">
              {activeTab === 0 ? (
                <GeneralOutputTab
                  st={st}
                  dark={sh.dark}
                  activeDotEffect={activeDotEffect}
                  onSelectDotMatrixEffect={handleSelectDotMatrixEffect}
                  commitSetting={commitSetting}
                  registerFlush={registerFlush}
                  onPickDir={handlePickDir}
                />
              ) : null}

              {activeTab === 1 ? (
                <AccountsTasksTab
                  st={st}
                  commitSetting={commitSetting}
                  commitProviderSetting={commitProviderSetting}
                  registerFlush={registerFlush}
                />
              ) : null}

              {activeTab === 2 ? (
                <NetworkAdvancedTab
                  st={st}
                  browserSt={browserSt}
                  commitSetting={commitSetting}
                  registerFlush={registerFlush}
                />
              ) : null}

              {activeTab === 3 ? (
                <AboutUpdateTab
                  st={st}
                  upd={upd}
                  commitSetting={commitSetting}
                  registerFlush={registerFlush}
                />
              ) : null}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
