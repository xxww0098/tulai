import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  PromptCreateDialog,
  PromptsToolbar,
  buildApplyMenuItems,
  buildOverflowMenuItems,
  buildRowContextMenuItems,
  type WorkbenchApplyTarget,
} from "@/components/prompts/PromptCreateDialog";
import {
  PromptDirectoryPane,
  PromptDirectorySkeleton,
} from "@/components/prompts/PromptDirectoryPane";
import { PromptEditorPane } from "@/components/prompts/PromptEditorPane";
import {
  DEFAULT_PROMPTS_STATE,
  KIND_OPTIONS,
  copyToClipboard,
  getTargetWorkbench,
  normalizeKindLabel,
  parsePromptBlocks,
  type EditorViewMode,
} from "@/components/prompts/promptBlocks";
import { Prompts, invokeIpc } from "@/lib/ipc";
import { useEscapeHandler } from "@/lib/shortcuts";
import { useSyncedDraft } from "@/lib/useSyncedDraft";
import {
  goTab,
  refreshPrompts,
  showToast,
  updateWorkbenchField,
  useAppStore,
  usePageLoading,
  usePrompts,
  type PromptTemplateDTO,
} from "@/store";

export function PromptsPage() {
  const promptsSlice = usePrompts();
  const loading = usePageLoading("prompts");
  const st = promptsSlice ?? DEFAULT_PROMPTS_STATE;

  const [filterKind, setFilterKind] = useState<string>("全部");
  const [draftKind, setDraftKind] = useState<string>(
    normalizeKindLabel(st.selectedKind || "生图"),
  );
  const [resetNonce, setResetNonce] = useState(0);
  const [viewMode, setViewMode] = useState<EditorViewMode>("edit");
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [previewExpanded, setPreviewExpanded] = useState(false);

  const [newOpen, setNewOpen] = useState(false);
  const [newName, setNewName] = useState("");
  const [newKind, setNewKind] = useState("生图");
  const [newText, setNewText] = useState("");

  const suffixInputRef = useRef<HTMLInputElement | null>(null);
  const editorBodyRef = useRef<HTMLTextAreaElement | null>(null);
  const newNameInputRef = useRef<HTMLInputElement | null>(null);

  const serverKind = normalizeKindLabel(st.selectedKind || "生图");

  useEffect(() => {
    setDraftKind(serverKind);
    setConfirmDelete(false);
    setPreviewExpanded(false);
  }, [st.selectedId, serverKind, resetNonce]);

  const suffixDraft = useSyncedDraft(
    st.suffix || "",
    "prompts-global-suffix",
    (next) => {
      void invokeIpc(() => Prompts.setPromptSuffix(next, Boolean(st.useSuffix)), {
        after: refreshPrompts,
      });
    },
    { debounceMs: 120 },
  );

  const searchDraft = useSyncedDraft(
    st.filter || "",
    "prompts-search-filter",
    (next) => {
      void invokeIpc(() => Prompts.setPromptFilter(next), { after: refreshPrompts });
    },
    { debounceMs: 90 },
  );

  const editorSyncKey = `${st.selectedId}:${resetNonce}`;
  const nameDraft = useSyncedDraft(st.selectedName || "", editorSyncKey, () => {}, {
    debounceMs: 0,
  });
  const textDraft = useSyncedDraft(st.selectedText || "", editorSyncKey, () => {}, {
    debounceMs: 0,
  });

  const isDirty = Boolean(
    st.selectedId &&
      (nameDraft.value !== (st.selectedName || "") ||
        draftKind !== serverKind ||
        textDraft.value !== (st.selectedText || "")),
  );

  const closeNewDialog = useCallback(() => setNewOpen(false), []);

  useEscapeHandler("prompts-new-dialog", newOpen, closeNewDialog, 40);
  useEscapeHandler(
    "prompts-confirm-delete",
    confirmDelete,
    useCallback(() => setConfirmDelete(false), []),
    10,
  );
  useEscapeHandler(
    "prompts-preview-expanded",
    previewExpanded,
    useCallback(() => setPreviewExpanded(false), []),
    10,
  );

  const openNewDialog = useCallback(
    (presetKind?: string) => {
      const resolvedKind =
        presetKind && presetKind !== "全部"
          ? presetKind
          : filterKind !== "全部"
            ? filterKind
            : "生图";
      setNewName("");
      setNewKind(resolvedKind);
      setNewText("");
      setNewOpen(true);
    },
    [filterKind],
  );

  const allItems = st.items ?? [];
  const filteredItems = useMemo(() => {
    if (filterKind === "全部") return allItems;
    return allItems.filter((it) => normalizeKindLabel(it.kindLbl, it.kind) === filterKind);
  }, [allItems, filterKind]);

  const blocks = useMemo(() => parsePromptBlocks(textDraft.value), [textDraft.value]);
  const charCount = textDraft.value.length;
  const lineCount = textDraft.value.trim() ? textDraft.value.split("\n").length : 0;

  const editorKindOptions = useMemo(() => {
    if (!draftKind || KIND_OPTIONS.some((o) => o.value === draftKind)) {
      return KIND_OPTIONS;
    }
    return [...KIND_OPTIONS, { value: draftKind, label: draftKind }];
  }, [draftKind]);

  const supportsGlobalSuffix = draftKind === "生图" || draftKind === "通用";
  const trimmedSuffix = suffixDraft.value.trim();
  const suffixActive = Boolean(st.useSuffix && trimmedSuffix);

  const combinedPreview = useMemo(() => {
    const body = textDraft.value.trim();
    if (!body) return "";
    if (supportsGlobalSuffix && suffixActive) {
      return `${body}\n${trimmedSuffix}`;
    }
    return body;
  }, [textDraft.value, supportsGlobalSuffix, suffixActive, trimmedSuffix]);

  const targetMeta = useMemo(() => getTargetWorkbench(draftKind), [draftKind]);

  const handleToggleSuffix = useCallback(
    (checked: boolean) => {
      suffixDraft.flush();
      void invokeIpc(() => Prompts.setPromptSuffix(suffixDraft.value, checked), {
        after: refreshPrompts,
      });
    },
    [suffixDraft],
  );

  const handleSelectTemplate = useCallback((id: string) => {
    setConfirmDelete(false);
    void invokeIpc(() => Prompts.selectPrompt(id), { after: refreshPrompts });
  }, []);

  const applyTextToWorkbench = useCallback(
    async (text: string, target: WorkbenchApplyTarget) => {
      try {
        await goTab(target.tab);
        const readError = useAppStore.getState().workbench?.workspaceReadError;
        if (readError) {
          showToast(readError, "error");
          return;
        }
        if (target.batchMode) {
          await updateWorkbenchField("batchMode", target.batchMode);
        }
        await updateWorkbenchField("prompts", text);
        showToast(`已将提示词填入${target.label}`, "success");
      } catch {
        // Ignore runtime-unavailable rejections outside MyGo WebView
      }
    },
    [],
  );

  const handleApplyCurrent = useCallback(
    async (overrideTarget?: WorkbenchApplyTarget) => {
      textDraft.flush();
      await applyTextToWorkbench(textDraft.value, overrideTarget ?? targetMeta);
    },
    [applyTextToWorkbench, targetMeta, textDraft],
  );

  const handleRestoreBuiltin = useCallback(() => {
    setResetNonce((n) => n + 1);
    void invokeIpc(() => Prompts.restoreBuiltinPrompt(), { after: refreshPrompts });
  }, []);

  const handleDiscardEdits = useCallback(() => {
    setResetNonce((n) => n + 1);
    setConfirmDelete(false);
  }, []);

  const handleDeleteUserPrompt = useCallback(() => {
    setConfirmDelete(false);
    void invokeIpc(() => Prompts.deleteUserPrompt(), { after: refreshPrompts });
  }, []);

  const handleSaveEdits = useCallback(() => {
    if (!st.selectedId || !textDraft.value.trim()) return;
    nameDraft.flush();
    textDraft.flush();
    const saveName = nameDraft.value.trim() || st.selectedName || "自定义提示词";
    void invokeIpc(
      () => Prompts.savePromptEdits(saveName, draftKind, textDraft.value),
      { after: refreshPrompts },
    );
  }, [st.selectedId, st.selectedName, nameDraft, draftKind, textDraft]);

  const handleDuplicateCurrent = useCallback(() => {
    textDraft.flush();
    nameDraft.flush();
    const body = textDraft.value.trim();
    if (!body) return;
    const baseName = (nameDraft.value.trim() || st.selectedName || "模板") + " 副本";
    void invokeIpc(() => Prompts.createNewPrompt(baseName, draftKind, body), {
      after: refreshPrompts,
    });
    showToast(`已另存副本「${baseName}」`, "success");
  }, [draftKind, nameDraft, st.selectedName, textDraft]);

  const handleCopyText = useCallback(async (text: string, message: string) => {
    const ok = await copyToClipboard(text);
    if (ok) showToast(message, "success");
  }, []);

  const handleCreateTemplate = useCallback(() => {
    if (!newName.trim() || !newText.trim()) return;
    const name = newName.trim();
    const kind = newKind;
    const body = newText;
    setNewOpen(false);
    void invokeIpc(() => Prompts.createNewPrompt(name, kind, body), { after: refreshPrompts });
  }, [newName, newKind, newText]);

  // Cmd/Ctrl + S saves dirty edits in the prompt studio
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.isComposing || e.altKey || e.shiftKey) return;
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "s") {
        if (!newOpen && st.selectedId && isDirty && textDraft.value.trim()) {
          e.preventDefault();
          handleSaveEdits();
        }
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [newOpen, st.selectedId, isDirty, textDraft.value, handleSaveEdits]);

  const applyMenuItems = useMemo(
    () => buildApplyMenuItems((target) => void handleApplyCurrent(target)),
    [handleApplyCurrent],
  );

  const overflowMenuItems = useMemo(
    () =>
      buildOverflowMenuItems({
        text: textDraft.value,
        selectedIsBln: Boolean(st.selectedIsBln),
        onCopyBody: () => void handleCopyText(textDraft.value, "已复制提示词正文"),
        onDuplicate: handleDuplicateCurrent,
        onRestoreBuiltin: handleRestoreBuiltin,
        onRequestDelete: () => setConfirmDelete(true),
      }),
    [handleCopyText, handleDuplicateCurrent, handleRestoreBuiltin, st.selectedIsBln, textDraft.value],
  );

  const buildRowContextMenu = useCallback(
    (item: PromptTemplateDTO) =>
      buildRowContextMenuItems(
        item,
        (body, target) => void applyTextToWorkbench(body, target),
        (body) => void handleCopyText(body, "已复制提示词正文"),
      ),
    [applyTextToWorkbench, handleCopyText],
  );

  const hasActiveFilter = Boolean(searchDraft.value.trim() || filterKind !== "全部");

  const resetFilters = useCallback(() => {
    setFilterKind("全部");
    if (searchDraft.value) {
      searchDraft.setValue("", true);
      void invokeIpc(() => Prompts.setPromptFilter(""), { after: refreshPrompts });
    }
  }, [searchDraft]);

  const noteIsError = Boolean(
    st.note && (st.note.includes("不能为空") || st.note.includes("请先")),
  );

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-paper">
      <PromptsToolbar
        useSuffix={Boolean(st.useSuffix)}
        suffixDraft={suffixDraft}
        suffixInputRef={suffixInputRef}
        onToggleSuffix={handleToggleSuffix}
        onOpenNewDialog={() => openNewDialog()}
      />

      {/* 双栏 Bento 提示词工作区：左侧统一目录卡 + 右侧全高提示词工作室 */}
      {loading && !promptsSlice ? (
        <PromptDirectorySkeleton />
      ) : (
        <div className="flex min-h-0 flex-1 gap-3 px-3 pb-3">
          <PromptDirectoryPane
            selectedId={st.selectedId || ""}
            isDirty={isDirty}
            filterKind={filterKind}
            hasActiveFilter={hasActiveFilter}
            filteredItems={filteredItems}
            searchDraft={searchDraft}
            onClearSearch={() => {
              searchDraft.setValue("", true);
              void invokeIpc(() => Prompts.setPromptFilter(""), { after: refreshPrompts });
            }}
            onFilterKindChange={setFilterKind}
            onResetFilters={resetFilters}
            onOpenNewDialog={openNewDialog}
            onSelectTemplate={handleSelectTemplate}
            buildRowContextMenu={buildRowContextMenu}
          />
          <PromptEditorPane
            st={st}
            isDirty={isDirty}
            noteIsError={noteIsError}
            draftKind={draftKind}
            editorKindOptions={editorKindOptions}
            viewMode={viewMode}
            blocks={blocks}
            charCount={charCount}
            lineCount={lineCount}
            supportsGlobalSuffix={supportsGlobalSuffix}
            suffixActive={suffixActive}
            trimmedSuffix={trimmedSuffix}
            combinedPreview={combinedPreview}
            previewExpanded={previewExpanded}
            confirmDelete={confirmDelete}
            targetButtonText={targetMeta.buttonText}
            applyMenuItems={applyMenuItems}
            overflowMenuItems={overflowMenuItems}
            nameDraft={nameDraft}
            textDraft={textDraft}
            editorBodyRef={editorBodyRef}
            onDraftKindChange={setDraftKind}
            onViewModeChange={setViewMode}
            onApplyCurrent={() => void handleApplyCurrent()}
            onSaveEdits={handleSaveEdits}
            onCopyText={(text, message) => void handleCopyText(text, message)}
            onRestoreBuiltin={handleRestoreBuiltin}
            onDiscardEdits={handleDiscardEdits}
            onDeleteConfirm={handleDeleteUserPrompt}
            onConfirmDeleteChange={setConfirmDelete}
            onPreviewExpandedChange={setPreviewExpanded}
            onFocusSuffixInput={() => suffixInputRef.current?.focus()}
            onOpenNewDialog={() => openNewDialog()}
          />
        </div>
      )}

      <PromptCreateDialog
        open={newOpen}
        newName={newName}
        newKind={newKind}
        newText={newText}
        newNameInputRef={newNameInputRef}
        onOpenChange={setNewOpen}
        onNewNameChange={setNewName}
        onNewKindChange={setNewKind}
        onNewTextChange={setNewText}
        onClose={closeNewDialog}
        onCreate={handleCreateTemplate}
      />
    </div>
  );
}
