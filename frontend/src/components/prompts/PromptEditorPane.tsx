import type { RefObject } from "react";
import { EmptyNotice, FlushPane } from "@/components/primitives";
import {
  Badge,
  Button,
  DropdownMenu,
  Icon,
  IconButton,
  Input,
  Select,
  Textarea,
  Tooltip,
  TooltipGroup,
  type MenuActionItem,
  type SelectOption,
} from "@/components/ui";
import { cn } from "@/lib/cn";
import { modKeyLabel } from "@/lib/shortcuts";
import type { UseSyncedDraftResult } from "@/lib/useSyncedDraft";
import type { PromptsStateDTO } from "@/store";
import { kindIcon, type EditorViewMode, type PromptBlock } from "./promptBlocks";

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
  trimmedSuffix,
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
  onRestoreBuiltin,
  onDiscardEdits,
  onDeleteConfirm,
  onConfirmDeleteChange,
  onPreviewExpandedChange,
  onFocusSuffixInput,
  onOpenNewDialog,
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
  trimmedSuffix: string;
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
  onRestoreBuiltin: () => void;
  onDiscardEdits: () => void;
  onDeleteConfirm: () => void;
  onConfirmDeleteChange: (open: boolean) => void;
  onPreviewExpandedChange: (open: boolean) => void;
  onFocusSuffixInput: () => void;
  onOpenNewDialog: () => void;
}) {
  return (
    <FlushPane data-testid="prompts-editor" className="min-w-0 flex-1">
      {/* 工作室顶部操作栏 */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-divider bg-card-header px-4 py-2.5">
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <Icon
            name={st.selectedId ? kindIcon(draftKind) : "book-open"}
            size={15}
            className={st.selectedId ? "text-accent" : "text-subtle"}
          />
          <span className="truncate text-[13px] font-semibold text-ink">
            {st.selectedId
              ? nameDraft.value.trim() || st.selectedName || "未命名模板"
              : "选择或新建模板"}
          </span>
          {st.selectedId && st.selectedIsBln ? (
            <Badge text="内置模板" variant="neutral" />
          ) : null}
          {isDirty ? (
            <Badge data-testid="prompts-dirty-badge" dot text="未保存" variant="warn" />
          ) : st.note ? (
            <Badge text={st.note} variant={noteIsError ? "danger" : "success"} />
          ) : null}
        </div>

        {st.selectedId ? (
          <div className="flex shrink-0 items-center gap-1.5">
            {/* 目标感知的拆分填入按钮 */}
            <div className="inline-flex items-center">
              <Button
                data-testid="prompts-apply-btn"
                text={targetButtonText}
                size="small"
                icon={kindIcon(draftKind)}
                variant="outline"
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
                    variant="outline"
                    icon="chevron-down"
                    iconSize={12}
                    aria-label="选择填入目标工作台"
                    className="-ml-px rounded-l-none px-1.5"
                  />
                }
              />
            </div>

            <Tooltip
              content={
                st.selectedIsBln
                  ? "内置模板受保护，保存将自动另存为自定义副本"
                  : `保存修改 (${modKeyLabel()}S)`
              }
              side="bottom"
            >
              <Button
                data-testid="prompts-save-btn"
                text={st.selectedIsBln ? "另存副本" : "保存"}
                size="small"
                icon="save"
                variant="primary"
                disabled={!isDirty || !textDraft.value.trim()}
                onClick={onSaveEdits}
              />
            </Tooltip>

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
        ) : null}
      </div>

      {st.selectedId ? (
        <div className="flex min-h-0 flex-1 flex-col">
          {/* 元数据与视图模式条 */}
          <div className="flex shrink-0 flex-wrap items-center gap-2 border-b border-divider/70 bg-card px-4 py-2.5">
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
              className="min-w-[140px] flex-1"
            />

            <div className="w-[96px] shrink-0">
              <Select
                data-testid="prompts-edit-kind"
                size="small"
                aria-label="模板分类"
                options={editorKindOptions}
                value={draftKind}
                onValueChange={onDraftKindChange}
              />
            </div>

            <div
              role="tablist"
              aria-label="正文视图模式"
              className="inline-flex shrink-0 items-center gap-0.5 rounded-[9px] border border-hairline/70 bg-sunken p-0.5"
            >
              <button
                type="button"
                role="tab"
                aria-selected={viewMode === "edit"}
                data-testid="prompts-view-edit"
                onClick={() => onViewModeChange("edit")}
                className={cn(
                  "cursor-pointer rounded-[7px] px-2 py-0.5 text-[11px] transition-colors select-none",
                  viewMode === "edit"
                    ? "bg-card font-semibold text-ink shadow-[0_1px_2px_rgba(15,23,42,0.06)] dark:shadow-none"
                    : "font-medium text-muted hover:text-ink",
                )}
              >
                编辑
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={viewMode === "reader"}
                data-testid="prompts-view-reader"
                onClick={() => onViewModeChange("reader")}
                className={cn(
                  "cursor-pointer rounded-[7px] px-2 py-0.5 text-[11px] transition-colors select-none",
                  viewMode === "reader"
                    ? "bg-card font-semibold text-ink shadow-[0_1px_2px_rgba(15,23,42,0.06)] dark:shadow-none"
                    : "font-medium text-muted hover:text-ink",
                )}
              >
                分段阅读
              </button>
            </div>

            <TooltipGroup className="flex shrink-0 items-center gap-1">
              <Tooltip content="复制正文到剪贴板" side="bottom">
                <Button
                  data-testid="prompts-copy-btn"
                  text="复制"
                  size="xs"
                  icon="copy"
                  variant="ghost"
                  disabled={!textDraft.value.trim()}
                  onClick={() => onCopyText(textDraft.value, "已复制提示词正文")}
                />
              </Tooltip>

              {st.selectedIsBln ? (
                <Button
                  data-testid="prompts-restore-btn"
                  text="恢复默认"
                  size="xs"
                  icon="rotate-ccw"
                  variant="ghost"
                  disabled={!isDirty}
                  onClick={onRestoreBuiltin}
                />
              ) : confirmDelete ? (
                <div className="animate-tulai-banner-in flex items-center gap-1 rounded-[8px] border border-[var(--status-danger-border)] bg-[var(--status-danger-bg)] px-1.5 py-0.5">
                  <Button
                    data-testid="prompts-delete-confirm-btn"
                    text="确认删除"
                    size="xs"
                    variant="danger"
                    onClick={onDeleteConfirm}
                  />
                  <Button
                    text="取消"
                    size="xs"
                    variant="ghost"
                    onClick={() => onConfirmDeleteChange(false)}
                  />
                </div>
              ) : (
                <>
                  {isDirty ? (
                    <Button
                      data-testid="prompts-discard-btn"
                      text="撤销修改"
                      size="xs"
                      icon="undo-2"
                      variant="ghost"
                      onClick={onDiscardEdits}
                    />
                  ) : null}
                  <Button
                    data-testid="prompts-delete-btn"
                    text="删除"
                    size="xs"
                    icon="trash-2"
                    variant="ghost"
                    className="hover:text-status-danger"
                    onClick={() => onConfirmDeleteChange(true)}
                  />
                </>
              )}
            </TooltipGroup>
          </div>

          {/* 内置模板编辑提示条（仅在编辑内置模板有改动时出现） */}
          {st.selectedIsBln && isDirty ? (
            <div className="animate-tulai-banner-in flex shrink-0 items-center justify-between gap-2 border-b border-accent-border/70 bg-accent-soft px-4 py-1.5 text-[11px] text-accent">
              <span>
                正在编辑内置模板：点击「另存副本」会新建自定义模板，内置原版保持不变。
              </span>
              <button
                type="button"
                onClick={onRestoreBuiltin}
                className="shrink-0 cursor-pointer font-semibold underline underline-offset-2 hover:opacity-80"
              >
                恢复默认
              </button>
            </div>
          ) : null}

          {/* 正文主工作区：文本编辑 / 分段阅读 */}
          <div className="flex min-h-0 flex-1 flex-col p-3">
            {viewMode === "edit" ? (
              <Textarea
                key="edit"
                ref={editorBodyRef}
                data-testid="prompts-edit-body"
                value={textDraft.value}
                placeholder="填写提示词正文内容，支持空行分段或每行一条描述..."
                aria-label="提示词正文"
                onChange={(e) => textDraft.onChange(e.target.value)}
                onCompositionStart={textDraft.onCompositionStart}
                onCompositionEnd={(e) => textDraft.onCompositionEnd(e.currentTarget.value)}
                onBlur={textDraft.onBlur}
                className="animate-tulai-panel-in scroll-gutter min-h-0 flex-1 rounded-[12px] border-hairline bg-sunken/70 px-4 py-3 text-[13px] leading-[1.7] text-ink focus:bg-field"
              />
            ) : (
              <div
                key="reader"
                data-testid="prompts-reader-view"
                className="animate-tulai-panel-in scroll-gutter min-h-0 flex-1 overflow-y-auto rounded-[12px] border border-hairline bg-sunken/50 p-4"
              >
                {blocks.length === 0 ? (
                  <div className="flex h-full items-center justify-center text-xs text-muted">
                    暂无正文内容，切回「编辑」即可编写提示词
                  </div>
                ) : (
                  <div className="mx-auto flex max-w-[74ch] flex-col gap-3">
                    {blocks.map((blk, blkIdx) => (
                      <div
                        key={blk.id}
                        style={{ animationDelay: `${Math.min(blkIdx * 25, 150)}ms` }}
                        onDoubleClick={() => {
                          onViewModeChange("edit");
                          queueMicrotask(() => editorBodyRef.current?.focus());
                        }}
                        className="animate-tulai-stagger-item group rounded-[12px] border border-hairline bg-card px-4 py-3 transition-colors duration-150 hover:border-strong"
                      >
                        <div className="flex items-start justify-between gap-3">
                          <div className="min-w-0 flex-1">
                            {blk.heading ? (
                              <div className="mb-1.5 flex items-center gap-2">
                                <span className="inline-flex items-center rounded-[6px] border border-accent-border bg-accent-soft px-2 py-0.5 text-[11px] font-semibold text-accent">
                                  {blk.heading}
                                </span>
                              </div>
                            ) : null}
                            <p className="select-text whitespace-pre-wrap text-[13px] leading-[1.75] text-ink">
                              {blk.body}
                            </p>
                          </div>
                          <Tooltip content="复制此段" side="left">
                            <IconButton
                              icon="copy"
                              size="xs"
                              variant="ghost"
                              aria-label="复制此段"
                              onClick={() =>
                                onCopyText(
                                  blk.heading ? `${blk.heading}：${blk.body}` : blk.body,
                                  "已复制该段内容",
                                )
                              }
                              className="touch-visible opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100"
                            />
                          </Tooltip>
                        </div>
                      </div>
                    ))}
                    <div className="pt-1 text-center text-[11px] text-subtle">
                      双击任意段落或切换回「编辑」即可修改内容
                    </div>
                  </div>
                )}
              </div>
            )}
          </div>

          {/* 底部紧凑状态与生图后缀联调条（替代旧版占地方的独立预览大卡片） */}
          <div
            className={cn(
              "flex shrink-0 flex-col border-t border-divider bg-card-header px-4 py-2",
              import.meta.env.DEV && "pr-[104px]",
            )}
          >
            {previewExpanded && supportsGlobalSuffix && suffixActive && combinedPreview ? (
              <div className="animate-tulai-banner-in mb-2 rounded-[10px] border border-accent-border/80 bg-accent-soft/60 px-3 py-2">
                <div className="mb-1 flex items-center justify-between gap-2">
                  <span className="text-[11px] font-semibold text-accent">
                    自由生图实际发送内容（正文换行附加全局后缀）
                  </span>
                  <div className="flex items-center gap-1">
                    <Button
                      text="复制完整"
                      size="xs"
                      icon="copy"
                      variant="ghost"
                      onClick={() => onCopyText(combinedPreview, "已复制含后缀完整提示词")}
                    />
                    <Button
                      text="收起"
                      size="xs"
                      variant="ghost"
                      onClick={() => onPreviewExpandedChange(false)}
                    />
                  </div>
                </div>
                <pre className="max-h-[120px] overflow-y-auto whitespace-pre-wrap font-sans text-xs leading-relaxed text-ink select-text">
                  {combinedPreview}
                </pre>
              </div>
            ) : null}

            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2.5 text-[11px] text-muted">
                <span data-testid="prompts-preview-stats" className="tnum">
                  {charCount} 字符 · {lineCount} 行 · {blocks.length} 段
                </span>
                {isDirty ? (
                  <span className="text-subtle">· {modKeyLabel()}S 保存</span>
                ) : null}
              </div>

              <div className="flex min-w-0 max-w-full items-center gap-2">
                {!supportsGlobalSuffix ? (
                  <span
                    data-testid="prompts-combined-preview"
                    className="truncate text-[11px] text-muted"
                  >
                    「{draftKind}」模式发送时不附加全局后缀
                  </span>
                ) : suffixActive ? (
                  <div className="flex min-w-0 items-center gap-1.5">
                    <span className="shrink-0 text-[11px] font-medium text-accent">发送预览</span>
                    <Tooltip content={combinedPreview} side="top">
                      <span
                        tabIndex={0}
                        data-testid="prompts-combined-preview"
                        className="max-w-[320px] truncate rounded text-[11px] text-ink/85 select-text focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--focus-ring)]"
                      >
                        {combinedPreview}
                      </span>
                    </Tooltip>
                    <Button
                      text={previewExpanded ? "收起" : "展开"}
                      size="xs"
                      variant="ghost"
                      onClick={() => onPreviewExpandedChange(!previewExpanded)}
                    />
                  </div>
                ) : (
                  <button
                    type="button"
                    data-testid="prompts-combined-preview"
                    onClick={onFocusSuffixInput}
                    className="cursor-pointer truncate text-[11px] text-muted transition-colors hover:text-ink"
                  >
                    {trimmedSuffix
                      ? `全局后缀未启用（已填：${trimmedSuffix}）`
                      : "未设置全局后缀（仅自由生图生效）"}
                  </button>
                )}
              </div>
            </div>
          </div>
        </div>
      ) : (
        <div className="flex flex-1 items-center justify-center p-6">
          <EmptyNotice
            icon="book-open"
            title="请从左侧选择一个模板"
            subtitle="选择后可编辑内容、分段阅读，或按分类一键填入工作台"
            action={
              <Button
                text="新建模板"
                size="small"
                icon="plus"
                variant="primary"
                onClick={onOpenNewDialog}
              />
            }
          />
        </div>
      )}
    </FlushPane>
  );
}
