import { PageToolbar } from "@/components/primitives";
import { Button, Icon, IconButton, Tooltip } from "@/components/ui";
import type { SharedExitHintDTO } from "@/mygo";

export function BrowserRuntimeCard({
  ready,
  busy,
  missingHint,
  onOpenBrowserSettings,
}: {
  ready: boolean;
  busy: boolean;
  missingHint?: string;
  onOpenBrowserSettings: () => void;
}) {
  if (ready && !missingHint) return null;

  return (
    <PageToolbar
      left={
        <div className="flex flex-wrap items-center gap-2">
          {!ready ? (
            <div
              data-testid="pool-runtime-notice"
              className="inline-flex h-7 items-center gap-1.5 rounded-[10px] border border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] px-2.5 text-[11px] font-medium text-status-warn"
            >
              <Icon name="alert-triangle" size={12} className="shrink-0" />
              <span>{busy ? "内置浏览器下载中..." : "尚未安装内置浏览器"}</span>
              <button
                type="button"
                data-testid="browser-go-settings-btn"
                onClick={onOpenBrowserSettings}
                className="cursor-pointer font-semibold underline underline-offset-2 hover:opacity-80"
              >
                {busy ? "查看进度" : "前往设置安装"}
              </button>
            </div>
          ) : null}

          {missingHint ? (
            <div
              data-testid="browser-missing-hint"
              className="inline-flex h-7 items-center gap-1.5 rounded-[10px] border border-[var(--status-warn-border)] bg-[var(--status-warn-bg)] px-2.5 text-[11px] font-medium text-status-warn"
            >
              <Icon name="info" size={12} className="shrink-0" />
              <span>{missingHint}</span>
            </div>
          ) : null}
        </div>
      }
    />
  );
}

export function BrowserSharedExitHintBar({
  hints,
  onOpenSendIntervalSettings,
  onDismiss,
}: {
  hints: SharedExitHintDTO[];
  onOpenSendIntervalSettings: () => void;
  onDismiss: () => void;
}) {
  if (hints.length === 0) return null;

  return (
    <div
      data-testid="browser-shared-exit-hint"
      className="animate-tulai-banner-in flex flex-wrap items-center justify-between gap-2 border-t border-[var(--status-warn-border)]/70 bg-[var(--status-warn-bg)]/65 px-3.5 py-1.5"
    >
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        {hints.map((hint) => (
          <div
            key={hint.platform}
            data-testid={`browser-shared-exit-hint-${hint.platform}`}
            className="flex min-w-0 items-center gap-1.5"
          >
            <Icon name="alert-triangle" size={12} className="shrink-0 text-status-warn" />
            <Tooltip content={hint.message} side="top">
              <span
                tabIndex={0}
                className="truncate rounded text-[11px] text-status-warn focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]"
              >
                {hint.message}
              </span>
            </Tooltip>
          </div>
        ))}
      </div>
      <div className="flex shrink-0 items-center gap-1.5">
        <Button
          data-testid="browser-shared-exit-interval-btn"
          text="调整间隔"
          size="xs"
          variant="outline"
          onClick={onOpenSendIntervalSettings}
        />
        <Tooltip content="关闭提示" side="top">
          <IconButton
            data-testid="browser-shared-exit-dismiss-btn"
            icon="x"
            size="xs"
            variant="ghost"
            aria-label="关闭提示"
            className="text-status-warn/80 hover:bg-[var(--status-warn-border)]/35 hover:text-status-warn"
            onClick={onDismiss}
          />
        </Tooltip>
      </div>
    </div>
  );
}
