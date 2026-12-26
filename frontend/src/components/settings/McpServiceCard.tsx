import { useCallback, useState } from "react";
import { BentoCard, FormRow, StatusBadge } from "@/components/primitives";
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
      title="MCP 服务"
      right={
        <div className="flex items-center gap-3">
          <StatusBadge text={st.mcpStatus || "未开启"} tone={mcpTone(st)} />
          <Switch
            size="small"
            aria-label="启用 MCP 服务"
            checked={Boolean(st.mcpEnabled)}
            onCheckedChange={(checked) => commitSetting("mcpEnabled", checked ? "true" : "false")}
          />
        </div>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-xs text-muted">允许本机应用提交生图任务。图片保存在输出目录的 MCP 文件夹。</p>
        {st.mcpError ? (
          <div role="alert" data-testid="settings-mcp-error">
            <span className="text-xs text-status-danger">{st.mcpError}</span>
          </div>
        ) : null}

        <FormRow label="端口" hint="范围为 1024 到 65535。如果端口已被占用，请更换端口。">
          <div className="flex flex-wrap items-center gap-3">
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
            <Button
              data-testid="settings-mcp-copy-config"
              size="small"
              variant="outline"
              icon="copy"
              text="复制客户端配置"
              disabled={!st.mcpToken || !st.mcpConfig}
              onClick={() => copy(st.mcpConfig)}
            />
          </div>
        </FormRow>

        {(st.mcpEnabled || st.mcpToken) && (
          <>
            <FormRow label="服务地址">
              <div className="flex flex-wrap items-center gap-2">
                <Input
                  readOnly
                  value={st.mcpUrl}
                  aria-label="MCP 服务地址"
                  className="min-w-[200px] flex-1 font-mono-console"
                />
                <Button
                  size="small"
                  variant="outline"
                  icon="copy"
                  text="复制"
                  onClick={() => copy(st.mcpUrl)}
                />
              </div>
            </FormRow>

            <FormRow label="访问令牌" hint="请求头使用 Authorization: Bearer <令牌>。重置后旧令牌立即失效。">
              <div className="flex flex-wrap items-center gap-2">
                <Input
                  readOnly
                  type={tokenShown ? "text" : "password"}
                  value={st.mcpToken || ""}
                  placeholder="开启服务后自动生成"
                  aria-label="MCP 访问令牌"
                  className="min-w-[200px] flex-1 font-mono-console"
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
                  title="重置后旧令牌立即失效"
                  disabled={!st.mcpToken}
                  onClick={() => commitSetting("mcpResetToken", "")}
                />
              </div>
            </FormRow>
          </>
        )}
      </div>
    </BentoCard>
  );
}
