import type { BatchTools, ImageEditStateDTO, Layer } from "@/mygo";

export const EMPTY_TOOLS: BatchTools = { tuning: {}, layers: [], autoErase: [], erase: [] };
export const COLORS = [
  "#ffffff",
  "#17191c",
  "#f3f5f7",
  "#f6544b",
  "#f69d30",
  "#ffe485",
  "#48ac86",
  "#4c8aff",
  "#9372da",
  "#fea8c4",
];
export const COLOR_BANDS = ["#fc5146", "#ff982e", "#ffda35", "#36c676", "#3984ff", "#b56de5"];
export const GROUPS = [
  ["配方", ["recipe"]],
  ["调整", ["erase", "background", "enhance", "crop"]],
  ["添加", ["watermark", "text", "sticker"]],
  ["文件处理", ["compress", "format", "rename"]],
  ["滤镜调色", ["filter", "light", "color", "detail"]],
  ["人像美容", ["reshape", "skin", "eyes", "teeth", "body"]],
] as const;

export type Tool = (typeof GROUPS)[number][1][number];
export type Category = "全部" | (typeof GROUPS)[number][0];
export type ArtTool = "watermark" | "text" | "sticker";
export type PortraitTool = "reshape" | "skin" | "eyes" | "teeth" | "body";
export type SliderField = "brightness" | "contrast" | "saturation" | "blur";

export const LABELS: Record<Tool, string> = {
  recipe: "配方",
  erase: "AI消除",
  background: "抠图换背景",
  enhance: "AI变清晰",
  crop: "裁剪/旋转/改尺寸",
  watermark: "加水印",
  text: "加文字",
  sticker: "加贴纸",
  compress: "图片压缩",
  format: "格式转换",
  rename: "重命名",
  filter: "滤镜",
  light: "光效",
  color: "色彩",
  detail: "细节",
  reshape: "面部重塑",
  skin: "皮肤精修",
  eyes: "眼部精修",
  teeth: "牙齿美化",
  body: "全身美型",
};

export const FACE = [
  ["3D重塑", "shape", "上下 左右 倾斜 短脸 额头 中庭 下庭 人中 颅顶"],
  ["脸型", "face", "小脸 V脸 颧骨 下颌角 下巴长短 尖下巴 太阳穴 脸宽 下颌线 去双下巴 发际线"],
  ["眉毛", "brow", "粗细 长短 眉峰 间距 上下 倾斜 眉头间距"],
  ["眼睛", "eye", "大小 眼瞳大小 长度 眼高 眼距 上下 倾斜 内眼角 外眼角 眼尾上扬 眼睑下至"],
  ["鼻子", "nose", "大小 鼻高 鼻翼 山根 鼻梁 鼻尖"],
  ["嘴唇", "lip", "大小 上下 左右 宽度 倾斜 微笑 丰唇 M唇"],
] as const;
export const PORTRAIT = {
  skin: "祛斑祛痘 磨皮 美白 红润",
  eyes: "亮眼 祛黑眼圈",
  teeth: "牙齿美白",
  body: "瘦腿 瘦腰 美胯 丰胸 瘦手臂 肩宽 直角肩 天鹅颈 脖子长短 脖子粗细 小头",
};

export const LIGHT = [
  ["智能补光", "fillLight"],
  ["亮度", "brightness"],
  ["对比度", "contrast"],
  ["曝光", "exposure"],
  ["光感", "glow"],
  ["高光", "highlights"],
  ["暗部", "shadows"],
  ["氛围", "atmosphere"],
  ["褪色", "fade"],
  ["去灰", "dehaze"],
] as const;
export const DETAIL = [
  ["锐化", "sharpness"],
  ["清晰度", "clarity"],
  ["暗角", "vignette"],
  ["颗粒", "grain"],
  ["色散", "fringe"],
  ["模糊", "blur"],
] as const;
export const COLOR = [
  ["饱和度", "saturation"],
  ["色温", "temperature"],
  ["色调", "tint"],
] as const;
export const FILTERS = [
  ["基础", "自然 黑白色 通透"],
  ["自然", "小美好 小森林 橘粉"],
  ["美食", "暖食 蜜桃 清茶"],
  ["人物", "柔光 奶油 冷白"],
  ["质感", "高光 沉静 雾蓝"],
  ["LOMO", "LOMO 浓郁 漏光"],
  ["电影感", "青橙 胶片 夜幕"],
  ["中国潮色", "朱砂 青瓷 墨色"],
  ["艺术", "棕褐 铅灰 琥珀"],
  ["胶片", "负片 晴空 日落"],
  ["时尚", "摩登 都市 霓虹"],
] as const;
export const ERASE = [
  ["watermark", "去水印"],
  ["logo", "去LOGO"],
  ["text", "去文字"],
  ["document", "文档水印"],
  ["people", "全部人像"],
  ["passerby", "仅路人"],
] as const;
export const ENHANCE = [
  ["hd", "高清"],
  ["ultra", "AI超清"],
  ["repair", "全能修复"],
  ["night", "夜景"],
  ["portrait", "人像"],
  ["text", "文字"],
] as const;

export function tuningTool(key: string): Tool {
  if (key.includes(":")) {
    const family = key.split(":")[0]!;
    return Object.hasOwn(PORTRAIT, family) ? (family as PortraitTool) : "reshape";
  }
  if (LIGHT.some(([, k]) => k === key)) return "light";
  if (DETAIL.some(([, k]) => k === key)) return "detail";
  return "color";
}

export function activeTools(st: ImageEditStateDTO, t: BatchTools): Tool[] {
  const used = new Set<Tool>();
  if (t.erase.length || t.autoErase.length) used.add("erase");
  if (t.background) used.add("background");
  if (t.enhance) used.add("enhance");
  if (
    (st.cropEnabled &&
      (st.rotate || st.flipH || st.flipV || st.cropRatio || +st.dimW || +st.dimH || st.cropBox)) ||
    st.customCropCount
  )
    used.add("crop");
  for (const l of t.layers) used.add(l.kind as ArtTool);
  if (t.compress || (st.formatEnabled && +st.quality)) used.add("compress");
  if (st.formatEnabled && st.format && st.format !== "original") used.add("format");
  if (t.rename) used.add("rename");
  if (t.filter) used.add("filter");
  if (st.adjustEnabled && (st.brightness || st.contrast)) used.add("light");
  if (st.adjustEnabled && st.saturation) used.add("color");
  if (st.grayscale || (st.adjustEnabled && (st.blur || st.sharpen))) used.add("detail");
  for (const k of Object.keys(t.tuning)) used.add(tuningTool(k));
  return GROUPS.flatMap(([, ids]) => ids.filter((id) => used.has(id)));
}

export function newLayer(kind: ArtTool, extra: Partial<Layer>): Layer {
  const watermark = kind === "watermark";
  return {
    kind,
    x: watermark ? 0.78 : 0.5,
    y: watermark ? 0.87 : 0.5,
    size: watermark ? 30 : 40,
    angle: 0,
    opacity: watermark ? 65 : 100,
    ...extra,
  };
}

export function updateLayer(t: BatchTools, index: number, patch: Partial<Layer>): BatchTools {
  return { ...t, layers: t.layers.map((layer, i) => (i === index ? { ...layer, ...patch } : layer)) };
}

export const BACKDROPS = [
  ["landscape", "风景"],
  ["studio", "带货背景"],
  ["podium", "展台"],
  ["lifestyle", "清新生活"],
  ["sunlight", "光影"],
  ["prism", "炫彩渐变"],
  ["red", "红色喜庆"],
  ["ink", "中国风"],
  ["linen", "纹理"],
  ["tech", "科技背景"],
] as const;
