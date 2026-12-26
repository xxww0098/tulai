import { cn } from "@/lib/cn";
import {
  getLastWorkbenchTab,
  goTab,
  isWorkbenchTab,
  useShell,
} from "@/store";
import { clearHoverPreview } from "./HoverPreview";

/**
 * Shared right side of utility-page floating toolbars:
 * - Renders the running-task badge when a batch job is active off-workbench.
 * (Strictly omits running badge on Workbench per design contract.)
 */
export function ShellActions({ className }: { className?: string }) {
  const s = useShell();
  const onWorkbench = isWorkbenchTab(s.tab);

  if (onWorkbench || !s.running) {
    return null;
  }

  return (
    <div className={cn("flex min-w-0 items-center gap-2", className)}>
      <button
        type="button"
        data-testid="topbar-running-badge"
        onClick={() => {
          clearHoverPreview();
          void goTab(getLastWorkbenchTab());
        }}
        title={s.progText || undefined}
        className="tnum max-w-full truncate cursor-pointer items-center gap-1.5 rounded-[8px] bg-accent-soft px-2.5 py-1 text-xs font-medium text-accent transition-colors hover:bg-accent-border/40"
        aria-label={`查看运行中的任务 ${s.progText || Math.round(s.progress * 100) + "%"}`}
      >
        {s.progText || `${Math.round(s.progress * 100)}%`}
      </button>
    </div>
  );
}
