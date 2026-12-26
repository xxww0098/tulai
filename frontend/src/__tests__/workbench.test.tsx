import "@testing-library/jest-dom/vitest";
import { resetAppForTests } from "./resetApp";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import doubaoMark from "@/assets/providers/doubao-avatar.png";
import qwenMark from "@/assets/providers/qwen-color.svg";
import { HoverPreviewHost, clearHoverPreview } from "@/components/HoverPreview";
import { TooltipProvider } from "@/components/ui";
import { DEFAULT_SETTINGS_STATE } from "@/components/settings/SyncedSettingInput";
import { DEFAULT_BROWSER_STATE } from "@/lib/browserRuntime";
import { Browser, Core, ImageEdit, Prompts, Settings, Workbench, events } from "@/lib/ipc";
import { getProviderMeta } from "@/lib/providers";
import { dispatchTopEscape } from "@/lib/shortcuts";
import { WorkbenchPage } from "@/pages/WorkbenchPage";
import {
  TAB_BROWSER,
  TAB_FISSION,
  TAB_GEN,
  TAB_IMAGE_EDIT,
  TAB_PROMPTS,
  TAB_SETTINGS,
  TAB_WASH,
  refreshActiveTabPage,
  refreshTopics,
  useAppStore,
  type AccountLaneDTO,
  type FileDropEvent,
  type ResultTileDTO,
  type SourceItemDTO,
  type WorkbenchStateDTO,
} from "@/store";

let mockMyGoActive = false;
const fileDropListeners = new Set<(ev: FileDropEvent) => void>();

vi.mock("mygo-runtime", async (importOriginal) => {
  const actual = await importOriginal<typeof import("mygo-runtime")>();
  return {
    ...actual,
    isMyGo: () => mockMyGoActive,
    onFileDrop: (cb: (ev: FileDropEvent) => void) => {
      fileDropListeners.add(cb);
      return () => {
        fileDropListeners.delete(cb);
      };
    },
  };
});

function makeSource(overrides: Partial<SourceItemDTO> = {}): SourceItemDTO {
  const idx = overrides.index ?? 0;
  return {
    index: idx,
    path: `/tmp/src-${idx}.png`,
    name: `商品图-${idx + 1}.png`,
    fileUrl: `tulaimedia://localhost/file?t=src${idx}&v=1`,
    washed: false,
    washing: false,
    washOutput: "",
    outputUrl: "",
    selected: true,
    ...overrides,
  };
}

function makeLane(overrides: Partial<AccountLaneDTO> = {}): AccountLaneDTO {
  const id = overrides.id ?? 1;
  return {
    id,
    platform: "豆包",
    title: `豆包账号-${id}`,
    state: "空闲",
    action: "",
    usedToday: 3,
    successToday: 3,
    failedToday: 0,
    cap: 50,
    readyInSec: 0,
    cooldownAt: "",
    coolUntil: 0,
    usagePct: 6,
    usageLabel: "",
    usageErr: "",
    job: { taskIndex: 0, prompt: "", sourceUrl: "", status: "", elapsed: "" },
    hasJob: false,
    disabled: false,
    isRunning: true,
    isLoggedIn: true,
    pending: false,
    pendingOp: "",
    lastError: "",
    creditsSynced: false,
    creditsRemain: -1,
    creditsTotal: 0,
    creditCost: 0,
    creditsResetAt: 0,
    creditsResetLabel: "",
    creditsCycle: "",
    creditsCycleLabel: "",
    memberTier: "",
    memberLabel: "",
    concurrencyLimit: 0,
    concurrencyLabel: "",
    watermarkFree: false,
    usagePercent: -1,
    platformLimited: false,
    limitTips: "",
    resetCardCount: 0,
    creditsSyncedAt: 0,
    creditsSyncedLabel: "",
    ...overrides,
  };
}

function makeTile(overrides: Partial<ResultTileDTO> = {}): ResultTileDTO {
  const idx = overrides.taskIndex ?? 1;
  return {
    key: `tile-${idx}`,
    taskIndex: idx,
    title: `商品-${idx}.png`,
    status: "完成",
    path: `/tmp/out-${idx}.png`,
    fileUrl: `tulaimedia://localhost/file?t=out${idx}&v=2`,
    srcUrl: `tulaimedia://localhost/file?t=in${idx}&v=1`,
    platform: "豆包",
    accountId: 1,
    accountName: "豆包主号",
    elapsed: "8.4s",
    prompt: "",
    rewritten: false,
    reason: "",
    actionText: "",
    actionKey: "",
    canReplace: true,
    canRewash: true,
    rewashCount: 0,
    ...overrides,
  };
}

function makeWorkbench(overrides: Partial<WorkbenchStateDTO> = {}): WorkbenchStateDTO {
  const platform = overrides.platform ?? "豆包";
  const mode = overrides.mode ?? "wash";
  const skipImages = overrides.skipImages ?? false;
  const prompts = overrides.prompts ?? "提取主画，纯白背景";
  const promptChoice = overrides.promptChoice ?? "";
  const promptIsDefault =
    overrides.promptIsDefault ??
    ((mode === "wash" || (mode === "fission" && !skipImages)) &&
      !prompts &&
      (!promptChoice || promptChoice === "选择提示词"));
  const activeId = getProviderMeta(platform).id;
  const enabledProviders: Record<string, boolean> = overrides.enabledProviders ?? {
    doubao: activeId === "doubao",
    qianwen: activeId === "qianwen",
    qwen_intl: activeId === "qwen_intl",
    gemini: activeId === "gemini",
    jimeng: activeId === "jimeng",
  };
  return {
    mode,
    page: TAB_WASH,
    batchMode: 0,
    platform,
    platforms: ["豆包", "千问", "千问国际", "Gemini", "即梦"],
    enabledProviders,
    prompts,
    promptChoice,
    promptOptions: ["电商白底", "极简棚拍"],
    promptTemplates: [],
    promptIsDefault,
    promptSuffix: "高清细节",
    useSuffix: false,
    washStyle: "纯白电商底",
    washStyleOptions: ["纯白电商底", "透明提取"],
    outputPreset: "自动",
    outputPresets: ["自动", "1:1（正方形）", "4:3（标准横）", "3:4（标准竖）", "16:9（宽屏）", "9:16（竖屏）", "3:2（相机横）", "2:3（海报竖）"],
    outputMode: "原比例",
    outputRatio: "",
    outputRatios: ["1:1", "4:3", "3:4", "16:9", "9:16", "3:2", "2:3"],
    outputResolution: "",
    outputResolutions: [],
    outputCapsSource: "default",
    outputCapsSyncedAt: 0,
    outputCapsSyncedLabel: "",
    outputCapsModel: "",
    outputCapsSyncing: false,
    outputAutoLabel: "自动",
    outputSupportsAuto: true,
    sources: [],
    sourcesTotal: 0,
    washedCount: 0,
    selectedSource: 0,
    skipImages: false,
    running: false,
    runPage: TAB_WASH,
    progress: 0,
    progText: "",
    canStart: true,
    startLabel: "开始洗图",
    planMissing: [],
    outputNote: "",
    activeRows: [],
    issueRows: [],
    pendingTiles: [],
    doneTiles: [],
    pendingCount: 0,
    doneCount: 0,
    doneTasks: 0,
    workspaceReadError: "",
    batchRetryKey: "",
    failedCount: 0,
    needsCount: 0,
    activeCount: 0,
    totalCount: 0,
    resultsDoneOpen: true,
    stageTab: 0,
    lanes: [makeLane()],
    laneCollapsed: false,
    concurrencyAuto: true,
    concurrencyMax: 2,
    previewOn: false,
    previewPath: "",
    previewUrl: "",
    galleryOn: false,
    gallerySelected: 0,
    galleryAll: false,
    galleryItems: [],
    structuredOpen: false,
    structuredCount: 0,
    canUndoRewash: false,
    rewashUndoCount: 0,
    repeatCount: 1,
    fissionCount: 4,
    fissionKeepStyle: false,
    imagePromptMode: "unified",
    plannedTasks: 0,
    promptUnitCount: 0,
    templateLocked: false,
    ...overrides,
  };
}

function renderWorkbench(wb: WorkbenchStateDTO) {
  useAppStore.setState({ workbench: wb });
  return render(
    <TooltipProvider>
      <WorkbenchPage />
    </TooltipProvider>,
  );
}

function makeMockCanvas2D(): CanvasRenderingContext2D {
  const noop = () => {};
  const grad = { addColorStop: noop };
  return {
    clearRect: noop,
    fillRect: noop,
    drawImage: noop,
    save: noop,
    restore: noop,
    scale: noop,
    translate: noop,
    rotate: noop,
    setTransform: noop,
    beginPath: noop,
    closePath: noop,
    moveTo: noop,
    lineTo: noop,
    quadraticCurveTo: noop,
    bezierCurveTo: noop,
    arc: noop,
    arcTo: noop,
    ellipse: noop,
    roundRect: noop,
    fill: noop,
    stroke: noop,
    clip: noop,
    createLinearGradient: () => grad,
    globalAlpha: 1,
    fillStyle: "",
    strokeStyle: "",
    lineWidth: 1,
    lineCap: "butt",
    lineJoin: "miter",
  } as unknown as CanvasRenderingContext2D;
}

beforeEach(() => {
  mockMyGoActive = false;
  fileDropListeners.clear();
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockImplementation(
    () => makeMockCanvas2D() as never,
  );
  vi.spyOn(events.tulaiFileDrop, "on").mockImplementation(() => () => {});
  vi.spyOn(events.tulaiTopics, "on").mockImplementation(() => () => {});
  vi.spyOn(Workbench, "setWorkbenchField").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "startTasks").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "stopTasks").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "addWorkbenchSources").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "clearWashedWorkbenchSources").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "clearWorkbenchResults").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "deleteWorkbenchResult").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "clearWorkbenchSources").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "pickWorkbenchFiles").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "pickWorkbenchFolder").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "setPreviewPath").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "setResultsDoneOpen").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "setGalleryOpen").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "setAllGallerySelect").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "toggleGallerySelect").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "removeGallerySourceItem").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "requeueDoneTasks").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "undoRequeueTasks").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "replaceResultImage").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "setPromptPart").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "applyWorkbenchPrompt").mockResolvedValue(undefined);
  vi.spyOn(Workbench, "getWorkbenchState").mockImplementation(async () => {
    return useAppStore.getState().workbench ?? makeWorkbench();
  });
  vi.spyOn(Browser, "browserRowAction").mockResolvedValue(undefined);
  vi.spyOn(Browser, "setPlatformAccountsDisabled").mockResolvedValue(undefined);
  vi.spyOn(Browser, "createBrowser").mockResolvedValue(undefined);
  vi.spyOn(Browser, "openBrowserDrawer").mockResolvedValue(undefined);
  vi.spyOn(ImageEdit, "editOpenPath").mockResolvedValue(undefined);
  vi.spyOn(ImageEdit, "getImageEditState").mockResolvedValue({
    files: [],
    selected: -1,
    pickCount: 0,
    running: false,
  } as never);
  vi.spyOn(Prompts, "setPromptSuffix").mockResolvedValue(undefined);
  vi.spyOn(Settings, "setSettingField").mockResolvedValue(undefined);
  vi.spyOn(Settings, "setProviderSetting").mockResolvedValue(undefined);
  vi.spyOn(Core, "openPath").mockResolvedValue(undefined);
  vi.spyOn(Core, "revealPath").mockResolvedValue(undefined);
  vi.spyOn(Core, "copyText").mockResolvedValue(undefined);
  vi.spyOn(Core, "copyImage").mockResolvedValue(undefined);
  vi.spyOn(Core, "setTab").mockResolvedValue(undefined);
  vi.spyOn(Core, "getShellState").mockImplementation(async () => useAppStore.getState().shell);
});

afterEach(() => {
  cleanup();
  resetAppForTests();
  vi.restoreAllMocks();
});

describe("WorkbenchPage modes, contracts & CJK IME", () => {
  it("renders clean empty Bento fallback outside MyGo runtime and switches modes via shell state, showing skeleton only while loading", () => {
    // Loading state with null workbench renders skeleton
    useAppStore.setState((st) => ({
      workbench: null,
      loadingPages: { ...st.loadingPages, workbench: true },
    }));
    const { rerender } = render(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("wb-skeleton")).toBeInTheDocument();

    // Non-loading null workbench (e.g. standalone preview) falls back cleanly across modes & platforms
    act(() => {
      useAppStore.setState((st) => ({
        workbench: null,
        loadingPages: { ...st.loadingPages, workbench: false },
        shell: { ...st.shell, tab: TAB_WASH, platform: "豆包" },
      }));
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.queryByTestId("wb-skeleton")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-composer")).toBeInTheDocument();
    expect(screen.getByTestId("wb-stage")).toBeInTheDocument();
    expect(screen.getByTestId("lane-table")).toBeInTheDocument();
    expect(screen.getByTestId("wb-result-gallery")).toBeInTheDocument();
    expect(within(screen.getByTestId("wb-config-card")).getByText("提示词")).toBeInTheDocument();
    expect(screen.getByTestId("wb-start-btn")).toHaveTextContent("开始洗图");
    expect(screen.queryByText("豆包 · 账号")).not.toBeInTheDocument();
    expect(screen.getByTestId("lane-platform-icon")).toHaveAttribute("src", doubaoMark);

    // Switching shell tab/platform updates fallback mode & provider cleanly
    act(() => {
      useAppStore.setState((st) => ({
        shell: { ...st.shell, tab: TAB_GEN, platform: "千问" },
      }));
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(within(screen.getByTestId("wb-config-card")).getByText("提示词")).toBeInTheDocument();
    expect(screen.getByTestId("wb-batch-mode-tabs")).toBeInTheDocument();
    expect(screen.getByTestId("wb-start-btn")).toHaveTextContent("开始文生图");
    expect(screen.queryByText("千问 · 账号")).not.toBeInTheDocument();
    expect(screen.getByTestId("lane-platform-icon")).toHaveAttribute("src", qwenMark);

    act(() => {
      useAppStore.setState((st) => ({
        shell: { ...st.shell, tab: TAB_FISSION, platform: "豆包" },
      }));
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(within(screen.getByTestId("wb-config-card")).getByText("提示词")).toBeInTheDocument();
    expect(screen.getByText("跳过参考图直接按提示词裂变")).toBeInTheDocument();
    expect(screen.getByTestId("wb-start-btn")).toHaveTextContent("开始裂变");
  });

  it("renders wash mode controls with compact prompt dropdown + dialog, expanded sources card, CJK IME safety, and omits forbidden chrome", () => {
    renderWorkbench(makeWorkbench({ mode: "wash", prompts: "" }));

    expect(screen.getByTestId("wb-composer")).toBeInTheDocument();
    expect(screen.getByTestId("wb-stage")).toBeInTheDocument();
    expect(screen.getByTestId("wb-wash-style-select")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "默认词" })).not.toBeInTheDocument();
    expect(screen.queryByTestId("wb-prompt-summary")).not.toBeInTheDocument();
    expect(screen.queryByTestId("wb-prompt-toggle")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-output-preset-select")).toBeInTheDocument();
    expect(screen.queryByTestId("wb-output-ratio-select")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-config-card")).toHaveClass("shrink-0");
    expect(screen.getByTestId("wb-sources-card")).toHaveClass("min-h-[212px]", "flex-1");
    expect(screen.queryByTestId("wb-prompt-editor")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-prompt-template-btn")).toHaveTextContent("默认洗图词");
    expect(screen.getByTestId("wb-prompt-edit-btn")).toHaveTextContent("编辑");
    expect(
      screen.getByTestId("wb-output-preset-select").compareDocumentPosition(
        screen.getByTestId("wb-prompt-template-btn"),
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(screen.getByTestId("wb-import-files")).toHaveTextContent("图片");
    expect(screen.getByTestId("wb-import-folder")).toHaveTextContent("文件夹");
    expect(screen.getByTestId("wb-start-btn")).toBeInTheDocument();

    fireEvent.click(screen.getByTestId("wb-import-files"));
    expect(Workbench.pickWorkbenchFiles).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByTestId("wb-import-folder"));
    expect(Workbench.pickWorkbenchFolder).toHaveBeenCalledTimes(1);

    // Forbidden chrome must NEVER appear on Workbench
    for (const forbidden of [
      "page-title",
      "topbar-platform-badge",
      "wb-platform-tabs",
      "wb-history-btn",
      "wb-progress-bar",
      "wb-conveyor-track",
      "wb-staging-queue",
      "topbar-pool-summary",
      "topbar-running-badge",
    ]) {
      expect(screen.queryByTestId(forbidden)).not.toBeInTheDocument();
    }

    // Open quick view/edit dialog; verify CJK IME composition defers commit until compositionEnd
    fireEvent.click(screen.getByTestId("wb-prompt-edit-btn"));
    expect(screen.getByTestId("wb-prompt-dialog")).toBeInTheDocument();
    const editor = screen.getByTestId("wb-prompt-editor") as HTMLTextAreaElement;
    expect(editor).toBeInTheDocument();

    fireEvent.compositionStart(editor);
    fireEvent.change(editor, { target: { value: "纯白baidi" } });
    expect(Workbench.setWorkbenchField).not.toHaveBeenCalledWith("prompts", "纯白baidi");

    fireEvent.compositionEnd(editor, { target: { value: "纯白白底电商图" } });
    expect(Workbench.setWorkbenchField).toHaveBeenCalledWith("prompts", "纯白白底电商图");

    fireEvent.click(screen.getByTestId("wb-prompt-dialog-done-btn"));
    expect(screen.queryByTestId("wb-prompt-dialog")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-prompt-template-btn")).toHaveTextContent("纯白白底电商图");

    // The result area animates immediately, before IPC publishes the new queue.
    fireEvent.click(screen.getByTestId("wb-start-btn"));
    expect(Workbench.startTasks).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("wb-starting-animation").querySelector("canvas")).toBeInTheDocument();
  });

  it("disables start button without rendering a blocked warning banner when not ready", () => {
    renderWorkbench(
      makeWorkbench({
        mode: "wash",
        running: false,
        canStart: false,
      }),
    );

    const startBtn = screen.getByTestId("wb-start-btn");
    const actionCard = screen.getByTestId("wb-action-card");
    expect(startBtn).toBeDisabled();
    expect(startBtn).toHaveAccessibleDescription("请先添加要洗的图片");
    expect(startBtn).toHaveTextContent("开始洗图");
    expect(actionCard).toContainElement(startBtn);
    expect(screen.queryByTestId("wb-start-blocked-hint")).not.toBeInTheDocument();
  });

  it("renders free and fission mode controls and switches start/stop button", () => {
    const { rerender } = renderWorkbench(
      makeWorkbench({
        mode: "free",
        structuredCount: 2,
        running: true,
      }),
    );

    expect(within(screen.getByTestId("wb-config-card")).getByText("提示词")).toBeInTheDocument();
    expect(screen.getByText("结构化 (2)")).toBeInTheDocument();
    expect(screen.getByTestId("wb-prompt-template-btn")).toBeInTheDocument();
    expect(screen.getByTestId("wb-batch-mode-tabs")).toBeInTheDocument();
    expect(screen.getByTestId("wb-config-card")).toHaveClass("flex-1");
    expect(screen.getByTestId("wb-prompt-editor")).toHaveClass("flex-1", "min-h-[112px]");
    // 文生图模式隐藏参考素材卡以释放提示词编辑空间
    expect(screen.queryByTestId("wb-sources-card")).not.toBeInTheDocument();
    expect(screen.queryByTestId("wb-suffix-input")).not.toBeInTheDocument();
    expect(
      screen.getByTestId("wb-batch-mode-tabs").compareDocumentPosition(
        screen.getByTestId("wb-prompt-editor"),
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      screen.getByTestId("wb-output-preset-select").compareDocumentPosition(
        screen.getByTestId("wb-prompt-editor"),
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      screen.getByTestId("wb-structured-btn").compareDocumentPosition(
        screen.getByTestId("wb-prompt-editor"),
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(screen.getByTestId("wb-stop-btn")).toBeInTheDocument();
    expect(screen.queryByTestId("wb-start-btn")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-output-preset-select")).toBeDisabled();
    expect(screen.getByTestId("wb-prompt-template-btn")).toBeDisabled();
    expect(screen.getByTestId("wb-prompt-edit-btn")).toBeEnabled();

    // Switching batch mode to 图生图 sends "1"
    fireEvent.click(within(screen.getByTestId("wb-batch-mode-tabs")).getByRole("tab", { name: /图生图/ }));
    expect(Workbench.setWorkbenchField).toHaveBeenCalledWith("batchMode", "1");

    fireEvent.click(screen.getByTestId("wb-stop-btn"));
    expect(Workbench.stopTasks).toHaveBeenCalledTimes(1);

    // Enable suffix reveals inline input; no custom output size inputs exist;
    // switching to 图生图 (batchMode=1) compacts config card and expands the reference images card
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "free",
          batchMode: 1,
          useSuffix: true,
          running: false,
          outputPreset: "16:9（宽屏）",
          outputPresets: ["原比例", "1:1（正方形）", "16:9（宽屏）"],
          outputMode: "宽高比",
          outputRatio: "16:9",
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("wb-config-card")).toHaveClass("shrink-0");
    expect(screen.getByTestId("wb-sources-card")).toHaveClass("min-h-[212px]", "flex-1");
    expect(screen.queryByTestId("wb-prompt-editor")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-suffix-input")).toBeInTheDocument();
    expect(screen.queryByTestId("wb-output-custom-row")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-output-preset-select")).not.toBeDisabled();
    expect(
      screen.getByTestId("wb-suffix-input").compareDocumentPosition(
        screen.getByTestId("wb-prompt-template-btn"),
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();

    // Switch to fission mode
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({ mode: "fission", running: false, prompts: "", sources: [], sourcesTotal: 0 }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );

    expect(within(screen.getByTestId("wb-config-card")).getByText("提示词")).toBeInTheDocument();
    expect(screen.getByTestId("wb-prompt-template-btn")).toHaveTextContent("默认裂变词");
    expect(screen.queryByRole("button", { name: "默认词" })).not.toBeInTheDocument();
    expect(screen.getByText("跳过参考图直接按提示词裂变")).toBeInTheDocument();
    expect(screen.getByTestId("wb-config-card")).toHaveClass("shrink-0");
    expect(screen.queryByTestId("wb-prompt-editor")).not.toBeInTheDocument();
    expect(
      screen.getByTestId("wb-output-preset-select").compareDocumentPosition(
        screen.getByTestId("wb-prompt-template-btn"),
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      screen.getByRole("switch", { name: "跳过参考图直接按提示词裂变" }).compareDocumentPosition(
        screen.getByTestId("wb-prompt-template-btn"),
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(screen.getByTestId("wb-sources-card")).toHaveClass("min-h-[212px]", "flex-1");
    expect(screen.getByTestId("wb-import-files")).toHaveTextContent("图片");
    expect(screen.queryByTestId("wb-import-folder")).not.toBeInTheDocument();
    expect(screen.getByText("选择或拖入一张主图")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("wb-prompt-edit-btn"));
    expect(screen.getByTestId("wb-prompt-dialog")).toBeInTheDocument();
    expect(screen.getByTestId("wb-prompt-editor")).toBeInTheDocument();
  });

  it("renders prompt template dropdown in wash, free, and fission modes (including skipImages) and applies built-in or user templates", async () => {
    const washTemplates = [
      { id: "doubao_wash", label: "洗图", kindLbl: "洗图", builtin: true, matched: true },
      { id: "u1", label: "电商纯白洗图", kindLbl: "洗图", builtin: false, matched: true },
      { id: "u2", label: "赛博生图词", kindLbl: "生图", builtin: false, matched: false },
    ];
    const { rerender } = renderWorkbench(
      makeWorkbench({
        mode: "wash",
        prompts: "",
        promptChoice: "选择提示词",
        promptOptions: ["选择提示词", "洗图", "电商纯白洗图"],
        promptTemplates: washTemplates,
      }),
    );

    const washTplBtn = screen.getByTestId("wb-prompt-template-btn");
    expect(washTplBtn).toHaveTextContent("默认洗图词");
    fireEvent.keyDown(washTplBtn, { key: "Enter" });
    expect(await screen.findByText("恢复默认洗图词")).toBeInTheDocument();
    expect(screen.getByText("默认词")).toBeInTheDocument();
    expect(screen.getByText("洗图")).toBeInTheDocument();
    expect(screen.getByText("内置")).toBeInTheDocument();
    expect(screen.getByText("其他分类")).toBeInTheDocument();
    expect(screen.getByText("赛博生图词")).toBeInTheDocument();
    fireEvent.click(screen.getByText("洗图"));
    expect(Workbench.applyWorkbenchPrompt).toHaveBeenCalledWith("洗图");

    fireEvent.keyDown(washTplBtn, { key: "Enter" });
    fireEvent.click(await screen.findByText("恢复默认洗图词"));
    expect(Workbench.applyWorkbenchPrompt).toHaveBeenCalledWith("选择提示词");

    // Fission mode (with skipImages=false) puts 默认词 inside the template dropdown
    vi.mocked(Workbench.applyWorkbenchPrompt).mockClear();
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "fission",
          skipImages: false,
          promptChoice: "四视角裂变",
          promptOptions: ["选择提示词", "四视角裂变"],
          promptTemplates: [
            { id: "u3", label: "四视角裂变", kindLbl: "裂变", builtin: false, matched: true },
          ],
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );

    const fissionDefaultBtn = screen.getByTestId("wb-prompt-template-btn");
    fireEvent.keyDown(fissionDefaultBtn, { key: "Enter" });
    expect(await screen.findByText("恢复默认裂变词")).toBeInTheDocument();
    expect(screen.getByText("默认词")).toBeInTheDocument();
    fireEvent.click(screen.getByText("恢复默认裂变词"));
    expect(Workbench.applyWorkbenchPrompt).toHaveBeenCalledWith("选择提示词");

    // Fission mode (even with skipImages=true) keeps template button and omits mother-image reset label
    vi.mocked(Workbench.applyWorkbenchPrompt).mockClear();
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "fission",
          skipImages: true,
          promptChoice: "四视角裂变",
          promptOptions: ["选择提示词", "四视角裂变"],
          promptTemplates: [
            { id: "u3", label: "四视角裂变", kindLbl: "裂变", builtin: false, matched: true },
          ],
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );

    const fissionTplBtn = screen.getByTestId("wb-prompt-template-btn");
    expect(fissionTplBtn).toHaveTextContent("四视角裂变");
    fireEvent.keyDown(fissionTplBtn, { key: "Enter" });
    expect(await screen.findByText("自由输入")).toBeInTheDocument();
    expect(screen.queryByText("恢复默认裂变词")).not.toBeInTheDocument();
    fireEvent.click(screen.getByText("管理提示词模板"));
    expect(useAppStore.getState().shell.tab).toBe(TAB_PROMPTS);

    // Empty skipImages fission mode shows placeholder hint in dropdown trigger
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "fission",
          skipImages: true,
          prompts: "",
          promptChoice: "选择提示词",
          promptTemplates: [],
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("wb-prompt-template-btn")).toHaveTextContent("选择模板或输入提示词");
  });
});

describe("Workbench sources, thumbnails, washed bar & native file drop", () => {
  it("renders thumbnail URLs (&w=360), washed bar clear action, and ingests dropped OS paths", () => {
    mockMyGoActive = true;
    vi.spyOn(events.tulaiFileDrop, "on").mockImplementation(() => () => {});

    renderWorkbench(
      makeWorkbench({
        mode: "wash",
        sources: [
          makeSource({ index: 0, washed: true }),
          makeSource({ index: 1, washed: false }),
        ],
        sourcesTotal: 2,
        washedCount: 1,
      }),
    );

    const thumb = screen.getByTestId("wb-source-thumb-0") as HTMLImageElement;
    expect(thumb.src).toContain("w=360");

    vi.spyOn(Workbench, "selectWorkbenchSource").mockResolvedValue(undefined);
    const preview = within(screen.getByTestId("wb-source-preview"));
    expect(preview.getByRole("img")).toHaveAttribute("src", expect.stringContaining("w=1200"));
    expect(preview.getByRole("button", { name: "上一张素材" })).toBeDisabled();
    fireEvent.click(preview.getByRole("button", { name: "下一张素材" }));
    expect(Workbench.selectWorkbenchSource).toHaveBeenCalledWith(1);
    fireEvent.error(preview.getByRole("img"));
    expect(preview.getByRole("status")).toHaveTextContent("无法预览，请检查原文件");

    expect(screen.getByTestId("wb-washed-bar")).toHaveTextContent("已洗 1 / 2");
    fireEvent.click(screen.getByTestId("wb-clear-washed-btn"));
    expect(Workbench.clearWashedWorkbenchSources).toHaveBeenCalledTimes(1);

    // Simulate OS native file drop via mygo-runtime callback
    act(() => {
      for (const cb of fileDropListeners) {
        cb({ paths: ["/Users/demo/a.png", "/Users/demo/folder"], x: 200, y: 200 });
      }
    });
    expect(Workbench.addWorkbenchSources).toHaveBeenCalledWith([
      "/Users/demo/a.png",
      "/Users/demo/folder",
    ]);
  });

  it("opens the gallery instead of showing the wrong image beyond the source slice", () => {
    renderWorkbench(
      makeWorkbench({
        mode: "wash",
        selectedSource: 25,
        sources: [makeSource({ index: 0 })],
        sourcesTotal: 30,
      }),
    );
    expect(screen.queryByTestId("wb-source-preview")).not.toBeInTheDocument();
    const sources = within(screen.getByTestId("wb-sources-card"));
    fireEvent.click(sources.getByRole("button", { name: "管理全部 30 张素材" }));
    expect(Workbench.setGalleryOpen).toHaveBeenCalledWith(true);
    vi.mocked(Workbench.setGalleryOpen).mockClear();
    fireEvent.click(screen.getByRole("button", { name: "查看全部素材" }));
    expect(Workbench.setGalleryOpen).toHaveBeenCalledWith(true);
  });
});

describe("AccountLanes", () => {
  it("hides Fingerprint badge and renders toggle switches, enable/disable all, and collapsed pills", () => {
    const lanes = [
      makeLane({ id: 1, title: "豆包主号", disabled: false }),
      makeLane({
        id: 2,
        title: "豆包副号",
        disabled: true,
        state: "验证码",
      }),
    ];
    const { rerender } = renderWorkbench(makeWorkbench({ lanes, laneCollapsed: false }));

    expect(screen.getByTestId("lane-table")).toBeInTheDocument();
    expect(screen.getByTestId("lane-table-header")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "新建账号" })).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-account-list")).toBeInTheDocument();
    expect(screen.getByTestId("lane-toggle-1")).toBeInTheDocument();
    expect(screen.getByTestId("lane-toggle-2")).toBeInTheDocument();
    expect(screen.queryByText("Fingerprint")).not.toBeInTheDocument();

    const viewBtn = screen.getByTestId("browser-view-btn-1");
    expect(screen.getByTestId("lane-actions-1")).toContainElement(viewBtn);
    expect(viewBtn).toHaveTextContent("");
    expect(screen.queryByText("可视")).not.toBeInTheDocument();
    fireEvent.click(viewBtn);
    expect(Browser.openBrowserDrawer).toHaveBeenCalledWith(1);

    fireEvent.click(screen.getByTestId("lanes-enable-all"));
    expect(Browser.setPlatformAccountsDisabled).toHaveBeenCalledWith("豆包", false);

    fireEvent.click(screen.getByTestId("lanes-disable-all"));
    expect(Browser.setPlatformAccountsDisabled).toHaveBeenCalledWith("豆包", true);

    fireEvent.click(screen.getByRole("button", { name: "去验证" }));
    expect(Browser.openBrowserDrawer).toHaveBeenCalledWith(2);

    // Collapsed mode (<= 4 renders inline inside header)
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          lanes,
          laneCollapsed: true,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    const header = screen.getByTestId("lane-table-header");
    expect(within(header).getByTestId("lane-pill-1")).toBeInTheDocument();
    expect(header).toHaveTextContent("待验证 1");
    const verifyPill = within(header).getByTestId("lane-pill-2");
    expect(verifyPill).toHaveTextContent("去验证");
    vi.mocked(Browser.openBrowserDrawer).mockClear();
    vi.mocked(Browser.browserRowAction).mockClear();
    fireEvent.click(verifyPill);
    expect(Browser.openBrowserDrawer).toHaveBeenCalledWith(2);
    expect(Browser.browserRowAction).not.toHaveBeenCalled();

    // Expanded mode does not render shared-exit hint on workbench
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          lanes,
          laneCollapsed: false,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.queryByTestId("lanes-shared-exit-hint")).not.toBeInTheDocument();

    // Empty lanes redirects to 账号池 instead of creating inline
    act(() => {
      useAppStore.setState({ workbench: makeWorkbench({ lanes: [], laneCollapsed: false }) });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    const goPoolBtn = screen.getByTestId("lanes-go-pool-btn");
    expect(goPoolBtn).toHaveTextContent("前往账号池添加");
    fireEvent.click(goPoolBtn);
    expect(useAppStore.getState().shell.tab).toBe(TAB_BROWSER);
  });

  it("toggles account action between 打开, 打开中, 关闭, and 关闭中 (including unlogged running accounts)", () => {
    const lanes = [
      makeLane({ id: 1, title: "未开号", isRunning: false, isLoggedIn: true }),
      makeLane({ id: 2, title: "已开号", isRunning: true, isLoggedIn: true }),
      makeLane({ id: 3, title: "未登录已开", isRunning: true, isLoggedIn: false, state: "需要登录" }),
      makeLane({ id: 4, title: "启动中号", isRunning: false, pending: true, pendingOp: "starting" }),
      makeLane({ id: 5, title: "关闭中号", isRunning: true, pending: true, pendingOp: "stopping" }),
    ];
    renderWorkbench(makeWorkbench({ lanes, laneCollapsed: false, running: false }));

    const openBtn = within(screen.getByTestId("lane-actions-1")).getByRole("button", { name: "打开" });
    fireEvent.click(openBtn);
    expect(Browser.browserRowAction).toHaveBeenCalledWith(1, "launch");

    const closeBtn = within(screen.getByTestId("lane-actions-2")).getByRole("button", { name: "关闭" });
    fireEvent.click(closeBtn);
    expect(Browser.browserRowAction).toHaveBeenCalledWith(2, "stop");

    const unloggedCloseBtn = within(screen.getByTestId("lane-actions-3")).getByRole("button", {
      name: "关闭",
    });
    fireEvent.click(unloggedCloseBtn);
    expect(Browser.browserRowAction).toHaveBeenCalledWith(3, "stop");

    expect(
      within(screen.getByTestId("lane-actions-4")).getByRole("button", { name: "打开中" }),
    ).toBeDisabled();
    expect(
      within(screen.getByTestId("lane-actions-5")).getByRole("button", { name: "关闭中" }),
    ).toBeDisabled();
  });

  it("toggles independent Doubao/Qwen auto-concurrency and adjusts per-platform max inside lane header", () => {
    useAppStore.setState({ settings: { ...DEFAULT_SETTINGS_STATE, providers: {} } });
    renderWorkbench(
      makeWorkbench({
        platform: "豆包",
        lanes: [makeLane({ id: 1, title: "豆包主号" }), makeLane({ id: 2, title: "豆包副号" })],
        concurrencyAuto: true,
        concurrencyMax: 2,
      }),
    );

    const header = screen.getByTestId("lane-table-header");
    const ctrl = within(header).getByTestId("lanes-concurrency-control");
    const toggle = within(ctrl).getByTestId("lanes-concurrency-switch");
    expect(toggle).toHaveAttribute("aria-checked", "true");
    expect(within(ctrl).getByTestId("lanes-concurrency-max")).toHaveTextContent("2");
    expect(within(ctrl).getByTestId("lanes-concurrency-dec")).toBeDisabled();
    expect(within(ctrl).getByTestId("lanes-concurrency-inc")).not.toBeDisabled();

    // Doubao increment 2 -> 3 -> 4 uses provider-scoped IPC
    fireEvent.click(within(ctrl).getByTestId("lanes-concurrency-inc"));
    expect(Settings.setProviderSetting).toHaveBeenCalledWith("doubao", "concurrencyMax", "3");
    expect(useAppStore.getState().settings?.providers.doubao).toEqual({
      concurrencyAuto: true, concurrencyMax: 3, dailyCap: 0,
    });
    expect(within(ctrl).getByTestId("lanes-concurrency-max")).toHaveTextContent("3");
    expect(within(ctrl).getByTestId("lanes-concurrency-dec")).not.toBeDisabled();

    fireEvent.click(within(ctrl).getByTestId("lanes-concurrency-inc"));
    expect(Settings.setProviderSetting).toHaveBeenCalledWith("doubao", "concurrencyMax", "4");
    expect(within(ctrl).getByTestId("lanes-concurrency-max")).toHaveTextContent("4");

    // Decrement 4 -> 3
    fireEvent.click(within(ctrl).getByTestId("lanes-concurrency-dec"));
    expect(Settings.setProviderSetting).toHaveBeenCalledWith("doubao", "concurrencyMax", "3");
    expect(within(ctrl).getByTestId("lanes-concurrency-max")).toHaveTextContent("3");

    // Upper bound 8 disables increment
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({ platform: "豆包", concurrencyAuto: true, concurrencyMax: 8 }),
      });
    });
    expect(within(ctrl).getByTestId("lanes-concurrency-max")).toHaveTextContent("8");
    expect(within(ctrl).getByTestId("lanes-concurrency-inc")).toBeDisabled();

    // Turning off Doubao auto-concurrency hides stepper and persists Doubao setting
    fireEvent.click(toggle);
    expect(Settings.setProviderSetting).toHaveBeenCalledWith("doubao", "concurrencyAuto", "false");
    expect(toggle).toHaveAttribute("aria-checked", "false");
    expect(within(ctrl).queryByTestId("lanes-concurrency-stepper")).not.toBeInTheDocument();

    // Turning back on restores stepper and persists Doubao setting
    fireEvent.click(toggle);
    expect(Settings.setProviderSetting).toHaveBeenCalledWith("doubao", "concurrencyAuto", "true");
    expect(toggle).toHaveAttribute("aria-checked", "true");
    expect(within(ctrl).getByTestId("lanes-concurrency-stepper")).toBeInTheDocument();

    // Switch to Qwen: writes independent Qwen-scoped settings
    vi.mocked(Settings.setProviderSetting).mockClear();
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          platform: "千问",
          lanes: [makeLane({ id: 9, platform: "千问", title: "千问主号" })],
          concurrencyAuto: false,
          concurrencyMax: 3,
        }),
      });
    });
    expect(toggle).toHaveAttribute("aria-checked", "false");
    expect(within(ctrl).queryByTestId("lanes-concurrency-stepper")).not.toBeInTheDocument();

    fireEvent.click(toggle);
    expect(Settings.setProviderSetting).toHaveBeenCalledWith("qianwen", "concurrencyAuto", "true");
    expect(within(ctrl).getByTestId("lanes-concurrency-max")).toHaveTextContent("3");

    fireEvent.click(within(ctrl).getByTestId("lanes-concurrency-inc"));
    expect(Settings.setProviderSetting).toHaveBeenCalledWith("qianwen", "concurrencyMax", "4");
    expect(within(ctrl).getByTestId("lanes-concurrency-max")).toHaveTextContent("4");
  });

  it("distinguishes working, idle, cooldown, disabled and verification states in account rows", () => {
    const lanes = [
      makeLane({ id: 1, title: "工位工作", state: "出图中" }),
      makeLane({ id: 2, title: "工位空闲", state: "空闲", readyInSec: 5 }),
      makeLane({ id: 3, title: "工位冷却", state: "冷却中", cooldownAt: "12:30" }),
      makeLane({ id: 4, title: "工位停用", state: "已禁用", disabled: true }),
      makeLane({ id: 5, title: "工位验证", state: "验证码" }),
    ];
    renderWorkbench(makeWorkbench({ lanes, laneCollapsed: false }));

    const list = screen.getByTestId("wb-account-list");
    expect(within(list).getByText("出图中")).toHaveClass("text-accent");
    expect(within(list).getAllByText("空闲")).toHaveLength(1);
    expect(within(list).getByText("冷却中")).toHaveClass("text-status-warn");
    expect(within(list).getByText("12:30")).toBeInTheDocument();
    expect(within(list).getByText("已停用")).toBeInTheDocument();
    expect(within(list).getByText("验证码")).toHaveClass("text-status-warn");
  });

  it("requires confirmation before deleting a workbench account", () => {
    renderWorkbench(makeWorkbench({ lanes: [makeLane({ id: 34, title: "测试账号" })] }));
    const menu = screen.getByTestId("lane-more-34");
    fireEvent.keyDown(menu, { key: "Enter" });
    fireEvent.click(screen.getByRole("menuitem", { name: "删除账号" }));
    expect(screen.getByTestId("browser-delete-dialog")).toHaveTextContent("测试账号");
    expect(Browser.browserRowAction).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "取消" }));
    expect(Browser.browserRowAction).not.toHaveBeenCalled();
    fireEvent.keyDown(menu, { key: "Enter" });
    fireEvent.click(screen.getByRole("menuitem", { name: "删除账号" }));
    fireEvent.click(screen.getByTestId("browser-delete-confirm-btn"));
    expect(Browser.browserRowAction).toHaveBeenCalledWith(34, "delete");
  });

  it("renders hairline-divided table rows without inner rounded rectangles", () => {
    const lanes = [
      makeLane({ id: 1, title: "1", state: "空闲" }),
      makeLane({ id: 2, title: "2", state: "空闲" }),
    ];
    renderWorkbench(makeWorkbench({ lanes, laneCollapsed: false }));

    const list = screen.getByTestId("wb-account-list");
    expect(within(list).getByTestId("lane-columns-header")).toHaveTextContent("账号");
    expect(within(list).getByTestId("lane-columns-header")).toHaveTextContent("状态");
    expect(within(list).getByTestId("lane-columns-header")).toHaveTextContent("今日用量");
    expect(within(list).getByTestId("lane-columns-header")).toHaveTextContent("操作");

    const row1 = within(list).getByTestId("lane-row-1");
    const row2 = within(list).getByTestId("lane-row-2");
    expect(row1).toHaveClass("border-b", "border-divider");
    expect(row1).not.toHaveClass("rounded-[12px]");
    expect(row2).not.toHaveClass("border-b");
    expect(row2).not.toHaveClass("rounded-[12px]");
  });

  it("displays Qwen credits, refresh time, membership, concurrency cap, and sync triggers in lanes and collapsed pills", () => {
    const syncQwenSpy = vi.spyOn(Browser, "syncQwenStatus").mockResolvedValue(undefined);
    const lanes = [
      makeLane({
        id: 11,
        platform: "千问",
        title: "千问主号",
        creditsSynced: true,
        creditsRemain: 31,
        creditsTotal: 40,
        creditCost: 1,
        creditsResetAt: 1795795199,
        creditsResetLabel: "今日 23:59 刷新",
        creditsCycle: "daily",
        creditsCycleLabel: "每日刷新",
        memberTier: "free",
        memberLabel: "免费套餐",
        concurrencyLimit: 6,
        concurrencyLabel: "单号≤6(建议2)",
        usagePct: 23,
        usageLabel: "余 31/40 积分",
      }),
      makeLane({
        id: 12,
        platform: "千问",
        title: "千问会员号",
        creditsSynced: true,
        creditsRemain: 760,
        creditsTotal: 800,
        creditCost: 1,
        creditsResetLabel: "12-27 23:59 到期",
        creditsCycle: "monthly",
        creditsCycleLabel: "会员月度",
        memberTier: "vip",
        memberLabel: "标准会员",
        concurrencyLimit: -1,
        concurrencyLabel: "不限并发",
        watermarkFree: true,
        usagePct: 5,
        usageLabel: "余 760/800 积分",
      }),
    ];

    const { rerender } = renderWorkbench(
      makeWorkbench({
        platform: "千问",
        lanes,
        laneCollapsed: false,
        concurrencyAuto: true,
        concurrencyMax: 3,
      }),
    );

    expect(screen.getByTestId("lanes-qwen-summary")).toHaveTextContent("余 791/840 积分 今日 23:59 刷新");
    expect(screen.getByTestId("lane-qwen-credits-11")).toHaveTextContent("余 31 / 40 积分");
    expect(screen.getByTestId("lane-qwen-meta-11")).toHaveTextContent("今日 23:59 刷新 1分/张 单号≤6(建议2)");
    expect(screen.getByTestId("lane-qwen-credits-12")).toHaveTextContent("余 760 / 800 积分");
    expect(screen.getByTestId("lane-qwen-meta-12")).toHaveTextContent("12-27 23:59 到期 1分/张 不限并发 去水印");

    expect(screen.getByTestId("lanes-sync-qwen-btn")).toHaveTextContent("同步");
    fireEvent.click(screen.getByTestId("lanes-sync-qwen-btn"));
    expect(syncQwenSpy).toHaveBeenCalledWith([11, 12]);

    fireEvent.click(screen.getByTestId("lane-sync-qwen-11"));
    expect(syncQwenSpy).toHaveBeenCalledWith([11]);

    // Collapsed mode shows compact credits in pills
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          platform: "千问",
          lanes,
          laneCollapsed: true,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("lane-pill-11")).toHaveTextContent("31分");
    expect(screen.getByTestId("lane-pill-12")).toHaveTextContent("760分");
  });

  it("displays Gemini remaining quota, reset time, subscription tier, and sync triggers in lanes and collapsed pills", () => {
    const syncGeminiSpy = vi.spyOn(Browser, "syncGeminiStatus").mockResolvedValue(undefined);
    const lanes = [
      makeLane({
        id: 21,
        platform: "Gemini",
        title: "Alice Wang",
        creditsSynced: true,
        creditsRemain: 85,
        creditsTotal: 100,
        creditsResetAt: 1795771800,
        creditsResetLabel: "今日 17:30 刷新",
        creditsCycle: "5h",
        creditsCycleLabel: "5小时窗口",
        memberTier: "pro",
        memberLabel: "AI Pro",
        usagePct: 15,
        usageLabel: "余 85%",
      }),
      makeLane({
        id: 22,
        platform: "Gemini",
        title: "bob@gmail.com",
        creditsSynced: true,
        creditsRemain: 0,
        creditsTotal: 100,
        creditsResetAt: 1796241060,
        creditsResetLabel: "12-03 03:51 刷新",
        creditsCycle: "weekly",
        creditsCycleLabel: "每周上限",
        memberTier: "free",
        memberLabel: "免费版",
        usagePct: 100,
        usageLabel: "剩余 0% · 已耗尽",
      }),
    ];

    const { rerender } = renderWorkbench(
      makeWorkbench({
        platform: "Gemini",
        lanes,
        laneCollapsed: false,
        concurrencyAuto: true,
        concurrencyMax: 3,
      }),
    );

    expect(screen.getByTestId("lanes-gemini-summary")).toHaveTextContent("均余 43% 今日 17:30 刷新");
    expect(screen.getByTestId("lane-gemini-quota-21")).toHaveTextContent("余 85%");
    expect(screen.getByTestId("lane-gemini-meta-21")).toHaveTextContent("5小时窗口 今日 17:30 刷新");
    expect(screen.getByTestId("lane-gemini-quota-22")).toHaveTextContent("剩余 0% 已耗尽");
    expect(screen.getByTestId("lane-gemini-meta-22")).toHaveTextContent("每周上限 12-03 03:51 刷新");

    expect(screen.getByTestId("lanes-sync-gemini-btn")).toHaveTextContent("同步");
    fireEvent.click(screen.getByTestId("lanes-sync-gemini-btn"));
    expect(syncGeminiSpy).toHaveBeenCalledWith([21, 22]);

    fireEvent.click(screen.getByTestId("lane-sync-gemini-21"));
    expect(syncGeminiSpy).toHaveBeenCalledWith([21]);

    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          platform: "Gemini",
          lanes,
          laneCollapsed: true,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("lane-pill-21")).toHaveTextContent("85%");
    expect(screen.getByTestId("lane-pill-22")).toHaveTextContent("0%");

    // 同步中时，头部同步按钮、顶部状态胶囊与行内说明应实时切到同步中状态
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          platform: "Gemini",
          laneCollapsed: false,
          lanes: [
            makeLane({
              id: 21,
              platform: "Gemini",
              title: "Kodram Dritken",
              pending: true,
              pendingOp: "syncing_status",
              creditsSynced: true,
              creditsRemain: 99,
              creditsTotal: 100,
              creditsResetAt: 1795763604,
              creditsResetLabel: "已到期 · 待同步刷新",
              creditsCycle: "5h",
              creditsCycleLabel: "5小时窗口",
              memberTier: "ultra",
              memberLabel: "AI Ultra",
              usagePct: 1,
              usageLabel: "余 99%",
            }),
          ],
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("lanes-sync-gemini-btn")).toHaveTextContent("同步中");
    expect(screen.getByTestId("lanes-sync-gemini-btn")).toBeDisabled();
    expect(screen.getByTestId("lanes-gemini-summary")).toHaveTextContent("余 99% 同步中…");
    expect(screen.getByTestId("lane-gemini-meta-21")).toHaveTextContent("正在同步最新状态…");
  });

  it("displays Doubao subscription, window usage, rate-limit status, and sync triggers in lanes and collapsed pills", () => {
    const syncAccountSpy = vi.spyOn(Browser, "syncAccountStatus").mockResolvedValue(undefined);
    const lanes = [
      makeLane({
        id: 31,
        platform: "豆包",
        title: "猪大派",
        usedToday: 4,
        creditsSynced: true,
        creditsRemain: -1,
        creditsTotal: 0,
        memberTier: "free",
        memberLabel: "免费体验",
        usagePercent: 24,
        platformLimited: false,
        resetCardCount: 2,
        usagePct: 24,
        usageLabel: "窗口已用 24%",
      }),
      makeLane({
        id: 32,
        platform: "豆包",
        title: "豆包副号",
        usedToday: 12,
        creditsSynced: true,
        creditsRemain: -1,
        creditsTotal: 0,
        creditsResetAt: 1795795200,
        creditsResetLabel: "预计 15:00 恢复",
        memberTier: "free",
        memberLabel: "免费体验",
        usagePercent: 100,
        platformLimited: true,
        limitTips: "今日额度已达上限",
        resetCardCount: 0,
        usagePct: 100,
        usageLabel: "已触发限额",
      }),
    ];

    const { rerender } = renderWorkbench(
      makeWorkbench({
        platform: "豆包",
        lanes,
        laneCollapsed: false,
        concurrencyAuto: true,
        concurrencyMax: 3,
      }),
    );

    expect(screen.getByTestId("lanes-doubao-summary")).toHaveTextContent("已限额 1 个 预计 15:00 恢复");
    expect(screen.getByTestId("lane-doubao-status-31")).toHaveTextContent("窗口已用 24%");
    expect(screen.getByTestId("lane-doubao-meta-31")).toHaveTextContent("重置卡 2 张 今日 4 次");
    expect(screen.getByTestId("lane-doubao-status-32")).toHaveTextContent("已触发限额");
    expect(screen.getByTestId("lane-doubao-meta-32")).toHaveTextContent("预计 15:00 恢复 今日 12 次");

    expect(screen.getByTestId("lanes-sync-doubao-btn")).toHaveTextContent("同步");
    fireEvent.click(screen.getByTestId("lanes-sync-doubao-btn"));
    expect(syncAccountSpy).toHaveBeenCalledWith([31, 32]);

    fireEvent.click(screen.getByTestId("lane-sync-doubao-31"));
    expect(syncAccountSpy).toHaveBeenCalledWith([31]);

    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          platform: "豆包",
          lanes,
          laneCollapsed: true,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("lane-pill-31")).toHaveTextContent("已用24%");
    expect(screen.getByTestId("lane-pill-32")).toHaveTextContent("限额");
  });
});

describe("GenerationStageCard (DotMatrix) & ResultGrid pipeline, density, Shift+Click multi-select & rewash", () => {
  it("shows the affected workspace recovery message and restores the editor on a healthy page", () => {
    const message = "即梦洗图工作区读取失败，已暂停编辑和保存。";
    renderWorkbench(makeWorkbench({ workspaceReadError: message, canStart: false }));
    expect(screen.getByRole("alert")).toHaveTextContent(message);
    expect(screen.queryByTestId("wb-start-btn")).not.toBeInTheDocument();
    act(() => { useAppStore.setState({ workbench: makeWorkbench() }); });
    expect(screen.getByTestId("wb-start-btn")).toBeInTheDocument();
  });

  it("keeps individual review actions available when batch retry is ineligible", () => {
    const retry = vi.spyOn(Workbench, "applyResultAction").mockResolvedValue(undefined);
    const tile = makeTile({ taskIndex: 6, status: "需核对", actionText: "核对后重新生成", actionKey: "review-key" });
    const issueRows = [{ key: "review", header: false, issue: true, title: "需核对", summary: "", tiles: [tile] }];
    renderWorkbench(makeWorkbench({ issueRows, needsCount: 1, totalCount: 1 }));
    expect(screen.queryByRole("button", { name: "重试失败" })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "核对后重新生成" }));
    expect(retry).toHaveBeenCalledWith(6, "review-key");

    act(() => { useAppStore.setState({ workbench: makeWorkbench({ issueRows, batchRetryKey: "bulk-key" }) }); });
    fireEvent.contextMenu(screen.getByTestId("result-tile-card-6"));
    expect(screen.getByRole("menuitem", { name: "核对后重新生成" })).toBeInTheDocument();
    const replacement = { ...issueRows[0], tiles: [{ ...tile, actionKey: "replacement" }] };
    act(() => { useAppStore.setState({ workbench: makeWorkbench({ issueRows: [replacement], batchRetryKey: "bulk-key" }) }); });
    expect(screen.queryByRole("menuitem", { name: "核对后重新生成" })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "重试失败" }));
    expect(retry).toHaveBeenCalledWith(0, "bulk-key");
  });

  it("renders the review copy once for a 需核对 tile without output (dot-matrix overlay owns reason & action)", () => {
    const retry = vi.spyOn(Workbench, "applyResultAction").mockResolvedValue(undefined);
    const reason = "上次任务已中断，请先核对后再重新生成。";
    const tile = makeTile({
      taskIndex: 6,
      status: "需核对",
      fileUrl: "",
      reason,
      actionText: "核对后重新生成",
      actionKey: "review-key",
    });
    const issueRows = [{ key: "review", header: false, issue: true, title: "需核对", summary: "", tiles: [tile] }];
    renderWorkbench(makeWorkbench({ issueRows, needsCount: 1, totalCount: 1 }));

    const card = screen.getByTestId("result-tile-card-6");
    const actions = within(card).getAllByRole("button", { name: "核对后重新生成" });
    expect(actions).toHaveLength(1);
    expect(screen.getByTestId("issue-dotmatrix-6")).toContainElement(actions[0]);
    expect(within(card).getAllByText(reason)).toHaveLength(1);

    fireEvent.click(actions[0]);
    expect(retry).toHaveBeenCalledWith(6, "review-key");
  });

  it("renders procedural dot-matrix generation stage, status progression, issue frozen dots, and pending queue without animation pause toggle", () => {
    vi.useFakeTimers();
    const activeTile = makeTile({
      taskIndex: 1,
      status: "进行中",
      phase: "generating",
      fileUrl: "",
      accountName: "工位A",
    });
    const pendingTile = makeTile({
      taskIndex: 2,
      status: "排队中",
      fileUrl: "",
      rewashCount: 1,
      title: "二次图.png",
    });
    const failedTile = makeTile({
      taskIndex: 9,
      status: "失败",
      fileUrl: "",
      reason: "上游模型超时",
      actionText: "重试",
      actionKey: "retry-key",
      title: "失败图.png",
    });

    renderWorkbench(
      makeWorkbench({
        mode: "free",
        page: TAB_GEN,
        runPage: TAB_GEN,
        activeCount: 1,
        activeRows: [{ key: "r1", header: false, issue: false, title: "工位A", summary: "", tiles: [activeTile] }],
        pendingTiles: [pendingTile],
        issueRows: [{ key: "i1", header: false, issue: true, title: "待处理", summary: "1 项", tiles: [failedTile] }],
        doneTiles: [],
      }),
    );

    // Legacy robot canvas is gone; replaced by procedural dot-matrix stage
    expect(screen.queryByTestId("washbot-canvas-1")).not.toBeInTheDocument();
    expect(within(screen.getByTestId("result-tile-card-1")).queryByText("Fingerprint")).not.toBeInTheDocument();
    const stage = screen.getByTestId("dotmatrix-stage-1");
    expect(stage.querySelector("canvas")).toBeInTheDocument();

    // Status text overlay is not rendered on active dot-matrix stage cards
    expect(stage).not.toHaveTextContent("正在生成初稿…");
    act(() => {
      vi.advanceTimersByTime(1350);
    });
    expect(stage).not.toHaveTextContent("正在细化细节…");

    // Manual pause/resume animation toggle button has been removed
    expect(screen.queryByTestId("wb-bot-anim-toggle")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "暂停动画" })).not.toBeInTheDocument();

    // Pending tile has #2 and 二次洗 chip, and NO redundant 等待 label
    const pendingCard = screen.getByTestId("pending-tile-2");
    expect(pendingCard).toHaveTextContent("#2");
    expect(pendingCard).toHaveTextContent("二次洗");
    expect(pendingCard).not.toHaveTextContent("等待");

    // Failed issue card freezes dots on error, displays reason, and offers retry
    const issueBox = screen.getByTestId("issue-dotmatrix-9");
    expect(issueBox).toHaveAttribute("data-phase", "error");
    expect(issueBox).toHaveTextContent("上游模型超时");

    vi.useRealTimers();
  });

  it("shows animated active tiles and completed outputs in wash results while hiding queued images/animations and removing the pause-animation toggle", () => {
    vi.spyOn(Workbench, "applyResultAction").mockResolvedValue(undefined);
    const activeTile = makeTile({
      taskIndex: 1,
      status: "进行中",
      phase: "generating",
      fileUrl: "",
      accountName: "工位A",
    });
    const pendingTile = makeTile({
      taskIndex: 2,
      status: "排队中",
      fileUrl: "",
      rewashCount: 1,
      title: "二次图.png",
    });
    const failedTile = makeTile({
      taskIndex: 9,
      status: "失败",
      fileUrl: "",
      reason: "上游模型超时",
      actionText: "重试",
      actionKey: "retry-key",
      title: "失败图.png",
    });

    const { rerender } = renderWorkbench(
      makeWorkbench({
        mode: "wash",
        page: TAB_WASH,
        runPage: TAB_WASH,
        running: true,
        activeCount: 1,
        activeRows: [{ key: "r1", header: false, issue: false, title: "工位A", summary: "", tiles: [activeTile] }],
        pendingTiles: [pendingTile],
        issueRows: [{ key: "i1", header: false, issue: true, title: "待处理", summary: "1 项", tiles: [failedTile] }],
        doneTiles: [],
      }),
    );

    // Active tile animates with DotMatrix stage; queued/waiting tile is hidden; pause toggle is removed
    const activeStage = screen.getByTestId("dotmatrix-stage-1");
    expect(activeStage.querySelector("canvas")).toBeInTheDocument();
    expect(screen.queryByTestId("result-slot-2")).not.toBeInTheDocument();
    expect(screen.queryByTestId("dotmatrix-stage-2")).not.toBeInTheDocument();
    expect(screen.queryByTestId("wb-pending-queue")).not.toBeInTheDocument();
    expect(screen.queryByTestId("pending-tile-2")).not.toBeInTheDocument();
    expect(screen.queryByTestId("wb-bot-anim-toggle")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-results-status-summary")).toHaveTextContent(
      "进行中 (1) 排队 (1) 已完成 (0)",
    );

    // Issue tile stays visible with retry action
    const issueBox = screen.getByTestId("issue-dotmatrix-9");
    expect(issueBox).toHaveAttribute("data-phase", "error");
    expect(issueBox).toHaveTextContent("上游模型超时");
    // The overlay owns both the reason copy and its action; the footer must not repeat them
    const issueCard = screen.getByTestId("result-tile-card-9");
    expect(within(issueCard).getAllByRole("button", { name: "重试" })).toHaveLength(1);
    expect(within(issueCard).getAllByText("上游模型超时")).toHaveLength(1);
    fireEvent.click(within(issueBox).getByRole("button", { name: "重试" }));
    expect(Workbench.applyResultAction).toHaveBeenCalledWith(9, "retry-key");

    // Active tile finishes -> moves to doneTiles while still hiding queued item #2
    const doneTile = makeTile({
      taskIndex: 1,
      status: "完成",
      title: "洗好成图.png",
      path: "/tmp/washed-1.png",
      fileUrl: "tulaimedia://localhost/file?t=washed1&v=1",
    });
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "wash",
          page: TAB_WASH,
          runPage: TAB_WASH,
          running: true,
          activeCount: 0,
          activeRows: [],
          pendingTiles: [pendingTile],
          issueRows: [],
          doneTiles: [doneTile],
          doneCount: 1,
          doneTasks: 1,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );

    expect(screen.getByTestId("result-tile-image-1")).toHaveAttribute(
      "src",
      expect.stringContaining("washed1"),
    );
    expect(screen.getByTestId("done-dotmatrix-1")).not.toHaveAttribute("data-phase", "settled");
    expect(screen.queryByTestId("result-slot-2")).not.toBeInTheDocument();
    expect(screen.queryByTestId("wb-pending-queue")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-results-status-summary")).toHaveTextContent(
      "进行中 (0) 排队 (1) 已完成 (1)",
    );

    // Idle wash mode with pending rewash items hides waiting thumbnails while showing counts
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "wash",
          page: TAB_WASH,
          runPage: TAB_WASH,
          running: false,
          pendingTiles: [pendingTile],
          doneTiles: [doneTile],
          doneCount: 1,
          doneTasks: 1,
          canUndoRewash: true,
          rewashUndoCount: 1,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.queryByTestId("wb-pending-queue")).not.toBeInTheDocument();
    expect(screen.queryByTestId("pending-tile-2")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-results-status-summary")).toHaveTextContent(
      "排队 (1) 已完成 (1 张)",
    );
    expect(screen.getByTestId("wb-undo-rewash-btn")).toBeInTheDocument();

    // Idle wash mode with only pending items (0 done) still shows clean summary without blank pane or thumbnails
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "wash",
          page: TAB_WASH,
          runPage: TAB_WASH,
          running: false,
          pendingTiles: [pendingTile],
          doneTiles: [],
          doneCount: 0,
          doneTasks: 0,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.queryByTestId("wb-pending-queue")).not.toBeInTheDocument();
    expect(screen.queryByTestId("pending-tile-2")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-results-status-summary")).toHaveTextContent(
      "排队 (1) 已完成 (0 张)",
    );
  });

  it("holds each queued position when tasks finish out of order and one task returns multiple images", () => {
    const first = makeTile({ taskIndex: 1, fileUrl: "", path: "" });
    const second = makeTile({ taskIndex: 2, fileUrl: "", path: "" });
    const third = makeTile({ taskIndex: 3, fileUrl: "", path: "" });
    const run = makeWorkbench({ mode: "free", page: TAB_GEN, runPage: TAB_GEN, running: true, pendingTiles: [first, second, third] });
    renderWorkbench(run);

    const firstSlot = screen.getByTestId("result-slot-1");
    const secondSlot = screen.getByTestId("result-slot-2");
    const thirdSlot = screen.getByTestId("result-slot-3");
    const grid = firstSlot.parentElement!;
    expect(Array.from(grid.children)).toEqual([firstSlot, secondSlot, thirdSlot]);
    expect(firstSlot.querySelector("canvas")).toBeInTheDocument();
    expect(firstSlot.querySelector("img")).toBeNull();

    act(() => useAppStore.setState({ workbench: {
      ...run, pendingTiles: [first, third], doneTiles: [
        makeTile({ taskIndex: 2 }), makeTile({ taskIndex: 2, key: "second-output", fileUrl: "second.png" }),
      ],
    } }));
    expect(Array.from(grid.children).slice(0, 3)).toEqual([firstSlot, secondSlot, thirdSlot]);
    expect(grid.children).toHaveLength(4);
    expect(secondSlot.querySelector("img")).toHaveAttribute("src", expect.stringContaining("out2"));
    expect(firstSlot.querySelector("canvas")).toBeInTheDocument();
    expect(thirdSlot.querySelector("img")).toBeNull();
  });

  it("shows starting animation immediately in non-wash mode and reveals every output when a run finishes between snapshots", () => {
    const { rerender } = renderWorkbench(
      makeWorkbench({ mode: "free", page: TAB_GEN, runPage: TAB_GEN, running: false, canStart: true }),
    );
    fireEvent.click(screen.getByTestId("wb-start-btn"));
    expect(Workbench.startTasks).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("wb-starting-animation").querySelector("canvas")).toBeInTheDocument();

    const run = makeWorkbench({ mode: "free", page: TAB_GEN, runPage: TAB_GEN, running: true, pendingTiles: [], activeRows: [] });
    act(() => useAppStore.setState({ workbench: run }));
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    const doneTiles = [makeTile(), makeTile({ key: "extra", fileUrl: "second.png" })];
    act(() => useAppStore.setState({ workbench: {
      ...run, running: false, doneTiles, doneCount: 2, doneTasks: 1,
    } }));
    const images = screen.getAllByTestId("done-dotmatrix-1");
    expect(images).toHaveLength(2);
    for (const image of images) expect(image).toHaveAttribute("data-phase", "loading");
  });

  it("supports density toggle, Shift+Click range selection, batch/single rewash, undo, and zero inline text buttons", async () => {
    mockMyGoActive = true;
    const doneTiles = [
      makeTile({ taskIndex: 1, title: "结果1" }),
      makeTile({ taskIndex: 2, title: "结果2" }),
      makeTile({ taskIndex: 3, title: "结果3" }),
      makeTile({ taskIndex: 4, title: "结果4" }),
    ];

    renderWorkbench(
      makeWorkbench({
        doneTiles,
        doneCount: 4,
        doneTasks: 4,
        resultsDoneOpen: true,
        canUndoRewash: true,
        rewashUndoCount: 2,
      }),
    );

    const gallery = screen.getByTestId("wb-result-gallery");
    expect(gallery).toBeInTheDocument();

    // Thumbnail uses w=360
    const img1 = screen.getByTestId("result-tile-image-1") as HTMLImageElement;
    expect(img1.src).toContain("w=360");

    // Zero inline text action buttons (定位/打开/替换/完成) or corner checkbox/eye button on done tile card
    const tile1Card = screen.getByTestId("result-tile-card-1");
    expect(within(tile1Card).queryByRole("button", { name: "定位" })).not.toBeInTheDocument();
    expect(within(tile1Card).queryByRole("button", { name: "打开" })).not.toBeInTheDocument();
    expect(within(tile1Card).queryByRole("button", { name: "替换" })).not.toBeInTheDocument();
    expect(within(tile1Card).queryByRole("button", { name: "完成" })).not.toBeInTheDocument();
    expect(screen.queryByTestId("done-select-1")).not.toBeInTheDocument();
    expect(screen.queryByTestId("rewash-tile-1")).not.toBeInTheDocument();
    expect(within(tile1Card).queryByRole("button", { name: "大图预览" })).not.toBeInTheDocument();
    expect(screen.queryByTestId("result-tile-menu-1")).not.toBeInTheDocument();

    // Clicking the image directly opens lightbox preview
    fireEvent.click(screen.getByTestId("result-tile-image-1"));
    expect(Workbench.setPreviewPath).toHaveBeenCalledWith("/tmp/out-1.png");

    // Density toggle (小图 -> 中图)
    const densityTabs = screen.getByTestId("wb-density-tabs");
    const mdTab = within(densityTabs).getByRole("tab", { name: "中图" });
    fireEvent.click(mdTab);
    expect(mdTab).toHaveAttribute("aria-selected", "true");

    // Enter multi-select mode and Shift+Click range 1..3
    fireEvent.click(screen.getByTestId("wb-batch-select-toggle"));
    fireEvent.click(screen.getByTestId("result-tile-image-1"));
    fireEvent.click(screen.getByTestId("result-tile-image-3"), { shiftKey: true });

    const batchBtn = screen.getByTestId("batch-rewash-btn");
    expect(batchBtn).toHaveTextContent("放回待洗 (3)");

    fireEvent.click(batchBtn);
    expect(Workbench.requeueDoneTasks).toHaveBeenCalledWith([1, 2, 3]);

    // Single tile actions are accessed via right-click context menu (no card overflow button)
    expect(screen.queryByTestId("rewash-tile-4")).not.toBeInTheDocument();
    expect(screen.queryByTestId("result-tile-menu-4")).not.toBeInTheDocument();
    fireEvent.contextMenu(screen.getByTestId("result-tile-card-4"));
    expect(await screen.findByText("系统默认打开")).toBeInTheDocument();
    expect(screen.getByText("在文件夹中显示")).toBeInTheDocument();
    expect(screen.queryByText("大图预览")).not.toBeInTheDocument();
    fireEvent.click(screen.getByText("放回待洗"));
    expect(Workbench.requeueDoneTasks).toHaveBeenCalledWith([4]);

    // Undo rewash button
    fireEvent.click(screen.getByTestId("wb-undo-rewash-btn"));
    expect(Workbench.undoRequeueTasks).toHaveBeenCalledTimes(1);

    // Clear results button
    fireEvent.click(screen.getByTestId("wb-clear-results-btn"));
    expect(Workbench.clearWorkbenchResults).toHaveBeenCalledTimes(1);
  });

  it("hides clear results button when running or empty, and shows washed empty notice when all wash sources are already washed", () => {
    mockMyGoActive = true;
    const { rerender } = renderWorkbench(
      makeWorkbench({
        running: true,
        doneTiles: [makeTile({ taskIndex: 1 })],
        doneCount: 1,
        totalCount: 1,
      }),
    );

    expect(screen.queryByTestId("wb-clear-results-btn")).not.toBeInTheDocument();

    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "wash",
          running: false,
          doneTiles: [],
          doneCount: 0,
          totalCount: 0,
          sources: [
            makeSource({ index: 0, washed: true }),
            makeSource({ index: 1, washed: true }),
          ],
          sourcesTotal: 2,
          washedCount: 2,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );

    expect(screen.queryByTestId("wb-clear-results-btn")).not.toBeInTheDocument();
    expect(screen.getByText("当前素材已全部洗完")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("wb-empty-clear-washed-btn"));
    expect(Workbench.clearWashedWorkbenchSources).toHaveBeenCalledTimes(1);
  });
});

describe("WorkbenchDialogs & Upgraded Lightbox", () => {
  it("opens full-res Lightbox with arrow navigation, zoom toggle, before/after compare toggle, and Escape priority", () => {
    const doneTiles = [
      makeTile({
        taskIndex: 1,
        path: "/tmp/out-1.png",
        fileUrl: "tulaimedia://localhost/file?t=out1&v=2&w=360",
        srcUrl: "tulaimedia://localhost/file?t=in1&v=1",
        title: "图1",
      }),
      makeTile({
        taskIndex: 2,
        path: "/tmp/out-2.png",
        fileUrl: "tulaimedia://localhost/file?t=out2&v=2",
        srcUrl: "tulaimedia://localhost/file?t=in2&v=1",
        title: "图2",
      }),
    ];

    renderWorkbench(
      makeWorkbench({
        doneTiles,
        previewOn: true,
        previewPath: "/tmp/out-1.png",
        previewUrl: "tulaimedia://localhost/file?t=out1&v=2&w=360",
        galleryOn: true,
        gallerySelected: 1,
        galleryItems: [makeSource({ index: 0, washed: true })],
        washedCount: 1,
      }),
    );

    expect(screen.getByTestId("lightbox-dialog")).toBeInTheDocument();
    expect(screen.getByTestId("gallery-dialog")).toBeInTheDocument();
    expect(screen.getByTestId("gallery-dialog-body")).toBeInTheDocument();
    expect(screen.getByTestId("gallery-clear-washed-btn")).toBeInTheDocument();
    expect(screen.getByTestId("gallery-thumb-0")).toBeInTheDocument();

    // Lightbox uses full-res URL (strips w=360) and shows current image dimensions on load
    const previewImg = screen.getByTestId("lightbox-preview-image") as HTMLImageElement;
    expect(previewImg.src).not.toContain("w=");
    expect(screen.queryByTestId("lightbox-dims")).not.toBeInTheDocument();
    Object.defineProperty(previewImg, "naturalWidth", { configurable: true, value: 1600 });
    Object.defineProperty(previewImg, "naturalHeight", { configurable: true, value: 1600 });
    fireEvent.load(previewImg);
    expect(screen.getByTestId("lightbox-dims")).toHaveTextContent("1600×1600");

    // Keyboard ArrowRight navigates to next tile
    fireEvent.keyDown(window, { key: "ArrowRight" });
    expect(Workbench.setPreviewPath).toHaveBeenCalledWith("/tmp/out-2.png");

    // Zoom toggle switches 100% -> 200%
    const zoomBtn = screen.getByTestId("lightbox-zoom-toggle");
    expect(zoomBtn).toHaveTextContent("100%");
    fireEvent.click(zoomBtn);
    expect(zoomBtn).toHaveTextContent("200%");

    // Before/after compare toggle mounts original source overlay and shows dimensions on compare tags
    const compareBtn = screen.getByTestId("lightbox-compare-toggle");
    fireEvent.click(compareBtn);
    const compareSourceImg = screen.getByTestId("lightbox-compare-source") as HTMLImageElement;
    expect(compareSourceImg).toBeInTheDocument();
    expect(screen.getByTestId("lightbox-preview-image")).toBeInTheDocument();
    expect(screen.getByTestId("lightbox-dims")).toHaveTextContent("1600×1600");
    expect(screen.getByTestId("lightbox-compare-output-tag")).toHaveTextContent("成图 1600×1600");
    Object.defineProperty(compareSourceImg, "naturalWidth", { configurable: true, value: 800 });
    Object.defineProperty(compareSourceImg, "naturalHeight", { configurable: true, value: 800 });
    fireEvent.load(compareSourceImg);
    expect(screen.getByTestId("lightbox-compare-source-tag")).toHaveTextContent("原图 800×800");

    // Lightbox replace action
    fireEvent.click(screen.getByTestId("lightbox-replace-btn"));
    expect(Workbench.replaceResultImage).toHaveBeenCalledWith(1);

    // Priority Escape closes Lightbox (priority 50) BEFORE Gallery dialog (priority 40)
    vi.mocked(Workbench.setPreviewPath).mockClear();
    vi.mocked(Workbench.setGalleryOpen).mockClear();
    act(() => {
      dispatchTopEscape();
    });
    expect(Workbench.setPreviewPath).toHaveBeenCalledWith("");
    expect(Workbench.setGalleryOpen).not.toHaveBeenCalled();
  });

  it("applies the user-selected default dot matrix effect from shell state to generation stage and result tiles", () => {
    useAppStore.setState((st) => ({
      shell: {
        ...st.shell,
        dotMatrixEffect: "snowflakes",
      },
    }));

    const activeTile = makeTile({
      taskIndex: 1,
      status: "进行中",
      phase: "generating",
      fileUrl: "",
      accountName: "工位A",
    });
    const doneTile = makeTile({
      taskIndex: 2,
      status: "完成",
      title: "雪花结果.png",
    });

    renderWorkbench(
      makeWorkbench({
        mode: "free",
        page: TAB_GEN,
        runPage: TAB_GEN,
        activeCount: 1,
        activeRows: [{ key: "r1", header: false, issue: false, title: "工位A", summary: "", tiles: [activeTile] }],
        doneTiles: [doneTile],
        doneCount: 1,
        doneTasks: 1,
        resultsDoneOpen: true,
      }),
    );

    const stageBox = screen.getByTestId("dotmatrix-stage-1").querySelector("[data-pattern]");
    expect(stageBox).toHaveAttribute("data-pattern", "snowflakes");
    expect(stageBox).toHaveAttribute("data-reveal", "cellbloom");

    const doneBox = screen.getByTestId("done-dotmatrix-2");
    expect(doneBox).toHaveAttribute("data-pattern", "snowflakes");
    expect(doneBox).toHaveAttribute("data-reveal", "cellbloom");
  });

  it("animates the same task slot through upload, generation and download, then reveals only the saved result", () => {
    const uploadingTile = makeTile({
      taskIndex: 1,
      status: "进行中",
      phase: "uploading",
      fileUrl: "",
      accountName: "工位A",
    });

    const { rerender, unmount } = renderWorkbench(
      makeWorkbench({
        mode: "free",
        page: TAB_GEN,
        runPage: TAB_GEN,
        running: true,
        activeCount: 1,
        activeRows: [{ key: "r1", header: false, issue: false, title: "工位A", summary: "", tiles: [uploadingTile] }],
        doneTiles: [],
        resultsDoneOpen: true,
      }),
    );

    const stageUploading = screen.getByTestId("dotmatrix-stage-1");
    const canvas = stageUploading.querySelector("canvas");
    expect(canvas).toBeInTheDocument();
    const slot = screen.getByTestId("result-slot-1");
    expect(stageUploading).not.toHaveTextContent("正在上传原图…");

    const generatingTile = { ...uploadingTile, phase: "generating" };
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "free",
          page: TAB_GEN,
          runPage: TAB_GEN,
          running: true,
          activeCount: 1,
          activeRows: [{ key: "r1", header: false, issue: false, title: "工位A", summary: "", tiles: [generatingTile] }],
          doneTiles: [],
          resultsDoneOpen: true,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    const stageGenerating = screen.getByTestId("dotmatrix-stage-1");
    expect(stageGenerating.querySelector("canvas")).toBe(canvas);
    expect(stageGenerating.querySelector("[data-pattern]")).not.toBeNull();

    // Downloading keeps dot-matrix running until saved without status overlay text
    const downloadingTile = { ...uploadingTile, phase: "downloading", fileUrl: "partial.png" };
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "free",
          page: TAB_GEN,
          runPage: TAB_GEN,
          running: true,
          activeCount: 1,
          activeRows: [{ key: "r1", header: false, issue: false, title: "工位A", summary: "", tiles: [downloadingTile] }],
          doneTiles: [],
          resultsDoneOpen: true,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("dotmatrix-stage-1")).not.toHaveTextContent("已出图，正在保存");
    expect(slot.querySelector("img")).toBeNull();
    expect(screen.getByTestId("dotmatrix-stage-1").querySelector("[data-pattern]")).not.toBeNull();

    // Image downloaded -> moves to doneTiles -> triggers non-settled dot-matrix reveal
    const downloadedDone = makeTile({
      taskIndex: 1,
      status: "完成",
      title: "刚下载成图.png",
      path: "/tmp/fresh-1.png",
      fileUrl: "tulaimedia://localhost/file?t=fresh1&v=1",
    });
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "free",
          page: TAB_GEN,
          runPage: TAB_GEN,
          running: false,
          activeCount: 0,
          activeRows: [],
          doneTiles: [downloadedDone],
          doneCount: 1,
          doneTasks: 1,
          resultsDoneOpen: true,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("result-slot-1")).toBe(slot);
    expect(slot.querySelector("img")).toHaveAttribute("src", expect.stringContaining("fresh1"));
    expect(screen.getByTestId("done-dotmatrix-1")).not.toHaveAttribute("data-phase", "settled");

    // Switching mode (free -> fission -> free) MUST NOT replay dot-matrix animation
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "fission",
          page: TAB_FISSION,
          runPage: TAB_FISSION,
          running: false,
          doneTiles: [],
          resultsDoneOpen: true,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "free",
          page: TAB_GEN,
          runPage: TAB_GEN,
          running: false,
          doneTiles: [downloadedDone],
          doneCount: 1,
          doneTasks: 1,
          resultsDoneOpen: true,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("done-dotmatrix-1")).toHaveAttribute("data-phase", "settled");

    // Unmounting & remounting WorkbenchPage (switching sidebar tabs) MUST NOT replay dot-matrix animation even while running
    unmount();
    renderWorkbench(
      makeWorkbench({
        mode: "free",
        page: TAB_GEN,
        runPage: TAB_GEN,
        running: true,
        activeCount: 1,
        activeRows: [
          {
            key: "r2",
            header: false,
            issue: false,
            title: "工位A",
            summary: "",
            tiles: [makeTile({ taskIndex: 2, status: "进行中", phase: "generating", fileUrl: "" })],
          },
        ],
        doneTiles: [downloadedDone],
        doneCount: 1,
        doneTasks: 1,
        resultsDoneOpen: true,
      }),
    );
    expect(screen.getByTestId("done-dotmatrix-1")).toHaveAttribute("data-phase", "settled");
  });

  it("keeps completed thumbnails image-only and shows name, elapsed time, and qualityNote in enlarged hover preview", () => {
    vi.useFakeTimers();
    try {
      const cleanTile = makeTile({
        taskIndex: 1,
        title: "干净图.png",
        accountName: "1",
        elapsed: "耗时 19秒",
      });
      const warnTile = makeTile({
        taskIndex: 2,
        title: "留白图.png",
        accountName: "2",
        elapsed: "耗时 22秒",
        qualityNote: "边缘疑似留白/黑边(left/right)",
      });

      render(
        <TooltipProvider>
          <WorkbenchPage />
          <HoverPreviewHost />
        </TooltipProvider>,
      );
      act(() => {
        useAppStore.setState({
          workbench: makeWorkbench({
            doneTiles: [cleanTile, warnTile],
            doneCount: 2,
            doneTasks: 2,
            resultsDoneOpen: true,
          }),
        });
      });

      const card1 = screen.getByTestId("result-tile-card-1");
      const card2 = screen.getByTestId("result-tile-card-2");

      // Completed thumbnails show only the image — no title, elapsed, or quality badge/note text
      expect(within(card1).queryByText("干净图.png")).not.toBeInTheDocument();
      expect(within(card1).queryByText(/耗时/)).not.toBeInTheDocument();
      expect(within(card2).queryByText("留白图.png")).not.toBeInTheDocument();
      expect(within(card2).queryByText(/耗时/)).not.toBeInTheDocument();
      expect(screen.queryByTestId("quality-badge-2")).not.toBeInTheDocument();
      expect(screen.queryByTestId("quality-note-2")).not.toBeInTheDocument();

      // Hovering over a completed thumbnail shows title, elapsed, badge, and qualityNote in HoverPreview after 900ms
      const hoverTarget2 = card2.parentElement!;
      fireEvent.mouseEnter(hoverTarget2);
      act(() => {
        vi.advanceTimersByTime(890);
      });
      expect(screen.queryByTestId("hover-preview-card")).not.toBeInTheDocument();
      act(() => {
        vi.advanceTimersByTime(20);
      });
      const hoverCard = screen.getByTestId("hover-preview-card");
      expect(hoverCard).toHaveTextContent("留白图.png");
      expect(hoverCard).toHaveTextContent("质检提醒");
      expect(hoverCard).toHaveTextContent("2 耗时 22秒");
      expect(screen.getByTestId("hover-preview-note")).toHaveTextContent("边缘疑似留白/黑边(left/right)");

      act(() => {
        clearHoverPreview();
      });
    } finally {
      vi.useRealTimers();
    }
  });

  it("shows metadata and qualityNote inside Lightbox preview and hides mother-image reset button in skipImages fission mode", () => {
    const warnTile = makeTile({
      taskIndex: 1,
      title: "质检大图.png",
      accountName: "1",
      elapsed: "耗时 19秒",
      path: "/tmp/warn-out.png",
      fileUrl: "tulaimedia://localhost/file?t=warn1",
      qualityNote: "画面与源图几乎一致(pHash差1位)",
    });

    renderWorkbench(
      makeWorkbench({
        mode: "fission",
        skipImages: true,
        prompts: "",
        previewOn: true,
        previewPath: "/tmp/warn-out.png",
        previewUrl: "tulaimedia://localhost/file?t=warn1",
        doneTiles: [warnTile],
        doneCount: 1,
        doneTasks: 1,
      }),
    );

    expect(screen.getByTestId("lightbox-dialog")).toHaveTextContent("质检大图.png");
    expect(screen.getByTestId("lightbox-meta")).toHaveTextContent("豆包 1 耗时 19秒");
    expect(screen.getByTestId("lightbox-quality-note")).toHaveTextContent("质检提醒");
    expect(screen.getByTestId("lightbox-quality-note")).toHaveTextContent("画面与源图几乎一致(pHash差1位)");
    expect(screen.queryByRole("button", { name: "默认词" })).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-prompt-template-btn")).toHaveTextContent("选择模板或输入提示词");
  });

  it("lets fission choose 2-10 variants and reflects the count in text-only copy", () => {
    renderWorkbench(makeWorkbench({ mode: "fission", skipImages: true, prompts: "", fissionCount: 7 }));

    expect(screen.getByTestId("wb-fission-count-value")).toHaveTextContent("7 张");
    fireEvent.click(screen.getByTestId("wb-prompt-edit-btn"));
    expect(screen.getByTestId("wb-prompt-editor")).toHaveAttribute(
      "placeholder",
      "输入裂变主题（自动展开为 7 个方向），或每行 1 个方向共 7 行...",
    );
    fireEvent.click(screen.getByTestId("wb-fission-count-inc"));
    expect(Workbench.setWorkbenchField).toHaveBeenCalledWith("fissionCount", "8");
    fireEvent.click(screen.getByTestId("wb-fission-count-dec"));
    expect(Workbench.setWorkbenchField).toHaveBeenCalledWith("fissionCount", "6");
  });

  it("toggles fission keep-style and labels it for mother-image and text-only modes", () => {
    const { unmount } = renderWorkbench(makeWorkbench({ mode: "fission", fissionKeepStyle: false }));
    expect(screen.getByRole("switch", { name: "保持母图画风" })).toHaveAttribute("aria-checked", "false");
    expect(screen.getByText("画风也随方向变化")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("wb-fission-keep-style"));
    expect(Workbench.setWorkbenchField).toHaveBeenCalledWith("fissionKeepStyle", "true");
    unmount();
    renderWorkbench(makeWorkbench({ mode: "fission", skipImages: true, prompts: "", fissionKeepStyle: true }));
    expect(screen.getByRole("switch", { name: "整组统一画风" })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByText("只改构图、视角与场景")).toBeInTheDocument();
  });

  it("disables the fission count stepper at its bounds", () => {
    const { unmount } = renderWorkbench(makeWorkbench({ mode: "fission", fissionCount: 2 }));
    expect(screen.getByTestId("wb-fission-count-dec")).toBeDisabled();
    expect(screen.getByTestId("wb-fission-count-inc")).toBeEnabled();
    unmount();
    renderWorkbench(makeWorkbench({ mode: "fission", fissionCount: 10 }));
    expect(screen.getByTestId("wb-fission-count-inc")).toBeDisabled();
  });

  it("hides rewash controls and batch select when canRewash is false (free/fission modes)", () => {
    const nonWashTile = makeTile({
      taskIndex: 1,
      title: "自由生图.png",
      path: "/tmp/free-1.png",
      fileUrl: "tulaimedia://localhost/file?t=free1",
      canRewash: false,
    });

    renderWorkbench(
      makeWorkbench({
        mode: "free",
        batchMode: 1,
        previewOn: true,
        previewPath: "/tmp/free-1.png",
        previewUrl: "tulaimedia://localhost/file?t=free1",
        doneTiles: [nonWashTile],
        doneCount: 1,
        doneTasks: 1,
        resultsDoneOpen: true,
      }),
    );

    expect(screen.queryByTestId("wb-batch-select-toggle")).not.toBeInTheDocument();
    expect(screen.queryByTestId("rewash-tile-1")).not.toBeInTheDocument();
    expect(screen.queryByTestId("done-select-1")).not.toBeInTheDocument();
    expect(screen.queryByTestId("lightbox-rewash-btn")).not.toBeInTheDocument();
    expect(screen.queryByTestId("wb-prompt-editor")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-prompt-template-btn")).toHaveTextContent("提取主画，纯白背景");

    // Shift+Click on non-rewashable done tile must open preview rather than entering batch selection
    const tileCard = screen.getByTestId("result-tile-card-1");
    const clickableArtwork = tileCard.querySelector('[role="button"]') as HTMLElement;
    expect(clickableArtwork).toBeTruthy();
    fireEvent.click(clickableArtwork, { shiftKey: true });
    expect(Workbench.setPreviewPath).toHaveBeenCalledWith("/tmp/free-1.png");
    expect(screen.queryByTestId("batch-rewash-btn")).not.toBeInTheDocument();
    expect(tileCard.className).not.toContain("bg-accent-soft");
  });

  it("refreshes workbench in parallel with shell on topic invalidation and follows backend tab switches", async () => {
    mockMyGoActive = true;
    try {
      useAppStore.setState((st) => ({
        shell: { ...st.shell, tab: TAB_WASH },
      }));

      let resolveShell!: (val: ReturnType<typeof useAppStore.getState>["shell"]) => void;
      const shellPending = new Promise<ReturnType<typeof useAppStore.getState>["shell"]>((res) => {
        resolveShell = res;
      });
      const getShellSpy = vi.spyOn(Core, "getShellState").mockReturnValueOnce(shellPending);
      const getWbSpy = vi
        .spyOn(Workbench, "getWorkbenchState")
        .mockResolvedValue(makeWorkbench({ mode: "wash" }));
      const getBrowserSpy = vi.spyOn(Browser, "getBrowserState").mockResolvedValue(DEFAULT_BROWSER_STATE);

      const inflight = refreshTopics("shell,workbench");
      // Workbench fetch must start before getShellState resolves (no serial waterfall)
      expect(getShellSpy).toHaveBeenCalledTimes(1);
      expect(getWbSpy).toHaveBeenCalledTimes(1);

      resolveShell({ ...useAppStore.getState().shell, tab: TAB_BROWSER });
      await inflight;
      // Backend switched tab to TAB_BROWSER, so browser state is refreshed after shell resolves
      expect(getBrowserSpy).toHaveBeenCalledTimes(1);
    } finally {
      mockMyGoActive = false;
    }
  });

  it("shares the browser read across a shell tab change and filters settings invalidations", async () => {
    mockMyGoActive = true;
    const shell = { ...useAppStore.getState().shell, tab: TAB_BROWSER };
    useAppStore.setState({ shell });
    const browser = vi.spyOn(Browser, "getBrowserState").mockResolvedValue(DEFAULT_BROWSER_STATE);
    const settings = vi.spyOn(Settings, "getSettingsState").mockResolvedValue(DEFAULT_SETTINGS_STATE);
    vi.mocked(Core.getShellState).mockResolvedValueOnce({ ...shell, tab: TAB_SETTINGS });

    const pending = refreshTopics("browsers");
    expect(browser).toHaveBeenCalledTimes(1);
    expect(settings).not.toHaveBeenCalled();
    await pending;
    expect(browser).toHaveBeenCalledTimes(1);
    expect(settings).toHaveBeenCalledTimes(1);

    await refreshTopics("browser,browsers");
    expect(browser).toHaveBeenCalledTimes(2);
    expect(settings).toHaveBeenCalledTimes(1);
    await refreshActiveTabPage(TAB_SETTINGS);
    expect(browser).toHaveBeenCalledTimes(3);
    expect(settings).toHaveBeenCalledTimes(2);
  });

  it("loads structured parts from the returned workbench snapshot on entry and invalidation", async () => {
    mockMyGoActive = true;
    vi.mocked(Workbench.getWorkbenchState)
      .mockResolvedValueOnce(makeWorkbench({ structuredOpen: true }))
      .mockResolvedValueOnce(makeWorkbench({ structuredOpen: false }));
    const parts = vi.spyOn(Workbench, "getPromptPartsState")
      .mockResolvedValue({ open: true, page: TAB_WASH, items: [] });

    const opening = refreshActiveTabPage(TAB_WASH);
    expect(parts).not.toHaveBeenCalled();
    await opening;
    expect(parts).toHaveBeenCalledTimes(1);
    await refreshTopics("workbench");
    expect(parts).toHaveBeenCalledTimes(1);
  });

  it("resets prompt draft and done multi-select state cleanly when switching between Doubao and Qwen workspaces", () => {
    const doubaoSrc = makeSource({ index: 0, path: "/tmp/doubao.png", name: "豆包原图.png" });
    const doubaoDone = makeTile({
      taskIndex: 1,
      platform: "豆包",
      title: "豆包成图.png",
      path: "/tmp/doubao-out.png",
      canRewash: true,
    });
    const qwenSrc = makeSource({ index: 0, path: "/tmp/qwen.png", name: "千问原图.png" });
    const qwenDone = makeTile({
      taskIndex: 1,
      platform: "千问",
      title: "千问成图.png",
      path: "/tmp/qwen-out.png",
      canRewash: true,
    });

    const { rerender } = renderWorkbench(
      makeWorkbench({
        platform: "豆包",
        prompts: "豆包洗图提示词",
        sources: [doubaoSrc],
        sourcesTotal: 1,
        doneTiles: [doubaoDone],
        doneCount: 1,
        doneTasks: 1,
        totalCount: 1,
        resultsDoneOpen: true,
      }),
    );

    expect(screen.getByTestId("wb-prompt-template-btn")).toHaveTextContent("豆包洗图提示词");
    fireEvent.click(screen.getByTestId("wb-prompt-edit-btn"));
    expect(screen.getByTestId("wb-prompt-editor")).toHaveValue("豆包洗图提示词");
    expect(screen.getByText("豆包原图.png")).toBeInTheDocument();
    expect(screen.getByAltText("豆包成图.png")).toBeInTheDocument();

    // Enter multi-select mode and select tile #1 on Doubao
    fireEvent.click(screen.getByTestId("wb-prompt-dialog-done-btn"));
    fireEvent.click(screen.getByTestId("wb-batch-select-toggle"));
    fireEvent.click(screen.getByTestId("result-tile-image-1"));
    expect(screen.getByTestId("batch-rewash-btn")).toBeInTheDocument();

    // Reopen dialog before switching to verify scope switch auto-closes the prompt dialog
    fireEvent.click(screen.getByTestId("wb-prompt-edit-btn"));
    expect(screen.getByTestId("wb-prompt-dialog")).toBeInTheDocument();

    // Switch to Qwen's independent page snapshot: prompt, sources, results update and multi-select resets
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          platform: "千问",
          prompts: "千问洗图提示词",
          sources: [qwenSrc],
          sourcesTotal: 1,
          doneTiles: [qwenDone],
          doneCount: 1,
          doneTasks: 1,
          totalCount: 1,
          resultsDoneOpen: true,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );

    expect(screen.queryByTestId("wb-prompt-dialog")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-prompt-template-btn")).toHaveTextContent("千问洗图提示词");
    fireEvent.click(screen.getByTestId("wb-prompt-edit-btn"));
    expect(screen.getByTestId("wb-prompt-editor")).toHaveValue("千问洗图提示词");
    expect(screen.getByText("千问原图.png")).toBeInTheDocument();
    expect(screen.getByAltText("千问成图.png")).toBeInTheDocument();
    expect(screen.queryByText("豆包原图.png")).not.toBeInTheDocument();
    expect(screen.queryByAltText("豆包成图.png")).not.toBeInTheDocument();
    expect(screen.queryByTestId("batch-rewash-btn")).not.toBeInTheDocument();
  });

  it("optimizes 文生图 and 图生图 workflows: tabs, ratio labels, repeat count, TXT import, dedup, template detach, and pairing mode", () => {
    const pickTxtSpy = vi.spyOn(Workbench, "pickPromptTextFile").mockResolvedValue();
    const { rerender } = renderWorkbench(
      makeWorkbench({
        mode: "free",
        page: TAB_GEN,
        batchMode: 0,
        platform: "豆包",
        prompts: "多啦A梦\n蜡笔小新\n多啦A梦",
        outputPreset: "自动",
        outputPresets: ["自动", "1:1（正方形）", "16:9（宽屏）"],
        outputAutoLabel: "自动",
        outputSupportsAuto: true,
        sources: [makeSource({ index: 0, name: "参考图1.png" })],
        sourcesTotal: 1,
        repeatCount: 2,
        plannedTasks: 6,
        promptUnitCount: 3,
        startLabel: "开始文生图 (6)",
      }),
    );

    const tabs = screen.getByTestId("wb-batch-mode-tabs");
    expect(within(tabs).getByRole("tab", { name: "文生图" })).toHaveAttribute("aria-selected", "true");
    expect(within(tabs).getByRole("tab", { name: /图生图/ })).toHaveTextContent("1");
    expect(screen.queryByTestId("wb-sources-card")).not.toBeInTheDocument();

    // 豆包 renders its webpage-native 自动 label directly, and ignores 图生图 staged sources in empty state
    expect(screen.getByTestId("wb-output-preset-select")).toHaveTextContent("自动");
    expect(screen.getByText("输出尺寸")).toBeInTheDocument();
    expect(screen.getByText("任务已就绪")).toBeInTheDocument();
    expect(screen.getByTestId("wb-prompt-meta-bar")).toHaveTextContent("3 条提示词");
    expect(screen.getAllByTestId("wb-prompt-line-num").map((el) => el.textContent).join("")).toBe("123");
    expect(screen.getByTestId("wb-planned-tasks")).toHaveTextContent("共 6 个任务");
    expect(screen.getByTestId("wb-start-btn")).toHaveTextContent("开始文生图 (6)");

    // Blank lines stay ignored in prompt count & numbered gutter
    fireEvent.change(screen.getByTestId("wb-prompt-editor"), {
      target: { value: "多啦A梦\n\n蜡笔小新\n多啦A梦" },
    });
    expect(screen.getByTestId("wb-prompt-meta-bar")).toHaveTextContent("3 条提示词");
    expect(screen.getAllByTestId("wb-prompt-line-num").map((el) => el.textContent).join("")).toBe("1·23");

    // Repeat count stepper
    fireEvent.click(screen.getByTestId("wb-repeat-inc"));
    expect(Workbench.setWorkbenchField).toHaveBeenCalledWith("repeatCount", "3");
    fireEvent.click(screen.getByTestId("wb-repeat-dec"));
    expect(Workbench.setWorkbenchField).toHaveBeenCalledWith("repeatCount", "1");

    // TXT import button & dedup lines (flushes pending edits before opening picker)
    fireEvent.click(screen.getByTestId("wb-import-txt-btn"));
    expect(Workbench.setWorkbenchField).toHaveBeenCalledWith("prompts", "多啦A梦\n\n蜡笔小新\n多啦A梦");
    expect(pickTxtSpy).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByTestId("wb-dedup-prompts-btn"));
    expect(Workbench.setWorkbenchField).toHaveBeenCalledWith("prompts", "多啦A梦\n蜡笔小新");

    // Template lock state exposes 转为逐行 action and unlocks immediately upon editing
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "free",
          page: TAB_GEN,
          batchMode: 0,
          prompts: "完整模板第一段\n第二段",
          templateLocked: true,
          plannedTasks: 1,
          promptUnitCount: 1,
          platform: "千问",
          outputPreset: "3:4（标准竖）",
          outputPresets: ["3:4（标准竖）", "1:1（正方形）", "16:9（宽屏）"],
          outputAutoLabel: "",
          outputSupportsAuto: false,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("wb-output-preset-select")).toHaveTextContent("3:4（标准竖）");
    expect(screen.getByText("输出尺寸")).toBeInTheDocument();
    expect(screen.getByTestId("wb-prompt-meta-bar")).toHaveTextContent("整段发送 1 条");
    fireEvent.click(screen.getByTestId("wb-detach-template-btn"));
    expect(Workbench.setWorkbenchField).toHaveBeenCalledWith("detachTemplate", "");

    // Editing a locked template immediately restores line-by-line counting & gutter
    fireEvent.change(screen.getByTestId("wb-prompt-editor"), {
      target: { value: "完整模板第一段\n第二段\n第三段" },
    });
    expect(screen.getByTestId("wb-prompt-meta-bar")).toHaveTextContent("3 条提示词");
    expect(screen.getAllByTestId("wb-prompt-line-num").map((el) => el.textContent).join("")).toBe("123");

    // Pop-out dialog in 文生图 uses distinct editor & line-num test IDs to avoid colliding with inline editor
    fireEvent.click(screen.getByTestId("wb-prompt-edit-btn"));
    expect(screen.getByTestId("wb-prompt-dialog-editor")).toHaveValue("完整模板第一段\n第二段\n第三段");
    expect(screen.getAllByTestId("wb-prompt-dialog-editor-line-num").map((el) => el.textContent).join("")).toBe("123");
    fireEvent.click(screen.getByTestId("wb-prompt-dialog-done-btn"));

    // Switch to 图生图 on Qianwen: shows expanded 参考图 card, unified 原比例 label, and 统一描述/逐行配对 toggle
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "free",
          page: TAB_GEN,
          batchMode: 1,
          platform: "千问",
          prompts: "水彩插画风\n油画厚涂风",
          imagePromptMode: "unified",
          sources: [makeSource({ index: 0, name: "参考图1.png" })],
          sourcesTotal: 1,
          outputPreset: "原比例",
          outputPresets: ["原比例", "1:1（正方形）", "16:9（宽屏）"],
          repeatCount: 2,
          plannedTasks: 2,
          startLabel: "开始图生图 (2)",
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("wb-config-card")).toHaveClass("shrink-0");
    expect(screen.getByTestId("wb-sources-card")).toHaveClass("min-h-[212px]", "flex-1");
    expect(screen.getByText("参考图 (1)")).toBeInTheDocument();
    expect(screen.getByTestId("wb-output-preset-select")).toHaveTextContent("原比例");
    expect(screen.getByTestId("wb-repeat-row")).toHaveTextContent("每图次数");
    expect(screen.getByTestId("wb-start-btn")).toHaveTextContent("开始图生图 (2)");
    fireEvent.click(screen.getByTestId("wb-img-prompt-mode-btn"));
    expect(Workbench.setWorkbenchField).toHaveBeenCalledWith("imagePromptMode", "per_line");

    fireEvent.click(screen.getByTestId("wb-prompt-edit-btn"));
    expect(screen.getByTestId("wb-prompt-editor")).toHaveAttribute(
      "placeholder",
      "输入统一改图描述（支持多行），将整段搭配下方每张参考图批量生成...",
    );
    fireEvent.click(screen.getByTestId("wb-prompt-dialog-done-btn"));

    // When imagePromptMode is per_line, dialog switches to LinePromptEditor with line numbers
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "free",
          page: TAB_GEN,
          batchMode: 1,
          platform: "千问",
          prompts: "水彩插画风\n油画厚涂风",
          imagePromptMode: "per_line",
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("wb-prompt-template-btn")).toHaveTextContent("逐行（2 条）水彩插画风");
    fireEvent.click(screen.getByTestId("wb-prompt-edit-btn"));
    expect(screen.getAllByTestId("wb-prompt-line-num").map((el) => el.textContent).join("")).toBe("12");
    fireEvent.click(screen.getByTestId("wb-prompt-dialog-done-btn"));

    // Running wash mode locks the output size selector and never renders custom dimension inputs
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "wash",
          page: TAB_WASH,
          running: true,
          platform: "千问",
          outputPreset: "16:9（宽屏）",
          outputPresets: ["原比例", "1:1（正方形）", "16:9（宽屏）"],
          outputMode: "宽高比",
          outputRatio: "16:9",
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("wb-output-preset-select")).toBeDisabled();
    expect(screen.queryByTestId("wb-output-custom-row")).not.toBeInTheDocument();
  });

  it("provides copy, put-back-to-source, send-to-edit, and remove actions in result tile right-click menu", async () => {
    mockMyGoActive = true;
    const tile = makeTile({
      taskIndex: 7,
      title: "多啦A梦_01.png",
      path: "/tmp/doraemon.png",
      prompt: "可爱的蓝色机器猫 3D 手办",
      canRewash: false,
      canReplace: false,
    });

    const { rerender } = renderWorkbench(
      makeWorkbench({
        mode: "free",
        page: TAB_GEN,
        batchMode: 0,
        running: false,
        doneTiles: [tile],
        doneCount: 1,
        doneTasks: 1,
        resultsDoneOpen: true,
      }),
    );

    const card = screen.getByTestId("result-tile-card-7");

    // 1. Copy image & verify menu labels (uses 「移除」 rather than 「删除」)
    fireEvent.contextMenu(card);
    expect(await screen.findByText("复制图片")).toBeInTheDocument();
    expect(screen.getByText("复制路径")).toBeInTheDocument();
    expect(screen.getByText("复制提示词")).toBeInTheDocument();
    expect(screen.getByText("作为参考图")).toBeInTheDocument();
    expect(screen.getByText("发送到批处理")).toBeInTheDocument();
    expect(screen.getByText("移除")).toBeInTheDocument();
    expect(screen.queryByText("删除图片")).not.toBeInTheDocument();
    expect(screen.queryByText("大图预览")).not.toBeInTheDocument();
    fireEvent.click(screen.getByText("复制图片"));
    expect(Core.copyImage).toHaveBeenCalledWith("/tmp/doraemon.png");

    // 2. Copy path & prompt
    fireEvent.contextMenu(card);
    fireEvent.click(await screen.findByText("复制路径"));
    expect(Core.copyText).toHaveBeenCalledWith("/tmp/doraemon.png");

    fireEvent.contextMenu(card);
    fireEvent.click(await screen.findByText("复制提示词"));
    expect(Core.copyText).toHaveBeenCalledWith("可爱的蓝色机器猫 3D 手办");

    // 3. Put generated image back to reference images for continued generation
    fireEvent.contextMenu(card);
    fireEvent.click(await screen.findByText("作为参考图"));
    expect(Workbench.addWorkbenchSources).toHaveBeenCalledWith(["/tmp/doraemon.png"]);

    // 4. Send to ImageEdit
    fireEvent.contextMenu(card);
    fireEvent.click(await screen.findByText("发送到批处理"));
    await act(async () => {
      await Promise.resolve();
    });
    expect(ImageEdit.editOpenPath).toHaveBeenCalledWith("/tmp/doraemon.png");
    expect(Core.setTab).toHaveBeenCalledWith(TAB_IMAGE_EDIT);

    // 5. Remove from result list only (keeps local file, trashFile = false)
    fireEvent.contextMenu(card);
    fireEvent.click(await screen.findByText("移除"));
    expect(Workbench.deleteWorkbenchResult).toHaveBeenCalledWith(7, "/tmp/doraemon.png", false);

    // 6. While running, mutating items (移除 / 放回参考图) are hidden
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "free",
          page: TAB_GEN,
          batchMode: 0,
          running: true,
          doneTiles: [tile],
          doneCount: 1,
          doneTasks: 1,
          resultsDoneOpen: true,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    fireEvent.contextMenu(screen.getByTestId("result-tile-card-7"));
    expect(await screen.findByText("复制图片")).toBeInTheDocument();
    expect(screen.queryByText("移除")).not.toBeInTheDocument();
    expect(screen.queryByText("作为参考图")).not.toBeInTheDocument();
  });

  it("isolates 千问国际 lanes and dispatches SetProviderSetting(qwen_intl)", () => {
    const setProviderSpy = vi.spyOn(Settings, "setProviderSetting").mockResolvedValue(undefined);
    renderWorkbench(
      makeWorkbench({
        mode: "free",
        page: TAB_GEN,
        platform: "千问国际",
        concurrencyAuto: true,
        concurrencyMax: 3,
        lanes: [
          makeLane({ id: 10, platform: "千问", title: "国内千问号" }),
          makeLane({ id: 20, platform: "千问国际", title: "国际站主号" }),
        ],
      }),
    );

    expect(screen.getByTestId("lane-row-20")).toBeInTheDocument();
    expect(screen.queryByTestId("lane-row-10")).not.toBeInTheDocument();

    fireEvent.click(screen.getByTestId("lanes-concurrency-inc"));
    expect(setProviderSpy).toHaveBeenCalledWith("qwen_intl", "concurrencyMax", "4");

    fireEvent.click(screen.getByTestId("lanes-concurrency-switch"));
    expect(setProviderSpy).toHaveBeenCalledWith("qwen_intl", "concurrencyAuto", "false");
  });

  it("isolates Gemini lanes and dispatches SetProviderSetting(gemini)", () => {
    const setProviderSpy = vi.spyOn(Settings, "setProviderSetting").mockResolvedValue(undefined);
    renderWorkbench(
      makeWorkbench({
        mode: "free",
        page: TAB_GEN,
        platform: "Gemini",
        concurrencyAuto: true,
        concurrencyMax: 3,
        outputPresets: ["原比例", "1:1（正方形）", "4:3（标准横）", "3:4（标准竖）", "16:9（宽屏）", "9:16（竖屏）"],
        outputRatios: ["1:1", "4:3", "3:4", "16:9", "9:16"],
        lanes: [
          makeLane({ id: 10, platform: "千问国际", title: "国际站主号" }),
          makeLane({ id: 30, platform: "Gemini", title: "Gemini主号" }),
        ],
      }),
    );

    expect(screen.getByTestId("lane-row-30")).toBeInTheDocument();
    expect(screen.queryByTestId("lane-row-10")).not.toBeInTheDocument();

    fireEvent.click(screen.getByTestId("lanes-concurrency-inc"));
    expect(setProviderSpy).toHaveBeenCalledWith("gemini", "concurrencyMax", "4");

    fireEvent.click(screen.getByTestId("lanes-concurrency-switch"));
    expect(setProviderSpy).toHaveBeenCalledWith("gemini", "concurrencyAuto", "false");
  });

  it("isolates 即梦 lanes, shows credit summary & sync button, and dispatches SetProviderSetting(jimeng)", () => {
    const setProviderSpy = vi.spyOn(Settings, "setProviderSetting").mockResolvedValue(undefined);
    const syncSpy = vi.spyOn(Browser, "syncJimengStatus").mockResolvedValue(undefined);
    renderWorkbench(
      makeWorkbench({
        mode: "wash",
        page: TAB_WASH,
        platform: "即梦",
        concurrencyAuto: true,
        concurrencyMax: 3,
        lanes: [
          makeLane({ id: 10, platform: "豆包", title: "豆包主号" }),
          makeLane({
            id: 40,
            platform: "即梦",
            title: "即梦画师",
            creditsSynced: true,
            creditsRemain: 94,
            creditsTotal: 100,
            creditCost: 1,
            memberTier: "free",
            memberLabel: "免费版",
          }),
        ],
      }),
    );

    expect(screen.getByTestId("lane-row-40")).toBeInTheDocument();
    expect(screen.queryByTestId("lane-row-10")).not.toBeInTheDocument();
    expect(screen.getByTestId("lanes-jimeng-summary")).toHaveTextContent("余 94/100 积分");
    expect(screen.getByTestId("lane-jimeng-credits-40")).toHaveTextContent("余 94 / 100 积分");

    fireEvent.click(screen.getByTestId("lanes-sync-jimeng-btn"));
    expect(syncSpy).toHaveBeenCalledWith([40]);

    fireEvent.click(screen.getByTestId("lanes-concurrency-inc"));
    expect(setProviderSpy).toHaveBeenCalledWith("jimeng", "concurrencyMax", "4");

    fireEvent.click(screen.getByTestId("lanes-concurrency-switch"));
    expect(setProviderSpy).toHaveBeenCalledWith("jimeng", "concurrencyAuto", "false");
  });

  it("renders dynamic provider webpage output size, resolution pills, and live sync trigger for 即梦", () => {
    const setResSpy = vi.spyOn(Workbench, "setOutputResolution").mockResolvedValue(undefined);
    const syncCapsSpy = vi.spyOn(Workbench, "syncOutputCaps").mockResolvedValue(undefined);

    const { rerender } = renderWorkbench(
      makeWorkbench({
        mode: "wash",
        page: TAB_WASH,
        platform: "即梦",
        outputPreset: "智能比例",
        outputPresets: ["智能比例", "21:9（超宽屏）", "16:9（宽屏）", "3:4（标准竖）"],
        outputRatios: ["21:9", "16:9", "3:4"],
        outputResolution: "2K",
        outputResolutions: ["1.5K", "2K", "4K"],
        outputCapsSource: "live",
        outputCapsSyncedAt: 1795781000,
        outputCapsSyncedLabel: "刚刚同步",
        outputCapsModel: "Seedream 4.7",
        outputAutoLabel: "智能比例",
        outputSupportsAuto: true,
      }),
    );

    expect(screen.getByTestId("wb-output-preset-select")).toHaveTextContent("智能比例");
    expect(screen.getByTestId("wb-output-resolution-wrap")).toBeInTheDocument();
    expect(screen.getByTestId("wb-output-res-2K")).toHaveAttribute("aria-checked", "true");
    expect(screen.getByTestId("wb-output-res-4K")).toHaveAttribute("aria-checked", "false");

    fireEvent.click(screen.getByTestId("wb-output-res-4K"));
    expect(setResSpy).toHaveBeenCalledWith("4K");

    fireEvent.click(screen.getByTestId("wb-output-caps-sync-btn"));
    expect(syncCapsSpy).toHaveBeenCalledWith("即梦");

    // Providers without webpage resolutions (e.g. 豆包) omit the resolution row
    act(() => {
      useAppStore.setState({
        workbench: makeWorkbench({
          mode: "wash",
          page: TAB_WASH,
          platform: "豆包",
          outputPreset: "自动",
          outputPresets: ["自动", "1:1（正方形）", "16:9（宽屏）"],
          outputResolutions: [],
          outputResolution: "",
          outputCapsSyncing: true,
        }),
      });
    });
    rerender(
      <TooltipProvider>
        <WorkbenchPage />
      </TooltipProvider>,
    );
    expect(screen.queryByTestId("wb-output-resolution-wrap")).not.toBeInTheDocument();
    expect(screen.getByTestId("wb-output-caps-sync-btn")).toBeDisabled();
  });

  it("closes prompt dialog with Escape or Cmd/Ctrl+Enter without starting tasks, and supports template switch + reset inside dialog", async () => {
    const washTemplates = [
      { id: "doubao_wash", label: "洗图", kindLbl: "洗图", builtin: true, matched: true },
      { id: "u1", label: "电商纯白洗图", kindLbl: "洗图", builtin: false, matched: true },
    ];
    renderWorkbench(
      makeWorkbench({
        mode: "wash",
        prompts: "自定义旧洗图词",
        promptChoice: "选择提示词",
        promptIsDefault: false,
        promptTemplates: washTemplates,
        canStart: true,
      }),
    );

    // Open, edit, and press Cmd/Ctrl+Enter: should flush & close dialog without starting tasks
    fireEvent.click(screen.getByTestId("wb-prompt-edit-btn"));
    const editor = screen.getByTestId("wb-prompt-editor");
    fireEvent.change(editor, { target: { value: "更新后的洗图词" } });
    fireEvent.keyDown(window, { key: "Enter", ctrlKey: true });

    expect(screen.queryByTestId("wb-prompt-dialog")).not.toBeInTheDocument();
    expect(Workbench.setWorkbenchField).toHaveBeenCalledWith("prompts", "更新后的洗图词");
    expect(Workbench.startTasks).not.toHaveBeenCalled();

    // Open again, reset default prompt, switch template, then close via Escape
    fireEvent.click(screen.getByTestId("wb-prompt-edit-btn"));
    fireEvent.click(screen.getByTestId("wb-prompt-dialog-reset-btn"));
    expect(Workbench.applyWorkbenchPrompt).toHaveBeenCalledWith("选择提示词");

    const dialogTplBtn = screen.getByTestId("wb-prompt-dialog-template-btn");
    fireEvent.keyDown(dialogTplBtn, { key: "Enter" });
    fireEvent.click(await screen.findByText("电商纯白洗图"));
    expect(Workbench.applyWorkbenchPrompt).toHaveBeenCalledWith("电商纯白洗图");

    fireEvent.keyDown(screen.getByTestId("wb-prompt-dialog"), { key: "Escape" });
    expect(screen.queryByTestId("wb-prompt-dialog")).not.toBeInTheDocument();
  });

  it("opens prompt dialog in read-only mode while running so users can inspect and copy prompts", () => {
    const copySpy = vi.spyOn(Core, "copyText").mockResolvedValue();
    renderWorkbench(
      makeWorkbench({
        mode: "wash",
        running: true,
        prompts: "正在执行的洗图提示词",
      }),
    );

    const viewBtn = screen.getByTestId("wb-prompt-edit-btn");
    expect(viewBtn).toBeEnabled();
    expect(viewBtn).toHaveTextContent("查看");
    expect(screen.getByTestId("wb-prompt-template-btn")).toBeDisabled();

    fireEvent.click(viewBtn);
    expect(screen.getByTestId("wb-prompt-dialog")).toBeInTheDocument();
    expect(screen.getByText("运行中只读")).toBeInTheDocument();
    expect(screen.getByTestId("wb-prompt-dialog-readonly-banner")).toBeInTheDocument();
    expect(screen.getByTestId("wb-prompt-editor")).toBeDisabled();
    expect(screen.getByTestId("wb-prompt-dialog-template-btn")).toBeDisabled();
    expect(screen.getByTestId("wb-prompt-dialog-done-btn")).toHaveTextContent("关闭");

    fireEvent.click(screen.getByTestId("wb-prompt-dialog-copy-btn"));
    expect(copySpy).toHaveBeenCalledWith("正在执行的洗图提示词");
  });
});
