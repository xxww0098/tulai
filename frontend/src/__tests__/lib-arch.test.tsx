import "@testing-library/jest-dom/vitest";
import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Toaster, clearAllToasts } from "@/components/ui/Toaster";
import { DEFAULT_SETTINGS_STATE } from "@/components/settings/SyncedSettingInput";
import { DEFAULT_BROWSER_STATE } from "@/lib/browserRuntime";
import * as ipc from "@/lib/ipc";

let mockMyGoActive = false;

vi.mock("mygo-runtime", async (importOriginal) => {
  const actual = await importOriginal<typeof import("mygo-runtime")>();
  return {
    ...actual,
    isMyGo: () => mockMyGoActive,
  };
});
import {
  DEFAULT_PLATFORMS,
  PROVIDERS,
  buildDefaultProviderSettings,
  findProvider,
  getProviderMark,
  getProviderMeta,
  getProviderSetting,
  isQuotaTrackedPlatform,
  resolveProviderName,
  resolveWorkbenchPlatform,
} from "@/lib/providers";
import {
  summarizeCreditPool,
  summarizeJimengPool,
  summarizeQwenPool,
  type AccountQuotaLike,
} from "@/lib/accountQuota";

describe("ipc.invokeIpc", () => {
  afterEach(() => {
    mockMyGoActive = false;
    vi.restoreAllMocks();
    clearAllToasts();
  });

  it("invokes call and after callback on success and returns true", async () => {
    const order: string[] = [];
    const ok = await ipc.invokeIpc(
      async () => {
        order.push("call");
      },
      {
        after: async () => {
          order.push("after");
        },
      },
    );
    expect(ok).toBe(true);
    expect(order).toEqual(["call", "after"]);
  });

  it("catches sync throws and async rejections without error callbacks when outside MyGo runtime", async () => {
    const onError = vi.fn();
    render(<Toaster />);

    const syncOk = await ipc.invokeIpc(
      () => {
        throw new Error("mygo: runtime not found");
      },
      { onError, toastOnError: true },
    );
    const asyncOk = await ipc.invokeIpc(
      async () => {
        throw new Error("mygo: runtime not found");
      },
      { onError, toastOnError: true },
    );

    expect(syncOk).toBe(false);
    expect(asyncOk).toBe(false);
    expect(onError).not.toHaveBeenCalled();
    expect(screen.queryByTestId("toast-viewport")).not.toBeInTheDocument();
  });

  it("reports errors via onError and toastOnError when inside MyGo runtime", async () => {
    mockMyGoActive = true;
    const onError = vi.fn();
    render(<Toaster />);

    const ok1 = await ipc.invokeIpc(
      async () => {
        throw new Error("网络异常");
      },
      { onError },
    );
    expect(ok1).toBe(false);
    expect(onError).toHaveBeenCalledWith("网络异常");
    expect(screen.queryByTestId("toast-viewport")).not.toBeInTheDocument();

    const ok2 = await ipc.invokeIpc(
      async () => {
        throw new Error("写入失败");
      },
      { toastOnError: true },
    );
    expect(ok2).toBe(false);
    expect(screen.getByTestId("toast-viewport")).toHaveTextContent("写入失败");
  });
});

describe("providers SSOT", () => {
  it("uses fresh provider settings for pre-host views and sparse snapshots", () => {
    const defaults = buildDefaultProviderSettings();
    expect(DEFAULT_SETTINGS_STATE.providers).toEqual(defaults);
    expect(DEFAULT_BROWSER_STATE.providers).toEqual(defaults);
    for (const p of PROVIDERS) {
      expect(getProviderSetting({}, p.name)).toEqual(defaults[p.id]);
    }
    expect(getProviderSetting(undefined).dailyCap).toBe(0);
    expect(getProviderSetting({}, "custom").dailyCap).toBe(100);
    for (const name of ["constructor", "__proto__"]) {
      expect(getProviderSetting({}, name).dailyCap).toBe(100);
      expect(getProviderMark(name)).toBeUndefined();
    }
    const custom = { concurrencyAuto: false, concurrencyMax: 4, dailyCap: 0 };
    expect(getProviderSetting({ custom }, "custom")).toEqual(custom);
  });

  it("exposes ordered provider metadata and DEFAULT_PLATFORMS", () => {
    expect(PROVIDERS.map((p) => p.id)).toEqual([
      "doubao",
      "qianwen",
      "qwen_intl",
      "gemini",
      "jimeng",
    ]);
    expect(DEFAULT_PLATFORMS.map((p) => ({ id: p.id, name: p.name }))).toEqual([
      { id: "doubao", name: "豆包" },
      { id: "qianwen", name: "千问" },
      { id: "qwen_intl", name: "千问国际" },
      { id: "gemini", name: "Gemini" },
      { id: "jimeng", name: "即梦" },
    ]);
    expect(findProvider("qwen_intl")).toMatchObject({
      id: "qwen_intl",
      name: "千问国际",
      quotaTracked: false,
      dailyCapLabel: "千问国际单日上限",
    });
    expect(getProviderMeta("unknown").name).toBe("豆包");
    expect(resolveProviderName("gemini")).toBe("Gemini");
    expect(getProviderMark("即梦")).toBeTruthy();
    expect(isQuotaTrackedPlatform("千问")).toBe(true);
    expect(isQuotaTrackedPlatform("千问国际")).toBe(false);
    expect(
      resolveWorkbenchPlatform({
        platform: "",
        enabledProviders: {
          doubao: false,
          qianwen: false,
          qwen_intl: true,
          gemini: false,
          jimeng: false,
        },
      }),
    ).toBe("千问国际");
    const defaults = buildDefaultProviderSettings({ qwen_intl: { dailyCap: 42 } });
    expect(getProviderSetting(defaults, "千问国际")).toEqual({
      concurrencyAuto: true,
      concurrencyMax: 2,
      dailyCap: 42,
    });
  });
});

describe("accountQuota unified CreditPoolSummary", () => {
  it("summarizes Qwen and Jimeng pools via shared summarizeCreditPool semantics", () => {
    const accounts: AccountQuotaLike[] = [
      {
        platform: "千问",
        disabled: false,
        creditsSynced: true,
        creditsRemain: 20,
        creditsTotal: 40,
        creditCost: 2,
        concurrencyLimit: -1,
        creditsResetAt: 200,
        creditsResetLabel: "20:00",
      },
      {
        platform: "千问",
        disabled: false,
        creditsSynced: true,
        creditsRemain: 0,
        creditsTotal: 40,
        creditCost: 2,
        creditsResetAt: 100,
        creditsResetLabel: "10:00",
      },
      {
        platform: "即梦",
        disabled: false,
        creditsSynced: true,
        creditsRemain: 1,
        creditsTotal: 60,
        creditCost: 2,
        memberTier: "vip",
        creditsResetAt: 300,
        creditsResetLabel: "明日",
      },
    ];

    const qwen = summarizeQwenPool(accounts);
    expect(qwen).toEqual({
      totalAccounts: 2,
      enabledAccounts: 2,
      syncedAccounts: 2,
      remainSum: 20,
      totalSum: 80,
      exhaustedCount: 1,
      vipCount: 1,
      costPerImage: 2,
      estImages: 10,
      earliestResetAt: 100,
      earliestResetLabel: "10:00",
    });

    const jimeng = summarizeJimengPool(accounts);
    expect(jimeng).toEqual({
      totalAccounts: 1,
      enabledAccounts: 1,
      syncedAccounts: 1,
      remainSum: 1,
      totalSum: 60,
      exhaustedCount: 1,
      vipCount: 1,
      costPerImage: 2,
      estImages: 0,
      earliestResetAt: 300,
      earliestResetLabel: "明日",
    });

    expect(
      summarizeCreditPool(accounts, {
        match: (item) => item.platform === "千问",
        isVip: (item) => item.memberTier === "vip",
      }).vipCount,
    ).toBe(0);
  });
});
