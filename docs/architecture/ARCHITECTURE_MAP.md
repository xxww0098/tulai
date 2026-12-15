# Tulai Architecture Map

> Living architectural reference for `tulai` (界面标题「图来」).
> Sections 1–7 record Waves 1–6 from `f001c4f`. Section 8 tracks decisions and ownership reviewed against `v0.1.45` (`83b6f99`).

## 1. Module & Package Map

Codebase footprint after Wave 6 (`10ce5cf`, tracked `.go`, `.ts`, `.tsx`, `.js`, `.mjs`, `.css`, excluding `node_modules/` and `dist/`):
**760 files / 259,127 LOC** (**429 non-test files / 160,443 LOC**; **331 test files / 98,684 LOC**).

### 1.1 Entrypoints (`cmd/` — 6 non-test files / 593 LOC, 6 test files / 1,342 LOC)

| Package | Non-test (Files / LOC) | Test (Files / LOC) | Responsibility |
|---|---:|---:|---|
| `cmd/tulai` | 4 / 485 | 6 / 1,342 | Desktop entrypoint (`main.go` with `MYGO_GENERATE` fast-path), `ProductVersion` (`version.go`), embedded `Icon.png` (`ui_embed.go`), CLI `version`/`update` & Windows uninstall registry repair (`update.go`), `ui_test.go`, `arch_contract_test.go` (371 LOC) |
| `cmd/tulai-fingerprint-bundle` | 1 / 30 | 0 / 0 | Windows x64 Node/Playwright runtime bundle builder (`PrepareWindowsRuntimeBundle`) |
| `cmd/tulai-fingerprint-smoke` | 1 / 78 | 0 / 0 | Managed Fingerprint install & smoke runner |

### 1.2 Backend Packages (`internal/` — 319 non-test files / 118,793 LOC, 311 test files / 86,292 LOC)

| Package | Non-test (Files / LOC) | Test (Files / LOC) | Largest Non-test Files (LOC) | Responsibility |
|---|---:|---:|---|---|
| `internal/provider` | 1 / 222 | 1 / 143 | `provider.go` (222) | Zero-internal-dep canonical SSOT for the 5 AI providers (`doubao`, `qianwen`, `qwen_intl`, `gemini`, `jimeng`), method-derived SQLite/session keys, `ParseSettingKind`, and default limits |
| `internal/netproxy` | 1 / 52 | 1 / 52 | `proxy.go` (52) | Zero-internal-dep shared proxy env lookup (`EnvKeys`) & proxy URL parsing used by `browser`, `download`, `update` |
| `internal/appdata` | 1 / 16 | 0 / 0 | `appdata.go` (16) | OS-specific app data root resolution |
| `internal/logging` | 5 / 1,009 | 5 / 446 | `logging.go` | Ring-buffer structured logger, redaction, file sink |
| `internal/prompts` | 2 / 454 | 1 / 182 | `prompts.go` | User prompt templates & structured prompt parsing |
| `internal/imageedit` | 6 / 1,214 | 3 / 478 | `processor.go` | Pure Go image crop, resize, rotate, color/blur adjustments, AVIF/WebP/PNG/JPEG encode |
| `internal/images` | 2 / 757 | 2 / 404 | `watermark.go` (660) | Output validation, safe non-overwriting saves, watermark detection/removal |
| `internal/dedup` | 3 | 1 | `dedup.go`, `visual.go`, `scene.go` | Perceptual-hash (pHash), multi-scale OKLab/structure visual matcher, Harris+BRIEF+RANSAC same-scene matcher, medoid clustering & highest-res export |
| `internal/mcpserver` | 5 / 1049 | 1 / 381 | `jobs.go` (415), `tools.go` (227) | Loopback-only MCP Streamable HTTP service (`modelcontextprotocol/go-sdk`) with Bearer token auth, reference image staging (paths or base64, ≤6 × 20 MiB) and a FIFO job queue; execution goes through the `Runner` interface implemented by `internal/ui/mcp_ops.go`, so it imports only `images` and `logging` (leaf rule in `TestPackageDependencyBoundaries`) |
| `internal/rename` | 10 / 861 | 4 / 551 | — | 5-mode batch file renaming (find/replace, insert, sequence, line-edit, AI naming) + conflict check + undo |
| `internal/store` | 4 / 1,680 | 11 / 1,553 | `store.go` (1,026), `session.go` (315), `output_caps.go` (318) | Forward-only SQLite config & session persistence (`modernc.org/sqlite`, `sync.Mutex`), canonical `<key>_<id>` settings, `SessionPageKey`, account quota/health/output-caps |
| `internal/fingerprint` | 12 / 3,377 | 9 / 2,615 | `install.go` (674), `process.go` (394), `driver/bridge.mjs` (1,629) | Managed `fingerprint-chromium` install, Node/Playwright private-pipe driver (`bridge.mjs`), canonical `Version`/`Endpoint`/`Supported`/`Installed`/`Ensure` API (all 5 legacy `Fingerprint*` aliases and `browser-path` fallback deleted) |
| `internal/fingerprinttest` | 1 / 80 | 0 / 0 | `browser.go` (80) | Isolated Fingerprint test fixture helper (`t.TempDir` / `TULAI_FINGERPRINT_TEST_DATA`) |
| `internal/browser` | 6 / 929 | 9 / 971 | — | `browser.Manager` account process lifecycle, serialized launch, proxy env via `netproxy`, exit observation |
| `internal/cdp` | 18 / 6,932 | 20 / 4,663 | `output_caps.go` (924), `jimeng_status.go` (858), `gemini_status.go` (713), `loginprobe.go` (693), `open.go` (690) | High-level CDP session (`tulaiBridge`), login/quota/output-caps probes, mouse/upload/pageview, Baxia handling |
| `internal/captcha` | 11 / 2,205 | 6 / 644 | — | CAPTCHA solvers (`free`, `custom` VLM, `ikunocr`) & Baxia slider automation |
| `internal/strategy` | 15 / 9,632 | 22 / 7,178 | `history.go` (1,162), `strategy.go` (1,140), `jimeng.go` (700), `gemini.go` (678), `qianwen.go` (539), `qwen_intl.go` (523), `doubao.go` (185), `js/hook.js` (1,771) | Provider page automation split per provider (with `platforms.go` deleted), shared base helpers, history cleanup, JS hook/composer |
| `internal/download` | 151 / 50,109 | 148 / 43,452 | `qzone.go` (1,341), `rendered_capture.go` (855), `twitter.go` (841), `downloader.go` (744), `tiktok.go` (737), `rendered_session.go` (567), `rendered_transport.go` (264), `site_routes.go` (194), `rendered_assistant.go` (187) | Direct/crawled/browser-captured downloading across 130+ extractors routed via `siteRoutes` (`site_routes.go`) and cohesive rendered seams (`rendered_*.go`; `rendered.go` deleted) |
| `internal/tasks` | 23 / 8,589 | 36 / 10,599 | `platform_run.go` (1,043), `execute.go` (932), `engine.go` (893), `result_store.go` (827), `selfheal.go` (655), `scheduler.go` (381) | Batch queue execution engine split along cohesive seams (`engine`, `execute`, `result_store`, `scheduler`, `platform_run`), account rotation, wash, fission, recovery |
| `internal/update` | 11 / 5,035 | 6 / 3,028 | `race.go` (1,328), `install.go` (1,247), `fetch.go` (835) | GitHub Releases updater, mirror racing, SHA-256 verification, OS-specific install/rollback |
| `internal/ui` | 38 / 24,453 | 26 / 8,683 | `controller.go` (1,844), `workbench_ops.go` (1,589), `imageedit_state.go` (1,435), `browser_ops.go` (1,370), `bridge_workbench.go` (1,235), `download_tasks.go` (1,185), `download_ops.go` (1,044), `account_status_sync.go` (820), `browser_drawer.go` (540), `workbench_view.go` (502), `workbench_output.go` (495), `account_quota_view.go` (471), `browser_login.go` (459), `workbench_session.go` (446), `prompt_parts.go` (164) | Controller Actor (`App` with 6 embedded domain sub-state structs + provider map), `DesktopHost`, 9 MyGo IPC services (`bridge_*.go`), `tulaimedia` HTTP protocol handler, `arch_contract_test.go` (73) |

### 1.3 Embedded Page Extensions (`extension/` — 7 non-test files / 3,891 LOC, 5 test files / 2,342 LOC)

- `extension/bundle.go` (182 LOC): Embeds JS assets into the Go binary for isolated-world CDP injection.
- `extension/doubao/`: `page.js` (2,456 LOC), `source_map.js` (511 LOC), `raw.js` (128 LOC) + tests (`page_test.js`, `source_map_test.js`).
- `extension/download/`: `content.js` (365 LOC), `temu.js` (228 LOC) + `download_test.js` (430 LOC).
- `extension/refuse.js` (21 LOC) + `refuse_test.js` (34 LOC).
- Qwen Studio wash uses the official image editor to upload before switching to Create Image. It binds the generated preview to the submitted user message while the provisional response ID changes. [Qwen Studio wash strategy](../../internal/strategy/qwen_intl.go)

### 1.4 Frontend Application (`frontend/src/` — 97 non-test files / 37,504 LOC, 9 test files / 8,876 LOC)

- **Shell & Store**: `App.tsx` (187 LOC — down from 906), `main.tsx` (13 LOC), `mygo.ts` (1,395 LOC, **generated**), `store/index.ts` (726 LOC), `store/types.ts` (201 LOC).
- **Pages (`pages/` — 9 files / 5,399 LOC)**: `WorkbenchPage.tsx` (1,291), `ImageEditPage.tsx` (1,038), `DownloadPage.tsx` (989), `DedupPage.tsx` (544), `BrowserPage.tsx` (528 — down from 2,419), `PromptsPage.tsx` (400 — down from 1,360), `SettingsPage.tsx` (281 — down from 1,499), `WizardView.tsx` (232), `RenamePage.tsx` (96).
- **Domain Components (`components/` — 22,728 LOC across 62 files)**:
  - Root Shell & Overlays (8 files / 3,168 LOC): `HoverPreview.tsx` (786), `SidebarRail.tsx` (571), `primitives.tsx` (477), `LogDrawer.tsx` (406), `BrowserStage.tsx` (358), `BrowserDrawer.tsx` (357), `UpdateNoticeBanner.tsx` (169), `ShellActions.tsx` (44).
  - `workbench/` (8 files / 3,490 LOC): `ResultGrid.tsx` (723), `WorkbenchDialogs.tsx` (681), `AccountLaneRow.tsx` (647), `ResultTileCard.tsx` (503), `AccountPoolHeader.tsx` (464), `AccountLanes.tsx` (254), `LinePromptEditor.tsx` (146), `GenerationStageCard.tsx` (72).
  - `imageedit/` (6 files / 4,304 LOC): `ImageEditBatchQueue.tsx` (1,271), `ImageEditStage.tsx` (1,007), `ImageEditInspector.tsx` (921), `ImageEditCropOverlay.tsx` (539), `ImageEditCanvasToolbar.tsx` (306), `ImageEditDialogs.tsx` (260).
  - `rename/` (5 files / 1,980 LOC): `RenameRulePanels.tsx` (1,249), `RenamePreviewTable.tsx` (245), `RenameFooterBar.tsx` (194), `renameHelpers.ts` (161), `RenameModeTabs.tsx` (131).
  - `download/` (5 files / 2,174 LOC): `DownloadDialogs.tsx` (1,021), `DownloadTaskRow.tsx` (443), `downloadFormat.ts` (380), `DownloadInspector.tsx` (301), `siteIcons.ts` (29).
  - `browser/` (7 files / 3,079 LOC): `BrowserAccountTable.tsx` (956), `BrowserAccountDialogs.tsx` (663), `AccountColumnHeader.tsx` (601), `BrowserToolbar.tsx` (348), `accountTableFilterSort.ts` (301), `BrowserRuntimeCard.tsx` (112), `FingerprintDialog.tsx` (98).
  - `prompts/` (4 files / 1,247 LOC): `PromptEditorPane.tsx` (517), `PromptCreateDialog.tsx` (335), `PromptDirectoryPane.tsx` (258), `promptBlocks.ts` (137).
  - `settings/` (5 files / 1,280 LOC): `GeneralOutputTab.tsx` (344), `AboutUpdateTab.tsx` (326), `NetworkAdvancedTab.tsx` (321), `AccountsTasksTab.tsx` (175), `SyncedSettingInput.tsx` (114).
  - `dotmatrix/` (2 files / 634 LOC): `DotMatrixImageBox.tsx` (520), `StatusSheenLine.tsx` (114).
  - `ui/` (17 files / 2,597 LOC): Radix + Tailwind primitives (`Tooltip.tsx` 811, `Menu.tsx` 237, `Icon.tsx` 208, `Tabs.tsx` 164, `Button.tsx` 147, `Toaster.tsx` 138, `Dialog.tsx` 122, `Input.tsx` 115, `Select.tsx` 113, `Badge.tsx` 89, `VirtualList.tsx` 86, `Progress.tsx` 85, `Checkbox.tsx` 68, `Switch.tsx` 67, `Slider.tsx` 62, `index.ts` 49, `DropZoneOverlay.tsx` 36).
- **Libraries (`lib/` — 14 files / 4,805 LOC)**: `accountQuota.ts` (793 — replaces deleted `qwenStatus.ts`), `hoverIntent.ts` (277), `ipc.ts` (274 — canonical IPC + `getRuntimePlatform()`), `updateProgress.ts` (199), `providers.ts` (184 — 5-provider SSOT), `useSyncedDraft.ts` (177), `shortcuts.ts` (147), `assets.ts` (133), `browserRuntime.ts` (61), `cn.ts` (6), plus `dotmatrix/` (`engine.ts` 1,223, `shaders.ts` 839, `config.ts` 362, `imageLoader.ts` 130).
- **Styles (`styles/` — 2 files / 825 LOC)**: `global.css` (555), `tokens.css` (270).
- **Architecture & Unit Tests (`__tests__/` — 9 files / 8,876 LOC)**: adds `lib-arch.test.tsx` (220) and `architecture.test.ts` (133).

---

## 2. Go Package Dependency DAG

Verified via `go list -f '{{.ImportPath}} -> {{.Imports}}' ./cmd/... ./internal/...` and enforced by `cmd/tulai/arch_contract_test.go` (`TestPackageDependencyBoundaries`):
Package-level imports form a **strict DAG (0 inter-package cycles)**, with canonical zero-internal-dependency SSOT leaves `internal/provider` and `internal/netproxy`.

```mermaid
flowchart TD
    cmd_tulai["cmd/tulai"] --> ui["internal/ui"]
    cmd_tulai --> tasks["internal/tasks"]
    cmd_tulai --> browser["internal/browser"]
    cmd_tulai --> store["internal/store"]
    cmd_tulai --> update["internal/update"]
    cmd_tulai --> appdata["internal/appdata"]
    cmd_tulai --> logging["internal/logging"]

    cmd_bundle["cmd/tulai-fingerprint-bundle"] --> fingerprint["internal/fingerprint"]
    cmd_smoke["cmd/tulai-fingerprint-smoke"] --> browser
    cmd_smoke --> cdp["internal/cdp"]
    cmd_smoke --> fingerprint

    ui --> browser
    ui --> captcha["internal/captcha"]
    ui --> cdp
    ui --> dedup["internal/dedup"]
    ui --> download["internal/download"]
    ui --> fingerprint
    ui --> imageedit["internal/imageedit"]
    ui --> images["internal/images"]
    ui --> logging
    ui --> mcpserver["internal/mcpserver"]
    ui --> prompts["internal/prompts"]
    ui --> provider["internal/provider"]
    ui --> rename["internal/rename"]
    ui --> store
    ui --> strategy["internal/strategy"]
    ui --> tasks
    ui --> update

    tasks --> browser
    tasks --> captcha
    tasks --> cdp
    tasks --> dedup
    tasks --> download
    tasks --> images
    tasks --> logging
    tasks --> prompts
    tasks --> provider
    tasks --> store
    tasks --> strategy

    dedup --> images
    mcpserver --> images
    mcpserver --> logging

    strategy --> captcha
    strategy --> cdp
    strategy --> extension["extension (embed)"]
    strategy --> logging
    strategy --> provider

    download --> browser
    download --> fingerprint
    download --> netproxy["internal/netproxy"]
    download --> extension

    browser --> appdata
    browser --> fingerprint
    browser --> logging
    browser --> netproxy
    browser --> provider
    browser --> store

    update --> netproxy

    captcha --> cdp
    captcha --> logging

    cdp --> extension
    cdp --> fingerprint
    cdp --> logging
    cdp --> provider
    cdp --> store

    store --> logging
    store --> provider

    fptest["internal/fingerprinttest"] --> appdata
    fptest --> fingerprint
```

Leaf packages with **zero internal tulai imports** include `internal/provider`, `internal/netproxy`, `internal/appdata`, `internal/fingerprint`, `internal/imageedit`, `internal/images`, `internal/logging`, `internal/prompts`, `internal/rename`, and `extension`.

---

## 3. State Ownership Map

| Layer | Owner | Backing Store / Mechanism | Owned State |
|---|---|---|---|
| **Persistent Config & Sessions** | `internal/store.Store` | SQLite (`database/config.db`, `modernc.org/sqlite`, `sync.Mutex`) | 6 tables: `browsers` (accounts, profile dirs, proxy, health, cooldown, daily counts, quota/credits snapshot), `settings` (key/value prefs, defaults in `store.go`), `prompts` (templates), `sessions` (gen/wash/fission active session pointers & params), `session_tasks` (per-task prompt, source, account, status, commit boundary, outputs), `session_sources` (source files & wash status) |
| **Application Controller** | `internal/ui.App` | Single-goroutine actor (`StartActor` / `call` / `callValue` in `actor.go`) + `mu sync.Mutex` | **127 struct fields** (down from 336): 9 IPC service delegates, `DesktopHost`, `MediaHandler` buffers (`mediaMu`), coalesced topic watchers (`watchersMu`), per-provider config map keyed by `provider.ID`, and 6 embedded domain sub-state structs (`runtimeState`, `downloadState`, `promptState`, `browserMgrState`, `updateState`, `wizardState`) |
| **Batch Execution Runtime** | `internal/tasks.Engine` | `mu sync.Mutex`, `liveMu sync.Mutex`, `fissionMu sync.Mutex`, `sync.Map` | Active queue (`QueueView`), active CDP sessions (`backend:platform:browserID`), `washChats`, `pendingDeleteChats`, `runBrowsers`, `unavailableEngines`, lazy `srcHashCache`/`srcSigs`, `liveConcurrency`, `slotSched` & lane clocks, `jimengLiveCost` |
| **Browser Process Pool** | `internal/browser.Manager` | Managed `fingerprint.Process` handles | Live `fingerprint-chromium` processes, `BrowserData/Fingerprint/` & `BrowserData/DownloadBrowser/` profiles, serialized launches, process exit callbacks |
| **Frontend View Store** | `frontend/src/store/index.ts` | Zustand `useAppStore` + topic invalidation (`tulai:topics`) | Slices: `shell`, `workbench`, `promptParts`, `browser`, `prompts`, `dedup`, `download`, `rename`, `imageEdit`, `settings`, `browserDrawer`, `logs`, `wizard`, `loadingPages`, `lastWorkbenchTab`, `accountListLeft`, `dismissedSharedExitHints`; guarded by monotonic sequence numbers to prevent stale out-of-order IPC overwrites |
| **Draft & Input Buffers** | `frontend/src/lib/useSyncedDraft.ts` | Component-local draft refs + IME `compositionstart/end` | Uncommitted CJK IME / debounced text edits before flushing to Go IPC |

---

## 4. Duplication & Coupling Resolution Status

| Baseline Area | Baseline State (`f001c4f`) | Post-Wave-5A State (`99748de`) |
|---|---|---|
| **4.1 Frontend IPC Wrappers** | 9 local `fireIpc` / `runIpc` / `invokeSafe` clones + stray `mygo-runtime` import in `lib/assets.ts` | **Resolved**: **0** local wrappers; canonical `safeIpcCall`, `fireIpc`, `invokeIpc`, `isMyGoRuntime`, `getRuntimePlatform` in `frontend/src/lib/ipc.ts` (enforced by `architecture.test.ts`) |
| **4.2 Quota & Status Duplication** | `qwenStatus.ts` (861 LOC, duplicate pool structs) & `qwen_status.go` (1,498 LOC) | **Resolved**: `qwenStatus.ts` deleted -> `frontend/src/lib/accountQuota.ts` (793 LOC); `qwen_status.go` deleted -> `account_quota_view.go` (471 LOC) + `account_status_sync.go` (820 LOC) |
| **4.3 Provider Scatter & DTO Duplication** | Scattered across 38 Go files, flat SQLite keys & 28 flat per-provider DTO fields (`Doubao`..`Jimeng`) | **Resolved (Waves 1A & 6B–6C)**: `internal/provider` method-derived keys + `frontend/src/lib/providers.ts`; forward-only `SettingsStateDTO.Providers` / `BrowserStateDTO.Providers` (`map[string]ProviderSettingDTO`), `WorkbenchStateDTO.EnabledProviders` (`map[string]bool`), `SettingsService.SetProviderSetting`, and reflection/AST guards (`cmd/tulai/arch_contract_test.go`, `internal/ui/arch_contract_test.go`) |
| **4.4 Prod `*Bridge` Test Shims** | 24 package-private `*Bridge()` wrappers compiled into `internal/ui/bridge_*.go` | **Resolved**: **0** non-test `*Bridge()` funcs; moved to `internal/ui/bridge_test_helpers_test.go` (enforced by `arch_contract_test.go`) |
| **4.5 `internal/fingerprint` Aliases** | 5 redundant aliases/wrappers (`Version`, `Supported`/`FingerprintSupported`, `Installed`/`InstalledFingerprint`, `Ensure`/`EnsureFingerprint`, `Endpoint`/`FingerprintEndpoint`) | **Resolved (Waves 2A & 6A)**: All 5 `Fingerprint*` aliases (`FingerprintSupported`, `InstalledFingerprint`, `EnsureFingerprint`, `FingerprintVersion`, `FingerprintEndpoint`) and `browser-path` fallback removed and forbidden by `arch_contract_test.go` |
| **4.6 `internal/cdp` Coupling** | Shadowed `runtime`/`input` package imports & tightly coupled status/probe calls | **Partially cleaned**: `client.go` switched `input`/`runtime` to `cdprotoInput`/`cdprotoRuntime` (`4c0d226`); remaining intra-package `Session`/`Client` methods across `internal/cdp/*.go` stay cohesive within the same package |
| **4.7 `internal/download/crawl.go`** | 132-case `switch` monolith in `Discover()`; `rendered.go` (1,906 LOC) | **Resolved**: Declarative `siteRoutes` table in `site_routes.go` (194 LOC); `rendered.go` split into `rendered_{session,capture,assistant,transport}.go` |
| **4.8 Frontend Hardcoded Hexes** | 348 non-test hex occurrences (270 outside `tokens.css`+`global.css`) | **Resolved**: **166** total non-test hexes (`tokens.css`: 158, `global.css`: 0, `lib/dotmatrix/{engine,shaders}.ts`: 8), **0** in `App.tsx`, `pages/`, `components/` (enforced by `architecture.test.ts`) |

---

## 5. Technical Scheme Inventory

| Capability | Scheme / Library | Canonical Location |
|---|---|---|
| Desktop WebView Shell | Go `1.27.4` (`CGO_ENABLED=0`) + `github.com/egoist/mygo v0.10.0` | `cmd/tulai/main.go`, `mygo.json`, `internal/ui/host.go` |
| Bindings Generation | `MYGO_GENERATE` fast-path (`RegisterBindingsOnly`) -> `frontend/src/mygo.ts` | `cmd/tulai/main.go`, `internal/ui/host.go` |
| Concurrency & IPC | Single-goroutine Controller Actor (`StartActor`/`call`) + 9 `mygo.BindAs` services + coalesced `tulai:topics` + `tulai:file-drop` | `internal/ui/actor.go`, `internal/ui/bridge_*.go`, `frontend/src/lib/ipc.ts` |
| Provider & Proxy SSOT | Pure-stdlib `internal/provider` <-> `frontend/src/lib/providers.ts`; shared proxy parser `internal/netproxy` | `internal/provider/provider.go`, `frontend/src/lib/providers.ts`, `internal/netproxy/proxy.go` |
| Local Media Delivery | `tulaimedia` custom protocol (`http://tulaimedia.localhost` on Windows, `tulaimedia://localhost` on macOS/Linux), opaque tokens, 64 MiB LRU thumb cache | `internal/ui/media_handler.go`, `frontend/src/lib/assets.ts` |
| Managed Browser | `fingerprintkernel` + `fingerprint-chromium` + Node/Playwright `bridge.mjs` over private stdin/stdout JSON pipe + isolated-world `tulaiBridge` | `internal/fingerprint/`, `internal/cdp/client.go`, `internal/browser/` |
| Persistence | Pure Go SQLite (`modernc.org/sqlite`) | `internal/store/store.go` |
| Frontend State & UI | React 19 + Vite 6 (Rolldown) + Tailwind CSS v4 + Zustand 5 + Radix UI + `@tanstack/react-virtual` | `frontend/src/store/index.ts`, `frontend/src/components/ui/`, `frontend/src/styles/tokens.css` |
| CJK IME & Shortcuts | `useSyncedDraft` composition-safe debounced draft sync; prioritized `Esc` stack (`50..10`) | `frontend/src/lib/useSyncedDraft.ts`, `frontend/src/lib/shortcuts.ts` |
| Visual Effects & Canvas | Custom WebGL/Canvas DotMatrix engine & shaders | `frontend/src/lib/dotmatrix/` |
| Enforceable Architecture Guards | Go AST boundaries/SSOT/hygiene contract tests & Vitest static architecture guards | `cmd/tulai/arch_contract_test.go`, `internal/ui/arch_contract_test.go`, `frontend/src/__tests__/architecture.test.ts` |

---

## 6. Non-Test `os.Getenv` Registry (AST-Allowlisted)

All **24** non-test `os.Getenv` call sites across `cmd/` and `internal/` (explicitly allowlisted by `TestProductionHygieneGuards` in `cmd/tulai/arch_contract_test.go`):

| Env Var | File:Line | Purpose |
|---|---|---|
| `MYGO_GENERATE` | `cmd/tulai/main.go:25` | Fast-path binding extraction without DB/browser init |
| `TULAI_UPDATE_MIRROR` | `cmd/tulai/update.go:229` | Override release update mirror URL |
| (proxy env lookup via `os.Getenv` func) | `cmd/tulai/update.go:235,239,249` | Passed to `browser.ProxyServer` for CLI update proxy resolution |
| (proxy env lookup via `os.Getenv` func) | `internal/browser/proxy.go:38,43,51` | Global/custom proxy env lookup delegating to `netproxy.EnvKeys` |
| `netproxy.EnvKeys` dynamic loop | `internal/netproxy/proxy.go:24` | Canonical proxy env precedence (`HTTPS_PROXY`, `https_proxy`, `ALL_PROXY`, `all_proxy`, `HTTP_PROXY`, `http_proxy`) |
| `DISPLAY` | `internal/cdp/open.go:640` | Linux X11 display check before headed window launch |
| `DISPLAY` | `internal/captcha/baxia_x11.go:18,100,113` | X11 display forwarding & availability check for Baxia solver |
| `TULAI_BAXIA_SOLVE` | `internal/captcha/baxia.go:37` | Disable Baxia auto-solve when `"0"` |
| `TULAI_BAXIA_X11` | `internal/captcha/baxia_x11.go:110` | Disable Baxia X11 helper when `"0"` |
| `TULAI_FINGERPRINT_ACCOUNT` | `internal/captcha/baxia.go:230` | Account profile override in Baxia helper |
| `TULAI_FINGERPRINT_MIRROR` | `internal/fingerprint/fingerprint.go:71` | Override Fingerprint download mirrors (`off`/`none` or CSV) |
| `TULAI_FINGERPRINT_ARCHIVE` | `internal/fingerprint/fingerprint.go:143` | Use local Fingerprint archive instead of network download |
| `TULAI_FINGERPRINT_TEST_DATA` | `internal/fingerprinttest/browser.go:31` | Shared test-fixture data root (test-support package, non-`_test.go`) |
| `SystemRoot` / `WINDIR` | `internal/update/detach_windows.go:44,46` | Locate Windows `cmd.exe` / system directory for detached update |
| `XDG_DATA_HOME` | `internal/update/install.go:593` | Linux XDG desktop/icon install path |
| `APPIMAGE` | `internal/update/rollback.go:21,88` | Linux AppImage self-path detection for rollback |

---

## 7. 12-Dimension Spec Deviation Ledger (Post-Wave-5A Status)

| # | Dimension | Original Baseline Deviation | Post-Wave-5A / 5B Status |
|---|---|---|---|
| 1 | **Provider SSOT & Product Doc** | 5 providers scattered across 38 Go files; `PRODUCT.md`/`AGENTS.md` incomplete; `QwenIntl` omitted `"browsers"` emit | **Resolved**: `internal/provider` + `frontend/src/lib/providers.ts` enforced 1:1; `"browsers"` emit fixed & tested; `PRODUCT.md`/`AGENTS.md` synced (Wave 5B) |
| 2 | **Frontend IPC Canonicalization** | 9 duplicate local wrappers outside `lib/ipc.ts` | **Resolved**: 0 local wrappers; `getRuntimePlatform` moved to `lib/ipc.ts`; guarded by `architecture.test.ts` |
| 3 | **Frontend Quota/Status Unification** | `qwenStatus.ts` (861 LOC) with Qwen naming & duplicate structs | **Resolved**: `accountQuota.ts` (`AccountQuotaLike`, `CreditPoolSummary`); `qwenStatus.ts` deleted & forbidden |
| 4 | **Design Tokens vs Hardcoded Hex** | 270 hex literals outside `tokens.css`/`global.css` | **Resolved**: 0 hex literals in `App.tsx`, `pages/`, `components/` (8 shader/canvas hexes remain in `lib/dotmatrix/{engine,shaders}.ts`) |
| 5 | **Anti-Glassmorphism Rule** | 12 `backdrop-blur` classes across 5 UI files | **Deferred for Design Review**: intentional subtle `backdrop-blur` on modal/stage overlays (`Dialog.tsx`, `DropZoneOverlay.tsx`, `ImageEditStage.tsx`, `ImageEditBatchQueue.tsx`, `DotMatrixImageBox.tsx`) retained for legibility |
| 6 | **Media Origin Handling** | Literal `tulaimedia://` fallback/checks in `store/types.ts` and `lib/assets.ts` | **Contained & Enforced**: Centralized exclusively in `lib/assets.ts` & `store/types.ts` fallback; guarded elsewhere by `architecture.test.ts` |
| 7 | **Controller Actor & State Size** | `ui.App` 336 struct fields; monolithic `controller.go`, `workbench_ops.go`, `browser_ops.go`, `BrowserPage.tsx`, etc. | **Significantly Reduced**: `ui.App` reduced to **127 fields** (6 embedded sub-states + provider map); large backend/UI monoliths decomposed; remaining >1,000 LOC files reduced from 34 to 25 |
| 8 | **Production Test Shims (`*Bridge`)** | 24 `*Bridge` shims in `internal/ui/bridge_*.go` | **Resolved**: Moved to `bridge_test_helpers_test.go`; forbidden in non-test code by `arch_contract_test.go` |
| 9 | **Fingerprint Compatibility Aliases** | 5 redundant aliases/wrappers + `browser-path` fallback in `internal/fingerprint` | **Resolved (`4c0d226`, `1c6ff77`)**: All 5 `Fingerprint*` aliases (`Version`/`Endpoint`/`Supported`/`Installed`/`Ensure` canonicalized) and `browser-path` fallback deleted and forbidden in `arch_contract_test.go` |
| 10 | **Intra-package Coupling (`cdp`)** | Shadowed package aliases & high cross-file coupling in `internal/cdp` | **Partially Cleaned**: `client.go` import aliases cleaned; deeper per-status split in `internal/cdp` deferred while `main` Jimeng WIP is active |
| 11 | **Site Extractor Routing (`crawl.go`)** | 132-case `switch` monolith + 1,906 LOC `rendered.go` | **Resolved**: Declarative `siteRoutes` table (`site_routes.go`) + cohesive `rendered_{session,capture,assistant,transport}.go` |
| 12 | **Recovery Test Parity (`CORE_FLOW.md`)** | SQLite fault-injection session recovery tests noted as pending migration | **Deferred**: Documented in `GOVERNANCE_PROGRESS.md` §6 for dedicated fault-injection harness wave |

## 8. Wave 7 ownership and dependency review

On the macOS build of `e975aa7`, `go list ./...` reported 24 packages and 64 direct imports between them. Every edge matched the diagram in §2. The production Vite entry went from five circular-import diagnostics to zero after test teardown took ownership of the store and result-grid reset. The production build enforces this boundary on resolved static imports. The [task pool](GOVERNANCE_PROGRESS.md#wave-7) tracks the changes since `83b6f99`.

| Concern | Owner and interface | Constraint checked in this review |
|---|---|---|
| UI and design system | Pages compose domain components and shared primitives. Semantic colors live in `styles/tokens.css`. | Keep existing interactions, presets, overlays and keyboard behavior. |
| Frontend state and IPC | The Go actor publishes invalidations. Zustand selects reads in `startTabRefreshes` and fetches snapshots through `lib/ipc.ts`. | Navigation and invalidation share the page dependencies. Request sequence numbers protect each slice from late replies. [ADR-0004](ADR-0004-frontend-state-routing.md) |
| Runtime task state | `tasks.Engine` owns the live queue. The controller's `workspaceQueue` selects the queue for the current provider, page and phase of the run. | The view and initial save both use the preparation queue until the new run supplies a live view. [ADR-0005](ADR-0005-workspace-snapshots.md) |
| Jimeng model selection | The task strategy, credit probe and output-capability probe share `internal/cdp/jimeng_select.go` for both the combobox and the button that opens a model panel. | The toolbar must confirm the requested model before submission or a model-specific probe proceeds. |
| Storage and recovery | `store.Store` reads and writes the session header, tasks and sources in one transaction. The actor retains the last saved task timestamps for each workspace. | Reopening, removing a row, undoing a rewash or rolling back preparation preserve the surviving task times. A read failure protects only the affected workspace and its page settings. |
| Error handling and retry | `tasks.Task` owns failure classification and group eligibility. The Workbench service binds each UI retry or result-inspection action to the displayed records. | A late click expires after the workspace, records or run change. Interrupted submissions and unmatched wash outputs require individual review. [Core flow](../CORE_FLOW.md) |
| Settings and environment | The Go provider registry and scheduler own the generated client catalog. React owns branding, SQLite owns saved settings and `netproxy` owns proxy configuration. | Fresh and partial browser, settings and workbench snapshots use the same default values. [ADR-0006](ADR-0006-provider-catalog.md) |
| Local access and caches | `DesktopHost` owns native dialogs and file-opening operations. `MediaHandler` maps opaque tokens to local media and owns the thumbnail cache. | Result inspection opens the recorded directory after leaving the actor. Media URLs and small list thumbnails use the existing platform-specific protocol. |
| Logs and account identity | `logging` owns redaction and sinks. The browser manager owns account profile lifetimes. The controller exposes a page-level recovery message and logs the SQLite diagnostic. | Database recovery tests use temporary stores. Managed account and download profiles have separate owners and paths. |
| Build and test | CI runs package boundaries, race tests, binding generation, frontend tests/build, driver, extension and release-script suites. | Build-time runtime-import checks must see actual resolved modules, including aliases and barrels. |
