package odb

import (
	"math"
	"regexp"
	"strings"
)

const (
	inchToMm = 25.4
	milToMm  = 0.0254
)

// pf 把 JS parseFloat 语义（前导数字，失败为 NaN）收敛为一个返回值。
func pf(s string) float64 {
	v, ok := jsParseFloat(s)
	if !ok {
		return math.NaN()
	}
	return v
}

// pi 把 JS parseInt 语义（前导整数，失败为 NaN）收敛为 float64（NaN 可传播）。
func pi(s string) float64 {
	v, ok := jsParseInt(s)
	if !ok {
		return math.NaN()
	}
	return float64(v)
}

// piIdx 把 JS parseInt 语义收敛为 int（失败时 0；仅病态数据才会走到，
// TS 版此时 JSON 输出 null，Go 以 0 近似——symbol 索引在真实数据中恒为合法整数）。
func piIdx(s string) int {
	v, ok := jsParseInt(s)
	if !ok {
		return 0
	}
	return v
}

var (
	reSymRot = regexp.MustCompile(`^(.*)_([\d.]+)$`)
	reBase   = regexp.MustCompile(`(?i)^[a-z]`)
	reRect   = regexp.MustCompile(`(?i)^rect([\d.]+)x([\d.]+)(?:xr([\d.]+))?$`)
	reSquare = regexp.MustCompile(`(?i)^square([\d.]+)(?:x([\d.]+))?$`)
	reOval   = regexp.MustCompile(`(?i)^oval([\d.]+)x([\d.]+)$`)
	reOct    = regexp.MustCompile(`(?i)^oct([\d.]+)x([\d.]+)(?:x([\d.]+))?$`)
	reDonut  = regexp.MustCompile(`(?i)^donut([\d.]+)(?:x([\d.]+))?$`)
	reRound  = regexp.MustCompile(`(?i)^r([\d.]+)$`)
	reAnyNum = regexp.MustCompile(`[\d.]+`)
)

// jsMod 对应 JS 的 %（取模，符号随被除数），Go 的 math.Mod 语义相同。
func jsMod(a, b float64) float64 { return math.Mod(a, b) }

// f64 生成一个指向 v 的指针（可选字段填充用）。
func f64(v float64) *float64 { return &v }

// parseSymbol 对应 odb.ts 的 parseSymbol（odb.ts:108）。
// ODB++ 允许在定义末尾追加 `_<angle>` 表示符号自身旋转（如 oval39.3701x62.9921_216），
// 统一先剥离后缀再解析形状，避免带旋转的符号落入 unknown 兜底。
func parseSymbol(def string) OdbSymbol {
	s := strings.TrimSpace(def)

	// 剥离尾部旋转后缀 `_<number>`（如 _216、_72.5）
	rot := 0.0
	if m := reSymRot.FindStringSubmatch(s); m != nil {
		base := m[1]
		angle, ok := jsParseFloat(m[2])
		// 仅当基础部分本身以字母开头时才认定为旋转后缀
		if ok && !math.IsInf(angle, 0) && reBase.MatchString(base) {
			s = base
			rot = jsMod(jsMod(angle, 360)+360, 360)
		}
	}

	withRot := func(sym OdbSymbol) OdbSymbol {
		if rot != 0 {
			sym.Rot = f64(rot)
		}
		return sym
	}

	// Standard ODB++ thermal symbols. Do not collapse these into a round/rect
	// approximation: the spoke gaps determine the actual electrical copper shape.
	if thermal, ok := parseThermalSymbol(s); ok {
		return withRot(thermal)
	}

	// rectWxHxrR / rectWxH
	if m := reRect.FindStringSubmatch(s); m != nil {
		r := 0.0
		if m[3] != "" {
			r = pf(m[3]) * milToMm
		}
		return withRot(OdbSymbol{
			Kind: "rect",
			W:    pf(m[1]) * milToMm,
			H:    pf(m[2]) * milToMm,
			R:    f64(r),
		})
	}
	// squareWxH / squareW
	if m := reSquare.FindStringSubmatch(s); m != nil {
		w := pf(m[1]) * milToMm
		h := w
		if m[2] != "" {
			h = pf(m[2]) * milToMm
		}
		return withRot(OdbSymbol{Kind: "square", W: w, H: h})
	}
	// ovalWxH
	if m := reOval.FindStringSubmatch(s); m != nil {
		return withRot(OdbSymbol{Kind: "oval", W: pf(m[1]) * milToMm, H: pf(m[2]) * milToMm})
	}
	// octWxHxS（第三段在 TS 版中匹配但未使用）
	if m := reOct.FindStringSubmatch(s); m != nil {
		return withRot(OdbSymbol{Kind: "oct", W: pf(m[1]) * milToMm, H: pf(m[2]) * milToMm})
	}
	// donutDxDi / donutD
	if m := reDonut.FindStringSubmatch(s); m != nil {
		d := pf(m[1]) * milToMm
		inner := d * 0.5
		if m[2] != "" {
			inner = pf(m[2]) * milToMm
		}
		return withRot(OdbSymbol{Kind: "donut", W: d, H: d, D: f64(d), Inner: f64(inner)})
	}
	// rD（圆，直径）
	if m := reRound.FindStringSubmatch(s); m != nil {
		d := pf(m[1]) * milToMm
		return withRot(OdbSymbol{Kind: "round", W: d, H: d, D: f64(d)})
	}
	// 退化：尝试提取首个数字作为圆直径
	d := 1.0
	if m := reAnyNum.FindString(s); m != "" {
		d = pf(m) * milToMm
	}
	return withRot(OdbSymbol{Kind: "unknown", W: d, H: d, D: f64(d)})
}


// parseThermalSymbol decodes standard ODB++ thermal symbol parameters.
// ODB++ dimensions are expressed in mil; angles and spoke counts are unitless.
func parseThermalSymbol(name string) (OdbSymbol, bool) {
	lower := strings.ToLower(name)
	prefixes := []string{"oblong_ths", "rc_ths", "rc_tho", "sr_ths", "s_ths", "s_tho", "s_thr", "o_ths", "thr", "ths"}
	prefix := ""
	for _, candidate := range prefixes {
		if strings.HasPrefix(lower, candidate) { prefix = candidate; break }
	}
	if prefix == "" { return OdbSymbol{}, false }
	parts := strings.Split(strings.TrimPrefix(lower, prefix), "x")
	if len(parts) < 5 { return OdbSymbol{}, false }
	values := make([]float64, len(parts))
	for i, part := range parts {
		v, ok := jsParseFloat(part)
		if !ok || math.IsNaN(v) || math.IsInf(v, 0) { return OdbSymbol{}, false }
		values[i] = v
	}
	width, height := values[0]*milToMm, values[0]*milToMm
	if prefix == "rc_ths" || prefix == "rc_tho" || prefix == "o_ths" || prefix == "oblong_ths" {
		height = values[1]*milToMm
	}
	const angleIndex, spokeIndex, gapIndex = 2, 3, 4
	if width <= 0 || height <= 0 || values[spokeIndex] < 1 || values[spokeIndex] > 16 || math.Trunc(values[spokeIndex]) != values[spokeIndex] { return OdbSymbol{}, false }
	spokes := int(values[spokeIndex])
	gap := values[gapIndex]*milToMm
	if gap <= 0 { return OdbSymbol{}, false }
	sym := OdbSymbol{Kind:"thermal",W:width,H:height,ThermalStyle:prefix,ThermalAngle:values[angleIndex],ThermalSpokes:spokes,ThermalGap:gap}
	if prefix == "thr" || prefix == "ths" || prefix == "s_ths" || prefix == "s_tho" || prefix == "s_thr" || prefix == "sr_ths" {
		sym.Inner = f64(values[1]*milToMm)
	}
	if prefix == "rc_ths" || prefix == "rc_tho" {
		if len(values) > 5 { sym.ThermalAirGap = values[5]*milToMm }
	}
	if prefix == "o_ths" || prefix == "oblong_ths" {
		if len(values) > 5 { sym.ThermalLineWidth = values[5]*milToMm }
	}
	return sym, true
}


// ParseSymbolForDRCTest exposes standard symbol parsing to sibling-package tests.
func ParseSymbolForDRCTest(name string) (OdbSymbol, bool) { return parseThermalSymbol(name) }
