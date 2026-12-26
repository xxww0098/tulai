import { lazy, Suspense, useEffect, useLayoutEffect, useState } from "react";
import { PageSkeleton, PageToolbar } from "@/components/primitives";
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
import { PromptsPage } from "@/pages/PromptsPage";
import { WizardView } from "@/pages/WizardView";
import { WorkbenchPage } from "@/pages/WorkbenchPage";
import {
  TAB_BROWSER,
  TAB_DEDUP,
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
import "@/styles/batch.css";

// These tools have independent editors. Load their code only on first use.
const TOOL_PAGES = [
  {
    tab: TAB_RENAME,
    skeleton: "rename",
    View: lazy(async () => ({ default: (await import("@/pages/RenamePage")).RenamePage })),
  },
  {
    tab: TAB_IMAGE_EDIT,
    skeleton: "imageEdit",
    View: lazy(async () => ({ default: (await import("@/pages/ImageEditPage")).ImageEditPage })),
  },
  {
    tab: TAB_SETTINGS,
    skeleton: "settings",
    View: lazy(async () => ({ default: (await import("@/pages/SettingsPage")).SettingsPage })),
  },
] as const;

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
  4: () => TAB_DEDUP,
  5: () => TAB_RENAME,
  6: () => TAB_IMAGE_EDIT,
  7: () => TAB_SETTINGS,
};

export function App() {
  const s = useShell();
  const browserDrawerOpen = useBrowserDrawerOpen();
  useResolvedDotMatrixDark();
  const [winWidth, setWinWidth] = useState(() =>
    typeof window !== "undefined" ? window.innerWidth : 1160,
  );

  // Radix portals share the same native title bar as the page.
  useLayoutEffect(() => {
    const root = document.documentElement;
    root.dataset.os = s.os;
    return () => {
      delete root.dataset.os;
    };
  }, [s.os]);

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
  const tool = TOOL_PAGES.find((page) => page.tab === tab);
  const folded = Boolean(s.navCollapsed || (!s.navManual && winWidth < 960));
  const inlineModes = s.os === "darwin";
  const workbenchControls = isWorkbenchTab(tab)
    ? {
        modes: (
          <Tabs
            data-testid="wb-mode-tabs"
            aria-label="图片生成模式"
            size="small"
            fullWidth={inlineModes}
            options={WORKBENCH_MODE_OPTIONS}
            value={String(tab)}
            onValueChange={(value) => void goTab(Number(value))}
          />
        ),
        platform: folded ? (
          <Select
            data-testid="wb-platform-select"
            aria-label="出图平台"
            options={PROVIDER_OPTIONS}
            value={s.platform || PROVIDER_OPTIONS[0].value}
            disabled={Boolean(s.running)}
            size="small"
            className={inlineModes ? "app-no-drag w-[104px]" : "w-[120px]"}
            onValueChange={(value) => void selectWorkbenchPlatform(value)}
          />
        ) : null,
      }
    : null;

  return (
    <TooltipProvider>
      <div
        data-testid="app-root"
        className="relative flex h-full w-full flex-row overflow-hidden bg-paper text-ink"
      >
        {tab !== TAB_IMAGE_EDIT && <SidebarRail shell={s} folded={folded} />}

        {/* Right Bento Main Canvas */}
        <main
          className="flex min-h-0 min-w-0 flex-1 flex-col bg-paper"
          data-folded={folded || undefined}
        >
          {workbenchControls && !inlineModes && (
            <PageToolbar
              data-testid="topbar"
              left={
                <>
                  {workbenchControls.modes}
                  {workbenchControls.platform && <div className="h-4 w-px bg-hairline" />}
                  {workbenchControls.platform}
                </>
              }
            />
          )}

          {/* Page Route Slot */}
          <div
            key={isWorkbenchTab(tab) ? "workbench" : String(tab)}
            className="relative flex min-h-0 flex-1 flex-col overflow-hidden"
          >
            {workbenchControls && (
              <>
                {inlineModes && <div className="app-drag-region h-3 shrink-0" />}
                <WorkbenchPage inlineControls={inlineModes ? workbenchControls : undefined} />
              </>
            )}
            {tab === TAB_DEDUP ? <DedupPage /> : null}
            {tab === TAB_BROWSER ? <BrowserPage /> : null}
            {tab === TAB_PROMPTS ? <PromptsPage /> : null}
            {tool && (
              <Suspense fallback={<PageSkeleton page={tool.skeleton} />}>
                <tool.View />
              </Suspense>
            )}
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
