import { useState } from "react";
import { Button, Input } from "@/components/ui";
import type { Template } from "@/mygo";
import { useField } from "./useFingerprintDraft";

export function TemplatePanel({ templates, problem, onUse, onSave, onRemove, onImport, onExport }: {
  templates: Template[]; problem?: string;
  onUse: (template: Template) => void;
  onSave: (name: string) => void;
  onRemove: (name: string) => void;
  onImport: () => void; onExport: () => void;
}) {
  const name = useField("", 0);
  const [deleting, setDeleting] = useState("");
  const custom = templates.filter(t => !t.builtIn);
  return (
    <div className="grid gap-3">
      <section className="grid gap-2">
        <h3 className="font-semibold">套用模板</h3>
        <div className="grid grid-cols-3 gap-1.5">
          {templates.filter(t => t.builtIn).map(t =>
            <Button key={t.name} text={t.name} variant="outline" size="small" onClick={() => onUse(t)} />)}
        </div>
        <p className="text-muted">套用时会替换当前草稿，保存后对账号生效。</p>
      </section>
      <section className="grid gap-2 border-t border-divider pt-3">
        <h3 className="font-semibold">我的模板</h3>
        {problem && <p className="text-status-warn">{problem}</p>}
        {custom.map(t => (
          <div key={t.name} className="flex items-center gap-1.5">
            <span className="min-w-0 flex-1 truncate">{t.name}</span>
            {deleting === t.name ? (
              <>
                <Button variant="ghost" size="xs" text="保留" onClick={() => setDeleting("")} />
                <Button variant="danger" size="xs" text="确认删除" onClick={() => { setDeleting(""); onRemove(t.name); }} />
              </>
            ) : (
              <>
                <Button variant="outline" size="xs" text="套用" aria-label={`套用 ${t.name}`} onClick={() => onUse(t)} />
                <Button variant="ghost" size="xs" text="删除" aria-label={`删除 ${t.name}`} onClick={() => setDeleting(t.name)} />
              </>
            )}
          </div>
        ))}
        <div className="flex items-center gap-2">
          <Input className="min-w-0 flex-1" aria-label="模板名称" placeholder="给当前草稿命名" maxLength={40} {...name.input} />
          <Button size="small" variant="outline" text="存为模板" disabled={!name.input.value.trim() || !!problem} onClick={() => onSave(name.input.value.trim())} />
        </div>
      </section>
      <section className="grid gap-2 border-t border-divider pt-3">
        <div className="flex gap-2">
          <Button size="small" variant="outline" text="导入 JSON" onClick={onImport} />
          <Button size="small" variant="outline" text="导出当前配置" onClick={onExport} />
        </div>
        <p className="leading-relaxed text-muted">模板和导出文件只含偏好设置，不含账号身份、登录资料和代理。启动时匹配出口会关闭，自定义定位会改为阻止。</p>
      </section>
    </div>
  );
}
