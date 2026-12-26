import { useRef, useState } from "react";
import {
  Button,
  Checkbox,
  DropdownMenu,
  Icon,
  IconButton,
  Input,
  Tabs,
  Textarea,
  Tooltip,
} from "@/components/ui";
import { cn } from "@/lib/cn";
import { Rename, invokeIpc } from "@/lib/ipc";
import { useSyncedDraft, type UseSyncedDraftResult } from "@/lib/useSyncedDraft";
import { showToast, type RenameRuleDTO, type RenameStateDTO } from "@/store";
import {
  DEFAULT_TEMPLATE_NAMES,
  INSERT_ATTR_OPTIONS,
  INSERT_CONTENT_TABS,
  INSERT_POSITION_OPTIONS,
  NUMBER_FORMAT_OPTIONS,
  isRegexFind,
  resolveInsertTab,
  resolvePositionValue,
  toggleRegexFind,
} from "./renameHelpers";

function ClearCircleButton({
  ariaLabel,
  disabled,
  onClick,
}: {
  ariaLabel: string;
  disabled?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      tabIndex={-1}
      disabled={disabled}
      aria-label={ariaLabel}
      onClick={onClick}
      className="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded text-subtle transition-colors hover:bg-sunken hover:text-ink disabled:pointer-events-none disabled:opacity-40"
    >
      <Icon name="circle-x" size={14} />
    </button>
  );
}

const RENAME_INPUT_BOX_CLASSES = cn(
  "flex min-w-0 items-center gap-2 rounded-[10px] border border-strong bg-field px-2.5",
  "transition-[border-color,background-color,box-shadow] duration-150",
  "hover:border-subtle focus-within:border-accent focus-within:bg-field focus-within:ring-2 focus-within:ring-[var(--focus-ring)]",
);

function RenameRuleRow({
  rule,
  templateNames,
  canDelete,
  busy,
}: {
  rule: RenameRuleDTO;
  templateNames: string[];
  canDelete: boolean;
  busy: boolean;
}) {
  const findRef = useRef(rule.find || "");
  const withRef = useRef(rule.with || "");
  const textRef = useRef(rule.text || "");
  const countRef = useRef(rule.count ?? 1);
  const offsetRef = useRef(rule.offset ?? 0);

  const commitRule = (patch: Partial<RenameRuleDTO>) => {
    const nextFind = patch.find ?? findRef.current;
    const nextWith = patch.with ?? withRef.current;
    const nextText = patch.text ?? textRef.current;
    const nextTpl = patch.template ?? rule.template;
    const nextCount = patch.count ?? countRef.current;
    const nextOffset = patch.offset ?? offsetRef.current;
    void invokeIpc(
      () => Rename.renameSetRule(rule.index, nextFind, nextWith, nextText, nextTpl, nextCount, nextOffset),
      { toastOnError: true },
    );
  };

  const findDraft = useSyncedDraft(
    rule.find || "",
    `rn-rule-find-${rule.index}`,
    (nextFind) => {
      findRef.current = nextFind;
      commitRule({ find: nextFind });
    },
    { debounceMs: 90 },
  );

  const withDraft = useSyncedDraft(
    rule.with || "",
    `rn-rule-with-${rule.index}`,
    (nextWith) => {
      withRef.current = nextWith;
      commitRule({ with: nextWith });
    },
    { debounceMs: 90 },
  );

  const textDraft = useSyncedDraft(
    rule.text || "",
    `rn-rule-text-${rule.index}`,
    (nextText) => {
      textRef.current = nextText;
      commitRule({ text: nextText });
    },
    { debounceMs: 90 },
  );

  const countDraft = useSyncedDraft(
    String(rule.count ?? 1),
    `rn-rule-count-${rule.index}`,
    (raw) => {
      const parsed = Math.max(0, Number.parseInt(raw, 10) || 0);
      countRef.current = parsed;
      commitRule({ count: parsed });
    },
    { debounceMs: 90 },
  );

  const offsetDraft = useSyncedDraft(
    String(rule.offset ?? 0),
    `rn-rule-offset-${rule.index}`,
    (raw) => {
      const parsed = Math.max(0, Number.parseInt(raw, 10) || 0);
      offsetRef.current = parsed;
      commitRule({ offset: parsed });
    },
    { debounceMs: 90 },
  );

  findRef.current = findDraft.value;
  withRef.current = withDraft.value;
  textRef.current = textDraft.value;
  countRef.current = Math.max(0, Number.parseInt(countDraft.value, 10) || 0);
  offsetRef.current = Math.max(0, Number.parseInt(offsetDraft.value, 10) || 0);

  const tpl = rule.template ?? 0;
  const tplLabels = templateNames.length > 0 ? templateNames : DEFAULT_TEMPLATE_NAMES;
  const activeTplLabel = tplLabels[tpl] ?? "普通查找";
  const regexActive = tpl === 0 && isRegexFind(findDraft.value);
  const needsText = tpl >= 4 && tpl <= 7;
  const needsCount = tpl === 1 || tpl === 2 || tpl === 3 || tpl === 6 || tpl === 7;
  const needsOffset = tpl === 3;

  return (
    <div data-testid={`rename-rule-${rule.index}`} className="flex flex-row items-center gap-3">
      <div className={cn(RENAME_INPUT_BOX_CLASSES, "h-9 flex-[1.15]")}>
        {tpl === 0 ? (
          <>
            <span className="shrink-0 text-xs text-muted">查找</span>
            <input
              type="text"
              value={findDraft.value}
              disabled={busy}

              aria-label={`规则 ${rule.index + 1} 查找内容`}
              onChange={(e) => findDraft.onChange(e.target.value)}
              onCompositionStart={findDraft.onCompositionStart}
              onCompositionEnd={(e) => findDraft.onCompositionEnd(e.currentTarget.value)}
              onBlur={findDraft.onBlur}
              className="min-w-0 flex-1 bg-transparent text-[13px] text-ink placeholder:text-subtle focus:outline-none disabled:cursor-not-allowed disabled:opacity-50"
            />
            {findDraft.value ? (
              <ClearCircleButton
                ariaLabel="清空查找内容"
                disabled={busy}
                onClick={() => findDraft.setValue("", true)}
              />
            ) : null}
            <Tooltip
              content={regexActive ? "已启用正则表达式（/模式/g）" : "切换为正则表达式（/模式/g）"}
              side="top"
            >
              <button
                type="button"
                disabled={busy}
                aria-label="切换正则表达式"
                aria-pressed={regexActive}
                onClick={() => findDraft.setValue(toggleRegexFind(findDraft.value), true)}
                className={cn(
                  "inline-flex h-6 shrink-0 cursor-pointer items-center gap-1 rounded-md px-1.5 text-xs font-medium transition-colors",
                  regexActive ? "bg-accent-soft text-accent" : "text-muted hover:bg-sunken hover:text-ink",
                )}
              >
                <Icon name="regex" size={11} />
                <span>正则</span>
              </button>
            </Tooltip>
          </>
        ) : (
          <div className="flex min-w-0 flex-1 items-center gap-2 text-xs text-muted">
            {!needsCount && (
              <span className="min-w-0 truncate text-xs font-medium text-ink">{activeTplLabel}</span>
            )}
            {needsText ? (
              <div className="flex min-w-[70px] flex-1 items-center gap-1">
                <input
                  type="text"
                  value={textDraft.value}
                  disabled={busy}
                  placeholder="锚点字符"
                  aria-label={`规则 ${rule.index + 1} 锚点字符`}
                  onChange={(e) => textDraft.onChange(e.target.value)}
                  onCompositionStart={textDraft.onCompositionStart}
                  onCompositionEnd={(e) => textDraft.onCompositionEnd(e.currentTarget.value)}
                  onBlur={textDraft.onBlur}
                  className="min-w-0 flex-1 bg-transparent text-xs text-ink placeholder:text-subtle focus:outline-none"
                />
                {textDraft.value ? (
                  <ClearCircleButton
                    ariaLabel="清空锚点字符"
                    disabled={busy}
                    onClick={() => textDraft.setValue("", true)}
                  />
                ) : null}
              </div>
            ) : null}

            {needsOffset ? (
              <label className="inline-flex shrink-0 items-center gap-1 text-xs text-muted">
                <span>跳过</span>
                <input
                  type="text"
                  inputMode="numeric"
                  value={offsetDraft.value}
                  disabled={busy}
                  aria-label={`规则 ${rule.index + 1} 起始偏移`}
                  onChange={(e) => offsetDraft.onChange(e.target.value)}
                  onCompositionStart={offsetDraft.onCompositionStart}
                  onCompositionEnd={(e) => offsetDraft.onCompositionEnd(e.currentTarget.value)}
                  onBlur={offsetDraft.onBlur}
                  className="tnum h-6 w-10 rounded-[4px] border border-strong bg-field px-1 text-center text-xs text-ink focus:border-accent focus:outline-none"
                />
                <span>位</span>
              </label>
            ) : null}

            {needsCount ? (
              <label className="inline-flex shrink-0 items-center gap-1 text-xs text-muted">
                <span>
                  {tpl === 1 ? "前" : tpl === 2 ? "后" : tpl === 6 ? "后取" : tpl === 7 ? "前取" : "取"}
                </span>
                <input
                  type="text"
                  inputMode="numeric"
                  value={countDraft.value}
                  disabled={busy}
                  aria-label={`规则 ${rule.index + 1} 字符位数`}
                  onChange={(e) => countDraft.onChange(e.target.value)}
                  onCompositionStart={countDraft.onCompositionStart}
                  onCompositionEnd={(e) => countDraft.onCompositionEnd(e.currentTarget.value)}
                  onBlur={countDraft.onBlur}
                  className="tnum h-6 w-10 rounded-[4px] border border-strong bg-field px-1 text-center text-xs text-ink focus:border-accent focus:outline-none"
                />
                <span>位</span>
              </label>
            ) : null}
          </div>
        )}

        <DropdownMenu
          align="end"
          trigger={
            <button
              type="button"
              disabled={busy}
              aria-label={`规则 ${rule.index + 1} 匹配方式`}
              className="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted hover:bg-sunken hover:text-ink disabled:cursor-not-allowed disabled:opacity-50"
            >
              <Icon name="chevron-down" size={14} />
            </button>
          }
          items={tplLabels.map((label, tplIdx) => ({
            id: `tpl-${tplIdx}`,
            label,
            icon: tpl === tplIdx ? "check" : undefined,
            onSelect: () => commitRule({ template: tplIdx }),
          }))}
        />
      </div>

      <Icon name="arrow-right" size={17} className="shrink-0 text-subtle" />

      <div className={cn(RENAME_INPUT_BOX_CLASSES, "h-9 flex-1")}>
        <span className="shrink-0 text-xs text-muted">替换为</span>
        <input
          type="text"
          value={withDraft.value}
          disabled={busy}
          placeholder="留空则删除匹配内容"
          aria-label={`规则 ${rule.index + 1} 替换为`}
          onChange={(e) => withDraft.onChange(e.target.value)}
          onCompositionStart={withDraft.onCompositionStart}
          onCompositionEnd={(e) => withDraft.onCompositionEnd(e.currentTarget.value)}
          onBlur={withDraft.onBlur}
          className="min-w-0 flex-1 bg-transparent text-[13px] text-ink placeholder:text-subtle focus:outline-none disabled:cursor-not-allowed disabled:opacity-50"
        />
        {regexActive || tpl !== 0 ? (
          <Tooltip content="正则替换引用：$& 代表匹配原文，$1 代表第 1 个捕获组" side="top">
            <span className="shrink-0 font-mono-console text-xs text-subtle">$&amp; $1</span>
          </Tooltip>
        ) : null}
        {withDraft.value ? (
          <ClearCircleButton
            ariaLabel="清空替换内容"
            disabled={busy}
            onClick={() => withDraft.setValue("", true)}
          />
        ) : null}
      </div>

      {canDelete ? (
        <Tooltip content="删除此规则" side="top">
          <IconButton
            icon="x"
            variant="ghost"
            size={24}
            disabled={busy}
            aria-label="删除规则"
            onClick={() => void invokeIpc(() => Rename.renameRemoveRule(rule.index), { toastOnError: true })}
          />
        </Tooltip>
      ) : null}
    </div>
  );
}

function DraftField({
  draft,
  label,
  testId,
  busy,
  placeholder,
  numeric,
  masked,
  step,
}: {
  draft: UseSyncedDraftResult;
  label: string;
  testId: string;
  busy: boolean;
  placeholder?: string;
  numeric?: boolean;
  masked?: boolean;
  step?: (delta: number) => void;
}) {
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-1.5">
      <label htmlFor={testId} className="text-xs text-muted">
        {label}
      </label>
      <Input
        id={testId}
        data-testid={testId}
        disabled={busy}
        value={draft.value}
        masked={masked}
        placeholder={placeholder}
        inputMode={numeric ? "numeric" : "text"}
        onChange={(e) => draft.onChange(e.target.value)}
        onCompositionStart={draft.onCompositionStart}
        onCompositionEnd={(e) => draft.onCompositionEnd(e.currentTarget.value)}
        onBlur={draft.onBlur}
        onKeyDown={(e) => {
          if (!step || e.nativeEvent.isComposing || !["ArrowUp", "ArrowDown"].includes(e.key)) return;
          e.preventDefault();
          step(e.key === "ArrowUp" ? 1 : -1);
        }}
        rightSlot={
          step ? (
            <div className="flex flex-col">
              {[1, -1].map((delta) => (
                <button
                  key={delta}
                  type="button"
                  disabled={busy}
                  aria-label={delta > 0 ? "增加起始序号" : "减少起始序号"}
                  onClick={() => step(delta)}
                  className="flex h-3.5 w-5 cursor-pointer items-center justify-center rounded text-muted hover:bg-sunken"
                >
                  <Icon name={delta > 0 ? "chevron-up" : "chevron-down"} size={13} />
                </button>
              ))}
            </div>
          ) : null
        }
      />
    </div>
  );
}

export function RenameRulePanels({
  st,
  onCopyOriginalNames,
}: {
  st: RenameStateDTO;
  onCopyOriginalNames: () => void;
}) {
  const [lastAttrKind, setLastAttrKind] = useState("修改时间");
  const busy = Boolean(st.busy);
  const rules = st.rules ?? [];
  const hasRows = Boolean(st.rows?.length);
  const templateNames = st.templateNames ?? DEFAULT_TEMPLATE_NAMES;

  // Mode 2 (Insert) drafts
  const insertIndexDraft = useSyncedDraft(
    String(st.index ?? 1),
    "rn-insert-index",
    (val) => void invokeIpc(() => Rename.renameSetField("index", val), { toastOnError: true }),
    { debounceMs: 90 },
  );
  const insertTextDraft = useSyncedDraft(
    st.text || "",
    "rn-insert-text",
    (val) => void invokeIpc(() => Rename.renameSetField("text", val), { toastOnError: true }),
    { debounceMs: 90 },
  );
  const insertPrefixDraft = useSyncedDraft(
    st.prefix || "",
    "rn-insert-prefix",
    (val) => void invokeIpc(() => Rename.renameSetField("prefix", val), { toastOnError: true }),
    { debounceMs: 90 },
  );
  const insertSuffixDraft = useSyncedDraft(
    st.suffix || "",
    "rn-insert-suffix",
    (val) => void invokeIpc(() => Rename.renameSetField("suffix", val), { toastOnError: true }),
    { debounceMs: 90 },
  );

  // Mode 2/3 shared numbering drafts
  const numPrefixDraft = useSyncedDraft(
    st.numPrefix || "",
    "rn-num-prefix",
    (val) => void invokeIpc(() => Rename.renameSetField("numPrefix", val), { toastOnError: true }),
    { debounceMs: 90 },
  );
  const numSuffixDraft = useSyncedDraft(
    st.numSuffix || "",
    "rn-num-suffix",
    (val) => void invokeIpc(() => Rename.renameSetField("numSuffix", val), { toastOnError: true }),
    { debounceMs: 90 },
  );
  const numStartDraft = useSyncedDraft(
    String(st.numStart ?? 1),
    "rn-num-start",
    (val) => void invokeIpc(() => Rename.renameSetField("numStart", val), { toastOnError: true }),
    { debounceMs: 90 },
  );
  const numWidthDraft = useSyncedDraft(
    st.numWidth ? String(st.numWidth) : "",
    "rn-num-width",
    (val) => {
      const parsed = Math.max(0, Number.parseInt(val, 10) || 0);
      void invokeIpc(() => Rename.renameSetField("numWidth", String(parsed)), {
        toastOnError: true,
      });
    },
    { debounceMs: 90 },
  );

  // Mode 4 (AI naming) drafts
  const aiPromptDraft = useSyncedDraft(
    st.aiPrompt || "",
    "rn-ai-prompt",
    (val) => void invokeIpc(() => Rename.renameSetField("aiPrompt", val), { toastOnError: true }),
    { debounceMs: 90 },
  );
  const aiUrlDraft = useSyncedDraft(
    st.aiUrl || "",
    "rn-ai-url",
    (val) => void invokeIpc(() => Rename.renameSetField("aiUrl", val), { toastOnError: true }),
    { debounceMs: 90 },
  );
  const aiKeyDraft = useSyncedDraft(
    st.aiKey || "",
    "rn-ai-key",
    (val) => void invokeIpc(() => Rename.renameSetField("aiKey", val), { toastOnError: true }),
    { debounceMs: 90 },
  );
  const aiModelDraft = useSyncedDraft(
    st.aiModel || "",
    "rn-ai-model",
    (val) => void invokeIpc(() => Rename.renameSetField("aiModel", val), { toastOnError: true }),
    { debounceMs: 90 },
  );

  const insertTab = resolveInsertTab(st.insertKind || "文本");
  const activeAttrKind = INSERT_ATTR_OPTIONS.some((o) => o.value === st.insertKind)
    ? st.insertKind
    : lastAttrKind;
  const activePosition = resolvePositionValue(st.position || "末尾");
  const activeNumFormat = st.numFormat || "阿拉伯数字";
  const isArabicFormat = activeNumFormat === "阿拉伯数字";
  const handleSelectNumFormat = (fmt: string) => {
    void invokeIpc(() => Rename.renameSetField("numFormat", fmt), { toastOnError: true });
    if ((fmt === "英文大写" || fmt === "英文小写") && (Number.parseInt(numStartDraft.value, 10) || 0) < 1) {
      numStartDraft.setValue("1", true);
    }
  };

  const stepNumStart = (delta: number) => {
    const current = Number.parseInt(numStartDraft.value, 10) || 0;
    const next = Math.max(0, current + delta);
    numStartDraft.setValue(String(next), true);
  };

  const handleSelectInsertContent = (kind: string) => {
    if (kind === "文本" || kind === "序号") {
      if (st.prefix) insertPrefixDraft.setValue("", true);
      if (st.suffix) insertSuffixDraft.setValue("", true);
      void invokeIpc(() => Rename.renameSetField("insertKind", kind), { toastOnError: true });
    } else {
      void invokeIpc(() => Rename.renameSetField("insertKind", activeAttrKind), {
        toastOnError: true,
      });
    }
  };

  const triggerAISuggest = () => {
    if (busy || !hasRows || !aiPromptDraft.value.trim()) return;
    aiPromptDraft.flush();
    aiUrlDraft.flush();
    aiKeyDraft.flush();
    aiModelDraft.flush();
    if (!aiUrlDraft.value.trim() || !aiKeyDraft.value.trim() || !aiModelDraft.value.trim()) {
      void invokeIpc(() => Rename.renameSetField("aiSettings", "true"), { toastOnError: true });
      showToast("请先填写模型接口地址、API Key 和模型名称", "warning");
      return;
    }
    void invokeIpc(() => Rename.renameSuggestAI(), { toastOnError: true });
  };

  if (st.mode === 1) {
    return (
      <section
        data-testid="rename-config"
        className="flex shrink-0 items-center justify-between gap-4 border-b border-divider px-4 py-2"
      >
        <span className="text-xs text-muted">点击新文件名编辑，粘贴多行文本可逐行填入</span>
        {hasRows && (
          <Button
            text="复制原文件名"
            size="small"
            icon="copy"
            variant="ghost"
            disabled={busy}
            onClick={onCopyOriginalNames}
          />
        )}
      </section>
    );
  }

  const numbering = st.mode === 3 || (st.mode === 2 && insertTab === "序号");
  return (
    <section
      data-testid="rename-config"
      className="flex max-h-[46%] shrink-0 flex-col gap-3 overflow-y-auto px-4 py-3"
    >
      {/* Mode 0: 查找替换 */}
      {st.mode === 0 ? (
        <div className="flex min-h-0 flex-col gap-2">
          <div className="flex max-h-[132px] flex-col gap-2 overflow-y-auto py-1">
            {rules.map((rule) => (
              <RenameRuleRow
                key={rule.index}
                rule={rule}
                templateNames={templateNames}
                canDelete={rules.length > 1}
                busy={busy}
              />
            ))}
          </div>

          <div className="flex shrink-0 flex-wrap items-center justify-between gap-2">
            <Checkbox
              label="替换文件扩展名"
              checked={Boolean(st.includeExt)}
              disabled={busy}
              onCheckedChange={(checked) =>
                void invokeIpc(() => Rename.renameSetField("includeExt", checked ? "true" : "false"), {
                  toastOnError: true,
                })
              }
            />
            <Button
              text="添加替换规则"
              size="small"
              variant="ghost"
              icon="plus"
              disabled={busy}
              onClick={() => void invokeIpc(() => Rename.renameAddRule(), { toastOnError: true })}
            />
          </div>
        </div>
      ) : null}

      {st.mode === 4 && (
        <>
          <Textarea
            data-testid="rename-ai-prompt"
            rows={2}
            value={aiPromptDraft.value}
            disabled={busy}
            placeholder="描述命名规则，例如按拍摄日期加序号"
            aria-label="AI 重命名规则"
            onChange={(e) => aiPromptDraft.onChange(e.target.value)}
            onCompositionStart={aiPromptDraft.onCompositionStart}
            onCompositionEnd={(e) => aiPromptDraft.onCompositionEnd(e.currentTarget.value)}
            onBlur={aiPromptDraft.onBlur}
            onKeyDown={(e) => {
              if ((e.metaKey || e.ctrlKey) && e.key === "Enter" && !e.nativeEvent.isComposing) {
                e.preventDefault();
                triggerAISuggest();
              }
            }}
            className="h-16 shrink-0 resize-none"
          />
          <div className="flex items-center gap-3">
            <Button
              data-testid="rename-ai-settings-btn"
              variant="ghost"
              aria-label="模型设置"
              aria-expanded={Boolean(st.aiSettings)}
              disabled={busy}
              onClick={() =>
                void invokeIpc(() => Rename.renameSetField("aiSettings", st.aiSettings ? "false" : "true"), {
                  toastOnError: true,
                })
              }
              className="max-w-[35%]"
            >
              <span className="truncate">{st.aiModel || "设置模型"}</span>
              <Icon name={st.aiSettings ? "chevron-up" : "chevron-down"} size={13} className="shrink-0" />
            </Button>
            <span className="ml-auto text-xs text-muted">生成时会将文件名和命名规则发送给模型</span>
            <Tooltip content="生成命名建议" shortcut="⌘/Ctrl+Enter" side="top">
              <Button
                data-testid="rename-ai-submit-btn"
                text="生成命名建议"
                variant="outline"
                disabled={!hasRows || !aiPromptDraft.value.trim() || busy}
                onClick={triggerAISuggest}
              />
            </Tooltip>
          </div>
          {st.aiSettings && (
            <div
              data-testid="rename-ai-settings-panel"
              className="grid grid-cols-[1.4fr_1fr_1fr_auto] items-end gap-3"
            >
              <DraftField testId="rename-ai-url" label="OpenAI 兼容接口地址" draft={aiUrlDraft} busy={busy} />
              <DraftField testId="rename-ai-key" label="API Key" draft={aiKeyDraft} busy={busy} masked />
              <DraftField testId="rename-ai-model" label="模型名称" draft={aiModelDraft} busy={busy} />
              <Button
                text="保存模型"
                variant="outline"
                disabled={busy}
                onClick={() => {
                  aiUrlDraft.flush();
                  aiKeyDraft.flush();
                  aiModelDraft.flush();
                  void invokeIpc(
                    () => Rename.renameSaveAIModel(aiUrlDraft.value, aiKeyDraft.value, aiModelDraft.value),
                    { toastOnError: true },
                  );
                }}
              />
            </div>
          )}
        </>
      )}

      {st.mode === 2 && (
        <div className="flex flex-wrap items-center gap-x-8 gap-y-2">
          <div className="flex items-center gap-3">
            <span className="text-xs text-muted">插入内容</span>
            <Tabs
              aria-label="插入内容"
              value={insertTab}
              size="small"
              options={INSERT_CONTENT_TABS.map((opt) => ({
                ...opt,
                disabled: busy,
                "data-testid": `rename-insert-kind-${opt.value}`,
              }))}
              onValueChange={handleSelectInsertContent}
            />
          </div>
          <div className="flex items-center gap-3">
            <span className="text-xs text-muted">插入位置</span>
            <Tabs
              aria-label="插入位置"
              value={activePosition}
              size="small"
              options={INSERT_POSITION_OPTIONS.map((opt) => ({
                ...opt,
                disabled: busy,
                "data-testid": `rename-insert-pos-${opt.value}`,
              }))}
              onValueChange={(pos) =>
                void invokeIpc(() => Rename.renameSetField("position", pos), { toastOnError: true })
              }
            />
          </div>
        </div>
      )}

      {(st.mode === 2 || numbering) && (
        <div className="flex items-end gap-3">
          {st.mode === 2 && activePosition === "指定位置" && (
            <div className="w-[110px] shrink-0">
              <DraftField
                testId="rename-insert-index"
                label="在第几个字符后"
                draft={insertIndexDraft}
                busy={busy}
                numeric
              />
            </div>
          )}
          {st.mode === 2 && insertTab === "文本" && (
            <DraftField testId="rename-insert-text" label="插入文本" draft={insertTextDraft} busy={busy} />
          )}
          {st.mode === 2 && insertTab === "文件属性" && (
            <>
              <div className="flex flex-col gap-1.5">
                <span className="text-xs text-muted">文件信息</span>
                <DropdownMenu
                  align="start"
                  trigger={
                    <Button
                      data-testid="rename-insert-attr-select"
                      disabled={busy}
                      variant="outline"
                      aria-label="选择文件属性"
                      className="w-[180px] justify-between"
                      text={
                        INSERT_ATTR_OPTIONS.find((o) => o.value === activeAttrKind)?.label ?? activeAttrKind
                      }
                    >
                      <Icon name="chevron-down" size={14} />
                    </Button>
                  }
                  items={INSERT_ATTR_OPTIONS.map((opt) => ({
                    id: `attr-${opt.value}`,
                    label: opt.label,
                    icon: activeAttrKind === opt.value ? "check" : undefined,
                    onSelect: () => {
                      setLastAttrKind(opt.value);
                      void invokeIpc(() => Rename.renameSetField("insertKind", opt.value), {
                        toastOnError: true,
                      });
                    },
                  }))}
                />
              </div>
              <DraftField
                testId="rename-insert-prefix"
                label="属性前缀"
                draft={insertPrefixDraft}
                busy={busy}
              />
              <DraftField
                testId="rename-insert-suffix"
                label="属性后缀"
                draft={insertSuffixDraft}
                busy={busy}
              />
            </>
          )}
          {numbering && (
            <>
              <DraftField testId="rename-num-prefix" label="序号前缀" draft={numPrefixDraft} busy={busy} />
              <div className="flex flex-col gap-1.5">
                <span className="text-xs text-muted">序号类型</span>
                <DropdownMenu
                  align="start"
                  trigger={
                    <Button
                      data-testid="rename-num-format-trigger"
                      disabled={busy}
                      variant="outline"
                      aria-label="序号类型"
                      className="w-[130px] justify-between"
                      text={activeNumFormat}
                    >
                      <Icon name="chevron-down" size={14} />
                    </Button>
                  }
                  items={NUMBER_FORMAT_OPTIONS.map((opt) => ({
                    id: `num-fmt-${opt.value}`,
                    label: opt.label,
                    "data-testid": `rename-num-format-${opt.value}`,
                    icon: activeNumFormat === opt.value ? "check" : undefined,
                    onSelect: () => handleSelectNumFormat(opt.value),
                  }))}
                />
              </div>
              <DraftField
                testId="rename-num-start"
                label="起始序号"
                draft={numStartDraft}
                busy={busy}
                numeric
                step={stepNumStart}
              />
              {isArabicFormat && (
                <DraftField
                  testId="rename-num-width"
                  label="补零位数"
                  draft={numWidthDraft}
                  placeholder="不补零"
                  busy={busy}
                  numeric
                />
              )}
              <DraftField testId="rename-num-suffix" label="序号后缀" draft={numSuffixDraft} busy={busy} />
            </>
          )}
        </div>
      )}
    </section>
  );
}
