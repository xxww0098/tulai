import { useEffect } from "react";
import { Input, type InputProps } from "@/components/ui";
import { cn } from "@/lib/cn";
import { useSyncedDraft } from "@/lib/useSyncedDraft";
import type { SettingsStateDTO } from "@/store";

export const SETTINGS_TABS = [
  { value: "0", label: "常规与输出", icon: "folder" },
  { value: "1", label: "账号与任务", icon: "sliders-horizontal" },
  { value: "2", label: "浏览器与网络", icon: "globe" },
  { value: "3", label: "关于与更新", icon: "refresh-cw" },
] as const;

export const DEFAULT_SETTINGS_STATE: SettingsStateDTO = {
  tab: 0,
  outputPath: "",
  resolvedOutput: "",
  genAutoNumber: false,
  washAutoNumber: false,
  numPrefix: "",
  numStart: 1,
  numWidth: 3,
  dlDir: "",
  resolvedDlDir: "",
  downloadConc: 4,
  downloadRetries: 1,
  downloadRateKb: 0,
  removeWatermark: false,
  autoDeleteHistory: false,
  concurrencyAuto: false,
  concurrencyMax: 2,
  concurrencyAutoQianwen: false,
  concurrencyMaxQianwen: 2,
  concurrencyAutoQwenIntl: false,
  concurrencyMaxQwenIntl: 2,
  concurrencyAutoGemini: false,
  concurrencyMaxGemini: 2,
  concurrencyAutoJimeng: false,
  concurrencyMaxJimeng: 2,
  sendStrategy: "顺序循环",
  retryCount: 0,
  sendWait: 0,
  dailyCapDoubao: 0,
  dailyCapQianwen: 0,
  dailyCapQwenIntl: 100,
  dailyCapGemini: 100,
  dailyCapJimeng: 100,
  waitBefore: 0,
  waitResult: true,
  waitResultSeconds: 60,
  taskSwitch: false,
  switchCount: 1,
  startBrowserIdx: 1,
  taskBrowserVisible: false,
  riskyWords: "",
  proxyCustom: false,
  proxyUrl: "",
  captchaEnabled: false,
  captchaBackend: "free",
  customUrl: "",
  customKey: "",
  customModel: "",
  ikunocrKey: "",
  kernelAutoUpdate: false,
  autoCheck: true,
  updateMirror: "",
  version: "",
  updateBusy: false,
  updateErr: "",
  updateNotice: "",
  dotMatrixEffect: "grain",
};

export type FlushRegistrar = (fn: () => void) => () => void;

export function SyncedSettingInput({
  field,
  serverValue,
  syncKey,
  onCommit,
  registerFlush,
  numeric = false,
  className,
  ...rest
}: {
  field: string;
  serverValue: string;
  syncKey: string | number;
  onCommit: (field: string, value: string) => void;
  registerFlush: FlushRegistrar;
  numeric?: boolean;
} & Omit<InputProps, "value" | "onChange" | "onBlur" | "onCompositionStart" | "onCompositionEnd">) {
  const draft = useSyncedDraft(
    serverValue,
    syncKey,
    (next) => onCommit(field, next),
    { debounceMs: 110 },
  );

  useEffect(() => registerFlush(draft.flush), [registerFlush, draft.flush]);

  return (
    <Input
      value={draft.value}
      onChange={(e) => draft.onChange(e.target.value)}
      onCompositionStart={draft.onCompositionStart}
      onCompositionEnd={(e) => draft.onCompositionEnd(e.currentTarget.value)}
      onBlur={draft.onBlur}
      inputMode={numeric ? "numeric" : rest.inputMode}
      className={cn(numeric && "tnum", className)}
      {...rest}
    />
  );
}
