package prompts

import (
	"fmt"
	"strings"
)

// 一张母图（或一条主题）裂变出的张数范围；0 表示未设置，按 DefaultFissionCount。
const (
	FissionMinCount     = 2
	FissionMaxCount     = 10
	DefaultFissionCount = 4
)

// ClampFissionCount 把裂变张数收敛到 [FissionMinCount, FissionMaxCount]；未设置（<=0）时用默认张数。
func ClampFissionCount(n int) int {
	if n <= 0 {
		return DefaultFissionCount
	}
	return min(max(n, FissionMinCount), FissionMaxCount)
}

// DefaultFissionPrompt 是各裂变方向共用的可编辑要求：母图只作选题与卖点参考，每张重新创作。
const DefaultFissionPrompt = `把附件母图当作选题参考，不要在原图上修改。先提炼母图的题材和吸引人的卖点，再从零创作一幅全新的完整画面：题材不变，但主体的造型、姿态和所处场景要重新设计，构图、元素和细节重新安排，不复制母图的局部、轮廓或排版。画面完整、主体清晰，适合直接用于印刷，不添加文字、水印、边框或拼图。`

// PreviousFissionPrompt 用于识别旧工作区中仍依赖附件的原版默认文案。
const PreviousFissionPrompt = `以附件母图为唯一视觉来源，先识别主体、关键造型、主题与最有辨识度的元素，再进行原创性重构。保留能让人认出母图的核心特征，不要照搬原图的整体布局或细节。画面完整、主体清晰，细节自然，不添加无关文字、水印或拼图。`

// IsDefaultFissionPrompt 只匹配内置母图文案，保留用户改写过的草稿。
func IsDefaultFissionPrompt(text string) bool {
	return SameText(text, DefaultFissionPrompt) || SameText(text, PreviousFissionPrompt)
}

// fissionDirections 是「换画风」方向池：每张变体取一个，在构图、景别、视角、配色和画风上同时拉开差异。
var fissionDirections = [FissionMaxCount]string{
	"方向一（高调左上偏心特写）：将最具辨识度的主体大幅放大并紧贴画面左上角做大胆不对称裁切，右下方留出大面积明亮纯白或浅暖米色负空间，柔和顺光与细腻特写质感。",
	"方向二（冷调低地平线远景）：将主体大幅缩小置于画面最下方四分之一处并融入开阔户外或建筑远景，上方四分之三留出大片明亮冷蓝天空与水平云层空间，广角自然漫射光。",
	"方向三（正俯视平铺构成）：正90度垂直俯视平铺（Flat-lay），打破单一主体，将核心元素拆解重组为多个大小错落的独立单元，均匀散布于整个画幅的几何平面网格中，高饱和撞色扁平插画语言。",
	"方向四（暗调右侧斜仰）：通体深炭黑或午夜蓝高对比暗背景，低角度斜仰视角，主体偏画面右侧呈倾斜动势并带强金色侧逆光轮廓高光，厚重画布肌理与大面积深暗负空间。",
	"方向五（居中徽章式对称）：主体居中置于圆形或拱形徽章框内，四周环绕左右对称的装饰纹样，复古限色丝网印刷风格，只用两到三种饱和色和粗描边。",
	"方向六（极简单线留白）：用单色连续线条勾勒主体，只保留最少的元素，画面六成以上为干净留白，黑白或单一点缀色的现代极简线稿。",
	"方向七（对角线水彩晕染）：主体沿左下到右上的对角线展开，柔和粉彩水彩湿画法，边缘自然晕染渗化，可见纸张纹理，明亮通透。",
	"方向八（几何硬边色块）：用三角形与多边形硬边色块重构主体与背景，画面被几何切面分割，低饱和莫兰迪或北欧配色，色块平整不过渡。",
	"方向九（剪影版画全景）：主体以纯色剪影出现在画面中下部的开阔场景里，背景是日落或黎明的大块平涂色带，木刻版画质感与强烈明暗对比。",
	"方向十（局部微距铺满）：只取主体最有辨识度的一个局部放大到铺满整个画面，强调材质纹理与细节，暖棕大地色系，侧光浅景深。",
}

// fissionKeepStyleDirections 是「保持画风」方向池：只改构图、视角、场景和光线，不指定新的画风或绘画媒介。
var fissionKeepStyleDirections = [FissionMaxCount]string{
	"方向一（左上偏心特写）：放大最有辨识度的主体，靠近画面左上方做不对称近景。采用柔和顺光，右下方用明亮、细节简洁的远景衬托主体，背景自然延伸到四角，保持画面完整。",
	"方向二（低地平线远景）：将主体缩小置于画面最下方四分之一处并融入开阔场景，上方四分之三是大片天空或远景。",
	"方向三（高角斜俯中景）：约45度高角度斜向下俯视的中景构图，主体偏画面右下方置于新场景的地面或台面环境中，左上方展开明亮的环境细节与斜射日光投影，单一主体清晰突出。",
	"方向四（暗调右侧仰视）：深色背景，低角度仰视，主体偏画面右侧，带侧逆光形成的明亮轮廓。",
	"方向五（居中对称）：主体正面居中，四周环绕左右对称排列的、与题材相关的元素。",
	"方向六（局部特写铺满）：只取主体最有辨识度的一个局部放大到铺满整个画面，突出细节。",
	"方向七（对角线动势）：主体沿左下到右上的对角线展开，呈奔跑、跳跃或伸展等动态姿势。",
	"方向八（背影或侧身）：主体转为背影或侧身，望向画面一侧的远处景物，人物或动物占画面三分之一以内。",
	"方向九（换季节与时段）：把场景换成雪景、雨夜或黄昏中的一种，光线和环境色随之整体改变。",
	"方向十（前景层次）：透过近处的枝叶或花丛看向主体，形成近、中、远三层景深，主体位于画面中部偏左。",
}

func fissionDirectionPool(keepStyle bool) *[FissionMaxCount]string {
	if keepStyle {
		return &fissionKeepStyleDirections
	}
	return &fissionDirections
}

// 每张变体共用的收尾要求。pHash 主要看大块明暗分布，所以明确要求主体位置、大小和背景明暗与母图不同。
const (
	fissionOutputRule        = "直接生成一张完整图片，不要文字说明，不能拼成多宫格，不添加文字或水印。"
	fissionMotherChangeStyle = "只借用母图的题材；主体的位置和大小、背景的明暗分布、主色调和画风都要与母图及其他变体明显不同。"
	fissionMotherKeepStyle   = "沿用母图的画风、笔触、线条和材质质感，让整组图像出自同一位画师；只改变构图、视角、场景和光线，主体的位置和大小、背景的明暗分布要与母图及其他变体明显不同。"
	fissionTextChangeStyle   = "与其他变体在构图、视角、背景明暗、主色调和画风上都明显不同。"
	fissionTextKeepStyle     = "整组沿用同一种画风和笔触，只改变构图、视角、场景和光线；主体的位置和大小、背景的明暗分布要与其他变体明显不同。"
)

// FissionPrompts 为同一张母图构造 n 条独立、可重试的提示词（n 经 ClampFissionCount 收敛）。
// keepStyle 为真时沿用母图画风，只改构图、视角、场景和光线。
func FissionPrompts(custom string, n int, keepStyle bool) []string {
	custom = strings.TrimSpace(custom)
	if custom == "" {
		custom = DefaultFissionPrompt
	}
	n = ClampFissionCount(n)
	pool := fissionDirectionPool(keepStyle)
	rule := fissionMotherChangeStyle
	if keepStyle {
		rule = fissionMotherKeepStyle
	}
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s\n\n%s\n\n这是同一母图的第 %d/%d 个独立变体。%s%s", custom, pool[i], i+1, n, fissionOutputRule, rule)
	}
	return out
}

// FissionTextPrompts 为「跳过参考图直接按提示词裂变」构造 n 条独立提示词。
// 留空或仍为依赖附件母图的默认文案时返回 nil；用户输入恰好 n 行非空方向时逐行对应 n 个变体，
// 否则把主题要求展开到 n 个差异化方向。keepStyle 为真时整组保持同一画风。
func FissionTextPrompts(custom string, n int, keepStyle bool) []string {
	custom = strings.TrimSpace(custom)
	if custom == "" || IsDefaultFissionPrompt(custom) {
		return nil
	}
	n = ClampFissionCount(n)
	rule := fissionTextChangeStyle
	if keepStyle {
		rule = fissionTextKeepStyle
	}
	var lines []string
	for _, raw := range strings.Split(custom, "\n") {
		if line := strings.TrimSpace(raw); line != "" {
			lines = append(lines, line)
		}
	}
	out := make([]string, n)
	if len(lines) == n {
		for i, line := range lines {
			out[i] = fmt.Sprintf("%s\n\n这是本组裂变的第 %d/%d 个独立变体。%s%s", line, i+1, n, fissionOutputRule, rule)
		}
		return out
	}
	pool := fissionDirectionPool(keepStyle)
	for i := range out {
		out[i] = fmt.Sprintf("%s\n\n%s\n\n这是同一主题的第 %d/%d 个独立变体。%s%s", custom, pool[i], i+1, n, fissionOutputRule, rule)
	}
	return out
}
