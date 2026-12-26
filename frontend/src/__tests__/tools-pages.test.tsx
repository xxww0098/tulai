import "@testing-library/jest-dom/vitest";
import { resetAppForTests } from "./resetApp";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@/components/ui";
import { DedupPage } from "@/pages/DedupPage";
import { RenamePage } from "@/pages/RenamePage";

function renderPage(ui: ReactElement) {
  const result = render(<TooltipProvider>{ui}</TooltipProvider>);
  return {
    ...result,
    rerenderPage: (next: ReactElement) =>
      result.rerender(<TooltipProvider>{next}</TooltipProvider>),
  };
}
import {
  useAppStore,
  type DedupStateDTO,
  type RenameStateDTO,
} from "@/store";

const mockCore = vi.hoisted(() => ({
  revealPath: vi.fn().mockResolvedValue(undefined),
  openPath: vi.fn().mockResolvedValue(undefined),
  getShellState: vi.fn(),
  getLogsState: vi.fn(),
  wizardState: vi.fn(),
}));

const mockDedup = vi.hoisted(() => ({
  getDedupState: vi.fn(),
  dedupAddFiles: vi.fn().mockResolvedValue(undefined),
  dedupAddFolder: vi.fn().mockResolvedValue(undefined),
  dedupClear: vi.fn().mockResolvedValue(undefined),
  dedupIngestPaths: vi.fn().mockResolvedValue(undefined),
  dedupOpenOutDir: vi.fn().mockResolvedValue(undefined),
  dedupPickOutDir: vi.fn().mockResolvedValue(undefined),
  dedupSetFlatColor: vi.fn().mockResolvedValue(undefined),
  dedupSetLevel: vi.fn().mockResolvedValue(undefined),
  dedupSetMore: vi.fn().mockResolvedValue(undefined),
  dedupStart: vi.fn().mockResolvedValue(undefined),
}));

const mockRename = vi.hoisted(() => ({
  getRenameState: vi.fn(),
  renamePickFiles: vi.fn().mockResolvedValue(undefined),
  renamePickFolder: vi.fn().mockResolvedValue(undefined),
  renameIngestPaths: vi.fn().mockResolvedValue(undefined),
  renameClear: vi.fn().mockResolvedValue(undefined),
  renameRemoveAt: vi.fn().mockResolvedValue(undefined),
  renameSetField: vi.fn().mockResolvedValue(undefined),
  renameSetRule: vi.fn().mockResolvedValue(undefined),
  renameAddRule: vi.fn().mockResolvedValue(undefined),
  renameRemoveRule: vi.fn().mockResolvedValue(undefined),
  renameSetDraft: vi.fn().mockResolvedValue(undefined),
  renamePasteLines: vi.fn().mockResolvedValue(undefined),
  renameMoveRow: vi.fn().mockResolvedValue(undefined),
  renameSuggestAI: vi.fn().mockResolvedValue(undefined),
  renameSaveAIModel: vi.fn().mockResolvedValue(undefined),
  renameApply: vi.fn().mockResolvedValue(undefined),
  renameUndo: vi.fn().mockResolvedValue(undefined),
}));

vi.mock("@/lib/ipc", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/ipc")>();
  return {
    ...actual,
    Core: { ...actual.Core, ...mockCore },
    Dedup: mockDedup,
    Rename: mockRename,
  };
});

beforeAll(() => {
  // Enable @tanstack/react-virtual rendering inside jsdom
  class MockResizeObserver {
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
          } as ResizeObserverEntry,
        ],
        this as unknown as ResizeObserver,
      );
    }
    unobserve() {}
    disconnect() {}
  }

  vi.stubGlobal("ResizeObserver", MockResizeObserver);

  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue({
    width: 800,
    height: 600,
    top: 0,
    left: 0,
    bottom: 600,
    right: 800,
    x: 0,
    y: 0,
    toJSON: () => ({}),
  });

  Object.defineProperty(HTMLElement.prototype, "offsetHeight", {
    configurable: true,
    value: 600,
  });
  Object.defineProperty(HTMLElement.prototype, "clientHeight", {
    configurable: true,
    value: 600,
  });
});

beforeEach(() => {
  vi.clearAllMocks();
});

afterEach(() => {
  cleanup();
  resetAppForTests();
});

function makeDedupState(overrides: Partial<DedupStateDTO> = {}): DedupStateDTO {
  return {
    items: [
      { path: "/img/1.png", name: "1.png", fileUrl: "tulaimedia://localhost/file?t=t1&v=1" },
      { path: "/img/2.png", name: "2.png", fileUrl: "tulaimedia://localhost/file?t=t2&v=1" },
      { path: "/img/3.png", name: "3.png", fileUrl: "tulaimedia://localhost/file?t=t3&v=1" },
    ],
    itemCount: 3,
    level: 1,
    levelHint: "均衡模式：适合常规洗图与电商去重",
    threshold: 8,
    outDir: "/out/dedup",
    resolvedOut: "/out/dedup",
    more: false,
    flatColorOk: false,
    busy: false,
    scanned: 3,
    total: 3,
    note: "",
    err: "",
    hasReport: true,
    unique: 2,
    duplicates: 1,
    groupCount: 1,
    savedDir: "/out/dedup/dupes",
    groups: [
      {
        index: 1,
        distance: 3,
        keep: {
          path: "/img/1.png",
          name: "1.png",
          fileUrl: "tulaimedia://localhost/file?t=t1&v=1",
          width: 1024,
          height: 1024,
          size: "240 KB",
          meta: "1024×1024 · 240 KB",
        },
        dupes: [
          {
            path: "/img/2.png",
            name: "2.png",
            fileUrl: "tulaimedia://localhost/file?t=t2&v=1",
            width: 800,
            height: 800,
            size: "180 KB",
            meta: "800×800 · 180 KB",
          },
        ],
      },
    ],
    ...overrides,
  };
}

function makeRenameState(overrides: Partial<RenameStateDTO> = {}): RenameStateDTO {
  return {
    mode: 0,
    busy: false,
    includeExt: false,
    insertKind: "",
    position: "开头",
    index: 1,
    text: "",
    prefix: "",
    suffix: "",
    numFormat: "",
    numStart: 1,
    numWidth: 3,
    numPrefix: "sku_",
    numSuffix: "",
    sortBy: "名称升序",
    aiPrompt: "简洁中文主图名",
    aiSettings: false,
    aiUrl: "https://api.example.com/v1",
    aiKey: "sk-secret",
    aiModel: "gpt-4o-mini",
    rules: [
      { index: 0, find: "old", with: "new", template: 0, count: 1, offset: 0, text: "" },
    ],
    rows: [
      {
        index: 0,
        path: "/f/old_1.png",
        oldName: "old_1.png",
        newName: "new_1.png",
        draft: "draft_1",
        changed: true,
      },
      {
        index: 1,
        path: "/f/old_2.png",
        oldName: "old_2.png",
        newName: "old_2.png",
        draft: "draft_2",
        changed: false,
      },
    ],
    changedCount: 1,
    canUndo: true,
    planErr: "",
    note: "",
    err: "",
    templateNames: [
      "普通查找",
      "前 N 位",
      "后 N 位",
      "从第 X 位开始的 N 位",
      "某字符之后的内容",
      "某字符之前的内容",
      "某字符之后的 N 位",
      "某字符之前的 N 位",
    ],
    ...overrides,
  };
}

describe("DedupPage", () => {
  it("switches similarity levels, toggles flatColor, and renders report groups with thumb URLs and revealPath", () => {
    useAppStore.setState({ dedup: makeDedupState() });
    renderPage(<DedupPage />);

    const dedupQueue = screen.getByTestId("dedup-queue");
    const dedupReport = screen.getByTestId("dedup-report");
    expect(dedupQueue).toBeInTheDocument();
    expect(dedupReport).toBeInTheDocument();
    expect(dedupQueue.parentElement).toBe(dedupReport.parentElement);
    expect(dedupQueue.parentElement).toHaveClass("flex-col");
    expect(dedupQueue.parentElement).not.toHaveClass("flex-row");

    // Level pills ordered from lightest cleanup (宽松) to heaviest (同场景)
    expect(screen.getByTestId("dedup-level-0")).toHaveTextContent("宽松");
    expect(screen.getByTestId("dedup-level-1")).toHaveTextContent("均衡");
    expect(screen.getByTestId("dedup-level-2")).toHaveTextContent("严格");
    expect(screen.getByTestId("dedup-level-3")).toHaveTextContent("同场景");
    fireEvent.click(screen.getByTestId("dedup-level-0"));
    expect(mockDedup.dedupSetLevel).toHaveBeenCalledWith(0);
    fireEvent.click(screen.getByTestId("dedup-level-3"));
    expect(mockDedup.dedupSetLevel).toHaveBeenCalledWith(3);

    // Flat color switch
    fireEvent.click(screen.getByRole("switch", { name: "纯色图不区分颜色" }));
    expect(mockDedup.dedupSetFlatColor).toHaveBeenCalledWith(true);

    // Start dedup enabled when >= 2 images
    const startBtn = screen.getByTestId("dedup-start-btn");
    expect(startBtn).not.toBeDisabled();
    fireEvent.click(startBtn);
    expect(mockDedup.dedupStart).toHaveBeenCalled();

    // Report group renders 1-based group index, Hamming distance, thumb URL, and clickable duplicate reveal
    expect(screen.getByTestId("dedup-group-1")).toBeInTheDocument();
    expect(screen.getByText("相似组 #1")).toBeInTheDocument();
    expect(screen.getByText("视觉差异度 3")).toBeInTheDocument();

    const keepCard = screen.getByTestId("dedup-keep-1");
    const keepImg = keepCard.querySelector("img");
    expect(keepImg?.getAttribute("src")).toContain("w=240");

    fireEvent.click(keepCard);
    expect(mockCore.revealPath).toHaveBeenCalledWith("/img/1.png");
    fireEvent.click(screen.getByTestId("dedup-dupe-1-0"));
    expect(mockCore.revealPath).toHaveBeenCalledWith("/img/2.png");
  });

  it("disables start button with fewer than 2 images, handles >24 expand toggle, and shows empty states", () => {
    const manyItems = Array.from({ length: 26 }, (_, i) => ({
      path: `/img/item_${i}.png`,
      name: `item_${i}.png`,
      fileUrl: `tulaimedia://localhost/file?t=i${i}&v=1`,
    }));

    useAppStore.setState({
      dedup: makeDedupState({
        items: manyItems,
        itemCount: 26,
        more: false,
        hasReport: false,
        groups: [],
      }),
    });

    const { rerenderPage } = renderPage(<DedupPage />);
    expect(screen.queryByTestId("dedup-report")).not.toBeInTheDocument();
    expect(screen.getByText("待扫描图片 (26)")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("dedup-more-btn"));
    expect(mockDedup.dedupSetMore).toHaveBeenCalledWith(true);

    act(() => {
      useAppStore.setState({
        dedup: makeDedupState({
          items: [{ path: "/img/1.png", name: "1.png", fileUrl: "" }],
          itemCount: 1,
          hasReport: true,
          unique: 1,
          duplicates: 0,
          groups: [],
        }),
      });
    });

    rerenderPage(<DedupPage />);
    expect(screen.getByTestId("dedup-start-btn")).toBeDisabled();
    expect(screen.getByText("未发现重复图片")).toBeInTheDocument();
  });
});

describe("RenamePage", () => {
  it("shows five naming modes and uses the actual preview for each rule", async () => {
    useAppStore.setState({ rename: makeRenameState({ mode: 0 }) });
    const { rerenderPage } = renderPage(<RenamePage />);

    const tabs = screen.getAllByRole("tab").map((el) => el.textContent?.trim());
    expect(tabs).toEqual(["查找替换", "智能重命名", "插入内容", "自动编号", "手动编辑"]);

    const renameConfig = screen.getByTestId("rename-config");
    const renamePreview = screen.getByTestId("rename-preview");
    expect(renameConfig).toBeInTheDocument();
    expect(renamePreview).toBeInTheDocument();
    expect(renameConfig.parentElement).toBe(renamePreview.parentElement);
    expect(renameConfig.parentElement).toHaveClass("flex-col");
    expect(renameConfig.parentElement).not.toHaveClass("flex-row");
    expect(screen.getByText(/共 2 个文件/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "重命名 1 个文件" })).toBeEnabled();

    // Mode 0: 查找替换 (two-column rule row, regex toggle, includeExt, add rule)
    const rule0 = screen.getByTestId("rename-rule-0");
    expect(rule0).toBeInTheDocument();
    expect(rule0).toHaveClass("flex-row");
    fireEvent.click(screen.getByRole("button", { name: "添加替换规则" }));
    expect(mockRename.renameAddRule).toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "切换正则表达式" }));
    expect(mockRename.renameSetRule).toHaveBeenCalledWith(0, "/old/g", "new", "", 0, 1, 0);

    fireEvent.click(screen.getByLabelText("替换文件扩展名"));
    expect(mockRename.renameSetField).toHaveBeenCalledWith("includeExt", "true");

    // Switch to Mode 2: 插入内容
    fireEvent.click(screen.getByTestId("rename-mode-2"));
    expect(mockRename.renameSetField).toHaveBeenCalledWith("mode", "2");

    act(() => {
      useAppStore.setState({
        rename: makeRenameState({ mode: 2, position: "指定位置", index: 3, text: "_promo" }),
      });
    });
    rerenderPage(<RenamePage />);
    expect(screen.getByTestId("rename-insert-index")).toHaveValue("3");
    expect(screen.getByTestId("rename-insert-text")).toHaveValue("_promo");

    fireEvent.click(screen.getByTestId("rename-insert-kind-文件属性"));
    expect(mockRename.renameSetField).toHaveBeenCalledWith("insertKind", "修改时间");
    fireEvent.click(screen.getByTestId("rename-insert-pos-末尾"));
    expect(mockRename.renameSetField).toHaveBeenCalledWith("position", "末尾");

    // Mode 3: 自动编号 (prefix/start/width/suffix + dropdown format)
    act(() => {
      useAppStore.setState({ rename: makeRenameState({ mode: 3, numFormat: "阿拉伯数字" }) });
    });
    rerenderPage(<RenamePage />);
    expect(screen.getByTestId("rename-num-prefix")).toHaveValue("sku_");
    expect(screen.getByTestId("rename-num-start")).toHaveValue("1");
    expect(screen.getByTestId("rename-num-width")).toHaveValue("3");
    expect(screen.getByTestId("rename-row-0")).toHaveTextContent("new_1.png");
    fireEvent.keyDown(screen.getByTestId("rename-num-start"), { key: "ArrowUp" });
    expect(mockRename.renameSetField).toHaveBeenCalledWith("numStart", "2");

    const formatTrigger = screen.getByTestId("rename-num-format-trigger");
    fireEvent.keyDown(formatTrigger, { key: "Enter" });
    const zhLowerItem = await screen.findByTestId("rename-num-format-中文小写");
    fireEvent.click(zhLowerItem);
    expect(mockRename.renameSetField).toHaveBeenCalledWith("numFormat", "中文小写");

    // Mode 4: 智能重命名 with collapsible model config & inline editable rows
    act(() => {
      useAppStore.setState({
        rename: makeRenameState({ mode: 4, aiSettings: true, planErr: "文件名冲突" }),
      });
    });
    rerenderPage(<RenamePage />);
    expect(screen.getByTestId("rename-banner")).toHaveTextContent("文件名冲突");
    expect(screen.getByTestId("rename-apply-btn")).toBeDisabled();
    expect(screen.getByTestId("rename-ai-settings-panel")).toBeInTheDocument();
    expect(screen.getByTestId("rename-ai-url")).toHaveValue("https://api.example.com/v1");
    expect(screen.getByTestId("rename-ai-model")).toHaveValue("gpt-4o-mini");
    expect(screen.getByTestId("rename-draft-0")).toBeInTheDocument();

    fireEvent.click(screen.getByTestId("rename-ai-submit-btn"));
    expect(mockRename.renameSuggestAI).toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "保存模型" }));
    expect(mockRename.renameSaveAIModel).toHaveBeenCalledWith(
      "https://api.example.com/v1",
      "sk-secret",
      "gpt-4o-mini",
    );
  });

  it("supports inline CJK IME editing and multi-line paste via Rename.renamePasteLines in mode 1", () => {
    useAppStore.setState({ rename: makeRenameState({ mode: 1 }) });
    renderPage(<RenamePage />);

    expect(screen.getByText(/粘贴多行文本/)).toBeInTheDocument();
    const draftInput0 = screen.getByTestId("rename-draft-0") as HTMLInputElement;
    expect(draftInput0.value).toBe("draft_1");

    // CJK IME composition defers commit until compositionEnd
    fireEvent.compositionStart(draftInput0);
    fireEvent.change(draftInput0, { target: { value: "zhutu" } });
    expect(mockRename.renameSetDraft).not.toHaveBeenCalled();
    fireEvent.compositionEnd(draftInput0, { target: { value: "主图" } });
    expect(mockRename.renameSetDraft).toHaveBeenCalledWith(0, "主图");

    // Multi-line paste triggers renamePasteLines and prevents single-line input corruption
    fireEvent.paste(draftInput0, {
      clipboardData: {
        getData: () => "商品主图_01\n商品主图_02",
      },
    });
    expect(mockRename.renamePasteLines).toHaveBeenCalledWith(0, "商品主图_01\n商品主图_02");

    // Single-line paste with trailing newline should NOT trigger renamePasteLines
    mockRename.renamePasteLines.mockClear();
    fireEvent.paste(draftInput0, {
      clipboardData: {
        getData: () => "单行名称\n",
      },
    });
    expect(mockRename.renamePasteLines).not.toHaveBeenCalled();

    // Row actions: move down and remove
    const row0 = screen.getByTestId("rename-row-0");
    const downBtn = row0.querySelector('button[aria-label="下移"]') as HTMLButtonElement;
    fireEvent.click(downBtn);
    expect(mockRename.renameMoveRow).toHaveBeenCalledWith(0, 1);

    const removeBtn = row0.querySelector('button[aria-label="移除"]') as HTMLButtonElement;
    fireEvent.click(removeBtn);
    expect(mockRename.renameRemoveAt).toHaveBeenCalledWith(0);

    // Footer actions: Undo and Apply buttons
    fireEvent.click(screen.getByRole("button", { name: "撤销上次" }));
    expect(mockRename.renameUndo).toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("rename-apply-btn"));
    expect(mockRename.renameApply).toHaveBeenCalled();
  });
});
