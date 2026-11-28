// Brand marks from @lobehub/icons (MIT).
import doubaoMark from "@/assets/providers/doubao-avatar.png";
import geminiMark from "@/assets/providers/gemini-color.svg";
import jimengMark from "@/assets/providers/jimeng-color.svg";
import qwenMark from "@/assets/providers/qwen-color.svg";
import qwenIntlMark from "@/assets/providers/qwen-intl-color.svg";
import type { PlatformNavDTO, ProviderSettingDTO, WorkbenchStateDTO } from "@/mygo";

export type ProviderId = "doubao" | "qianwen" | "qwen_intl" | "gemini" | "jimeng";
export type ProviderName = "豆包" | "千问" | "千问国际" | "Gemini" | "即梦";

export interface ProviderMeta {
  readonly id: ProviderId;
  readonly name: ProviderName;
  readonly mark: string;
  readonly quotaTracked: boolean;
  readonly dailyCapLabel: string;
  readonly dailyCapHint?: string;
}

/**
 * Canonical ordered provider metadata (Frontend Provider SSOT).
 * Order matches backend `internal/provider` and `PRODUCT.md`.
 */
export const PROVIDERS: readonly ProviderMeta[] = [
  {
    id: "doubao",
    name: "豆包",
    mark: doubaoMark,
    quotaTracked: true,
    dailyCapLabel: "豆包单日上限",
    dailyCapHint: "免费动态限额",
  },
  {
    id: "qianwen",
    name: "千问",
    mark: qwenMark,
    quotaTracked: true,
    dailyCapLabel: "千问单日上限",
    dailyCapHint: "免费 40 积分/周期",
  },
  {
    id: "qwen_intl",
    name: "千问国际",
    mark: qwenIntlMark,
    quotaTracked: false,
    dailyCapLabel: "千问国际单日上限",
  },
  {
    id: "gemini",
    name: "Gemini",
    mark: geminiMark,
    quotaTracked: true,
    dailyCapLabel: "Gemini单日上限",
  },
  {
    id: "jimeng",
    name: "即梦",
    mark: jimengMark,
    quotaTracked: true,
    dailyCapLabel: "即梦单日上限",
    dailyCapHint: "单批≤6张",
  },
] as const;

export const DEFAULT_PROVIDER: ProviderMeta = PROVIDERS[0];

export const PROVIDER_NAMES: readonly ProviderName[] = PROVIDERS.map((p) => p.name);

export const PROVIDER_OPTIONS: { value: ProviderName; label: ProviderName }[] =
  PROVIDERS.map((p) => ({ value: p.name, label: p.name }));

export const PROVIDER_MARKS: Record<string, string> = Object.fromEntries(
  PROVIDERS.flatMap((p) => [
    [p.id, p.mark],
    [p.name, p.mark],
  ]),
);

export const DEFAULT_PLATFORMS: PlatformNavDTO[] = PROVIDERS.map((p) => ({
  id: p.id,
  name: p.name,
  ready: 0,
  busy: 0,
  total: 0,
}));

const BY_ID_OR_NAME = new Map<string, ProviderMeta>(
  PROVIDERS.flatMap((p) => [
    [p.id, p],
    [p.name, p],
  ]),
);

export function findProvider(idOrName?: string | null): ProviderMeta | undefined {
  if (!idOrName) return undefined;
  return BY_ID_OR_NAME.get(idOrName);
}

export function getProviderMeta(idOrName?: string | null): ProviderMeta {
  return findProvider(idOrName) ?? DEFAULT_PROVIDER;
}

export function resolveProviderName(idOrName?: string | null): ProviderName {
  return getProviderMeta(idOrName).name;
}

export function getProviderMark(idOrName?: string | null): string | undefined {
  if (!idOrName) return undefined;
  return PROVIDER_MARKS[idOrName];
}

export function isQuotaTrackedPlatform(idOrName?: string | null): boolean {
  return findProvider(idOrName)?.quotaTracked ?? false;
}

export const DEFAULT_PROVIDER_SETTING: ProviderSettingDTO = {
  concurrencyAuto: true,
  concurrencyMax: 2,
  dailyCap: 100,
};

export function buildDefaultProviderSettings(
  overrides: Partial<Record<ProviderId, Partial<ProviderSettingDTO>>> = {},
): Record<string, ProviderSettingDTO> {
  return Object.fromEntries(
    PROVIDERS.map((p) => [
      p.id,
      {
        ...DEFAULT_PROVIDER_SETTING,
        ...(p.id === "doubao" ? { dailyCap: 0 } : undefined),
        ...overrides[p.id],
      },
    ]),
  );
}

export function getProviderSetting(
  providers: Record<string, ProviderSettingDTO> | undefined,
  idOrName?: string | null,
): ProviderSettingDTO {
  const id = findProvider(idOrName)?.id ?? idOrName ?? DEFAULT_PROVIDER.id;
  return providers?.[id] ?? DEFAULT_PROVIDER_SETTING;
}

export function resolveWorkbenchPlatform(
  wb?: Pick<WorkbenchStateDTO, "platform" | "enabledProviders"> | null,
): ProviderName {
  const byPlatform = findProvider(wb?.platform);
  if (byPlatform) return byPlatform.name;
  for (let i = PROVIDERS.length - 1; i >= 0; i--) {
    const p = PROVIDERS[i];
    if (wb?.enabledProviders?.[p.id]) return p.name;
  }
  return DEFAULT_PROVIDER.name;
}
