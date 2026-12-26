import { Input, Switch } from "@/components/ui";
import type { DeviceOptions, Edition } from "@/mygo";
import { Choice, option } from "./DeviceFields";
import type { DeviceDraft } from "./useFingerprintDraft";

export function PrivacyFields({ draft, system, edition }: {
  draft: DeviceDraft; system?: DeviceOptions; edition?: Edition;
}) {
  const { prefs, update } = draft;
  const available = (feature: string) => !edition || edition.capabilities.includes(feature);
  const noise = (feature: string) => [
    option("", available(feature) ? "默认 · 稳定扰动" : "默认 · 原始值"),
    option("native", "原始值"), option("noise", "稳定扰动", !available(feature)),
  ];
  const standard = option("", "浏览器默认");
  const blocked = (key: string) => option("block", "阻止", !available(key));
  return (
    <div className="grid gap-3">
      <div className="grid grid-cols-2 gap-3">
        <Choice label="Canvas 画布读回" value={prefs.canvas ?? ""} onValueChange={canvas => update({ canvas })}
          options={[...noise("canvas-noise"), option("block", "禁止读回", !available("block-canvas-readback"))]} />
        <Choice label="WebGL 调试信息" value={prefs.webgl ?? ""} onValueChange={webgl => update({ webgl })}
          options={[standard, blocked("block-webgl-debug-info")]} />
        <Choice label="AudioContext 音频" value={prefs.audio ?? ""} onValueChange={audio => update({ audio })}
          options={noise("audio-noise")} />
        <Choice label="ClientRects 布局测量" value={prefs.clientRects ?? ""} onValueChange={clientRects => update({ clientRects })}
          options={noise("client-rects-noise")} />
      </div>
      <p className="leading-relaxed text-muted">
        稳定扰动随账号保存，重启后沿用。阻止画布读回可能影响网页内的图片编辑和导出。
      </p>
      <div className="grid grid-cols-2 gap-3 border-t border-divider pt-3">
        <Choice label="本地字体" value={prefs.fonts ?? ""} onValueChange={fonts => update({ fonts })}
          options={[standard, option("restrict", "限制枚举并过滤字体", !["disable-local-font-access", "font-filter", "font-filter-profiles"].every(available))]} />
        <Choice label="语音列表" value={prefs.speech ?? ""} onValueChange={speech => update({ speech })}
          options={[standard, option("factory", "仅系统预装语音", !available("speech-factory-only")),
            ...(system?.family === "windows" ? [option("locale", "使用网页语言", !available("speech-voices"))] : [])]} />
        <Choice label="摄像头和麦克风" value={prefs.mediaCapture ?? ""} onValueChange={mediaCapture => update({ mediaCapture })}
          options={[standard, blocked("block-media-capture")]} />
        <Choice label="地理位置" value={prefs.geolocation ?? ""} onValueChange={geolocation => update({ geolocation })}
          options={[standard, blocked("block-geolocation"), option("custom", "自定义坐标", !available("geolocation"))]} />
      </div>
      {prefs.geolocation === "custom" && (
        <>
          <div className="grid grid-cols-3 gap-2">
            <label className="grid gap-1.5">纬度<Input type="number" className="tnum" min={-90} max={90} step="any" {...draft.latitude.input} /></label>
            <label className="grid gap-1.5">经度<Input type="number" className="tnum" min={-180} max={180} step="any" {...draft.longitude.input} /></label>
            <label className="grid gap-1.5">精度（米）<Input type="number" className="tnum" min={1} max={100000} {...draft.accuracy.input} /></label>
          </div>
          <p className="text-muted">不会自动向网站授予定位权限。自定义坐标仅保存在本机账号中。</p>
        </>
      )}
      {prefs.speech === "locale" && <p className="text-muted">请在基本设置中填写网页语言。</p>}
      <p className="text-muted">灰色选项表示所选版本未提供对应能力。阻止访问优先于网站自身的授权。</p>
    </div>
  );
}

export function NetworkFields({ draft, batch }: { draft: DeviceDraft; batch: boolean }) {
  const { prefs, update } = draft;
  return (
    <div className="grid gap-3">
      <Choice label="WebRTC 网络策略" value={prefs.webRtc ?? ""} onValueChange={webRtc => update({ webRtc })}
        options={[option("", "自动 · 使用代理时限制 UDP"), option("public", "仅默认公共接口"), option("proxy", "禁止非代理 UDP")]} />
      <p className="text-muted">已配置代理时始终禁止非代理 UDP。限制 UDP 可能影响网页通话。</p>
      <div className="grid gap-2 border-t border-divider pt-3">
        <Switch checked={!!prefs.followExit} onCheckedChange={followExit => update({ followExit })}
          label="每次启动时按出口匹配语言和时区" />
        <p className="leading-relaxed text-muted">
          {batch ? "开启后，所选账号会分别" : "开启后，此账号会"}在启动时通过配置的网络访问 api.ip.sb。
          未配置代理时直连。服务会看到出口 IP，不接收登录资料。查询失败会停止启动，可随时关闭此选项。
        </p>
      </div>
    </div>
  );
}
