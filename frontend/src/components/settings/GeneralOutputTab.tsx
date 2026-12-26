import { useEffect, useState } from "react";
import previewPhoto from "@/assets/teton-preview.webp";
import { DotMatrixImageBox } from "@/components/dotmatrix/DotMatrixImageBox";
import { BentoCard, FormRow } from "@/components/primitives";
import { Button, Checkbox, Icon, Tabs, Tooltip } from "@/components/ui";
import { cn } from "@/lib/cn";
import { LOADING_PATTERNS, type LoadingPatternId, type PatternSpec } from "@/lib/dotmatrix/config";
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
    <Tooltip content={spec.description} side="top">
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
          "flex min-w-0 cursor-pointer items-center gap-2.5 rounded-[10px] p-1.5 text-left text-xs font-medium transition-colors select-none",
          selected ? "bg-accent-soft text-accent" : "text-ink hover:bg-sunken",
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
          className="w-[68px] shrink-0"
          boxClassName="h-10 flex-none"
        />
        <span className="flex-1">{spec.label}</span>
        <Icon name="check" size={15} className={cn("mr-1", !selected && "invisible")} />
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
  onPickDir: (field: "outputPath") => void;
}) {
  return (
    <div key="settings-tab-0" className="flex flex-col gap-3">
      <BentoCard compact>
        <FormRow label="外观">
          <Tabs
            data-testid="settings-theme-tabs"
            aria-label="外观"
            variant="segmented"
            size="small"
            options={[
              { value: "light", label: "浅色模式" },
              { value: "dark", label: "深色模式" },
            ]}
            value={dark ? "dark" : "light"}
            onValueChange={(value) => void invokeIpc(() => toggleDarkMode(value === "dark"))}
          />
        </FormRow>
      </BentoCard>

      <BentoCard compact title="图片输出">
        <div className="flex flex-col gap-3">
          <FormRow label="保存到">
            <div className="flex items-center gap-2">
              <SyncedSettingInput
                field="outputPath"
                serverValue={st.outputPath || ""}
                syncKey="outputPath"
                onCommit={commitSetting}
                registerFlush={registerFlush}
                placeholder={st.resolvedOutput || "默认保存到输出结果文件夹"}
                aria-label="保存到"
                className="flex-1"
              />
              <Button text="选择文件夹" variant="outline" onClick={() => onPickDir("outputPath")} />
            </div>
          </FormRow>

          <FormRow label="自动编号">
            <div className="flex flex-wrap items-center gap-4">
              <Checkbox
                label="自由生图"
                checked={Boolean(st.genAutoNumber)}
                onCheckedChange={(checked) => commitSetting("genAutoNumber", checked ? "true" : "false")}
              />
              <Checkbox
                label="批量洗图"
                checked={Boolean(st.washAutoNumber)}
                onCheckedChange={(checked) => commitSetting("washAutoNumber", checked ? "true" : "false")}
              />
            </div>
          </FormRow>

          {st.genAutoNumber || st.washAutoNumber ? (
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
          ) : null}
        </div>
      </BentoCard>

      <BentoCard compact data-testid="settings-dotmatrix-card" title="等待出图时的点阵效果">
        <div role="radiogroup" aria-label="生图默认点阵效果" className="grid grid-cols-3 gap-x-3 gap-y-1">
          {LOADING_PATTERNS.map((spec, idx) => (
            <SettingsDotMatrixOptionCard
              key={spec.id}
              spec={spec}
              selected={spec.id === activeDotEffect.id}
              onSelect={() => onSelectDotMatrixEffect(spec.id)}
              onKeyDown={(e) => {
                if (e.nativeEvent.isComposing) return;
                const total = LOADING_PATTERNS.length;
                const step = { ArrowRight: 1, ArrowDown: 3, ArrowLeft: -1, ArrowUp: -3 }[e.key];
                if (!step) return;
                e.preventDefault();
                const next = (idx + step + total) % total;
                e.currentTarget.parentElement
                  ?.querySelectorAll<HTMLButtonElement>('[role="radio"]')
                  [next]?.focus();
                onSelectDotMatrixEffect(LOADING_PATTERNS[next].id);
              }}
            />
          ))}
        </div>
      </BentoCard>
    </div>
  );
}
