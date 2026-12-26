import { useState } from "react";
import { clearHoverPreview } from "@/components/HoverPreview";
import { UpdateNoticeBanner } from "@/components/UpdateNoticeBanner";
import { BrandLogo } from "@/components/primitives";
import { Icon, IconButton, Tooltip, TooltipGroup } from "@/components/ui";
import { cn } from "@/lib/cn";
import { openExternalUrl } from "@/lib/ipc";
import { getProviderMark } from "@/lib/providers";
import { modKeyLabel } from "@/lib/shortcuts";
import {
  DEFAULT_PLATFORMS,
  TAB_BROWSER,
  TAB_DEDUP,
  TAB_FISSION,
  TAB_IMAGE_EDIT,
  TAB_PROMPTS,
  TAB_RENAME,
  TAB_SETTINGS,
  TAB_WASH,
  getLastWorkbenchTab,
  goTab,
  isWorkbenchTab,
  openPlatformWorkbench,
  toggleLogDrawer,
  toggleNavCollapsed,
  updateSettingField,
  type NavItem,
  type ShellStateDTO,
} from "@/store";

const GITHUB_REPO_URL = "https://github.com/xxww0098/tulai";

const WORKBENCH_NAV: NavItem = {
  id: "workbench",
  tab: TAB_WASH,
  label: "图片生成",
  icon: "image",
  shortcutIndex: 1,
  match: (t) => t <= TAB_FISSION,
};

const CORE_NAV: NavItem[] = [
  {
    id: "browser",
    tab: TAB_BROWSER,
    label: "账号池",
    icon: "users",
    shortcutIndex: 2,
    match: (t) => t === TAB_BROWSER,
  },
  {
    id: "prompts",
    tab: TAB_PROMPTS,
    label: "提示词",
    icon: "book-open",
    shortcutIndex: 3,
    match: (t) => t === TAB_PROMPTS,
  },
];

const TOOL_NAV: NavItem[] = [
  {
    id: "dedup",
    tab: TAB_DEDUP,
    label: "去重",
    icon: "layers",
    shortcutIndex: 4,
    match: (t) => t === TAB_DEDUP,
  },
  {
    id: "rename",
    tab: TAB_RENAME,
    label: "批量重命名",
    icon: "pencil",
    shortcutIndex: 5,
    match: (t) => t === TAB_RENAME,
  },
  {
    id: "imageedit",
    tab: TAB_IMAGE_EDIT,
    label: "批处理",
    icon: "sliders-horizontal",
    shortcutIndex: 6,
    match: (t) => t === TAB_IMAGE_EDIT,
  },
];

const SETTINGS_NAV: NavItem = {
  id: "settings",
  tab: TAB_SETTINGS,
  label: "设置",
  icon: "settings",
  shortcutIndex: 7,
  match: (t) => t === TAB_SETTINGS,
};

function RailNavButton({
  nav,
  active,
  folded,
  onClick,
}: {
  nav: NavItem;
  active: boolean;
  folded: boolean;
  onClick?: () => void;
}) {
  const shortcut = nav.shortcutIndex ? `${modKeyLabel()}${nav.shortcutIndex}` : undefined;

  const btn = (
    <button
      type="button"
      data-testid={`nav-${nav.id}`}
      aria-label={nav.label}
      aria-current={active ? "page" : undefined}
      onClick={() => {
        clearHoverPreview();
        if (onClick) {
          onClick();
        } else {
          void goTab(nav.tab);
        }
      }}
      className={cn(
        "group relative flex w-full cursor-pointer items-center gap-2 rounded-[10px] border transition-colors select-none",
        folded ? "size-8 justify-center px-0" : "h-9 px-3",
        active
          ? "border-rail-active-border bg-rail-active text-ink shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:shadow-none"
          : "border-transparent bg-transparent text-muted hover:bg-rail-hover hover:text-ink",
      )}
    >
      {!folded && active ? (
        <span className="absolute left-1 h-4 w-[3px] rounded-full bg-accent" />
      ) : null}
      <Icon
        name={nav.icon}
        size={15}
        className={cn(
          "transition-colors",
          active ? "text-accent" : "text-muted group-hover:text-ink",
        )}
      />
      {!folded ? (
        <span
          className={cn(
            "min-w-0 flex-1 truncate text-left text-[13px] font-medium",
            active ? "text-ink" : "text-muted group-hover:text-ink",
          )}
        >
          {nav.label}
        </span>
      ) : null}
    </button>
  );

  if (!folded) return btn;

  return (
    <Tooltip content={nav.label} shortcut={shortcut} side="right">
      {btn}
    </Tooltip>
  );
}

function SidebarLogButton({
  open,
  total,
  errors,
  folded,
}: {
  open: boolean;
  total: number;
  errors: number;
  folded: boolean;
}) {
  const ariaLabel =
    errors > 0
      ? `运行日志 (${errors} 条错误)`
      : total > 0
        ? `运行日志 (${total})`
        : "运行日志";

  const countNode =
    errors > 0 ? (
      <span className="tnum shrink-0 rounded-full border border-[var(--status-danger-border)] bg-[var(--status-danger-bg)] px-1.5 text-[10px] leading-4 font-semibold text-status-danger">
        {errors}
      </span>
    ) : total > 0 ? (
      <span
        className={cn(
          "tnum shrink-0 text-[11px] leading-4 font-medium",
          open ? "text-accent" : "text-muted",
        )}
      >
        {total}
      </span>
    ) : null;

  return (
    <Tooltip
      content={ariaLabel}
      shortcut={`${modKeyLabel()}J`}
      side="right"
    >
      <button
        type="button"
        data-testid="sidebar-log-btn"
        aria-label={ariaLabel}
        aria-pressed={open}
        onClick={() => {
          clearHoverPreview();
          void toggleLogDrawer(!open);
        }}
        className={cn(
          "group relative flex w-full cursor-pointer items-center gap-2 rounded-[10px] border transition-colors select-none",
          folded ? "size-8 justify-center px-0" : "h-9 px-3",
          open
            ? "border-rail-active-border bg-rail-active text-ink shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:shadow-none"
            : "border-transparent bg-transparent text-muted hover:bg-rail-hover hover:text-ink",
        )}
      >
        <Icon
          name="terminal"
          size={15}
          className={cn(
            "transition-colors",
            open
              ? "text-accent"
              : errors > 0
                ? "text-status-danger"
                : "text-muted group-hover:text-ink",
          )}
        />
        {!folded ? (
          <>
            <span
              className={cn(
                "min-w-0 flex-1 truncate text-left text-[13px] font-medium",
                open ? "text-ink" : "text-muted group-hover:text-ink",
              )}
            >
              日志
            </span>
            {countNode}
          </>
        ) : errors > 0 ? (
          <span
            aria-hidden="true"
            className="absolute top-1 right-1 size-1.5 rounded-full bg-status-danger"
          />
        ) : null}
      </button>
    </Tooltip>
  );
}

export function SidebarRail({
  shell: s,
  folded,
}: {
  shell: ShellStateDTO;
  folded: boolean;
}) {
  const [providersOpen, setProvidersOpen] = useState(true);
  const tab = s.tab;
  const activePlatform = s.platform || "豆包";
  const navPlatforms = s.platforms && s.platforms.length > 0 ? s.platforms : DEFAULT_PLATFORMS;

  const openUpdateSettings = () => {
    clearHoverPreview();
    void goTab(TAB_SETTINGS);
    void updateSettingField("tab", "3");
  };

  return (
    <aside
      data-testid="sidebar-rail"
      className={cn(
        "flex h-full shrink-0 flex-col border-r border-rail-border bg-rail transition-[width] duration-180 ease-out",
        folded ? "w-[52px]" : "w-[160px]",
      )}
    >
      <div className="app-drag-region app-rail-inset shrink-0" />

      {/* Brand & collapse header */}
      <div
        className={cn(
          "app-drag-region flex h-[44px] shrink-0 items-center",
          folded ? "justify-center px-1" : "justify-between gap-1 px-2",
        )}
      >
        {folded ? (
          <Tooltip content="展开侧边栏" shortcut={`${modKeyLabel()}\\`} side="right">
            <IconButton
              icon="panel-left-open"
              size={28}
              variant="ghost"
              aria-label="展开侧边栏"
              onClick={() => void toggleNavCollapsed(false)}
              className="app-no-drag"
            />
          </Tooltip>
        ) : (
          <>
            <Tooltip content="打开 GitHub 仓库" side="right">
              <button
                type="button"
                data-testid="brand-repo-btn"
                aria-label="打开 GitHub 仓库"
                onClick={() => openExternalUrl(GITHUB_REPO_URL)}
                className="app-no-drag flex cursor-pointer items-center gap-2 rounded-[8px] px-2.5 py-1.5 text-[14px] font-semibold text-ink hover:bg-rail-hover"
              >
                <BrandLogo size={22} />
                图来
              </button>
            </Tooltip>
            <Tooltip content="收起侧边栏" shortcut={`${modKeyLabel()}\\`} side="right">
              <IconButton
                icon="panel-left-close"
                size={24}
                variant="ghost"
                aria-label="收起侧边栏"
                onClick={() => void toggleNavCollapsed(true)}
                className="app-no-drag"
              />
            </Tooltip>
          </>
        )}
      </div>

      {/* Grouped Navigation */}
      <nav
        aria-label="主导航"
        className={cn(
          "flex min-h-0 flex-1 flex-col justify-between gap-2 overflow-y-auto pt-1 pb-2.5",
          folded ? "items-center px-1.5" : "px-2",
        )}
      >
        <TooltipGroup className={cn("flex flex-col gap-1", folded ? "items-center" : "items-stretch")}>

          {/* Workbench item + provider submenu */}
          {folded ? (
            <RailNavButton
              nav={WORKBENCH_NAV}
              active={isWorkbenchTab(tab)}
              folded
              onClick={() => void goTab(getLastWorkbenchTab())}
            />
          ) : (
            <>
              <div
                className={cn(
                  "flex items-center rounded-[10px] border transition-colors duration-150",
                  isWorkbenchTab(tab)
                    ? "border-rail-active-border bg-rail-active shadow-[0_1px_2px_rgba(15,23,42,0.04)] dark:shadow-none"
                    : "border-transparent bg-transparent hover:bg-rail-hover",
                )}
              >
                <button
                  type="button"
                  data-testid="nav-workbench"
                  aria-current={isWorkbenchTab(tab) ? "page" : undefined}
                  onClick={() => {
                    clearHoverPreview();
                    void goTab(getLastWorkbenchTab());
                    if (!providersOpen) setProvidersOpen(true);
                  }}
                  className="relative flex h-[34px] min-w-0 flex-1 cursor-pointer items-center gap-2 pr-1 pl-3 text-left select-none"
                >
                  {isWorkbenchTab(tab) ? (
                    <span className="absolute left-1 h-4 w-[3px] rounded-full bg-accent" />
                  ) : null}
                  <Icon
                    name={WORKBENCH_NAV.icon}
                    size={15}
                    className={isWorkbenchTab(tab) ? "text-accent" : "text-muted"}
                  />
                  <span
                    className={cn(
                      "min-w-0 flex-1 truncate text-[13px] font-medium",
                      isWorkbenchTab(tab)
                        ? "text-ink"
                        : "text-muted",
                    )}
                  >
                    {WORKBENCH_NAV.label}
                  </span>
                </button>
                <button
                  type="button"
                  data-testid="nav-workbench-toggle"
                  aria-label={providersOpen ? "收起平台列表" : "展开平台列表"}
                  aria-expanded={providersOpen}
                  onClick={() => setProvidersOpen((v) => !v)}
                  className="flex shrink-0 cursor-pointer items-center justify-center rounded-[8px] p-1.5 text-muted transition-colors hover:bg-rail-hover hover:text-ink"
                >
                  <Icon
                    name="chevron-down"
                    size={12}
                    className={cn(
                      "transition-transform duration-180 ease-[cubic-bezier(0.16,1,0.3,1)]",
                      !providersOpen && "-rotate-90",
                    )}
                  />
                </button>
              </div>

              {providersOpen ? (
                <div
                  data-testid="nav-platform-submenu"
                  className="ml-5 flex flex-col gap-0.5"
                >
                  {navPlatforms.map((p) => {
                    const name = p.name || "";
                    const markSrc = getProviderMark(p.id) ?? getProviderMark(name);
                    const isSelected = activePlatform === name;
                    const isActive = isWorkbenchTab(tab) && isSelected;
                    const locked = Boolean(s.running) && !isSelected;
                    return (
                      <button
                        key={p.id || name}
                        type="button"
                        data-testid={`nav-platform-${p.id || ""}`}
                        disabled={locked}
                        aria-pressed={isActive}
                        onClick={() => {
                          if (locked || !name) return;
                          clearHoverPreview();
                          void openPlatformWorkbench(name);
                        }}
                        className={cn(
                          "flex h-7 w-full items-center gap-2 rounded-[8px] px-2 text-left transition-colors duration-150 select-none",
                          locked ? "cursor-not-allowed opacity-50" : "cursor-pointer",
                          isActive
                            ? "bg-rail-active"
                            : !locked
                              ? "bg-transparent hover:bg-rail-hover"
                              : "bg-transparent",
                        )}
                      >
                        {markSrc ? (
                          <img
                            src={markSrc}
                            alt=""
                            draggable={false}
                            className="size-4 shrink-0 object-contain"
                          />
                        ) : (
                          <span
                            className={cn(
                              "size-1.5 shrink-0 rounded-full",
                              isActive ? "bg-accent" : "bg-subtle",
                            )}
                          />
                        )}
                        <span
                          className={cn(
                            "min-w-0 flex-1 truncate text-xs font-medium",
                            isActive ? "text-accent" : "text-muted",
                          )}
                        >
                          {name}
                        </span>
                        {p.total > 0 ? (
                          <span
                            className={cn(
                              "tnum shrink-0 text-[10px]",
                              p.busy > 0
                                ? "font-semibold text-accent"
                                : p.ready > 0
                                  ? "font-medium text-status-ok"
                                  : "text-subtle",
                            )}
                          >
                            {String(p.busy > 0 ? p.busy : p.ready)}
                          </span>
                        ) : null}
                      </button>
                    );
                  })}
                </div>
              ) : null}
            </>
          )}

          {CORE_NAV.map((item) => (
            <RailNavButton
              key={item.id}
              nav={item}
              active={item.match(tab)}
              folded={folded}
            />
          ))}

          <div className="my-1.5 h-px w-full bg-rail-submenu-border" />


          {TOOL_NAV.map((item) => (
            <RailNavButton
              key={item.id}
              nav={item}
              active={item.match(tab)}
              folded={folded}
            />
          ))}
        </TooltipGroup>

        {/* Footer: Update banner + Log toggle + Settings */}
        <TooltipGroup
          className={cn(
            "flex flex-col gap-1 border-t border-rail-border pt-2",
            folded ? "w-full items-center" : "items-stretch",
          )}
        >
          <UpdateNoticeBanner
            update={s.update}
            folded={folded}
            onOpenSettings={openUpdateSettings}
          />

          <SidebarLogButton
            open={Boolean(s.logOpen)}
            total={s.logTotal}
            errors={s.logErrors}
            folded={folded}
          />

          <RailNavButton
            nav={SETTINGS_NAV}
            active={SETTINGS_NAV.match(tab)}
            folded={folded}
          />
        </TooltipGroup>
      </nav>
    </aside>
  );
}
