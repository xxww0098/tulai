import type { RefObject } from "react";
import { EmptyNotice, FlushPane } from "@/components/primitives";
import {
  Badge,
  Button,
  DropdownMenu,
  IconButton,
  Input,
  Select,
  Textarea,
  Tooltip,
  Tabs,
  type MenuActionItem,
  type SelectOption,
} from "@/components/ui";
import { cn } from "@/lib/cn";
import { modKeyLabel } from "@/lib/shortcuts";
import type { UseSyncedDraftResult } from "@/lib/useSyncedDraft";
import type { PromptsStateDTO } from "@/store";
import type { EditorViewMode, PromptBlock } from "./promptBlocks";

export function PromptEditorPane({
  st,
  isDirty,
  noteIsError,
  draftKind,
  editorKindOptions,
  viewMode,
  blocks,
  charCount,
  lineCount,
  supportsGlobalSuffix,
  suffixActive,
  combinedPreview,
  previewExpanded,
  confirmDelete,
  targetButtonText,
  applyMenuItems,
  overflowMenuItems,
  nameDraft,
  textDraft,
  editorBodyRef,
  onDraftKindChange,
  onViewModeChange,
  onApplyCurrent,
  onSaveEdits,
  onCopyText,
  onDiscardEdits,
  onDeleteConfirm,
  onConfirmDeleteChange,
  onPreviewExpandedChange,
  onFocusSuffixInput,
}: {
  st: PromptsStateDTO;
  isDirty: boolean;
  noteIsError: boolean;
  draftKind: string;
  editorKindOptions: SelectOption[];
  viewMode: EditorViewMode;
  blocks: PromptBlock[];
  charCount: number;
  lineCount: number;
  supportsGlobalSuffix: boolean;
  suffixActive: boolean;
  combinedPreview: string;
  previewExpanded: boolean;
  confirmDelete: boolean;
  targetButtonText: string;
  applyMenuItems: MenuActionItem[];
  overflowMenuItems: MenuActionItem[];
  nameDraft: UseSyncedDraftResult;
  textDraft: UseSyncedDraftResult;
  editorBodyRef: RefObject<HTMLTextAreaElement | null>;
  onDraftKindChange: (kind: string) => void;
  onViewModeChange: (mode: EditorViewMode) => void;
  onApplyCurrent: () => void;
  onSaveEdits: () => void;
  onCopyText: (text: string, message: string) => void;
  onDiscardEdits: () => void;
  onDeleteConfirm: () => void;
  onConfirmDeleteChange: (open: boolean) => void;
  onPreviewExpandedChange: (open: boolean) => void;
  onFocusSuffixInput: () => void;
}) {
  if (!st.selectedId) {
    return (
      <FlushPane data-testid="prompts-editor">
        <EmptyNotice className="flex-1" title="选择模板后可编辑并填入工作台" />
      </FlushPane>
    );
  }

  const canPreview = supportsGlobalSuffix && suffixActive && Boolean(combinedPreview);
  const hasText = Boolean(textDraft.value.trim());

  return (
    <FlushPane data-testid="prompts-editor" className="min-w-0 flex-1">
      <div className="flex shrink-0 flex-wrap items-center gap-2 bg-card-header px-3 py-2">
        <Input
          data-testid="prompts-edit-name"
          size="small"
          value={nameDraft.value}
          placeholder="模板名称"
          aria-label="模板名称"
          onChange={(e) => nameDraft.onChange(e.target.value)}
          onCompositionStart={nameDraft.onCompositionStart}
          onCompositionEnd={(e) => nameDraft.onCompositionEnd(e.currentTarget.value)}
          onBlur={nameDraft.onBlur}
          className="min-w-[116px] flex-1"
        />
        <div className="w-[86px] shrink-0">
          <Select
            data-testid="prompts-edit-kind"
            size="small"
            aria-label="模板分类"
            options={editorKindOptions}
            value={draftKind}
            onValueChange={onDraftKindChange}
          />
        </div>
        <div className="ml-auto flex items-center gap-1.5">
          <Tooltip
            content={st.selectedIsBln ? "保存为新模板，保留内置原版" : `保存修改 (${modKeyLabel()}S)`}
            side="bottom"
          >
            <Button
              data-testid="prompts-save-btn"
              text={st.selectedIsBln ? "另存副本" : "保存"}
              size="small"
              variant={isDirty ? "primary" : "outline"}
              disabled={!isDirty || !hasText}
              onClick={onSaveEdits}
            />
          </Tooltip>
          <div className="inline-flex items-center">
            <Button
              data-testid="prompts-apply-btn"
              text={targetButtonText}
              size="small"
              variant={isDirty ? "outline" : "primary"}
              disabled={!hasText}
              onClick={onApplyCurrent}
              className="rounded-r-none"
            />
            <DropdownMenu
              align="end"
              side="bottom"
              items={applyMenuItems}
              trigger={
                <Button
                  data-testid="prompts-apply-menu-btn"
                  size="small"
                  variant={isDirty ? "outline" : "primary"}
                  icon="chevron-down"
                  iconSize={13}
                  aria-label="选择填入目标工作台"
                  disabled={!hasText}
                  className={cn("-ml-px rounded-l-none px-1.5", !isDirty && "border-l-on-accent/30")}
                />
              }
            />
          </div>
          <DropdownMenu
            align="end"
            side="bottom"
            items={overflowMenuItems}
            trigger={
              <IconButton
                data-testid="prompts-more-btn"
                icon="ellipsis"
                size="small"
                variant="ghost"
                aria-label="更多模板操作"
              />
            }
          />
        </div>
      </div>

      <div className="flex shrink-0 flex-wrap items-center gap-2 border-b border-divider px-3 py-2">
        <Tabs
          aria-label="正文视图模式"
          size="small"
          value={viewMode}
          onValueChange={(value) => onViewModeChange(value === "reader" ? "reader" : "edit")}
          options={[
            { value: "edit", label: "编辑", "data-testid": "prompts-view-edit" },
            { value: "reader", label: "分段阅读", "data-testid": "prompts-view-reader" },
          ]}
        />
        {isDirty ? (
          <Badge data-testid="prompts-dirty-badge" text="未保存" variant="warn" />
        ) : st.note ? (
          <span
            role="status"
            className={cn(
              "min-w-0 flex-1 truncate text-xs",
              noteIsError ? "text-status-danger" : "text-muted",
            )}
          >
            {st.note}
          </span>
        ) : null}
        <div className="ml-auto flex items-center gap-1">
          {isDirty && (
            <Button
              data-testid="prompts-discard-btn"
              text="撤销修改"
              size="xs"
              icon="undo-2"
              variant="ghost"
              onClick={onDiscardEdits}
            />
          )}
          <Button
            data-testid="prompts-copy-btn"
            text="复制正文"
            size="xs"
            icon="copy"
            variant="ghost"
            disabled={!hasText}
            onClick={() => onCopyText(textDraft.value, "已复制提示词正文")}
          />
        </div>
      </div>
      {confirmDelete && !st.selectedIsBln && (
        <div
          role="alert"
          className="flex shrink-0 items-center gap-2 bg-[var(--status-danger-bg)] px-3 py-2 text-xs text-status-danger"
        >
          <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
            删除模板「{st.selectedName}」？此操作无法撤销。
          </span>
          <Button text="取消" size="small" variant="ghost" onClick={() => onConfirmDeleteChange(false)} />
          <Button
            data-testid="prompts-delete-confirm-btn"
            text="确认删除"
            size="small"
            variant="danger"
            onClick={onDeleteConfirm}
          />
        </div>
      )}
      {viewMode === "edit" ? (
        <Textarea
          key="edit"
          ref={editorBodyRef}
          data-testid="prompts-edit-body"
          value={textDraft.value}
          placeholder="输入提示词，空行分段"
          aria-label="提示词正文"
          onChange={(e) => textDraft.onChange(e.target.value)}
          onCompositionStart={textDraft.onCompositionStart}
          onCompositionEnd={(e) => textDraft.onCompositionEnd(e.currentTarget.value)}
          onBlur={textDraft.onBlur}
          className="scroll-gutter min-h-0 flex-1 rounded-none border-0 bg-card px-4 py-3 text-[14px] leading-[1.8] focus:ring-inset"
        />
      ) : (
        <div
          data-testid="prompts-reader-view"
          className="scroll-gutter min-h-0 flex-1 divide-y divide-divider overflow-y-auto px-4"
        >
          {blocks.length === 0 && <p className="py-4 text-xs text-muted">暂无正文</p>}
          {blocks.map((blk) => (
            <div
              key={blk.id}
              className="flex items-start gap-3 py-4"
              onDoubleClick={() => {
                onViewModeChange("edit");
                queueMicrotask(() => editorBodyRef.current?.focus());
              }}
            >
              <div className="min-w-0 flex-1 select-text [overflow-wrap:anywhere]">
                {blk.heading && <h3 className="mb-1 text-[13px] font-semibold">{blk.heading}</h3>}
                <p className="whitespace-pre-wrap text-[14px] leading-[1.8]">{blk.body}</p>
              </div>
              <Tooltip content="复制此段" side="left">
                <IconButton
                  icon="copy"
                  size="xs"
                  variant="ghost"
                  aria-label="复制此段"
                  onClick={() =>
                    onCopyText(blk.heading ? `${blk.heading}：${blk.body}` : blk.body, "已复制该段内容")
                  }
                />
              </Tooltip>
            </div>
          ))}
        </div>
      )}

      <footer className="shrink-0 border-t border-divider bg-card-header px-3 py-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div
            data-testid="prompts-preview-stats"
            className="tnum flex items-center gap-3 text-[11px] text-muted"
          >
            <span>{charCount} 字符</span>
            <span>{lineCount} 行</span>
            <span>{blocks.length} 段</span>
          </div>
          {!supportsGlobalSuffix ? (
            <span data-testid="prompts-combined-preview" className="text-[11px] text-muted">
              「{draftKind}」模式发送时不附加全局后缀
            </span>
          ) : canPreview ? (
            <div className="flex items-center gap-2">
              {previewExpanded && (
                <Button
                  text="复制完整提示词"
                  size="xs"
                  icon="copy"
                  variant="ghost"
                  onClick={() => onCopyText(combinedPreview, "已复制含后缀完整提示词")}
                />
              )}
              <Button
                text={previewExpanded ? "收起预览" : "预览发送内容"}
                size="xs"
                variant="ghost"
                aria-expanded={previewExpanded}
                aria-controls="prompts-send-preview"
                onClick={() => onPreviewExpandedChange(!previewExpanded)}
              />
            </div>
          ) : (
            <Button size="xs" variant="ghost" text="设置自由生图后缀" onClick={onFocusSuffixInput} />
          )}
        </div>
        {canPreview && previewExpanded && (
          <pre
            id="prompts-send-preview"
            data-testid="prompts-combined-preview"
            className="mt-2 max-h-[120px] overflow-y-auto whitespace-pre-wrap font-sans text-xs leading-relaxed select-text [overflow-wrap:anywhere]"
          >
            {combinedPreview}
          </pre>
        )}
      </footer>
    </FlushPane>
  );
}
