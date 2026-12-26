import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { Check, Palette } from "lucide-react";
import { Slider } from "@/components/ui";
import { cn } from "@/lib/cn";
import { COLORS, EMPTY_TOOLS, type SliderField } from "@/lib/batch";
import { ImageEdit, invokeIpc } from "@/lib/ipc";
import { useSyncedDraft } from "@/lib/useSyncedDraft";
import type { BatchTools, ImageEditStateDTO } from "@/mygo";
import { refreshImageEdit } from "@/store";
import type { LiveAdjustValues } from "./ImageEditStage";

export const editRefresh = { after: refreshImageEdit, toastOnError: true };

type Mutation = (current: BatchTools) => BatchTools;
export type ChangeTools = (change: Mutation, group?: string) => void;

export interface PanelProps {
  st: ImageEditStateDTO;
  tools: BatchTools;
  change: ChangeTools;
  setField: (key: string, value: string) => void;
}

export interface LiveProps {
  liveAdjust: LiveAdjustValues;
  onAdjustLive: (key: SliderField, value: number) => void;
  onAdjustCommit: (key: SliderField, value: number) => void;
}

// Keep one optimistic copy across panels. During a drag only the newest unsent
// value is needed. Always flush before history, recipes and saving.
export function useToolDraft(snapshot: BatchTools = EMPTY_TOOLS) {
  const [draft, setDraft] = useState<BatchTools | null>(null);
  const current = useRef<BatchTools | null>(null);
  const next = useRef<{ tools: BatchTools; group: string } | null>(null);
  const pending = useRef<Promise<void> | null>(null);
  const flush = useCallback(() => {
    if (pending.current) return pending.current;
    if (!next.current) return;
    const send = async () => {
      while (next.current) {
        const { tools, group } = next.current;
        next.current = null;
        await invokeIpc(() => ImageEdit.editSetTools(tools, group), editRefresh);
      }
      pending.current = null;
      current.current = null;
      setDraft(null);
    };
    pending.current = send();
    return pending.current;
  }, []);
  const change = useCallback<ChangeTools>(
    (mutation, group = "") => {
      const tools = mutation(current.current ?? snapshot);
      current.current = tools;
      setDraft(tools);
      next.current = { tools, group };
      void flush();
    },
    [snapshot, flush],
  );
  return { tools: draft ?? snapshot, change, flush };
}

export function Segment({
  values,
  selected,
  onChange,
  variant = "segments",
}: {
  values: readonly string[];
  selected: number;
  onChange: (index: number) => void;
  variant?: "segments" | "tabs" | "grid";
}) {
  return (
    <div className={"batch-" + variant}>
      {values.map((value, i) => (
        <button key={value} type="button" aria-pressed={i === selected} onClick={() => onChange(i)}>
          {value}
        </button>
      ))}
    </div>
  );
}

export function Field({
  value,
  id,
  label,
  onCommit,
  placeholder,
  numeric,
  maxLength,
  testId,
}: {
  value: string;
  id: string;
  label: string;
  onCommit: (next: string) => void;
  placeholder?: string;
  numeric?: boolean;
  maxLength?: number;
  testId?: string;
}) {
  const draft = useSyncedDraft(value, id, onCommit);
  return (
    <input
      className={cn("batch-input", numeric && "tnum")}
      aria-label={label}
      placeholder={placeholder ?? label}
      value={draft.value}
      maxLength={maxLength}
      data-testid={testId}
      inputMode={numeric ? "numeric" : "text"}
      onChange={(e) =>
        draft.onChange(numeric ? e.currentTarget.value.replace(/\D/g, "") : e.currentTarget.value)
      }
      onCompositionStart={draft.onCompositionStart}
      onCompositionEnd={(e) => draft.onCompositionEnd(e.currentTarget.value)}
      onBlur={draft.onBlur}
      onKeyDown={(e) => {
        if (e.key === "Enter" && !e.nativeEvent.isComposing) e.currentTarget.blur();
      }}
    />
  );
}

export function Toggle({
  label,
  checked,
  onChange,
  testId,
}: {
  label: string;
  checked: boolean;
  onChange: (on: boolean) => void;
  testId?: string;
}) {
  return (
    <label className="batch-row cursor-pointer">
      {label}
      <button
        className="batch-switch"
        role="switch"
        data-testid={testId}
        type="button"
        aria-label={label}
        aria-checked={checked}
        onClick={() => onChange(!checked)}
      >
        <span />
      </button>
    </label>
  );
}

export function Adjustment({
  label,
  field,
  value,
  min = -100,
  max = 100,
  step = 1,
  onChange,
  onLive,
  compact,
  reset = 0,
}: {
  label: string;
  field: string;
  value: number;
  min?: number;
  max?: number;
  step?: number;
  reset?: number;
  onChange: (n: number) => void;
  onLive?: (n: number) => void;
  compact?: boolean;
}) {
  const [live, setLive] = useState<number | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const commit = (n: number) => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    setLive(null);
    onChange(Math.min(max, Math.max(min, n)));
  };
  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );
  const shown = live ?? value;
  const slider = (
    <Slider
      data-testid={"edit-slider-" + field}
      aria-label={label}
      min={min}
      max={max}
      value={shown}
      step={step}
      onValueChange={(n) => {
        if (onLive) {
          onLive(n);
          return;
        }
        setLive(n);
        if (timer.current) clearTimeout(timer.current);
        timer.current = setTimeout(() => {
          timer.current = null;
          onChange(n);
        }, 100);
      }}
      onValueCommit={commit}
    />
  );
  const number = (
    <Field
      label={label + "数值"}
      value={String(shown)}
      id={field}
      onCommit={(s) => {
        if (s.trim() !== "" && Number.isFinite(+s)) commit(Math.round(+s / step) * step);
      }}
    />
  );
  return (
    <div
      className={cn("batch-adjust tnum", compact && "batch-adjust-inline")}
      onDoubleClick={(e) => {
        if (!(e.target instanceof HTMLInputElement)) commit(reset);
      }}
    >
      <div className="batch-row">
        <div className="batch-adjust-label">
          {compact && slider}
          <span>{label}</span>
        </div>
        {number}
      </div>
      {!compact && slider}
    </div>
  );
}

export function Colors({
  value,
  onChange,
  transparent = false,
  children,
  label = "颜色",
}: {
  value?: string;
  onChange: (color: string) => void;
  transparent?: boolean;
  children?: ReactNode;
  label?: string;
}) {
  return (
    <div className="batch-colors">
      {transparent && (
        <button
          className="batch-checker"
          aria-label="透明背景"
          aria-pressed={value === "transparent"}
          onClick={() => onChange("transparent")}
        />
      )}
      {COLORS.map((color) => (
        <button
          key={color}
          title={color}
          aria-label={label + color}
          aria-pressed={value === color}
          style={{ backgroundColor: color }}
          onClick={() => onChange(color)}
        >
          {value === color && <Check size={14} />}
        </button>
      ))}
      <label title={"自定义" + label}>
        <Palette size={17} />
        <input
          type="color"
          aria-label={"自定义" + label}
          value={value?.startsWith("#") ? value : COLORS[0]}
          onChange={(e) => onChange(e.currentTarget.value)}
        />
      </label>
      {children}
    </div>
  );
}
