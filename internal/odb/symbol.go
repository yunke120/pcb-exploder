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
	if thermal, ok := parseThermalSymbolScale(s, milToMm); ok {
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

func parseSymbolWithScale(def string, defaultScale float64) OdbSymbol {
	fields:=strings.Fields(strings.TrimSpace(def))
	if len(fields)==0 { return parseSymbol(def) }
	name:=fields[0]
	scale:=defaultScale
	if len(fields)>1 {
		switch strings.ToUpper(fields[1]) { case "I": scale=milToMm; case "M": scale=micronToMm }
	}
	// Preserve the standard-symbol rotation suffix before parsing dimensions.
	rot:=0.0
	if m:=reSymRot.FindStringSubmatch(name); m!=nil {
		if angle,ok:=jsParseFloat(m[2]); ok && !math.IsInf(angle,0) && reBase.MatchString(m[1]) {
			name=m[1]; rot=jsMod(jsMod(angle,360)+360,360)
		}
	}
	if thermal,ok:=parseThermalSymbolScale(name,scale); ok {
		if rot!=0 { thermal.Rot=f64(rot) }
		return thermal
	}
	sym:=parseSymbolWithScaleBase(name,scale)
	if rot!=0 { sym.Rot=f64(rot) }
	return sym
}

func parseSymbolWithScaleBase(def string, scale float64) OdbSymbol {
	s:=strings.TrimSpace(def)
	if m:=reRect.FindStringSubmatch(s); m!=nil { r:=0.0; if m[3]!="" { r=pf(m[3])*scale }; return OdbSymbol{Kind:"rect",W:pf(m[1])*scale,H:pf(m[2])*scale,R:f64(r)} }
	if m:=reSquare.FindStringSubmatch(s); m!=nil { w:=pf(m[1])*scale; h:=w; if m[2]!="" { h=pf(m[2])*scale }; return OdbSymbol{Kind:"square",W:w,H:h} }
	if m:=reOval.FindStringSubmatch(s); m!=nil { return OdbSymbol{Kind:"oval",W:pf(m[1])*scale,H:pf(m[2])*scale} }
	if m:=reOct.FindStringSubmatch(s); m!=nil { return OdbSymbol{Kind:"oct",W:pf(m[1])*scale,H:pf(m[2])*scale} }
	if m:=reDonut.FindStringSubmatch(s); m!=nil { d:=pf(m[1])*scale; inner:=d*0.5; if m[2]!="" { inner=pf(m[2])*scale }; return OdbSymbol{Kind:"donut",W:d,H:d,D:f64(d),Inner:f64(inner)} }
	if m:=reRound.FindStringSubmatch(s); m!=nil { d:=pf(m[1])*scale; return OdbSymbol{Kind:"round",W:d,H:d,D:f64(d)} }
	d:=1.0; if m:=reAnyNum.FindString(s); m!="" { d=pf(m)*scale }; return OdbSymbol{Kind:"unknown",W:d,H:d,D:f64(d)}
}

func parseThermalSymbol(name string) (OdbSymbol, bool) { return parseThermalSymbolScale(name, milToMm) }

func parseThermalSymbolScale(name string, unitScale float64) (OdbSymbol, bool) {
	lower:=strings.ToLower(strings.TrimSpace(name))
	prefixes:=[]string{"oblong_ths","rc_ths","rc_tho","sr_ths","s_ths","s_tho","s_thr","o_ths","thr","ths"}
	prefix:=""
	for _,candidate:=range prefixes { if strings.HasPrefix(lower,candidate) { prefix=candidate; break } }
	if prefix=="" { return OdbSymbol{},false }
	// Once a thermal prefix is recognized, malformed parameters remain a thermal
	// symbol. This is intentional: DRC must warn, never downgrade it to a solid
	// round/unknown pad and silently claim clearance coverage.
	sym:=OdbSymbol{Kind:"thermal",ThermalStyle:prefix}
	if unitScale<=0 { return sym,true }
	parts:=strings.Split(strings.TrimPrefix(lower,prefix),"x")
	parse:=func(raw string)(float64,bool){ raw=strings.TrimSpace(strings.TrimPrefix(raw,"r")); v,ok:=jsParseFloat(raw); return v,ok&&!math.IsNaN(v)&&!math.IsInf(v,0) }
	values:=make([]float64,len(parts))
	valid:=true
	for i,p:=range parts { v,ok:=parse(p); if !ok { values[i]=math.NaN(); valid=false } else { values[i]=v } }
	if len(values)<5 { return sym,true }
	width,height:=values[0]*unitScale,values[0]*unitScale
	angleIndex,spokeIndex,gapIndex:=2,3,4
	switch prefix {
	case "thr","ths","s_ths","s_tho","s_thr","sr_ths":
		if math.IsNaN(values[1]) { return sym,true }
		if prefix=="s_ths" || prefix=="s_tho" || prefix=="s_thr" || prefix=="sr_ths" { height=width }
	case "rc_ths","rc_tho","o_ths","oblong_ths":
		if len(values)<6 || math.IsNaN(values[1]) { return sym,true }
		height=values[1]*unitScale
	}
	// Oval thermal's documented example places line-width before angle:
	// o_ths<ow>x<oh>x<lw>x<angle>x<num_spokes>x<gap>.
	if prefix=="o_ths" { angleIndex,spokeIndex,gapIndex=3,4,5; sym.ThermalLineWidth=values[2]*unitScale }
	if prefix=="oblong_ths" { sym.ThermalLineWidth=values[5]*unitScale; if len(parts)>6 { sym.ThermalCornerStyle=parts[6] } }
	if prefix=="rc_ths" || prefix=="rc_tho" {
		if len(values)>=8 {
			// Rounded rectangular thermal: ow, oh, angle, spokes, gap, line width, radius, corners.
			sym.ThermalLineWidth=values[5]*unitScale
			sym.ThermalCornerRadius=values[6]*unitScale
			if len(parts)>7 { sym.ThermalCorners=parts[7] }
		} else if len(values)>5 { sym.ThermalAirGap=values[5]*unitScale }
	}
	if width>0 && height>0 && !math.IsNaN(values[angleIndex]) && values[spokeIndex]>=1 && values[spokeIndex]<=16 && math.Trunc(values[spokeIndex])==values[spokeIndex] && values[gapIndex]>0 {
		sym.W,sym.H=width,height
		sym.ThermalAngle=values[angleIndex]
		sym.ThermalSpokes=int(values[spokeIndex])
		sym.ThermalGap=values[gapIndex]*unitScale
		if prefix=="thr" || prefix=="ths" || prefix=="s_ths" || prefix=="s_tho" || prefix=="s_thr" || prefix=="sr_ths" { sym.Inner=f64(values[1]*unitScale) }
	}
	if prefix=="s_ths" || prefix=="s_tho" || prefix=="rc_ths" {
		for i,p:=range parts {
			if strings.HasPrefix(p,"r") { if radius,ok:=parse(p); ok && radius>0 { sym.ThermalCornerRadius=radius*unitScale }; if i+1<len(parts) { sym.ThermalCorners=parts[i+1] }; break }
		}
	}
	_ = valid // malformed suffixes are preserved as thermal and rejected by DRC validation.
	return sym,true
}
