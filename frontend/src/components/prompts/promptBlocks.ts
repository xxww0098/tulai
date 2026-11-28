import type { BadgeVariant } from "@/components/ui";
import { Core, isMyGoRuntime } from "@/lib/ipc";
import { TAB_FISSION, TAB_GEN, TAB_WASH, type PromptsStateDTO } from "@/store";

export const KIND_OPTIONS = [
  { value: "生图", label: "生图" },
  { value: "洗图", label: "洗图" },
  { value: "裂变", label: "裂变" },
  { value: "通用", label: "通用" },
];

export const FILTER_KINDS = ["全部", "生图", "洗图", "裂变", "通用"] as const;

export type EditorViewMode = "edit" | "reader";

export interface PromptBlock {
  id: string;
  heading?: string;
  body: string;
}

export const DEFAULT_PROMPTS_STATE: PromptsStateDTO = {
  items: [],
  selectedId: "",
  selectedName: "",
  selectedKind: "生图",
  selectedText: "",
  selectedIsBln: false,
  filter: "",
  note: "",
  suffix: "",
  useSuffix: false,
};

export async function copyToClipboard(text: string): Promise<boolean> {
  if (!text) return false;
  if (isMyGoRuntime()) {
    try {
      await Core.copyText(text);
      return true;
    } catch {
      return false;
    }
  }
  try {
    if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Ignore clipboard fallback error
  }
  return false;
}

export function normalizeKindLabel(kindLbl?: string, kind?: string): string {
  const raw = (kindLbl || kind || "").trim();
  if (raw === "gen" || raw === "生图") return "生图";
  if (raw === "wash" || raw === "洗图") return "洗图";
  if (raw === "fission" || raw === "裂变") return "裂变";
  if (raw === "common" || raw === "通用") return "通用";
  return raw || "生图";
}

export function kindBadgeVariant(kindLabel: string): BadgeVariant {
  switch (kindLabel) {
    case "洗图":
      return "accent";
    case "裂变":
      return "warn";
    case "生图":
      return "success";
    default:
      return "neutral";
  }
}

export function kindIcon(kindLabel: string): string {
  switch (kindLabel) {
    case "洗图":
      return "wand-sparkles";
    case "裂变":
      return "layers";
    case "生图":
      return "sparkles";
    default:
      return "book-open";
  }
}

export function getTargetWorkbench(
  kindLabel: string,
): { tab: number; label: string; buttonText: string } {
  switch (kindLabel) {
    case "洗图":
      return { tab: TAB_WASH, label: "批量洗图", buttonText: "填入批量洗图" };
    case "裂变":
      return { tab: TAB_FISSION, label: "裂变图片", buttonText: "填入裂变图片" };
    default:
      return { tab: TAB_GEN, label: "自由生图", buttonText: "填入自由生图" };
  }
}

export function parsePromptBlocks(raw: string): PromptBlock[] {
  const normalized = raw.replace(/\r\n/g, "\n").trim();
  if (!normalized) return [];

  const hasBlankParagraphs = /\n\s*\n/.test(normalized);
  const chunks = hasBlankParagraphs
    ? normalized
        .split(/\n\s*\n/)
        .map((chunk) => chunk.trim())
        .filter(Boolean)
    : normalized
        .split("\n")
        .map((line) => line.trim())
        .filter(Boolean);

  return chunks.map((chunk, idx) => {
    const colonIdx = chunk.search(/[：:]/);
    if (colonIdx > 0 && colonIdx <= 12) {
      const candidate = chunk.slice(0, colonIdx).trim();
      const rest = chunk.slice(colonIdx + 1).trim();
      if (candidate && rest && !/[，。,.\s]/.test(candidate)) {
        return {
          id: `blk-${idx}`,
          heading: candidate,
          body: rest,
        };
      }
    }
    return {
      id: `blk-${idx}`,
      body: chunk,
    };
  });
}
