import { EmptyNotice, FlushPane, InsetPillRow } from "@/components/primitives";
import {
  Badge,
  Button,
  ContextMenu,
  Icon,
  Input,
  Tooltip,
  VirtualList,
  type MenuActionItem,
} from "@/components/ui";
import { cn } from "@/lib/cn";
import type { UseSyncedDraftResult } from "@/lib/useSyncedDraft";
import type { PromptTemplateDTO } from "@/store";
import {
  FILTER_KINDS,
  kindBadgeVariant,
  normalizeKindLabel,
} from "./promptBlocks";

export function PromptDirectorySkeleton() {
  return (
    <div className="flex min-h-0 flex-1 gap-3 px-3 pb-3">
      <div className="flex h-full w-[244px] shrink-0 flex-col overflow-hidden rounded-[16px] border border-hairline bg-card lg:w-[276px] xl:w-[296px]">
        <div className="h-[44px] border-b border-divider bg-card-header px-3.5 py-2.5">
          <div className="h-4 w-24 animate-pulse rounded bg-sunken" />
        </div>
        <div className="flex flex-col gap-2 border-b border-divider p-3">
          <div className="h-7 w-full animate-pulse rounded-[10px] bg-sunken" />
          <div className="h-7 w-full animate-pulse rounded-[10px] bg-sunken" />
        </div>
        <div className="flex flex-col gap-2 p-3">
          {Array.from({ length: 4 }).map((_, idx) => (
            <div key={idx} className="h-[68px] w-full animate-pulse rounded-[12px] bg-sunken" />
          ))}
        </div>
      </div>
      <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-[16px] border border-hairline bg-card">
        <div className="h-[48px] border-b border-divider bg-card-header px-4 py-3">
          <div className="h-4 w-40 animate-pulse rounded bg-sunken" />
        </div>
        <div className="flex flex-1 flex-col gap-3 p-4">
          <div className="h-8 w-full animate-pulse rounded-[10px] bg-sunken" />
          <div className="min-h-0 flex-1 animate-pulse rounded-[12px] bg-sunken" />
        </div>
      </div>
    </div>
  );
}

export function PromptDirectoryPane({
  selectedId,
  isDirty,
  filterKind,
  hasActiveFilter,
  filteredItems,
  searchDraft,
  onClearSearch,
  onFilterKindChange,
  onResetFilters,
  onOpenNewDialog,
  onSelectTemplate,
  buildRowContextMenu,
}: {
  selectedId: string;
  isDirty: boolean;
  filterKind: string;
  hasActiveFilter: boolean;
  filteredItems: PromptTemplateDTO[];
  searchDraft: UseSyncedDraftResult;
  onClearSearch: () => void;
  onFilterKindChange: (kind: string) => void;
  onResetFilters: () => void;
  onOpenNewDialog: (presetKind?: string) => void;
  onSelectTemplate: (id: string) => void;
  buildRowContextMenu: (item: PromptTemplateDTO) => MenuActionItem[];
}) {
  return (
    <FlushPane
      data-testid="prompts-list"
      className="w-[244px] flex-none lg:w-[276px] xl:w-[296px]"
    >
      <div className="flex shrink-0 items-center justify-between gap-2 border-b border-divider bg-card-header px-3.5 py-2.5">
        <div className="flex min-w-0 items-center gap-2">
          <Icon name="book-open" size={14} className="text-subtle" />
          <span className="truncate text-[13px] font-semibold text-ink">提示词库</span>
        </div>
        <Badge
          data-testid="prompts-filter-count"
          text={`${filteredItems.length} 个`}
          variant="neutral"
        />
      </div>

      <div className="flex shrink-0 flex-col gap-2 border-b border-divider px-3 py-2.5">
        <Input
          data-testid="prompts-search-input"
          size="small"
          leftIcon="search"
          value={searchDraft.value}
          placeholder="搜索模板名称或正文..."
          aria-label="搜索模板"
          onChange={(e) => searchDraft.onChange(e.target.value)}
          onCompositionStart={searchDraft.onCompositionStart}
          onCompositionEnd={(e) => searchDraft.onCompositionEnd(e.currentTarget.value)}
          onBlur={searchDraft.onBlur}
          rightSlot={
            searchDraft.value ? (
              <button
                type="button"
                aria-label="清空搜索"
                onClick={onClearSearch}
                className="flex size-5 cursor-pointer items-center justify-center rounded-[6px] text-subtle transition-colors hover:bg-sunken hover:text-ink"
              >
                <Icon name="x" size={11} />
              </button>
            ) : null
          }
        />

        <div
          role="tablist"
          aria-label="模板分类筛选"
          className="grid grid-cols-5 gap-1 rounded-[10px] border border-hairline/70 bg-sunken p-0.5"
        >
          {FILTER_KINDS.map((k) => {
            const active = filterKind === k;
            return (
              <button
                key={k}
                type="button"
                role="tab"
                aria-selected={active}
                data-testid={`prompts-kind-filter-${k}`}
                onClick={() => onFilterKindChange(k)}
                className={cn(
                  "tnum min-w-0 flex-1 cursor-pointer rounded-[8px] px-1 py-1 text-center text-[11px] whitespace-nowrap transition-colors duration-150 select-none",
                  active
                    ? "bg-accent font-semibold text-on-accent"
                    : "font-medium text-muted hover:bg-sunken-hover hover:text-ink",
                )}
              >
                {k}
              </button>
            );
          })}
        </div>
      </div>

      <VirtualList
        data-testid="prompts-template-list"
        className="scroll-gutter min-h-0 flex-1 p-2.5"
        items={filteredItems}
        getItemKey={(it, idx) => it.id || it.name || idx}
        estimateSize={74}
        gap={6}
        empty={
          <EmptyNotice
            icon="book-open"
            title={hasActiveFilter ? "没有匹配的模板" : "暂无提示词模板"}
            subtitle={
              hasActiveFilter
                ? "试试更换关键词，或直接新建一条当前分类模板"
                : "创建常用生图、洗图或裂变提示词，一键填入工作台"
            }
            action={
              <div className="flex flex-wrap items-center justify-center gap-1.5">
                {hasActiveFilter ? (
                  <Button
                    text="重置筛选"
                    size="small"
                    variant="outline"
                    onClick={onResetFilters}
                  />
                ) : null}
                <Button
                  text={filterKind !== "全部" ? `新建「${filterKind}」模板` : "新建模板"}
                  size="small"
                  icon="plus"
                  variant="primary"
                  onClick={() => onOpenNewDialog(filterKind)}
                />
              </div>
            }
            className="my-2 px-3 py-6"
          />
        }
        renderItem={(item) => {
          const selected = item.id === selectedId;
          const itemKind = normalizeKindLabel(item.kindLbl, item.kind);
          const itemChars = (item.text || "").length;
          return (
            <ContextMenu items={buildRowContextMenu(item)}>
              <div className="w-full">
                <InsetPillRow
                  data-testid={`prompt-item-${item.id}`}
                  active={selected}
                  onClick={() => onSelectTemplate(item.id || "")}
                  className="gap-1.5 px-3 py-2.5"
                >
                  <div className="flex items-center justify-between gap-1.5">
                    <div className="flex min-w-0 flex-1 items-center gap-1.5">
                      <span
                        className={cn(
                          "min-w-0 truncate text-xs",
                          selected ? "font-semibold text-accent" : "font-medium text-ink",
                        )}
                      >
                        {item.name || item.label}
                      </span>
                      {selected && isDirty ? (
                        <Tooltip content="有未保存改动" side="top">
                          <span
                            tabIndex={0}
                            aria-label="有未保存改动"
                            className="size-1.5 shrink-0 rounded-full bg-status-warn focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus-ring)]"
                          />
                        </Tooltip>
                      ) : null}
                    </div>
                    <div className="flex shrink-0 items-center gap-1">
                      {item.builtin ? (
                        <span
                          className={cn(
                            "rounded-[5px] border px-1 py-px text-[10px] leading-3.5 font-medium select-none",
                            selected
                              ? "border-accent-border bg-card/80 text-accent"
                              : "border-hairline bg-card text-muted",
                          )}
                        >
                          内置
                        </span>
                      ) : null}
                      <Badge text={itemKind} variant={kindBadgeVariant(itemKind)} />
                    </div>
                  </div>
                  <p
                    className={cn(
                      "line-clamp-2 text-[11px] leading-[1.45]",
                      selected ? "text-ink/80" : "text-muted",
                    )}
                  >
                    {item.text || "（空内容）"}
                  </p>
                  <div className="flex items-center justify-between text-[10px] leading-none">
                    <span className={cn("tnum", selected ? "text-accent/80" : "text-subtle")}>
                      {itemChars} 字
                    </span>
                  </div>
                </InsetPillRow>
              </div>
            </ContextMenu>
          );
        }}
      />
    </FlushPane>
  );
}
