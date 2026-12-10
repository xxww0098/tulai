import { useCallback, useState } from "react";
import { BentoCard, FormRow, InsetPillRow, StatusBadge } from "@/components/primitives";
import { Button, Input, Switch } from "@/components/ui";
import { Core, fireIpc } from "@/lib/ipc";
import type { SettingsStateDTO } from "@/store";
import { SyncedSettingInput, type FlushRegistrar } from "./SyncedSettingInput";

function mcpTone(st: SettingsStateDTO): string {
  if (!st.mcpEnabled) return "neutral";
  if (st.mcpError) return "danger";
  return st.mcpStatus.startsWith("处理中") ? "info" : "ok";
}

/** Local MCP service: lets external agents call image generation with prompts and reference images. */
export function McpServiceCard({
  st,
  commitSetting,
  registerFlush,
}: {
  st: SettingsStateDTO;
  commitSetting: (field: string, value: string) => void;
  registerFlush: FlushRegistrar;
}) {
  const [tokenShown, setTokenShown] = useState(false);
  const copy = useCallback((text: string) => {
    if (text) fireIpc(() => Core.copyText(text));
  }, []);

  return (
    <BentoCard
      compact
      data-testid="settings-mcp-card"
      icon="terminal"
      title="MCP 服务"
      subtitle="供 Claude Code、Codex、Cursor 等外部 agent 传入提示词和参考图调用生图，仅监听本机 127.0.0.1"
      right={<StatusBadge text={st.mcpStatus || "未开启"} tone={mcpTone(st)} dot />}
    >
      <div className="flex flex-col gap-2">
        <InsetPillRow>
          <FormRow
            label="启用 MCP 服务"
            hint="外部请求按顺序排队，工作台有任务在跑时会等它结束；结果保存到输出目录下的 MCP 文件夹"
          >
            <Switch
              size="small"
              label="启用 MCP 服务"
              checked={Boolean(st.mcpEnabled)}
              onCheckedChange={(checked) => commitSetting("mcpEnabled", checked ? "true" : "false")}
            />
          </FormRow>
        </InsetPillRow>

        {st.mcpError ? (
          <InsetPillRow data-testid="settings-mcp-error" className="animate-tulai-banner-in">
            <span className="text-xs text-status-danger">{st.mcpError}</span>
          </InsetPillRow>
        ) : null}

        <InsetPillRow>
          <FormRow label="端口" hint="1024–65535，超出范围的输入不生效；端口被占用时换一个即可">
            <SyncedSettingInput
              field="mcpPort"
              serverValue={String(st.mcpPort || "")}
              syncKey={st.mcpPort}
              onCommit={commitSetting}
              registerFlush={registerFlush}
              numeric
              aria-label="MCP 服务端口"
              className="w-[120px]"
            />
          </FormRow>
        </InsetPillRow>

        <InsetPillRow>
          <FormRow label="服务地址">
            <div className="flex flex-wrap items-center gap-2">
              <Input
                readOnly
                value={st.mcpUrl}
                aria-label="MCP 服务地址"
                wrapperClassName="min-w-[220px] flex-1"
                className="font-mono-console"
              />
              <Button size="small" variant="outline" icon="copy" text="复制" onClick={() => copy(st.mcpUrl)} />
            </div>
          </FormRow>
        </InsetPillRow>

        <InsetPillRow>
          <FormRow label="访问令牌" hint="请求头 Authorization: Bearer <令牌>；重置后旧令牌立即失效">
            <div className="flex flex-wrap items-center gap-2">
              <Input
                readOnly
                type={tokenShown ? "text" : "password"}
                value={st.mcpToken || ""}
                placeholder="开启服务后自动生成"
                aria-label="MCP 访问令牌"
                wrapperClassName="min-w-[220px] flex-1"
                className="font-mono-console"
              />
              <Button
                size="small"
                variant="outline"
                icon={tokenShown ? "eye-off" : "eye"}
                text={tokenShown ? "隐藏" : "显示"}
                disabled={!st.mcpToken}
                onClick={() => setTokenShown((v) => !v)}
              />
              <Button
                size="small"
                variant="outline"
                icon="copy"
                text="复制"
                disabled={!st.mcpToken}
                onClick={() => copy(st.mcpToken)}
              />
              <Button
                size="small"
                variant="outline"
                icon="refresh-cw"
                text="重置"
                disabled={!st.mcpToken}
                onClick={() => commitSetting("mcpResetToken", "")}
              />
            </div>
          </FormRow>
        </InsetPillRow>

        <InsetPillRow>
          <FormRow label="客户端配置" hint="粘贴到 MCP 客户端配置中（如 Claude Code 的 .mcp.json）">
            <Button
              data-testid="settings-mcp-copy-config"
              size="small"
              variant="outline"
              icon="copy"
              text="复制 JSON 配置"
              disabled={!st.mcpToken}
              onClick={() => copy(st.mcpConfig)}
            />
          </FormRow>
        </InsetPillRow>
      </div>
    </BentoCard>
  );
}
