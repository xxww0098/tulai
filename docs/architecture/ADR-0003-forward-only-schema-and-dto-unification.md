# ADR-0003: Forward-Only Canonical Schema, Storage Keys, and Provider DTO Unification

- **Status:** Accepted
- **Date:** 2026-11-28
- **Scope:** `internal/fingerprint`, `internal/provider`, `internal/store`, `internal/ui`, `cmd/tulai`, and `frontend/src/`.
- **Related:** [ADR-0002-ssot-and-enforceable-guards.md](ADR-0002-ssot-and-enforceable-guards.md), [ARCHITECTURE_MAP.md](ARCHITECTURE_MAP.md), [GOVERNANCE_PROGRESS.md](GOVERNANCE_PROGRESS.md)

---

## Context

By Wave 5B, Tulai had consolidated provider metadata (`internal/provider` and `frontend/src/lib/providers.ts`) and enforceable architecture checks, while retaining three categories of backward-compatibility shims:

1. **Fingerprint aliases & marker fallback:** `FingerprintVersion` and `FingerprintEndpoint` aliases alongside `Version`/`Endpoint`, plus `browser-path` legacy fallback during installs.
2. **Legacy SQLite migrations & per-provider key special-casing:** `internal/store` maintained incremental `migrateBrowsers` / `migrateSessions` patches, `legacyDefaultName` / `nextPlatformName` rewrites, Qianwen `daily_cap` inheritance, obsolete `browserBackend`/`extBridge*` cleanups, 12 redundant `Page*Doubao..Jimeng` constants, and Doubao/Qianwen legacy setting fallbacks in `internal/ui`. Similarly, `provider.Spec` stored per-provider key string fields that could all be derived uniformly from `Spec.ID`.
3. **Flat per-provider DTOs & field names:** `SettingsStateDTO` carried 15 flat fields (`ConcurrencyAuto*`, `ConcurrencyMax*`, `DailyCap*`), `BrowserStateDTO` carried 8 flat fields (omitting `qwen_intl`), `WorkbenchStateDTO` carried 5 flat booleans (`Doubao..Jimeng`), `WorkbenchInput` carried `WantDoubao..WantJimeng`, `SettingsService.setSettingFieldInternal` accepted dual-case aliases (`downloadRateKB`/`proxyURL`/`customURL`), and `frontend/src/lib/providers.ts` mirrored 7 dynamic key-lookup properties to address them.

Per explicit product/architecture direction (*forward-only consolidation without legacy compatibility layers*), retaining parallel names and flat per-provider DTO shapes imposes unnecessary change amplification whenever providers or settings evolve.

---

## Decision

1. **Canonical `internal/fingerprint` API (`1c6ff77`):**
   - Remove `FingerprintVersion`, `FingerprintEndpoint`, and legacy `browser-path` marker fallback.
   - Standardize exclusively on `Version`, `Endpoint`, `Supported`, `Installed`, and `Ensure`, forbidding all 5 legacy stuttering names via `cmd/tulai/arch_contract_test.go`.

2. **Derived Provider Keys & Forward-Only `internal/store` Schema (`4489bca`):**
   - Replace the 7 per-provider storage key struct fields on `provider.Spec` with pure methods derived from `s.ID`: `DailyCapSettingKey()`, `ConcurrencySettingKey()`, `ConcurrencyMaxSettingKey()`, `OutputCapsSettingKey()`, `OutputPrefPrefix()`, `WorkspaceKeySuffix()`, and `SessionPagePrefix()`.
   - Replace the 12 `Page*Doubao..Jimeng` constants with `store.SessionPageKey(id provider.ID, page string)` and validate `provider.ByName` cleanly in `AddManagedBrowser`.
   - Fold all canonical columns directly into `store.go`'s `schema`, seed all 5 providers uniformly in `defaults`, and remove legacy row migrations, name rewrites, key inheritance, and Doubao/Qianwen fallback setting reads.

3. **Provider-Keyed IPC DTOs & `SettingsService.SetProviderSetting` (`10ce5cf`):**
   - Introduce `ui.ProviderSettingDTO` (`concurrencyAuto`, `concurrencyMax`, `dailyCap`) keyed by `provider.ID` (`map[string]ProviderSettingDTO`) on `SettingsStateDTO.Providers` and `BrowserStateDTO.Providers` (uniformly covering all 5 providers including `qwen_intl`), and `EnabledProviders map[string]bool` on `WorkbenchStateDTO`.
   - Replace per-provider `SetSettingField` field switching and `provider.ParseSettingField` with `SettingsService.SetProviderSetting(ctx, providerID, field, value)` + `provider.ParseSettingKind(field)` (`"concurrencyAuto" | "concurrencyMax" | "dailyCap"`).
   - Unify `WorkbenchInput.Wanted map[provider.ID]bool`, `PlanWorkbench`, and `platformsFromAccounts` over `provider.All()`.
   - Remove dual-case alias branches (`"downloadRateKB"`, `"proxyURL"`, `"customURL"`) in `setSettingFieldInternal`, keeping only canonical `camelCase` (`"downloadRateKb"`, `"proxyUrl"`, `"customUrl"`).
   - Remove all 7 per-provider key fields from frontend `ProviderMeta`, adding `buildDefaultProviderSettings` and `getProviderSetting` in `frontend/src/lib/providers.ts`.

4. **Enforceable Forward-Only Guards:**
   - Extend `cmd/tulai/arch_contract_test.go` with `TestForwardOnlyProviderDTOAndKeyContracts` using Go `reflect` to reject any flat per-provider field added back to `SettingsStateDTO`, `BrowserStateDTO`, or `WorkbenchStateDTO`, verify exact `map[string]ProviderSettingDTO` / `map[string]bool` contracts, and verify canonical key derivation for all `provider.All()`.
   - Extend `frontend/src/__tests__/architecture.test.ts` to forbid the removed `ProviderMeta` key-mapping properties and verify generated `ProviderSettingDTO` and `setProviderSetting` bindings.

---

### Managed Chromium 159

The standalone `fingerprint/kernel` package owns `Version`, `Supported`, `Installed` and `Ensure`. The desktop adapter `internal/fingerprint` owns `Endpoint`. The only activation tree is `runtime/chromium/`. The application leaves existing account directories in `BrowserData/Fingerprint/`.

`Store.AddBrowser` validates the platform through `provider.ByName`. The account schema has no engine column, and there is no default browser selector. The task engine uses a single launcher and caches sessions by platform and account ID. `BrowserStateDTO.kernelVersion` reports the active release or the pinned first-install version. `BrowserFingerprintDTO.kernelVersion` identifies an optional installed release of the same managed browser. It lives in the account's preferences. A blank value follows the active release. Templates and the generated editor contract reuse `profile.Preferences` and exclude the persistent account identity. `TestManagedChromiumHasNoEngineSelector` covers the account, wizard and workbench contracts.

## Consequences

- Adding a new provider no longer requires adding new struct fields across `provider.Spec`, `SettingsStateDTO`, `BrowserStateDTO`, `WorkbenchStateDTO`, `WorkbenchInput`, or frontend `ProviderMeta`.
- All MyGo wire DTOs expose uniform, typed maps (`Record<string, ProviderSettingDTO>`, `Record<string, boolean>`) with zero special-casing for Doubao vs. Qwen Intl.
- Existing clean databases created on canonical schema work seamlessly; pre-consolidation SQLite schemas or deleted legacy key names are intentionally not migrated or aliased.
