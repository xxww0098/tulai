import { PageToolbar } from "@/components/primitives";
import { Tabs } from "@/components/ui";
import { Rename, invokeIpc } from "@/lib/ipc";
import { RENAME_MODES } from "./renameHelpers";

export function RenameModeTabs({ mode, busy }: { mode: number; busy: boolean }) {
  return (
    <PageToolbar
      left={
        <Tabs
          aria-label="重命名模式"
          size="small"
          options={RENAME_MODES.map(({ value, label }) => ({
            value: String(value),
            label,
            "data-testid": `rename-mode-${value}`,
            disabled: busy,
          }))}
          value={String(mode)}
          onValueChange={(value) =>
            void invokeIpc(() => Rename.renameSetField("mode", value), { toastOnError: true })
          }
        />
      }
    />
  );
}
