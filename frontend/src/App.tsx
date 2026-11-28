import { useEffect, useState } from "react";
import { BrowserDrawer } from "@/components/BrowserDrawer";
import { HoverPreviewHost, clearHoverPreview } from "@/components/HoverPreview";
import { LogDrawer } from "@/components/LogDrawer";
import { SidebarRail } from "@/components/SidebarRail";
import { useResolvedDotMatrixDark } from "@/components/dotmatrix/DotMatrixImageBox";
import { Select, Tabs, Toaster, TooltipProvider } from "@/components/ui";
import { PROVIDER_OPTIONS } from "@/lib/providers";
import { installGlobalShortcuts } from "@/lib/shortcuts";
import { BrowserPage } from "@/pages/BrowserPage";
import { DedupPage } from "@/pages/DedupPage";
import { DownloadPage } from "@/pages/DownloadPage";
import { ImageEditPage } from "@/pages/ImageEditPage";
import { PromptsPage } from "@/pages/PromptsPage";
import { RenamePage } from "@/pages/RenamePage";
import { SettingsPage } from "@/pages/SettingsPage";
import { WizardView } from "@/pages/WizardView";
import { WorkbenchPage } from "@/pages/WorkbenchPage";
import {
  TAB_BROWSER,
  TAB_DEDUP,
  TAB_DOWNLOAD,
  TAB_FISSION,
  TAB_GEN,
  TAB_IMAGE_EDIT,
  TAB_PROMPTS,
  TAB_RENAME,
  TAB_SETTINGS,
  TAB_WASH,
  getLastWorkbenchTab,
  goTab,
  initStore,
  isWorkbenchTab,
  selectWorkbenchPlatform,
  toggleLogDrawer,
  toggleNavCollapsed,
  useAppStore,
  useBrowserDrawerOpen,
  useShell,
} from "@/store";

// Exact workbench mode order required by PRODUCT.md & ui_test.go
const WORKBENCH_MODE_OPTIONS = [
  { value: String(TAB_WASH), label: "批量洗图" },
  { value: String(TAB_GEN), label: "自由生图" },
  { value: String(TAB_FISSION), label: "裂变图片" },
];

const SHORTCUT_TAB_MAP: Record<number, () => number> = {
  1: () => getLastWorkbenchTab(),
  2: () => TAB_BROWSER,
  3: () => TAB_PROMPTS,
  4: () => TAB_DOWNLOAD,
  5: () => TAB_DEDUP,
  6: () => TAB_RENAME,
  7: () => TAB_IMAGE_EDIT,
  8: () => TAB_SETTINGS,
};

export function App() {
  const s = useShell();
  const browserDrawerOpen = useBrowserDrawerOpen();
  useResolvedDotMatrixDark();
  const [winWidth, setWinWidth] = useState(() =>
    typeof window !== "undefined" ? window.innerWidth : 1160,
  );

  useEffect(() => {
    const cleanup = initStore();
    return cleanup;
  }, []);

  useEffect(() => {
    const onResize = () => setWinWidth(window.innerWidth || 1160);
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);

  useEffect(() => {
    const onContextMenu = (e: MouseEvent) => {
      e.preventDefault();
    };
    document.addEventListener("contextmenu", onContextMenu);
    return () => document.removeEventListener("contextmenu", onContextMenu);
  }, []);

  useEffect(() => {
    return installGlobalShortcuts({
      onSelectNavIndex: (idx) => {
        const resolver = SHORTCUT_TAB_MAP[idx];
        if (!resolver) return;
        clearHoverPreview();
        void goTab(resolver());
      },
      onOpenSettings: () => {
        clearHoverPreview();
        void goTab(TAB_SETTINGS);
      },
      onToggleSidebar: () => {
        const st = useAppStore.getState().shell;
        const currentlyFolded = Boolean(
          st.navCollapsed || (!st.navManual && (window.innerWidth || 1160) < 960),
        );
        void toggleNavCollapsed(!currentlyFolded);
      },
      onToggleLogs: () => {
        const open = useAppStore.getState().shell.logOpen;
        void toggleLogDrawer(!open);
      },
    });
  }, []);

  const tab = s.tab;
  const activePlatform = s.platform || "豆包";
  const folded = Boolean(s.navCollapsed || (!s.navManual && winWidth < 960));

  return (
    <TooltipProvider>
      <div
        data-testid="app-root"
        className="relative flex h-full w-full flex-row overflow-hidden bg-paper text-ink"
      >
        <SidebarRail shell={s} folded={folded} />

        {/* Right Bento Main Canvas */}
        <main className="flex min-h-0 min-w-0 flex-1 flex-col bg-paper">
          {/* Floating Workbench-only Topbar */}
          {isWorkbenchTab(tab) ? (
            <header data-testid="topbar" className="app-drag-region shrink-0 px-3 pt-2.5 pb-3">
              <div
                className="app-drag-region bento-shadow flex min-h-[42px] items-center justify-between gap-2.5 rounded-[16px] border border-hairline bg-card py-1.5 pl-3.5"
                style={{ paddingRight: "calc(14px + var(--mygo-titlebar-inset-right, 0px))" }}
              >
                <div className="app-no-drag flex min-w-0 items-center gap-2.5">
                  <Tabs
                    data-testid="wb-mode-tabs"
                    variant="segmented"
                    size="small"
                    options={WORKBENCH_MODE_OPTIONS}
                    value={String(tab)}
                    onValueChange={(value) => void goTab(Number(value))}
                  />
                  {folded ? (
                    <>
                      <div className="h-4 w-px bg-hairline" />
                      <Select
                        data-testid="wb-platform-select"
                        options={PROVIDER_OPTIONS}
                        value={activePlatform}
                        disabled={Boolean(s.running)}
                        size="small"
                        className="w-[120px]"
                        onValueChange={(value) => void selectWorkbenchPlatform(value)}
                      />
                    </>
                  ) : null}
                </div>
              </div>
            </header>
          ) : null}

          {/* Page Route Slot */}
          <div
            key={isWorkbenchTab(tab) ? "workbench" : String(tab)}
            className="animate-tulai-page-in relative flex min-h-0 flex-1 flex-col overflow-hidden"
          >
            {isWorkbenchTab(tab) ? <WorkbenchPage /> : null}
            {tab === TAB_DEDUP ? <DedupPage /> : null}
            {tab === TAB_BROWSER ? <BrowserPage /> : null}
            {tab === TAB_PROMPTS ? <PromptsPage /> : null}
            {tab === TAB_DOWNLOAD ? <DownloadPage /> : null}
            {tab === TAB_RENAME ? <RenamePage /> : null}
            {tab === TAB_IMAGE_EDIT ? <ImageEditPage /> : null}
            {tab === TAB_SETTINGS ? <SettingsPage /> : null}
          </div>
        </main>

        {/* Global Floating Overlays & Portals */}
        {browserDrawerOpen ? <BrowserDrawer /> : null}
        <LogDrawer />
        <WizardView />
        <HoverPreviewHost />
        <Toaster />
      </div>
    </TooltipProvider>
  );
}
