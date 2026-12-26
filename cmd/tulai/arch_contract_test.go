package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/xxww0098/tulai/internal/netproxy"
	"github.com/xxww0098/tulai/internal/provider"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/strategy"
	"github.com/xxww0098/tulai/internal/tasks"
	"github.com/xxww0098/tulai/internal/ui"
)

const modulePrefix = "github.com/xxww0098/tulai/"

func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate go.mod starting from %s", dir)
		}
		dir = parent
	}
}

type parsedGoFile struct {
	relPath string
	pkgPath string
	isTest  bool
	file    *ast.File
	fset    *token.FileSet
}

func walkRepoGoFiles(t *testing.T, repoRoot string, mode parser.Mode, includeTests bool) []parsedGoFile {
	t.Helper()
	var out []parsedGoFile
	for _, top := range []string{"cmd", "internal", "fingerprint"} {
		base := filepath.Join(repoRoot, top)
		if _, err := os.Stat(base); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(base, func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				name := d.Name()
				if strings.HasPrefix(name, ".") || name == "node_modules" || name == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			name := d.Name()
			if !strings.HasSuffix(name, ".go") {
				return nil
			}
			isTest := strings.HasSuffix(name, "_test.go")
			if isTest && !includeTests {
				return nil
			}
			rel, err := filepath.Rel(repoRoot, path)
			if err != nil {
				return err
			}
			relSlash := filepath.ToSlash(rel)
			pkgDir := filepath.ToSlash(filepath.Dir(rel))
			fset := token.NewFileSet()
			af, err := parser.ParseFile(fset, path, nil, mode)
			if err != nil {
				return err
			}
			out = append(out, parsedGoFile{
				relPath: relSlash,
				pkgPath: pkgDir,
				isTest:  isTest,
				file:    af,
				fset:    fset,
			})
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", top, err)
		}
	}
	return out
}

func TestPackageDependencyBoundaries(t *testing.T) {
	repoRoot := findRepoRoot(t)
	files := walkRepoGoFiles(t, repoRoot, parser.ImportsOnly, false)

	leafPkgs := map[string]bool{
		"internal/appdata": true,
		"internal/logging": true,
		"internal/prompts": true,
		"internal/images":  true,
		"internal/dedup":   true,
		// MCP 服务只负责传输、鉴权与排队，执行经 Runner 接口交给 internal/ui。
		"internal/mcpserver": true,
	}
	forbiddenFromLeafOrStore := map[string]bool{
		"internal/ui":       true,
		"internal/tasks":    true,
		"internal/strategy": true,
		"internal/browser":  true,
		"internal/cdp":      true,
	}
	noUIPkgs := map[string]bool{
		"internal/tasks":       true,
		"internal/strategy":    true,
		"internal/browser":     true,
		"internal/cdp":         true,
		"internal/fingerprint": true,
	}

	for _, pf := range files {
		for _, imp := range pf.file.Imports {
			raw, err := strconv.Unquote(imp.Path.Value)
			if err != nil || !strings.HasPrefix(raw, modulePrefix) {
				continue
			}
			target := strings.TrimPrefix(raw, modulePrefix)

			if pf.pkgPath == "internal/provider" || pf.pkgPath == "internal/netproxy" {
				if strings.HasPrefix(target, "internal/") || strings.HasPrefix(target, "cmd/") || strings.HasPrefix(target, "fingerprint/") {
					t.Errorf("%s (%s) must have zero internal imports, found %s", pf.relPath, pf.pkgPath, target)
				}
			}
			if leafPkgs[pf.pkgPath] && forbiddenFromLeafOrStore[target] {
				t.Errorf("leaf package %s (%s) must not import %s", pf.pkgPath, pf.relPath, target)
			}
			if pf.pkgPath == "internal/store" && forbiddenFromLeafOrStore[target] {
				t.Errorf("internal/store (%s) must not import %s", pf.relPath, target)
			}
			if strings.HasPrefix(pf.pkgPath, "fingerprint/") && !strings.HasPrefix(target, "fingerprint/") {
				t.Errorf("standalone fingerprint module imports desktop package %s in %s", target, pf.relPath)
			}
			if pf.pkgPath == "fingerprint/profile" && !strings.HasPrefix(target, "fingerprint/internal/") {
				t.Errorf("profile must stay independent of the browser launcher: %s imports %s", pf.relPath, target)
			}
			if noUIPkgs[pf.pkgPath] && target == "internal/ui" {
				t.Errorf("%s (%s) must not import internal/ui", pf.pkgPath, pf.relPath)
			}
		}
	}
}

func TestProviderSSOTCompleteness(t *testing.T) {
	all := provider.All()
	if len(all) == 0 {
		t.Fatal("provider.All() returned empty slice")
	}

	// 1. Verify strategy, store, and UI service completeness for every provider.
	svcs, _, _, _ := setupServiceSuite(t, false, nil)
	ctx := context.Background()

	for _, spec := range all {
		strat := strategy.Factory(spec.Name)
		if strat == nil {
			t.Fatalf("strategy.Factory(%q) returned nil", spec.Name)
		}
		if strat.Platform() != spec.Name {
			t.Fatalf("strategy.Factory(%q).Platform() = %q, want %q", spec.Name, strat.Platform(), spec.Name)
		}
		if strat.HomeURL() != spec.HomeURL {
			t.Fatalf("strategy.Factory(%q).HomeURL() = %q, want %q", spec.Name, strat.HomeURL(), spec.HomeURL)
		}
		if !store.OutputCapsSupportedPlatform(spec.Name) {
			t.Fatalf("store.OutputCapsSupportedPlatform(%q) = false", spec.Name)
		}
		caps := store.DefaultProviderOutputCaps(spec.Name)
		if caps.Platform != spec.Name || len(caps.Ratios) == 0 {
			t.Fatalf("store.DefaultProviderOutputCaps(%q) invalid: %+v", spec.Name, caps)
		}

		wantDefault := ui.ProviderSettingDTO{ConcurrencyAuto: true, ConcurrencyMax: tasks.PlatformInFlight, DailyCap: spec.DefaultDailyCap}
		if got := svcs.Settings.GetSettingsState(ctx).Providers[string(spec.ID)]; got != wantDefault {
			t.Fatalf("fresh %s settings = %+v, want %+v", spec.ID, got, wantDefault)
		}
		if got := svcs.Browser.GetBrowserState(ctx).Providers[string(spec.ID)]; got != wantDefault {
			t.Fatalf("fresh %s browser settings = %+v, want %+v", spec.ID, got, wantDefault)
		}

		// UI settings & workbench dispatch parity.
		svcs.Settings.SetProviderSetting(ctx, string(spec.ID), "concurrencyAuto", "false")
		svcs.Settings.SetProviderSetting(ctx, string(spec.ID), "concurrencyMax", "4")
		svcs.Settings.SetProviderSetting(ctx, string(spec.ID), "dailyCap", "77")

		svcs.Workbench.SetPlatformSelected(ctx, spec.Name, true)
		wb := svcs.Workbench.GetWorkbenchState(ctx)
		if wb.Platform != spec.Name || !wb.EnabledProviders[string(spec.ID)] {
			t.Fatalf("SetPlatformSelected(%q) resulted in wb.Platform=%q enabled=%v", spec.Name, wb.Platform, wb.EnabledProviders[string(spec.ID)])
		}
		if wb.ConcurrencyAuto || wb.ConcurrencyMax != 4 {
			t.Fatalf("provider %s workbench concurrency = (%v, %d), want (false, 4)", spec.Name, wb.ConcurrencyAuto, wb.ConcurrencyMax)
		}

		rawSettings, err := json.Marshal(svcs.Settings.GetSettingsState(ctx))
		if err != nil {
			t.Fatal(err)
		}
		var settingsMap map[string]any
		if err := json.Unmarshal(rawSettings, &settingsMap); err != nil {
			t.Fatal(err)
		}
		providersMap, _ := settingsMap["providers"].(map[string]any)
		entry, _ := providersMap[string(spec.ID)].(map[string]any)
		if got, ok := entry["dailyCap"].(float64); !ok || int(got) != 77 {
			t.Fatalf("SettingsStateDTO.providers[%q].dailyCap = %v, want 77", spec.ID, entry["dailyCap"])
		}
		bs := svcs.Browser.GetBrowserState(ctx)
		if bCfg, ok := bs.Providers[string(spec.ID)]; !ok || bCfg.ConcurrencyAuto || bCfg.ConcurrencyMax != 4 || bCfg.DailyCap != 77 {
			t.Fatalf("BrowserStateDTO.Providers[%q] = (%+v, %v), want (false, 4, 77)", spec.ID, bCfg, ok)
		}
	}

}

var writeProviderCatalog = flag.Bool("write-provider-catalog", false, "regenerate the frontend provider catalog")

func TestFrontendProviderCatalog(t *testing.T) {
	var out strings.Builder
	out.WriteString("// Code generated by go generate ./cmd/tulai. DO NOT EDIT.\n\n")
	out.WriteString("export const PROVIDER_CATALOG = [\n")
	for _, spec := range provider.All() {
		fmt.Fprintf(&out, "  { id: %q, name: %q, quotaTracked: %t, defaultDailyCap: %d },\n",
			spec.ID, spec.Name, spec.QuotaTracked, spec.DefaultDailyCap)
	}
	out.WriteString("] as const;\n\n")
	fmt.Fprintf(&out, "export const DEFAULT_DAILY_CAP = %d;\n", tasks.DefaultDailyCap)
	fmt.Fprintf(&out, "export const MIN_CONCURRENCY_MAX = %d;\n", tasks.PlatformInFlight)
	fmt.Fprintf(&out, "export const MAX_CONCURRENCY_MAX = %d;\n", tasks.MaxPlatformInFlight)

	path := filepath.Join(findRepoRoot(t), "frontend", "src", "lib", "providerCatalog.generated.ts")
	if *writeProviderCatalog {
		if err := os.WriteFile(path, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(got), "\r\n", "\n") != out.String() {
		t.Fatal("frontend provider catalog is stale; run go generate ./cmd/tulai")
	}
}

func TestProductionHygieneGuards(t *testing.T) {
	repoRoot := findRepoRoot(t)
	nonTestFiles := walkRepoGoFiles(t, repoRoot, 0, false)
	allFingerprintFiles := walkRepoGoFiles(t, repoRoot, 0, true)

	legacyTokens := []string{"camoufox", "wails", "fyne"}
	forbiddenFingerprintSyms := map[string]bool{
		"FingerprintVersion":   true,
		"FingerprintEndpoint":  true,
		"InstalledFingerprint": true,
		"EnsureFingerprint":    true,
		"FingerprintSupported": true,
	}
	envAllowlist := map[string]bool{
		"MYGO_GENERATE":               true,
		"TULAI_UPDATE_MIRROR":         true,
		"TULAI_FINGERPRINT_TEST_DATA": true,
		"TULAI_FINGERPRINT_MIRROR":    true,
		"TULAI_FINGERPRINT_ARCHIVE":   true,
		"TULAI_BAXIA_X11":             true,
		"TULAI_BAXIA_SOLVE":           true,
		"TULAI_FINGERPRINT_ACCOUNT":   true,
		"DISPLAY":                     true,
		"APPIMAGE":                    true,
		"XDG_DATA_HOME":               true,
		"SystemRoot":                  true,
		"WINDIR":                      true,
	}

	for _, pf := range nonTestFiles {
		osAlias := ""
		for _, imp := range pf.file.Imports {
			pathVal, err := strconv.Unquote(imp.Path.Value)
			if err != nil || pathVal != "os" {
				continue
			}
			if imp.Name != nil {
				osAlias = imp.Name.Name
			} else {
				osAlias = "os"
			}
		}

		ast.Inspect(pf.file, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			// Guard 1: No *Bridge( functions in production internal/ui/*.go.
			if pf.pkgPath == "internal/ui" {
				if fn, ok := n.(*ast.FuncDecl); ok && strings.HasSuffix(fn.Name.Name, "Bridge") {
					pos := pf.fset.Position(fn.Pos())
					t.Errorf("%s:%d: production *Bridge function %s is forbidden; move test helpers to *_test.go", pf.relPath, pos.Line, fn.Name.Name)
				}
			}

			// Guard 2: No legacy camoufox/wails/fyne identifiers or string literals in non-test Go code.
			switch node := n.(type) {
			case *ast.Ident:
				lower := strings.ToLower(node.Name)
				for _, tok := range legacyTokens {
					if strings.Contains(lower, tok) {
						pos := pf.fset.Position(node.Pos())
						t.Errorf("%s:%d: legacy identifier %q contains %q", pf.relPath, pos.Line, node.Name, tok)
					}
				}
			case *ast.BasicLit:
				if node.Kind == token.STRING {
					if s, err := strconv.Unquote(node.Value); err == nil {
						lower := strings.ToLower(s)
						for _, tok := range legacyTokens {
							if strings.Contains(lower, tok) {
								pos := pf.fset.Position(node.Pos())
								t.Errorf("%s:%d: legacy string literal %q contains %q", pf.relPath, pos.Line, s, tok)
							}
						}
					}
				}
			case *ast.CallExpr:
				// Guard 4: Explicit allowlist on all non-test os.Getenv / os.LookupEnv calls.
				if osAlias != "" {
					if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
						if pkgIdent, ok := sel.X.(*ast.Ident); ok && pkgIdent.Name == osAlias &&
							(sel.Sel.Name == "Getenv" || sel.Sel.Name == "LookupEnv") {
							pos := pf.fset.Position(node.Pos())
							if len(node.Args) != 1 {
								t.Errorf("%s:%d: unexpected os.%s arity %d", pf.relPath, pos.Line, sel.Sel.Name, len(node.Args))
								return true
							}
							if lit, ok := node.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
								key, err := strconv.Unquote(lit.Value)
								if err != nil || !envAllowlist[key] {
									t.Errorf("%s:%d: unallowlisted os.%s(%q)", pf.relPath, pos.Line, sel.Sel.Name, key)
								}
							} else {
								allowedDynamic := pf.relPath == "internal/netproxy/proxy.go" || pf.relPath == "internal/browser/proxy.go"
								if !allowedDynamic {
									t.Errorf("%s:%d: dynamic os.%s argument outside netproxy/browser EnvKeys loop", pf.relPath, pos.Line, sel.Sel.Name)
								}
							}
						}
					}
				}
			}
			return true
		})
	}

	// Guard 3: Keep the launcher and the desktop adapter free of obsolete aliases.
	for _, pf := range allFingerprintFiles {
		if pf.pkgPath != "internal/fingerprint" && !strings.HasPrefix(pf.pkgPath, "fingerprint/") {
			continue
		}
		ast.Inspect(pf.file, func(n ast.Node) bool {
			if ident, ok := n.(*ast.Ident); ok && forbiddenFingerprintSyms[ident.Name] {
				pos := pf.fset.Position(ident.Pos())
				t.Errorf("%s:%d: deprecated fingerprint symbol %s must remain deleted", pf.relPath, pos.Line, ident.Name)
			}
			return true
		})
	}

	// Confirm shared netproxy.EnvKeys matches the standard proxy env precedence list.
	if !slices.Equal(netproxy.EnvKeys, []string{"HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy", "HTTP_PROXY", "http_proxy"}) {
		t.Fatalf("unexpected netproxy.EnvKeys: %v", netproxy.EnvKeys)
	}
}

func TestManagedChromiumHasNoEngineSelector(t *testing.T) {
	for _, dto := range []any{
		ui.BrowserStateDTO{}, ui.BrowserRowDTO{}, ui.WizardStateDTO{},
		ui.ResultTileDTO{}, ui.AccountLaneDTO{},
	} {
		typ := reflect.TypeOf(dto)
		for _, field := range reflect.VisibleFields(typ) {
			key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			switch key {
			case "engine", "engines", "backend", "backendLabel", "planBackend", "planKind":
				t.Errorf("%s.%s still exposes a browser engine selection (%s)", typ.Name(), field.Name, key)
			}
		}
	}
}

func TestForwardOnlyProviderDTOAndKeyContracts(t *testing.T) {
	forbiddenFragments := []string{"Doubao", "Qianwen", "QwenIntl", "Gemini", "Jimeng"}
	checkNoFlatProviderFields := func(dto any, name string) {
		t.Helper()
		typ := reflect.TypeOf(dto)
		for i := range typ.NumField() {
			field := typ.Field(i)
			for _, frag := range forbiddenFragments {
				if strings.Contains(field.Name, frag) {
					t.Errorf("%s.%s must not expose flat per-provider field (contains %q); use map keyed by provider.ID", name, field.Name, frag)
				}
			}
		}
	}

	checkNoFlatProviderFields(ui.SettingsStateDTO{}, "ui.SettingsStateDTO")
	checkNoFlatProviderFields(ui.BrowserStateDTO{}, "ui.BrowserStateDTO")
	checkNoFlatProviderFields(ui.WorkbenchStateDTO{}, "ui.WorkbenchStateDTO")

	wantProviderMap := reflect.TypeOf(map[string]ui.ProviderSettingDTO(nil))
	if f, ok := reflect.TypeOf(ui.SettingsStateDTO{}).FieldByName("Providers"); !ok || f.Type != wantProviderMap {
		t.Fatalf("ui.SettingsStateDTO.Providers = (%v, %v), want %v", f.Type, ok, wantProviderMap)
	}
	if f, ok := reflect.TypeOf(ui.BrowserStateDTO{}).FieldByName("Providers"); !ok || f.Type != wantProviderMap {
		t.Fatalf("ui.BrowserStateDTO.Providers = (%v, %v), want %v", f.Type, ok, wantProviderMap)
	}
	wantEnabledMap := reflect.TypeOf(map[string]bool(nil))
	if f, ok := reflect.TypeOf(ui.WorkbenchStateDTO{}).FieldByName("EnabledProviders"); !ok || f.Type != wantEnabledMap {
		t.Fatalf("ui.WorkbenchStateDTO.EnabledProviders = (%v, %v), want %v", f.Type, ok, wantEnabledMap)
	}

	for _, s := range provider.All() {
		id := string(s.ID)
		if s.DailyCapSettingKey() != "daily_cap_"+id {
			t.Errorf("%s DailyCapSettingKey = %q, want daily_cap_%s", id, s.DailyCapSettingKey(), id)
		}
		if s.ConcurrencySettingKey() != "concurrency_"+id {
			t.Errorf("%s ConcurrencySettingKey = %q, want concurrency_%s", id, s.ConcurrencySettingKey(), id)
		}
		if s.ConcurrencyMaxSettingKey() != "concurrency_max_"+id {
			t.Errorf("%s ConcurrencyMaxSettingKey = %q, want concurrency_max_%s", id, s.ConcurrencyMaxSettingKey(), id)
		}
		if s.OutputCapsSettingKey() != "output_caps_"+id {
			t.Errorf("%s OutputCapsSettingKey = %q, want output_caps_%s", id, s.OutputCapsSettingKey(), id)
		}
		if s.OutputPrefPrefix() != id+"_output_" {
			t.Errorf("%s OutputPrefPrefix = %q, want %s_output_", id, s.OutputPrefPrefix(), id)
		}
		if s.WorkspaceKeySuffix() != id {
			t.Errorf("%s WorkspaceKeySuffix = %q, want %s", id, s.WorkspaceKeySuffix(), id)
		}
		if s.SessionPagePrefix() != id+":" {
			t.Errorf("%s SessionPagePrefix = %q, want %s:", id, s.SessionPagePrefix(), id)
		}
	}
}
