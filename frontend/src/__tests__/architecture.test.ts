import { describe, expect, it } from "vitest";
import { PROVIDERS } from "@/lib/providers";

const RAW_SOURCES = import.meta.glob<string>("/src/**/*.{ts,tsx,css}", {
  query: "?raw",
  import: "default",
  eager: true,
});

function toRel(globKey: string): string {
  return globKey.replace(/^\/src\//, "");
}

function isTestFile(rel: string): boolean {
  return rel.startsWith("__tests__/");
}

describe("frontend architecture guardrails", () => {
  const entries = Object.entries(RAW_SOURCES).sort(([a], [b]) => a.localeCompare(b));
  const tsEntries = entries.filter(([k]) => k.endsWith(".ts") || k.endsWith(".tsx"));

  it("enforces single IPC layer without local wrappers or stray mygo-runtime/window.mygo references", () => {
    const localWrapperViolations: string[] = [];
    const runtimeImportViolations: string[] = [];
    const windowMyGoViolations: string[] = [];

    const wrapperDefPattern = /\b(?:function|const|let)\s+(fireIpc|runIpc|invokeSafe)\b/;
    const mygoImportPattern = /(?:from\s+["']mygo-runtime["']|import\s*\(\s*["']mygo-runtime["']\s*\))/;
    const windowMyGoPattern = /\bwindow\.mygo\b/;

    for (const [key, text] of tsEntries) {
      const rel = toRel(key);

      if (!isTestFile(rel) && rel !== "lib/ipc.ts" && wrapperDefPattern.test(text)) {
        localWrapperViolations.push(rel);
      }

      if (!isTestFile(rel) && rel !== "lib/ipc.ts" && rel !== "mygo.ts") {
        if (mygoImportPattern.test(text)) {
          runtimeImportViolations.push(rel);
        }
        if (windowMyGoPattern.test(text)) {
          windowMyGoViolations.push(rel);
        }
      }
    }

    expect(localWrapperViolations).toEqual([]);
    expect(runtimeImportViolations).toEqual([]);
    expect(windowMyGoViolations).toEqual([]);
  });

  it("forbids hardcoded hex color literals in App.tsx, pages/, and components/", () => {
    const uiEntries = entries.filter(([key]) => {
      const rel = toRel(key);
      return rel === "App.tsx" || rel.startsWith("pages/") || rel.startsWith("components/");
    });
    expect(uiEntries.length).toBeGreaterThan(0);

    const hexPattern = /#[0-9a-fA-F]{3,8}\b/g;
    const violations: string[] = [];

    for (const [key, text] of uiEntries) {
      const rel = toRel(key);
      const lines = text.split(/\r?\n/);
      lines.forEach((line, idx) => {
        const matches = line.match(hexPattern);
        if (matches) {
          violations.push(`${rel}:${idx + 1} (${matches.join(", ")})`);
        }
      });
    }

    expect(violations).toEqual([]);
  });

  it("restricts hardcoded tulaimedia://localhost to assets.ts, store/types.ts, and __tests__/", () => {
    const allowed = new Set(["lib/assets.ts", "store/types.ts"]);
    const violations: string[] = [];

    for (const [key, text] of tsEntries) {
      const rel = toRel(key);
      if (isTestFile(rel) || allowed.has(rel)) continue;
      if (text.includes("tulaimedia://localhost")) {
        violations.push(rel);
      }
    }

    expect(violations).toEqual([]);
  });

  it("enforces canonical accountQuota & providers SSOT completeness and uniqueness", () => {
    const relPaths = new Set(entries.map(([k]) => toRel(k)));
    expect(relPaths.has("lib/qwenStatus.ts")).toBe(false);
    expect(relPaths.has("lib/accountQuota.ts")).toBe(true);
    expect(relPaths.has("lib/providers.ts")).toBe(true);

    const legacyImportViolations: string[] = [];
    for (const [key, text] of tsEntries) {
      const rel = toRel(key);
      if (rel === "__tests__/architecture.test.ts") continue;
      if (/\bqwenStatus\b/.test(text)) {
        legacyImportViolations.push(rel);
      }
    }
    expect(legacyImportViolations).toEqual([]);

    expect(PROVIDERS.map((p) => p.id)).toEqual([
      "doubao",
      "qianwen",
      "qwen_intl",
      "gemini",
      "jimeng",
    ]);

    const uniqueFields: (keyof (typeof PROVIDERS)[number])[] = [
      "id",
      "name",
      "dailyCapLabel",
    ];
    for (const key of uniqueFields) {
      const values = PROVIDERS.map((p) => p[key]);
      expect(values.every((v) => typeof v === "string" && v.length > 0)).toBe(true);
      expect(new Set(values).size).toBe(PROVIDERS.length);
    }

    const providersSrc = tsEntries.find(([k]) => toRel(k) === "lib/providers.ts")?.[1] ?? "";
    const mygoSrc = tsEntries.find(([k]) => toRel(k) === "mygo.ts")?.[1] ?? "";
    for (const forbidden of [
      "concurrencyAutoField",
      "concurrencyMaxField",
      "dailyCapField",
      "settingsAutoKey",
      "settingsMaxKey",
      "settingsDailyCapKey",
      "browserAutoKey",
      "browserMaxKey",
      "wbFlagKey",
    ]) {
      expect(providersSrc).not.toContain(forbidden);
    }
    expect(mygoSrc).toContain("interface ProviderSettingDTO");
    expect(mygoSrc).toContain("setProviderSetting:");
  });
});
