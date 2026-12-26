import "@testing-library/jest-dom/vitest";
import { resetAppForTests } from "./resetApp";
import type { ReactElement } from "react";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@/components/ui";
import { Toaster } from "@/components/ui/Toaster";
import * as ipc from "@/lib/ipc";
import * as imageLoader from "@/lib/dotmatrix/imageLoader";
import { dispatchTopEscape } from "@/lib/shortcuts";
import { buildJimengStatusTooltip, jimengEffectiveBatchLimit } from "@/lib/accountQuota";
import { buildDefaultProviderSettings } from "@/lib/providers";
import { BrowserPage } from "@/pages/BrowserPage";
import { PromptsPage } from "@/pages/PromptsPage";
import { SettingsPage } from "@/pages/SettingsPage";
import { WizardView } from "@/pages/WizardView";
import {
  TAB_FISSION,
  TAB_GEN,
  TAB_PROMPTS,
  TAB_SETTINGS,
  TAB_WASH,
  useAppStore,
  type BrowserRowDTO,
  type BrowserStateDTO,
  type PromptsStateDTO,
  type SettingsStateDTO,
} from "@/store";

function renderPage(ui: ReactElement) {
  const result = render(<TooltipProvider>{ui}</TooltipProvider>);
  return {
    ...result,
    rerender: (nextUi: ReactElement) =>
      result.rerender(<TooltipProvider>{nextUi}</TooltipProvider>),
  };
}

// JSDOM shims for @tanstack/react-virtual and Radix UI Select/Dialog
beforeAll(() => {
  if (typeof globalThis.ResizeObserver === "undefined") {
    globalThis.ResizeObserver = class ResizeObserver {
      private cb: ResizeObserverCallback;
      constructor(cb: ResizeObserverCallback) {
        this.cb = cb;
      }
      observe(target: Element) {
        this.cb(
          [
            {
              target,
              contentRect: {
                width: 800,
                height: 600,
                top: 0,
                left: 0,
                bottom: 600,
                right: 800,
                x: 0,
                y: 0,
                toJSON: () => ({}),
              },
              borderBoxSize: [],
              contentBoxSize: [],
              devicePixelContentBoxSize: [],
            },
          ],
          this,
        );
      }
      unobserve() {}
      disconnect() {}
    };
  }

  Object.defineProperty(HTMLElement.prototype, "clientHeight", {
    configurable: true,
    get() {
      return 600;
    },
  });
  Object.defineProperty(HTMLElement.prototype, "clientWidth", {
    configurable: true,
    get() {
      return 800;
    },
  });
  Object.defineProperty(HTMLElement.prototype, "offsetHeight", {
    configurable: true,
    get() {
      return 600;
    },
  });
  Object.defineProperty(HTMLElement.prototype, "offsetWidth", {
    configurable: true,
    get() {
      return 800;
    },
  });
  HTMLElement.prototype.getBoundingClientRect = function () {
    return {
      width: 800,
      height: 600,
      top: 0,
      left: 0,
      bottom: 600,
      right: 800,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    };
  };

  if (!HTMLElement.prototype.scrollIntoView) {
    HTMLElement.prototype.scrollIntoView = () => {};
  }
  if (!HTMLElement.prototype.hasPointerCapture) {
    HTMLElement.prototype.hasPointerCapture = () => false;
  }
  if (!HTMLElement.prototype.releasePointerCapture) {
    HTMLElement.prototype.releasePointerCapture = () => {};
  }
  if (!HTMLElement.prototype.setPointerCapture) {
    HTMLElement.prototype.setPointerCapture = () => {};
  }
});

function openAccountMenu(id: number) {
  const trigger = screen.getByTestId(`browser-more-${id}`);
  fireEvent.keyDown(trigger, { key: "Enter" });
  expect(trigger).toHaveAttribute("aria-expanded", "true");
}

function makeBrowserRow(overrides: Partial<BrowserRowDTO> = {}): BrowserRowDTO {
  return {
    id: 1,
    platform: "豆包",
    name: "豆包主号",
    email: "",
    isRunning: false,
    isLoggedIn: true,
    active: false,
    disabled: false,
    checked: false,
    pending: false,
    pendingOp: "",
    health: "就绪",
    healthTone: "success",
    proxy: "",
    lastError: "",
    todayCount: 3,
    usageLabel: "3/50",
    usagePct: 6,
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

function makeBrowserState(overrides: Partial<BrowserStateDTO> = {}): BrowserStateDTO {
  return {
    kernelVersion: "159.0.8154.113-v118",
    ready: true,
    busy: false,
    badgeLabel: "已安装",
    badgeTone: "success",
    status: "Chromium 159.0.8154.113-v118 已就绪",
    detail: "/managed/chromium",
    percent: 0,
    done: 0,
    total: 0,
    speed: 0,
    supported: true,
    running: false,
    rows: [
      makeBrowserRow({ id: 1, platform: "豆包", name: "豆包主号" }),
      makeBrowserRow({ id: 2, platform: "千问", name: "千问副号" }),
    ],
    selectedId: 1,
    checkedCount: 0,
    batchActive: false,
    batchKind: "",
    batchText: "",
    missingHint: "",
    sharedExitHints: [],
    providers: buildDefaultProviderSettings(),
    ...overrides,
  };
}

function makePromptsState(overrides: Partial<PromptsStateDTO> = {}): PromptsStateDTO {
  return {
    items: [
      {
        id: "doubao_wash",
        name: "洗图",
        label: "洗图",
        kind: "wash",
        kindLbl: "洗图",
        text: "保留主体并重绘为二维手绘风格",
        builtin: true,
      },
      {
        id: "user_1",
        name: "电商白底主图",
        label: "电商白底主图",
        kind: "gen",
        kindLbl: "生图",
        text: "纯白背景，柔和棚拍光影",
        builtin: false,
      },
    ],
    selectedId: "user_1",
    selectedName: "电商白底主图",
    selectedKind: "生图",
    selectedText: "纯白背景，柔和棚拍光影",
    selectedIsBln: false,
    filter: "",
    note: "",
    suffix: "4K 超清无水印",
    useSuffix: true,
    ...overrides,
  };
}

function makeSettingsState(overrides: Partial<SettingsStateDTO> = {}): SettingsStateDTO {
  return {
    tab: 0,
    outputPath: "/tmp/out",
    resolvedOutput: "/tmp/out",
    genAutoNumber: true,
    washAutoNumber: false,
    numPrefix: "img_",
    numStart: 1,
    numWidth: 3,
    autoDeleteHistory: false,
    providers: buildDefaultProviderSettings({
      doubao: { concurrencyAuto: true, concurrencyMax: 3, dailyCap: 50 },
      qianwen: { concurrencyAuto: true, concurrencyMax: 2, dailyCap: 30 },
      qwen_intl: { concurrencyAuto: true, concurrencyMax: 2, dailyCap: 100 },
      gemini: { concurrencyAuto: true, concurrencyMax: 2, dailyCap: 100 },
      jimeng: { concurrencyAuto: true, concurrencyMax: 2, dailyCap: 100 },
    }),
    sendStrategy: "顺序循环",
    retryCount: 2,
    sendWait: 5,
    waitBefore: 0,
    waitResult: true,
    waitResultSeconds: 90,
    taskSwitch: false,
    switchCount: 1,
    startBrowserIdx: 1,
    taskBrowserVisible: false,
    riskyWords: "违规词",
    proxyCustom: false,
    proxyUrl: "",
    captchaEnabled: true,
    captchaBackend: "free",
    customUrl: "",
    customKey: "",
    customModel: "",
    ikunocrKey: "",
    kernelAutoUpdate: false,
    autoCheck: true,
    updateMirror: "",
    version: "0.1.38",
    updateBusy: false,
    updateErr: "",
    updateNotice: "",
    dotMatrixEffect: "grain",
    mcpEnabled: false,
    mcpPort: 47631,
    mcpUrl: "http://127.0.0.1:47631/mcp",
    mcpToken: "",
    mcpStatus: "未开启",
    mcpError: "",
    mcpConfig: "",
    ...overrides,
  };
}

beforeEach(() => {
  vi.restoreAllMocks();
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null as never);
});

afterEach(() => {
  cleanup();
  resetAppForTests();
  document.documentElement.classList.remove("dark");
});

describe("BrowserPage (账号池)", () => {
  it("shows missing hint and shortcut to Settings when runtime is not ready", async () => {
    vi.spyOn(ipc, "isMyGoRuntime").mockReturnValue(true);
    const setTabSpy = vi.spyOn(ipc.Core, "setTab").mockResolvedValue(undefined);
    vi.spyOn(ipc.Core, "getShellState").mockResolvedValue({
      ...useAppStore.getState().shell,
      tab: TAB_SETTINGS,
    });
    vi.spyOn(ipc.Settings, "getSettingsState").mockResolvedValue(makeSettingsState({ tab: 2 }));
    vi.spyOn(ipc.Browser, "getBrowserState").mockResolvedValue(makeBrowserState());
    const setFieldSpy = vi.spyOn(ipc.Settings, "setSettingField").mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState({
        ready: false,
        busy: false,
        badgeLabel: "未安装",
        badgeTone: "warning",
        missingHint: "以下勾选平台尚未添加账号：千问",
      }),
    });

    renderPage(<BrowserPage />);

    expect(screen.queryByTestId("pool-summary-bar")).not.toBeInTheDocument();
    expect(screen.getByTestId("browser-missing-hint")).toHaveTextContent(
      "以下勾选平台尚未添加账号：千问",
    );
    expect(screen.queryByTestId("browser-install-btn")).not.toBeInTheDocument();

    const goSettingsBtn = screen.getByTestId("browser-go-settings-btn");
    expect(goSettingsBtn).toHaveTextContent("前往设置安装");
    fireEvent.click(goSettingsBtn);
    await waitFor(() => {
      expect(setTabSpy).toHaveBeenCalledWith(TAB_SETTINGS);
      expect(setFieldSpy).toHaveBeenCalledWith("tab", "2");
    });
  });

  it("shows shared-exit warning in account pool, respects platform filter, and opens send interval settings", async () => {
    vi.spyOn(ipc, "isMyGoRuntime").mockReturnValue(true);
    const setTabSpy = vi.spyOn(ipc.Core, "setTab").mockResolvedValue(undefined);
    vi.spyOn(ipc.Core, "getShellState").mockResolvedValue({
      ...useAppStore.getState().shell,
      tab: TAB_SETTINGS,
    });
    vi.spyOn(ipc.Settings, "getSettingsState").mockResolvedValue(makeSettingsState({ tab: 1 }));
    vi.spyOn(ipc.Browser, "getBrowserState").mockResolvedValue(makeBrowserState());
    const setFieldSpy = vi.spyOn(ipc.Settings, "setSettingField").mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState({
        sharedExitHints: [
          {
            platform: "豆包",
            message: "当前有 2 个豆包账号共用本机直连出口，建议配置独立代理或增大发送间隔以减少触发验证",
          },
          {
            platform: "千问",
            message: "当前有 2 个千问账号共用同一代理出口，建议配置独立代理或增大发送间隔以减少触发验证",
          },
        ],
      }),
    });

    renderPage(<BrowserPage />);

    expect(screen.getByTestId("browser-shared-exit-hint-豆包")).toHaveTextContent(
      "2 个豆包账号共用本机直连出口",
    );
    expect(screen.getByTestId("browser-shared-exit-hint-千问")).toHaveTextContent(
      "2 个千问账号共用同一代理出口",
    );

    const filterGroup = screen.getByTestId("browser-platform-filter");
    fireEvent.click(within(filterGroup).getByRole("tab", { name: "千问" }));
    expect(screen.queryByTestId("browser-shared-exit-hint-豆包")).not.toBeInTheDocument();
    expect(screen.getByTestId("browser-shared-exit-hint-千问")).toHaveTextContent(
      "2 个千问账号共用同一代理出口",
    );

    fireEvent.click(screen.getByTestId("browser-shared-exit-interval-btn"));
    await waitFor(() => {
      expect(setTabSpy).toHaveBeenCalledWith(TAB_SETTINGS);
      expect(setFieldSpy).toHaveBeenCalledWith("tab", "1");
    });
  });

  it("allows closing shared-exit warning banner, preserves dismissal across remount, and re-shows on changed message", () => {
    const dismissSpy = vi
      .spyOn(ipc.Browser, "dismissSharedExitHints")
      .mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState({
        sharedExitHints: [
          {
            platform: "豆包",
            message: "当前有 2 个豆包账号共用本机直连出口，建议配置独立代理或增大发送间隔以减少触发验证",
          },
          {
            platform: "千问",
            message: "当前有 2 个千问账号共用本机直连出口，建议配置独立代理或增大发送间隔以减少触发验证",
          },
        ],
      }),
    });

    const view = renderPage(<BrowserPage />);

    // Filter to 千问 and close only 千问's visible warning
    const filterGroup = screen.getByTestId("browser-platform-filter");
    fireEvent.click(within(filterGroup).getByRole("tab", { name: "千问" }));
    fireEvent.click(screen.getByTestId("browser-shared-exit-dismiss-btn"));

    expect(dismissSpy).toHaveBeenCalledWith(["千问"]);
    expect(screen.queryByTestId("browser-shared-exit-hint")).not.toBeInTheDocument();

    // Switching back to 全部 still shows 豆包, then closing dismisses 豆包 too
    fireEvent.click(within(filterGroup).getByRole("tab", { name: "全部" }));
    expect(screen.getByTestId("browser-shared-exit-hint-豆包")).toBeInTheDocument();
    expect(screen.queryByTestId("browser-shared-exit-hint-千问")).not.toBeInTheDocument();

    fireEvent.click(screen.getByTestId("browser-shared-exit-dismiss-btn"));
    expect(dismissSpy).toHaveBeenLastCalledWith(["豆包"]);
    expect(screen.queryByTestId("browser-shared-exit-hint")).not.toBeInTheDocument();

    // Unmounting and remounting (simulating tab switch) keeps the warning closed
    view.unmount();
    renderPage(<BrowserPage />);
    expect(screen.queryByTestId("browser-shared-exit-hint")).not.toBeInTheDocument();

    // Updating the warning message (e.g. a 3rd account added) re-shows the new warning
    act(() => {
      useAppStore.setState({
        browser: makeBrowserState({
          sharedExitHints: [
            {
              platform: "豆包",
              message: "当前有 3 个豆包账号共用本机直连出口，建议配置独立代理或增大发送间隔以减少触发验证",
            },
          ],
        }),
      });
    });
    expect(screen.getByTestId("browser-shared-exit-hint-豆包")).toHaveTextContent(
      "3 个豆包账号共用本机直连出口",
    );
  });

  it("opens rename modal on account click with IME support, Escape cancel, and Enter/Save commit", () => {
    const commitSpy = vi
      .spyOn(ipc.Browser, "commitBrowserRename")
      .mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState(),
    });

    renderPage(<BrowserPage />);

    // Click account name to open rename modal dialog
    fireEvent.click(screen.getByText("豆包主号"));
    expect(screen.getByTestId("browser-rename-dialog")).toBeInTheDocument();
    const input = screen.getByTestId("browser-name-1") as HTMLInputElement;
    expect(input.value).toBe("豆包主号");

    // Simulate CJK IME editing and cancel via Escape without committing
    fireEvent.compositionStart(input);
    fireEvent.change(input, { target: { value: "豆包主号x" } });
    fireEvent.compositionEnd(input, { target: { value: "豆包主力A" } });
    act(() => {
      expect(dispatchTopEscape()).toBe(true);
    });
    expect(screen.queryByTestId("browser-rename-dialog")).not.toBeInTheDocument();
    expect(commitSpy).not.toHaveBeenCalled();

    // Reopen resets draft to current name and commits via Enter
    fireEvent.click(screen.getByText("豆包主号"));
    const reopened = screen.getByTestId("browser-name-1") as HTMLInputElement;
    expect(reopened.value).toBe("豆包主号");
    fireEvent.compositionStart(reopened);
    fireEvent.change(reopened, { target: { value: "豆包主号x" } });
    fireEvent.compositionEnd(reopened, { target: { value: "豆包主力A" } });
    fireEvent.keyDown(reopened, { key: "Enter" });
    expect(commitSpy).toHaveBeenCalledWith(1, "豆包主力A");
    expect(screen.queryByTestId("browser-rename-dialog")).not.toBeInTheDocument();

    // Also supports committing via Save button
    fireEvent.click(screen.getByText("豆包主号"));
    const saveInput = screen.getByTestId("browser-name-1") as HTMLInputElement;
    fireEvent.change(saveInput, { target: { value: "豆包主力B" } });
    fireEvent.click(screen.getByTestId("browser-rename-save-btn"));
    expect(commitSpy).toHaveBeenCalledWith(1, "豆包主力B");
    expect(screen.queryByTestId("browser-rename-dialog")).not.toBeInTheDocument();
  });

  it("edits the selected account fingerprint and keeps the dialog open on validation failure", async () => {
    const saved = { lang: "en-US", timezone: "UTC", windowWidth: 0, windowHeight: 0, colorScheme: "" };
    vi.spyOn(ipc.Browser, "getAccountFingerprint").mockResolvedValue({
      preferences: saved,
      device: { hardwareConcurrency: 10, deviceMemory: 8, screenWidth: 1512, screenHeight: 982, devicePixelRatio: 2 },
    });
    const save = vi.spyOn(ipc.Browser, "saveAccountFingerprint")
      .mockRejectedValueOnce(new Error("时区无效")).mockResolvedValueOnce(undefined);
    useAppStore.setState({ browser: makeBrowserState({ rows: [makeBrowserRow({ id: 7, name: "测试号" })] }) });
    renderPage(<BrowserPage />);
    openAccountMenu(7);
    fireEvent.click(screen.getByRole("menuitem", { name: "指纹设置" }));
    const timezone = await screen.findByLabelText("时区");
    expect(timezone).toHaveValue("UTC");
    const device = screen.getByLabelText("设备预设");
    expect(device).toHaveTextContent("10 核");
    expect(device).toHaveTextContent("8 GB");
    expect(device).toHaveTextContent("1512 × 982");
    expect(device).toHaveTextContent(/缩放\s*200%/);
    fireEvent.change(timezone, { target: { value: "invalid" } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("时区无效");
    fireEvent.change(timezone, { target: { value: "Asia/Shanghai" } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(save).toHaveBeenLastCalledWith(7, { ...saved, timezone: "Asia/Shanghai" });
  });

  it("shows unassigned hardware and validates the window before saving preferences", async () => {
    const saved = { lang: "", timezone: "", windowWidth: 0, windowHeight: 0, colorScheme: "" };
    vi.spyOn(ipc.Browser, "getAccountFingerprint").mockResolvedValue({ preferences: saved });
    const save = vi.spyOn(ipc.Browser, "saveAccountFingerprint").mockResolvedValue(undefined);
    useAppStore.setState({ browser: makeBrowserState({ rows: [makeBrowserRow({ id: 8, name: "未启动" })] }) });
    renderPage(<BrowserPage />);
    openAccountMenu(8);
    fireEvent.click(screen.getByRole("menuitem", { name: "指纹设置" }));
    expect(await screen.findByText(/首次启动 Chromium/)).toBeInTheDocument();
    expect(screen.queryByLabelText("设备预设")).not.toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("窗口宽度（像素）"), { target: { value: "1200" } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));
    expect(screen.getByRole("alert")).toHaveTextContent("窗口宽高须同时留空");
    expect(save).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText("窗口高度（像素）"), { target: { value: "800" } });
    const lang = screen.getByLabelText("语言");
    fireEvent.compositionStart(lang);
    fireEvent.change(lang, { target: { value: "zh-CN" } });
    fireEvent.compositionEnd(lang);
    fireEvent.click(screen.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(save).toHaveBeenCalledWith(8, { ...saved, lang: "zh-CN", windowWidth: 1200, windowHeight: 800 });
  });

  it("shows error feedback when saveAccountProxy fails and closes on success", async () => {
    const proxySpy = vi
      .spyOn(ipc.Browser, "saveAccountProxy")
      .mockRejectedValueOnce(new Error("代理格式无效，请填 http://主机:端口"))
      .mockResolvedValueOnce(undefined);

    useAppStore.setState({
      browser: makeBrowserState({ rows: [makeBrowserRow({ id: 7, name: "代理测试号" })] }),
    });

    renderPage(<BrowserPage />);

    const proxyBtn = screen.getByTestId("browser-proxy-btn-7");
    expect(proxyBtn).toHaveTextContent("跟随全局");
    fireEvent.click(proxyBtn);
    expect(screen.getByTestId("browser-proxy-dialog")).toBeInTheDocument();
    act(() => {
      expect(dispatchTopEscape()).toBe(true);
    });
    expect(screen.queryByTestId("browser-proxy-dialog")).not.toBeInTheDocument();

    fireEvent.click(proxyBtn);
    expect(screen.getByTestId("browser-proxy-dialog")).toBeInTheDocument();
    const proxyInput = screen.getByTestId("browser-proxy-input-7") as HTMLInputElement;

    fireEvent.change(proxyInput, { target: { value: "bad-proxy" } });
    fireEvent.click(screen.getByRole("button", { name: "保存代理" }));

    await waitFor(() => {
      expect(screen.getByTestId("browser-proxy-err-7")).toHaveTextContent(
        "代理格式无效，请填 http://主机:端口",
      );
    });
    expect(screen.getByTestId("browser-proxy-dialog")).toBeInTheDocument();
    expect(screen.getByTestId("browser-proxy-input-7")).toBeInTheDocument();

    fireEvent.change(proxyInput, { target: { value: "http://127.0.0.1:7890" } });
    fireEvent.click(screen.getByRole("button", { name: "保存代理" }));

    await waitFor(() => {
      expect(screen.queryByTestId("browser-proxy-dialog")).not.toBeInTheDocument();
    });
    expect(screen.queryByTestId("browser-proxy-input-7")).not.toBeInTheDocument();
    expect(proxySpy).toHaveBeenNthCalledWith(2, 7, "http://127.0.0.1:7890");
  });

  it("renders unified account table with header select-all and opens modal to create accounts", () => {
    const createSpy = vi.spyOn(ipc.Browser, "createBrowser").mockResolvedValue(undefined);
    const toggleAllSpy = vi
      .spyOn(ipc.Browser, "toggleAllBrowserChecks")
      .mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState(),
    });

    renderPage(<BrowserPage />);

    // Unified table present and creation form hidden inside modal until clicked
    expect(screen.getByTestId("browser-account-table")).toBeInTheDocument();
    expect(screen.queryByText("Fingerprint")).not.toBeInTheDocument();
    expect(screen.queryByTestId("browser-new-name")).not.toBeInTheDocument();

    // Header select-all checkbox delegates to toggleAllBrowserChecks
    fireEvent.click(screen.getByTestId("browser-select-all"));
    expect(toggleAllSpy).toHaveBeenCalledWith(true);

    // Open modal, verify Escape priority-40 dismissal, reopen and submit
    fireEvent.click(screen.getByTestId("browser-new-btn"));
    expect(screen.getByTestId("browser-new-dialog")).toBeInTheDocument();
    act(() => {
      expect(dispatchTopEscape()).toBe(true);
    });
    expect(screen.queryByTestId("browser-new-dialog")).not.toBeInTheDocument();

    // Filter to 千问 first so default platform inside modal preselects 千问
    fireEvent.click(screen.getByRole("tab", { name: "千问" }));
    fireEvent.click(screen.getByTestId("browser-new-btn"));
    expect(screen.getByTestId("browser-new-platform-千问")).toHaveAttribute(
      "aria-checked",
      "true",
    );
    expect(screen.queryByTestId("browser-new-name")).not.toBeInTheDocument();

    fireEvent.click(screen.getByTestId("browser-create-btn"));
    expect(createSpy).toHaveBeenCalledWith("千问", "");
    expect(screen.queryByTestId("browser-new-dialog")).not.toBeInTheDocument();
  });

  it("renders empty-state create CTA when pool has no accounts", () => {
    const createSpy = vi.spyOn(ipc.Browser, "createBrowser").mockResolvedValue(undefined);
    useAppStore.setState({
      browser: makeBrowserState({ rows: [] }),
    });

    renderPage(<BrowserPage />);

    expect(screen.queryByTestId("browser-account-table")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("browser-empty-new-btn"));
    expect(screen.getByTestId("browser-new-dialog")).toBeInTheDocument();
    expect(screen.queryByTestId("browser-new-name")).not.toBeInTheDocument();

    fireEvent.click(screen.getByTestId("browser-create-btn"));
    expect(createSpy).toHaveBeenCalledWith("豆包", "");
  });

  it("renders Qwen pool status strip, per-row credits/refresh/concurrency telemetry, and sync/stop actions", async () => {
    const syncQwenSpy = vi.spyOn(ipc.Browser, "syncQwenStatus").mockResolvedValue(undefined);
    const stopQwenSpy = vi.spyOn(ipc.Browser, "stopSyncQwenStatus").mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState({
        providers: buildDefaultProviderSettings({
          qianwen: { concurrencyAuto: true, concurrencyMax: 3 },
        }),
        rows: [
          makeBrowserRow({ id: 1, platform: "豆包", name: "豆包主号" }),
          makeBrowserRow({
            id: 2,
            platform: "千问",
            name: "千问1号",
            todayCount: 4,
            usagePct: 23,
            usageLabel: "余 31/40 积分",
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
            creditsSyncedLabel: "12:15 同步",
          }),
          makeBrowserRow({
            id: 3,
            platform: "千问",
            name: "千问2号",
            todayCount: 6,
            usagePct: 100,
            usageLabel: "0/40 积分 · 已耗尽",
            creditsSynced: true,
            creditsRemain: 0,
            creditsTotal: 40,
            creditCost: 1,
            creditsResetAt: 1796241060,
            creditsResetLabel: "12-03 03:51 到期",
            creditsCycle: "7d",
            creditsCycleLabel: "7日周期",
            memberTier: "free",
            memberLabel: "免费套餐",
            concurrencyLimit: 6,
            concurrencyLabel: "单号≤6(建议2)",
            creditsSyncedLabel: "12:10 同步",
          }),
        ],
      }),
    });

    const { rerender } = renderPage(<BrowserPage />);

    expect(screen.queryByTestId("qwen-pool-overview")).not.toBeInTheDocument();
    expect(screen.getByTestId("browser-platform-concurrency-2")).toHaveTextContent("调度上限 3");
    expect(screen.getByTestId("browser-qwen-credits-2")).toHaveTextContent("余 31 / 40 积分");
    expect(screen.getByTestId("browser-row-2")).toHaveTextContent("约 31 张");
    expect(screen.getByTestId("browser-qwen-meta-2")).toHaveTextContent(
      "今日 23:59 刷新 1分/张 单号≤6(建议2) 今日 4 次 12:15 同步",
    );
    expect(screen.getByTestId("browser-qwen-credits-3")).toHaveTextContent("0 / 40 积分 已耗尽");
    expect(screen.getByTestId("browser-qwen-meta-3")).toHaveTextContent("12-03 03:51 到期");

    fireEvent.click(screen.getByTestId("browser-sync-qwen-row-2"));
    expect(syncQwenSpy).toHaveBeenCalledWith([2]);

    act(() => {
      useAppStore.setState({
        browser: makeBrowserState({
          batchActive: true,
          batchKind: "syncing_status",
          batchText: "正在同步千问状态：1/2",
          rows: [
            makeBrowserRow({
              id: 2,
              platform: "千问",
              name: "千问一号",
              pending: true,
              pendingOp: "syncing_status",
            }),
          ],
        }),
      });
    });
    rerender(<BrowserPage />);
    expect(screen.getByText("同步状态中")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("browser-stop-sync-qwen-btn"));
    expect(stopQwenSpy).toHaveBeenCalledTimes(1);
  });

  it("renders Doubao per-row subscription/window/limit/concurrency telemetry and sync/stop actions inside table", async () => {
    const syncAccountSpy = vi.spyOn(ipc.Browser, "syncAccountStatus").mockResolvedValue(undefined);
    const stopAccountSpy = vi.spyOn(ipc.Browser, "stopSyncAccountStatus").mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState({
        providers: buildDefaultProviderSettings({
          doubao: { concurrencyAuto: true, concurrencyMax: 4 },
        }),
        rows: [
          makeBrowserRow({
            id: 21,
            platform: "豆包",
            name: "豆包1号",
            todayCount: 5,
            usagePct: 24,
            usageLabel: "窗口已用 24%",
            creditsSynced: true,
            creditsRemain: -1,
            creditsTotal: 0,
            memberTier: "free",
            memberLabel: "免费体验",
            usagePercent: 24,
            platformLimited: false,
            resetCardCount: 0,
            creditsSyncedLabel: "13:15 同步",
          }),
          makeBrowserRow({
            id: 22,
            platform: "豆包",
            name: "豆包2号",
            todayCount: 10,
            usagePct: 6,
            usageLabel: "余 8420/9000 额度",
            creditsSynced: true,
            creditsRemain: 8420,
            creditsTotal: 9000,
            creditsResetAt: 1798387140,
            creditsResetLabel: "12-27 23:59 到期",
            creditsCycle: "monthly",
            creditsCycleLabel: "会员月度",
            memberTier: "vip",
            memberLabel: "标准订阅",
            usagePercent: 6,
            platformLimited: false,
            resetCardCount: 1,
            creditsSyncedLabel: "13:10 同步",
          }),
        ],
      }),
    });

    const { rerender } = renderPage(<BrowserPage />);

    expect(screen.queryByTestId("doubao-pool-overview")).not.toBeInTheDocument();
    expect(screen.getByTestId("browser-platform-concurrency-21")).toHaveTextContent("调度上限 4");
    expect(screen.getByTestId("browser-doubao-status-21")).toHaveTextContent("窗口已用 24%");
    expect(screen.getByTestId("browser-doubao-meta-21")).toHaveTextContent(
      "今日 5 次 重置卡 0 张 13:15 同步",
    );
    expect(screen.getByTestId("browser-doubao-status-22")).toHaveTextContent("余 8420 / 9000 额度");
    expect(screen.getByTestId("browser-doubao-meta-22")).toHaveTextContent(
      "12-27 23:59 到期 窗口 6% 重置卡 1 张 今日 10 次 13:10 同步",
    );

    fireEvent.click(screen.getByTestId("browser-sync-doubao-row-21"));
    expect(syncAccountSpy).toHaveBeenCalledWith([21]);

    act(() => {
      useAppStore.setState({
        browser: makeBrowserState({
          batchActive: true,
          batchKind: "syncing_status",
          batchText: "正在同步豆包状态：1/2",
          rows: [
            makeBrowserRow({
              id: 21,
              platform: "豆包",
              name: "猪大派",
              pending: true,
              pendingOp: "syncing_status",
            }),
          ],
        }),
      });
    });
    rerender(<BrowserPage />);
    expect(screen.getByText("同步状态中")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("browser-stop-sync-qwen-btn"));
    expect(stopAccountSpy).toHaveBeenCalledTimes(1);
  });

  it("renders Gemini per-row remaining quota/reset/plan/concurrency telemetry and sync/stop actions inside table", async () => {
    const syncGeminiSpy = vi.spyOn(ipc.Browser, "syncGeminiStatus").mockResolvedValue(undefined);
    const stopGeminiSpy = vi.spyOn(ipc.Browser, "stopSyncGeminiStatus").mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState({
        providers: buildDefaultProviderSettings({
          gemini: { concurrencyAuto: true, concurrencyMax: 4 },
        }),
        rows: [
          makeBrowserRow({
            id: 10,
            platform: "Gemini",
            name: "Alice Wang",
            todayCount: 3,
            usagePct: 15,
            usageLabel: "余 85%",
            creditsSynced: true,
            creditsRemain: 85,
            creditsTotal: 100,
            creditsResetAt: 1795771800,
            creditsResetLabel: "今日 17:30 刷新",
            creditsCycle: "5h",
            creditsCycleLabel: "5小时窗口",
            memberTier: "pro",
            memberLabel: "AI Pro",
            creditsSyncedLabel: "12:15 同步",
          }),
          makeBrowserRow({
            id: 11,
            platform: "Gemini",
            name: "bob@gmail.com",
            todayCount: 8,
            usagePct: 100,
            usageLabel: "剩余 0% · 已耗尽",
            creditsSynced: true,
            creditsRemain: 0,
            creditsTotal: 100,
            creditsResetAt: 1796241060,
            creditsResetLabel: "12-03 03:51 刷新",
            creditsCycle: "weekly",
            creditsCycleLabel: "每周上限",
            memberTier: "free",
            memberLabel: "免费版",
            creditsSyncedLabel: "12:10 同步",
          }),
        ],
      }),
    });

    const { rerender } = renderPage(<BrowserPage />);

    expect(screen.queryByTestId("gemini-pool-overview")).not.toBeInTheDocument();
    expect(screen.getByTestId("browser-platform-concurrency-10")).toHaveTextContent("调度上限 4");
    expect(screen.getByTestId("browser-gemini-quota-10")).toHaveTextContent("余 85%");
    expect(screen.getByTestId("browser-gemini-meta-10")).toHaveTextContent(
      "5小时窗口 今日 17:30 刷新 今日 3 次 12:15 同步",
    );
    expect(screen.getByTestId("browser-gemini-quota-11")).toHaveTextContent("剩余 0% 已耗尽");
    expect(screen.getByTestId("browser-gemini-meta-11")).toHaveTextContent("每周上限 12-03 03:51 刷新");

    fireEvent.click(screen.getByTestId("browser-sync-gemini-row-10"));
    expect(syncGeminiSpy).toHaveBeenCalledWith([10]);

    act(() => {
      useAppStore.setState({
        browser: makeBrowserState({
          batchActive: true,
          batchKind: "syncing_status",
          batchText: "正在同步 Gemini 状态：1/2",
          rows: [
            makeBrowserRow({
              id: 10,
              platform: "Gemini",
              name: "Alice Wang",
              pending: true,
              pendingOp: "syncing_status",
            }),
          ],
        }),
      });
    });
    rerender(<BrowserPage />);
    expect(screen.getByText("同步状态中")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("browser-stop-sync-qwen-btn"));
    expect(stopGeminiSpy).toHaveBeenCalledTimes(1);
  });

  it("supports quick, batch, stop, and rename-dialog account username sync", async () => {
    const syncSpy = vi.spyOn(ipc.Browser, "syncAccountUsernames").mockResolvedValue(undefined);
    const stopSpy = vi.spyOn(ipc.Browser, "stopSyncAccountUsernames").mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState({
        rows: [
          makeBrowserRow({ id: 1, platform: "豆包", name: "老豆包" }),
          makeBrowserRow({ id: 2, platform: "千问", name: "老千问" }),
        ],
      }),
    });

    const { rerender } = renderPage(<BrowserPage />);

    // Quick sync button syncs all currently visible rows
    expect(screen.getByTestId("browser-quick-sync-names-btn")).toHaveTextContent("同步");
    fireEvent.click(screen.getByTestId("browser-quick-sync-names-btn"));
    expect(syncSpy).toHaveBeenCalledWith([1, 2]);

    // Rename dialog also provides a single-account re-fetch button
    fireEvent.click(screen.getByRole("button", { name: "老豆包" }));
    expect(screen.getByTestId("browser-rename-dialog")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("browser-rename-sync-btn"));
    expect(syncSpy).toHaveBeenCalledWith([1]);
    expect(screen.queryByTestId("browser-rename-dialog")).not.toBeInTheDocument();

    // Checked rows show batch sync button
    act(() => {
      useAppStore.setState({
        browser: makeBrowserState({
          checkedCount: 1,
          rows: [
            makeBrowserRow({ id: 1, platform: "豆包", name: "老豆包", checked: false }),
            makeBrowserRow({ id: 2, platform: "千问", name: "老千问", checked: true }),
          ],
        }),
      });
    });
    rerender(<BrowserPage />);
    expect(screen.getByRole("button", { name: "清空已选的 1 个账号" })).toHaveTextContent("已选 1");
    expect(screen.getByTestId("browser-batch-sync-names-btn")).toHaveTextContent("同步");
    fireEvent.click(screen.getByTestId("browser-batch-sync-names-btn"));
    expect(syncSpy).toHaveBeenCalledWith([2]);

    // Active syncing state displays stop button and row pending text
    act(() => {
      useAppStore.setState({
        browser: makeBrowserState({
          batchActive: true,
          batchKind: "syncing",
          batchText: "正在同步用户名：0/1（已更新 0）",
          rows: [
            makeBrowserRow({
              id: 2,
              platform: "千问",
              name: "老千问",
              pending: true,
              pendingOp: "syncing",
            }),
          ],
        }),
      });
    });
    rerender(<BrowserPage />);
    expect(screen.getByText("同步中")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("browser-stop-sync-names-btn"));
    expect(stopSpy).toHaveBeenCalledTimes(1);
  });

  it("prompts with a warning dialog before deleting an account", () => {
    const actionSpy = vi.spyOn(ipc.Browser, "browserRowAction").mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState({
        rows: [
          makeBrowserRow({ id: 1, platform: "豆包", name: "主力号", isRunning: true }),
        ],
      }),
    });

    renderPage(<BrowserPage />);

    // Clicking delete must open warning confirmation dialog without deleting immediately
    openAccountMenu(1);
    fireEvent.click(screen.getByTestId("browser-delete-btn-1"));
    expect(actionSpy).not.toHaveBeenCalled();

    const dialog = screen.getByTestId("browser-delete-dialog");
    expect(dialog).toBeInTheDocument();
    expect(dialog).toHaveTextContent("豆包 账号「主力号」");
    expect(dialog).toHaveTextContent("清理本地浏览器数据与登录状态");
    expect(dialog).toHaveTextContent("确认删除将立即停止窗口");

    // Canceling or Escape dismisses without calling backend delete
    fireEvent.click(screen.getByRole("button", { name: "取消" }));
    expect(screen.queryByTestId("browser-delete-dialog")).not.toBeInTheDocument();
    expect(actionSpy).not.toHaveBeenCalled();

    openAccountMenu(1);
    fireEvent.click(screen.getByTestId("browser-delete-btn-1"));
    expect(screen.getByTestId("browser-delete-dialog")).toBeInTheDocument();
    act(() => {
      expect(dispatchTopEscape()).toBe(true);
    });
    expect(screen.queryByTestId("browser-delete-dialog")).not.toBeInTheDocument();
    expect(actionSpy).not.toHaveBeenCalled();

    // Confirming triggers delete IPC and closes dialog
    openAccountMenu(1);
    fireEvent.click(screen.getByTestId("browser-delete-btn-1"));
    fireEvent.click(screen.getByTestId("browser-delete-confirm-btn"));
    expect(actionSpy).toHaveBeenCalledWith(1, "delete");
    expect(screen.queryByTestId("browser-delete-dialog")).not.toBeInTheDocument();
  });

  it("renders icon-only view button in the actions column rather than the account column", () => {
    const drawerSpy = vi.spyOn(ipc.Browser, "openBrowserDrawer").mockResolvedValue(undefined);
    useAppStore.setState({
      browser: makeBrowserState({
        rows: [makeBrowserRow({ id: 3, platform: "豆包", name: "视窗号" })],
      }),
    });

    renderPage(<BrowserPage />);

    const rowEl = screen.getByTestId("browser-row-3");
    const cells = rowEl.querySelectorAll("td");
    const accountCell = cells[2];
    const actionsCell = cells[cells.length - 1];
    const viewBtn = screen.getByTestId("browser-view-btn-3");

    expect(accountCell).not.toContainElement(viewBtn);
    expect(actionsCell).toContainElement(viewBtn);
    expect(viewBtn).toHaveTextContent("");
    expect(screen.queryByText("可视")).not.toBeInTheDocument();

    fireEvent.click(viewBtn);
    expect(drawerSpy).toHaveBeenCalledWith(3);
  });

  it("renders enable/disable switch in the leftmost column instead of action text button", () => {
    const actionSpy = vi.spyOn(ipc.Browser, "browserRowAction").mockResolvedValue(undefined);
    useAppStore.setState({
      browser: makeBrowserState({
        rows: [
          makeBrowserRow({ id: 1, platform: "豆包", name: "正常号", disabled: false }),
          makeBrowserRow({ id: 2, platform: "千问", name: "停用号", disabled: true }),
        ],
      }),
    });

    renderPage(<BrowserPage />);

    const row1Cells = screen.getByTestId("browser-row-1").querySelectorAll("td");
    const row2Cells = screen.getByTestId("browser-row-2").querySelectorAll("td");
    const toggle1 = screen.getByTestId("browser-toggle-1");
    const toggle2 = screen.getByTestId("browser-toggle-2");

    expect(row1Cells[0].querySelector('[role="checkbox"]')).toBeInTheDocument();
    expect(row1Cells[1]).toContainElement(toggle1);
    expect(row2Cells[1]).toContainElement(toggle2);
    expect(toggle1).toHaveAttribute("aria-checked", "true");
    expect(toggle2).toHaveAttribute("aria-checked", "false");
    expect(screen.queryByRole("button", { name: "禁用" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "启用" })).not.toBeInTheDocument();

    fireEvent.click(toggle1);
    expect(actionSpy).toHaveBeenCalledWith(1, "toggleDisabled");
    fireEvent.click(toggle2);
    expect(actionSpy).toHaveBeenCalledWith(2, "toggleDisabled");
  });

  it("shows 打开/打开登录 when closed and 关闭 when running", () => {
    const actionSpy = vi.spyOn(ipc.Browser, "browserRowAction").mockResolvedValue(undefined);
    useAppStore.setState({
      browser: makeBrowserState({
        rows: [
          makeBrowserRow({ id: 1, name: "已登未开", isLoggedIn: true, isRunning: false }),
          makeBrowserRow({ id: 2, name: "未登未开", isLoggedIn: false, isRunning: false }),
          makeBrowserRow({ id: 3, name: "已开窗口", isLoggedIn: true, isRunning: true }),
        ],
      }),
    });

    renderPage(<BrowserPage />);

    const openBtn = within(screen.getByTestId("browser-row-1")).getByRole("button", { name: "打开" });
    expect(openBtn).toHaveTextContent("");
    fireEvent.click(openBtn);
    expect(actionSpy).toHaveBeenCalledWith(1, "launch");

    const loginBtn = within(screen.getByTestId("browser-row-2")).getByRole("button", {
      name: "打开登录",
    });
    expect(loginBtn).toHaveTextContent("");
    fireEvent.click(loginBtn);
    expect(actionSpy).toHaveBeenCalledWith(2, "launch");

    const closeBtn = within(screen.getByTestId("browser-row-3")).getByRole("button", { name: "关闭" });
    expect(closeBtn).toHaveTextContent("");
    fireEvent.click(closeBtn);
    expect(actionSpy).toHaveBeenCalledWith(3, "stop");

    expect(screen.queryByTestId("browser-delete-btn-1")).not.toBeInTheDocument();
    openAccountMenu(1);
    expect(screen.getByTestId("browser-clear-history-btn-1")).toHaveTextContent("清理对话");
    expect(screen.getByTestId("browser-delete-btn-1")).toHaveTextContent("删除账号");
  });

  it("supports column sorting across 启用/账号/平台/状态/今日用量/独立代理", () => {
    useAppStore.setState({
      browser: makeBrowserState({
        rows: [
          makeBrowserRow({
            id: 1,
            name: "10",
            platform: "豆包",
            disabled: true,
            health: "已禁用",
            healthTone: "danger",
            todayCount: 12,
            usagePct: 24,
            proxy: "",
          }),
          makeBrowserRow({
            id: 2,
            name: "2",
            platform: "千问",
            disabled: false,
            health: "就绪",
            healthTone: "success",
            todayCount: 0,
            usagePct: 0,
            proxy: "http://127.0.0.1:7890",
          }),
          makeBrowserRow({
            id: 3,
            name: "1",
            platform: "豆包",
            disabled: false,
            health: "运行中",
            healthTone: "success",
            todayCount: 4,
            usagePct: 8,
            proxy: "http://127.0.0.1:7891",
          }),
        ],
      }),
    });

    renderPage(<BrowserPage />);

    const getRowOrder = () =>
      screen
        .getAllByTestId(/^browser-row-\d+$/)
        .map((el) => el.getAttribute("data-testid"));

    const sortPlatformBtn = screen.getByTestId("browser-sort-platform");
    // Default sort is platform ascending (豆包 before 千问, natural account name tie-breaker)
    // and sorting alone must not render a top summary bar or sort chip.
    expect(sortPlatformBtn.closest("th")).toHaveAttribute("aria-sort", "ascending");
    expect(getRowOrder()).toEqual(["browser-row-3", "browser-row-1", "browser-row-2"]);
    expect(screen.queryByTestId("browser-active-filters-bar")).not.toBeInTheDocument();
    expect(screen.queryByTestId("browser-active-sort-chip")).not.toBeInTheDocument();

    // Toggling 平台 switches between desc and asc cleanly without adding a summary bar
    fireEvent.click(sortPlatformBtn);
    expect(sortPlatformBtn.closest("th")).toHaveAttribute("aria-sort", "descending");
    expect(getRowOrder()).toEqual(["browser-row-2", "browser-row-3", "browser-row-1"]);
    expect(screen.queryByTestId("browser-active-filters-bar")).not.toBeInTheDocument();

    fireEvent.click(sortPlatformBtn);
    expect(sortPlatformBtn.closest("th")).toHaveAttribute("aria-sort", "ascending");
    expect(getRowOrder()).toEqual(["browser-row-3", "browser-row-1", "browser-row-2"]);

    // Natural sort by 账号 ("1", "2", "10"), then desc, then back to default platform asc
    const sortAccountBtn = screen.getByTestId("browser-sort-account");
    fireEvent.click(sortAccountBtn);
    expect(sortAccountBtn.closest("th")).toHaveAttribute("aria-sort", "ascending");
    expect(getRowOrder()).toEqual(["browser-row-3", "browser-row-2", "browser-row-1"]);
    expect(screen.queryByTestId("browser-active-filters-bar")).not.toBeInTheDocument();

    fireEvent.click(sortAccountBtn);
    expect(sortAccountBtn.closest("th")).toHaveAttribute("aria-sort", "descending");
    expect(getRowOrder()).toEqual(["browser-row-1", "browser-row-2", "browser-row-3"]);

    fireEvent.click(sortAccountBtn);
    expect(sortAccountBtn.closest("th")).toHaveAttribute("aria-sort", "none");
    expect(sortPlatformBtn.closest("th")).toHaveAttribute("aria-sort", "ascending");
    expect(getRowOrder()).toEqual(["browser-row-3", "browser-row-1", "browser-row-2"]);

    // Sort by 今日用量 asc -> desc
    const sortUsageBtn = screen.getByTestId("browser-sort-usage");
    fireEvent.click(sortUsageBtn);
    expect(getRowOrder()).toEqual(["browser-row-2", "browser-row-3", "browser-row-1"]);
    fireEvent.click(sortUsageBtn);
    expect(getRowOrder()).toEqual(["browser-row-1", "browser-row-3", "browser-row-2"]);

    // Sort by 启用 (enabled first in asc, tie-broken by account name "1" then "2")
    fireEvent.click(screen.getByTestId("browser-sort-enabled"));
    expect(getRowOrder()).toEqual(["browser-row-3", "browser-row-2", "browser-row-1"]);

    // Sort by 状态 (运行中 -> 就绪 -> 已禁用)
    fireEvent.click(screen.getByTestId("browser-sort-health"));
    expect(getRowOrder()).toEqual(["browser-row-3", "browser-row-2", "browser-row-1"]);

    // Sort by 独立代理 (custom proxies sorted before global), no sort chip shown
    fireEvent.click(screen.getByTestId("browser-sort-proxy"));
    expect(getRowOrder()).toEqual(["browser-row-2", "browser-row-3", "browser-row-1"]);
    expect(screen.queryByTestId("browser-active-filters-bar")).not.toBeInTheDocument();
    expect(screen.queryByTestId("browser-active-sort-chip")).not.toBeInTheDocument();

    // Clearing column sort from popover restores default platform ascending order
    fireEvent.click(screen.getByTestId("browser-filter-btn-proxy"));
    fireEvent.click(screen.getByTestId("browser-col-reset-proxy"));
    expect(sortPlatformBtn.closest("th")).toHaveAttribute("aria-sort", "ascending");
    expect(getRowOrder()).toEqual(["browser-row-3", "browser-row-1", "browser-row-2"]);
  });

  it("selects an account from the row without double-toggling its checkbox or row actions", () => {
    const select = vi.spyOn(ipc.Browser, "toggleBrowserCheck").mockResolvedValue(undefined);
    useAppStore.setState({
      browser: makeBrowserState({ rows: [makeBrowserRow({ id: 42, name: "主账号", checked: false })] }),
    });
    renderPage(<BrowserPage />);
    const row = screen.getByTestId("browser-row-42");
    fireEvent.click(row);
    expect(select).toHaveBeenCalledWith(42, true);
    expect(select).toHaveBeenCalledTimes(1);
    fireEvent.click(within(row).getByRole("checkbox", { name: "选择 主账号" }));
    expect(select).toHaveBeenCalledTimes(2);
    fireEvent.click(screen.getByTestId("browser-proxy-btn-42"));
    expect(select).toHaveBeenCalledTimes(2);
  });

  it("supports column filtering across columns, syncs platform filter, scopes select-all, and resets empty view", () => {
    const toggleCheckSpy = vi
      .spyOn(ipc.Browser, "toggleBrowserCheck")
      .mockResolvedValue(undefined);
    const toggleAllSpy = vi
      .spyOn(ipc.Browser, "toggleAllBrowserChecks")
      .mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState({
        rows: [
          makeBrowserRow({
            id: 1,
            name: "主力豆包",
            email: "main@example.com",
            platform: "豆包",
            disabled: false,
            health: "就绪",
            todayCount: 4,
            usagePct: 8,
            proxy: "http://127.0.0.1:7890",
          }),
          makeBrowserRow({
            id: 2,
            name: "备用千问",
            platform: "千问",
            disabled: false,
            health: "冷却中",
            healthTone: "warning",
            todayCount: 0,
            usagePct: 0,
            proxy: "",
          }),
          makeBrowserRow({
            id: 3,
            name: "禁用千问",
            platform: "千问",
            disabled: true,
            health: "已禁用",
            healthTone: "danger",
            todayCount: 45,
            usagePct: 90,
            proxy: "",
          }),
        ],
      }),
    });

    renderPage(<BrowserPage />);

    // Filter by 启用 -> 仅已启用
    fireEvent.click(screen.getByTestId("browser-filter-btn-enabled"));
    expect(screen.getByTestId("browser-col-popover-enabled")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("browser-filter-enabled-enabled"));
    expect(screen.queryByTestId("browser-row-3")).not.toBeInTheDocument();
    expect(screen.getByTestId("browser-row-1")).toBeInTheDocument();
    expect(screen.getByTestId("browser-row-2")).toBeInTheDocument();

    // Escape closes popover at priority 35
    act(() => {
      expect(dispatchTopEscape()).toBe(true);
    });
    expect(screen.queryByTestId("browser-col-popover-enabled")).not.toBeInTheDocument();

    // Header select-all with active filter toggles only visible filtered rows (1 and 2)
    fireEvent.click(screen.getByTestId("browser-select-all"));
    expect(toggleAllSpy).not.toHaveBeenCalled();
    expect(toggleCheckSpy).toHaveBeenCalledTimes(2);
    expect(toggleCheckSpy).toHaveBeenCalledWith(1, true);
    expect(toggleCheckSpy).toHaveBeenCalledWith(2, true);

    // Filter by 平台 column checkbox syncs with segmented tabs
    fireEvent.click(screen.getByTestId("browser-filter-btn-platform"));
    const doubaoBox = within(screen.getByTestId("browser-filter-platform-豆包")).getByRole(
      "checkbox",
    );
    const qwenIntlBox = within(screen.getByTestId("browser-filter-platform-千问国际")).getByRole(
      "checkbox",
    );
    const geminiBox = within(screen.getByTestId("browser-filter-platform-Gemini")).getByRole(
      "checkbox",
    );
    const jimengBox = within(screen.getByTestId("browser-filter-platform-即梦")).getByRole(
      "checkbox",
    );
    fireEvent.click(doubaoBox); // uncheck 豆包 -> 千问, 千问国际, Gemini & 即梦 remain checked (still "全部")
    const segTabs = screen.getByTestId("browser-platform-filter");
    const allTab = within(segTabs).getByRole("tab", { name: "全部" });
    expect(allTab).toHaveAttribute("aria-selected", "true");
    expect(allTab).toHaveTextContent("全部");
    for (const plat of ["豆包", "千问", "千问国际", "Gemini", "即梦"]) {
      const platTab = within(segTabs).getByRole("tab", { name: plat });
      expect(platTab).toHaveTextContent("");
      expect(platTab.querySelector("img")).toBeInTheDocument();
    }
    fireEvent.click(qwenIntlBox); // uncheck 千问国际
    fireEvent.click(geminiBox); // uncheck Gemini
    fireEvent.click(jimengBox); // uncheck 即梦 -> only 千问 remains checked
    expect(within(segTabs).getByRole("tab", { name: "千问" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.queryByTestId("browser-row-1")).not.toBeInTheDocument();
    expect(screen.getByTestId("browser-row-2")).toBeInTheDocument();

    // Reset all filters
    fireEvent.click(screen.getByTestId("browser-reset-filters-btn"));
    expect(screen.getByTestId("browser-row-1")).toBeInTheDocument();
    expect(screen.getByTestId("browser-row-2")).toBeInTheDocument();
    expect(screen.getByTestId("browser-row-3")).toBeInTheDocument();

    // Filter by 今日用量 (high >= 80%) and 独立代理 (custom) -> empty state with reset CTA
    fireEvent.click(screen.getByTestId("browser-filter-btn-usage"));
    fireEvent.click(screen.getByTestId("browser-filter-usage-high"));
    expect(screen.getByTestId("browser-row-3")).toBeInTheDocument();
    expect(screen.queryByTestId("browser-row-1")).not.toBeInTheDocument();

    fireEvent.click(screen.getByTestId("browser-filter-btn-proxy"));
    fireEvent.click(screen.getByTestId("browser-filter-proxy-custom"));
    expect(screen.queryByTestId("browser-row-3")).not.toBeInTheDocument();
    // Table headers stay mounted in filtered empty state
    expect(screen.getByTestId("browser-account-table")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("browser-empty-reset-filters-btn"));
    expect(screen.getByTestId("browser-row-1")).toBeInTheDocument();
    expect(screen.getByTestId("browser-row-2")).toBeInTheDocument();
    expect(screen.getByTestId("browser-row-3")).toBeInTheDocument();

    // Filter by 账号 keyword & 状态
    fireEvent.click(screen.getByTestId("browser-filter-btn-account"));
    fireEvent.change(screen.getByTestId("browser-filter-account-input"), {
      target: { value: "main@example" },
    });
    expect(screen.getByTestId("browser-row-1")).toBeInTheDocument();
    expect(screen.queryByTestId("browser-row-2")).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId("browser-col-reset-account"));
    expect(screen.getByTestId("browser-row-2")).toBeInTheDocument();

    fireEvent.click(screen.getByTestId("browser-filter-btn-health"));
    const readyCheckbox = within(screen.getByTestId("browser-filter-health-就绪")).getByRole(
      "checkbox",
    );
    fireEvent.click(readyCheckbox);
    expect(screen.queryByTestId("browser-row-1")).not.toBeInTheDocument();
    expect(screen.getByTestId("browser-row-2")).toBeInTheDocument();
    expect(screen.getByTestId("browser-row-3")).toBeInTheDocument();
  });

  it("keeps account controls clear of native buttons with or without the runtime notice", () => {
    useAppStore.setState({
      browser: makeBrowserState({
        ready: true,
        missingHint: "",
      }),
    });

    const { container, rerender } = renderPage(<BrowserPage />);
    const headerTitle = screen.getByText("账号池");
    const paneHeader = headerTitle.closest(".app-drag-region");
    expect(paneHeader).not.toBeNull();
    expect(screen.getByTestId("browser-new-btn").closest(".app-no-drag")).not.toBeNull();

    useAppStore.setState({
      browser: makeBrowserState({
        ready: false,
        missingHint: "",
      }),
    });
    rerender(<BrowserPage />);
    expect(screen.getByText("账号池").closest(".app-floating-toolbar")).toBe(paneHeader);
    expect(container.querySelectorAll(".app-floating-toolbar")).toHaveLength(1);
    expect(screen.getByTestId("browser-go-settings-btn").closest(".app-no-drag")).not.toBeNull();
  });
});

describe("PromptsPage", () => {
  it("restores the kind and reader but keeps the prompt and search text out of the URL", () => {
    useAppStore.setState({ prompts: makePromptsState({ filter: "private-search" }) });
    const first = renderPage(<PromptsPage />);
    fireEvent.click(screen.getByTestId("prompts-kind-filter-洗图"));
    fireEvent.click(screen.getByTestId("prompts-view-reader"));
    expect(decodeURIComponent(window.location.hash)).toContain("promptKind=洗图");
    expect(window.location.hash).toContain("promptView=reader");
    expect(window.location.hash).not.toContain("private-search");
    expect(decodeURIComponent(window.location.hash)).not.toContain("纯白背景");
    first.unmount();

    renderPage(<PromptsPage />);
    expect(screen.getByTestId("prompts-kind-filter-洗图")).toHaveAttribute("aria-selected", "true");
    expect(screen.getByTestId("prompts-reader-view")).toBeInTheDocument();
  });

  it("filters templates by all five categories (including 裂变/通用) and renders newline suffix preview", () => {
    useAppStore.setState({
      prompts: makePromptsState({
        items: [
          ...makePromptsState().items,
          {
            id: "user_2",
            name: "多角度裂变词",
            label: "多角度裂变词",
            kind: "fission",
            kindLbl: "裂变",
            text: "重构视角与场景，保持主体辨识度",
            builtin: false,
          },
          {
            id: "user_3",
            name: "通用质感词",
            label: "通用质感词",
            kind: "",
            kindLbl: "通用",
            text: "画面干净通透",
            builtin: false,
          },
        ],
      }),
    });

    renderPage(<PromptsPage />);

    expect(screen.getByTestId("prompts-filter-count")).toHaveTextContent("4 个");
    expect(screen.queryByTestId("prompts-combined-preview")).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "预览发送内容" }));
    const combinedPreview = screen.getByTestId("prompts-combined-preview");
    expect(combinedPreview).toHaveTextContent("纯白背景，柔和棚拍光影 4K 超清无水印");
    expect(combinedPreview.textContent).toBe("纯白背景，柔和棚拍光影\n4K 超清无水印");

    // Filter to 洗图 only
    fireEvent.click(screen.getByTestId("prompts-kind-filter-洗图"));
    expect(screen.getByTestId("prompts-filter-count")).toHaveTextContent("1 个");
    expect(screen.getByTestId("prompt-item-doubao_wash")).toBeInTheDocument();
    expect(screen.queryByTestId("prompt-item-user_1")).not.toBeInTheDocument();

    // Filter to 裂变 & 通用
    fireEvent.click(screen.getByTestId("prompts-kind-filter-裂变"));
    expect(screen.getByTestId("prompts-filter-count")).toHaveTextContent("1 个");
    expect(screen.getByTestId("prompt-item-user_2")).toBeInTheDocument();

    fireEvent.click(screen.getByTestId("prompts-kind-filter-通用"));
    expect(screen.getByTestId("prompts-filter-count")).toHaveTextContent("1 个");
    expect(screen.getByTestId("prompt-item-user_3")).toBeInTheDocument();
  });

  it("routes apply-to-workbench by template kind (生图->TAB_GEN, 洗图->TAB_WASH, 裂变->TAB_FISSION)", async () => {
    vi.spyOn(ipc, "isMyGoRuntime").mockReturnValue(true);
    const setTabSpy = vi.spyOn(ipc.Core, "setTab").mockResolvedValue(undefined);
    const getShellSpy = vi
      .spyOn(ipc.Core, "getShellState")
      .mockImplementation(async () => useAppStore.getState().shell);
    const getWbSpy = vi
      .spyOn(ipc.Workbench, "getWorkbenchState")
      .mockResolvedValue({} as never);
    const setWbFieldSpy = vi
      .spyOn(ipc.Workbench, "setWorkbenchField")
      .mockResolvedValue(undefined);

    useAppStore.setState({
      prompts: makePromptsState(),
    });

    const { rerender } = renderPage(<PromptsPage />);

    // 1) 生图 -> TAB_GEN
    expect(screen.getByTestId("prompts-apply-btn")).toHaveTextContent("填入自由生图");
    const editorBody = screen.getByTestId("prompts-edit-body") as HTMLTextAreaElement;
    fireEvent.change(editorBody, { target: { value: "极简陶瓷质感产品图" } });
    fireEvent.click(screen.getByTestId("prompts-apply-btn"));

    await waitFor(() => {
      expect(setTabSpy).toHaveBeenCalledWith(TAB_GEN);
      expect(setWbFieldSpy).toHaveBeenCalledWith("prompts", "极简陶瓷质感产品图");
    });
    expect(getShellSpy).toHaveBeenCalled();
    expect(getWbSpy).toHaveBeenCalled();

    // 2) 洗图 -> TAB_WASH
    act(() => {
      useAppStore.setState({
        prompts: makePromptsState({
          selectedId: "doubao_wash",
          selectedName: "洗图",
          selectedKind: "洗图",
          selectedText: "保留主体并重绘为二维手绘风格",
          selectedIsBln: true,
        }),
      });
    });
    rerender(<PromptsPage />);

    expect(screen.getByTestId("prompts-apply-btn")).toHaveTextContent("填入批量洗图");
    expect(screen.getByTestId("prompts-combined-preview")).toHaveTextContent(
      "「洗图」模式发送时不附加全局后缀",
    );
    fireEvent.click(screen.getByTestId("prompts-apply-btn"));

    await waitFor(() => {
      expect(setTabSpy).toHaveBeenCalledWith(TAB_WASH);
      expect(setWbFieldSpy).toHaveBeenCalledWith("prompts", "保留主体并重绘为二维手绘风格");
    });

    // 3) 裂变 -> TAB_FISSION
    act(() => {
      useAppStore.setState({
        prompts: makePromptsState({
          selectedId: "user_fission",
          selectedName: "裂变模板",
          selectedKind: "裂变",
          selectedText: "重构镜头与构图",
          selectedIsBln: false,
        }),
      });
    });
    rerender(<PromptsPage />);

    expect(screen.getByTestId("prompts-apply-btn")).toHaveTextContent("填入裂变图片");
    fireEvent.click(screen.getByTestId("prompts-apply-btn"));

    await waitFor(() => {
      expect(setTabSpy).toHaveBeenCalledWith(TAB_FISSION);
      expect(setWbFieldSpy).toHaveBeenCalledWith("prompts", "重构镜头与构图");
    });
  });

  it("shows the recovery error when a prompt targets an unreadable workspace", async () => {
    vi.spyOn(ipc, "isMyGoRuntime").mockReturnValue(true);
    vi.spyOn(ipc.Core, "setTab").mockResolvedValue(undefined);
    vi.spyOn(ipc.Core, "getShellState").mockImplementation(async () => useAppStore.getState().shell);
    const message = "工作区读取失败，请查看日志";
    vi.spyOn(ipc.Workbench, "getWorkbenchState").mockResolvedValue({ workspaceReadError: message } as never);
    const write = vi.spyOn(ipc.Workbench, "setWorkbenchField").mockResolvedValue(undefined);
    useAppStore.setState({ prompts: makePromptsState(), shell: { ...useAppStore.getState().shell, tab: TAB_PROMPTS } });
    renderPage(<><PromptsPage /><Toaster /></>);
    fireEvent.click(screen.getByTestId("prompts-apply-btn"));
    await waitFor(() => expect(screen.getByTestId("toast-viewport")).toHaveTextContent(message));
    expect(write).not.toHaveBeenCalled();
  });

  it("supports structured reader view, dirty/builtin copy saving, and two-step delete", () => {
    const saveSpy = vi.spyOn(ipc.Prompts, "savePromptEdits").mockResolvedValue(undefined);
    const deleteSpy = vi.spyOn(ipc.Prompts, "deleteUserPrompt").mockResolvedValue(undefined);

    useAppStore.setState({
      prompts: makePromptsState({
        selectedId: "doubao_wash",
        selectedName: "洗图",
        selectedKind: "洗图",
        selectedText: "总原则。\n\n无框优先：去掉外围画框与帷幕。\n\n二维优先：改画成二维手绘插画。",
        selectedIsBln: true,
      }),
    });

    const { rerender } = renderPage(<PromptsPage />);

    // Clean builtin disables save until edited
    const saveBtn = screen.getByTestId("prompts-save-btn");
    expect(saveBtn).toHaveTextContent("另存副本");
    expect(saveBtn).toBeDisabled();

    // Switch to 分段阅读 and inspect parsed sections
    fireEvent.click(screen.getByTestId("prompts-view-reader"));
    const reader = screen.getByTestId("prompts-reader-view");
    expect(reader).toHaveTextContent("无框优先");
    expect(reader).toHaveTextContent("二维优先");

    // Back to 编辑, modify body -> dirty badge lights up & save becomes enabled
    fireEvent.click(screen.getByTestId("prompts-view-edit"));
    fireEvent.change(screen.getByTestId("prompts-edit-body"), {
      target: { value: "修改后的洗图指令" },
    });
    expect(screen.getByTestId("prompts-dirty-badge")).toHaveTextContent("未保存");
    expect(screen.getByTestId("prompts-save-btn")).toBeEnabled();
    fireEvent.click(screen.getByTestId("prompts-save-btn"));
    expect(saveSpy).toHaveBeenCalledWith("洗图", "洗图", "修改后的洗图指令");

    // Switch to user prompt and verify 2-step delete confirmation
    act(() => {
      useAppStore.setState({
        prompts: makePromptsState(),
      });
    });
    rerender(<PromptsPage />);

    fireEvent.keyDown(screen.getByTestId("prompts-more-btn"), { key: "Enter" });
    fireEvent.click(screen.getByTestId("prompts-delete-btn"));
    expect(deleteSpy).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("prompts-delete-confirm-btn"));
    expect(deleteSpy).toHaveBeenCalledTimes(1);
  });

  it("opens new template modal, closes via priority-40 Escape stack, and creates new prompt", () => {
    const createSpy = vi.spyOn(ipc.Prompts, "createNewPrompt").mockResolvedValue(undefined);

    useAppStore.setState({
      prompts: makePromptsState(),
    });

    renderPage(<PromptsPage />);

    fireEvent.click(screen.getByTestId("prompts-new-btn"));
    expect(screen.getByTestId("prompts-new-dialog")).toBeInTheDocument();

    // Priority-40 Escape handler closes dialog cleanly
    act(() => {
      expect(dispatchTopEscape()).toBe(true);
    });
    expect(screen.queryByTestId("prompts-new-dialog")).not.toBeInTheDocument();

    // Reopen and create
    fireEvent.click(screen.getByTestId("prompts-new-btn"));
    fireEvent.change(screen.getByTestId("prompts-new-name"), {
      target: { value: "新品裂变词" },
    });
    fireEvent.change(screen.getByTestId("prompts-new-body"), {
      target: { value: "多角度商业摄影展示" },
    });
    fireEvent.click(screen.getByTestId("prompts-create-confirm"));

    expect(createSpy).toHaveBeenCalledWith("新品裂变词", "生图", "多角度商业摄影展示");
  });
  it("opens clear history dialog for single/batch accounts and supports stopping active clear", async () => {
    const clearSpy = vi.spyOn(ipc.Browser, "clearBrowserHistory").mockResolvedValue(undefined);
    const stopClearSpy = vi.spyOn(ipc.Browser, "stopClearBrowserHistory").mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState({
        checkedCount: 2,
        rows: [
          makeBrowserRow({ id: 1, platform: "豆包", name: "豆包主号", checked: true }),
          makeBrowserRow({ id: 2, platform: "千问", name: "千问副号", checked: true }),
        ],
      }),
    });

    const { rerender } = renderPage(<BrowserPage />);

    // 单账号清理历史（选保留 5 条，默认开启极速模式）
    openAccountMenu(1);
    fireEvent.click(screen.getByTestId("browser-clear-history-btn-1"));
    expect(screen.getByTestId("browser-clear-history-dialog")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("clear-history-keep-5"));
    fireEvent.click(screen.getByTestId("browser-clear-history-confirm-btn"));
    await waitFor(() => {
      expect(clearSpy).toHaveBeenCalledWith([1], 5, true);
    });

    // 批量清理历史（关闭极速模式，保留 0 条）
    fireEvent.click(screen.getByTestId("browser-batch-clear-history-btn"));
    expect(screen.getByTestId("browser-clear-history-dialog")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("clear-history-fast-switch"));
    fireEvent.click(screen.getByTestId("browser-clear-history-confirm-btn"));
    await waitFor(() => {
      expect(clearSpy).toHaveBeenCalledWith([1, 2], 0, false);
    });

    // 未勾选时顶栏展示「清理对话」，一键清理当前列表全部账号
    useAppStore.setState({
      browser: makeBrowserState({
        checkedCount: 0,
        rows: [
          makeBrowserRow({ id: 1, platform: "豆包", name: "豆包主号", checked: false }),
          makeBrowserRow({ id: 2, platform: "千问", name: "千问副号", checked: false }),
        ],
      }),
    });
    rerender(<BrowserPage />);
    fireEvent.click(screen.getByTestId("browser-quick-clear-history-btn"));
    expect(screen.getByTestId("browser-clear-history-dialog")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("browser-clear-history-confirm-btn"));
    await waitFor(() => {
      expect(clearSpy).toHaveBeenCalledWith([1, 2], 0, true);
    });

    // 清理进行中时展示停止按钮
    useAppStore.setState({
      browser: makeBrowserState({
        batchActive: true,
        batchKind: "clearing",
        batchText: "正在极速清理历史：1/2（已删 3 条）",
      }),
    });
    rerender(<BrowserPage />);
    fireEvent.click(screen.getByTestId("browser-stop-clear-history-btn"));
    await waitFor(() => {
      expect(stopClearSpy).toHaveBeenCalledTimes(1);
    });
  });

  it("opens manual Doubao image capability probe dialog for single/batch/quick triggers and supports stop", async () => {
    const probeSpy = vi.spyOn(ipc.Browser, "probeDoubaoImageCapability").mockResolvedValue(undefined);
    const stopProbeSpy = vi.spyOn(ipc.Browser, "stopProbeDoubaoImageCapability").mockResolvedValue(undefined);

    useAppStore.setState({
      browser: makeBrowserState({
        checkedCount: 2,
        rows: [
          makeBrowserRow({ id: 1, platform: "豆包", name: "豆包1", checked: true }),
          makeBrowserRow({ id: 2, platform: "千问", name: "千问1", checked: true }),
          makeBrowserRow({ id: 3, platform: "豆包", name: "豆包2", checked: false }),
        ],
      }),
    });

    const { rerender } = renderPage(<BrowserPage />);

    // 单行豆包按钮打开确认弹窗，Escape 可取消
    openAccountMenu(3);
    fireEvent.click(screen.getByTestId("browser-probe-doubao-row-3"));
    expect(screen.getByTestId("browser-probe-image-dialog")).toBeInTheDocument();
    act(() => {
      expect(dispatchTopEscape()).toBe(true);
    });
    expect(screen.queryByTestId("browser-probe-image-dialog")).not.toBeInTheDocument();

    // 重新点击单行并确认检测
    openAccountMenu(3);
    fireEvent.click(screen.getByTestId("browser-probe-doubao-row-3"));
    fireEvent.click(screen.getByTestId("browser-probe-image-confirm-btn"));
    await waitFor(() => {
      expect(probeSpy).toHaveBeenCalledWith([3]);
    });

    // 勾选混合平台账号时，批量按钮只计豆包账号数并仅传豆包 ID
    const batchBtn = screen.getByTestId("browser-batch-probe-image-btn");
    expect(batchBtn).toHaveTextContent("检测生图能力 (1)");
    fireEvent.click(batchBtn);
    expect(screen.getByTestId("browser-probe-image-dialog")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("browser-probe-image-confirm-btn"));
    await waitFor(() => {
      expect(probeSpy).toHaveBeenCalledWith([1]);
    });

    // 未勾选时顶栏展示独立「检测生图能力」，仅提交可见豆包账号
    useAppStore.setState({
      browser: makeBrowserState({
        checkedCount: 0,
        rows: [
          makeBrowserRow({ id: 1, platform: "豆包", name: "豆包1", checked: false }),
          makeBrowserRow({ id: 2, platform: "千问", name: "千问1", checked: false }),
          makeBrowserRow({ id: 3, platform: "豆包", name: "豆包2", checked: false }),
        ],
      }),
    });
    rerender(<BrowserPage />);
    fireEvent.click(screen.getByTestId("browser-quick-probe-image-btn"));
    expect(screen.getByTestId("browser-probe-image-dialog")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("browser-probe-image-confirm-btn"));
    await waitFor(() => {
      expect(probeSpy).toHaveBeenCalledWith([1, 3]);
    });

    // 检测进行中展示「停止检测」按钮
    useAppStore.setState({
      browser: makeBrowserState({
        batchActive: true,
        batchKind: "probing_image",
        batchText: "正在检测豆包生图能力：1/2（正常 0 · 受限 1） · 当前：豆包/豆包1",
      }),
    });
    rerender(<BrowserPage />);
    fireEvent.click(screen.getByTestId("browser-stop-probe-image-btn"));
    await waitFor(() => {
      expect(stopProbeSpy).toHaveBeenCalledTimes(1);
    });
  });
});

describe("SettingsPage", () => {
  it("requires a new confirmation when a kernel update preview has expired", async () => {
    vi.spyOn(ipc, "isMyGoRuntime").mockReturnValue(true);
    vi.spyOn(ipc.Browser, "previewBrowserRuntimeUpdate")
      .mockResolvedValueOnce({ id: "first-check", version: "152" })
      .mockResolvedValue({ id: "second-check", version: "153" });
    const apply = vi.spyOn(ipc.Browser, "applyBrowserRuntimeUpdate")
      .mockRejectedValueOnce(new Error("expired"))
      .mockResolvedValue(undefined);
    const latest = vi.spyOn(ipc.Browser, "updateBrowserRuntime").mockResolvedValue(undefined);
    const browser = makeBrowserState();
    vi.spyOn(ipc.Browser, "getBrowserState").mockResolvedValue(browser);
    useAppStore.setState({ settings: makeSettingsState({ tab: 2 }), browser });
    renderPage(<SettingsPage />);

    fireEvent.click(await screen.findByRole("button", { name: "更新到 152" }));
    const newer = await screen.findByRole("button", { name: "更新到 153" });
    expect(apply.mock.calls).toEqual([["first-check"]]);
    fireEvent.click(newer);
    await waitFor(() => expect(apply.mock.calls).toEqual([["first-check"], ["second-check"]]));
    expect(latest).not.toHaveBeenCalled();
  });

  it("switches theme via settings-theme-tabs and syncs dark class + Core.setDarkTheme", async () => {
    vi.spyOn(ipc, "isMyGoRuntime").mockReturnValue(true);
    const darkSpy = vi.spyOn(ipc.Core, "setDarkTheme").mockResolvedValue(undefined);
    vi.spyOn(ipc.Core, "getShellState").mockResolvedValue({
      ...useAppStore.getState().shell,
      dark: true,
    });

    Object.defineProperty(window, "innerWidth", { configurable: true, value: 1280 });
    useAppStore.setState({
      settings: makeSettingsState({ tab: 0 }),
    });

    renderPage(<SettingsPage />);

    // >= 1120px mounts left rail instead of toolbar segmented tabs
    expect(screen.getByTestId("settings-rail")).toBeInTheDocument();
    expect(screen.queryByTestId("settings-tabs")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("tab", { name: "深色模式" }));
    await waitFor(() => {
      expect(darkSpy).toHaveBeenCalledWith(true);
    });
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  it("renders 9 built-in dot matrix effects in Tab 0, selects default, and syncs to store & generation", async () => {
    const setFieldSpy = vi
      .spyOn(ipc.Settings, "setSettingField")
      .mockResolvedValue(undefined);

    Object.defineProperty(window, "innerWidth", { configurable: true, value: 1280 });
    useAppStore.setState({
      settings: makeSettingsState({ tab: 0, dotMatrixEffect: "grain" }),
    });

    renderPage(<SettingsPage />);

    const card = screen.getByTestId("settings-dotmatrix-card");
    expect(card).toBeInTheDocument();
    expect(within(card).getByRole("radio", { checked: true })).toHaveAccessibleName("静态噪粒");

    const radios = screen.getAllByRole("radio");
    expect(radios).toHaveLength(9);
    expect(screen.getByTestId("settings-dotmatrix-option-grain")).toHaveAttribute(
      "aria-checked",
      "true",
    );

    // Select "六角雪花" (snowflakes) as default
    fireEvent.click(screen.getByTestId("settings-dotmatrix-option-snowflakes"));
    expect(setFieldSpy).toHaveBeenCalledWith("dotMatrixEffect", "snowflakes");
    expect(useAppStore.getState().shell.dotMatrixEffect).toBe("snowflakes");
    expect(screen.getByTestId("settings-dotmatrix-option-snowflakes")).toHaveAttribute(
      "aria-checked",
      "true",
    );
    expect(within(card).getByRole("radio", { checked: true })).toHaveAccessibleName("六角雪花");

    await waitFor(() => {
      expect(screen.getByTestId("settings-autosave-status")).toHaveTextContent("已自动保存");
    });

    // Settings cards directly loop animations without a manual preview button or verbose description text
    expect(screen.queryByTestId("settings-dotmatrix-preview-btn")).not.toBeInTheDocument();
    expect(within(card).queryByText("微粒细闪呼吸 · 半调生长入场")).not.toBeInTheDocument();
  });

  it("toggles autoDeleteHistory switch in Tab 1", () => {
    const setFieldSpy = vi
      .spyOn(ipc.Settings, "setSettingField")
      .mockResolvedValue(undefined);
    const setProviderSpy = vi
      .spyOn(ipc.Settings, "setProviderSetting")
      .mockResolvedValue(undefined);
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 1280 });
    useAppStore.setState({
      settings: makeSettingsState({ tab: 1, autoDeleteHistory: false }),
    });

    renderPage(<SettingsPage />);

    const sw = screen.getByTestId("settings-auto-delete-history-switch");
    fireEvent.click(sw);
    expect(setFieldSpy).toHaveBeenCalledWith("autoDeleteHistory", "true");

    // Independent daily cap input for 千问国际
    const qwenIntlCap = screen.getByLabelText("千问国际单日上限") as HTMLInputElement;
    expect(qwenIntlCap.value).toBe("100");
    fireEvent.change(qwenIntlCap, { target: { value: "42" } });
    fireEvent.blur(qwenIntlCap);
    expect(setProviderSpy).toHaveBeenCalledWith("qwen_intl", "dailyCap", "42");
  });

  it("cycles all nine presets from dots through decoded artwork to a held image and back", async () => {
    vi.useFakeTimers();
    try {
      vi.spyOn(imageLoader, "loadAndDecodeImage").mockImplementation(async src => ({
        src, image: new Image(), naturalWidth: 640, naturalHeight: 300, corsSafe: true,
      }));
      useAppStore.setState({ settings: makeSettingsState({ tab: 0 }) });
      renderPage(<SettingsPage />);

      const cards = within(screen.getByTestId("settings-dotmatrix-card")).getAllByRole("radio");
      expect(cards).toHaveLength(9);
      const checkPhase = (phase: string) => {
        for (const card of cards) {
          expect(card.querySelector("[data-phase]")).toHaveAttribute("data-phase", phase);
          if (phase === "loading") expect(card.querySelector("img")).toBeNull();
          else expect(card.querySelector("img")).toHaveAttribute("alt", "雪山与河谷");
        }
      };
      const advance = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms); });

      checkPhase("loading");
      await advance(1750);
      checkPhase("revealing");
      await advance(1900);
      checkPhase("settled");
      await advance(1450);
      checkPhase("loading");
      await advance(1750);
      checkPhase("revealing");
    } finally {
      vi.useRealTimers();
    }
  });

  it("uses exact Go contract values for sendStrategy (顺序循环/随机循环) and auto-saves edits without a Save button", async () => {
    const setFieldSpy = vi
      .spyOn(ipc.Settings, "setSettingField")
      .mockResolvedValue(undefined);

    Object.defineProperty(window, "innerWidth", { configurable: true, value: 1000 });
    useAppStore.setState({
      settings: makeSettingsState({ tab: 1, sendStrategy: "顺序循环" }),
    });

    renderPage(<SettingsPage />);

    // Manual save button is removed in favor of auto-save
    expect(screen.queryByTestId("settings-save-btn")).not.toBeInTheDocument();
    // Concurrency controls moved to Workbench AccountLanes header
    expect(screen.queryByRole("switch", { name: "自动并发" })).not.toBeInTheDocument();
    expect(screen.queryByLabelText("单平台并发上限")).not.toBeInTheDocument();

    // < 1120px mounts toolbar segmented tabs instead of left rail
    expect(screen.getByTestId("settings-tabs")).toBeInTheDocument();
    expect(screen.queryByTestId("settings-rail")).not.toBeInTheDocument();

    const strategyTrigger = screen.getByTestId("settings-strategy-select");
    expect(strategyTrigger).toHaveTextContent("顺序循环");

    // Open Radix Select and pick 随机循环
    fireEvent.keyDown(strategyTrigger, { key: "ArrowDown" });
    const randomOpt = await screen.findByRole("option", { name: "随机循环" });
    fireEvent.click(randomOpt);

    expect(setFieldSpy).toHaveBeenCalledWith("sendStrategy", "随机循环");

    // Editing a debounced field auto-saves on blur / tab switch without a manual Save button
    const riskyInput = screen.getByLabelText("风险过滤词") as HTMLInputElement;
    fireEvent.change(riskyInput, { target: { value: "新违禁词" } });
    fireEvent.blur(riskyInput);

    expect(setFieldSpy).toHaveBeenCalledWith("riskyWords", "新违禁词");
    await waitFor(() => {
      expect(screen.getByTestId("settings-autosave-status")).toHaveTextContent("已自动保存");
    });
  });

  it("uses exact Go contract values for captchaBackend (free/custom/ikunocr) and shows conditional fields", async () => {
    const setFieldSpy = vi
      .spyOn(ipc.Settings, "setSettingField")
      .mockResolvedValue(undefined);

    Object.defineProperty(window, "innerWidth", { configurable: true, value: 1280 });
    useAppStore.setState({
      settings: makeSettingsState({ tab: 2, captchaBackend: "free" }),
    });

    const { rerender } = renderPage(<SettingsPage />);

    const captchaTrigger = screen.getByTestId("settings-captcha-select");
    expect(captchaTrigger).toHaveTextContent("内置离线识别");
    expect(screen.queryByTestId("settings-captcha-custom-fields")).not.toBeInTheDocument();
    expect(screen.queryByTestId("settings-captcha-ikunocr-fields")).not.toBeInTheDocument();

    // Pick custom visual API
    fireEvent.keyDown(captchaTrigger, { key: "ArrowDown" });
    const customOpt = await screen.findByRole("option", { name: "自定义视觉 API" });
    fireEvent.click(customOpt);
    expect(setFieldSpy).toHaveBeenCalledWith("captchaBackend", "custom");
    await waitFor(() => {
      expect(screen.getByTestId("settings-autosave-status")).toHaveTextContent("已自动保存");
    });

    // Simulate Go echoing captchaBackend = "custom"
    act(() => {
      useAppStore.setState({
        settings: makeSettingsState({ tab: 2, captchaBackend: "custom" }),
      });
    });
    rerender(<SettingsPage />);
    expect(screen.getByTestId("settings-captcha-custom-fields")).toBeInTheDocument();

    // Simulate Go echoing captchaBackend = "ikunocr"
    act(() => {
      useAppStore.setState({
        settings: makeSettingsState({ tab: 2, captchaBackend: "ikunocr" }),
      });
    });
    rerender(<SettingsPage />);
    expect(screen.getByTestId("settings-captcha-ikunocr-fields")).toBeInTheDocument();
  });

  it("renders the MCP service card and commits toggle, token reset and config copy", async () => {
    const setFieldSpy = vi.spyOn(ipc.Settings, "setSettingField").mockResolvedValue(undefined);
    const copySpy = vi.spyOn(ipc.Core, "copyText").mockResolvedValue(undefined);
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 1280 });
    useAppStore.setState({ settings: makeSettingsState({ tab: 2 }) });

    const { rerender } = renderPage(<SettingsPage />);
    const card = screen.getByTestId("settings-mcp-card");
    expect(card).toHaveTextContent("未开启");
    expect(screen.getByTestId("settings-mcp-copy-config")).toBeDisabled();

    fireEvent.click(screen.getByRole("switch", { name: "启用 MCP 服务" }));
    expect(setFieldSpy).toHaveBeenCalledWith("mcpEnabled", "true");
    await waitFor(() => {
      expect(screen.getByTestId("settings-autosave-status")).toHaveTextContent("已自动保存");
    });

    act(() => {
      useAppStore.setState({
        settings: makeSettingsState({
          tab: 2,
          mcpEnabled: true,
          mcpStatus: "运行中",
          mcpToken: "tok_123",
          mcpConfig: '{"mcpServers":{}}',
        }),
      });
    });
    rerender(<SettingsPage />);
    expect(screen.getByTestId("settings-mcp-card")).toHaveTextContent("运行中");
    expect(screen.getByLabelText("MCP 访问令牌")).toHaveAttribute("type", "password");

    fireEvent.click(screen.getByTestId("settings-mcp-copy-config"));
    expect(copySpy).toHaveBeenCalledWith('{"mcpServers":{}}');
    fireEvent.click(screen.getByRole("button", { name: "重置" }));
    expect(setFieldSpy).toHaveBeenCalledWith("mcpResetToken", "");
  });

  it("renders and commits Gemini daily cap on Tab 1", () => {
    const setProviderSpy = vi
      .spyOn(ipc.Settings, "setProviderSetting")
      .mockResolvedValue(undefined);
    useAppStore.setState({
      settings: makeSettingsState({
        tab: 1,
        providers: buildDefaultProviderSettings({ gemini: { dailyCap: 100 } }),
      }),
    });

    renderPage(<SettingsPage />);
    const gemInput = screen.getByLabelText("Gemini单日上限") as HTMLInputElement;
    expect(gemInput.value).toBe("100");
    fireEvent.change(gemInput, { target: { value: "60" } });
    fireEvent.blur(gemInput);
    expect(setProviderSpy).toHaveBeenCalledWith("gemini", "dailyCap", "60");
  });

  it("renders Chromium runtime install controls on Browser & Network tab", () => {
    const installSpy = vi.spyOn(ipc.Browser, "installBrowserRuntime").mockResolvedValue(undefined);

    useAppStore.setState({
      settings: makeSettingsState({ tab: 2 }),
      browser: makeBrowserState({
        ready: false,
        busy: false,
        badgeLabel: "未安装",
        badgeTone: "warning",
      }),
    });

    renderPage(<SettingsPage />);

    expect(screen.getByTestId("settings-browser-runtime-card")).toBeInTheDocument();
    expect(screen.queryByTestId("settings-browser-bridge-card")).not.toBeInTheDocument();
    expect(screen.getByText("Chromium 159")).toBeInTheDocument();
    expect(screen.queryByText("Fingerprint")).not.toBeInTheDocument();

    const installBtn = screen.getByTestId("browser-install-btn");
    expect(installBtn).toHaveTextContent("下载安装 Chromium 159");
    fireEvent.click(installBtn);
    expect(installSpy).toHaveBeenCalledTimes(1);
  });

  it("triggers update actions and renders release notes on About & Updates tab", () => {
    const updateSpy = vi.spyOn(ipc.Core, "updateAction").mockResolvedValue(undefined);

    useAppStore.setState((st) => ({
      shell: {
        ...st.shell,
        update: {
          ...st.shell.update,
          visible: true,
          version: "0.2.0",
          current: "0.1.38",
          notes: "## 0.2.0\n- 全新 MyGo 界面",
        },
      },
      settings: makeSettingsState({ tab: 3 }),
    }));

    renderPage(<SettingsPage />);

    expect(screen.getByText(/全新 MyGo 界面/)).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("settings-check-update-btn"));
    expect(updateSpy).toHaveBeenCalledWith("check");

    fireEvent.click(screen.getByTestId("settings-install-update-btn"));
    expect(updateSpy).toHaveBeenCalledWith("install");
  });

  it("renders rich update progress phases (probing, downloading, stalled, verifying, deferred) and supports cancel", () => {
    const updateSpy = vi.spyOn(ipc.Core, "updateAction").mockResolvedValue(undefined);

    useAppStore.setState((st) => ({
      shell: {
        ...st.shell,
        update: {
          ...st.shell.update,
          visible: true,
          version: "0.1.41",
          current: "0.1.40",
          downloading: true,
          phase: "probing",
          fraction: -1,
          progressText: "正在测速选择最快的下载源...",
        },
      },
      settings: makeSettingsState({ tab: 3 }),
    }));

    const { rerender } = renderPage(<SettingsPage />);
    expect(screen.getByTestId("settings-update-progress-card")).toBeInTheDocument();
    expect(screen.getByTestId("settings-update-percent")).toHaveTextContent("测速中");
    expect(screen.getByTestId("settings-update-progress")).toHaveAttribute(
      "data-indeterminate",
      "true",
    );
    fireEvent.click(screen.getByTestId("settings-cancel-update-btn"));
    expect(updateSpy).toHaveBeenCalledWith("cancel");

    // Determinate downloading with speed, ETA, bytes, and mirror badge
    act(() => {
      useAppStore.setState((st) => ({
        shell: {
          ...st.shell,
          update: {
            ...st.shell.update,
            downloading: true,
            phase: "downloading",
            fraction: 0.426,
            doneBytes: Math.round(42.6 * 1024 * 1024),
            totalBytes: 100 * 1024 * 1024,
            speedBps: 8 * 1024 * 1024,
            etaSeconds: 8,
            source: "edgeone.gh-proxy.org",
            assetName: "tulai.Setup.0.1.41.amd64.exe",
          },
        },
      }));
    });
    rerender(<SettingsPage />);
    expect(screen.getByTestId("settings-update-percent")).toHaveTextContent("42.6%");
    expect(screen.getByTestId("settings-update-progress")).toHaveAttribute("aria-valuenow", "43");
    expect(screen.getByTestId("settings-update-source")).toHaveTextContent("edgeone.gh-proxy.org");
    const meta = screen.getByTestId("settings-update-meta");
    expect(meta).toHaveTextContent("tulai.Setup.0.1.41.amd64.exe");
    expect(meta).toHaveTextContent("42.6 MB / 100.0 MB");
    expect(meta).toHaveTextContent("8.0 MB/s");
    expect(meta).toHaveTextContent("剩余 8 秒");

    // Stalled download (speed decayed to 0 before completion)
    act(() => {
      useAppStore.setState((st) => ({
        shell: {
          ...st.shell,
          update: {
            ...st.shell.update,
            speedBps: 0,
            etaSeconds: 0,
          },
        },
      }));
    });
    rerender(<SettingsPage />);
    expect(screen.getByTestId("settings-update-meta")).toHaveTextContent("等待响应 / 切换线路中…");

    // Verifying integrity (100%, emerald, cancel hidden)
    act(() => {
      useAppStore.setState((st) => ({
        shell: {
          ...st.shell,
          update: {
            ...st.shell.update,
            phase: "verifying",
            fraction: 1,
            doneBytes: 100 * 1024 * 1024,
            totalBytes: 100 * 1024 * 1024,
          },
        },
      }));
    });
    rerender(<SettingsPage />);
    expect(screen.getByTestId("settings-update-percent")).toHaveTextContent("100%");
    expect(screen.queryByTestId("settings-cancel-update-btn")).not.toBeInTheDocument();

    // Deferred state when tasks are running
    act(() => {
      useAppStore.setState((st) => ({
        shell: {
          ...st.shell,
          update: {
            ...st.shell.update,
            downloading: false,
            deferred: true,
            phase: "deferred",
            fraction: -1,
            progressText: "任务进行中，结束后将自动更新",
          },
        },
      }));
    });
    rerender(<SettingsPage />);
    expect(screen.getByTestId("settings-update-progress-card")).toHaveTextContent("等待当前任务结束");
    expect(screen.getByTestId("settings-cancel-update-btn")).toHaveTextContent("取消等待");
  });

  it("renders custom update mirror input when custom mirror is configured", async () => {
    const setFieldSpy = vi.spyOn(ipc.Settings, "setSettingField").mockResolvedValue(undefined);
    vi.spyOn(ipc.Settings, "getSettingsState").mockResolvedValue(
      makeSettingsState({ tab: 3, updateMirror: "https://my-mirror.example/" }),
    );

    useAppStore.setState({
      settings: makeSettingsState({ tab: 3, updateMirror: "https://my-mirror.example/" }),
    });

    renderPage(<SettingsPage />);

    expect(screen.getByTestId("settings-custom-mirror-row")).toBeInTheDocument();
    const input = screen.getByLabelText("自定义更新镜像地址") as HTMLInputElement;
    expect(input.value).toBe("https://my-mirror.example/");

    fireEvent.change(input, { target: { value: "https://fast.example/" } });
    fireEvent.blur(input);
    await waitFor(() => {
      expect(setFieldSpy).toHaveBeenCalledWith("updateMirror", "https://fast.example/");
    });
  });

  it("swallows runtime-unavailable IPC rejections outside MyGo without unhandled rejections", async () => {
    const unhandled: unknown[] = [];
    const onUnhandled = (e: PromiseRejectionEvent) => unhandled.push(e.reason);
    window.addEventListener("unhandledrejection", onUnhandled);

    const err = new Error("mygo: runtime not found");
    vi.spyOn(ipc.Settings, "setSettingField").mockRejectedValue(err);
    vi.spyOn(ipc.Browser, "toggleAllBrowserChecks").mockRejectedValue(err);
    vi.spyOn(ipc.Prompts, "selectPrompt").mockRejectedValue(err);

    Object.defineProperty(window, "innerWidth", { configurable: true, value: 1280 });
    useAppStore.setState({
      settings: makeSettingsState({ tab: 0 }),
      browser: makeBrowserState(),
      prompts: makePromptsState(),
    });

    try {
      renderPage(<SettingsPage />);
      fireEvent.click(screen.getByTestId("settings-rail-tab-1"));
      fireEvent.click(screen.getByTestId("settings-rail-tab-2"));

      cleanup();
      renderPage(<BrowserPage />);
      expect(screen.queryByRole("button", { name: "刷新状态" })).not.toBeInTheDocument();
      fireEvent.click(screen.getByTestId("browser-select-all"));

      cleanup();
      renderPage(<PromptsPage />);
      fireEvent.click(screen.getByTestId("prompt-item-doubao_wash"));

      await new Promise((r) => setTimeout(r, 20));
      expect(unhandled).toEqual([]);
    } finally {
      window.removeEventListener("unhandledrejection", onUnhandled);
    }
  });
});

describe("WizardView", () => {
  it("shows blocked Chromium notice and formats fractional/indeterminate download progress", () => {
    vi.spyOn(ipc, "isMyGoRuntime").mockReturnValue(true);
    vi.spyOn(ipc.Core, "wizardAction").mockResolvedValue(undefined);
    vi.spyOn(ipc.Core, "wizardState").mockResolvedValue(useAppStore.getState().wizard);
    vi.spyOn(ipc.Core, "getShellState").mockResolvedValue(useAppStore.getState().shell);

    useAppStore.setState({
      wizard: {
        ...useAppStore.getState().wizard,
        on: true,
        step: "browser",
        planTitle: "当前架构不支持 Chromium",
        planBlocked: "Chromium 目前支持 Windows x64、macOS Apple Silicon 和 Linux x64。",
        planCanNext: false,
        planNeedsDl: false,
        runtimeBusy: true,
        runtimePercent: 0.42,
        runtimeStatus: "正在下载 Chromium 内核…",
      },
    });

    const { rerender } = renderPage(<WizardView />);
    expect(screen.getByText("当前架构不支持 Chromium")).toBeInTheDocument();
    expect(
      screen.getByText("Chromium 目前支持 Windows x64、macOS Apple Silicon 和 Linux x64。"),
    ).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("正在下载 Chromium 内核…");
    expect(screen.getByRole("status")).toHaveTextContent("42%");
    expect(screen.getByRole("progressbar")).toHaveAttribute("aria-valuenow", "42");
    expect(screen.getByRole("button", { name: "下一步" })).toBeDisabled();

    // Negative runtimePercent is indeterminate and must not display "-1%".
    act(() => {
      useAppStore.setState({
        wizard: {
          ...useAppStore.getState().wizard,
          runtimePercent: -1,
        },
      });
    });
    rerender(<WizardView />);
    expect(screen.getByText("正在下载 Chromium 内核…")).toBeInTheDocument();
    expect(screen.queryByText(/-1%/)).not.toBeInTheDocument();
  });
});

describe("Jimeng provider UI in BrowserPage & SettingsPage", () => {
  it("renders Jimeng credits, metadata, and row sync button in BrowserPage", () => {
    const syncSpy = vi.spyOn(ipc.Browser, "syncJimengStatus").mockResolvedValue(undefined);
    useAppStore.setState({
      browser: makeBrowserState({
        rows: [
          makeBrowserRow({
            id: 77,
            platform: "即梦",
            name: "即梦设计师",
            creditsSynced: true,
            creditsRemain: 94,
            creditsTotal: 100,
            creditCost: 1,
            memberTier: "free",
            memberLabel: "免费版",
            usagePct: 6,
            creditsSyncedLabel: "刚刚同步",
          }),
        ],
      }),
    });

    renderPage(<BrowserPage />);
    expect(screen.getByTestId("browser-jimeng-credits-77")).toHaveTextContent("余 94 / 100 积分");
    expect(screen.getByTestId("browser-jimeng-meta-77")).toHaveTextContent("1分/张");
    fireEvent.click(screen.getByTestId("browser-sync-jimeng-row-77"));
    expect(syncSpy).toHaveBeenCalledWith([77]);
  });

  it("shows credit-capped single-batch limit when Jimeng has fewer than 6 affordable images", () => {
    const lowRow = makeBrowserRow({
      id: 78,
      platform: "即梦",
      name: "即梦余5分",
      creditsSynced: true,
      creditsRemain: 5,
      creditsTotal: 60,
      creditCost: 1,
      memberTier: "free",
      memberLabel: "免费版",
      usagePct: 92,
      creditsResetLabel: "每日 00:00 刷新",
    });
    const insufficientRow = makeBrowserRow({
      id: 79,
      platform: "即梦",
      name: "即梦不足1张",
      creditsSynced: true,
      creditsRemain: 1,
      creditsTotal: 60,
      creditCost: 2,
      memberTier: "free",
      memberLabel: "免费版",
      usagePct: 100,
    });
    useAppStore.setState({
      browser: makeBrowserState({
        rows: [lowRow, insufficientRow],
      }),
    });

    renderPage(<BrowserPage />);
    expect(screen.getByTestId("browser-jimeng-meta-78")).toHaveTextContent("1分/张 单批≤5张");
    expect(jimengEffectiveBatchLimit(lowRow)).toBe(5);
    expect(buildJimengStatusTooltip(lowRow)).toContain("当前单批最多导入 5 张");
    expect(screen.getByTestId("browser-jimeng-credits-79")).toHaveTextContent("余 1 / 60 积分 不足1张");
    expect(screen.getByTestId("browser-jimeng-meta-79")).toHaveTextContent("2分/张 不足1张");
    expect(jimengEffectiveBatchLimit(insufficientRow)).toBe(0);
    expect(buildJimengStatusTooltip(insufficientRow)).toContain("当前剩余积分不足 1 张");
  });

  it("renders jimeng daily cap setting input on SettingsPage tab 1", () => {
    useAppStore.setState({
      settings: makeSettingsState({
        tab: 1,
        providers: buildDefaultProviderSettings({ jimeng: { dailyCap: 120 } }),
      }),
      browser: makeBrowserState(),
    });
    renderPage(<SettingsPage />);
    const input = screen.getByLabelText("即梦单日上限") as HTMLInputElement;
    expect(input.value).toBe("120");
  });
});
