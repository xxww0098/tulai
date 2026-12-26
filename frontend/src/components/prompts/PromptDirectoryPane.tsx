import { EmptyNotice, FlushPane, InsetPillRow } from "@/components/primitives";
import { Button, ContextMenu, Icon, Input, Tabs, VirtualList, type MenuActionItem } from "@/components/ui";
import { cn } from "@/lib/cn";
import type { UseSyncedDraftResult } from "@/lib/useSyncedDraft";
import type { PromptTemplateDTO } from "@/store";
import { FILTER_KINDS, normalizeKindLabel } from "./promptBlocks";

export function PromptDirectorySkeleton() {
  return (
    <div className="flex min-h-0 flex-1 gap-3 px-3 pb-3">
      <div className="flex h-full w-[244px] shrink-0 flex-col overflow-hidden rounded-[16px] border border-hairline bg-card lg:w-[276px] xl:w-[296px]">
        <div className="h-[44px] border-b border-divider bg-card-header px-3.5 py-2.5">
          <div className="h-4 w-24 rounded bg-sunken" />
        </div>
        <div className="flex flex-col gap-2 border-b border-divider p-3">
          <div className="h-7 w-full rounded-[10px] bg-sunken" />
          <div className="h-7 w-full rounded-[10px] bg-sunken" />
        </div>
        <div className="flex flex-col gap-2 p-3">
          {Array.from({ length: 4 }).map((_, idx) => (
            <div key={idx} className="h-[68px] w-full rounded-[12px] bg-sunken" />
          ))}
        </div>
      </div>
      <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-[16px] border border-hairline bg-card">
        <div className="h-[48px] border-b border-divider bg-card-header px-4 py-3">
          <div className="h-4 w-40 rounded bg-sunken" />
        </div>
        <div className="flex flex-1 flex-col gap-3 p-4">
          <div className="h-8 w-full rounded-[10px] bg-sunken" />
          <div className="min-h-0 flex-1 rounded-[12px] bg-sunken" />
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
  onSelectTemplate: (id: string) => void;
  buildRowContextMenu: (item: PromptTemplateDTO) => MenuActionItem[];
}) {
  return (
    <FlushPane data-testid="prompts-list" className="w-[244px] flex-none lg:w-[276px] xl:w-[296px]">
      <div className="flex shrink-0 items-center justify-between gap-2 border-b border-divider bg-card-header px-3.5 py-2.5">
        <h2 className="text-[13px] font-semibold">提示词库</h2>
        <span data-testid="prompts-filter-count" className="tnum text-xs text-muted">
          {filteredItems.length} 个
        </span>
      </div>

      <div className="flex shrink-0 flex-col gap-2 border-b border-divider px-3 py-2.5">
        <Input
          data-testid="prompts-search-input"
          size="small"
          leftIcon="search"
          value={searchDraft.value}
          placeholder="搜索名称或正文"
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

        <Tabs
          aria-label="模板分类筛选"
          size="small"
          fullWidth
          options={FILTER_KINDS.map((label) => ({
            value: label,
            label,
            "data-testid": `prompts-kind-filter-${label}`,
          }))}
          value={filterKind}
          onValueChange={onFilterKindChange}
        />
      </div>

      <VirtualList
        data-testid="prompts-template-list"
        className="scroll-gutter min-h-0 flex-1 p-2"
        items={filteredItems}
        getItemKey={(it, idx) => it.id || it.name || idx}
        estimateSize={60}
        gap={4}
        empty={
          <EmptyNotice
            title={hasActiveFilter ? "没有匹配的模板" : "暂无提示词模板"}
            action={
              hasActiveFilter && (
                <Button text="重置筛选" size="small" variant="outline" onClick={onResetFilters} />
              )
            }
            className="my-2 px-3 py-6"
          />
        }
        renderItem={(item) => {
          const selected = item.id === selectedId;
          const itemKind = normalizeKindLabel(item.kindLbl, item.kind);
          return (
            <ContextMenu items={buildRowContextMenu(item)}>
              <div className="w-full">
                <InsetPillRow
                  data-testid={`prompt-item-${item.id}`}
                  active={selected}
                  onClick={() => onSelectTemplate(item.id || "")}
                  className={cn("gap-1 border-0 px-2.5 py-2.5", !selected && "bg-transparent")}
                >
                  <div className="flex items-center gap-2">
                    <span
                      className={cn(
                        "min-w-0 flex-1 truncate text-[13px] font-medium",
                        selected ? "text-accent" : "text-ink",
                      )}
                    >
                      {item.name || item.label}
                    </span>
                    {selected && isDirty && (
                      <span
                        aria-label="有未保存改动"
                        className="size-1.5 shrink-0 rounded-full bg-status-warn"
                      />
                    )}
                    {item.builtin && <span className="text-[11px] text-muted">内置</span>}
                    {itemKind !== item.name && <span className="text-[11px] text-muted">{itemKind}</span>}
                  </div>
                  {item.text && <p className="truncate text-xs text-muted">{item.text}</p>}
                </InsetPillRow>
              </div>
            </ContextMenu>
          );
        }}
      />
    </FlushPane>
  );
}
