import type { KeyboardEvent, ReactNode } from "react";
import { cn } from "@/lib/cn";
import { Icon } from "./Icon";
import { Tooltip } from "./Tooltip";

export interface TabOption {
  value: string;
  label: string;
  icon?: string;
  iconNode?: ReactNode;
  iconOnly?: boolean;
  tooltip?: string;
  badge?: string | number;
  disabled?: boolean;
  "data-testid"?: string;
}

export interface TabsProps {
  options: TabOption[];
  value: string;
  onValueChange: (value: string) => void;
  variant?: "segmented" | "pills";
  size?: "small" | "default";
  fullWidth?: boolean;
  className?: string;
  "data-testid"?: string;
  "aria-label"?: string;
}

export function Tabs({
  options,
  value,
  onValueChange,
  variant = "segmented",
  size = "default",
  fullWidth = false,
  className,
  "data-testid": testId,
  "aria-label": label,
}: TabsProps) {
  const focusValue =
    options.find((opt) => opt.value === value && !opt.disabled)?.value ??
    options.find((opt) => !opt.disabled)?.value;

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.nativeEvent.isComposing || event.altKey || event.ctrlKey || event.metaKey) return;
    if (!["Home", "End", "ArrowLeft", "ArrowRight"].includes(event.key)) return;
    const tabs = Array.from(
      event.currentTarget.querySelectorAll<HTMLButtonElement>('button[role="tab"]:enabled'),
    );
    const index = tabs.indexOf(event.target as HTMLButtonElement);
    if (index < 0) return;
    event.preventDefault();
    const next =
      event.key === "Home"
        ? 0
        : event.key === "End"
          ? tabs.length - 1
          : (index + (event.key === "ArrowLeft" ? -1 : 1) + tabs.length) % tabs.length;
    tabs[next].focus();
    tabs[next].click();
  };

  return (
    <div
      role="tablist"
      aria-label={label}
      data-testid={testId}
      onKeyDown={handleKeyDown}
      className={cn(
        "min-w-0 items-center gap-0.5 select-none",
        fullWidth ? "flex w-full" : "inline-flex",
        variant === "segmented" && "rounded-[10px] bg-sunken p-0.5",
        className,
      )}
    >
      {options.map((opt) => {
        const active = opt.value === value;
        const btn = (
          <button
            key={opt.value}
            type="button"
            role="tab"
            data-testid={opt["data-testid"]}
            aria-selected={active}
            aria-label={opt.iconOnly ? opt.label : undefined}
            tabIndex={opt.value === focusValue ? 0 : -1}
            disabled={opt.disabled}
            onClick={() => {
              if (!active) onValueChange(opt.value);
            }}
            className={cn(
              "inline-flex cursor-pointer items-center justify-center gap-1.5 text-xs font-medium whitespace-nowrap transition-colors",
              "focus-visible:z-10 disabled:cursor-not-allowed disabled:opacity-45",
              fullWidth && "min-w-0 flex-1",
              variant === "segmented" ? "rounded-[8px]" : "rounded-full",
              size === "small" ? "h-[26px]" : "h-7",
              opt.iconOnly ? "px-2" : fullWidth ? "px-1.5" : "px-2.5",
              active
                ? variant === "segmented"
                  ? "bg-card text-accent shadow-xs"
                  : "bg-accent-soft text-accent"
                : "text-muted hover:bg-sunken-hover hover:text-ink",
            )}
          >
            {opt.iconNode ?? (opt.icon ? <Icon name={opt.icon} size={14} /> : null)}
            {!opt.iconOnly && <span>{opt.label}</span>}
            {opt.badge !== undefined && <span className="tnum text-[11px]">{opt.badge}</span>}
          </button>
        );
        return opt.tooltip ? (
          <Tooltip key={opt.value} content={opt.tooltip} side="bottom">
            {btn}
          </Tooltip>
        ) : (
          btn
        );
      })}
    </div>
  );
}
