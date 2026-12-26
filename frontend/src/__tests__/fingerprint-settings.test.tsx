import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { FingerprintDialog } from "@/components/browser/FingerprintDialog";
import { Browser } from "@/lib/ipc";
import type { BrowserFingerprintInfoDTO, FingerprintCatalogDTO } from "@/mygo";

const targets = [{ id: 5, name: "甲", platform: "豆包" }, { id: 11, name: "乙", platform: "千问" }];
const mobile = { platform: "android:15.0.0:arm64", display: "412x915@2.625", cores: 8, memory: 8 };
const catalog: FingerprintCatalogDTO = {
  systems: [
    { platform: "", family: "macos", name: "本机系统", mobile: false, displays: ["1512x982@2"], hardware: [
      { cores: 8, memory: 8, gpus: ["Apple M1"] }, { cores: 12, memory: 8, gpus: ["Apple M3 Pro"] },
    ] },
    { platform: mobile.platform, family: "android", name: "Android 15", mobile: true, displays: [mobile.display], hardware: [
      { cores: 8, memory: 8, gpus: ["Mali-G715"] },
    ] },
  ],
  templates: [
    { name: "自动分配", builtIn: true, preferences: {} },
    { name: "触控测试", builtIn: true, preferences: mobile },
  ],
  kernels: [
    { version: "159.0.8154.113-v118", active: true,
      capabilities: ["platform", "mobile", "screen-avail", "webgl-info", "webgpu", "audio-noise", "geolocation", "block-media-capture"] },
    { version: "159.0.8154.59", active: false, capabilities: ["platform", "screen-avail"] },
  ],
};

function open(batch = false) {
  const close = vi.fn();
  render(<FingerprintDialog targets={batch ? targets : targets.slice(0, 1)} onClose={close} />);
  return close;
}

function tab(name: string) {
  fireEvent.click(screen.getByRole("tab", { name }));
}
const button = (name: string) => screen.getByRole("button", { name });
function menu(name: string) {
  fireEvent.keyDown(screen.getByRole("combobox", { name }), { key: "Enter" });
}
async function select(name: string, choice: string) {
  menu(name);
  fireEvent.click(await screen.findByRole("option", { name: choice }));
}

beforeAll(() => {
  HTMLElement.prototype.scrollIntoView ??= () => {};
  HTMLElement.prototype.hasPointerCapture ??= () => false;
  HTMLElement.prototype.releasePointerCapture ??= () => {};
});

beforeEach(() => {
  vi.spyOn(Browser, "getFingerprintCatalog").mockResolvedValue(catalog);
  vi.spyOn(Browser, "getAccountFingerprint").mockResolvedValue({
    preferences: { lang: "zh-CN", timezone: "Asia/Shanghai", windowWidth: 1200, windowHeight: 800 },
  });
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); });

describe("指纹设置", () => {
  it("limits GPUs by processor and clears desktop fields on a mobile switch", async () => {
    const saved = vi.spyOn(Browser, "saveAccountFingerprint").mockResolvedValue();
    open();
    await screen.findByLabelText("语言");
    tab("设备与内核");
    await select("处理器与内存", "8 核 · 8 GB");
    menu("显卡（WebGL / WebGPU）");
    expect(screen.queryByRole("option", { name: "Apple M3 Pro" })).not.toBeInTheDocument();
    fireEvent.click(await screen.findByRole("option", { name: "Apple M1" }));
    await select("系统与架构", "Android 15");
    expect(screen.getByText(/触控模拟会使用手机视口/)).toBeInTheDocument();
    await select("显卡（WebGL / WebGPU）", "Mali-G715");
    tab("基本");
    expect(screen.getByLabelText("窗口宽度（像素）")).toBeDisabled();
    fireEvent.click(button("保存"));
    await waitFor(() => expect(saved).toHaveBeenCalledWith(5, expect.objectContaining({
      platform: mobile.platform, windowWidth: 0, windowHeight: 0, gpu: "Mali-G715", cores: 0,
    })));
  });

  it("shows edition-specific feature availability and passes a version pin", async () => {
    const saved = vi.spyOn(Browser, "saveAccountFingerprint").mockResolvedValue();
    open();
    await screen.findByLabelText("语言");
    tab("设备与内核");
    await select("Chromium 内核", "固定 159.0.8154.59");
    tab("隐私");
    menu("语音列表");
    expect(await screen.findByRole("option", { name: "仅系统预装语音" })).toHaveAttribute("aria-disabled", "true");
    fireEvent.keyDown(screen.getByRole("listbox"), { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("listbox")).not.toBeInTheDocument());
    fireEvent.click(button("保存"));
    await waitFor(() => expect(saved).toHaveBeenCalledWith(5, expect.objectContaining({ kernelVersion: "159.0.8154.59" })));
  });

  it("rejects invalid positions locally and clears coordinates when restoring default geolocation", async () => {
    const saved = vi.spyOn(Browser, "saveAccountFingerprint").mockResolvedValue();
    open();
    await screen.findByLabelText("语言");
    tab("隐私");
    await select("地理位置", "自定义坐标");
    fireEvent.change(screen.getByLabelText("纬度"), { target: { value: "91" } });
    fireEvent.change(screen.getByLabelText("经度"), { target: { value: "113.75" } });
    fireEvent.click(button("保存"));
    expect(screen.getByRole("alert")).toHaveTextContent("纬度范围");
    fireEvent.change(screen.getByLabelText("纬度"), { target: { value: "0" } });
    fireEvent.change(screen.getByLabelText("精度（米）"), { target: { value: "1.5" } });
    fireEvent.click(button("保存"));
    expect(screen.getByRole("alert")).toHaveTextContent("整数");
    expect(saved).not.toHaveBeenCalled();
    await select("地理位置", "浏览器默认");
    fireEvent.click(button("保存"));
    await waitFor(() => expect(saved).toHaveBeenCalledOnce());
    for (const field of ["latitude", "longitude", "accuracy"]) {
      expect(saved.mock.calls[0][1]).not.toHaveProperty(field);
    }
  });

  it("does not query an exit until requested and fills a draft without opting in", async () => {
    const lookup = vi.spyOn(Browser, "checkAccountExit").mockResolvedValue({
      ip: "203.0.113.7", countryCode: "JP", city: "Tokyo", language: "ja-JP",
      timezone: "Asia/Tokyo", latencyMs: 58, proxied: true,
    });
    const save = vi.spyOn(Browser, "saveAccountFingerprint").mockResolvedValue();
    open();
    await screen.findByLabelText("语言");
    tab("网络");
    expect(lookup).not.toHaveBeenCalled();
    fireEvent.click(button("检测出口"));
    expect(await screen.findByText("203.0.113.7")).toBeInTheDocument();
    expect(lookup).toHaveBeenCalledWith(5);
    fireEvent.click(button("填入语言和时区"));
    expect(screen.getByLabelText("语言")).toHaveValue("ja-JP");
    expect(screen.getByLabelText("时区")).toHaveValue("Asia/Tokyo");
    expect(save).not.toHaveBeenCalled();
    fireEvent.click(button("保存"));
    await waitFor(() => expect(save).toHaveBeenCalledWith(5, expect.objectContaining({ followExit: false, lang: "ja-JP" })));
  });

  it("marks stale results, filters differences and keeps edits while checking the account", async () => {
    const result: BrowserFingerprintInfoDTO = { preferences: {}, report: {
      measuredAt: Date.now(), headless: true, live: true, version: "159.0.8154.113-v118", stale: true,
      checks: [
        { name: "屏幕", expected: "1512 × 982", actual: "1920 × 1080", status: "different" },
        { name: "设备内存", expected: "8 GB", actual: "8 GB", status: "match" },
        { name: "WebGPU", expected: "Apple", actual: "", status: "unavailable" },
        { name: "平台", expected: "", actual: "MacIntel", status: "observed" },
      ],
    } };
    const inspect = vi.spyOn(Browser, "inspectAccountFingerprint").mockResolvedValue(result);
    open();
    fireEvent.change(await screen.findByLabelText("语言"), { target: { value: "de-DE" } });
    tab("实测");
    expect(inspect).not.toHaveBeenCalled();
    fireEvent.click(button("开始检测"));
    expect(await screen.findByText(/报告已过期/)).toBeInTheDocument();
    expect(inspect).toHaveBeenCalledWith(5);
    const table = within(screen.getByRole("table", { name: "指纹实测报告" }));
    expect(table.getByText("设备内存")).toBeInTheDocument();
    expect(screen.getByText("1 项一致 · 1 项有差异 · 1 项仅观测 · 1 项不可用")).toBeInTheDocument();
    fireEvent.click(button("只看差异与不可用"));
    expect(table.queryByText("设备内存")).not.toBeInTheDocument();
    expect(table.queryByText("MacIntel")).not.toBeInTheDocument();
    expect(table.getByText("WebGPU")).toBeInTheDocument();
    tab("基本");
    expect(screen.getByLabelText("语言")).toHaveValue("de-DE");
  });

  it("previews a batch template and confirms the exact account selection", async () => {
    const apply = vi.spyOn(Browser, "applyAccountFingerprints").mockResolvedValue();
    const close = open(true);
    await screen.findByText("触控测试");
    expect(Browser.getAccountFingerprint).not.toHaveBeenCalled();
    expect(button("应用到 2 个账号")).toBeDisabled();
    fireEvent.click(button("触控测试"));
    expect(screen.getByLabelText("设备草稿")).toHaveTextContent("Android 15");
    expect(screen.getByLabelText("设备草稿")).toHaveTextContent("412 × 915 · 262.5%");
    fireEvent.click(button("应用到 2 个账号"));
    expect(await screen.findByText("豆包 · 甲")).toBeInTheDocument();
    expect(screen.getByText("千问 · 乙")).toBeInTheDocument();
    expect(apply).not.toHaveBeenCalled();
    fireEvent.click(button("确认应用"));
    await waitFor(() => expect(close).toHaveBeenCalled());
    expect(apply).toHaveBeenCalledWith([5, 11], expect.objectContaining(mobile));
  });

  it("imports a draft, saves a named template and exports without applying it", async () => {
    const save = vi.spyOn(Browser, "saveAccountFingerprint").mockResolvedValue();
    vi.spyOn(Browser, "importFingerprint").mockResolvedValue({ lang: "fr-FR", timezone: "Europe/Paris" });
    const exportFile = vi.spyOn(Browser, "exportFingerprint").mockResolvedValue(true);
    const template = vi.spyOn(Browser, "saveFingerprintTemplate").mockResolvedValue([...catalog.templates, { name: "配置甲", preferences: {} }]);
    open();
    await screen.findByLabelText("语言");
    tab("模板");
    fireEvent.click(button("导入 JSON"));
    await waitFor(() => expect(screen.getByLabelText("语言")).toHaveValue("fr-FR"));
    tab("模板");
    fireEvent.change(screen.getByLabelText("模板名称"), { target: { value: "配置甲" } });
    fireEvent.click(button("存为模板"));
    expect(await screen.findByText("配置甲")).toBeInTheDocument();
    expect(template).toHaveBeenCalledWith("配置甲", expect.objectContaining({ lang: "fr-FR" }));
    fireEvent.click(button("导出当前配置"));
    expect(await screen.findByText("指纹配置已导出。")).toBeInTheDocument();
    expect(exportFile).toHaveBeenCalledWith(expect.objectContaining({ timezone: "Europe/Paris" }));
    expect(save).not.toHaveBeenCalled();
  });
});
