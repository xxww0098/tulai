import {
  Badge,
  Button,
  Dialog,
  DropdownMenu,
  Icon,
  Textarea,
  Tooltip,
  TooltipGroup,
  type MenuActionItem,
} from "@/components/ui";
import { LinePromptEditor } from "@/components/workbench/LinePromptEditor";
import { cn } from "@/lib/cn";
import { Core, Workbench, fireIpc } from "@/lib/ipc";
import { useEscapeHandler } from "@/lib/shortcuts";
import type { UseSyncedDraftResult } from "@/lib/useSyncedDraft";
import { TAB_PROMPTS, goTab, showToast, type WorkbenchStateDTO } from "@/store";

export interface WorkbenchPromptDialogProps {
  open: boolean;
  onClose: () => void;
  wb: WorkbenchStateDTO;
  promptDraft: UseSyncedDraftResult;
  suffixText: string;
  useSuffix: boolean;
  templateMenuItems: MenuActionItem[];
  hasActiveTemplate: boolean;
  effectivePromptIsDefault: boolean;
  effectiveTemplateLocked: boolean;
  livePromptUnits: number;
  livePlannedTasks: number;
  hasDuplicateDraftLines: boolean;
  draftLines: string[];
  fissionCount: number;
  promptPlaceholder: string;
  onCommitPrompt: (next: string) => void;
  onResetDefault: () => void;
}

export function WorkbenchPromptDialog({
  open,
  onClose,
  wb,
  promptDraft,
  suffixText,
  useSuffix,
  templateMenuItems,
  hasActiveTemplate,
  effectivePromptIsDefault,
  effectiveTemplateLocked,
  livePromptUnits,
  livePlannedTasks,
  hasDuplicateDraftLines,
  draftLines,
  fissionCount,
  promptPlaceholder,
  onCommitPrompt,
  onResetDefault,
}: WorkbenchPromptDialogProps) {
  useEscapeHandler("wb-prompt-dialog", open, onClose, 40);

  const mode = wb.mode || "wash";
  const isWash = mode === "wash";
  const isFission = mode === "fission";
  const isFree = mode === "free";
  const isFreeText = isFree && wb.batchMode === 0;
  const isFreeImage = isFree && wb.batchMode === 1;
  const imagePromptMode = wb.imagePromptMode === "per_line" ? "per_line" : "unified";
  const trimmedPrompt = promptDraft.value.trim();
  const charCount = promptDraft.value.length;
  const lineCount = trimmedPrompt ? promptDraft.value.split(/\r?\n/).length : 0;
  const hasDefaultReset = isWash || (isFission && !wb.skipImages);
  const useLineEditor =
    (isFreeText && !effectiveTemplateLocked) ||
    (isFreeImage && imagePromptMode === "per_line" && !hasActiveTemplate);
  const editorTestId = isFreeText ? "wb-prompt-dialog-editor" : "wb-prompt-editor";

  const title = isWash
    ? "洗图提示词"
    : isFission
      ? "裂变提示词"
      : isFreeImage
        ? "图生图提示词"
        : "文生图提示词";

  const description = isWash
    ? "修改当前洗图指令；留空或恢复默认将使用当前平台的默认洗图词"
    : isFission
      ? wb.skipImages
        ? `输入裂变主题（自动展开为 ${fissionCount} 个方向），或每行 1 个方向共 ${fissionCount} 行`
        : "修改母图裂变共用指令；留空或恢复默认将按默认方向重构母图"
      : isFreeImage
        ? imagePromptMode === "per_line"
          ? "逐行配对：每行一条指令，按顺序循环搭配各张参考图"
          : "统一描述：整段内容将搭配每张参考图批量生成"
        : effectiveTemplateLocked
          ? "当前已套用模板（整段作为 1 条发送），可直接编辑解锁或转为逐行"
          : "每行输入一条提示词，回车换行即可批量文生图";

  const sourceBadgeText = hasActiveTemplate
    ? `当前模板：${wb.promptChoice}`
    : effectivePromptIsDefault
      ? isWash
        ? "默认洗图词"
        : "默认裂变词"
      : trimmedPrompt
        ? "自定义提示词"
        : "未填写提示词";

  const hasActiveSuffix = Boolean(isFree && useSuffix && suffixText.trim());
  const hasStructured = Boolean(isFree && wb.structuredCount > 0);

  return (
    <Dialog
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) onClose();
      }}
      title={title}
      description={description}
      width={640}
      className="h-[min(560px,calc(100vh-32px))]"
      bodyClassName="flex min-h-0 flex-1 flex-col gap-2.5 overflow-hidden p-4"
      data-testid="wb-prompt-dialog"
      closeOnBackdrop
      closeOnEscape
      headerRight={
        <div className="flex items-center gap-1.5">
          {wb.running ? <Badge text="运行中只读" variant="accent" /> : null}
          <DropdownMenu
            align="end"
            side="bottom"
            contentClassName="max-h-[300px] min-w-[200px] max-w-[280px] overflow-y-auto"
            items={templateMenuItems}
            trigger={
              <Button
                data-testid="wb-prompt-dialog-template-btn"
                text={hasActiveTemplate ? wb.promptChoice : "切换模板"}
                size="xs"
                icon="book-open"
                variant={hasActiveTemplate ? "secondary" : "outline"}
                disabled={Boolean(wb.running)}
                className="max-w-[160px]"
              />
            }
          />
          <Button
            data-testid="wb-prompt-dialog-copy-btn"
            text="复制"
            size="xs"
            icon="copy"
            variant="ghost"
            disabled={!trimmedPrompt}
            onClick={() => {
              fireIpc(() => Core.copyText(promptDraft.value));
              showToast("已复制提示词", "success");
            }}
          />
        </div>
      }
      footer={
        <div className="flex w-full items-center justify-between gap-2">
          <div
            data-testid="wb-prompt-dialog-stats"
            className="tnum flex flex-wrap gap-x-3 text-xs text-muted"
          >
            <span>{charCount} 字</span>
            <span>{lineCount} 行</span>
            {isFree && livePlannedTasks > 0 && <span>{livePlannedTasks} 个任务</span>}
          </div>
          <div className="flex items-center gap-1.5">
            <Button
              text="提示词库"
              size="small"
              icon="book-open"
              variant="ghost"
              onClick={() => {
                onClose();
                void goTab(TAB_PROMPTS);
              }}
            />
            <Button
              data-testid="wb-prompt-dialog-done-btn"
              text={wb.running ? "关闭" : "完成"}
              size="small"
              variant="primary"
              onClick={onClose}
            />
          </div>
        </div>
      }
    >
      {wb.running ? (
        <div
          data-testid="wb-prompt-dialog-readonly-banner"
          className="flex shrink-0 items-center gap-2 rounded-[10px] border border-hairline bg-sunken px-3 py-1.5 text-[11px] text-muted"
        >
          <Icon name="info" size={12} className="text-accent" />
          <span>任务运行中，当前提示词仅供查看与复制；停止任务后可编辑。</span>
        </div>
      ) : null}

      <div className="flex shrink-0 items-center justify-between gap-2 text-[11px] text-muted">
        <div className="flex min-w-0 items-center gap-1.5">
          {isFreeText ? (
            effectiveTemplateLocked ? (
              <>
                <span className="tnum truncate font-medium text-accent">
                  整段发送 1 条
                </span>
                <button
                  type="button"
                  data-testid="wb-prompt-dialog-detach-btn"
                  disabled={Boolean(wb.running)}
                  onClick={() => {
                    promptDraft.flush();
                    fireIpc(() => Workbench.setWorkbenchField("detachTemplate", ""));
                  }}
                  className="shrink-0 cursor-pointer rounded px-1.5 py-0.5 text-[11px] font-medium text-muted transition-colors hover:bg-sunken-hover hover:text-ink disabled:cursor-not-allowed disabled:opacity-45"
                >
                  转为逐行
                </button>
              </>
            ) : (
              <span className="tnum truncate">
                {livePromptUnits > 0
                  ? `${livePromptUnits} 条提示词`
                  : wb.structuredCount > 0
                    ? "已启用结构化参数"
                    : "每行 1 条"}
              </span>
            )
          ) : isFreeImage ? (
            <>
              <Tooltip
                content={
                  imagePromptMode === "per_line"
                    ? "逐行配对：每行一条指令，按顺序循环匹配各张参考图（点击切换为统一描述）"
                    : "统一描述：整段多行描述同时应用到每张参考图（点击切换为逐行配对）"
                }
                side="bottom"
              >
                <button
                  type="button"
                  data-testid="wb-prompt-dialog-img-mode-btn"
                  disabled={Boolean(wb.running)}
                  onClick={() =>
                    fireIpc(() =>
                      Workbench.setWorkbenchField(
                        "imagePromptMode",
                        imagePromptMode === "per_line" ? "unified" : "per_line",
                      ),
                    )
                  }
                  className={cn(
                    "inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-md border px-1.5 py-0.5 text-[11px] font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-45",
                    imagePromptMode === "per_line"
                      ? "border-accent-border bg-accent-soft text-accent"
                      : "border-hairline bg-sunken text-muted hover:text-ink",
                  )}
                >
                  <Icon
                    name={imagePromptMode === "per_line" ? "list-ordered" : "layers"}
                    size={11}
                  />
                  <span>{imagePromptMode === "per_line" ? "逐行配对" : "统一描述"}</span>
                </button>
              </Tooltip>
              {imagePromptMode === "per_line" && livePromptUnits > 0 ? (
                <span className="tnum truncate">{`${livePromptUnits} 条循环`}</span>
              ) : null}
            </>
          ) : (
            <Badge
              variant={
                hasActiveTemplate || effectivePromptIsDefault
                  ? "accent"
                  : trimmedPrompt
                    ? "neutral"
                    : "warn"
              }
              text={sourceBadgeText}
            />
          )}
        </div>

        <TooltipGroup className="flex shrink-0 items-center gap-1">
          {hasDefaultReset && !effectivePromptIsDefault ? (
            <button
              type="button"
              data-testid="wb-prompt-dialog-reset-btn"
              disabled={Boolean(wb.running)}
              onClick={onResetDefault}
              className="inline-flex cursor-pointer items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-medium text-muted transition-colors hover:bg-sunken-hover hover:text-ink disabled:cursor-not-allowed disabled:opacity-45"
            >
              <Icon name="rotate-ccw" size={11} />
              <span>恢复默认词</span>
            </button>
          ) : null}
          {isFreeText && !effectiveTemplateLocked && hasDuplicateDraftLines ? (
            <button
              type="button"
              data-testid="wb-prompt-dialog-dedup-btn"
              disabled={Boolean(wb.running)}
              onClick={() => {
                const unique = Array.from(new Set(draftLines)).join("\n");
                promptDraft.setValue(unique, true);
                onCommitPrompt(unique);
              }}
              className="cursor-pointer rounded px-1.5 py-0.5 text-[11px] font-medium text-muted transition-colors hover:bg-sunken-hover hover:text-ink disabled:cursor-not-allowed disabled:opacity-45"
            >
              去重
            </button>
          ) : null}
          {isFreeText ? (
            <Tooltip
              content="从 .txt / .md 文本文件批量导入提示词（每行一条），也支持直接拖入"
              side="bottom"
            >
              <button
                type="button"
                data-testid="wb-prompt-dialog-import-txt-btn"
                disabled={Boolean(wb.running)}
                onClick={() => {
                  promptDraft.flush();
                  fireIpc(() => Workbench.pickPromptTextFile());
                }}
                className="inline-flex cursor-pointer items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-medium text-muted transition-colors hover:bg-sunken-hover hover:text-ink disabled:cursor-not-allowed disabled:opacity-45"
              >
                <Icon name="upload" size={11} />
                <span>导入TXT</span>
              </button>
            </Tooltip>
          ) : null}
          {trimmedPrompt ? (
            <button
              type="button"
              data-testid="wb-prompt-dialog-clear-btn"
              disabled={Boolean(wb.running)}
              onClick={() => {
                promptDraft.setValue("", true);
                onCommitPrompt("");
              }}
              className="cursor-pointer rounded px-1.5 py-0.5 text-[11px] font-medium text-muted transition-colors hover:bg-sunken-hover hover:text-ink disabled:cursor-not-allowed disabled:opacity-45"
            >
              清空
            </button>
          ) : null}
        </TooltipGroup>
      </div>

      <div className="flex min-h-0 flex-1 flex-col">
        {useLineEditor ? (
          <LinePromptEditor
            testId={editorTestId}
            aria-label={title}
            disabled={Boolean(wb.running)}
            value={promptDraft.value}
            placeholder={promptPlaceholder}
            onChange={(next) => promptDraft.onChange(next)}
            onCompositionStart={promptDraft.onCompositionStart}
            onCompositionEnd={promptDraft.onCompositionEnd}
            onBlur={promptDraft.onBlur}
            className="min-h-[240px] flex-1"
          />
        ) : (
          <Textarea
            data-testid={editorTestId}
            aria-label={title}
            disabled={Boolean(wb.running)}
            value={promptDraft.value}
            placeholder={promptPlaceholder}
            onChange={(e) => promptDraft.onChange(e.target.value)}
            onCompositionStart={promptDraft.onCompositionStart}
            onCompositionEnd={(e) => promptDraft.onCompositionEnd(e.currentTarget.value)}
            onBlur={promptDraft.onBlur}
            className="min-h-[240px] flex-1 rounded-[10px] border-hairline bg-sunken/80 px-3 py-2.5 text-[13px] leading-relaxed text-ink focus:bg-field dark:bg-editor"
          />
        )}
      </div>

      {hasActiveSuffix || hasStructured ? (
        <div
          data-testid="wb-prompt-dialog-extras"
          className="flex shrink-0 items-center justify-between gap-2 rounded-[10px] border border-hairline bg-sunken/70 px-3 py-1.5 text-[11px] text-muted"
        >
          <div className="flex min-w-0 flex-1 items-center gap-2">
            {hasActiveSuffix ? (
              <span className="truncate">
                <span className="font-medium text-ink">全局后缀：</span>
                {suffixText.trim()}
              </span>
            ) : null}
            {hasStructured ? (
              <span className="tnum shrink-0 font-medium text-accent">
                {`结构化参数 ${wb.structuredCount} 项`}
              </span>
            ) : null}
          </div>
          {hasStructured ? (
            <button
              type="button"
              disabled={Boolean(wb.running)}
              onClick={() => {
                onClose();
                fireIpc(() => Workbench.setWorkbenchField("structuredOpen", "true"));
              }}
              className="shrink-0 cursor-pointer rounded px-1.5 py-0.5 text-[11px] font-medium text-accent transition-colors hover:bg-accent-soft disabled:cursor-not-allowed disabled:opacity-45"
            >
              编辑结构化
            </button>
          ) : null}
        </div>
      ) : null}
    </Dialog>
  );
}
