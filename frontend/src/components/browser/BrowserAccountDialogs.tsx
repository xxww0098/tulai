import { useEffect, useRef } from "react";
import { FingerprintDialog } from "@/components/browser/FingerprintDialog";
import { Button, Dialog, Icon, Input, Switch } from "@/components/ui";
import { cn } from "@/lib/cn";
import { getProviderMark, PROVIDER_OPTIONS } from "@/lib/providers";
import { useSyncedDraft } from "@/lib/useSyncedDraft";
import type { BrowserRowDTO } from "@/store";

const KEEP_RECENT_PRESETS = [
  { value: 0, label: "全部清空" },
  { value: 5, label: "保留 5 条" },
  { value: 10, label: "保留 10 条" },
  { value: 20, label: "保留 20 条" },
];

function RenameAccountDialog({
  target,
  openSeq,
  syncDisabled,
  onClose,
  onCommit,
  onSyncUsername,
}: {
  target: BrowserRowDTO | null;
  openSeq: number;
  syncDisabled?: boolean;
  onClose: () => void;
  onCommit: (id: number, value: string) => void;
  onSyncUsername?: (row: BrowserRowDTO) => void;
}) {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const draft = useSyncedDraft(
    target?.name ?? "",
    target ? `${target.id}:${openSeq}` : "closed",
    () => {},
    { debounceMs: 0 },
  );

  useEffect(() => {
    if (!target) return;
    inputRef.current?.focus();
    inputRef.current?.select();
  }, [target, openSeq]);

  const submit = () => {
    if (!target) return;
    draft.flush();
    onCommit(target.id, draft.value);
  };

  return (
    <Dialog
      open={Boolean(target)}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title="重命名账号"
      description={
        target
          ? `修改 ${target.platform} 账号「${target.name || `账号 #${target.id}`}」的备注名称`
          : undefined
      }
      width={420}
      closeOnBackdrop
      closeOnEscape
      data-testid="browser-rename-dialog"
      footer={
        <>
          <Button text="取消" size="small" variant="ghost" onClick={onClose} />
          <Button
            data-testid="browser-rename-save-btn"
            text="保存"
            size="small"
            variant="primary"
            onClick={submit}
          />
        </>
      }
    >
      {target ? (
        <div className="flex w-full min-w-0 flex-col gap-1.5">
          <div className="flex items-center justify-between gap-2">
            <label htmlFor="browser-rename-input" className="text-xs font-medium text-ink">
              账号备注名
            </label>
            {onSyncUsername ? (
              <Button
                data-testid="browser-rename-sync-btn"
                text="重新抓取用户名"
                size="xs"
                icon="refresh-cw"
                variant="ghost"
                disabled={Boolean(syncDisabled)}
                onClick={() => onSyncUsername(target)}
              />
            ) : null}
          </div>
          <Input
            id="browser-rename-input"
            ref={inputRef}
            data-testid={`browser-name-${target.id}`}
            autoFocus
            value={draft.value}
            placeholder="请输入账号备注名"
            aria-label="编辑账号备注名"
            onChange={(e) => draft.onChange(e.target.value)}
            onCompositionStart={draft.onCompositionStart}
            onCompositionEnd={(e) => draft.onCompositionEnd(e.currentTarget.value)}
            onBlur={draft.onBlur}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.nativeEvent.isComposing) {
                e.preventDefault();
                submit();
              }
            }}
          />
        </div>
      ) : null}
    </Dialog>
  );
}

function ProxyAccountDialog({
  target,
  openSeq,
  errorText,
  saving,
  onClose,
  onSave,
}: {
  target: BrowserRowDTO | null;
  openSeq: number;
  errorText?: string;
  saving: boolean;
  onClose: () => void;
  onSave: (id: number, value: string) => void;
}) {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const draft = useSyncedDraft(
    target?.proxy ?? "",
    target ? `${target.id}:${openSeq}` : "closed",
    () => {},
    { debounceMs: 0 },
  );

  useEffect(() => {
    if (!target) return;
    inputRef.current?.focus();
    inputRef.current?.select();
  }, [target, openSeq]);

  const submit = () => {
    if (!target || saving) return;
    draft.flush();
    onSave(target.id, draft.value);
  };

  return (
    <Dialog
      open={Boolean(target)}
      onOpenChange={(open) => {
        if (!open && !saving) onClose();
      }}
      title="配置独立代理"
      description={
        target
          ? `为 ${target.platform} 账号「${target.name || `账号 #${target.id}`}」配置专属代理（留空跟随全局设置）`
          : undefined
      }
      width={460}
      closeOnBackdrop={!saving}
      closeOnEscape={!saving}
      data-testid="browser-proxy-dialog"
      footer={
        <>
          <Button text="取消" size="small" variant="ghost" disabled={saving} onClick={onClose} />
          <Button
            data-testid="browser-proxy-save-btn"
            text="保存代理"
            size="small"
            variant="primary"
            busy={saving}
            onClick={submit}
          />
        </>
      }
    >
      {target ? (
        <div className="flex w-full min-w-0 flex-col gap-1.5">
          <div className="flex items-center justify-between gap-2">
            <label htmlFor="browser-proxy-input" className="text-xs font-medium text-ink">
              代理地址
            </label>
            {draft.value.trim() ? (
              <Button
                text="清空（跟随全局）"
                size="xs"
                variant="ghost"
                disabled={saving}
                onClick={() => {
                  draft.onChange("");
                  inputRef.current?.focus();
                }}
              />
            ) : null}
          </div>
          <Input
            id="browser-proxy-input"
            ref={inputRef}
            data-testid={`browser-proxy-input-${target.id}`}
            autoFocus
            value={draft.value}
            disabled={saving}
            placeholder="专属代理（留空跟随全局设置），如 http://127.0.0.1:7890"
            aria-label="编辑独立代理"
            onChange={(e) => draft.onChange(e.target.value)}
            onCompositionStart={draft.onCompositionStart}
            onCompositionEnd={(e) => draft.onCompositionEnd(e.currentTarget.value)}
            onBlur={draft.onBlur}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.nativeEvent.isComposing) {
                e.preventDefault();
                submit();
              }
            }}
            className="font-mono-console"
          />
          {errorText ? (
            <span
              data-testid={`browser-proxy-err-${target.id}`}
              className="select-text text-[11px] text-status-danger"
            >
              {errorText}
            </span>
          ) : null}
        </div>
      ) : null}
    </Dialog>
  );
}

export function BrowserAccountDialogs({
  ready,
  busy,
  running,
  batchActive,
  newOpen,
  newPlatform,
  onNewOpenChange,
  onNewPlatformChange,
  onCloseNewDialog,
  onCreateBrowser,
  renameTarget,
  renameOpenSeq,
  onCloseRenameDialog,
  onCommitRename,
  onSyncRenameUsername,
  fingerprintTarget,
  onCloseFingerprint,
  proxyTarget,
  proxyOpenSeq,
  proxyError,
  proxySaving,
  onCloseProxyDialog,
  onSaveProxy,
  deleteTarget,
  onCloseDeleteDialog,
  onConfirmDelete,
  clearHistoryTargets,
  clearKeepRecent,
  clearFastMode,
  clearSubmitting,
  onClearKeepRecentChange,
  onClearFastModeChange,
  onCloseClearHistoryDialog,
  onConfirmClearHistory,
  probeImageTargets,
  probeImageSubmitting,
  onCloseProbeImageDialog,
  onConfirmProbeImage,
}: {
  ready: boolean;
  busy: boolean;
  running: boolean;
  batchActive: boolean;
  newOpen: boolean;
  newPlatform: string;
  onNewOpenChange: (open: boolean) => void;
  onNewPlatformChange: (platform: string) => void;
  onCloseNewDialog: () => void;
  onCreateBrowser: () => void;
  renameTarget: BrowserRowDTO | null;
  renameOpenSeq: number;
  onCloseRenameDialog: () => void;
  onCommitRename: (id: number, value: string) => void;
  onSyncRenameUsername: (row: BrowserRowDTO) => void;
  fingerprintTarget: BrowserRowDTO | null;
  onCloseFingerprint: () => void;
  proxyTarget: BrowserRowDTO | null;
  proxyOpenSeq: number;
  proxyError: string;
  proxySaving: boolean;
  onCloseProxyDialog: () => void;
  onSaveProxy: (id: number, value: string) => void;
  deleteTarget: BrowserRowDTO | null;
  onCloseDeleteDialog: () => void;
  onConfirmDelete: () => void;
  clearHistoryTargets: BrowserRowDTO[] | null;
  clearKeepRecent: string;
  clearFastMode: boolean;
  clearSubmitting: boolean;
  onClearKeepRecentChange: (val: string) => void;
  onClearFastModeChange: (val: boolean) => void;
  onCloseClearHistoryDialog: () => void;
  onConfirmClearHistory: () => void;
  probeImageTargets: BrowserRowDTO[] | null;
  probeImageSubmitting: boolean;
  onCloseProbeImageDialog: () => void;
  onConfirmProbeImage: () => void;
}) {
  return (
    <>
      {/* 新建账号弹窗 */}
      <Dialog
        open={newOpen}
        onOpenChange={(open) => {
          if (!open) onCloseNewDialog();
          else onNewOpenChange(true);
        }}
        title="新建账号"
        description="选择平台创建独立浏览器环境，登录成功后自动抓取账号用户名"
        width={460}
        closeOnBackdrop
        closeOnEscape
        data-testid="browser-new-dialog"
        footer={
          <>
            <Button text="取消" size="small" variant="ghost" onClick={onCloseNewDialog} />
            <Button
              data-testid="browser-create-btn"
              text="创建账号"
              size="small"
              icon="plus"
              variant="primary"
              autoFocus
              disabled={running}
              onClick={onCreateBrowser}
            />
          </>
        }
      >
        <div className="flex w-full min-w-0 flex-col gap-3.5">
          <div className="flex flex-col gap-1.5">
            <span className="text-xs font-medium text-ink">所属平台</span>
            <div
              role="radiogroup"
              aria-label="选择新建账号平台"
              className="grid grid-cols-2 gap-2"
            >
              {PROVIDER_OPTIONS.map((opt) => {
                const active = newPlatform === opt.value;
                const mark = getProviderMark(opt.value);
                return (
                  <button
                    key={opt.value}
                    type="button"
                    role="radio"
                    aria-checked={active}
                    data-testid={`browser-new-platform-${opt.value}`}
                    onClick={() => onNewPlatformChange(opt.value)}
                    className={cn(
                      "flex cursor-pointer items-center gap-2 rounded-[10px] border px-3 py-2 text-xs transition-colors duration-150 select-none",
                      active
                        ? "border-accent-border bg-accent-soft font-semibold text-accent"
                        : "border-hairline bg-sunken font-medium text-ink hover:bg-sunken-hover",
                    )}
                  >
                    {mark ? (
                      <img
                        src={mark}
                        alt=""
                        aria-hidden="true"
                        className="size-4 shrink-0 object-contain"
                        draggable={false}
                      />
                    ) : null}
                    <span>{opt.label}</span>
                  </button>
                );
              })}
            </div>
            <span className="text-[11px] text-muted">
              创建后将自动打开内置浏览器窗口以便扫码或登录；登录成功后会自动读取账号用户名作为名称，也可随时点击账号名重命名。
            </span>
          </div>

          {!ready ? (
            <div className="flex items-center gap-1.5 rounded-[10px] border border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] px-2.5 py-2 text-[11px] text-status-warn">
              <Icon name="alert-triangle" size={12} className="shrink-0" />
              <span>
                {busy
                  ? "内置浏览器正在安装中，安装完成后即可打开登录。"
                  : "尚未安装内置浏览器，请先前往设置完成安装。"}
              </span>
            </div>
          ) : null}
        </div>
      </Dialog>

      {/* 重命名账号弹窗 */}
      <RenameAccountDialog
        target={renameTarget}
        openSeq={renameOpenSeq}
        syncDisabled={Boolean(running || batchActive || renameTarget?.pending)}
        onClose={onCloseRenameDialog}
        onCommit={onCommitRename}
        onSyncUsername={onSyncRenameUsername}
      />

      {fingerprintTarget ? (
        <FingerprintDialog
          key={fingerprintTarget.id}
          id={fingerprintTarget.id}
          name={fingerprintTarget.name || fingerprintTarget.platform}
          onClose={onCloseFingerprint}
        />
      ) : null}

      {/* 配置独立代理弹窗 */}
      <ProxyAccountDialog
        target={proxyTarget}
        openSeq={proxyOpenSeq}
        errorText={proxyError}
        saving={proxySaving}
        onClose={onCloseProxyDialog}
        onSave={onSaveProxy}
      />

      {/* 删除账号警告确认弹窗 */}
      <Dialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => {
          if (!open) onCloseDeleteDialog();
        }}
        title="删除账号"
        description="此操作不可撤销，请确认是否继续"
        width={440}
        closeOnBackdrop
        closeOnEscape
        data-testid="browser-delete-dialog"
        footer={
          <>
            <Button text="取消" size="small" variant="ghost" onClick={onCloseDeleteDialog} />
            <Button
              data-testid="browser-delete-confirm-btn"
              text="确认删除"
              size="small"
              icon="trash-2"
              variant="danger"
              onClick={onConfirmDelete}
            />
          </>
        }
      >
        {deleteTarget ? (
          <div className="flex w-full min-w-0 flex-col gap-2.5">
            <div className="flex items-start gap-2.5 rounded-[12px] border border-[var(--status-danger-border)] bg-[var(--status-danger-bg)] p-3 text-xs text-status-danger">
              <Icon name="alert-triangle" size={16} className="mt-0.5 shrink-0" />
              <div className="flex min-w-0 flex-1 flex-col gap-1">
                <span className="font-semibold">
                  {`即将永久删除 ${deleteTarget.platform} 账号「${deleteTarget.name || `账号 #${deleteTarget.id}`}」`}
                </span>
                <span className="text-[11px] leading-relaxed">
                  删除后将移除该账号，并清理本地浏览器数据与登录状态，无法恢复。
                </span>
              </div>
            </div>

            {deleteTarget.isRunning || deleteTarget.active ? (
              <div className="flex items-center gap-2 rounded-[10px] border border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] px-3 py-2 text-[11px] text-status-warn">
                <Icon name="info" size={13} className="shrink-0" />
                <span>
                  {`该账号当前${deleteTarget.active ? "正在执行任务" : "浏览器窗口运行中"}，确认删除将立即停止窗口。`}
                </span>
              </div>
            ) : null}
          </div>
        ) : null}
      </Dialog>

      {/* 清理平台聊天历史确认弹窗 */}
      <Dialog
        open={Boolean(clearHistoryTargets)}
        onOpenChange={(open) => {
          if (!open && !clearSubmitting) onCloseClearHistoryDialog();
        }}
        title="清理平台聊天历史"
        description="通过内置浏览器清理豆包、千问、千问国际、Gemini 或即梦网页端的历史对话"
        width={460}
        closeOnBackdrop={!clearSubmitting}
        closeOnEscape={!clearSubmitting}
        data-testid="browser-clear-history-dialog"
        footer={
          <>
            <Button
              text="取消"
              size="small"
              variant="ghost"
              disabled={clearSubmitting}
              onClick={onCloseClearHistoryDialog}
            />
            <Button
              data-testid="browser-clear-history-confirm-btn"
              text={clearSubmitting ? "启动中..." : "开始清理"}
              size="small"
              icon="trash-2"
              variant="danger"
              disabled={clearSubmitting}
              busy={clearSubmitting}
              onClick={onConfirmClearHistory}
            />
          </>
        }
      >
        {clearHistoryTargets ? (
          <div className="flex w-full min-w-0 flex-col gap-3">
            <div className="flex items-start gap-2.5 rounded-[12px] border border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] p-3 text-xs text-status-warn">
              <Icon name="alert-triangle" size={16} className="mt-0.5 shrink-0" />
              <div className="flex min-w-0 flex-1 flex-col gap-1">
                <span className="font-semibold">
                  {clearHistoryTargets.length === 1
                    ? `即将清理 ${clearHistoryTargets[0].platform} 账号「${clearHistoryTargets[0].name || `账号 #${clearHistoryTargets[0].id}`}」的聊天历史`
                    : `即将批量清理 ${clearHistoryTargets.length} 个账号的平台聊天历史`}
                </span>
                <span className="text-[11px] leading-relaxed">
                  平台端历史对话删除后不可恢复；不会删除账号本身、登录状态或本地已保存图片。
                </span>
              </div>
            </div>

            <div className="flex flex-col gap-1.5">
              <span className="text-xs font-medium text-ink">保留最近对话条数</span>
              <div className="flex flex-wrap items-center gap-1.5">
                {KEEP_RECENT_PRESETS.map((preset) => {
                  const active = clearKeepRecent.trim() === String(preset.value);
                  return (
                    <button
                      key={preset.value}
                      type="button"
                      data-testid={`clear-history-keep-${preset.value}`}
                      onClick={() => onClearKeepRecentChange(String(preset.value))}
                      className={cn(
                        "tnum cursor-pointer rounded-[8px] border px-2.5 py-1 text-xs transition-colors duration-150 select-none",
                        active
                          ? "border-accent-border bg-accent-soft font-semibold text-accent"
                          : "border-hairline bg-sunken font-medium text-ink hover:bg-sunken-hover",
                      )}
                    >
                      {preset.label}
                    </button>
                  );
                })}
                <div className="inline-flex items-center gap-1.5 pl-1">
                  <span className="text-[11px] text-muted">自定义</span>
                  <Input
                    data-testid="clear-history-keep-input"
                    value={clearKeepRecent}
                    onChange={(e) => onClearKeepRecentChange(e.target.value.replace(/[^\d]/g, ""))}
                    aria-label="保留最近对话条数"
                    className="tnum w-[68px]"
                  />
                </div>
              </div>
            </div>

            <div className="flex items-center justify-between gap-3 rounded-[10px] border border-hairline bg-sunken px-3 py-2.5">
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="text-xs font-medium text-ink">极速模式（推荐）</span>
                <span className="text-[11px] leading-relaxed text-muted">
                  首条删除自动捕获平台接口后并发快删，不同平台之间并行清理；遇风控或不支持时自动回退逐条处理。
                </span>
              </div>
              <Switch
                data-testid="clear-history-fast-switch"
                size="small"
                aria-label="极速模式"
                checked={clearFastMode}
                onCheckedChange={onClearFastModeChange}
              />
            </div>

            <div className="flex items-start gap-2 rounded-[10px] border border-hairline bg-sunken px-3 py-2 text-[11px] leading-relaxed text-muted">
              <Icon name="info" size={13} className="mt-0.5 shrink-0" />
              <span>
                豆包会自动跳过「项目」分组下的对话；如遇未登录或安全验证将自动暂停，可随时在顶部停止。
              </span>
            </div>
          </div>
        ) : null}
      </Dialog>

      {/* 检测豆包生图能力确认弹窗 */}
      <Dialog
        open={Boolean(probeImageTargets)}
        onOpenChange={(open) => {
          if (!open && !probeImageSubmitting) onCloseProbeImageDialog();
        }}
        title="检测豆包生图能力"
        description="手动实测豆包服务端是否正常分配生图能力，不会随日常同步自动执行"
        width={460}
        closeOnBackdrop={!probeImageSubmitting}
        closeOnEscape={!probeImageSubmitting}
        data-testid="browser-probe-image-dialog"
        footer={
          <>
            <Button
              text="取消"
              size="small"
              variant="ghost"
              disabled={probeImageSubmitting}
              onClick={onCloseProbeImageDialog}
            />
            <Button
              data-testid="browser-probe-image-confirm-btn"
              text={probeImageSubmitting ? "启动中..." : "开始检测"}
              size="small"
              icon="wand-sparkles"
              variant="primary"
              disabled={probeImageSubmitting}
              busy={probeImageSubmitting}
              onClick={onConfirmProbeImage}
            />
          </>
        }
      >
        {probeImageTargets ? (
          <div className="flex w-full min-w-0 flex-col gap-3">
            <div className="flex items-start gap-2.5 rounded-[12px] border border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] p-3 text-xs text-status-warn">
              <Icon name="alert-triangle" size={16} className="mt-0.5 shrink-0" />
              <div className="flex min-w-0 flex-1 flex-col gap-1">
                <span className="font-semibold">
                  {probeImageTargets.length === 1
                    ? `即将检测豆包账号「${probeImageTargets[0].name || `账号 #${probeImageTargets[0].id}`}」的生图能力`
                    : `即将逐个检测 ${probeImageTargets.length} 个豆包账号的生图能力`}
                </span>
                <span className="text-[11px] leading-relaxed">
                  每个账号会发送 1 条极简文生图测试请求（正常账号将消耗 1 次生图额度），检测完成后会自动清理临时测试对话。
                </span>
              </div>
            </div>

            <div className="flex items-start gap-2 rounded-[10px] border border-hairline bg-sunken px-3 py-2 text-[11px] leading-relaxed text-muted">
              <Icon name="info" size={13} className="mt-0.5 shrink-0" />
              <span>
                被豆包服务端静默降级为纯文本（不出图）的账号将自动标为「生图受限」并当日停用；发送后掉线的账号将标为「未登录」。可随时在顶部点击「停止检测」中断。
              </span>
            </div>
          </div>
        ) : null}
      </Dialog>
    </>
  );
}
