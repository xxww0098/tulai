// Brand marks from @lobehub/icons (MIT).
import doubaoMark from "@/assets/providers/doubao-avatar.png";
import geminiMark from "@/assets/providers/gemini-color.svg";
import jimengMark from "@/assets/providers/jimeng-color.svg";
import qwenMark from "@/assets/providers/qwen-color.svg";
import qwenIntlMark from "@/assets/providers/qwen-intl-color.svg";
import type { PlatformNavDTO, ProviderSettingDTO, WorkbenchStateDTO } from "@/mygo";

import { DEFAULT_DAILY_CAP, MIN_CONCURRENCY_MAX, PROVIDER_CATALOG } from "./providerCatalog.generated";

type CatalogEntry = (typeof PROVIDER_CATALOG)[number];
export type ProviderId = CatalogEntry["id"];
export type ProviderName = CatalogEntry["name"];

interface ProviderPresentation {
  readonly mark: string;
  readonly dailyCapHint?: string;
}

export type ProviderMeta = CatalogEntry & ProviderPresentation & { readonly dailyCapLabel: string };

const presentation: Record<ProviderId, ProviderPresentation> = {
  doubao: { mark: doubaoMark, dailyCapHint: "免费动态限额" },
  qianwen: { mark: qwenMark, dailyCapHint: "免费 40 积分/周期" },
  qwen_intl: { mark: qwenIntlMark },
  gemini: { mark: geminiMark },
  jimeng: { mark: jimengMark, dailyCapHint: "单批≤6张" },
};

export const PROVIDERS: readonly ProviderMeta[] = PROVIDER_CATALOG.map((entry) => ({
  ...entry,
  ...presentation[entry.id],
  dailyCapLabel: `${entry.name}单日上限`,
}));

export const DEFAULT_PROVIDER: ProviderMeta = PROVIDERS[0];

export const PROVIDER_NAMES: readonly ProviderName[] = PROVIDERS.map((p) => p.name);

export const PROVIDER_OPTIONS: { value: ProviderName; label: ProviderName }[] =
  PROVIDERS.map((p) => ({ value: p.name, label: p.name }));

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
  return findProvider(idOrName)?.mark;
}

export function isQuotaTrackedPlatform(idOrName?: string | null): boolean {
  return findProvider(idOrName)?.quotaTracked ?? false;
}

function defaultProviderSetting(provider?: ProviderMeta): ProviderSettingDTO {
  return {
    concurrencyAuto: true,
    concurrencyMax: MIN_CONCURRENCY_MAX,
    dailyCap: provider?.defaultDailyCap ?? DEFAULT_DAILY_CAP,
  };
}

export function buildDefaultProviderSettings(
  overrides: Partial<Record<ProviderId, Partial<ProviderSettingDTO>>> = {},
): Record<string, ProviderSettingDTO> {
  return Object.fromEntries(
    PROVIDERS.map((p) => [
      p.id,
      {
        ...defaultProviderSetting(p),
        ...overrides[p.id],
      },
    ]),
  );
}

export function getProviderSetting(
  providers: Record<string, ProviderSettingDTO> | undefined,
  idOrName?: string | null,
): ProviderSettingDTO {
  const key = idOrName ?? DEFAULT_PROVIDER.id;
  const provider = findProvider(key);
  const id = provider?.id ?? key;
  if (providers && Object.hasOwn(providers, id) && providers[id]) return providers[id];
  return defaultProviderSetting(provider);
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
