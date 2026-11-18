package odb

import (
	"regexp"
	"strings"
)

// 图层类型 → 显示元数据。对应 odb.ts 的 odbMeta（odb.ts:453）与 layers.ts 的 COLOR 表。

const colorUnknown = "#9aa7b4"

// layerColor 对应 layers.ts 的 layerColor（odb 解析器用到的 kinds 全部在表内）。
func layerColor(kind string) string {
	if c, ok := layerColors[kind]; ok {
		return c
	}
	return colorUnknown
}

var layerColors = map[string]string{
	"topCopper":         "#e08a3c",
	"bottomCopper":      "#c97a30",
	"innerCopper":       "#b06a28",
	"topSolderMask":     "#2f9e54",
	"bottomSolderMask":  "#278a48",
	"topSilkscreen":     "#eaeaea",
	"bottomSilkscreen":  "#dcdcdc",
	"topPaste":          "#cfcfcf",
	"bottomPaste":       "#bcbcbc",
	"keepout":           "#e8556a",
	"mechanical":        "#8c9aa6",
	"component":         "#7fd1e0",
	"outline":           "#ffffff",
	"drill":             "#8aa0b4",
	"unknown":           "#9aa7b4",
}

var (
	reIsBot    = regexp.MustCompile(`(?i)bot|comp_\+_bot|overlay_bot`)
	reNameTop  = regexp.MustCompile(`top`)
	reNameBot  = regexp.MustCompile(`bot`)
	reKeepout  = regexp.MustCompile(`(?i)keepout`)
)

// odbMeta 对应 odb.ts 的 odbMeta（odb.ts:453）。
// 注意：LayerMeta.order 是“三维视图视觉叠放”提示（小=靠下），
// 与 matrix ROW 的物理叠层方向相反，排序图纸页序时用 ROW。
func odbMeta(ltype, name string, row int) LayerMeta {
	// TS 版先 type.toUpperCase()、name.toLowerCase()；ltype 由调用方传大写
	lower := strings.ToLower(name)
	isBot := reIsBot.MatchString(lower)
	make := func(kind, label string, order int, renderable bool) LayerMeta {
		return LayerMeta{Kind: kind, Name: label, Color: layerColor(kind), Order: order, Renderable: renderable}
	}
	switch ltype {
	case "SIGNAL":
		if reNameTop.MatchString(lower) {
			return make("topCopper", "顶层铜箔 (Top Copper)", 100, true)
		}
		if reNameBot.MatchString(lower) {
			return make("bottomCopper", "底层铜箔 (Bottom Copper)", 30, true)
		}
		return make("innerCopper", "内层铜箔 "+name, 40+(row%20), true)
	case "POWER_GROUND", "PLANE":
		// 电源/地平面层（通常为负片）：作为内层铜箔参与印制板图导出
		return make("innerCopper", "内层铜箔 "+name, 40+(row%20), true)
	case "SOLDER_MASK":
		if isBot {
			return make("bottomSolderMask", "底层阻焊 (Bottom Solder Mask)", 20, true)
		}
		return make("topSolderMask", "顶层阻焊 (Top Solder Mask)", 110, true)
	case "SOLDER_PASTE":
		if isBot {
			return make("bottomPaste", "底层钢网 (Bottom Paste)", 25, true)
		}
		return make("topPaste", "顶层钢网 (Top Paste)", 130, true)
	case "SILK_SCREEN":
		if isBot {
			return make("bottomSilkscreen", "底层丝印 (Bottom Silkscreen)", 10, true)
		}
		return make("topSilkscreen", "顶层丝印 (Top Silkscreen)", 120, true)
	case "COMPONENT":
		return make("component", "元件层 "+name, 135, true)
	case "DRILL":
		return make("drill", "钻孔 (Drill)", -1, false)
	case "DOCUMENT":
		// 机械/尺寸/标注等文档层不展开渲染；仅 Keep-out 作为可高亮层保留
		if reKeepout.MatchString(lower) {
			return make("keepout", "禁止布线层 (Keep-out)", 60, true)
		}
		return make("mechanical", "机械层 "+name, 140, false)
	default:
		return make("unknown", name, 150, true)
	}
}
