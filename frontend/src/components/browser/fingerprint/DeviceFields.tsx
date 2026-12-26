import { Input, Select, type SelectProps } from "@/components/ui";
import type { BrowserDeviceDTO, DeviceOptions, Edition, FingerprintCatalogDTO } from "@/mygo";
import type { DeviceDraft } from "./useFingerprintDraft";

export function Choice({ label, ...props }: SelectProps & { label: string }) {
  return (
    <div className="grid min-w-0 gap-1.5">
      <span>{label}</span>
      <Select {...props} aria-label={label} />
    </div>
  );
}

export const option = (value: string, label: string, disabled = false) =>
  ({ value, label, disabled });

function StoredDevice({ device }: { device?: BrowserDeviceDTO }) {
  if (!device) {
    return <p className="text-muted">首次启动 Chromium 或运行本地实测时，将为此账号分配独立设备。</p>;
  }
  return (
    <dl aria-label="设备预设" className="flex flex-wrap justify-between gap-3 rounded-[10px] border border-hairline bg-sunken px-3 py-2.5">
      {[
        ["处理器", `${device.hardwareConcurrency} 核`],
        ["内存", `${device.deviceMemory} GB`],
        ["预设屏幕", `${device.screenWidth} × ${device.screenHeight}`],
        ["缩放", `${device.devicePixelRatio * 100}%`],
        ["显卡", device.gpu || "本机"],
      ].map(([label, value]) => (
        <div key={label} className="min-w-0">
          <dt className="text-muted">{label}</dt>
          <dd className="tnum mt-1 font-medium text-ink">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

export function DevicePreview({ draft, system }: { draft: DeviceDraft; system?: DeviceOptions }) {
  const { prefs } = draft;
  const gpu = prefs.gpu === "native" ? "本机显卡" : prefs.gpu || "自动匹配显卡";
  return (
    <div aria-label="设备草稿" className="grid gap-1 rounded-[10px] border border-hairline bg-sunken px-3 py-2.5">
      <span className="font-medium">{system?.name || prefs.platform || "本机系统"}</span>
      <span className="tnum text-muted">
        {prefs.cores ? `${prefs.cores} 核 · ${prefs.memory} GB` : "自动匹配处理器与内存"}
        {" · "}{prefs.display ? displayName(prefs.display) : "自动选择屏幕"} · {gpu}
      </span>
    </div>
  );
}

export function BasicSettings({ draft, device, system, batch }: {
  draft: DeviceDraft; device?: BrowserDeviceDTO; system?: DeviceOptions; batch: boolean;
}) {
  const { prefs, update } = draft;
  const preview = batch || draft.deviceChanged;
  const mobile = !!system?.mobile;
  return (
    <div className="grid gap-4">
      {preview ? <DevicePreview draft={draft} system={system} /> : <StoredDevice device={device} />}
      <div className="grid grid-cols-2 gap-3">
        <label className="grid gap-1.5">
          语言
          <Input placeholder="zh-CN" {...draft.lang.input} />
        </label>
        <label className="grid gap-1.5">
          时区
          <Input placeholder="Asia/Shanghai" {...draft.timezone.input} />
        </label>
        {prefs.followExit && <p className="col-span-2 text-muted">已开启启动时匹配出口。手动语言和时区只用于离线复现。</p>}
        <label className="grid gap-1.5">
          窗口宽度（像素）
          <Input className="tnum" type="number" min={1} max={32768} placeholder="默认" disabled={mobile} {...draft.width.input} />
        </label>
        <label className="grid gap-1.5">
          窗口高度（像素）
          <Input className="tnum" type="number" min={1} max={32768} placeholder="默认" disabled={mobile} {...draft.height.input} />
        </label>
        {mobile && <p className="col-span-2 text-muted">手机视口使用设备页选择的屏幕尺寸。</p>}
        <Choice label="网页外观" value={prefs.colorScheme || ""} onValueChange={colorScheme => update({ colorScheme })}
          options={[option("", "默认"), option("system", "跟随系统"), option("light", "浅色"), option("dark", "深色")]} />
      </div>
      <p className="text-muted">留空使用默认值。{preview ? "自动选项会按各账号的独立设备配置匹配。" : device && "设备预设来自已保存的配置，实际结果可在「实测」中查看。"}</p>
    </div>
  );
}

function displayName(key: string) {
  const [size, dpr] = key.split("@");
  return `${size.replace("x", " × ")} · ${Number(dpr) * 100}%`;
}

export function DeviceFields({ draft, system, catalog, edition }: {
  draft: DeviceDraft; system?: DeviceOptions; catalog: FingerprintCatalogDTO; edition?: Edition;
}) {
  const { prefs, update } = draft;
  const { systems, kernels } = catalog;
  const active = kernels.find(k => k.active);
  const options = system?.hardware ?? [];
  const hardware = options.find(item => item.cores === prefs.cores && item.memory === prefs.memory);
  const graphics = hardware?.gpus ?? Array.from(new Set(options.flatMap(item => item.gpus)));
  const supported = (key: string) => !edition || edition.capabilities.includes(key);
  const missing = prefs.kernelVersion && !edition;
  const platformAvailable = ["platform", "screen-avail", "webgl-info", "webgpu"].every(supported);
  return (
    <div className="grid gap-3.5">
      <div className="grid grid-cols-2 gap-3">
        <Choice label="系统与架构" value={prefs.platform ?? ""}
          onValueChange={value => {
            const next = systems.find(item => item.platform === value);
            if (next) draft.changeSystem(next);
          }}
          options={systems.map(s => option(s.platform, s.name,
            (!!s.platform && !platformAvailable) || (s.mobile && !supported("mobile"))))} />
        <Choice label="处理器与内存" value={hardware ? `${hardware.cores}/${hardware.memory}` : ""}
          onValueChange={value => {
            const item = options.find(h => `${h.cores}/${h.memory}` === value);
            update({
              cores: item?.cores ?? 0, memory: item?.memory ?? 0,
              gpu: item && prefs.gpu && prefs.gpu !== "native" && !item.gpus.includes(prefs.gpu) ? "" : prefs.gpu,
            });
          }}
          options={[option("", "自动匹配"), ...options.map(h => option(`${h.cores}/${h.memory}`, `${h.cores} 核 · ${h.memory} GB`))]} />
        <Choice label="屏幕与缩放" value={prefs.display ?? ""} onValueChange={display => update({ display })}
          options={[option("", prefs.platform ? "自动匹配" : "自动 · 复用本账号显示记录"),
            ...(system?.displays ?? []).map(key => option(key, displayName(key), !supported("screen-avail")))]} />
        <Choice label="显卡（WebGL / WebGPU）" value={prefs.gpu ?? ""} onValueChange={gpu => update({ gpu })}
          options={[option("", "自动匹配"), ...(!prefs.platform ? [option("native", "使用本机显卡")] : []),
            ...graphics.map(name => option(name, name, !supported("webgl-info") || !supported("webgpu")))]} />
      </div>
      <p className="text-muted">
        {system?.mobile
          ? "触控模拟会使用手机视口，部分桌面任务可能无法操作。内核仍为 Chromium，不提供原生手机系统或 Safari。"
          : "只列出与系统及处理器匹配的显卡。切换系统会重置相关选项，账号的原始设备将保留。"}
      </p>
      <div className="grid gap-2 border-t border-divider pt-3">
        <Choice label="Chromium 内核" value={prefs.kernelVersion ?? ""} onValueChange={kernelVersion => update({ kernelVersion })}
          options={[
            option("", active ? `跟随图来更新 · ${active.version}` : "跟随图来更新"),
            ...(missing ? [option(prefs.kernelVersion!, `${prefs.kernelVersion} · 已缺失`, true)] : []),
            ...kernels.map(k => option(k.version, `固定 ${k.version}${k.problem ? " · 不可用" : ""}`, !!k.problem)),
          ]} />
        {missing && <p className="text-status-warn">本机没有此版本，请更换后保存。</p>}
        {!kernels.length && <p className="text-muted">安装受管 Chromium 后可查看内核能力和选择版本。</p>}
        {edition?.problem && <p className="text-status-warn">{edition.problem}</p>}
        {edition && !edition.problem && (
          <details className="text-muted">
            <summary className="tnum cursor-pointer">内核报告了 {edition.capabilities.length} 项能力</summary>
            <div className="tnum mt-2 flex flex-wrap gap-1 font-mono text-[11px]">
              {edition.capabilities.map(key => <span key={key} className="rounded bg-sunken px-1.5 py-0.5">{key}</span>)}
            </div>
          </details>
        )}
      </div>
    </div>
  );
}
