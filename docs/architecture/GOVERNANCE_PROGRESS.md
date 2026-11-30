# Tulai Architecture Governance Progress

> Living governance ledger tracking quantitative health metrics, refactor waves, completed batches, bugs found/fixed, and deferred items.
> The [current task pool, commits and verification](#wave-7) cover Wave 7 on `refactor/architecture-governance-20261201`, based on `v0.1.45` (`83b6f99`). Sections 1–6 preserve the earlier work starting at `f001c4f`.

## 1. Quantitative Metrics: Before (`f001c4f`) → After Wave 6 (`10ce5cf`)

Measured directly in `/Users/xxww/Code/REPO/tulai-arch-gov`:

| Metric | Baseline (`f001c4f`) | After Wave 6 (`10ce5cf`) | Delta / Outcome | Notes |
|---|---:|---:|---|---|
| Total tracked code (non-test / total) | 397 files, 159,717 LOC / 712 files, 257,251 LOC | 429 files, 160,443 LOC / 760 files, 259,127 LOC | `-338` non-test LOC since Wave 5A (`160,781` → `160,443`) | `.go`, `.ts`, `.tsx`, `.js`, `.mjs`, `.css` (excl. `node_modules/`, `dist/`) |
| `cmd/` non-test / test LOC | 593 / 971 (6 / 5 files) | 593 / 1,347 (6 / 6 files) | `+376 test LOC` | `cmd/tulai/arch_contract_test.go` + DTO contracts |
| `internal/` non-test / test LOC | 118,973 / 85,698 (308 / 298 files) | 118,488 / 86,152 (319 / 311 files) | `-485 non-test LOC` | Forward-only `provider`/`store`/`ui`/`fingerprint` cleanup |
| `extension/` non-test / test LOC | 3,891 / 2,342 (7 / 5 files) | 3,891 / 2,342 (7 / 5 files) | `0` (stable) | Embedded page/download scripts |
| `frontend/src/` non-test / test LOC | 36,260 / 8,523 (76 / 7 files) | 37,471 / 8,843 (97 / 9 files) | `+21 / +2 files` | Canonical `providers.ts` (`-28` LOC), `setProviderSetting` consumers |
| Non-test files > 1,000 LOC | **34** (33 hand-authored + `mygo.ts`) | **25** (24 hand-authored + `mygo.ts`) | **-9 (-26.5%)** | `store.go` dropped `1,178` → `1,026`; `controller.go` `1,844` → `1,793` |
| Frontend pages > 1,000 LOC | **5** (`BrowserPage` 2,419 max) | **2** (`WorkbenchPage` 1,286, `ImageEditPage` 1,038) | **-3** | `BrowserPage` 528, `PromptsPage` 400, `SettingsPage` 281 |
| `frontend/src/App.tsx` LOC | **906** | **187** | **-79.4%** | Extracted `SidebarRail.tsx` & `UpdateNoticeBanner.tsx` |
| Duplicate frontend IPC wrappers | **9** local wrappers (+ stray `mygo-runtime` in `assets.ts`) | **0** | **-100%** (enforced) | 100% routed via `frontend/src/lib/ipc.ts` |
| `ui.App` struct fields | **336** fields | **127** fields | **-209 (-62.2%)** | 6 embedded domain sub-states + provider config map |
| Production `*Bridge` test shims | **24** functions in `bridge_*.go` | **0** | **-100%** (enforced) | Moved to `bridge_test_helpers_test.go` |
| `internal/fingerprint` legacy aliases | **5** (`Version`, `Supported`, `Installed`, `Ensure`, `Endpoint`) | **0** | **-100%** (enforced) | All 5 aliases + `browser-path` fallback deleted |
| Flat per-provider IPC DTO fields | **28** (`15` Settings + `8` Browser + `5` Workbench) | **0** | **-100%** (enforced) | Unified `Providers` / `EnabledProviders` maps + `SetProviderSetting` |
| Go package-level import cycles | **0** | **0** | **0** (enforced) | Guarded by `TestPackageDependencyBoundaries` |
| `internal/download/crawl.go` switch cases | **132** cases in `Discover()` (`rendered.go` 1,906 LOC) | **0** (`siteRoutes` table + 4 `rendered_*.go` files) | **Table-driven** | `site_routes.go` (194 LOC) + `rendered_{session,capture,assistant,transport}.go` |
| Hardcoded hexes (non-test `frontend/src/`) | **348** total (**270** outside `tokens.css`+`global.css`) | **166** total (**0** in `App.tsx`/`pages/`/`components/`) | **-100% in UI views** | `tokens.css`: 158; `lib/dotmatrix/{engine,shaders}.ts`: 8 canvas shader colors |
| Non-test `os.Getenv` call sites | **24** | **24** (centralized `netproxy.EnvKeys` + AST allowlist) | **Audited & gated** | Every call site allowlisted by `TestProductionHygieneGuards` |
| Automated architecture guard suites | **0** | **3** test suites (`cmd/tulai`, `internal/ui`, `frontend`) | **Enforceable CI** | Reflection, AST & static analysis fail build immediately on drift |

---

## 2. Optimization Wave Status (Waves 0–5)

| Wave | Scope | Status | Summary |
|---|---|---|---|
| **Wave 0** | Baseline Verification & Living Architecture Docs | `DONE` (`5b2dbc9`) | Verified full baseline suite; created `ARCHITECTURE_MAP.md`, `GOVERNANCE_PROGRESS.md`, `ADR-0001-architecture-governance.md` |
| **Wave 1A** | Go Provider SSOT (`internal/provider`) & Controller Cleanup | `DONE` (`0e7849e`) | Added pure-stdlib `internal/provider`; migrated 21 files; fixed `concurrencyAutoQwenIntl`/`MaxQwenIntl` missing `"browsers"` emit |
| **Wave 1B** | Frontend Canonical IPC, Provider SSOT & Quota Unification | `DONE` (`19c0ea6`) | Added `invokeIpc` + deleted 9 local wrappers; added `lib/providers.ts` & `lib/accountQuota.ts`; deleted `qwenStatus.ts` |
| **Wave 1C** | Design Token Hardening (`tokens.css`) | `DONE` (`2f2f9d8`, `49ee987`) | Tokenized all 270 out-of-token UI hex literals across `components/rename/`, `LogDrawer.tsx`, `ImageEditStage.tsx`, `App.tsx`, and pages |
| **Wave 2A** | Core Cleanup: Fingerprint Aliases, CDP Imports & `netproxy` | `DONE` (`4c0d226`) | Removed 3 stuttering `internal/fingerprint` wrappers (`FingerprintSupported`, `InstalledFingerprint`, `EnsureFingerprint`) to canonicalize `Supported`/`Installed`/`Ensure`; extracted `internal/netproxy`; cleaned shadowed `cdprotoInput`/`cdprotoRuntime` imports in `cdp/client.go` |
| **Wave 2B** | `ui.App` Sub-States, Quota/Status Split & `*Bridge` Removal | `DONE` (`8ca0c8b`) | Extracted 6 domain sub-states reducing `App` fields 336 → 127; split `qwen_status.go` → `account_quota_view.go` + `account_status_sync.go`; moved 24 `*Bridge` shims to `bridge_test_helpers_test.go` |
| **Wave 2C** | Download Routing Table & Rendered Seams | `DONE` (`5a35517`) | Replaced `crawl.go` 132-case switch with `site_routes.go`; split `rendered.go` into `rendered_{session,capture,assistant,transport}.go` |
| **Wave 2D** | Workbench Output/Session & Browser Drawer Splits | `DONE` (`4d93fc5`) | Extracted `workbench_output.go`, `workbench_session.go`, `browser_drawer.go` |
| **Wave 2E** | Workbench View, Prompt Parts & Browser Login Splits | `DONE` (`93463cd`) | Extracted `workbench_view.go`, `prompt_parts.go`, `browser_login.go` |
| **Wave 3A** | Tasks Engine Seam Decomposition | `DONE` (`afc78b6`) | Split `engine.go` / `platform_run.go` into `execute.go`, `result_store.go`, `scheduler.go` |
| **Wave 3B** | Strategy Per-Provider Split & Base Deepening | `DONE` (`9361ca6`) | Replaced `platforms.go` (1,970 LOC) with `doubao.go`, `qianwen.go`, `qwen_intl.go`, `gemini.go` & deeper `strategy.go` |
| **Wave 4A** | PromptsPage, SettingsPage & BrowserPage Decomposition | `DONE` (`e8c4a67`) | Decomposed 3 largest pages into `components/prompts/`, `components/settings/`, `components/browser/` |
| **Wave 4B** | AccountLanes, ResultGrid, ImageEditStage, App & Escape Audit | `DONE` (`e6cb196`) | Decomposed into `AccountLaneRow`, `AccountPoolHeader`, `ResultTileCard`, `ImageEditCropOverlay`, `ImageEditCanvasToolbar`, `SidebarRail`, `UpdateNoticeBanner`; fixed missing `useEscapeHandler` in `FingerprintDialog` & `WizardView` |
| **Wave 5A** | Enforceable Go & Frontend Architecture Guards | `DONE` (`6ccaa35`, `99748de`) | Added `cmd/tulai/arch_contract_test.go`, `internal/ui/arch_contract_test.go`, `frontend/src/__tests__/architecture.test.ts`; routed `assets.ts` platform check via `lib/ipc.ts` |
| **Wave 5B** | Docs Sync & ADR-0002 | `DONE` (`5dafc7b`, `67fd00f`, `ebbdf0c`) | Synced `AGENTS.md`, `PRODUCT.md`, `ARCHITECTURE_MAP.md`, `GOVERNANCE_PROGRESS.md`; added `ADR-0002-ssot-and-enforceable-guards.md` |
| **Wave 6A** | Canonical `internal/fingerprint` API | `DONE` (`1c6ff77`) | Deleted `FingerprintVersion`, `FingerprintEndpoint`, and legacy `browser-path` marker fallback across 10 files |
| **Wave 6B** | Canonical Provider Storage Keys & Forward Schema | `DONE` (`4489bca`) | Converted `provider.Spec` key fields to ID-derived methods; folded `internal/store` columns into canonical schema; deleted legacy migrations, name rewrites, Qianwen `daily_cap` inheritance, and Doubao/Qianwen setting fallbacks (`-534/+160` LOC across 20 files) |
| **Wave 6C** | Provider-Keyed DTOs & `SetProviderSetting` | `DONE` (`10ce5cf`) | Replaced 28 flat per-provider DTO fields with `Providers`/`EnabledProviders` maps + `SettingsService.SetProviderSetting`, `ParseSettingKind`, and unified `WorkbenchInput.Wanted`; regenerated `mygo.ts` and migrated React callers (`-728/+601` LOC across 28 files) |
| **Wave 6D** | Forward-Only Guards, Docs Sync & ADR-0003 | `DONE` | Added reflection/AST DTO & key guards; synced `AGENTS.md`, `ARCHITECTURE_MAP.md`, `GOVERNANCE_PROGRESS.md`; added `ADR-0003-forward-only-schema-and-dto-unification.md` |

---

## 3. Complete Commit & Batch Ledger (`git log --oneline f001c4f..HEAD`)

| Commit | Author / Wave | Message |
|---|---|---|
| `5b2dbc9` | Wave 0 (`go-ui`) | `docs(arch): establish baseline architecture map, governance ledger, and ADR-0001` |
| `0e7849e` | Wave 1A (`go-core`) | `refactor(provider): introduce internal/provider SSOT and migrate Go backend` |
| `5a35517` | Wave 2C (`go-ui`) | `refactor(download): replace Discover switch with siteRoutes and split rendered.go` |
| `6b226fb` | Merge | `Merge branch 'refactor/arch-gov-gocore' into refactor/arch-governance` |
| `639c24a` | Merge | `Merge branch 'refactor/arch-gov-goui' into refactor/arch-governance` |
| `19c0ea6` | Wave 1B (`fe-arch`) | `refactor(fe): canonicalize IPC, provider SSOT, and account quota unification` |
| `a36b656` | Merge | `Merge branch 'refactor/arch-gov-fe' into refactor/arch-governance` |
| `4c0d226` | Wave 2A (`go-core`) | `refactor(core): canonicalize fingerprint API, break cdp call cycles, and extract netproxy` |
| `8ca0c8b` | Wave 2B (`go-ui`) | `refactor(ui): decompose App sub-states, split account quota/status sync, move test bridges` |
| `6c851fa` | Merge | `Merge branch 'refactor/arch-gov-gocore' into refactor/arch-governance` |
| `2f2f9d8` | Wave 1C (`fe-arch`) | `refactor(fe): normalize design tokens and remove hardcoded hex literals` |
| `66458d8` | Merge | `Merge branch 'refactor/arch-gov-goui' into refactor/arch-governance` |
| `49ee987` | Wave 1C fix (`fe-arch`) | `refactor(fe): tokenize remaining rail borders in App.tsx` |
| `69c1608` | Merge | `Merge branch 'refactor/arch-gov-fe' into refactor/arch-governance` |
| `afc78b6` | Wave 3A (`go-core`) | `refactor(tasks): split engine.go and platform_run.go along cohesive seams` |
| `4d93fc5` | Wave 2D (`go-ui`) | `refactor(ui): split workbench output/session and browser drawer seams` |
| `6bb1c12` | Merge | `Merge branch 'refactor/arch-gov-goui' into refactor/arch-governance` |
| `1f42519` | Merge | `Merge branch 'refactor/arch-gov-gocore' into refactor/arch-governance` |
| `9361ca6` | Wave 3B (`go-core`) | `refactor(strategy): split platforms.go per provider and deepen base helpers` |
| `93463cd` | Wave 2E (`go-ui`) | `refactor(ui): extract workbench_view, prompt_parts, and browser_login from bridge/ops` |
| `e8c4a67` | Wave 4A (`fe-arch`) | `refactor(fe): decompose PromptsPage, SettingsPage, and BrowserPage` |
| `dbe6f9a` | Merge | `Merge branch 'refactor/arch-gov-goui' into refactor/arch-governance` |
| `84ab433` | Merge | `Merge branch 'refactor/arch-gov-fe' into refactor/arch-governance` |
| `6ccaa35` | Wave 5A-Go (`go-core`) | `test(arch): add Go package boundary, provider SSOT, and hygiene contract tests` |
| `3da7a34` | Merge | `Merge branch 'refactor/arch-gov-gocore' into refactor/arch-governance` |
| `e6cb196` | Wave 4B (`fe-arch`) | `refactor(fe): decompose AccountLanes, ResultGrid, ImageEditStage, App and harden Escape stack` |
| `02382c4` | Merge | `Merge branch 'refactor/arch-gov-fe' into refactor/arch-governance` |
| `99748de` | Wave 5A-FE (`fe-arch`) | `test(fe): add frontend architecture regression guard suite` |
| `5dafc7b` | Wave 5B (`arch-gov`) | `docs(arch): sync AGENTS/PRODUCT/architecture docs and add ADR-0002` |
| `67fd00f` | Wave 5B fix (`arch-gov`) | `docs(arch): clarify exact internal/fingerprint alias status (3 removed, 2 remaining)` |
| `ebbdf0c` | Wave 5B (`arch-gov`) | `docs(agents): document enforceable architecture rules and updated module layout` |
| `1c6ff77` | Wave 6A (`arch-gov`) | `refactor(fingerprint): remove remaining legacy aliases and browser-path fallback` |
| `4489bca` | Wave 6B (`arch-gov`) | `refactor(store,provider): unify provider storage keys and remove legacy DB migrations` |
| `10ce5cf` | Wave 6C (`arch-gov`) | `refactor(ipc,fe): unify provider-keyed DTOs and Settings.SetProviderSetting across Go and React` |

---

## 4. Bugs Found & Fixed During Governance

1. **`concurrencyAutoQwenIntl` / `concurrencyMaxQwenIntl` missing `"browsers"` topic emit (Wave 1A, `0e7849e`):**
   - *Symptom:* In `internal/ui/bridge_settings.go`, changing `concurrencyAutoQwenIntl` or `concurrencyMaxQwenIntl` emitted `"settings", "shell", "workbench"` and omitted `"browsers"`, leaving BrowserPage concurrency display stale for Qwen Intl.
   - *Fix:* Replaced manual per-provider `switch` branches with `provider.ParseSettingField` in `internal/provider` so every `provider.All()` entry uniformly updates state and emits `"browsers"` (verified by `TestArchContractProviderSettingsDispatchAndBrowsersEmit` in `internal/ui/arch_contract_test.go`).
2. **Missing Priority-40 `useEscapeHandler` in `FingerprintDialog` & `WizardView` (Wave 4B, `e6cb196`):**
   - *Symptom:* `frontend/src/components/browser/FingerprintDialog.tsx` and `frontend/src/pages/WizardView.tsx` modals did not register on the `shortcuts.ts` priority-40 Escape stack.
   - *Fix:* Added priority-40 `useEscapeHandler` registrations to both components during the Wave 4B IME/Escape audit.
3. **Direct `mygo-runtime` import outside `lib/ipc.ts` in `frontend/src/lib/assets.ts` (Wave 5A-FE, `99748de`):**
   - *Symptom:* `frontend/src/lib/assets.ts` imported `runtime` directly from `mygo-runtime` to detect platform.
   - *Fix:* Extracted `getRuntimePlatform()` into `frontend/src/lib/ipc.ts` and updated `assets.ts` to consume it, leaving `lib/ipc.ts` as the sole production runtime boundary (enforced by `frontend/src/__tests__/architecture.test.ts`).

---

## 5. Verification Baseline on Wave 6 (Batch 6D, `/Users/xxww/Code/REPO/tulai-arch-gov`)

All post-Wave-6 checks passed with 0 failures:
1. `go vet ./... && go build ./cmd/... && GOOS=windows GOARCH=amd64 go build ./cmd/... && go test -count=1 -short -race ./...`: **PASS** (all 20 packages with tests passed: `cmd/tulai`, `extension`, `browser`, `captcha`, `cdp`, `dedup`, `download`, `fingerprint`, `imageedit`, `images`, `logging`, `netproxy`, `prompts`, `provider`, `rename`, `store`, `strategy`, `tasks`, `ui`, `update`; `tulai-fingerprint-bundle`, `tulai-fingerprint-smoke`, `appdata`, `fingerprinttest` compiled cleanly with `[no test files]`).
2. `CGO_ENABLED=0 go tool mygo generate && git diff --exit-code frontend/src/mygo.ts`: **PASS** (`frontend/src/mygo.ts` up to date, 0 diff).
3. `bun run --cwd frontend typecheck && bun run --cwd frontend test && bun run --cwd frontend build`: **PASS** (`tsc --noEmit` clean; Vitest **9 test files / 145 tests passed**; Vite production build clean in 169ms).
4. `node --test internal/fingerprint/driver/*.test.mjs`: **PASS** (**19 / 19 tests passed**, 0 skipped).
5. `for f in $(find extension -name '*_test.js' | LC_ALL=C sort); do node "$f"; done`: **PASS** (`page_test.js`, `source_map_test.js`, `download_test.js`, `refuse_test.js` all passed).
6. `bash scripts/check-release-ci.test.sh && python3 -m unittest discover -s scripts -p '*_test.py'`: **PASS** (release gate checks passed; **9 Python unittest cases passed**).

---

## 6. 待确认 / Deferred (Post-Wave-6)

- *(Resolved in Wave 6B `4489bca`)* SQLite setting key naming (`daily_cap_<id>` / `concurrency_<id>` / `concurrency_max_<id>` / `SessionPageKey`) standardized forward-only without legacy migrations.
- *(Resolved in Wave 6C `10ce5cf`)* Per-provider wire DTOs (`SettingsStateDTO.Providers`, `BrowserStateDTO.Providers`, `WorkbenchStateDTO.EnabledProviders`) and `Settings.SetProviderSetting` unified across Go, `mygo.ts`, and React.
- **Large Low-Coupling Packages (`internal/download` & `internal/update`):** `internal/download` (50,109 non-test LOC across 151 files, incl. `qzone.go` 1,341 LOC) and `internal/update` (`race.go` 1,328 LOC, `install.go` 1,247 LOC) remain deferred beyond `crawl.go` `siteRoutes` & `rendered_*.go` due to low cross-module coupling and high per-site regression risk.
- **`main` Branch Jimeng WIP Files:** `internal/strategy/jimeng.go`, `internal/cdp/jimeng_status.go`, `internal/strategy/js/composer.js`, `internal/strategy/js/hook.js`, and `internal/store/output_caps.go` retain active upstream WIP on `main`; deeper `internal/cdp` per-provider splitting and `jimeng` refactors remain deferred until `main` WIP merges.
- **SQLite Fault-Injection Recovery Tests (`CORE_FLOW.md` §回归依据):** Re-introducing automated SQLite fault-injection session recovery tests (removed during v0.1.34 UI migration) remains deferred to a dedicated persistence fault-injection harness task.
- **`backdrop-blur` Design Audit (`DESIGN.md` / `PRODUCT.md`):** 12 `backdrop-blur` classes across 5 UI files (`Dialog.tsx`, `DropZoneOverlay.tsx`, `ImageEditStage.tsx`, `ImageEditBatchQueue.tsx`, `DotMatrixImageBox.tsx`) remain deferred for design confirmation (subtle modal/HUD legibility vs flat tonal surfaces).

<a id="wave-7"></a>
## 7. Wave 7 task pool and evidence

Base `83b6f99` (`v0.1.45`). Baseline `go test -count=1 -short -race ./...`, frontend typecheck and all 146 Vitest cases passed in the isolated worktree.

| Item | Evidence at intake | State |
|---|---|---|
| Runtime frontend import cycles | Five Vite/Rolldown cycle diagnostics shared the store → result grid test reset edge. Test teardown now owns that dependency. | Closed by the production build gate |
| Legacy workbench presentation | Old card grouping, flow layout, captions, associated state and failure selection had no caller in production, tests or bindings. React and the MyGo result-row DTO form the current path. | Removed after source and call-graph review |
| Page refresh dispatch | Navigation, initialization and topic invalidation now start reads through the same page dispatcher. | Closed by topic filtering, deferred-shell and conditional-parts tests |
| Queue snapshot ownership | The initial SQLite write used the previous engine queue during both a new start and a retry. The same workspace queue now feeds persistence and the UI. | Closed by the preparation/recovery test |
| Restart and retry contract | Real SQLite reopen exercises all three modes. Interrupted submissions and unmatched results stay out of group retries. The same eligibility drives the bridge and both buttons. | Closed by recovery, mixed-queue, split-batch and UI tests |
| SQLite session reads | Active-page and ID lookups now share one read transaction. A late source-write failure preserves the previous header, tasks and active pointer for both replacement and insertion. | Closed by rollback and concurrent-snapshot tests |
| Provider settings defaults | Browser, settings and workbench read one generated provider catalog, including sparse DTOs and optimistic updates. | Closed by fresh-host, generation-drift and frontend tests |
| Wash retry source state | The preparation screen marked every outstanding source as washing, including the items batch retry had skipped. | Closed by successful/failed initial-write tests and linear queue-to-source updates |
| Stale result action | An old wash card could act on a generation task with the same ordinal after navigation. A repeat click or an open context menu could outlive the run. | Closed by cross-workspace, same-page replacement, repeated-run, menu and valid-click tests |
| Unreadable active session | A failed startup read previously allowed the next save to displace the active session. The affected page now preserves the session and its settings while healthy pages keep saving. | Closed by a corrupt-row, repair, shutdown and reopen test |
| Saved task timestamps and order | Reopening and saving discarded historical timestamps. The first two emitted ordinals collided. Queue removal, rewash undo and retry rollback could also replace a saved time. | Closed by independent reproduction and SQLite tests of all three operations, multi-provider resave, duplicate historical ordinals and output changes |
| Modal/stage surface styling | The existing design review needs a product choice about overlay legibility. | Awaiting design decision |
| Recover a damaged workspace without restarting | Reopening the app after database repair restores the original active session. Merging a live draft with repaired data requires a choice about which edits to keep. | Awaiting a product policy if in-process recovery is requested |
| Broad downloader/updater reorganization | Site-specific extraction and per-OS installation have independent failure modes. File length alone identifies no shared rule. | Reopen on a concrete cross-site/platform change |

The historical Jimeng changes are in the starting release. Browser account automation and per-site behavior have separate integration suites. Re-evaluate them against a specific changed contract. Historical dialog-based session activation tests apply to the retired UI. Current session and retry entry points are the acceptance surface.

### Batch history

| Area | Commits in implementation order | Ownership after migration |
|---|---|---|
| Intake | `173dfcb` | Baseline tests, dependency map and task pool at `v0.1.45` |
| UI dependencies and data flow | `de30edb`, `22a1a3e`, `ece731b` | Production imports are acyclic, one page dispatcher starts refreshes and React owns workbench card presentation. |
| Provider settings | `227edc0` | Go owns shared defaults, the regular test suite guards the generated TypeScript catalog and React owns visual presentation. |
| Workspace persistence | `4796c05`, `6ed4551`, `6689f85`, `612274b`, `e975aa7` | One queue selector feeds the view and SQLite. One reader assembles both lookups. The workspace owns its read outcome, row order and saved timestamps. |
| Submission and retry | `d374f8f`, `64a7878`, `2f5573c`, `ca650ac` | The task domain classifies review and group retry. The actor validates the displayed result action and starts only eligible work. Existing single and group IPC calls still operate on the current workspace. |

### Verification at `e975aa7`

- `go vet ./...`, the native command build and the Windows amd64 cross-build passed. The uncached short race suite covered 24 packages with 2,789 passed test and subtest events and 356 skips. Four packages contained no tests.
- TypeScript typechecking, all 152 Vitest cases and the Vite production build passed. At intake, 146 Vitest cases passed and Vite reported five static-cycle diagnostics. The final build still reports its existing chunk-size advisory.
- Regenerating the MyGo bindings and provider catalog reproduced both committed files byte for byte in the worktree. The SQLite schema and dependency manifests match the release base.
- The fingerprint kernel race suite, 20 Node driver tests, all four extension test scripts, the release gate shell tests and nine Python tests passed. Live provider login and submission, native Windows execution and signed installer runs are outside this verification.
- Independent review reproduced stale menu/run actions and three historical timestamp failures on earlier revisions. The same scenarios passed after the fixes, including deletion of the first result, rewash undo and retry failure before execution.

Across the batches, handwritten non-test Go and TypeScript changed by 664 inserted and 965 deleted lines, a net reduction of 301 lines. This count excludes generated bindings, the generated provider catalog, tests and documentation.
