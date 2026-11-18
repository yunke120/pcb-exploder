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
