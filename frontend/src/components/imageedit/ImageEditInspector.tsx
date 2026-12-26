import { useLayoutEffect, useRef } from "react";
import {
  Blend,
  ChevronUp,
  ChevronDown,
  CircleDashed,
  Crop,
  Diamond,
  Eraser,
  Eye,
  FileImage,
  FilePenLine,
  Folder,
  FolderClosed,
  LayoutGrid,
  Images,
  Laugh,
  PersonStanding,
  Focus,
  RotateCcw,
  ScanFace,
  Shapes,
  SlidersHorizontal,
  Smile,
  SendHorizontal,
  SquarePen,
  SquarePlus,
  Stamp,
  Sun,
  Trash2,
  Type,
  UserRound,
  type LucideIcon,
} from "lucide-react";
import { cn } from "@/lib/cn";
import { GROUPS, LABELS, type Category, type Tool } from "@/lib/batch";
import { ImageEdit, invokeIpc } from "@/lib/ipc";
import { editRefresh, type LiveProps, type PanelProps } from "./BatchControls";
import { Cutout } from "./BatchGallery";
import { Artwork, Enhance, Erase } from "./BatchArtwork";
import { Compression, Conversion, Geometry, Rename, type GeometryView } from "./BatchGeometry";
import { Filters, TonePanel } from "./BatchTone";

const categories: Record<Category, LucideIcon> = {
  全部: LayoutGrid,
  配方: Images,
  调整: SquarePen,
  添加: SquarePlus,
  文件处理: Folder,
  滤镜调色: SlidersHorizontal,
  人像美容: UserRound,
};
const icons: Record<Tool, LucideIcon> = {
  recipe: Images,
  erase: Eraser,
  background: CircleDashed,
  enhance: Focus,
  crop: Crop,
  watermark: Stamp,
  text: Type,
  sticker: Shapes,
  compress: FolderClosed,
  format: FileImage,
  rename: FilePenLine,
  filter: Images,
  light: Sun,
  color: Blend,
  detail: Diamond,
  reshape: ScanFace,
  skin: Smile,
  eyes: Eye,
  teeth: Laugh,
  body: PersonStanding,
};

export interface InspectorProps extends PanelProps, LiveProps, GeometryView {
  resetEpoch: number;
  panel: Tool | null;
  category: Category;
  active: Tool[];
  onPanel: (id: Tool | null) => void;
  onCategory: (id: Category) => void;
  onReset: (id: Tool) => void;
  onApplyRecipe: (index: number) => void;
  onPdf: () => void;
  onRetouch: (id: Tool) => void;
  manual: boolean;
  setManual: (on: boolean) => void;
  layerIndex: number;
  selectLayer: (i: number) => void;
}

function PanelBody({ id, props: p }: { id: Tool; props: InspectorProps }) {
  switch (id) {
    case "recipe":
      return (
        <div className="batch-stack">
          {p.category === "配方" && <h3>我的配方</h3>}
          {!p.st.recipes.length && (
            <p className="batch-hint">调整图片后，点击顶部的“存为配方”即可复用这些设置。</p>
          )}
          {p.st.recipes.map((r) => (
            <div className="batch-row" key={r.index}>
              <button className="batch-btn min-w-0 flex-1" onClick={() => p.onApplyRecipe(r.index)}>
                <span className="truncate">{r.name}</span>
              </button>
              <button
                className="batch-icon"
                aria-label={"删除配方 " + r.name}
                onClick={() => void invokeIpc(() => ImageEdit.editDeleteRecipe(r.index), editRefresh)}
              >
                <Trash2 />
              </button>
            </div>
          ))}
        </div>
      );
    case "erase":
      return <Erase {...p} />;
    case "background":
      return <Cutout {...p} />;
    case "enhance":
      return <Enhance {...p} />;
    case "crop":
      return <Geometry {...p} />;
    case "watermark":
    case "text":
    case "sticker":
      return <Artwork {...p} kind={id} />;
    case "compress":
      return <Compression {...p} />;
    case "format":
      return <Conversion {...p} />;
    case "rename":
      return <Rename {...p} />;
    case "filter":
      return <Filters {...p} />;
    default:
      return <TonePanel {...p} id={id} />;
  }
}

export function ImageEditInspector(props: InspectorProps) {
  const { category, panel, active, onCategory, onPanel, onReset, st } = props;
  const scroll = useRef<HTMLDivElement>(null);
  const current = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (scroll.current) scroll.current.scrollTop = 0;
  }, [category]);
  useLayoutEffect(() => {
    const list = scroll.current;
    const card = current.current;
    if (!list || !card) return;
    const bounds = card.getBoundingClientRect(),
      view = list.getBoundingClientRect();
    if (bounds.top < view.top || bounds.bottom > view.bottom - 12)
      list.scrollTop += bounds.top - view.top - 16;
  }, [panel, category]);

  return (
    <>
      <nav className="batch-rail" aria-label="批处理分类">
        {(Object.keys(categories) as Category[]).map((label) => {
          const Glyph = categories[label];
          return (
            <button
              key={label}
              type="button"
              aria-pressed={category === label}
              onClick={() => onCategory(label)}
            >
              <Glyph
                aria-hidden
                size={21}
                strokeWidth={1.8}
                fill={label === "全部" ? "currentColor" : "none"}
              />
              <span>{label}</span>
            </button>
          );
        })}
      </nav>
      <div className="batch-inspector" data-testid="edit-inspector" ref={scroll}>
        {GROUPS.map(([section, ids]) =>
          category === "全部" || category === section ? (
            <section key={section}>
              {category === "全部" && section !== "配方" && <h3>{section}</h3>}
              {ids.map((id) => {
                const Icon = icons[id];
                const open = id === panel,
                  used = active.includes(id);
                const recipePage = category === "配方" && id === "recipe";
                if (recipePage) return <PanelBody key={id} id={id} props={props} />;
                return (
                  <div
                    key={id}
                    ref={open ? current : undefined}
                    data-testid={"edit-card-" + id}
                    className={cn("batch-card", open && "is-open", used && "is-active")}
                  >
                    <div className="batch-card-head">
                      <button
                        aria-expanded={open}
                        aria-label={LABELS[id]}
                        aria-description={used ? "已应用" : undefined}
                        onClick={() => onPanel(open ? null : id)}
                      >
                        <Icon size={16} strokeWidth={1.8} aria-hidden />
                        <span>{LABELS[id]}</span>
                        {!open && <ChevronDown className="ml-auto" size={16} aria-hidden />}
                      </button>
                      {open && (
                        <>
                          {id !== "recipe" && (
                            <button
                              className="batch-icon"
                              title={"重置" + LABELS[id]}
                              disabled={!used}
                              onClick={() => onReset(id)}
                            >
                              <RotateCcw />
                            </button>
                          )}
                          <button className="batch-icon" title="收起" onClick={() => onPanel(null)}>
                            <ChevronUp />
                          </button>
                        </>
                      )}
                    </div>
                    {open && (
                      <div className="batch-card-body batch-stack">
                        <PanelBody key={props.resetEpoch} id={id} props={props} />
                        {[
                          "erase",
                          "background",
                          "enhance",
                          "reshape",
                          "skin",
                          "eyes",
                          "teeth",
                          "body",
                        ].includes(id) && (
                          <button
                            className="batch-link flex items-center justify-center gap-1"
                            disabled={!st.files.length || st.commerce?.running}
                            onClick={() => props.onRetouch(id)}
                          >
                            <SendHorizontal size={14} />
                            用图来 AI 处理…
                          </button>
                        )}
                      </div>
                    )}
                  </div>
                );
              })}
            </section>
          ) : null,
        )}
      </div>
    </>
  );
}
