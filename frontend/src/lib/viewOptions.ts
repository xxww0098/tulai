import { useEffect, useState } from "react";

// Fragments stay local, including on reload. Only enum values belong here.
// In particular, never persist search text, file paths or account fields.
const PREFIX = "#tulai?";

function options() {
  if (typeof window === "undefined") return null;
  const { hash } = window.location;
  if (hash && !hash.startsWith(PREFIX)) return null;
  return new URLSearchParams(hash.slice(PREFIX.length));
}

export function readViewOption<T extends string>(key: string, values: readonly T[]) {
  const raw = options()?.get(key);
  return values.find((option) => option === raw);
}

export function writeViewOption(key: string, value?: string) {
  const params = options();
  if (!params || params.get(key) === (value ?? null)) return;
  if (value === undefined) params.delete(key);
  else params.set(key, value);

  const url = new URL(window.location.href);
  url.hash = params.size ? PREFIX + params.toString() : "";
  try {
    window.history.replaceState(window.history.state, "", url.href);
  } catch {
    // Some custom-scheme WebViews restrict History API writes. State still works in memory.
  }
}

export function useViewChoice<const T extends string>(key: string, choices: readonly [T, ...T[]]) {
  const initial = choices[0];
  const [value, setValue] = useState<T>(() => readViewOption(key, choices) ?? initial);
  const saved = value !== initial && choices.includes(value) ? value : undefined;
  useEffect(() => writeViewOption(key, saved), [key, saved]);
  return [value, setValue] as const;
}
