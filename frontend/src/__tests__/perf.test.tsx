import { fireEvent, render, screen } from "@testing-library/react";
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { HoverPreviewHost } from "@/components/HoverPreview";
import { TooltipProvider } from "@/components/ui";
import { ResultGrid } from "@/components/workbench/ResultGrid";
import { DedupPage } from "@/pages/DedupPage";
import { resetAppForTests } from "./resetApp";
import { useAppStore, type ResultTileDTO, type WorkbenchStateDTO } from "@/store";

function makeTile(i: number): ResultTileDTO {
  return {
    key: `tile-${i}`,
    taskIndex: i + 1,
    title: `任务 ${i + 1}`,
    status: "done",
    phase: "",
    path: `/out/img_${i}.png`,
    fileUrl: `/file?t=tok${i}&v=1`,
    srcUrl: `/file?t=src${i}&v=1`,
    platform: "豆包",
    accountId: 1,
    accountName: "豆包-1",
    elapsed: "1.2s",
    prompt: "商业主图",
    rewritten: false,
    reason: "",
    qualityNote: "",
    actionText: "",
    actionKey: "",
    canReplace: true,
    canRewash: true,
    rewashCount: 0,
  };
}

describe("frontend virtualization performance", () => {
  beforeAll(() => {
    // Exercise the non-WebGL fallback in jsdom while measuring list virtualization.
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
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
                width: 960,
                height: 600,
                top: 0,
                left: 0,
                bottom: 600,
                right: 960,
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
      x: 0,
      y: 0,
      top: 0,
      left: 0,
      right: 960,
      bottom: 600,
      width: 960,
      height: 600,
      toJSON: () => ({}),
    } as DOMRect);
    Object.defineProperty(HTMLElement.prototype, "offsetHeight", {
      configurable: true,
      value: 600,
    });
    Object.defineProperty(HTMLElement.prototype, "clientHeight", {
      configurable: true,
      value: 600,
    });
    Object.defineProperty(HTMLElement.prototype, "clientWidth", {
      configurable: true,
      value: 960,
    });
  });

  afterAll(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  afterEach(resetAppForTests);

  it("virtualizes DedupPage with 1000 groups and bounds expanded pending items", () => {
    const items = Array.from({ length: 1000 }, (_, i) => ({
      path: `/img/item_${i}.png`,
      name: `item_${i}.png`,
      fileUrl: `/file?t=item${i}&v=1`,
    }));
    const groups = Array.from({ length: 1000 }, (_, i) => ({
      index: i + 1,
      distance: 4,
      keep: {
        path: `/img/keep_${i}.png`,
        name: `keep_${i}.png`,
        fileUrl: `/file?t=keep${i}&v=1`,
        width: 1024,
        height: 1024,
        size: "1.2 MB",
        meta: "1024×1024 · 1.2 MB",
      },
      dupes: [
        {
          path: `/img/dup_${i}.png`,
          name: `dup_${i}.png`,
          fileUrl: `/file?t=dup${i}&v=1`,
          width: 1024,
          height: 1024,
          size: "1.0 MB",
          meta: "1024×1024 · 1.0 MB",
        },
      ],
    }));

    useAppStore.setState({
      dedup: {
        items,
        itemCount: items.length,
        level: 1,
        levelHint: "",
        threshold: 12,
        outDir: "/out",
        resolvedOut: "/out",
        more: true,
        flatColorOk: false,
        busy: false,
        scanned: 1000,
        total: 1000,
        note: "",
        err: "",
        hasReport: true,
        unique: 500,
        duplicates: 500,
        groupCount: groups.length,
        savedDir: "/out",
        groups,
      },
    });

    const t0 = performance.now();
    render(
      <TooltipProvider>
        <DedupPage />
        <HoverPreviewHost />
      </TooltipProvider>,
    );
    const elapsed = performance.now() - t0;

    const renderedGroups = document.querySelectorAll('[data-testid^="dedup-group-"]');
    expect(renderedGroups.length).toBeGreaterThan(0);
    expect(renderedGroups.length).toBeLessThan(40);
    expect(screen.getByTestId("dedup-queue").querySelectorAll("img").length).toBeLessThanOrEqual(60);
    expect(elapsed).toBeLessThan(2000);
  });

  it("virtualizes ResultGrid when expanding 2000 completed tiles", () => {
    const doneTiles = Array.from({ length: 2000 }, (_, i) => makeTile(i));
    const wb: WorkbenchStateDTO = {
      mode: "wash",
      page: 0,
      batchMode: 1,
      platform: "豆包",
      platforms: ["豆包"],
      enabledProviders: { doubao: true },
      prompts: "",
      promptChoice: "",
      promptOptions: [],
      promptTemplates: [],
      promptIsDefault: false,
      promptSuffix: "",
      useSuffix: false,
      washStyle: "",
      washStyleOptions: [],
      outputPreset: "",
      outputPresets: [],
      outputMode: "",
      outputRatio: "1:1",
      outputRatios: ["1:1"],
      outputResolution: "1K",
      outputResolutions: ["1K"],
      outputCapsSource: "default",
      outputCapsSyncedAt: 0,
      outputCapsSyncedLabel: "",
      outputCapsModel: "",
      outputCapsSyncing: false,
      outputAutoLabel: "",
      outputSupportsAuto: false,
      sources: [],
      sourcesTotal: 0,
      washedCount: 0,
      selectedSource: -1,
      skipImages: false,
      running: false,
      runPage: 0,
      progress: 1,
      progText: "",
      canStart: true,
      startLabel: "开始洗图",
      planMissing: [],
      outputNote: "",
      activeRows: [],
      issueRows: [],
      pendingTiles: [],
      doneTiles,
      pendingCount: 0,
      doneCount: doneTiles.length,
      doneTasks: doneTiles.length,
      workspaceReadError: "",
      batchRetryKey: "",
      failedCount: 0,
      needsCount: 0,
      activeCount: 0,
      totalCount: doneTiles.length,
      resultsDoneOpen: true,
      stageTab: 0,
      lanes: [],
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
      fissionCount: 1,
      fissionKeepStyle: false,
      imagePromptMode: "unified",
      plannedTasks: 0,
      promptUnitCount: 0,
      templateLocked: false,
    };

    render(
      <TooltipProvider>
        <ResultGrid wb={wb} />
        <HoverPreviewHost />
      </TooltipProvider>,
    );

    const expandAllBtn = screen.getByRole("button", { name: "展开全部" });
    const t0 = performance.now();
    fireEvent.click(expandAllBtn);
    const elapsed = performance.now() - t0;

    const gallery = screen.getByTestId("wb-result-gallery");
    const renderedImgs = gallery.querySelectorAll("img");
    expect(renderedImgs.length).toBeGreaterThan(0);
    expect(renderedImgs.length).toBeLessThan(120);
    expect(elapsed).toBeLessThan(2000);
  });
});
