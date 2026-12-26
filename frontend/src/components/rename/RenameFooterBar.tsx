import { Button, DropdownMenu, Icon } from "@/components/ui";
import { Rename, invokeIpc } from "@/lib/ipc";
import type { RenameStateDTO } from "@/store";
import { SORT_OPTIONS } from "./renameHelpers";

export function RenameFooterBar({ st }: { st: RenameStateDTO }) {
  const count = st.rows?.length ?? 0;
  const busy = Boolean(st.busy);
  const sortValue = SORT_OPTIONS.some((o) => o.value === st.sortBy) ? st.sortBy : "名称升序";

  return (
    <footer className="flex shrink-0 flex-wrap items-center gap-x-1 gap-y-2 border-t border-divider px-3 py-2.5">
      <Button
        text="添加文件"
        icon="file-plus"
        variant="outline"
        disabled={busy}
        onClick={() => void invokeIpc(() => Rename.renamePickFiles(), { toastOnError: true })}
      />
      <DropdownMenu
        align="start"
        side="top"
        trigger={
          <Button text="添加文件夹" variant="ghost" disabled={busy}>
            <Icon name="chevron-down" size={13} />
          </Button>
        }
        items={[
          {
            id: "pick-folder-files",
            label: "导入文件夹内全部文件",
            icon: "folder-tree",
            onSelect: () => void invokeIpc(() => Rename.renamePickFolder(true), { toastOnError: true }),
          },
          {
            id: "pick-folder-self",
            label: "添加文件夹本身",
            icon: "folder",
            onSelect: () => void invokeIpc(() => Rename.renamePickFolder(false), { toastOnError: true }),
          },
        ]}
      />
      <DropdownMenu
        align="start"
        side="top"
        trigger={
          <Button
            data-testid="rename-sort-select"
            variant="ghost"
            icon="arrow-up-down"
            text={sortValue}
            aria-label={`排序方式，当前按${sortValue}`}
            disabled={busy}
          />
        }
        items={SORT_OPTIONS.map((opt) => ({
          id: `sort-${opt.value}`,
          label: opt.label,
          icon: sortValue === opt.value ? "check" : undefined,
          onSelect: () =>
            void invokeIpc(() => Rename.renameSetField("sortBy", opt.value), { toastOnError: true }),
        }))}
      />
      <Button
        text="清空列表"
        variant="ghost"
        disabled={busy || !count}
        onClick={() => void invokeIpc(() => Rename.renameClear(), { toastOnError: true })}
      />
      {st.canUndo && (
        <Button
          text="撤销上次"
          icon="undo-2"
          variant="ghost"
          disabled={busy}
          onClick={() => void invokeIpc(() => Rename.renameUndo(), { toastOnError: true })}
        />
      )}
      <div className="ml-auto flex items-center gap-3">
        {count > 0 && <span className="tnum text-xs text-muted">共 {count} 个文件</span>}
        <Button
          data-testid="rename-apply-btn"
          variant="primary"
          disabled={busy || !count || !st.changedCount || Boolean(st.planErr)}
          onClick={() => void invokeIpc(() => Rename.renameApply(), { toastOnError: true })}
          text={st.changedCount > 0 ? `重命名 ${st.changedCount} 个文件` : "执行重命名"}
        />
      </div>
    </footer>
  );
}
