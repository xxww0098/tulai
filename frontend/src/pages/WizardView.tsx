import { useCallback } from "react";
import { Button, Dialog, Icon, Progress } from "@/components/ui";
import { normalizeInstallProgress } from "@/lib/browserRuntime";
import { cn } from "@/lib/cn";
import { PROVIDERS } from "@/lib/providers";
import { useEscapeHandler } from "@/lib/shortcuts";
import { closeWizardModal, runWizardAction, useWizard } from "@/store";

export function WizardView() {
  const st = useWizard();
  const progress = normalizeInstallProgress(st.runtimePercent);
  const handleClose = useCallback(() => {
    void closeWizardModal();
  }, []);
  useEscapeHandler("wizard-dialog", Boolean(st.on), handleClose, 40);

  const step = st.step || "platform";
  const install = step === "browser" && st.planNeedsDl && !st.runtimeBusy;
  const error = st.planBlocked && step === "browser" ? st.planBlocked : st.err;

  return (
    <Dialog
      open={Boolean(st.on)}
      onOpenChange={(open) => {
        if (!open) handleClose();
      }}
      title="快速配置"
      width={560}
      data-testid="wizard-dialog-surface"
      footer={
        <>
          {(step === "browser" || step === "account") && (
            <Button
              text="上一步"
              variant="ghost"
              className="mr-auto"
              onClick={() => void runWizardAction("back", "")}
            />
          )}
          {(step === "platform" || step === "browser") && (
            <Button text="跳过配置" variant="ghost" onClick={() => void runWizardAction("skip", "")} />
          )}
          {step === "platform" && (
            <Button
              text="下一步"
              variant="primary"
              onClick={() => void runWizardAction("nextPlatform", "")}
            />
          )}
          {step === "browser" &&
            (install ? (
              <Button
                text="下载 Chromium"
                icon="download"
                variant="primary"
                onClick={() => void runWizardAction("installBrowser", "")}
              />
            ) : (
              <Button
                text="下一步"
                variant="primary"
                disabled={!st.planCanNext || st.runtimeBusy}
                onClick={() => void runWizardAction("nextBrowser", "")}
              />
            ))}
          {step === "account" && (
            <>
              <Button
                text="刷新登录状态"
                variant="outline"
                onClick={() => void runWizardAction("recheck", "")}
              />
              <Button text="完成配置" variant="primary" onClick={handleClose} />
            </>
          )}
          {step === "done" && (
            <>
              <Button
                text="继续添加账号"
                variant="outline"
                onClick={() => void runWizardAction("addMore", "")}
              />
              <Button text="进入工作台" variant="primary" onClick={handleClose} />
            </>
          )}
        </>
      }
    >
      <div data-testid="wizard-dialog" className="flex min-w-0 flex-col gap-5">
        {st.steps.length > 0 && (
          <ol aria-label="配置步骤" className="flex items-center gap-3">
            {st.steps.map((item, index) => (
              <li
                key={item.id}
                aria-current={item.state === "current" ? "step" : undefined}
                className={cn(
                  "tnum flex items-center gap-1.5 text-xs font-medium",
                  item.state === "current" ? "text-accent" : "text-muted",
                )}
              >
                {item.state === "done" ? (
                  <Icon name="check" size={14} className="text-status-ok" />
                ) : (
                  <span>{index + 1}</span>
                )}
                <span>{item.title}</span>
              </li>
            ))}
          </ol>
        )}
        {step === "platform" && (
          <fieldset className="grid grid-cols-5 gap-2">
            <legend className="mb-3 text-[14px] font-semibold text-ink">默认出图平台</legend>
            {PROVIDERS.map(({ id, name, mark }) => (
              <label key={id} className="cursor-pointer">
                <input
                  type="radio"
                  name="wizard-platform"
                  className="peer sr-only"
                  checked={st.choice === name}
                  onChange={() => void runWizardAction("choose", name)}
                />
                <span className="flex flex-col items-center gap-2 rounded-[10px] bg-sunken py-3 text-xs font-medium text-ink hover:bg-sunken-hover peer-checked:bg-accent-soft peer-checked:text-accent peer-checked:ring-1 peer-checked:ring-accent peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-accent">
                  <img src={mark} alt="" draggable={false} className="size-6 object-contain" />
                  {name}
                </span>
              </label>
            ))}
          </fieldset>
        )}
        {step === "browser" && (
          <div className="flex flex-col gap-2">
            <h2 className="text-[14px] font-semibold">{st.planTitle || "准备内置浏览器"}</h2>
            {st.planDetail && st.planDetail !== error && (
              <p className="text-xs text-muted">{st.planDetail}</p>
            )}
            {st.runtimeBusy && (
              <>
                <div role="status" className="tnum flex justify-between gap-3 text-xs">
                  <span>{st.runtimeStatus || "正在下载"}</span>
                  {!progress.indeterminate && <span>{progress.labelPct}%</span>}
                </div>
                <Progress
                  aria-label="浏览器下载进度"
                  value={progress.fraction}
                  indeterminate={progress.indeterminate}
                />
              </>
            )}
          </div>
        )}
        {(step === "account" || step === "done") && (
          <div className="flex flex-col gap-2">
            <h2 className="text-[14px] font-semibold">
              {step === "done"
                ? "配置完成"
                : `登录 ${st.choice} 账号${st.accountName ? `（${st.accountName}）` : ""}`}
            </h2>
            {st.note && !error && <p className="text-xs text-muted">{st.note}</p>}
          </div>
        )}
        {error && (
          <p role="alert" className="text-xs text-status-danger">
            {error}
          </p>
        )}
      </div>
    </Dialog>
  );
}
