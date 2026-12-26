import { useState } from "react";
import { useSyncedDraft } from "@/lib/useSyncedDraft";
import type { BrowserFingerprintDTO, DeviceOptions } from "@/mygo";

export type Settings = BrowserFingerprintDTO;

export function useField(value: string, key: string | number) {
  const draft = useSyncedDraft(value, key, () => {}, { debounceMs: 0 });
  return {
    set: draft.setValue,
    input: {
      value: draft.value,
      onChange: (event: React.ChangeEvent<HTMLInputElement>) => draft.onChange(event.currentTarget.value),
      onCompositionStart: draft.onCompositionStart,
      onCompositionEnd: (event: React.CompositionEvent<HTMLInputElement>) =>
        draft.onCompositionEnd(event.currentTarget.value),
      onBlur: draft.onBlur,
    },
  };
}

// Zero values are omitted by the Go encoder. Compare the effective form,
// including edits that haven't yet been saved or applied to the running browser.
function comparable(p: Settings) {
  return JSON.stringify(Object.entries(p).filter(([, value]) => Boolean(value)).sort(([a], [b]) => a.localeCompare(b)));
}

export function useFingerprintDraft(initial: Settings) {
  const [prefs, setPrefs] = useState(initial);
  const [revision, setRevision] = useState(0);
  const lang = useField(prefs.lang ?? "", revision);
  const timezone = useField(prefs.timezone ?? "", revision);
  const width = useField(String(prefs.windowWidth || ""), revision);
  const height = useField(String(prefs.windowHeight || ""), revision);
  const custom = prefs.geolocation === "custom";
  const latitude = useField(String(prefs.latitude ?? (custom ? 0 : "")), revision);
  const longitude = useField(String(prefs.longitude ?? (custom ? 0 : "")), revision);
  const accuracy = useField(String(prefs.accuracy ?? (custom ? 100 : "")), revision);

  function replace(next: Settings) {
    setPrefs(next);
    setRevision(v => v + 1);
  }

  function update(patch: Settings) {
    setPrefs(prev => ({ ...prev, ...patch }));
  }

  function changeSystem(system: DeviceOptions) {
    if (system.mobile) {
      width.set("", true);
      height.set("", true);
    }
    update({
      platform: system.platform,
      cores: 0, memory: 0, gpu: "", display: "",
      speech: system.family !== "windows" && prefs.speech === "locale" ? "" : prefs.speech,
    });
  }

  const windowWidth = Number(width.input.value);
  const windowHeight = Number(height.input.value);
  const windowError = Boolean(width.input.value) !== Boolean(height.input.value) ||
    Boolean(width.input.value && [windowWidth, windowHeight].some(n => !Number.isInteger(n) || n < 1 || n > 32768));
  const coords = [latitude, longitude, accuracy].map(field => field.input.value);
  const missingCoordinate = custom && coords.some(value => value.trim() === "" || !Number.isFinite(Number(value)));
  const values: Settings = {
    ...prefs,
    lang: lang.input.value.trim(),
    timezone: timezone.input.value.trim(),
    windowWidth, windowHeight,
    colorScheme: prefs.colorScheme ?? "",
  };
  if (custom) {
    [values.latitude, values.longitude, values.accuracy] = coords.map(Number);
  } else {
    delete values.latitude;
    delete values.longitude;
    delete values.accuracy;
  }

  function validated(): Settings {
    if (windowError) throw new Error("窗口宽高须同时留空，或填写 1 至 32768 之间的整数。");
    if (missingCoordinate) throw new Error("请填写经度、纬度和精度。");
    if (custom) {
      const [lat, lon, radius] = coords.map(Number);
      if (Math.abs(lat) > 90 || Math.abs(lon) > 180) throw new Error("纬度范围为 ±90，经度范围为 ±180。");
      if (!Number.isInteger(radius) || radius < 1 || radius > 100000) throw new Error("精度须为 1 至 100000 之间的整数。");
    }
    return values;
  }

  return {
    prefs, update, replace, changeSystem, validated, lang, timezone, width, height,
    deviceChanged: (["platform", "cores", "memory", "gpu", "display"] as const).some(
      key => (initial[key] || "") !== (prefs[key] || ""),
    ),
    latitude, longitude, accuracy, dirty: windowError || missingCoordinate || comparable(initial) !== comparable(values),
  };
}

export type DeviceDraft = ReturnType<typeof useFingerprintDraft>;
