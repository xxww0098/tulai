# ADR-0001: Architecture Governance & Structural Invariants

- **Status:** Accepted
- **Date:** 2026-11-28
- **Baseline:** `f001c4f` (`v0.1.44`)
- **Scope:** All Go (`cmd/`, `internal/`, `fingerprint/`), JS/Extension (`extension/`, `fingerprint/kernel/driver/`), and Frontend (`frontend/src/`) code in `tulai`.

## Context

`tulai` has grown rapidly to ~160K non-test LOC across Go, TypeScript/React, and embedded browser scripts, supporting 5 AI image providers (`豆包`, `千问`, `千问国际`, `Gemini`, `即梦`) and 130+ download extractors. Baseline discovery documented structural drift that increases bug risk and slows feature delivery:
- Provider identifiers and settings fields are scattered across 38 Go files and 30+ flat `ui.App` fields, directly causing an emit omission bug (`concurrencyAutoQwenIntl` / `concurrencyMaxQwenIntl` failing to emit `"browsers"`).
- Nine local IPC wrapper clones exist outside `frontend/src/lib/ipc.ts`, alongside Qwen-named multi-provider files (`qwenStatus.ts`, `qwen_status.go`).
- 24 `*Bridge` test shims are compiled into production `internal/ui/bridge_*.go`, `internal/fingerprint` retains 5 legacy aliases, `internal/cdp` has 7 file-level 2-cycles, `internal/download/crawl.go` uses a 132-case switch, and 270 hardcoded hex colors sit outside `tokens.css`/`global.css`.

This ADR establishes the non-negotiable architectural invariants for all refactor waves (Waves 1–5) and future changes.

---

## Decision: Core Architectural Invariants

### 1. Single Source of Truth (SSOT)
- **Providers:** Backend canonical provider IDs, display names, setting-field parsers, and defaults live in a zero-internal-dependency `internal/provider` package; frontend canonical provider metadata lives in `frontend/src/lib/providers.ts`. No new per-provider switch ladders or flat per-provider struct fields may be added to `ui.App`.
- **Design Tokens:** Color palettes and Light/Dark semantic tokens live exclusively in `frontend/src/styles/tokens.css` (and `global.css` utility primitives). Feature components must consume semantic Tailwind/CSS token classes rather than raw hex literals.
- **IPC & Media Origin:** All frontend-to-Go IPC goes through `frontend/src/lib/ipc.ts`; all `tulaimedia` URL formatting goes through `frontend/src/lib/assets.ts` using `ShellStateDTO.mediaOrigin`.

### 2. Canonical Implementation
- One capability = one canonical implementation. Local per-file helpers that duplicate shared cross-cutting behavior (`fireIpc`, `runIpc`, `invokeSafe`, provider-specific pool summary structs, alias wrappers) are forbidden.
- Generic multi-provider abstractions must carry generic names (e.g., `accountQuota.ts` / `AccountQuotaLike` / `CreditPoolSummary` rather than `qwenStatus.ts` / `QwenQuotaLike`).

### 3. Deep Modules & Clean Seams
- **Controller Actor Hygiene:** `internal/ui.App` must remain a thin coordinator delegating to cohesive domain sub-states rather than accumulating flat page fields. Blocking OS dialogs (`DesktopHost`) must never execute inside `app.call(...)` actor callbacks.
- **Acyclic Layers:** Maintain zero Go package-level import cycles and eliminate intra-package bidirectional file cycles (starting with `internal/cdp`'s 7 file 2-cycles).
- **Data-Driven Dispatch:** Replace monolithic routing switches (`internal/download/crawl.go`'s 132-case `Discover()`) and multi-provider field switches (`bridge_settings.go`) with declarative tables or registries.

### 4. The Deletion Test
- When migrating callers to a canonical API, **delete** the superseded wrapper, shim, or alias in the same change (or immediately upon completing migration).
- Production code must not retain test-only `*Bridge` wrappers (`internal/ui/bridge_*.go`), dead compatibility aliases (`internal/fingerprint`), or orphaned module files (`qwenStatus.ts`).

### 5. Enforceable Architecture
- Architectural rules must be backed by automated verification rather than documentation alone:
  - `go vet ./...`, `go build ./cmd/...`, `go test -short -race ./...`
  - `go tool mygo generate && git diff --exit-code frontend/src/mygo.ts` (zero binding drift)
  - `TestServicesDTOJSONCamelCaseContract` (camelCase DTO tags, non-nil slices)
  - `bun run --cwd frontend typecheck && bun run --cwd frontend test && bun run --cwd frontend build`
  - Progressive Wave 5 automated checks for forbidden local IPC clones, prod `*Bridge` shims, out-of-token hex colors, and `internal/cdp` cycle regression.

### 6. `CORE_FLOW.md` Commit-Boundary Safety
- Task execution, retry, and session recovery must strictly preserve commit-boundary invariants defined in `docs/CORE_FLOW.md`:
  - `E_SEND_UNCERTAIN` / `需核对` **must never** trigger silent automatic resend, even when combined with network, CAPTCHA, or quota errors.
  - Account faults after confirmed send retain the original account and submission state.
  - Workspace switching requires persistence success; user stop cancels launch waits without corrupting active queues.

### 7. Managed Browser Sovereignty
- The repository owns the standalone `fingerprint` Go module. `fingerprint/kernel` manages Chromium, the embedded Node/Playwright driver and the private pipe. `fingerprint/profile` owns device resolution, validation, account settings and templates. `fingerprint/network` handles explicitly requested IP checks. These packages have no imports from desktop code.
- Desktop code owns provider actions, account scheduling and proxy selection. `internal/fingerprint` maps local handles to active processes and adapts typed page actions. Login, verification and browser tasks all use the Chromium runtime under `runtime/chromium/`. Each account owns a separate profile. The task engine keys a session by platform and account ID.
- Pin a platform-specific Moltskin Chromium 159 archive for first installation. Accept updates only from the designated kernel tag with a matching SHA-256. Use a local page and a temporary profile to verify the device and preferences before activation. Check the full browser version and initial page on each launch.
- Resolve a version pin only from the verified history published in the current activation marker. Validate the selected kernel's capabilities and each target's Chromium version before saving and again at launch. Validate the account's base identity against the host platform and the effective device against the same catalog used by the editor. Keep `.tulai-host-display.json` and `.tulai-device-report.json` inside each account directory. Do not import earlier fingerprint formats or delete existing Chromium data. A profile that has been opened by a newer Chromium major version must wait for a suitable kernel.
- Never launch or connect to a system browser, an external debugging port or a user-launched browser. Distribution packages may include the locked launcher dependencies but must exclude Chromium binaries.
- Inspect only offline, disposable contexts. Use a temporary profile for closed accounts. Do not copy login state or query an exit for inspection. The optional network check uses the account's resolved proxy and does not retry over a direct connection. Templates and exports exclude identity, coordinates and authorization for network access.
- Run both modules' tests explicitly. A root `go test ./...` skips nested modules.

### 8. SQLite & IPC DTO Compatibility
- The browser schema is forward-only. New accounts use the managed Chromium runtime. SQLite has no engine selector and IPC exposes `kernelVersion`. Do not add fallbacks for older selectors. Keep unrelated settings and saved sessions intact.
- All exported Go IPC service method signatures and JSON DTO field names (`camelCase`) must remain wire-compatible with `frontend/src/mygo.ts`, with slice fields initialized to non-`nil` empty slices (`[]T{}`).

---

## Consequences

- Every refactor wave must pass the full baseline validation matrix before handoff and keep commits atomic on its wave branch.
- Structural metrics in `docs/architecture/GOVERNANCE_PROGRESS.md` and module boundaries in `docs/architecture/ARCHITECTURE_MAP.md` must be updated as each wave lands so architecture documentation never drifts from reality.
