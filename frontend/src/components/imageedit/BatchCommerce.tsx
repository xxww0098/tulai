import { useState } from "react";
import {
  Boxes,
  CopyPlus,
  FolderOpen,
  FolderPlus,
  ImagePlus,
  LoaderCircle,
  Plus,
  ScanLine,
  SendHorizontal,
  Trash2,
  X,
} from "lucide-react";
import { Dialog } from "@/components/ui";
import { pushToast } from "@/components/ui/Toaster";
import { toThumbUrl } from "@/lib/assets";
import { BACKDROPS, ENHANCE, ERASE, LABELS, tuningTool, type Tool } from "@/lib/batch";
import { Core, ImageEdit, invokeIpc } from "@/lib/ipc";
import { PROVIDER_OPTIONS } from "@/lib/providers";
import { useEscapeHandler } from "@/lib/shortcuts";
import { useShell } from "@/store";
import type { EditAssetDTO, EditGenerationDTO, EditCommerceDTO, ImageEditStateDTO } from "@/mygo";
import remix from "@/assets/batch/remix.webp";
import setImage from "@/assets/batch/product-set.webp";
import reference from "@/assets/batch/reference.webp";
import { editRefresh, Segment } from "./BatchControls";

const modes = {
  remix: {
    label: "二创改图",
    icon: CopyPlus,
    cover: remix,
    hint: "为每张商品图单独更换场景和风格",
    open: "打开图片",
  },
  set: {
    label: "商品套图",
    icon: Boxes,
    cover: setImage,
    hint: "从不同角度和场景展示同一件商品",
    open: "打开商品原图",
  },
  reference: {
    label: "爆款图复刻",
    icon: ScanLine,
    cover: reference,
    hint: "按参考图的构图和风格生成商品图",
    open: "打开商品原图",
  },
};
type Mode = keyof typeof modes;
type Product = { name: string; images: EditAssetDTO[] };
type Draft = { products: Product[]; reference?: EditAssetDTO; prompt: string; count: number };
const blank = (count: number): Draft => ({ products: [], prompt: "", count });

export function groupProducts(assets: EditAssetDTO[], mode: Mode, folders: boolean): Product[] {
  const products = new Map<string, Product>();
  for (const asset of assets) {
    const key = mode === "remix" ? asset.path : folders ? asset.folder : "chosen";
    const name = folders && mode !== "remix" ? asset.folder.split(/[\\/]/).pop() || asset.name : asset.name;
    const group = products.get(key) ?? { name, images: [] };
    group.images.push(asset);
    products.set(key, group);
  }
  return [...products.values()];
}

// Each tab keeps its own product sets and prompts, even while reviewing results
// in basic editing. Imported local files never initiate a provider request.
export function useCommerceDraft() {
  const [mode, setMode] = useState<Mode>("remix");
  const [data, setData] = useState<Record<Mode, Draft>>({
    remix: blank(1),
    set: blank(3),
    reference: blank(1),
  });
  const draft = data[mode];
  const update = (patch: Partial<Draft>) =>
    setData((all) => ({ ...all, [mode]: { ...all[mode], ...patch } }));
  function add(assets: EditAssetDTO[], folders: boolean) {
    const groups = groupProducts(assets, mode, folders);
    const large = groups.find((group) => group.images.length > 3);
    if (large) {
      pushToast(
        "每组商品最多 3 张原图",
        "warning",
        large.name + " 中有 " + large.images.length + " 张，请按商品分组后添加。",
      );
      return;
    }
    if (groups.length)
      setData((all) => ({
        ...all,
        [mode]: { ...all[mode], products: [...all[mode].products, ...groups] },
      }));
  }
  function pick(folders = false) {
    void invokeIpc(async () => add(await ImageEdit.editPickAssets(folders ? "folders" : "images"), folders), {
      toastOnError: true,
    });
  }
  return { mode, setMode, draft, update, add, pick };
}

function ProviderField({
  provider,
  setProvider,
}: {
  provider: string;
  setProvider: (value: string) => void;
}) {
  return (
    <label className="batch-row">
      <span className="shrink-0">服务商</span>
      <select
        aria-label="服务商"
        className="batch-input"
        value={provider}
        onChange={(e) => setProvider(e.currentTarget.value)}
      >
        {PROVIDER_OPTIONS.map((p) => (
          <option key={p.value} value={p.value}>
            {p.label}
          </option>
        ))}
      </select>
    </label>
  );
}

function useGenerate(onRecords: () => void) {
  const platform = useShell().platform;
  const [provider, setProvider] = useState<string>(
    () => PROVIDER_OPTIONS.find((p) => p.value === platform)?.value ?? PROVIDER_OPTIONS[0].value,
  );
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  async function submit(request: Omit<EditGenerationDTO, "provider">) {
    if (submitting) return;
    setSubmitting(true);
    setError("");
    const ok = await invokeIpc(() => ImageEdit.editGenerate({ ...request, provider }), {
      after: editRefresh.after,
      onError: setError,
    });
    setSubmitting(false);
    if (ok) onRecords();
  }
  return { provider, setProvider, submitting, submit, error };
}

export function CommerceWorkspace({
  session,
  view,
  onRecords,
}: {
  session: ReturnType<typeof useCommerceDraft>;
  view: EditCommerceDTO;
  onRecords: () => void;
}) {
  const { mode, setMode, draft, update, pick } = session;
  const { products, reference, prompt, count } = draft;
  const meta = modes[mode];
  const { provider, setProvider, submitting, submit, error } = useGenerate(onRecords);
  const [limit, setLimit] = useState(40);
  const files = products.flatMap((group) => group.images);
  const addReference = () =>
    void invokeIpc(
      async () => {
        const [ref] = await ImageEdit.editPickAssets("image");
        if (ref) update({ reference: ref });
      },
      { toastOnError: true },
    );
  return (
    <>
      <nav className="batch-rail batch-commerce-rail" aria-label="电商改图分类">
        {(Object.keys(modes) as Mode[]).map((id) => {
          const { icon: Glyph, label } = modes[id];
          return (
            <button key={id} aria-pressed={mode === id} onClick={() => setMode(id)}>
              <Glyph size={22} />
              <span>{label}</span>
            </button>
          );
        })}
      </nav>
      {!products.length ? (
        <main className="batch-commerce-start">
          <div>
            <h2>{meta.label}</h2>
            <p>{meta.hint}</p>
            <img src={meta.cover} alt={meta.label + "效果示例"} draggable={false} width={476} height={268} />
            <div className="batch-commerce-open">
              <button className="batch-btn primary" onClick={() => pick()}>
                <ImagePlus size={18} />
                {meta.open}
              </button>
              <button className="batch-btn" onClick={() => pick(true)}>
                <FolderPlus size={18} />
                批量打开文件夹
              </button>
            </div>
            <p>
              {mode === "remix" ? "也可拖入或粘贴图片" : "每组可选 1 至 3 张原图，批量导入时每个文件夹为一组"}
            </p>
          </div>
        </main>
      ) : (
        <main className="batch-commerce-work">
          <div className="batch-products">
            <div className="batch-row">
              <h2 className="tnum">
                {meta.label}
                <span className="ml-2 text-xs font-normal text-muted">{products.length} 组</span>
              </h2>
              <div className="batch-row">
                <button className="batch-btn" onClick={() => pick()}>
                  <Plus size={15} />
                  {meta.open}
                </button>
                <button className="batch-btn" onClick={() => pick(true)}>
                  <FolderPlus size={16} />
                  批量打开文件夹
                </button>
                <button className="batch-link" onClick={() => update({ products: [] })}>
                  清空
                </button>
              </div>
            </div>
            <div className="batch-products-grid">
              {products.slice(0, limit).map((group, i) => (
                <article key={i}>
                  <div className="batch-row">
                    <strong className="truncate" title={group.name}>
                      {group.name}
                    </strong>
                    <button
                      className="batch-icon"
                      aria-label="删除此组"
                      onClick={() => update({ products: products.filter((_, j) => i !== j) })}
                    >
                      <Trash2 />
                    </button>
                  </div>
                  <div className="batch-product-images">
                    {group.images.map((img, j) => (
                      <div key={j}>
                        <img src={toThumbUrl(img.fileUrl, 360)} alt={img.name} />
                        <button
                          className="batch-remove"
                          title="移除图片"
                          onClick={() => {
                            const next = [...products];
                            next[i] = { ...group, images: group.images.filter((_, k) => j !== k) };
                            update({ products: next.filter((item) => item.images.length) });
                          }}
                        >
                          <X size={12} />
                        </button>
                      </div>
                    ))}
                    {mode !== "remix" && group.images.length < 3 && (
                      <button
                        title="为此组添加商品原图"
                        onClick={() =>
                          void invokeIpc(
                            async () => {
                              const [asset] = await ImageEdit.editPickAssets("image");
                              if (asset)
                                update({
                                  products: products.map((g, k) =>
                                    i === k ? { ...g, images: [...g.images, asset] } : g,
                                  ),
                                });
                            },
                            { toastOnError: true },
                          )
                        }
                      >
                        <Plus />
                      </button>
                    )}
                  </div>
                </article>
              ))}
            </div>
            {products.length > limit && (
              <button className="batch-link" onClick={() => setLimit((n) => n + 60)}>
                显示更多商品
              </button>
            )}
          </div>
          <aside className="batch-generate batch-stack">
            <h3>改图设置</h3>
            {mode === "reference" && (
              <button className="batch-btn batch-reference" onClick={addReference}>
                {reference ? (
                  <img src={toThumbUrl(reference.fileUrl, 320)} alt="参考图" />
                ) : (
                  <ImagePlus size={21} />
                )}
                {reference ? "更换参考图" : "添加参考图"}
              </button>
            )}
            <label>
              改图要求
              <textarea
                className="batch-input mt-2"
                value={prompt}
                placeholder="描述想要的场景、背景、风格或细节"
                rows={5}
                maxLength={8000}
                onChange={(e) => update({ prompt: e.currentTarget.value })}
              />
            </label>
            <label className="batch-row">
              <span className="shrink-0">{mode === "set" ? "每套张数" : "生成次数"}</span>
              <select
                className="batch-input tnum"
                value={count}
                onChange={(e) => update({ count: +e.currentTarget.value })}
              >
                {Array.from({ length: 9 }, (_, i) => (
                  <option key={i} value={i + 1}>
                    {i + 1}
                  </option>
                ))}
              </select>
            </label>
            <ProviderField provider={provider} setProvider={setProvider} />
            <p className="batch-hint tnum">
              点击生成会将 {files.length} 张商品图{mode === "reference" ? "和参考图" : ""}
              及改图要求发送到{provider}，使用该账号的生成额度。
            </p>
            {error && (
              <p className="batch-error" role="alert">
                {error}
              </p>
            )}
            <button
              className="batch-btn primary tnum"
              disabled={submitting || view.running || (mode === "reference" && !reference)}
              onClick={() =>
                void submit({
                  mode,
                  prompt,
                  count,
                  reference: reference?.path ?? "",
                  products: products.map((group) => ({
                    name: group.name,
                    images: group.images.map((img) => img.path),
                  })),
                })
              }
            >
              <SendHorizontal size={16} />
              {view.running ? "正在生成" : "生成 " + products.length * count + " 次"}
            </button>
          </aside>
        </main>
      )}
    </>
  );
}

export function GenerationRecords({
  view,
  onClose,
  onOpen,
}: {
  view: EditCommerceDTO;
  onClose: () => void;
  onOpen: (path: string) => void;
}) {
  useEscapeHandler("batch-records", true, onClose, 40);
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v) onClose();
      }}
      title="生成记录"
      width={580}
    >
      <div className="batch-modal batch-stack">
        {view.total > 0 && (
          <div className="batch-row tnum">
            <span className="flex min-w-0 items-center gap-2">
              {view.running && <LoaderCircle className="animate-spin" size={16} />}
              {view.done}/{view.total}
              <span className="truncate">{view.message}</span>
            </span>
            {view.running && (
              <button
                className="batch-btn shrink-0"
                onClick={() => void invokeIpc(() => ImageEdit.editStopGeneration(), editRefresh)}
              >
                停止生成
              </button>
            )}
          </div>
        )}
        {!view.records.length && !view.running && <p className="batch-hint py-8 text-center">暂无生成记录</p>}
        {view.records.map((record, i) => (
          <section key={i} className="batch-record">
            <div className="batch-row">
              <b className="truncate" title={record.name}>
                {record.name}
              </b>
              <span className="batch-hint tnum shrink-0">{record.time}</span>
              <span className="batch-hint shrink-0">{record.provider}</span>
              <span className="shrink-0">{record.status}</span>
            </div>
            {record.detail && <p className="batch-error">{record.detail}</p>}
            <div className="flex flex-wrap gap-2">
              {record.files.map((file, j) => (
                <div key={j} className="batch-output">
                  <button onClick={() => onOpen(file.path)} title="打开到基础编辑">
                    <img src={toThumbUrl(file.fileUrl, 220)} alt={file.name} />
                  </button>
                  <button
                    className="batch-icon"
                    title="在文件夹中显示"
                    onClick={() => void invokeIpc(() => Core.revealPath(file.path), { toastOnError: true })}
                  >
                    <FolderOpen />
                  </button>
                </div>
              ))}
            </div>
          </section>
        ))}
      </div>
    </Dialog>
  );
}

function initialPrompt(st: ImageEditStateDTO, id: Tool) {
  const t = st.tools;
  switch (id) {
    case "erase": {
      const targets = ERASE.filter(([key]) => t.autoErase.includes(key)).map(([, label]) => label);
      const regions = t.erase.map(
        ({ x, y, w, h }) =>
          "从左上角起，左 " +
          Math.round(x * 100) +
          "%，上 " +
          Math.round(y * 100) +
          "%，宽 " +
          Math.round(w * 100) +
          "%，高 " +
          Math.round(h * 100) +
          "% 的矩形内",
      );
      return (
        "请自然消除" + ([...targets, ...regions].join("、") || "图片中的干扰元素") + "，用周围景物补全背景。"
      );
    }
    case "background": {
      const backdrop =
        t.background === "image"
          ? "第二张图中的背景，保持第一张图的主体"
          : t.background === "preset"
            ? BACKDROPS.find(([key]) => key === t.backdrop)?.[1] + "风格的背景"
            : t.background === "transparent"
              ? "透明背景"
              : t.background?.startsWith("#")
                ? t.background
                : "干净的纯色背景";
      return "精细抠出前景主体，保留轮廓及发丝细节，背景替换为" + backdrop + "。";
    }
    case "enhance":
      return (
        "提升图片清晰度，" +
        (ENHANCE.find(([key]) => key === t.enhance)?.[1] ?? "自然修复") +
        "，减少噪点和模糊，保持原有结构。"
      );
    default:
      return (
        "请进行自然的" +
        LABELS[id] +
        "，保留人物特征和真实质感。" +
        Object.entries(t.tuning)
          .filter(([k]) => tuningTool(k) === id)
          .map(([k, v]) => k.split(":")[1] + " " + v)
          .join("，")
      );
  }
}

export function RetouchDialog({
  id,
  st,
  onClose,
  onRecords,
}: {
  id: Tool;
  st: ImageEditStateDTO;
  onClose: () => void;
  onRecords: () => void;
}) {
  const { provider, setProvider, error, submit, submitting } = useGenerate(onRecords);
  const [prompt, setPrompt] = useState(() => initialPrompt(st, id));
  const [scope, setScope] = useState(0);
  useEscapeHandler("batch-retouch", true, onClose, 40);
  const backgroundRef = id === "background" && st.tools.background === "image" ? st.tools.backdrop || "" : "";
  const images = st.files
    .filter((f) => (scope === 0 ? f.index === st.selected : !st.pickedCount || f.picked))
    .map((f) => f.path);
  return (
    <Dialog
      open
      title={LABELS[id]}
      width={450}
      onOpenChange={(v) => {
        if (!v) onClose();
      }}
    >
      <div className="batch-modal batch-stack">
        <Segment
          values={["仅当前图片", st.pickedCount ? "已选图片" : "全部图片"]}
          selected={scope}
          onChange={setScope}
        />
        <ProviderField provider={provider} setProvider={setProvider} />
        <textarea
          aria-label="处理要求"
          className="batch-input"
          rows={5}
          maxLength={8000}
          value={prompt}
          onChange={(e) => setPrompt(e.currentTarget.value)}
        />
        <p className="batch-hint tnum">
          将向{provider}发送 {images.length} 张原图{backgroundRef ? "、所选背景图" : ""}
          和上述要求，使用该账号的生成额度。结果独立保存到生成记录，不会覆盖原图或套用其他本地调整。
        </p>
        {error && (
          <p role="alert" className="batch-error">
            {error}
          </p>
        )}
        <button
          className="batch-btn primary"
          disabled={!images.length || !prompt.trim() || submitting || st.commerce.running}
          onClick={() =>
            void submit({
              mode: "retouch",
              prompt,
              products: [{ images, name: LABELS[id] }],
              count: 1,
              reference: backgroundRef,
            })
          }
        >
          <SendHorizontal size={16} />
          确认生成
        </button>
      </div>
    </Dialog>
  );
}
