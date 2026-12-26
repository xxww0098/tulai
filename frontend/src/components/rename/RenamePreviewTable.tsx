import { Icon, IconButton, Tooltip, VirtualList } from "@/components/ui";
import { cn } from "@/lib/cn";
import { Rename, invokeIpc } from "@/lib/ipc";
import { useSyncedDraft } from "@/lib/useSyncedDraft";
import type { RenameRowDTO, RenameStateDTO } from "@/store";

function RenamePreviewRow({
  row,
  totalRows,
  editable,
  busy,
}: {
  row: RenameRowDTO;
  totalRows: number;
  editable: boolean;
  busy: boolean;
}) {
  const draft = useSyncedDraft(
    row.draft || "",
    `rn-row-${row.path || row.index}`,
    (next) => void invokeIpc(() => Rename.renameSetDraft(row.index, next), { toastOnError: true }),
    { debounceMs: 90 },
  );

  return (
    <div
      data-testid={`rename-row-${row.index}`}
      className="grid h-[38px] grid-cols-[1fr_1fr_82px] items-center gap-3 px-4 transition-colors hover:bg-sunken/60 focus-within:bg-sunken/60"
    >
      <div className="flex min-w-0 flex-1 items-center gap-2">
        <span className="tnum w-8 shrink-0 text-right text-xs text-subtle">{row.index + 1}</span>
        <Tooltip content={row.oldName} side="top">
          <span
            tabIndex={0}
            className="min-w-0 flex-1 truncate rounded text-xs text-ink select-text focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]"
          >
            {row.oldName}
          </span>
        </Tooltip>
      </div>

      <div className="flex min-w-0 flex-1 items-center gap-2">
        <Icon
          name="arrow-right"
          size={14}
          className={row.changed ? "shrink-0 text-accent" : "invisible shrink-0"}
        />
        {editable ? (
          <input
            data-testid={`rename-draft-${row.index}`}
            type="text"
            disabled={busy}
            value={draft.value}
            aria-label={`第 ${row.index + 1} 行新文件名`}
            onChange={(e) => draft.onChange(e.target.value)}
            onCompositionStart={draft.onCompositionStart}
            onCompositionEnd={(e) => draft.onCompositionEnd(e.currentTarget.value)}
            onBlur={draft.onBlur}
            onPaste={(e) => {
              const raw = e.clipboardData?.getData("text/plain") ?? "";
              const normalized = raw.replace(/\r\n/g, "\n").replace(/\r/g, "\n").replace(/\n$/, "");
              if (normalized.includes("\n")) {
                e.preventDefault();
                draft.flush();
                void invokeIpc(() => Rename.renamePasteLines(row.index, raw), {
                  toastOnError: true,
                });
              }
            }}
            className={cn(
              "h-7 min-w-0 flex-1 border-0 border-b border-hairline bg-transparent px-1 text-xs transition-colors",
              "focus:border-accent focus:outline-none disabled:cursor-not-allowed disabled:opacity-50",
              row.changed ? "font-medium text-accent" : "text-muted",
            )}
          />
        ) : (
          <Tooltip content={row.newName || row.oldName} side="top">
            <div
              tabIndex={0}
              className={cn(
                "flex h-7 min-w-0 flex-1 items-center rounded px-1 text-xs select-text focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]",
                row.changed ? "font-medium text-accent" : "text-subtle",
              )}
            >
              <span className="truncate">{row.newName || row.oldName}</span>
            </div>
          </Tooltip>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-0.5">
        <IconButton
          icon="arrow-up"
          variant="ghost"
          size={26}
          disabled={busy || row.index <= 0}
          aria-label="上移"
          onClick={() => {
            if (row.index > 0) {
              void invokeIpc(() => Rename.renameMoveRow(row.index, row.index - 1), {
                toastOnError: true,
              });
            }
          }}
        />
        <IconButton
          icon="arrow-down"
          variant="ghost"
          size={26}
          disabled={busy || row.index >= totalRows - 1}
          aria-label="下移"
          onClick={() => {
            if (row.index < totalRows - 1) {
              void invokeIpc(() => Rename.renameMoveRow(row.index, row.index + 1), {
                toastOnError: true,
              });
            }
          }}
        />
        <IconButton
          icon="x"
          variant="ghost"
          size={26}
          disabled={busy}
          aria-label="移除"
          onClick={() => void invokeIpc(() => Rename.renameRemoveAt(row.index), { toastOnError: true })}
          className="text-subtle hover:text-ink"
        />
      </div>
    </div>
  );
}

export function RenamePreviewTable({ st, inlineEditable }: { st: RenameStateDTO; inlineEditable: boolean }) {
  const rows = st.rows ?? [];
  const busy = Boolean(st.busy);
  const bannerText = st.err || st.planErr || st.note || "";
  const isBannerError = Boolean(st.err || st.planErr);

  return (
    <section
      data-testid="rename-preview"
      className={cn(
        "flex min-h-0 flex-1 flex-col",
        st.mode !== 1 && "border-t border-divider",
        rows.length === 0 ? "bg-paper/60" : "bg-card",
      )}
    >
      {bannerText ? (
        <div
          data-testid="rename-banner"
          role={isBannerError ? "alert" : "status"}
          className={cn(
            "flex shrink-0 items-center gap-2 border-b px-4 py-1.5 text-xs select-text",
            isBannerError
              ? "border-[var(--status-danger-border)] bg-[var(--status-danger-bg)] text-status-danger"
              : "border-divider bg-sunken/70 text-muted",
          )}
        >
          <Icon name={isBannerError ? "alert-circle" : "info"} size={13} className="shrink-0" />
          <span className="max-h-16 min-w-0 flex-1 overflow-y-auto break-all">{bannerText}</span>
        </div>
      ) : null}

      {rows.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center select-none">
          <p className="text-[13px] text-muted">拖入或粘贴文件和文件夹，预览新文件名</p>
        </div>
      ) : (
        <div className="flex min-h-0 flex-1 flex-col">
          <div className="grid h-8 shrink-0 grid-cols-[1fr_1fr_82px] items-center gap-3 border-b border-divider bg-card-header px-4 text-xs font-medium text-muted">
            <span className="min-w-0 flex-1 pl-10">原文件名</span>
            <span className="min-w-0 flex-1 pl-[26px]">{inlineEditable ? "新文件名" : "新文件名预览"}</span>
            <span className="w-[82px] shrink-0 text-center">操作</span>
          </div>

          <VirtualList
            data-testid="rename-row-list"
            items={rows}
            estimateSize={38}
            className="min-h-0 flex-1 py-1"
            getItemKey={(r) => r.path || String(r.index)}
            renderItem={(row) => (
              <RenamePreviewRow row={row} totalRows={rows.length} editable={inlineEditable} busy={busy} />
            )}
          />
        </div>
      )}
    </section>
  );
}
