# Tulai Architecture Governance Progress

> Living governance ledger tracking quantitative health metrics, refactor waves, completed batches, and deferred items.
> Baseline commit: `f001c4f` (`v0.1.44`) on branch `refactor/arch-governance`.

## 1. Quantitative Baseline Metrics

Measured on clean baseline `f001c4f` in `/Users/xxww/Code/REPO/tulai-arch-gov`:

| Metric | Baseline (`f001c4f`) | Target Direction | Notes |
|---|---:|---|---|
| Total tracked code (non-test / total) | 397 files, 159,717 LOC / 712 files, 257,251 LOC | Track & reduce bloat | `.go`, `.ts`, `.tsx`, `.js`, `.mjs`, `.css` (excl. `node_modules/`, `dist/`) |
| `cmd/` non-test / test LOC | 593 / 971 (6 / 5 files) | Stable | `cmd/tulai`, `cmd/tulai-fingerprint-bundle`, `cmd/tulai-fingerprint-smoke` |
| `internal/` non-test / test LOC | 118,973 / 85,698 (308 / 298 files) | Consolidate & modularize | 147 non-test files in `internal/download` alone |
| `extension/` non-test / test LOC | 3,891 / 2,342 (7 / 5 files) | Stable | Embedded page/download scripts |
| `frontend/src/` non-test / test LOC | 36,260 / 8,523 (76 / 7 files) | Reduce duplication | Includes generated `mygo.ts` (1,395 LOC) |
| Non-test files > 1,000 LOC | **34** (33 hand-authored + `mygo.ts`) | Reduce via decomposition | Go: 20, JS/MJS: 3 (`page.js`, `hook.js`, `bridge.mjs`), TS/TSX: 11 (incl. `mygo.ts`) |
| Duplicate frontend IPC wrappers | **9** local wrappers across 9 files | **0** (100% `lib/ipc.ts`) | `fireIpc` x3, `runIpc` x3, `invokeSafe` x3 |
| `ui.App` struct fields | **336** fields | Reduce (`providers` map + sub-state structs) | Includes 30+ flat per-provider fields |
| Production `*Bridge` test shims | **24** functions in `bridge_*.go` | **0** (move to `*_test.go` or test service helper) | Used exclusively in `internal/ui/*_test.go` |
| `internal/fingerprint` legacy aliases | **5** (`Version`, `Supported`, `Installed`, `Ensure`, `Endpoint`) | **0** | Redundant wrappers over canonical `Fingerprint*` API |
| Go package-level import cycles | **0** | **0** (enforced) | Verified via `go list` |
| `internal/cdp` file-level 2-cycles | **7** bidirectional file pairs | **0** | `baxia`/`pageview`/`client`/`inject`/`loginprobe`/`mouse`/`open` |
| `internal/download/crawl.go` switch cases | **132** cases in `Discover()` | Registry / table-driven | Monolithic URL dispatch |
| Hardcoded hexes (non-test `frontend/src/`) | **348** total (**270** outside `tokens.css`+`global.css`) | **0** outside token/shader config | `rename/`: 107 tokens / 78 lines; `LogDrawer.tsx`: 76 / 49 lines; `ImageEditStage.tsx`: 29 / 20 lines |
| Non-test `os.Getenv` call sites | **24** | Centralize / audit | Documented in `ARCHITECTURE_MAP.md` §6 |

---

## 2. Optimization Task Pool (Waves 0–5)

| Wave | Scope | Status | Key Deliverables & Target Files |
|---|---|---|---|
| **Wave 0** | Baseline Verification & Living Architecture Docs | `DONE` (pending review) | Run full baseline suite; create `ARCHITECTURE_MAP.md`, `GOVERNANCE_PROGRESS.md`, `ADR-0001-architecture-governance.md` (`refactor/arch-governance`) |
| **Wave 1A** | Go Provider SSOT (`internal/provider`) & Controller Cleanup | `IN PROGRESS` (`go-core`) | Pure-stdlib `internal/provider`; replace 30+ `App` provider fields with `map[provider.ID]*providerConfig`; `provider.ParseSettingField` fixing `concurrencyAutoQwenIntl`/`MaxQwenIntl` missing `"browsers"` emit; DTO/JSON compatibility preserved |
| **Wave 1B** | Frontend Canonical IPC, Provider SSOT & Quota Unification | `IN PROGRESS` (`fe-arch`) | `invokeIpc` in `lib/ipc.ts` & delete 9 local wrappers; `lib/providers.ts` SSOT; unify `qwenStatus.ts` -> `lib/accountQuota.ts` (`AccountQuotaLike`, `CreditPoolSummary`) & delete `qwenStatus.ts` |
| **Wave 2** | Design Token Hardening & Shim Deletion | `PLANNED` | Tokenize hardcoded hexes in `components/rename/` (107/78L), `LogDrawer.tsx` (76/49L), `ImageEditStage.tsx` (29/20L); relocate/delete 24 `*Bridge` prod shims in `internal/ui/bridge_*.go`; remove 5 `internal/fingerprint` aliases |
| **Wave 3** | Intra-Package Decoupling & Registry Dispatch | `PLANNED` | Break 7 `internal/cdp` file-level 2-cycles via layered `client`/transport vs probe/action boundaries; replace `internal/download/crawl.go` 132-case switch with declarative site matcher registry |
| **Wave 4** | Large-File & State Decomposition | `PLANNED` | Split `internal/ui/qwen_status.go` (1,498 LOC) per provider/coordinator, decompose `ui.App` sub-domains (`workbench`, `browser`, `update`, `wizard`), split >2,000 LOC `workbench_ops.go` / `browser_ops.go` / `tasks/engine.go`, and decompose oversized React pages (`BrowserPage.tsx` 2,419 LOC) |
| **Wave 5** | Enforceable Architecture Gates & Recovery Test Parity | `PLANNED` | Add automated architecture tests/linters (no `*Bridge` in prod, no duplicate IPC wrappers, hex-color token gate, `cdp` acyclic check, `provider` SSOT sync); restore SQLite fault-injection session recovery tests noted in `docs/CORE_FLOW.md` |

---

## 3. Completed Batch Log

### Wave 0 — Baseline Checks & Architecture Governance Docs (`f001c4f` -> Wave 0 commit)

**Baseline Verification Results (all passed on `/Users/xxww/Code/REPO/tulai-arch-gov`):**

1. `go vet ./... && go build ./cmd/... && go test -short -race ./...`: **PASS** (all 20 Go test packages passed, `cmd/tulai-fingerprint-bundle`, `cmd/tulai-fingerprint-smoke`, `internal/appdata`, `internal/fingerprinttest` have no test files and compiled cleanly).
2. `go tool mygo generate && git diff --exit-code frontend/src/mygo.ts`: **PASS** (`frontend/src/mygo.ts` up to date, 0 diff).
3. `bun install --frozen-lockfile --cwd frontend && bun run --cwd frontend typecheck && bun run --cwd frontend test && bun run --cwd frontend build`: **PASS** (173 packages installed; `tsc --noEmit` clean; Vitest **7 test files / 136 tests passed**; Vite production build clean in 169ms).
4. `npm ci --prefix internal/fingerprint/driver --ignore-scripts --omit=dev --no-audit --no-fund && node --test internal/fingerprint/driver/*.test.mjs`: **PASS** (**19 / 19 tests passed**, 0 skipped).
5. `for f in $(find extension -name '*_test.js' | LC_ALL=C sort); do node "$f"; done`: **PASS** (`extension/doubao/page_test.js`, `extension/doubao/source_map_test.js`, `extension/download_test.js`, `extension/refuse_test.js` all passed).
6. `bash scripts/check-release-ci.test.sh && python3 -m unittest discover -s scripts -p '*_test.py'`: **PASS** (CI/release gate checks passed; **9 Python unittest cases passed**).

**Artifacts Created:**
- `docs/architecture/ARCHITECTURE_MAP.md`
- `docs/architecture/GOVERNANCE_PROGRESS.md`
- `docs/architecture/ADR-0001-architecture-governance.md`

---

## 4. 待确认 / Deferred

- **User WIP Sensitive Files**: `internal/strategy/jimeng.go`, `internal/cdp/jimeng_status.go`, `internal/strategy/js/composer.js`, `internal/strategy/js/hook.js`, and `internal/store/output_caps.go` have active WIP on `main`; defer refactoring inside those files until `main` WIP lands and Wave 3/4 alignment is confirmed.
- **`PRODUCT.md` Provider List Sync**: `PRODUCT.md` currently documents only `豆包` and `千问`, whereas the app supports 5 providers (`豆包`, `千问`, `千问国际`, `Gemini`, `即梦`). Confirm whether to update `PRODUCT.md` directly or after Wave 1A/1B land.
- **`backdrop-blur` Audit (`DESIGN.md` / `PRODUCT.md`)**: 12 `backdrop-blur` classes exist in 5 UI files (`Dialog.tsx`, `DropZoneOverlay.tsx`, `ImageEditStage.tsx`, `ImageEditBatchQueue.tsx`, `DotMatrixImageBox.tsx`). Confirm whether subtle `1px–2px` blurs on modal overlays / floating stage HUD pills are acceptable exceptions or should be replaced with solid tonal surfaces.
- **`internal/download` Scale**: `internal/download` accounts for 50,239 non-test LOC across 147 files. Beyond replacing the `crawl.go` 132-case switch with a registry (Wave 3), deeper per-site consolidation is deferred pending ROI review.
- **SQLite Fault-Injection Recovery Tests**: Noted in `docs/CORE_FLOW.md` §回归依据 as removed during the v0.1.34 UI migration; scheduled for Wave 5 restoration.
