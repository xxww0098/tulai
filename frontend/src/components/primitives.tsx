import type { ReactNode } from "react";
import iconPng from "@/assets/icon.png";
import { cn } from "@/lib/cn";
import { AccountListFrame, AccountViewButton } from "./BrowserDrawer";
import { ShellActions } from "./ShellActions";
import { Badge, OutlineBadge, type BadgeVariant } from "./ui/Badge";
import { Icon } from "./ui/Icon";
import { Tooltip } from "./ui/Tooltip";

export { AccountListFrame, AccountViewButton, OutlineBadge };

export function BrandLogo({
  size = 18,
  className,
  "data-testid": testId,
}: {
  size?: number;
  className?: string;
  "data-testid"?: string;
}) {
  return (
    <img
      src={iconPng}
      alt="图来"
      data-testid={testId}
      width={size}
      height={size}
      draggable={false}
      style={{
        width: size,
        height: size,
        borderRadius: Math.max(4, Math.round(size * 0.22)),
      }}
      className={cn("shrink-0 object-contain select-none", className)}
    />
  );
}

export function PageToolbar({
  "data-testid": testId,
  left,
  right,
  bottom,
  className,
}: {
  "data-testid"?: string;
  left?: ReactNode;
  right?: ReactNode;
  bottom?: ReactNode;
  className?: string;
}) {
  return (
    <header
      data-testid={testId}
      className={cn("app-drag-region flex shrink-0 flex-col gap-3 px-3 pt-2.5 pb-3", className)}
    >
      <div className="app-drag-region app-floating-toolbar bento-shadow flex min-h-[44px] flex-wrap items-center justify-between gap-2 rounded-[16px] border border-hairline bg-card px-3 py-1.5">
        <div className="app-no-drag flex min-w-0 flex-initial flex-wrap items-center gap-2">{left}</div>
        <div className="app-no-drag ml-auto flex max-w-full flex-wrap items-center gap-1.5 empty:hidden">
          {right}
          <ShellActions />
        </div>
      </div>
      {bottom ? <div className="app-no-drag">{bottom}</div> : null}
    </header>
  );
}

interface HeaderProps {
  title?: ReactNode;
  subtitle?: string;
  right?: ReactNode;
  className?: string;
}

function ModuleHeader({ title, subtitle, right, className }: HeaderProps) {
  return (
    <div className={cn("flex min-w-0 items-center justify-between gap-2", className)}>
      <div className="min-w-0">
        <h2 className="tnum text-[13px] font-semibold text-ink">{title}</h2>
        {subtitle && <p className="tnum mt-0.5 text-xs text-muted [overflow-wrap:anywhere]">{subtitle}</p>}
      </div>
      {right && <div className="flex min-w-0 items-center gap-1.5 empty:hidden">{right}</div>}
    </div>
  );
}

export function BentoCard({
  "data-testid": testId,
  title,
  subtitle,
  right,
  compact = false,
  flex = false,
  className,
  children,
}: {
  "data-testid"?: string;
  compact?: boolean;
  flex?: boolean;
  children?: ReactNode;
} & HeaderProps) {
  const hasBody = children !== undefined && children !== null && children !== false;
  const hasHeader = Boolean(title || subtitle || right);

  return (
    <section
      data-testid={testId}
      className={cn(
        "bento-shadow flex flex-col rounded-[16px] border border-hairline bg-card",
        flex && "min-h-0 min-w-0 flex-1",
        compact ? "p-3" : "p-4",
        className,
      )}
    >
      {hasHeader ? (
        <ModuleHeader
          title={title ?? ""}
          subtitle={subtitle}
          right={right}
          className={hasBody ? (compact ? "mb-2.5" : "mb-3") : undefined}
        />
      ) : null}
      {children}
    </section>
  );
}

export function FormRow({
  label,
  hint,
  className,
  children,
}: {
  label: string;
  hint?: string;
  className?: string;
  children?: ReactNode;
}) {
  return (
    <div className={cn("flex flex-col gap-1.5 md:flex-row md:items-center md:gap-4", className)}>
      <div className="flex shrink-0 items-center gap-1 text-xs font-medium text-ink md:w-[128px]">
        {label}
        {hint && (
          <Tooltip content={hint}>
            <button
              type="button"
              aria-label={`${label}说明`}
              className="inline-flex size-5 items-center justify-center rounded text-muted hover:bg-sunken hover:text-ink"
            >
              <Icon name="info" size={13} />
            </button>
          </Tooltip>
        )}
      </div>
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  );
}

export function FlushPane({
  "data-testid": testId,
  className,
  children,
}: {
  "data-testid"?: string;
  className?: string;
  children?: ReactNode;
}) {
  return (
    <div
      data-testid={testId}
      className={cn(
        "bento-shadow flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-[16px] border border-hairline bg-card",
        className,
      )}
    >
      {children}
    </div>
  );
}

export function PaneHeader({ className, ...props }: HeaderProps) {
  return (
    <ModuleHeader
      {...props}
      className={cn("min-h-[44px] shrink-0 border-b border-divider bg-card-header px-3.5 py-2", className)}
    />
  );
}

export function InsetPillRow({
  "data-testid": testId,
  active = false,
  onClick,
  className,
  children,
}: {
  "data-testid"?: string;
  active?: boolean;
  onClick?: () => void;
  className?: string;
  children?: ReactNode;
}) {
  const interactive = Boolean(onClick);
  return (
    <div
      data-testid={testId}
      role={interactive ? "button" : undefined}
      aria-pressed={interactive ? active : undefined}
      tabIndex={interactive ? 0 : undefined}
      onClick={onClick}
      onKeyDown={
        interactive
          ? (e) => {
              if (
                e.target === e.currentTarget &&
                !e.nativeEvent.isComposing &&
                (e.key === "Enter" || e.key === " ")
              ) {
                e.preventDefault();
                onClick?.();
              }
            }
          : undefined
      }
      className={cn(
        "flex flex-col rounded-[12px] border px-3 py-2.5 transition-colors duration-150",
        active ? "border-accent-border bg-accent-soft" : "border-transparent bg-sunken",
        interactive && "cursor-pointer",
        interactive && !active && "hover:bg-sunken-hover",
        className,
      )}
    >
      {children}
    </div>
  );
}

export function EmptyNotice({
  title,
  subtitle,
  action,
  className,
}: {
  title: string;
  subtitle?: string;
  action?: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "tnum flex min-w-0 flex-col items-center justify-center gap-2 px-4 py-6 text-center",
        className,
      )}
    >
      <div className="text-[13px] font-medium text-ink">{title}</div>
      {subtitle && <div className="text-xs leading-relaxed text-muted">{subtitle}</div>}
      {action ? <div className="mt-0.5">{action}</div> : null}
    </div>
  );
}

export function toneVariant(tone?: string): BadgeVariant {
  switch (tone) {
    case "ok":
    case "ready":
    case "success":
    case "up":
      return "success";
    case "warn":
    case "warning":
    case "cooling":
    case "verify":
      return "warn";
    case "danger":
    case "error":
    case "bad":
    case "failed":
      return "danger";
    case "info":
    case "running":
    case "busy":
    case "accent":
      return "accent";
    default:
      return "neutral";
  }
}

export function StatusBadge({
  text,
  tone,
  dot = false,
  className,
}: {
  text?: string;
  tone?: string;
  dot?: boolean;
  className?: string;
}) {
  return <Badge text={text || "-"} variant={toneVariant(tone)} dot={dot} className={className} />;
}

export function PageSkeleton({ page }: { page: "rename" | "dedup" | "imageEdit" | "settings" }) {
  const card = "rounded-[16px] border border-hairline bg-card";
  if (page === "imageEdit") {
    return (
      <div className="batch-workspace" aria-busy="true" aria-label="正在加载批处理">
        <div className="batch-header app-drag-region" />
        <div className="batch-body" aria-hidden>
          <div className="batch-rail" />
          <div className="batch-inspector">
            <div className="flex flex-col gap-2">
              {Array.from({ length: 8 }, (_, i) => (
                <div key={i} className="h-11 rounded-[10px] bg-sunken" />
              ))}
            </div>
          </div>
        </div>
      </div>
    );
  }
  return (
    <div
      aria-busy="true"
      aria-label="正在加载"
      className="flex min-h-0 flex-1 flex-col gap-3 px-3 pt-2.5 pb-3"
    >
      <div className={cn(card, "app-floating-toolbar app-drag-region h-11 shrink-0")} />
      {page === "settings" ? (
        <div className="flex min-h-0 flex-1 gap-3">
          <div className={cn(card, "hidden w-[196px] shrink-0 min-[1120px]:block")} />
          <div className="flex flex-1 flex-col gap-3">
            <div className={cn(card, "h-[110px]")} />
            <div className={cn(card, "h-[220px]")} />
          </div>
        </div>
      ) : page === "dedup" ? (
        <>
          <div className={cn(card, "h-24 shrink-0")} />
          <div className={cn(card, "flex-1")} />
        </>
      ) : (
        <div className={cn(card, "flex min-h-0 flex-1 flex-col overflow-hidden")}>
          <div className="m-4 h-9 rounded-[10px] bg-sunken" />
          <div className="mt-8 h-8 bg-card-header" />
          <div className="mt-auto h-[53px] border-t border-divider" />
        </div>
      )}
    </div>
  );
}
