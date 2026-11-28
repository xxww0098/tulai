import { useEffect, useState } from "react";
import previewPhoto from "@/assets/teton-preview.webp";
import { DotMatrixImageBox } from "@/components/dotmatrix/DotMatrixImageBox";
import { BentoCard, FormRow, InsetPillRow, OutlineBadge } from "@/components/primitives";
import { Badge, Button, Checkbox, Tabs, Tooltip } from "@/components/ui";
import { cn } from "@/lib/cn";
import {
  LOADING_PATTERNS,
  type LoadingPatternId,
  type PatternSpec,
} from "@/lib/dotmatrix/config";
import { invokeIpc } from "@/lib/ipc";
import { toggleDarkMode, type SettingsStateDTO } from "@/store";
import { SyncedSettingInput, type FlushRegistrar } from "./SyncedSettingInput";

function SettingsDotMatrixOptionCard({
  spec,
  selected,
  onSelect,
  onKeyDown,
}: {
  spec: PatternSpec;
  selected: boolean;
  onSelect: () => void;
  onKeyDown: (e: React.KeyboardEvent<HTMLButtonElement>) => void;
}) {
  const [phase, setPhase] = useState<"waiting" | "revealing" | "shown">("waiting");

  useEffect(() => {
    if (phase === "revealing") return;
    if (phase === "shown") {
      const motion = window.matchMedia?.("(prefers-reduced-motion: reduce)");
      if (motion?.matches) {
        const resume = () => setPhase("waiting");
        motion.addEventListener("change", resume);
        return () => motion.removeEventListener("change", resume);
      }
    }
    const timer = window.setTimeout(
      () => setPhase(phase === "waiting" ? "revealing" : "waiting"),
      phase === "waiting" ? 900 + spec.index * 100 : 1400,
    );
    return () => window.clearTimeout(timer);
  }, [phase, spec.index]);

  return (
    <Tooltip content={`${spec.label} · ${spec.description}`} side="top">
      <button
        type="button"
        role="radio"
        aria-checked={selected}
        aria-label={spec.label}
        tabIndex={selected ? 0 : -1}
        data-testid={`settings-dotmatrix-option-${spec.id}`}
        onClick={onSelect}
        onKeyDown={onKeyDown}
        className={cn(
          "group flex cursor-pointer flex-col gap-1.5 rounded-[12px] border p-1.5 text-left transition-colors duration-150 select-none",
          selected
            ? "border-accent bg-accent-soft"
            : "border-hairline bg-sunken hover:border-strong hover:bg-sunken-hover",
        )}
      >
        <DotMatrixImageBox
          preview
          patternOverride={spec.id}
          revealOverride={spec.pairedReveal}
          src={phase === "waiting" ? "" : previewPhoto}
          alt="雪山与河谷"
          forceReveal
          onSettled={() => setPhase("shown")}
          cornerRadius={8}
          fit="cover"
          className="w-full"
          boxClassName="h-[clamp(96px,9vw,148px)] flex-none border border-hairline/75 dark:border-darkroom-border"
        />
        <div className="flex items-center justify-between gap-1.5 px-1 pb-0.5">
          <span
            className={cn(
              "truncate text-xs font-semibold",
              selected ? "text-accent" : "text-ink",
            )}
          >
            {spec.label}
          </span>
          {selected ? (
            <Badge text="默认" variant="accent" />
          ) : (
            <span className="size-3.5 shrink-0 rounded-full border border-strong/70 transition-colors group-hover:border-accent/60" />
          )}
        </div>
      </button>
    </Tooltip>
  );
}

export function GeneralOutputTab({
  st,
  dark,
  activeDotEffect,
  onSelectDotMatrixEffect,
  commitSetting,
  registerFlush,
  onPickDir,
}: {
  st: SettingsStateDTO;
  dark: boolean;
  activeDotEffect: PatternSpec;
  onSelectDotMatrixEffect: (effectId: LoadingPatternId) => void;
  commitSetting: (field: string, value: string) => void;
  registerFlush: FlushRegistrar;
  onPickDir: (field: "outputPath" | "dlDir") => void;
}) {
  return (
    <div key="settings-tab-0" className="animate-tulai-panel-in flex flex-col gap-3">
      <BentoCard
        compact
        icon="sparkles"
        title="界面外观"
        subtitle="浅色 / 深色主题与工作台视觉风格"
      >
        <InsetPillRow>
          <FormRow label="主题模式" hint="即时切换浅色与深色工作台">
            <Tabs
              data-testid="settings-theme-tabs"
              variant="segmented"
              size="small"
              options={[
                { value: "light", label: "浅色模式" },
                { value: "dark", label: "深色模式" },
              ]}
              value={dark ? "dark" : "light"}
              onValueChange={(value) =>
                void invokeIpc(() => toggleDarkMode(value === "dark"))
              }
            />
          </FormRow>
        </InsetPillRow>
      </BentoCard>

      <BentoCard
        compact
        data-testid="settings-dotmatrix-card"
        icon="layout-grid"
        title="生图点阵效果"
        subtitle="点击卡片预览并切换出图等待时的点阵效果"
        right={
          <OutlineBadge
            data-testid="settings-dotmatrix-active-badge"
            text={`默认：${activeDotEffect.label}`}
          />
        }
      >
        <div
          role="radiogroup"
          aria-label="生图默认点阵效果"
          className="grid grid-cols-1 gap-2 sm:grid-cols-3"
        >
          {LOADING_PATTERNS.map((spec, idx) => (
            <SettingsDotMatrixOptionCard
              key={spec.id}
              spec={spec}
              selected={spec.id === activeDotEffect.id}
              onSelect={() => onSelectDotMatrixEffect(spec.id)}
              onKeyDown={(e) => {
                const total = LOADING_PATTERNS.length;
                const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
                if (!step) return;
                e.preventDefault();
                const next = (idx + step + total) % total;
                e.currentTarget.parentElement?.querySelectorAll<HTMLButtonElement>('[role="radio"]')[next]?.focus();
                onSelectDotMatrixEffect(LOADING_PATTERNS[next].id);
              }}
            />
          ))}
        </div>
      </BentoCard>

      <BentoCard
        compact
        icon="folder"
        title="输出目录与命名序号"
        subtitle={st.resolvedOutput || "控制生成与洗图结果保存位置与编号规范"}
      >
        <div className="flex flex-col gap-2">
          <InsetPillRow>
            <FormRow label="图片输出目录">
              <div className="flex items-center gap-2">
                <SyncedSettingInput
                  field="outputPath"
                  serverValue={st.outputPath || ""}
                  syncKey="outputPath"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  placeholder="留空使用默认「输出结果」文件夹"
                  aria-label="图片输出目录"
                  className="flex-1"
                />
                <Button
                  text="浏览"
                  size="small"
                  variant="outline"
                  onClick={() => onPickDir("outputPath")}
                />
              </div>
            </FormRow>
          </InsetPillRow>

          <InsetPillRow>
            <FormRow label="自动编号开关">
              <div className="flex flex-wrap items-center gap-4">
                <Checkbox
                  label="自由生图自动编号"
                  checked={Boolean(st.genAutoNumber)}
                  onCheckedChange={(checked) =>
                    commitSetting("genAutoNumber", checked ? "true" : "false")
                  }
                />
                <Checkbox
                  label="批量洗图自动编号"
                  checked={Boolean(st.washAutoNumber)}
                  onCheckedChange={(checked) =>
                    commitSetting("washAutoNumber", checked ? "true" : "false")
                  }
                />
              </div>
            </FormRow>
          </InsetPillRow>

          <InsetPillRow>
            <FormRow label="编号格式">
              <div className="flex flex-wrap items-center gap-2">
                <SyncedSettingInput
                  field="numPrefix"
                  serverValue={st.numPrefix || ""}
                  syncKey="numPrefix"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  placeholder="前缀"
                  aria-label="编号前缀"
                  className="w-[150px]"
                />
                <span className="text-xs text-muted">起始</span>
                <SyncedSettingInput
                  field="numStart"
                  serverValue={String(st.numStart)}
                  syncKey="numStart"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  numeric
                  aria-label="编号起始"
                  className="w-[74px]"
                />
                <span className="text-xs text-muted">位数</span>
                <SyncedSettingInput
                  field="numWidth"
                  serverValue={String(st.numWidth)}
                  syncKey="numWidth"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  numeric
                  aria-label="编号位数"
                  className="w-[74px]"
                />
              </div>
            </FormRow>
          </InsetPillRow>
        </div>
      </BentoCard>

      <BentoCard
        compact
        icon="download"
        title="网页下载默认参数"
        subtitle={st.resolvedDlDir || "控制网页抓图与表格批量下载默认策略"}
      >
        <div className="flex flex-col gap-2">
          <InsetPillRow>
            <FormRow label="下载保存目录">
              <div className="flex items-center gap-2">
                <SyncedSettingInput
                  field="dlDir"
                  serverValue={st.dlDir || ""}
                  syncKey="dlDir"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  placeholder="留空则使用默认下载目录"
                  aria-label="下载保存目录"
                  className="flex-1"
                />
                <Button
                  text="浏览"
                  size="small"
                  variant="outline"
                  onClick={() => onPickDir("dlDir")}
                />
              </div>
            </FormRow>
          </InsetPillRow>

          <InsetPillRow>
            <FormRow label="速率与重试">
              <div className="flex flex-wrap items-center gap-2.5">
                <span className="text-xs text-muted">同时下载</span>
                <SyncedSettingInput
                  field="downloadConc"
                  serverValue={String(st.downloadConc)}
                  syncKey="downloadConc"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  numeric
                  aria-label="下载并发"
                  className="w-[68px]"
                />
                <span className="text-xs text-muted">失败重试</span>
                <SyncedSettingInput
                  field="downloadRetries"
                  serverValue={String(st.downloadRetries)}
                  syncKey="downloadRetries"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  numeric
                  aria-label="下载重试"
                  className="w-[68px]"
                />
                <span className="text-xs text-muted">限速(KB/s, 0不限)</span>
                <SyncedSettingInput
                  field="downloadRateKb"
                  serverValue={String(st.downloadRateKb)}
                  syncKey="downloadRateKb"
                  onCommit={commitSetting}
                  registerFlush={registerFlush}
                  numeric
                  aria-label="下载限速"
                  className="w-[82px]"
                />
              </div>
            </FormRow>
          </InsetPillRow>
        </div>
      </BentoCard>
    </div>
  );
}
