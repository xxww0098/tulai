import { useRef, useState, type PointerEvent } from "react";
import { ArrowDown, ArrowUp, Maximize2, Move, RotateCw, Trash2, X } from "lucide-react";
import { MaterialGallery } from "./BatchGallery";
import { pushToast } from "@/components/ui/Toaster";
import { COLORS, ENHANCE, ERASE, newLayer, updateLayer, type ArtTool } from "@/lib/batch";
import { useSyncedDraft } from "@/lib/useSyncedDraft";
import type { BatchTools, Layer, Region } from "@/mygo";
import { Adjustment, Colors, Segment, Toggle, type ChangeTools, type PanelProps } from "./BatchControls";

export function Erase({
  tools,
  change,
  manual,
  setManual,
}: PanelProps & { manual: boolean; setManual: (on: boolean) => void }) {
  return (
    <>
      <Segment values={["自动", "手动"]} selected={+manual} onChange={(i) => setManual(!!i)} />
      {manual && tools.autoErase.length > 0 && (
        <div className="batch-row tnum">
          <span>已启用 {tools.autoErase.length} 项自动消除</span>
          <button className="batch-link" onClick={() => change((t) => ({ ...t, autoErase: [] }))}>
            关闭自动
          </button>
        </div>
      )}
      {!manual ? (
        <>
          <div className="batch-choices">
            {ERASE.map(([id, label]) => (
              <button
                className="batch-btn"
                key={id}
                aria-pressed={tools.autoErase.includes(id)}
                onClick={() =>
                  change((t) => {
                    const modes = t.autoErase.filter(
                      (m) =>
                        !(
                          (id === "people" || id === "passerby") &&
                          (m === "people" || m === "passerby")
                        ),
                    );
                    return {
                      ...t,
                      autoErase: t.autoErase.includes(id)
                        ? t.autoErase.filter((m) => m !== id)
                        : [...modes, id],
                    };
                  })
                }
              >
                {label}
              </button>
            ))}
          </div>
          <p className="batch-hint">本地识别文字和人物并修补背景。图形标记可用手动框选。</p>
        </>
      ) : (
        <>
          <p className="batch-hint">在图片上拖出矩形。保存时，每张图都会按相同的相对位置消除。</p>
        </>
      )}
      {(manual || tools.erase.length > 0) && (
        <div className="batch-row tnum">
          <span>已框选 {tools.erase.length} 处</span>
          <button
            className="batch-link"
            disabled={!tools.erase.length}
            onClick={() => change((t) => ({ ...t, erase: [] }))}
          >
            清空选区
          </button>
        </div>
      )}
    </>
  );
}

export function Enhance({ tools, change }: PanelProps) {
  return (
    <>
      {["通用", "场景"].map((section, i) => (
        <div key={section}>
          <div className="batch-label mb-2">{section}</div>
          <div className="batch-enhance">
            {ENHANCE.slice(i * 3, i * 3 + 3).map(([id, label], j) => (
              <button
                key={id}
                aria-pressed={tools.enhance === id}
                onClick={() => change((t) => ({ ...t, enhance: t.enhance === id ? "" : id }))}
              >
                <span>
                  {
                    [
                      ["HD", "UHD", "FIX"],
                      ["夜", "人", "Aa"],
                    ][i][j]
                  }
                </span>
                {label}
              </button>
            ))}
          </div>
        </div>
      ))}
      <p className="batch-hint">本地调整锐度、反差和光线，保留图片尺寸。</p>
    </>
  );
}

function LayerText({
  layer,
  index,
  update,
}: {
  layer: Layer;
  index: number;
  update: (patch: Partial<Layer>, key?: string) => void;
}) {
  const draft = useSyncedDraft(layer.text ?? "", "art" + index, (text) => update({ text }, "text"));
  return (
    <>
      <textarea
        aria-label="文字内容"
        className="batch-input"
        maxLength={660}
        rows={2}
        placeholder="请输入文字"
        value={draft.value}
        onChange={(e) => draft.onChange(e.currentTarget.value)}
        onCompositionStart={draft.onCompositionStart}
        onCompositionEnd={(e) => draft.onCompositionEnd(e.currentTarget.value)}
        onBlur={draft.onBlur}
      />
      <Segment
        values={["黑体", "粗体", "宋体"]}
        selected={["sans", "bold", "serif"].indexOf(layer.font || "sans")}
        onChange={(i) => update({ font: ["sans", "bold", "serif"][i] })}
      />
      <Colors value={layer.color} onChange={(color) => update({ color })} />
      <Toggle
        label="描边"
        checked={!!layer.stroke}
        onChange={(on) => update({ stroke: on ? COLORS[1] : "" })}
      />
      {layer.stroke && (
        <Colors label="描边" value={layer.stroke} onChange={(stroke) => update({ stroke })} />
      )}
      <Toggle
        label="文字底色"
        checked={!!layer.fill}
        onChange={(on) => update({ fill: on ? COLORS[1] : "" })}
      />
      {layer.fill && <Colors label="底色" value={layer.fill} onChange={(fill) => update({ fill })} />}
    </>
  );
}

interface LayerSelection {
  layerIndex: number;
  selectLayer: (i: number) => void;
}
export function Artwork({
  kind,
  tools,
  change,
  layerIndex,
  selectLayer,
}: PanelProps & LayerSelection & { kind: ArtTool }) {
  const own = tools.layers.map((layer, i) => ({ layer, i })).filter(({ layer }) => layer.kind === kind);
  const index = own.find(({ i }) => i === layerIndex)?.i ?? own.at(-1)?.i ?? -1;
  const layer = tools.layers[index];
  function add(extra: Partial<Layer>) {
    if (tools.layers.length >= 32) {
      pushToast("最多添加 32 个图层", "warning");
      return;
    }
    selectLayer(tools.layers.length);
    change((t) => ({ ...t, layers: [...t.layers, newLayer(kind, extra)] }));
  }
  function update(patch: Partial<Layer>, key?: string) {
    change((t) => updateLayer(t, index, patch), key ? index + "." + key : "");
  }
  function move(to: number) {
    change((t) => {
      const layers = [...t.layers];
      layers.splice(to, 0, ...layers.splice(index, 1));
      return { ...t, layers };
    });
    selectLayer(to);
  }
  return (
    <>
      <MaterialGallery kind={kind} add={add} layer={layer} />
      {layer && (
        <>
          <div className="batch-row">
            <select
              className="batch-input"
              aria-label="当前图层"
              value={index}
              onChange={(e) => selectLayer(+e.currentTarget.value)}
            >
              {own.map(({ layer: l, i }) => (
                <option key={i} value={i}>
                  图层 {i + 1}　{l.text || l.path?.split(/[\\/]/).pop() || "贴纸"}
                </option>
              ))}
            </select>
            <button
              className="batch-icon"
              title="上移一层"
              disabled={index === tools.layers.length - 1}
              onClick={() => move(index + 1)}
            >
              <ArrowUp />
            </button>
            <button
              className="batch-icon"
              title="下移一层"
              disabled={index === 0}
              onClick={() => move(index - 1)}
            >
              <ArrowDown />
            </button>
            <button
              className="batch-icon"
              title="删除图层"
              onClick={() => {
                change((t) => ({ ...t, layers: t.layers.filter((_, i) => i !== index) }));
                selectLayer(-1);
              }}
            >
              <Trash2 />
            </button>
          </div>
          {!layer.path && !layer.sticker && <LayerText layer={layer} index={index} update={update} />}
          <p className="batch-hint">拖动图层移位，右上角旋转，右下角缩放。</p>
          {(
            [
              ["大小", "size", 1, 100],
              ["不透明度", "opacity", 0, 100],
              ["旋转角度", "angle", -180, 180],
              ["水平位置", "x", 0, 100],
              ["垂直位置", "y", 0, 100],
            ] as const
          ).map(([label, key, min, max]) => {
            const scale = key === "x" || key === "y" ? 100 : 1;
            return (
              <Adjustment
                key={key}
                field={key}
                label={label}
                min={min}
                max={max}
                compact
                reset={key === "opacity" ? 100 : key === "size" ? 30 : key === "angle" ? 0 : 50}
                value={Math.round(layer[key] * scale)}
                onChange={(n) => update({ [key]: n / scale }, key)}
              />
            );
          })}
          <Toggle label="平铺" checked={!!layer.tile} onChange={(tile) => update({ tile })} />
        </>
      )}
    </>
  );
}

type Point = { x: number; y: number };
const fraction = (n: number) => Math.min(1, Math.max(0, n));
function rect(a: Point, b: Point): Region {
  return {
    x: Math.min(a.x, b.x),
    y: Math.min(a.y, b.y),
    w: Math.abs(a.x - b.x),
    h: Math.abs(a.y - b.y),
  };
}
function regionStyle(r: Region) {
  return {
    left: r.x * 100 + "%",
    top: r.y * 100 + "%",
    width: r.w * 100 + "%",
    height: r.h * 100 + "%",
  };
}

type LayerDrag = {
  point: Point;
  last: Point;
  pointerId: number;
  layer?: Layer;
  index: number;
  action?: string;
};
type Placement = Pick<Layer, "x" | "y" | "angle" | "size">;

function transformLayer(down: LayerDrag, point: Point, bounds: DOMRect): Placement {
  const layer = down.layer!;
  const { angle, size, x, y } = layer;
  if (down.action === "rotate" || down.action === "scale") {
    const a = (p: Point) => (p.x - x) * bounds.width;
    const b = (p: Point) => (p.y - y) * bounds.height;
    if (down.action === "rotate") {
      const delta =
        ((Math.atan2(b(point), a(point)) - Math.atan2(b(down.point), a(down.point))) * 180) / Math.PI;
      return { x, y, size, angle: ((Math.round(angle + delta) + 540) % 360) - 180 };
    }
    const distance = (p: Point) => Math.hypot(a(p), b(p));
    return {
      x,
      y,
      angle,
      size: Math.max(
        1,
        Math.min(100, Math.round((size * distance(point)) / Math.max(1, distance(down.point)))),
      ),
    };
  }
  return {
    x: fraction(x + point.x - down.point.x),
    y: fraction(y + point.y - down.point.y),
    angle,
    size,
  };
}

export function ArtworkHandles({
  manual,
  kind,
  tools,
  change,
  layerIndex,
  selectLayer,
  aspects,
  canvasAspect,
}: LayerSelection & {
  tools: BatchTools;
  change: ChangeTools;
  manual: boolean;
  kind: ArtTool | null;
  aspects: number[];
  canvasAspect: number;
}) {
  const start = useRef<LayerDrag | null>(null);
  const [draft, setDraft] = useState<Region | null>(null);
  const [position, setPosition] = useState<Placement | null>(null);
  if (!manual && !kind) return null;
  const active =
    tools.layers[layerIndex]?.kind === kind
      ? layerIndex
      : tools.layers.map((l) => l.kind).lastIndexOf(kind ?? "");
  function point(e: PointerEvent<HTMLDivElement>) {
    const bounds = e.currentTarget.getBoundingClientRect();
    return {
      x: fraction((e.clientX - bounds.left) / bounds.width),
      y: fraction((e.clientY - bounds.top) / bounds.height),
    };
  }
  function move(e: PointerEvent<HTMLDivElement>, commit: boolean) {
    const down = start.current;
    if (!down || down.pointerId !== e.pointerId) return;
    e.stopPropagation();
    // WKWebView can report (-1,-1) when a background window loses its
    // mouse-up. Keep the last valid point instead of jumping to a corner.
    const p = e.clientX === -1 && e.clientY === -1 ? down.last : point(e);
    down.last = p;
    if (commit && p.x === down.point.x && p.y === down.point.y) return;
    if (down.layer) {
      const pos = transformLayer(down, p, e.currentTarget.getBoundingClientRect());
      if (commit) change((t) => updateLayer(t, down.index, pos));
      else setPosition(pos);
    } else {
      const box = rect(down.point, p);
      if (!commit) setDraft(box);
      else if (box.w * box.h > 0.9) pushToast("请缩小消除区域", "warning");
      else if (box.w > 0.003 && box.h > 0.003) change((t) => ({ ...t, erase: [...t.erase, box] }));
    }
  }
  function cancel() {
    start.current = null;
    setDraft(null);
    setPosition(null);
  }
  return (
    <div
      className={"batch-artwork " + (manual ? "draw" : "")}
      data-testid="batch-artwork"
      onPointerDown={(e) => {
        if (e.button !== 0 || start.current) return;
        const handle = (e.target as HTMLElement).closest<HTMLElement>("[data-layer]");
        if (!handle && !manual) return;
        e.stopPropagation();
        const i = Number(handle?.dataset.layer ?? -1);
        if (i >= 0) selectLayer(i);
        const action = (e.target as Element).closest<HTMLElement>("[data-handle]")?.dataset.handle;
        const origin = point(e);
        start.current = {
          point: origin,
          last: origin,
          pointerId: e.pointerId,
          layer: tools.layers[i],
          index: i,
          action,
        };
        e.currentTarget.setPointerCapture?.(e.pointerId);
      }}
      onPointerMove={(e) => move(e, false)}
      onPointerUp={(e) => {
        if (start.current?.pointerId === e.pointerId) {
          move(e, true);
          cancel();
        }
      }}
      onPointerCancel={cancel}
      onLostPointerCapture={cancel}
    >
      {manual &&
        tools.erase.map((r, i) => (
          <div className="batch-region" key={i} style={regionStyle(r)}>
            <button
              title="移除此选区"
              onPointerDown={(e) => e.stopPropagation()}
              onClick={() => change((t) => ({ ...t, erase: t.erase.filter((_, j) => j !== i) }))}
            >
              <X size={12} />
            </button>
          </div>
        ))}
      {manual && draft && <div className="batch-region drawing" style={regionStyle(draft)} />}
      {kind &&
        tools.layers.map((l, i) => {
          if (l.kind !== kind) return null;
          const pos = position && i === active ? position : l;
          const aspect =
            aspects?.[i] || (l.sticker || l.path ? 1 : Math.max(1, (l.text || "").length / 1.4));
          const width = Math.min(pos.size, (100 * aspect) / canvasAspect);
          return (
            <div
              data-layer={i}
              className={"batch-layer" + (active === i ? " active" : "")}
              key={i}
              aria-label={"移动图层 " + (i + 1)}
              role="button"
              tabIndex={0}
              onFocus={() => selectLayer(i)}
              onKeyDown={(e) => {
                if (e.nativeEvent.isComposing) return;
                const step = e.shiftKey ? 0.05 : 0.005;
                const dx = e.key === "ArrowLeft" ? -step : e.key === "ArrowRight" ? step : 0;
                const dy = e.key === "ArrowUp" ? -step : e.key === "ArrowDown" ? step : 0;
                if (!dx && !dy) return;
                e.preventDefault();
                e.stopPropagation();
                change(
                  (t) => updateLayer(t, i, { x: fraction(pos.x + dx), y: fraction(pos.y + dy) }),
                  "layer" + i + ".move",
                );
              }}
              style={{
                left: pos.x * 100 + "%",
                top: pos.y * 100 + "%",
                width: width + "%",
                aspectRatio: String(aspect),
                transform: "translate(-50%,-50%) rotate(" + pos.angle + "deg)",
              }}
            >
              <span className="batch-move-handle" title="拖动移位">
                <Move />
              </span>
              {active === i && (
                <>
                  <span data-handle="scale" title="拖动缩放">
                    <Maximize2 />
                  </span>
                  <span data-handle="rotate" title="拖动旋转">
                    <RotateCw />
                  </span>
                  {position && (
                    <span className="batch-drag-readout tnum">
                      {start.current?.action === "rotate"
                        ? pos.angle + "°"
                        : start.current?.action === "scale"
                          ? pos.size + "%"
                          : Math.round(pos.x * 100) + "%, " + Math.round(pos.y * 100) + "%"}
                    </span>
                  )}
                </>
              )}
            </div>
          );
        })}
    </div>
  );
}
