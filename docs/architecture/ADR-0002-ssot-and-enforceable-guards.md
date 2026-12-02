# ADR-0002: Single Source of Truth (SSOT) & Enforceable Architecture Guards

- **Status:** Accepted
- **Date:** 2026-11-28
- **Scope:** Go (`cmd/`, `internal/`), Frontend (`frontend/src/`), and Repository Documentation (`AGENTS.md`, `PRODUCT.md`, `docs/architecture/`).
- **Related:** [ADR-0001-architecture-governance.md](ADR-0001-architecture-governance.md), [ARCHITECTURE_MAP.md](ARCHITECTURE_MAP.md), [GOVERNANCE_PROGRESS.md](GOVERNANCE_PROGRESS.md)

---

## Context

Following [ADR-0001](ADR-0001-architecture-governance.md), Waves 1A–4B eliminated structural drift across Go and TypeScript:
1. Provider metadata and settings logic were extracted into a zero-internal-dependency Go package (`internal/provider`) and a matching TypeScript catalog (`frontend/src/lib/providers.ts`), fixing a silent settings-emit bug where `concurrencyAutoQwenIntl` and `concurrencyMaxQwenIntl` failed to emit `"browsers"`.
2. Proxy environment precedence was consolidated into `internal/netproxy`.
3. Nine duplicate frontend IPC wrappers and a stray `mygo-runtime` import in `frontend/src/lib/assets.ts` were eliminated into `frontend/src/lib/ipc.ts`.
4. Provider-agnostic account quota helpers moved from `qwenStatus.ts` / `qwen_status.go` into `frontend/src/lib/accountQuota.ts` and `internal/ui/{account_quota_view,account_status_sync}.go`.
5. Production `*Bridge` test shims (`24`), `3` stuttering `internal/fingerprint` wrappers (`FingerprintSupported`, `InstalledFingerprint`, `EnsureFingerprint`, canonicalizing `Supported`/`Installed`/`Ensure`, while `Version` & `Endpoint` remain), the `internal/download/crawl.go` `132`-case `switch`, and `270` out-of-token UI hex literals in `App.tsx` / `pages/` / `components/` were removed, alongside modular splits across `internal/strategy`, `internal/tasks`, `internal/ui`, and `frontend/src/`.

Documentation alone will rot if new contributors can reintroduce duplicate wrappers, unaligned providers, layer violations, or hardcoded hex colors. Therefore, core invariants must be backed by automated test suites that fail CI immediately on regression.

---

## Decision

### 1. Canonical SSOT & Ordering Parity
- **Backend SSOT (`internal/provider`):** Zero-internal-dependency package owning the ordered 5-provider registry (`doubao`, `qianwen`, `qwen_intl`, `gemini`, `jimeng`), platform display names, home URLs, default concurrency/daily-cap/output settings, and `ParseSettingField` dispatch.
- **Frontend SSOT (`frontend/src/lib/providers.ts`):** `PROVIDERS` is the sole client-side provider catalog and must remain in 1:1 ordered parity (`id` and `name`) with Go `provider.All()`.
- **Proxy SSOT (`internal/netproxy`):** Shared `EnvKeys` precedence (`HTTPS_PROXY`, `https_proxy`, `ALL_PROXY`, `all_proxy`, `HTTP_PROXY`, `http_proxy`) and proxy URL parsing shared by `internal/browser`, `internal/download`, and `internal/update`.
- **Single IPC & Media Boundary (`frontend/src/lib/ipc.ts`, `frontend/src/lib/assets.ts`):** All frontend-to-MyGo calls and runtime platform checks (`getRuntimePlatform()`) go exclusively through `frontend/src/lib/ipc.ts`.

### 2. Automated Enforceable Architecture Contract Tests
Three test suites now enforce structural boundaries on every `go test` and `bun run --cwd frontend test` invocation:

1. **`cmd/tulai/arch_contract_test.go`**
   - **`TestPackageDependencyBoundaries`:** Uses `go/parser` AST over all non-test `.go` files to guarantee:
     - `internal/provider` and `internal/netproxy` have zero `internal/` or `cmd/` imports.
     - Leaf packages (`appdata`, `logging`, `prompts`, `images`, `dedup`) and `internal/store` never import `internal/ui`, `internal/tasks`, `internal/strategy`, `internal/browser`, or `internal/cdp`.
     - Result saving, thumbnails, and file fingerprints use the same pixel decoder in `internal/images` so that a WebP and its PNG conversion agree on colors.
     - Execution/browser packages (`tasks`, `strategy`, `browser`, `cdp`, `download`, `fingerprint`) never import `internal/ui`.
   - **`TestProviderSSOTCompletenessAndFrontendParity`:** Verifies every `provider.All()` item is supported by `strategy.Factory`, `store.OutputCapsSupportedPlatform`, `store.DefaultProviderOutputCaps`, `ui.Settings`, and `ui.Workbench`, and parses `frontend/src/lib/providers.ts` to assert exact 1:1 ordered `(id, name)` parity.
   - **`TestProductionHygieneGuards`:** AST verification ensuring zero `*Bridge(` functions in non-test `internal/ui/`, zero legacy `camoufox`/`wails`/`fyne` identifiers or string literals in non-test Go code, zero deleted `InstalledFingerprint`/`EnsureFingerprint`/`FingerprintSupported` symbols in `internal/fingerprint/`, and an explicit key allowlist on every non-test `os.Getenv`/`os.LookupEnv` call.

2. **`internal/ui/arch_contract_test.go`**
   - **`TestArchContractProviderSettingsDispatchAndBrowsersEmit`:** White-box verification that every provider's `ConcurrencyAutoField`, `ConcurrencyMaxField`, and `DailyCapField` mutates `App` state and emits the `"browsers"` topic.

3. **`frontend/src/__tests__/architecture.test.ts`**
   - Enforces single IPC layer (zero local `fireIpc`/`runIpc`/`invokeSafe` clones; `mygo-runtime`/`window.mygo` confined to `lib/ipc.ts`, generated `mygo.ts`, and `__tests__/`).
   - Enforces zero hardcoded `#RGB`/`#RRGGBB`/`#RRGGBBAA` literals in `App.tsx`, `pages/`, and `components/`.
   - Restricts literal `tulaimedia://localhost` to `lib/assets.ts`, `store/types.ts` fallback, and `__tests__/`.
   - Forbids resurrection of `lib/qwenStatus.ts` and validates `lib/accountQuota.ts` + 5-provider SSOT uniqueness and ordering in `lib/providers.ts`.

### 3. Compatibility & Deferred Boundaries
- Preserved SQLite schema and existing setting key names (`daily_cap` vs `daily_cap_*`) and wire DTO `camelCase` JSON keys (`mygo.ts` parity verified via `go tool mygo generate && git diff --exit-code frontend/src/mygo.ts` and `TestServicesDTOJSONCamelCaseContract`).
- `CORE_FLOW.md` commit-boundary invariants (`E_SEND_UNCERTAIN` never auto-resends) and managed `Fingerprint` browser sovereignty remain unchanged.
- Files tied to `main` branch Jimeng WIP (`internal/strategy/jimeng.go`, `internal/cdp/jimeng_status.go`, `internal/strategy/js/{composer,hook}.js`, `internal/store/output_caps.go`) keep only minimal SSOT/boundary alignment.

---

## Consequences

- Adding a 6th AI provider in the future cannot partially drift: forgetting `strategy.Factory`, `store` defaults, `ui` settings dispatch (`"browsers"` emit), or `frontend/src/lib/providers.ts` parity will fail `cmd/tulai/arch_contract_test.go`, `internal/ui/arch_contract_test.go`, and `frontend/src/__tests__/architecture.test.ts`.
- Adding an ad-hoc environment variable, production test shim, local IPC wrapper, or out-of-token hex color in UI views requires an explicit architectural decision rather than silent accumulation.

Wave 7 moved the shared TypeScript metadata and scheduling defaults to a generated projection. See [ADR-0006](ADR-0006-provider-catalog.md) for the current ownership and regeneration command.

Jimeng's task strategy, credit probe and output-capability probe use the same model selector. Keeping selection and confirmation together prevents a probe from reporting another model's price or available resolutions when the menu fails to switch. [Shared selector](../../internal/cdp/jimeng_select.go)

Wash upload preparation compares the active instruction with the built-in artwork prompts before selecting a tile from a catalog sheet or extracting an artwork inside a display frame. Custom instructions receive the whole sheet. [Wash upload preparation](../../internal/tasks/wash_upload.go)
