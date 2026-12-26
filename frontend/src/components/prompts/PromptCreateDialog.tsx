import type { RefObject } from "react";
import { PageToolbar } from "@/components/primitives";
import {
  getTargetWorkbench,
  KIND_OPTIONS,
  kindIcon,
  normalizeKindLabel,
} from "@/components/prompts/promptBlocks";
import { Button, Dialog, Icon, Input, Select, Switch, Textarea, type MenuActionItem } from "@/components/ui";
import { Prompts, invokeIpc } from "@/lib/ipc";
import type { UseSyncedDraftResult } from "@/lib/useSyncedDraft";
import { TAB_FISSION, TAB_GEN, TAB_WASH, refreshPrompts, showToast, type PromptTemplateDTO } from "@/store";

export type WorkbenchApplyTarget = {
  tab: number;
  label: string;
  batchMode?: "0" | "1";
};

export function buildApplyMenuItems(onApply: (target: WorkbenchApplyTarget) => void): MenuActionItem[] {
  return [
    {
      id: "apply-gen-text",
      label: "填入文生图",
      icon: "file-text",
      onSelect: () => onApply({ tab: TAB_GEN, label: "文生图", batchMode: "0" }),
    },
    {
      id: "apply-gen-image",
      label: "填入图生图",
      icon: "images",
      onSelect: () => onApply({ tab: TAB_GEN, label: "图生图", batchMode: "1" }),
    },
    {
      id: "apply-wash",
      label: "填入批量洗图",
      icon: "file-image",
      onSelect: () => onApply({ tab: TAB_WASH, label: "批量洗图" }),
    },
    {
      id: "apply-fission",
      label: "填入裂变图片",
      icon: "layers",
      onSelect: () => onApply({ tab: TAB_FISSION, label: "裂变图片" }),
    },
  ];
}

export function buildOverflowMenuItems({
  text,
  selectedIsBln,
  onDuplicate,
  onRestoreBuiltin,
  onRequestDelete,
}: {
  text: string;
  selectedIsBln: boolean;
  onDuplicate: () => void;
  onRestoreBuiltin: () => void;
  onRequestDelete: () => void;
}): MenuActionItem[] {
  const items: MenuActionItem[] = [
    {
      id: "menu-duplicate",
      label: "另存为副本",
      icon: "plus",
      disabled: !text.trim(),
      onSelect: onDuplicate,
    },
    { type: "separator" },
  ];
  if (selectedIsBln) {
    items.push({
      id: "menu-restore",
      "data-testid": "prompts-restore-btn",
      label: "恢复默认",
      icon: "rotate-ccw",
      onSelect: onRestoreBuiltin,
    });
  } else {
    items.push({
      id: "menu-delete",
      "data-testid": "prompts-delete-btn",
      label: "删除模板",
      icon: "trash-2",
      danger: true,
      onSelect: onRequestDelete,
    });
  }
  return items;
}

export function buildRowContextMenuItems(
  item: PromptTemplateDTO,
  onApplyText: (body: string, target: WorkbenchApplyTarget) => void,
  onCopyBody: (body: string) => void,
): MenuActionItem[] {
  const kLbl = normalizeKindLabel(item.kindLbl, item.kind);
  const target = getTargetWorkbench(kLbl);
  const body = item.text || "";
  return [
    {
      id: `ctx-apply-${item.id}`,
      label: target.buttonText,
      icon: kindIcon(kLbl),
      onSelect: () => onApplyText(body, target),
    },
    {
      id: `ctx-copy-${item.id}`,
      label: "复制正文",
      icon: "copy",
      disabled: !body.trim(),
      onSelect: () => onCopyBody(body),
    },
    {
      id: `ctx-dup-${item.id}`,
      label: "另存为副本",
      icon: "plus",
      disabled: !body.trim(),
      onSelect: () => {
        const copyName = `${item.name || item.label || "模板"} 副本`;
        void invokeIpc(() => Prompts.createNewPrompt(copyName, kLbl, body), {
          after: refreshPrompts,
        });
        showToast(`已新建副本「${copyName}」`, "success");
      },
    },
  ];
}

export function PromptsToolbar({
  useSuffix,
  suffixDraft,
  suffixInputRef,
  onToggleSuffix,
  onOpenNewDialog,
}: {
  useSuffix: boolean;
  suffixDraft: UseSyncedDraftResult;
  suffixInputRef: RefObject<HTMLInputElement | null>;
  onToggleSuffix: (checked: boolean) => void;
  onOpenNewDialog: () => void;
}) {
  return (
    <PageToolbar
      left={
        <div className="flex flex-wrap items-center gap-2">
          <Switch
            data-testid="prompts-suffix-checkbox"
            size="small"
            checked={useSuffix}
            label="自由生图后缀"
            aria-label="启用生图全局后缀"
            onCheckedChange={onToggleSuffix}
          />
          <Input
            ref={suffixInputRef}
            data-testid="prompts-suffix-input"
            size="small"
            value={suffixDraft.value}
            placeholder="在每条提示词末尾追加"
            aria-label="全局提示词后缀"
            onChange={(e) => suffixDraft.onChange(e.target.value)}
            onCompositionStart={suffixDraft.onCompositionStart}
            onCompositionEnd={(e) => suffixDraft.onCompositionEnd(e.currentTarget.value)}
            onBlur={suffixDraft.onBlur}
            rightSlot={
              suffixDraft.value ? (
                <button
                  type="button"
                  aria-label="清空全局后缀"
                  onClick={() => {
                    suffixDraft.setValue("", true);
                    void invokeIpc(() => Prompts.setPromptSuffix("", useSuffix), {
                      after: refreshPrompts,
                    });
                  }}
                  className="flex size-5 cursor-pointer items-center justify-center rounded-[6px] text-subtle transition-colors hover:bg-sunken hover:text-ink"
                >
                  <Icon name="x" size={11} />
                </button>
              ) : null
            }
            wrapperClassName="w-[230px] lg:w-[300px]"
          />
        </div>
      }
      right={
        <Button
          data-testid="prompts-new-btn"
          text="新建模板"
          size="small"
          icon="plus"
          variant="outline"
          onClick={onOpenNewDialog}
        />
      }
    />
  );
}

export function PromptCreateDialog({
  open,
  newName,
  newKind,
  newText,
  newNameInputRef,
  onOpenChange,
  onNewNameChange,
  onNewKindChange,
  onNewTextChange,
  onClose,
  onCreate,
}: {
  open: boolean;
  newName: string;
  newKind: string;
  newText: string;
  newNameInputRef: RefObject<HTMLInputElement | null>;
  onOpenChange: (open: boolean) => void;
  onNewNameChange: (val: string) => void;
  onNewKindChange: (val: string) => void;
  onNewTextChange: (val: string) => void;
  onClose: () => void;
  onCreate: () => void;
}) {
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title="新建提示词模板"
      width={520}
      closeOnBackdrop
      closeOnEscape
      data-testid="prompts-new-dialog"
      footer={
        <>
          <Button text="取消" size="small" variant="ghost" onClick={onClose} />
          <Button
            data-testid="prompts-create-confirm"
            text="创建模板"
            size="small"
            variant="primary"
            disabled={newName.trim() === "" || newText.trim() === ""}
            onClick={onCreate}
          />
        </>
      }
    >
      <div
        className="flex w-full min-w-0 flex-col gap-3"
        onKeyDown={(e) => {
          if (!e.nativeEvent.isComposing && (e.metaKey || e.ctrlKey) && e.key === "Enter") {
            e.preventDefault();
            onCreate();
          }
        }}
      >
        <div className="flex items-center gap-2">
          <Input
            ref={newNameInputRef}
            data-testid="prompts-new-name"
            value={newName}
            placeholder="模板名称"
            aria-label="新建模板名称"
            onChange={(e) => onNewNameChange(e.target.value)}
            className="flex-1"
          />
          <div className="w-[110px] shrink-0">
            <Select
              data-testid="prompts-new-kind"
              aria-label="新建模板分类"
              options={KIND_OPTIONS}
              value={newKind}
              onValueChange={onNewKindChange}
            />
          </div>
        </div>
        <Textarea
          data-testid="prompts-new-body"
          value={newText}
          placeholder="提示词正文"
          aria-label="新建模板内容"
          onChange={(e) => onNewTextChange(e.target.value)}
          className="h-[180px] rounded-[12px] border-hairline bg-sunken/70 p-3 text-[13px] leading-[1.65] focus:bg-field"
        />
      </div>
    </Dialog>
  );
}
