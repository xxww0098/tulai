# Tulai Architecture Map

> Living architectural reference for `tulai` (界面标题「图来」).
> Baseline commit: `f001c4f` (`v0.1.44`) on branch `refactor/arch-governance`.

## 1. Module & Package Map

Codebase footprint (tracked `.go`, `.ts`, `.tsx`, `.js`, `.mjs`, `.css`, excluding `node_modules/` and `dist/`):
**712 files / 257,251 LOC** (**397 non-test files / 159,717 LOC**; **315 test files / 97,534 LOC**).

### 1.1 Entrypoints (`cmd/` — 6 non-test files / 593 LOC, 5 test files / 971 LOC)

| Package | Non-test (Files / LOC) | Test (Files / LOC) | Responsibility |
|---|---:|---:|---|
| `cmd/tulai` | 4 / 485 | 5 / 971 | Desktop entrypoint (`main.go` with `MYGO_GENERATE` fast-path), `ProductVersion` (`version.go`), embedded `Icon.png` (`ui_embed.go`), CLI `version`/`update` & Windows uninstall registry repair (`update.go`) |
| `cmd/tulai-fingerprint-bundle` | 1 / 30 | 0 / 0 | Windows x64 Node/Playwright runtime bundle builder (`PrepareWindowsRuntimeBundle`) |
| `cmd/tulai-fingerprint-smoke` | 1 / 78 | 0 / 0 | Managed Fingerprint install & smoke runner |

### 1.2 Backend Packages (`internal/` — 308 non-test files / 118,973 LOC, 298 test files / 85,698 LOC)

| Package | Non-test (Files / LOC) | Test (Files / LOC) | Largest Non-test File (LOC) | Responsibility |
|---|---:|---:|---|---|
| `internal/appdata` | 1 / 16 | 0 / 0 | `appdata.go` (16) | OS-specific app data root resolution |
| `internal/logging` | 5 / 1,009 | 5 / 446 | `logging.go` | Ring-buffer structured logger, redaction, file sink |
| `internal/prompts` | 2 / 454 | 1 / 182 | `prompts.go` | User prompt templates & structured prompt parsing |
| `internal/imageedit` | 6 / 1,214 | 3 / 478 | `processor.go` | Pure Go image crop, resize, rotate, color/blur adjustments, AVIF/WebP/PNG/JPEG encode |
| `internal/images` | 2 / 757 | 2 / 404 | `watermark.go` (660) | Output validation, safe non-overwriting saves, watermark detection/removal |
| `internal/dedup` | 1 / 888 | 1 / 472 | `dedup.go` (888) | Perceptual-hash (pHash) visual similarity grouping & highest-res export |
| `internal/rename` | 10 / 861 | 4 / 551 | — | 5-mode batch file renaming (find/replace, insert, sequence, line-edit, AI naming) + conflict check + undo |
| `internal/store` | 4 / 1,855 | 11 / 1,681 | `store.go` (1,170) | SQLite config & session persistence (`modernc.org/sqlite`), account quota/health/output-caps |
| `internal/fingerprint` | 12 / 3,403 | 9 / 2,612 | `install.go` (685), `driver/bridge.mjs` (1,629) | Managed `fingerprint-chromium` install, Node/Playwright private-pipe driver (`bridge.mjs`), `Process`/`Page` CDP relay |
| `internal/fingerprinttest` | 1 / 80 | 0 / 0 | `browser.go` (80) | Isolated Fingerprint test fixture helper (`t.TempDir` / `TULAI_FINGERPRINT_TEST_DATA`) |
| `internal/browser` | 6 / 947 | 9 / 970 | — | `browser.Manager` account process lifecycle, serialized launch, proxy env, exit observation |
| `internal/cdp` | 18 / 6,948 | 20 / 4,663 | `output_caps.go` (924), `jimeng_status.go` (858), `gemini_status.go` (713), `loginprobe.go` (703), `open.go` (697), `client.go` (682) | High-level CDP session (`tulaiBridge`), login/quota/output-caps probes, mouse/upload/pageview, Baxia handling |
| `internal/captcha` | 11 / 2,205 | 6 / 644 | — | CAPTCHA solvers (`free`, `custom` VLM, `ikunocr`) & Baxia slider automation |
| `internal/strategy` | 12 / 9,666 | 22 / 7,178 | `platforms.go` (1,970), `js/hook.js` (1,771), `history.go` (1,162), `strategy.go` (1,129), `js/composer.js` (947) | Provider page automation (Doubao, Qwen, Qwen Intl, Gemini, Jimeng), history cleanup, JS hook/composer |
| `internal/download` | 147 / 50,239 | 147 / 43,348 | `rendered.go` (1,906), `qzone.go` (1,341), `crawl.go` (968) | Direct/crawled/browser-captured image downloading across 130+ site extractors |
| `internal/tasks` | 20 / 8,537 | 36 / 10,599 | `engine.go` (2,617), `platform_run.go` (1,414) | Batch queue execution engine, concurrency/slot scheduling, account rotation, wash quality, fission, recovery |
| `internal/update` | 11 / 5,059 | 6 / 3,028 | `race.go` (1,328), `install.go` (1,247), `fetch.go` (835) | GitHub Releases updater, mirror racing, SHA-256 verification, OS-specific install/rollback |
| `internal/ui` | 31 / 24,835 | 24 / 8,442 | `workbench_ops.go` (2,532), `browser_ops.go` (2,283), `controller.go` (2,071), `bridge_workbench.go` (1,816), `qwen_status.go` (1,498), `imageedit_state.go` (1,435), `download_tasks.go` (1,185), `download_ops.go` (1,010), `bridge_browser.go` (1,003) | Controller Actor (`App`), `DesktopHost`, 9 MyGo IPC services (`bridge_*.go`), domain `*_ops.go`, `tulaimedia` HTTP protocol handler |

### 1.3 Embedded Page Extensions (`extension/` — 7 non-test files / 3,891 LOC, 5 test files / 2,342 LOC)

- `extension/bundle.go` (182 LOC): Embeds JS assets into the Go binary for isolated-world CDP injection.
- `extension/doubao/`: `page.js` (2,456 LOC), `source_map.js` (511 LOC), `raw.js` (128 LOC) + tests (`page_test.js`, `source_map_test.js`).
- `extension/download/`: `content.js` (365 LOC), `temu.js` (228 LOC) + `download_test.js` (430 LOC).
- `extension/refuse.js` (21 LOC) + `refuse_test.js` (34 LOC).

### 1.4 Frontend Application (`frontend/src/` — 76 non-test files / 36,260 LOC, 7 test files / 8,523 LOC)

- **Shell & Store**: `App.tsx` (906 LOC), `main.tsx` (13 LOC), `mygo.ts` (1,395 LOC, **generated**), `store/index.ts` (726 LOC), `store/types.ts` (207 LOC).
- **Pages (`pages/`)**: `BrowserPage.tsx` (2,419), `SettingsPage.tsx` (1,499), `PromptsPage.tsx` (1,360), `WorkbenchPage.tsx` (1,302), `ImageEditPage.tsx` (1,124), `DownloadPage.tsx` (952), `DedupPage.tsx` (550), `WizardView.tsx` (227), `RenamePage.tsx` (96).
- **Domain Components (`components/`)**:
  - Shell & Overlays: `primitives.tsx` (477), `HoverPreview.tsx` (787), `LogDrawer.tsx` (386), `BrowserStage.tsx` (358), `BrowserDrawer.tsx` (357), `ShellActions.tsx` (44).
  - `workbench/`: `AccountLanes.tsx` (1,310), `ResultGrid.tsx` (1,230), `WorkbenchDialogs.tsx` (685), `LinePromptEditor.tsx` (146), `GenerationStageCard.tsx` (72).
  - `imageedit/`: `ImageEditStage.tsx` (1,569), `ImageEditBatchQueue.tsx` (1,271), `ImageEditInspector.tsx` (921), `ImageEditDialogs.tsx` (260).
  - `rename/`: `RenameRulePanels.tsx` (1,231), `RenamePreviewTable.tsx` (236), `RenameFooterBar.tsx` (189), `renameHelpers.ts` (176), `RenameModeTabs.tsx` (127).
  - `download/`: `DownloadDialogs.tsx` (998), `DownloadTaskRow.tsx` (394), `downloadFormat.ts` (394), `DownloadInspector.tsx` (269), `siteIcons.ts` (29).
  - `browser/`: `AccountColumnHeader.tsx` (601), `accountTableFilterSort.ts` (301), `FingerprintDialog.tsx` (92).
  - `dotmatrix/`: `DotMatrixImageBox.tsx` (520), `StatusSheenLine.tsx` (114).
  - `ui/` (Radix + Tailwind primitives): 17 files (`Tooltip.tsx` 812, `Menu.tsx` 237, `Icon.tsx` 208, `Tabs.tsx` 164, `Button.tsx` 147, `Toaster.tsx` 138, `Dialog.tsx` 122, `Input.tsx` 115, `Select.tsx` 113, `Badge.tsx` 89, `VirtualList.tsx` 86, `Progress.tsx` 85, `Checkbox.tsx` 68, `Switch.tsx` 67, `Slider.tsx` 62, `index.ts` 49, `DropZoneOverlay.tsx` 36).
- **Libraries (`lib/`)**: `qwenStatus.ts` (861), `hoverIntent.ts` (277), `ipc.ts` (231), `updateProgress.ts` (199), `useSyncedDraft.ts` (177), `shortcuts.ts` (147), `assets.ts` (137), `browserRuntime.ts` (61), `cn.ts` (6), plus `dotmatrix/` (`engine.ts` 1,223, `shaders.ts` 839, `config.ts` 362, `imageLoader.ts` 130).
- **Styles (`styles/`)**: `global.css` (555), `tokens.css` (137).

---

## 2. Go Package Dependency DAG

Verified via `go list -f '{{.ImportPath}} -> {{.Imports}}' ./cmd/... ./internal/...`:
Package-level imports form a **strict DAG (0 inter-package cycles)**, anchored on external modules `github.com/egoist/mygo`, `github.com/xxww0098/realbrowser/fingerprintkernel/*`, `modernc.org/sqlite`, and `github.com/chromedp/cdproto/*`.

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
    ui --> captcha
    ui --> cdp
    ui --> dedup["internal/dedup"]
    ui --> download["internal/download"]
    ui --> fingerprint
    ui --> imageedit["internal/imageedit"]
    ui --> images["internal/images"]
    ui --> logging
    ui --> prompts["internal/prompts"]
    ui --> rename["internal/rename"]
    ui --> store
    ui --> strategy["internal/strategy"]
    ui --> tasks
    ui --> update

    tasks --> browser
    tasks --> captcha["internal/captcha"]
    tasks --> cdp
    tasks --> dedup
    tasks --> download
    tasks --> images
    tasks --> logging
    tasks --> store
    tasks --> strategy

    strategy --> captcha
    strategy --> cdp
    strategy --> extension["extension (embed)"]
    strategy --> logging

    download --> browser
    download --> fingerprint
    download --> extension

    browser --> appdata
    browser --> fingerprint
    browser --> logging
    browser --> store

    captcha --> cdp
    captcha --> logging

    cdp --> extension
    cdp --> fingerprint
    cdp --> logging
    cdp --> store

    store --> logging
    fptest["internal/fingerprinttest"] --> appdata
    fptest --> fingerprint
```

Leaf packages with **zero internal tulai imports**: `internal/appdata`, `internal/dedup`, `internal/fingerprint`, `internal/imageedit`, `internal/images`, `internal/logging`, `internal/prompts`, `internal/rename`, `internal/update`, `extension`.

> Note: There is **no** `internal/provider` package yet; provider constants/metadata are scattered across `ui`, `cdp`, `tasks`, `store`, `strategy`, `images`, `browser`, and `captcha`.

---

## 3. State Ownership Map

| Layer | Owner | Backing Store / Mechanism | Owned State |
|---|---|---|---|
| **Persistent Config & Sessions** | `internal/store.Store` | SQLite (`database/config.db`, `modernc.org/sqlite`, `sync.Mutex`) | 6 tables: `browsers` (accounts, profile dirs, proxy, health, cooldown, daily counts, quota/credits snapshot), `settings` (key/value prefs, defaults in `store.go`), `prompts` (templates), `sessions` (gen/wash/fission active session pointers & params), `session_tasks` (per-task prompt, source, account, status, commit boundary, outputs), `session_sources` (source files & wash status) |
| **Application Controller** | `internal/ui.App` | Single-goroutine actor (`StartActor` / `call` / `callValue` in `actor.go`) + `mu sync.Mutex` | **336 struct fields** spanning: 9 IPC service delegates, `DesktopHost`, `MediaHandler` buffers (`mediaMu`), coalesced topic watchers (`watchersMu`), runtime install status, **30+ flat per-provider fields** (`platDoubao`..`platJimeng`, `concurrencyAuto*`, `concurrencyMax*`, `dailyCap*`, `dailyCap*Set`, `doubaoOutput`..`jimengOutput`), download tasks/browser, prompt/workbench/subpage UI state, update state, login wizard & live probe state |
| **Batch Execution Runtime** | `internal/tasks.Engine` | `mu sync.Mutex`, `liveMu sync.Mutex`, `fissionMu sync.Mutex`, `sync.Map` | Active queue (`QueueView`), active CDP sessions (`backend:platform:browserID`), `washChats`, `pendingDeleteChats`, `runBrowsers`, `unavailableEngines`, lazy `srcHashCache`/`srcSigs`, `liveConcurrency`, `slotSched` & lane clocks, `jimengLiveCost` |
| **Browser Process Pool** | `internal/browser.Manager` | Managed `fingerprint.Process` handles | Live `fingerprint-chromium` processes, `BrowserData/Fingerprint/` & `BrowserData/DownloadBrowser/` profiles, serialized launches, process exit callbacks |
| **Frontend View Store** | `frontend/src/store/index.ts` | Zustand `useAppStore` + topic invalidation (`tulai:topics`) | Slices: `shell`, `workbench`, `promptParts`, `browser`, `prompts`, `dedup`, `download`, `rename`, `imageEdit`, `settings`, `browserDrawer`, `logs`, `wizard`, `loadingPages`, `lastWorkbenchTab`, `accountListLeft`, `dismissedSharedExitHints`; guarded by monotonic sequence numbers to prevent stale out-of-order IPC overwrites |
| **Draft & Input Buffers** | `frontend/src/lib/useSyncedDraft.ts` | Component-local draft refs + IME `compositionstart/end` | Uncommitted CJK IME / debounced text edits before flushing to Go IPC |

---

## 4. Duplication & Coupling Inventory

### 4.1 Frontend Duplicate IPC Wrappers (9 Local Wrappers Outside `lib/ipc.ts`)

Canonical helpers live in `frontend/src/lib/ipc.ts` (`safeIpcCall`, `fireIpc`, `isMyGoRuntime`, `formatCallError`), yet 9 separate local wrappers were recreated across pages/components:

| File | Line | Local Wrapper | Canonical Target |
|---|---:|---|---|
| `frontend/src/pages/WorkbenchPage.tsx` | 43 | `fireIpc(call: Promise<unknown>)` | `lib/ipc.ts` `fireIpc` / `invokeIpc` |
| `frontend/src/components/workbench/ResultGrid.tsx` | 41 | `fireIpc(call: Promise<unknown>)` | `lib/ipc.ts` `fireIpc` / `invokeIpc` |
| `frontend/src/components/workbench/WorkbenchDialogs.tsx` | 26 | `fireIpc(call: Promise<unknown>)` | `lib/ipc.ts` `fireIpc` / `invokeIpc` |
| `frontend/src/components/download/downloadFormat.ts` | 176 | `export function runIpc(fn: () => unknown)` | `lib/ipc.ts` |
| `frontend/src/components/rename/renameHelpers.ts` | 101 | `export function runIpc(fn: () => unknown)` | `lib/ipc.ts` |
| `frontend/src/pages/DedupPage.tsx` | 49 | `function runIpc(fn: () => unknown)` | `lib/ipc.ts` |
| `frontend/src/pages/BrowserPage.tsx` | 106 | `function invokeSafe(call, after)` | `lib/ipc.ts` `invokeIpc` |
| `frontend/src/pages/PromptsPage.tsx` | 74 | `function invokeSafe(call, after)` | `lib/ipc.ts` `invokeIpc` |
| `frontend/src/pages/SettingsPage.tsx` | 149 | `function invokeSafe(call, after): Promise<boolean>` | `lib/ipc.ts` `invokeIpc` |

### 4.2 Quota & Status Duplication (`qwenStatus.ts` & `qwen_status.go`)

- `frontend/src/lib/qwenStatus.ts` (**861 LOC**): Despite the filename, handles all 4 tracked providers (`豆包`, `千问`, `Gemini`, `即梦`), exports `QwenQuotaLike`, and duplicates identical `CreditPoolSummary` shapes as `QwenPoolSummary` (lines 40-52) and `JimengPoolSummary` (lines 68-80). Imported only by `AccountLanes.tsx` and `BrowserPage.tsx` (plus tests).
- `internal/ui/qwen_status.go` (**1,498 LOC**): Aggregates Doubao, Qwen, Gemini, and Jimeng status sync/probe orchestration in one oversized file named after Qwen.

### 4.3 Provider Metadata Scatter & Confirmed Emit Bug

Provider IDs/labels (`"doubao"`/`"豆包"`, `"qianwen"`/`"千问"`, `"qwen_intl"`/`"千问国际"`, `"gemini"`/`"Gemini"`, `"jimeng"`/`"即梦"`) are hardcoded across **38 non-test Go files** (`internal/ui/`: 13 files, `internal/tasks/`: 12 files, `internal/strategy/`: 4 files, `internal/cdp/`: 3 files, `internal/store/`: 2 files, `internal/images/`, `internal/browser/`, `internal/captcha/`).

- **Confirmed Bug (`internal/ui/bridge_settings.go:310-318`)**: In `setSettingFieldInternal`, `concurrencyAutoDoubao`/`MaxDoubao`, `concurrencyAutoQianwen`/`MaxQianwen`, `concurrencyAutoGemini`/`MaxGemini`, and `concurrencyAutoJimeng`/`MaxJimeng` emit `"settings", "shell", "workbench", "browsers"`, whereas `concurrencyAutoQwenIntl` and `concurrencyMaxQwenIntl` are omitted from that `if` condition and fall through to `a.emit("settings", "shell", "workbench")`—failing to refresh `"browsers"`!
- **Controller Bloat (`internal/ui/controller.go:190-238`)**: `App` holds 30+ flat per-provider fields (`platDoubao`..`platJimeng`, `concurrencyAuto*`, `concurrencyMax*`, `dailyCap*`, `dailyCap*Set`, `doubaoOutput`..`jimengOutput`).
- **Frontend Scatter**: `frontend/src/store/types.ts` defines `DEFAULT_PLATFORMS`, while provider flags/field names are duplicated across `SettingsPage.tsx`, `BrowserPage.tsx`, `WorkbenchPage.tsx`, and `qwenStatus.ts`.

### 4.4 Production-Compiled `*Bridge` Test Shims (24 Functions)

`internal/ui/bridge_*.go` compiles **24 package-private `*Bridge` wrapper functions** into production binaries that are called **exclusively in `internal/ui/*_test.go`**:
- `bridge_core.go` (9): `getShellStateBridge`, `setTabBridge`, `setDarkThemeBridge`, `setNavFoldedBridge`, `setLogOpenBridge`, `getLogsStateBridge`, `wizardStateBridge`, `finishWizardBridge`, `wizardActionBridge`
- `bridge_workbench.go` (8): `getWorkbenchStateBridge`, `setWorkbenchFieldBridge`, `setPlatformSelectedBridge`, `clearWashedWorkbenchSourcesBridge`, `setGalleryOpenBridge`, `requeueDoneTasksBridge`, `undoRequeueTasksBridge`, `clearWorkbenchResultsBridge`
- `bridge_settings.go` (3): `getSettingsStateBridge`, `setSettingFieldBridge`, `saveSettingsNowBridge`
- `bridge_browser.go` (2): `getBrowserStateBridge`, `setPlatformAccountsDisabledBridge`
- `bridge_prompts.go` (2): `getPromptsStateBridge`, `createNewPromptBridge`

### 4.5 `internal/fingerprint` Compatibility Aliases

`internal/fingerprint` exposes redundant legacy aliases alongside canonical names:
- `install.go:33` `const Version = FingerprintVersion` (`fingerprint.go:15`)
- `install.go:100` `func Supported(...)` -> `FingerprintSupported(...)` (`fingerprint.go:18`)
- `install.go:192` `func Installed(...)` -> `InstalledFingerprint(...)` (`fingerprint.go:30`)
- `install.go:196` `func Ensure(...)` -> `EnsureFingerprint(...)` (`fingerprint.go:96`)
- `process.go:317` `func Endpoint(...)` -> `FingerprintEndpoint(...)` (`process.go:316`)

### 4.6 `internal/cdp` Intra-Package File Cycles

Static symbol-call inspection across `internal/cdp/*.go` reveals **7 bidirectional file-level 2-cycles**:
1. `baxia.go` <-> `pageview.go`
2. `client.go` <-> `inject.go`
3. `client.go` <-> `loginprobe.go`
4. `client.go` <-> `mouse.go`
5. `client.go` <-> `open.go`
6. `loginprobe.go` <-> `pageview.go`
7. `open.go` <-> `pageview.go`

### 4.7 `internal/download/crawl.go` Switch Monolith

`Discover()` (`internal/download/crawl.go:50-968`) dispatches URL discovery through a single **`132`-case `switch` statement**, tightly coupling URL routing to every site extractor in `internal/download`.

### 4.8 Hardcoded Hex Colors in Frontend (`frontend/src/`)

Total non-test hex occurrences: **348** (`tokens.css`: 68, `global.css`: 10, outside theme files: **270**). Concentrated offenders:
- `frontend/src/components/rename/`: **107 hex tokens across 78 lines** (`RenameRulePanels.tsx`: 77, `RenameFooterBar.tsx`: 14, `RenamePreviewTable.tsx`: 10, `RenameModeTabs.tsx`: 6), including legacy Material-style `#595959` / `#EBEBEB` input styling.
- `frontend/src/components/LogDrawer.tsx`: **76 hex tokens across 49 lines** (hardcoded console chip/button palettes).
- `frontend/src/components/imageedit/ImageEditStage.tsx`: **29 hex tokens across 20 lines** (darkroom canvas/badge hexes).
- Remaining 11 non-test files outside `tokens.css`/`global.css`: **58 hex tokens** (`App.tsx`: 8, `Button.tsx`: 6, `Tooltip.tsx`: 5, `ImageEditPage.tsx`: 5, `primitives.tsx`: 4, `StatusSheenLine.tsx`: 4, `engine.ts`: 4, `shaders.ts`: 4, `WorkbenchPage.tsx`: 4, `DotMatrixImageBox.tsx`: 3, `DedupPage.tsx`: 3, `LinePromptEditor.tsx`: 2, `ResultGrid.tsx`: 2, `BrowserDrawer.tsx`: 1, `HoverPreview.tsx`: 1, `WorkbenchDialogs.tsx`: 1, `SettingsPage.tsx`: 1).

---

## 5. Technical Scheme Inventory

| Capability | Scheme / Library | Canonical Location |
|---|---|---|
| Desktop WebView Shell | Go `1.27.4` (`CGO_ENABLED=0`) + `github.com/egoist/mygo v0.10.0` | `cmd/tulai/main.go`, `mygo.json`, `internal/ui/host.go` |
| Bindings Generation | `MYGO_GENERATE` fast-path (`RegisterBindingsOnly`) -> `frontend/src/mygo.ts` | `cmd/tulai/main.go`, `internal/ui/host.go` |
| Concurrency & IPC | Single-goroutine Controller Actor (`StartActor`/`call`) + 9 `mygo.BindAs` services + coalesced `tulai:topics` + `tulai:file-drop` | `internal/ui/actor.go`, `internal/ui/bridge_*.go` |
| Local Media Delivery | `tulaimedia` custom protocol (`http://tulaimedia.localhost` on Windows, `tulaimedia://localhost` on macOS/Linux), opaque tokens, 64 MiB LRU thumb cache | `internal/ui/media_handler.go`, `frontend/src/lib/assets.ts` |
| Managed Browser | `fingerprintkernel` + `fingerprint-chromium` + Node/Playwright `bridge.mjs` over private stdin/stdout JSON pipe + isolated-world `tulaiBridge` | `internal/fingerprint/`, `internal/cdp/client.go`, `internal/browser/` |
| Persistence | Pure Go SQLite (`modernc.org/sqlite`) | `internal/store/store.go` |
| Frontend State & UI | React 19 + Vite 6 (Rolldown) + Tailwind CSS v4 + Zustand 5 + Radix UI + `@tanstack/react-virtual` | `frontend/src/store/index.ts`, `frontend/src/components/ui/` |
| CJK IME & Shortcuts | `useSyncedDraft` composition-safe debounced draft sync; prioritized `Esc` stack (`50..10`) | `frontend/src/lib/useSyncedDraft.ts`, `frontend/src/lib/shortcuts.ts` |
| Visual Effects & Canvas | Custom WebGL/Canvas DotMatrix engine & shaders | `frontend/src/lib/dotmatrix/` |

---

## 6. Non-Test `os.Getenv` Registry

Complete inventory of all **24** `os.Getenv` call sites across non-test `.go` files (`cmd/`, `internal/`):

| Env Var | File:Line | Purpose |
|---|---|---|
| `MYGO_GENERATE` | `cmd/tulai/main.go:25` | Fast-path binding extraction without DB/browser init |
| `TULAI_UPDATE_MIRROR` | `cmd/tulai/update.go:229` | Override release update mirror URL |
| (proxy env lookup via `os.Getenv` func) | `cmd/tulai/update.go:235,239,249` | Passed to `browser.ProxyServer` for CLI update proxy resolution |
| (proxy env lookup via `os.Getenv` func) | `internal/browser/proxy.go:44,49,57` | Global/custom proxy env lookup (`HTTP_PROXY`/`HTTPS_PROXY`/etc.) |
| `DISPLAY` | `internal/cdp/open.go:647` | Linux X11 display check before headed window launch |
| `DISPLAY` | `internal/captcha/baxia_x11.go:18,100,113` | X11 display forwarding & availability check for Baxia solver |
| `TULAI_BAXIA_SOLVE` | `internal/captcha/baxia.go:37` | Disable Baxia auto-solve when `"0"` |
| `TULAI_BAXIA_X11` | `internal/captcha/baxia_x11.go:110` | Disable Baxia X11 helper when `"0"` |
| `TULAI_FINGERPRINT_ACCOUNT` | `internal/captcha/baxia.go:230` | Account profile override in Baxia helper |
| `TULAI_FINGERPRINT_MIRROR` | `internal/fingerprint/fingerprint.go:71` | Override Fingerprint download mirrors (`off`/`none` or CSV) |
| `TULAI_FINGERPRINT_ARCHIVE` | `internal/fingerprint/fingerprint.go:143` | Use local Fingerprint archive instead of network download |
| `TULAI_FINGERPRINT_TEST_DATA` | `internal/fingerprinttest/browser.go:31` | Shared test-fixture data root (test-support package, non-`_test.go`) |
| `SystemRoot` / `WINDIR` | `internal/update/detach_windows.go:44,46` | Locate Windows `cmd.exe` / system directory for detached update |
| `HTTP_PROXY` / `HTTPS_PROXY` etc. (`key`) | `internal/update/github.go:373` | Proxy env check during GitHub release fetch |
| `XDG_DATA_HOME` | `internal/update/install.go:593` | Linux XDG desktop/icon install path |
| `APPIMAGE` | `internal/update/rollback.go:21,88` | Linux AppImage self-path detection for rollback |

---

## 7. 12-Dimension Spec Deviation Inventory

Audit against `DESIGN.md`, `PRODUCT.md`, `AGENTS.md`, and `docs/CORE_FLOW.md`:

| # | Dimension | Spec Requirement | Observed Deviation / Gap | Severity |
|---|---|---|---|---|
| 1 | **Provider SSOT & Product Doc** | Single provider list across Go/TS/docs | `PRODUCT.md:18,39` only mentions `豆包` & `千问`, while codebase implements 5 (`豆包`, `千问`, `千问国际`, `Gemini`, `即梦`) scattered across 38 Go files and multiple TS files; `bridge_settings.go` omits `QwenIntl` from `"browsers"` emit | High |
| 2 | **Frontend IPC Canonicalization** | Single IPC boundary (`lib/ipc.ts`) guarded by `isMyGoRuntime()` | 9 duplicate local `fireIpc` / `runIpc` / `invokeSafe` wrappers across 9 files | High |
| 3 | **Frontend Quota/Status Unification** | Generic provider-agnostic quota types & helpers | `frontend/src/lib/qwenStatus.ts` (861 LOC) retains Qwen naming (`QwenQuotaLike`) and duplicates `QwenPoolSummary`/`JimengPoolSummary` | Medium |
| 4 | **Design Tokens vs Hardcoded Hex** | All colors defined in `tokens.css` with Light/Dark parity | 270 hardcoded hexes outside `tokens.css`/`global.css` (`rename/` 107/78L with `#595959`/`#EBEBEB`, `LogDrawer.tsx` 76/49L, `ImageEditStage.tsx` 29/20L) | High |
| 5 | **Anti-Glassmorphism Rule** | `DESIGN.md`/`PRODUCT.md` forbid decorative glassmorphism blur backdrops | 12 `backdrop-blur` usages across 5 files (`ImageEditStage.tsx`, `ImageEditBatchQueue.tsx`, `DotMatrixImageBox.tsx`, `Dialog.tsx`, `DropZoneOverlay.tsx`) | Low-Med |
| 6 | **Media Origin Handling** | Never hardcode `tulaimedia://localhost`; use `MediaOrigin()` | `frontend/src/store/types.ts:142` and `frontend/src/lib/assets.ts:20,25` contain 3 literal `tulaimedia://` fallback/prefix checks (safe as fallback/prefix guard, should stay centralized in `assets.ts`) | Low |
| 7 | **Controller Actor & State Size** | Clean single-purpose state & lockless actor ops | `ui.App` has **336 struct fields** (incl. 30+ flat provider fields), and 9 `internal/ui/*.go` files exceed 1,000 LOC (`workbench_ops.go` 2,532, `browser_ops.go` 2,283, `controller.go` 2,071) | High |
| 8 | **Production Test Shims (`*Bridge`)** | Test helpers stay in `*_test.go`; production code stays clean | 24 `*Bridge` wrappers live in production `internal/ui/bridge_*.go` files and are called only from `*_test.go` | Medium |
| 9 | **Fingerprint Compatibility Aliases** | Canonical API without redundant aliases | `internal/fingerprint` keeps 5 duplicate exported aliases (`Version`, `Supported`, `Installed`, `Ensure`, `Endpoint`) | Low |
| 10 | **Intra-package Coupling (`cdp`)** | Acyclic layered dependencies inside packages | `internal/cdp` contains 7 bidirectional file-level 2-cycles centered on `client.go`, `pageview.go`, `open.go`, `loginprobe.go`, `baxia.go` | Medium |
| 11 | **Site Extractor Routing (`crawl.go`)** | Extensible registry/dispatch over monolithic switch | `internal/download/crawl.go` `Discover()` is a 132-case switch monolith | Medium |
| 12 | **Recovery Test Parity (`CORE_FLOW.md`)** | Automated coverage for SQLite fault-injection session recovery | `docs/CORE_FLOW.md:55` explicitly notes SQLite fault-injection session recovery tests removed during v0.1.34 UI migration remain un-migrated | Medium |
