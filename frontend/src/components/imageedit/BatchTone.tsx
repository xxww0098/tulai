import { useState } from "react";
import { Check } from "lucide-react";
import {
  COLOR,
  COLOR_BANDS,
  DETAIL,
  FACE,
  FILTERS,
  LIGHT,
  PORTRAIT,
  type PortraitTool,
  type SliderField,
} from "@/lib/batch";
import { getMediaOrigin } from "@/lib/assets";
import { Adjustment, Segment, Toggle, type LiveProps, type PanelProps } from "./BatchControls";

const filterNames = FILTERS.flatMap(([, names]) => names.split(" "));
const sheetRows = Math.ceil(filterNames.length / 6);
const recentKey = "tulai.batch.recentFilters";

function recentFilters(): string[] {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(recentKey) ?? "[]");
    return Array.isArray(stored) ? stored.filter((x) => filterNames.includes(x)).slice(0, 15) : [];
  } catch {
    return [];
  }
}

export function Filters({ st, tools, change }: PanelProps) {
  const [tab, setTab] = useState(0);
  const [recent, setRecent] = useState(recentFilters);
  const sheet =
    getMediaOrigin() +
    "/edit/filters?v=" +
    (st.hasSelection ? st.origVersion : 0) +
    "&names=" +
    encodeURIComponent(filterNames.join(","));
  const groups = tab ? [["最近使用", recent.join(" ")]] : FILTERS;
  function apply(name: string) {
    if (tools.filter === name) {
      change((t) => ({ ...t, filter: "", strength: 0 }));
      return;
    }
    const names = [name, ...recent.filter((n) => n !== name)].slice(0, 15);
    setRecent(names);
    try {
      localStorage.setItem(recentKey, JSON.stringify(names));
    } catch {
      /* Storage can be disabled. */
    }
    change((t) => ({ ...t, filter: name, strength: 100 }));
  }
  return (
    <>
      <Segment values={["推荐", "最近使用"]} selected={tab} onChange={setTab} variant="tabs" />
      {tools.filter && (
        <Adjustment
          label={tools.filter + "强度"}
          field="strength"
          min={0}
          value={tools.strength || 0}
          reset={100}
          onChange={(strength) => change((t) => ({ ...t, strength }), "strength")}
        />
      )}
      {tab === 1 && !recent.length && <p className="batch-hint">还没有使用过滤镜</p>}
      {groups.map(
        ([section, names]) =>
          names && (
            <div key={section}>
              {tab === 0 && <p className="batch-label mb-2">{section}</p>}
              <div className="batch-samples">
                {names.split(" ").map((name) => {
                  const index = filterNames.indexOf(name);
                  return (
                    <button key={name} aria-pressed={tools.filter === name} onClick={() => apply(name)}>
                      <span
                        className="batch-swatch"
                        style={{
                          backgroundImage: "url('" + sheet + "')",
                          backgroundSize: "600% " + sheetRows * 100 + "%",
                          backgroundPosition:
                            (index % 6) * 20 +
                            "% " +
                            (Math.floor(index / 6) * 100) / (sheetRows - 1) +
                            "%",
                        }}
                      />
                      {name}
                    </button>
                  );
                })}
              </div>
            </div>
          ),
      )}
    </>
  );
}

function Bands({ band, onChange }: { band: number; onChange: (i: number) => void }) {
  return (
    <div className="batch-row">
      {COLOR_BANDS.map((color, i) => (
        <button
          className="batch-band"
          key={i}
          style={{ backgroundColor: color }}
          aria-label={["红", "橙", "黄", "绿", "蓝", "紫"][i] + "色"}
          aria-pressed={i === band}
          onClick={() => onChange(i)}
        >
          {band === i && <Check size={13} />}
        </button>
      ))}
    </div>
  );
}

type TonePanelProps = PanelProps & LiveProps & { id: "light" | "color" | "detail" | PortraitTool };
export function TonePanel({
  id,
  st,
  tools,
  change,
  setField,
  liveAdjust,
  onAdjustLive,
  onAdjustCommit,
}: TonePanelProps) {
  const [tab, setTab] = useState(id === "reshape" ? 1 : 0);
  const [band, setBand] = useState(0);
  const tuning = tools.tuning;
  const update = (field: string, n: number) =>
    change((t) => {
      const m = { ...t.tuning };
      if (n === 0) delete m[field];
      else m[field] = n;
      return { ...t, tuning: m };
    }, field);
  function controls(rows: readonly (readonly [string, string])[]) {
    return rows.map(([label, field]) => {
      const live = ["brightness", "contrast", "saturation", "blur"].includes(field)
        ? (field as SliderField)
        : null;
      return (
        <Adjustment
          compact
          key={field}
          label={label}
          field={field}
          min={
            ["blur", "sharpness", "grain", "fringe", "fade", "fillLight", "dehaze"].includes(field)
              ? 0
              : -100
          }
          max={field === "blur" ? 20 : 100}
          step={field === "blur" ? 0.5 : 1}
          value={live ? liveAdjust[live] : tuning[field] || 0}
          onLive={live ? (n) => onAdjustLive(live, n) : undefined}
          onChange={(n) => (live ? onAdjustCommit(live, n) : update(field, n))}
        />
      );
    });
  }
  if (id === "light") return <>{controls(LIGHT)}</>;
  if (id === "detail")
    return (
      <>
        {controls(DETAIL)}
        <Toggle label="轻度锐化" checked={st.sharpen} onChange={(v) => setField("sharpen", String(v))} />
        <Toggle
          label="黑白灰度"
          checked={st.grayscale}
          onChange={(v) => setField("grayscale", String(v))}
        />
      </>
    );
  if (id === "color")
    return (
      <>
        <Segment values={["基础", "色调分离", "HSL"]} selected={tab} onChange={setTab} />
        {tab === 0 && controls(COLOR)}
        {tab === 1 &&
          [
            ["高光", "highlight"],
            ["阴影", "shadow"],
          ].map(([label, key]) => (
            <div className="batch-stack" key={key}>
              <span>{label}</span>
              <Bands band={tuning[key + "Color"] || 0} onChange={(i) => update(key + "Color", i)} />
              <Adjustment
                compact
                label="饱和度"
                min={0}
                field={key + "Sat"}
                value={tuning[key + "Sat"] || 0}
                onChange={(v) => update(key + "Sat", v)}
              />
            </div>
          ))}
        {tab === 2 && (
          <>
            <Bands band={band} onChange={setBand} />
            {controls([
              ["色相", "hue" + band],
              ["饱和度", "sat" + band],
              ["明度", "lum" + band],
            ])}
          </>
        )}
      </>
    );
  const [, family, fields] = id === "reshape" ? FACE[tab] : ["", id, PORTRAIT[id]];
  return (
    <>
      {id === "reshape" && (
        <Segment variant="grid" values={FACE.map(([name]) => name)} selected={tab} onChange={setTab} />
      )}
      {fields.split(" ").map((label) => {
        const field = family + ":" + label;
        if (id === "skin" && label === "祛斑祛痘")
          return (
            <Toggle
              key={field}
              label={label}
              checked={!!tuning[field]}
              onChange={(enabled) => update(field, enabled ? 75 : 0)}
            />
          );
        const bidirectional =
          (id === "reshape" || id === "body") &&
          !"小头 瘦腿 瘦腰 瘦手臂 丰胸 小脸 V脸 去双下巴 尖下巴 微笑 丰唇 M唇 下颌线 短脸 天鹅颈 直角肩"
            .split(" ")
            .includes(label);
        return (
          <Adjustment
            key={field}
            label={label}
            min={bidirectional ? -100 : 0}
            field={field}
            value={tuning[field] || 0}
            onChange={(n) => update(field, n)}
          />
        );
      })}
    </>
  );
}
