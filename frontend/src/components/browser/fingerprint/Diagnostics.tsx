import { useState } from "react";
import { Button } from "@/components/ui";
import type { Check, Exit, Report } from "@/mygo";

const translations: Record<string, string> = {
  macos: "macOS", ios: "iOS", android: "Android", linux: "Linux", windows: "Windows",
  denied: "已拒绝", prompt: "需询问", granted: "已允许", blocked: "已阻止", light: "浅色", dark: "深色",
};
const statusLabels: Record<string, [string, string]> = {
  match: ["一致", "text-status-ok"],
  different: ["有差异", "text-status-warn"],
  observed: ["仅观测", "text-muted"],
  unavailable: ["不可用", "text-muted"],
};

function Measurement({ check }: { check: Check }) {
  const [label, tone] = statusLabels[check.status] ?? statusLabels.unavailable;
  return (
    <tr className="border-t border-divider align-top">
      <th scope="row" className="py-2 pr-2 text-left font-medium">{check.name}</th>
      <td className="py-2 pr-2 text-muted">{translations[check.expected] ?? (check.expected || "—")}</td>
      <td className="py-2 pr-2">{translations[check.actual] ?? (check.actual || "—")}</td>
      <td className={`whitespace-nowrap py-2 text-right ${tone}`}>{label}</td>
    </tr>
  );
}

export function InspectionPanel({ report, busy, onInspect, dirty }: {
  report?: Report; busy: boolean; onInspect: () => void; dirty: boolean;
}) {
  const [onlyIssues, setOnlyIssues] = useState(false);
  const differences = report?.checks.filter(c => c.status === "different") ?? [];
  const missing = report?.checks.filter(c => c.status === "unavailable") ?? [];
  const issues = [...differences, ...missing];
  const filter = onlyIssues && issues.length > 0;
  return (
    <div className="grid min-w-0 gap-3">
      <div className="flex items-center justify-between gap-3">
        <div className="min-w-0">
          <h3 className="tnum font-semibold">
            {report ? `Chromium ${report.version} · ${report.live ? "运行中实测" : "临时资料复现"}` : "本地设备实测"}
          </h3>
          {report && (
            <p className="tnum mt-1 text-muted">
              {new Date(report.measuredAt).toLocaleString()} · {report.headless ? "后台模式" : "窗口模式"}
            </p>
          )}
        </div>
        <Button size="small" text={report ? "重新检测" : "开始检测"} variant="outline" busy={busy} onClick={onInspect} />
      </div>
      <p className="leading-relaxed text-muted">
        运行中会短暂打开独立的离线页。账号关闭时，以临时资料复现已保存的设备，不读取登录内容，也不查询出口。
        {!report && "首次检测会为账号分配设备。"}
      </p>
      {dirty && <p className="text-status-warn">实测不包含尚未保存的编辑。</p>}
      {report?.stale && <p className="text-status-warn">报告已过期。请在新设置生效后重新检测。</p>}
      {report && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-1.5 rounded-[10px] bg-sunken px-3 py-2">
            <span className="tnum">
              {report.checks.filter(c => c.status === "match").length} 项一致 · {differences.length} 项有差异 · {report.checks.filter(c => c.status === "observed").length} 项仅观测 · {missing.length} 项不可用
            </span>
            {issues.length > 0 && <Button size="xs" variant="ghost" text={filter ? "查看全部" : "只看差异与不可用"} onClick={() => setOnlyIssues(!filter)} />}
          </div>
          <table aria-label="指纹实测报告" className="tnum w-full table-fixed leading-relaxed [overflow-wrap:anywhere]">
            <thead className="text-left text-muted">
              <tr>
                <th className="w-[21%] pb-1 font-medium">项目</th>
                <th className="w-[30%] pb-1 font-medium">对照值</th>
                <th className="pb-1 font-medium">实测</th>
                <th className="w-[13%] pb-1 text-right font-medium">结果</th>
              </tr>
            </thead>
            <tbody>{(filter ? issues : report.checks).map(c => <Measurement key={c.name} check={c} />)}</tbody>
          </table>
          <p className="leading-relaxed text-muted">
            请求头和 Worker 与页面读数比较。离线请求可能缺少部分字段。画布、音频和布局显示本地摘要，供跨次比较。字体权限仅反映网站授权。
          </p>
        </>
      )}
    </div>
  );
}

export function ExitPanel({ result, busy, onCheck, onUse }: {
  result: Exit | null; busy: boolean; onCheck: () => void; onUse: (result: Exit) => void;
}) {
  return (
    <section className="grid gap-2 border-t border-divider pt-3">
      <div className="flex items-center justify-between gap-2">
        <h3 className="font-semibold">出口诊断</h3>
        <Button size="small" variant="outline" text={result ? "重新检测出口" : "检测出口"} busy={busy} onClick={onCheck} />
      </div>
      <p className="leading-relaxed text-muted">点击后通过账号或全局代理向 api.ip.sb 查询出口 IP 和地区。未配置代理时直连，结果不写入报告。</p>
      {result && (
        <div className="tnum grid gap-2 rounded-[10px] bg-sunken p-3">
          <div className="flex flex-wrap justify-between gap-2">
            <span className="font-medium">{result.ip}</span>
            <span className="text-muted">{result.proxied ? "代理" : "直连"} · {result.countryCode} {result.city} · {result.latencyMs} ms</span>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span>{result.language || "未知语言"} · {result.timezone || "未知时区"}</span>
            <Button size="xs" variant="outline" text="填入语言和时区" disabled={!result.language || !result.timezone} onClick={() => onUse(result)} />
          </div>
        </div>
      )}
    </section>
  );
}
