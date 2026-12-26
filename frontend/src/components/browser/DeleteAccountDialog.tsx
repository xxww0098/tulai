import { Button, Dialog } from "@/components/ui";
import { useEscapeHandler } from "@/lib/shortcuts";
import type { AccountLaneDTO, BrowserRowDTO } from "@/store";

export function DeleteAccountDialog({
  target,
  onClose,
  onConfirm,
}: {
  target: BrowserRowDTO | AccountLaneDTO;
  onClose: () => void;
  onConfirm: () => void;
}) {
  useEscapeHandler("browser-delete-dialog", true, onClose, 40);
  const active = "active" in target ? target.active : target.hasJob;
  const name = ("name" in target ? target.name : target.title) || `账号 #${target.id}`;
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title="删除账号"
      width={440}
      data-testid="browser-delete-dialog"
      footer={
        <>
          <Button text="取消" variant="ghost" onClick={onClose} />
          <Button
            data-testid="browser-delete-confirm-btn"
            text="确认删除"
            variant="danger"
            onClick={onConfirm}
          />
        </>
      }
    >
      <div className="space-y-2 text-[13px] leading-relaxed [overflow-wrap:anywhere]">
        <p>永久删除 {target.platform} 账号「{name}」并清理本地浏览器数据与登录状态？此操作无法撤销。</p>
        {(target.isRunning || active) && (
          <p className="text-status-warn">
            {active ? "该账号正在执行任务" : "该账号的浏览器正在运行"}，确认删除将立即停止窗口。
          </p>
        )}
      </div>
    </Dialog>
  );
}
