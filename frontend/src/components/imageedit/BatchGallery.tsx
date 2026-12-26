import { useRef, useState, type CSSProperties } from "react";
import {
  ArrowDownRight,
  ArrowUpRight,
  BadgeCheck,
  Flame,
  Bike,
  Bird,
  Bookmark,
  Camera,
  Cat,
  Cherry,
  ChevronLeft,
  ChevronRight,
  Circle,
  Clover,
  Cloud,
  Crown,
  Diamond,
  Eclipse,
  Flag,
  Flower2,
  Gift,
  Heart,
  HeartHandshake,
  HeartPlus,
  HeartPulse,
  Hexagon,
  ImagePlus,
  Plus,
  Leaf,
  MapPin,
  Moon,
  Mountain,
  Music,
  PartyPopper,
  Plane,
  Rainbow,
  ShoppingBag,
  Smile,
  SmilePlus,
  Snowflake,
  Sparkles,
  Square,
  Star,
  Sun,
  SunMedium,
  Tag,
  Telescope,
  Triangle,
  Waves,
  X,
  Zap,
  type LucideIcon,
} from "lucide-react";
import { pushToast } from "@/components/ui/Toaster";
import { BACKDROPS, COLORS, type ArtTool } from "@/lib/batch";
import { getMediaOrigin } from "@/lib/assets";
import { ImageEdit, invokeIpc } from "@/lib/ipc";
import type { Layer } from "@/mygo";
import { Adjustment, Colors, Segment, type PanelProps } from "./BatchControls";

// Clip the category row independently from the outer inspector so every
// category stays reachable with a mouse, trackpad, or keyboard.
function CategoryStrip({
  names,
  value,
  select,
}: {
  names: string[];
  value: string;
  select: (name: string) => void;
}) {
  const row = useRef<HTMLDivElement>(null);
  const scroll = (side: number) => row.current?.scrollBy({ left: side * 135, behavior: "smooth" });
  return (
    <div className="batch-categories">
      <button aria-label="上一组分类" onClick={() => scroll(-1)}>
        <ChevronLeft size={14} />
      </button>
      <div ref={row}>
        {names.map((name) => (
          <button
            key={name}
            aria-pressed={value === name}
            onClick={(e) => {
              e.currentTarget.scrollIntoView?.({ inline: "nearest", block: "nearest" });
              select(name);
            }}
          >
            {name}
          </button>
        ))}
      </div>
      <button aria-label="下一组分类" onClick={() => scroll(1)}>
        <ChevronRight size={14} />
      </button>
    </div>
  );
}

const recentBackgrounds = "tulai.batch.recentBackgrounds";

function readSaved<T>(key: string, valid: (v: T) => boolean): T[] {
  try {
    const values: unknown = JSON.parse(localStorage.getItem(key) || "[]");
    return Array.isArray(values) ? values.filter(valid).slice(0, 24) : [];
  } catch {
    return [];
  }
}

export function Cutout({ tools, change }: PanelProps) {
  const [tab, setTab] = useState(tools.background === "image" ? 0 : 1);
  const [recent, setRecent] = useState(() =>
    readSaved<string>(recentBackgrounds, (id) => BACKDROPS.some(([k]) => k === id)),
  );
  function apply(background: string, backdrop = "") {
    change((t) => ({ ...t, background, backdrop }));
    if (background === "preset") {
      const ids = [backdrop, ...recent.filter((k) => k !== backdrop)];
      setRecent(ids);
      try {
        localStorage.setItem(recentBackgrounds, JSON.stringify(ids));
      } catch {
        /* recents remain in memory */
      }
    }
  }
  const images = tab === 2 ? recent.flatMap((id) => BACKDROPS.filter(([k]) => id === k)) : BACKDROPS;
  return (
    <>
      <Segment values={["我的", "推荐", "最近使用"]} selected={tab} onChange={setTab} variant="tabs" />
      {tab === 0 && (
        <>
          <button
            className="batch-btn"
            onClick={() =>
              void invokeIpc(
                async () => {
                  const [image] = await ImageEdit.editPickAssets("image");
                  if (image) apply("image", image.path);
                },
                { toastOnError: true },
              )
            }
          >
            <ImagePlus size={16} />
            上传我的背景
          </button>
          {tools.background === "image" && (
            <p className="batch-hint truncate" title={tools.backdrop}>
              {tools.backdrop?.split(/[\\/]/).pop()}
            </p>
          )}
        </>
      )}
      {tab !== 2 && (
        <>
          <p className="batch-label">颜色</p>
          <Colors transparent value={tools.background} onChange={apply} />
        </>
      )}
      {tab === 2 && !images.length && <p className="batch-hint">还没有使用过背景素材</p>}
      {tab !== 0 && (
        <div className="batch-samples batch-backdrops">
          {images.map(([id, label]) => (
            <button
              key={id}
              aria-pressed={tools.background === "preset" && tools.backdrop === id}
              onClick={() => apply("preset", id)}
            >
              <img
                loading="lazy"
                className="batch-swatch"
                src={getMediaOrigin() + "/edit/backdrop?id=" + id}
                alt=""
              />
              {label}
            </button>
          ))}
        </div>
      )}
      <Adjustment
        label="背景容差"
        field="tolerance"
        min={0}
        value={tools.tolerance || 0}
        onChange={(tolerance) =>
          change((t) => ({ ...t, tolerance, background: t.background || "transparent" }), "tolerance")
        }
      />
      <p className="batch-hint">
        容差为 0 时自动识别主体，调高后从四角去除相近的背景色。透明背景推荐保存为 PNG。
      </p>
    </>
  );
}

type Sticker = [name: string, icon: LucideIcon, color: number];
const stickerGroups: Record<string, Sticker[]> = {
  最新贴纸: [
    ["爱心", Heart, 3],
    ["星星", Star, 5],
    ["闪电", Zap, 4],
    ["花朵", Flower2, 9],
    ["微笑", Smile, 5],
    ["皇冠", Crown, 4],
    ["猫咪", Cat, 8],
    ["相机", Camera, 7],
    ["太阳", Sun, 4],
    ["树叶", Leaf, 6],
    ["樱桃", Cherry, 3],
    ["四叶草", Clover, 6],
  ],
  基础形状: [
    ["方块", Square, 5],
    ["圆形", Circle, 6],
    ["三角", Triangle, 4],
    ["六边形", Hexagon, 9],
    ["钻石", Diamond, 7],
    ["旗帜", Flag, 3],
  ],
  线条: [
    ["向上箭头", ArrowUpRight, 6],
    ["向下箭头", ArrowDownRight, 4],
    ["波浪", Waves, 7],
  ],
  emoji表情: [
    ["笑脸", Smile, 5],
    ["开心", SmilePlus, 9],
    ["小猫", Cat, 4],
  ],
  光效: [
    ["闪光", Sparkles, 5],
    ["日光", SunMedium, 4],
    ["雪花", Snowflake, 7],
  ],
  形状: [
    ["书签", Bookmark, 7],
    ["定位", MapPin, 3],
    ["礼物", Gift, 9],
  ],
  光影: [
    ["月亮", Moon, 5],
    ["云朵", Cloud, 7],
    ["日食", Eclipse, 8],
    ["彩虹", Rainbow, 9],
  ],
  爱心: [
    ["红心", Heart, 3],
    ["关爱", HeartHandshake, 9],
    ["喜欢", HeartPlus, 3],
    ["心跳", HeartPulse, 9],
  ],
  电商促销文字: [
    ["认证", BadgeCheck, 7],
    ["标签", Tag, 5],
    ["购物袋", ShoppingBag, 3],
  ],
  氛围装饰: [
    ["音符", Music, 8],
    ["派对", PartyPopper, 5],
    ["火焰", Flame, 9],
    ["飞鸟", Bird, 7],
  ],
  旅游出行: [
    ["山峰", Mountain, 6],
    ["航班", Plane, 7],
    ["骑行", Bike, 4],
    ["望远镜", Telescope, 8],
  ],
};
const textGroups: Record<string, string[]> = {
  最新素材: [
    "今日上新",
    "限时特惠",
    "记录美好",
    "好物推荐",
    "夏日来信",
    "新品上市",
    "旅途日记",
    "JUST NOW",
    "生活碎片",
    "珍藏此刻",
  ],
  基础样式: ["简约黑体", "经典宋体", "醒目标题", "白字描边", "透明底色", "重点标注"],
  商品卖点: ["匠心制作", "轻巧便携", "柔软亲肤", "每日鲜制", "精选好物", "品质之选"],
  好物推荐: ["好物分享", "心动清单", "本周推荐", "人气单品", "店长精选", "我的收藏"],
  日常: ["今日份快乐", "闲暇时光", "周末日记", "天气晴", "慢慢生活", "随手拍"],
  电商: ["新款首发", "好价上新", "限量发售", "新品预告", "热销榜", "人气推荐"],
  标注: ["看这里", "重点", "示意图", "细节图", "实拍展示", "尺寸参考"],
  印章水印: ["原创", "珍藏", "自制", "留影", "样图", "请勿转载"],
  直播: ["直播中", "今晚见", "新品发布", "直播预告"],
  气泡框: ["「你好」", "（好喜欢）", "「一起去」", "（悄悄说）"],
  简约线圈: ["— 日常 —", "· 旅途 ·", "〔 记录 〕", "— 周末 —"],
};
const watermarkGroups: Record<string, string[]> = {
  基础水印: ["我的水印", "原创作品", "拍摄于此", "样图展示", "版权所有", "请勿转载"],
  全屏水印: ["仅供预览", "请勿盗用", "内部资料", "仅供参考", "未经授权禁止使用", "原创保护"],
  时尚零售: ["新品图鉴", "店铺实拍", "穿搭笔记", "原创设计"],
  教育培训: ["课堂笔记", "学习资料", "课件预览", "培训记录"],
  生活服务: ["服务记录", "工作现场", "完工验收", "现场实拍"],
  餐饮食品: ["手工制作", "新鲜出炉", "美食日记", "今日菜单"],
  科技互联: ["产品展示", "测试样张", "设计稿", "项目记录"],
  打卡水印: ["今日打卡", "签到留影", "旅行足迹", "每日记录"],
  印章水印: textGroups["印章水印"]!,
};
const styles: [string, number, number][] = [
  ["bold", 0, 3],
  ["bold", 5, 1],
  ["serif", 1, -1],
  ["bold", 0, 7],
  ["serif", 6, -1],
  ["bold", 3, 5],
  ["serif", 0, 6],
  ["bold", 1, 0],
  ["sans", 0, 8],
];

function textTemplate(category: string, text: string, index: number): Partial<Layer> {
  const [font, color, fill] = styles[index % styles.length]!;
  if (category === "基础样式")
    return {
      text,
      font: ["sans", "serif", "bold"][index] || "sans",
      color: COLORS[index > 2 ? 0 : 1],
      stroke: index === 3 ? COLORS[1] : "",
      fill: index === 5 ? COLORS[3] : "",
    };
  if (category === "全屏水印")
    return {
      text,
      font: "sans",
      color: COLORS[index % 2],
      tile: true,
      angle: -25,
      opacity: 30,
      size: 22,
    };
  if (category === "印章水印")
    return {
      text,
      font: "serif",
      color: COLORS[index % 2 ? 3 : 0],
      fill: COLORS[index % 2 ? 0 : 3],
      size: 18,
    };
  if (category === "基础水印")
    return { text, font, color: COLORS[index % 2], stroke: COLORS[index % 2 ? 0 : 1] };
  return { text, font, color: COLORS[color], fill: fill < 0 ? "" : COLORS[fill] };
}

async function stickerPng(svg: SVGSVGElement, color: string) {
  const copy = svg.cloneNode(true) as SVGSVGElement;
  copy.setAttribute("width", "384");
  copy.setAttribute("height", "384");
  copy.setAttribute("stroke", COLORS[1]);
  copy.setAttribute("fill", color);
  const img = new Image();
  img.src =
    "data:image/svg+xml;charset=utf-8," +
    encodeURIComponent(new XMLSerializer().serializeToString(copy));
  await img.decode();
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 384;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("画布不可用");
  ctx.drawImage(img, 0, 0);
  return canvas.toDataURL("image/png").split(",")[1];
}

function previewStyle(layer: Partial<Layer>): CSSProperties {
  return {
    color: layer.color,
    backgroundColor: layer.fill || (layer.color === COLORS[0] ? COLORS[1] : COLORS[2]),
    fontFamily: layer.font === "serif" ? "serif" : "inherit",
    fontWeight: layer.font === "bold" ? 800 : 500,
    textShadow: layer.stroke ? "0 1px 2px " + layer.stroke : undefined,
  };
}

export function MaterialGallery({
  kind,
  layer,
  add,
}: {
  kind: ArtTool;
  layer?: Layer;
  add: (v: Partial<Layer>) => void;
}) {
  const [query, setQuery] = useState("");
  const [tab, setTab] = useState(0);
  const groups = kind === "watermark" ? watermarkGroups : textGroups;
  const names = Object.keys(kind === "sticker" ? stickerGroups : groups);
  const [category, setCategory] = useState(names[0]!);
  const savedKey = "tulai.batch.material." + kind;
  const [saved, setSaved] = useState(() =>
    readSaved<Layer>(savedKey, (l) => l?.kind === kind && !!(l?.text || l?.sticker || l?.path)),
  );
  function persist(values: Layer[]) {
    try {
      localStorage.setItem(savedKey, JSON.stringify(values));
      setSaved(values);
    } catch {
      pushToast("本机存储空间不足，请移除部分素材后重试", "warning");
    }
  }
  function select(template: Partial<Layer>) {
    add(template);
    setTab(1);
  }
  function addImage() {
    void invokeIpc(
      async () => {
        const [asset] = await ImageEdit.editPickAssets("image");
        if (asset) select({ path: asset.path });
      },
      { toastOnError: true },
    );
  }
  const term = query.trim().toLowerCase();
  const match = (name: string, category: string) => (category + name).toLowerCase().includes(term);
  const categories = term ? names : [category];
  const stickers =
    kind === "sticker"
      ? categories.flatMap((key) => stickerGroups[key]!.filter(([name]) => match(name, key)))
      : [];
  const templates =
    kind !== "sticker"
      ? categories.flatMap((key) =>
          groups[key]!.map((text, i) => textTemplate(key, text, i)).filter((l) => match(l.text!, key)),
        )
      : [];
  return (
    <>
      {tab === 0 && kind !== "watermark" && (
        <input
          type="search"
          className="batch-input"
          aria-label="搜索素材"
          placeholder={kind === "sticker" ? "搜索贴纸" : "搜索文字"}
          value={query}
          onChange={(e) => setQuery(e.currentTarget.value)}
        />
      )}
      <Segment values={["推荐", "我的"]} selected={tab} onChange={setTab} variant="tabs" />
      <div className="batch-row">
        {kind !== "text" && (
          <button className="batch-btn grow" onClick={addImage}>
            <ImagePlus size={15} />
            添加图片
          </button>
        )}
        {kind !== "sticker" && (
          <button
            className="batch-btn grow"
            onClick={() =>
              select({
                text: kind === "text" ? "输入文字" : "我的水印",
                font: "sans",
                color: COLORS[0],
                stroke: COLORS[1],
              })
            }
          >
            <Plus size={15} />
            添加文字
          </button>
        )}
      </div>
      {tab === 0 ? (
        <>
          {!term && <CategoryStrip names={names} value={category} select={setCategory} />}
          {term && !stickers.length && !templates.length && (
            <span className="batch-hint">没有匹配的素材</span>
          )}
          {kind === "sticker" ? (
            <div className="batch-sticker-grid">
              {stickers.map(([name, Icon, color]) => (
                <button
                  key={name}
                  title={name}
                  aria-label={name}
                  onClick={async (e) => {
                    const svg = e.currentTarget.querySelector("svg");
                    if (!svg) return;
                    try {
                      select({ sticker: await stickerPng(svg, COLORS[color]!), size: 22 });
                    } catch {
                      pushToast("无法载入贴纸", "error");
                    }
                  }}
                >
                  <Icon size={38} stroke={COLORS[1]} fill={COLORS[color]} strokeWidth={1.3} />
                </button>
              ))}
            </div>
          ) : (
            <div className="batch-text-grid">
              {templates.map((template, i) => (
                <button key={i} style={previewStyle(template)} onClick={() => select(template)}>
                  {template.text}
                </button>
              ))}
            </div>
          )}
        </>
      ) : (
        <>
          {layer && (
            <button
              className="batch-link"
              disabled={saved.some((v) => JSON.stringify(v) === JSON.stringify(layer))}
              onClick={() => persist([layer, ...saved].slice(0, 24))}
            >
              收藏当前素材
            </button>
          )}
          {!saved.length && !layer && <div className="batch-hint">添加图层后可收藏，供下次使用。</div>}
          {saved.length > 0 && (
            <div className="batch-my-materials">
              {saved.map((item, i) => (
                <div key={i} className="batch-row">
                  <button
                    className="batch-btn min-w-0 flex-1"
                    title={item.path || item.text || "贴纸"}
                    onClick={() => select(item)}
                  >
                    {item.sticker ? (
                      <img
                        width={26}
                        height={26}
                        src={"data:image/png;base64," + item.sticker}
                        alt="贴纸"
                      />
                    ) : (
                      <span className="truncate">{item.text || item.path?.split(/[\\/]/).pop()}</span>
                    )}
                  </button>
                  <button
                    className="batch-icon"
                    aria-label="移出收藏"
                    onClick={() => persist(saved.filter((_, j) => j !== i))}
                  >
                    <X />
                  </button>
                </div>
              ))}
            </div>
          )}
        </>
      )}
    </>
  );
}
