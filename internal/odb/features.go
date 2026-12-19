package odb

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

var (
	reSymDef   = regexp.MustCompile(`^\$(\d+)\s+(.+)$`)
	reLayerClr = regexp.MustCompile(`(?i)Layer_Color\s*=\s*(\d+)`)
	reAttrName = regexp.MustCompile(`^@(\d+)\s+(\S+)`)
	reAttrText = regexp.MustCompile(`^&(\d+)\s+(.*)$`)
)

// parseLayerColor 对应 odb.ts 的 parseLayerColor（odb.ts:202）。
// ODB++ 以十进制整数存放颜色，字节序为 0xBBGGRR（顶层 255=红、底层 16711680=蓝，
// 与 PCB 行业惯例一致）。
func parseLayerColor(raw string) (string, bool) {
	n, ok := jsParseInt(strings.TrimSpace(raw))
	if !ok || n < 0 || n > 0xFFFFFF {
		return "", false
	}
	r := n & 0xFF
	g := (n >> 8) & 0xFF
	b := (n >> 16) & 0xFF
	return fmt.Sprintf("#%02x%02x%02x", r, g, b), true
}

// parsedFeatures 对应 odb.ts 的 ParsedFeatures。
type parsedFeatures struct {
	symbols  map[int]OdbSymbol
	features []OdbFeature
	vb       ViewBox
	color    string // "" 表示未定义（TS undefined）
}

// parseFeatures 对应 odb.ts 的 parseFeatures（odb.ts:212）。
// 逐行解析 features 文件：$N 符号定义、P 焊盘、L 走线、A 圆弧（起终重合=整圆）、
// S 表面（OB/OS/OE/SE 轮廓序列，首条外轮廓+后续内孔，evenodd 填充）。
// 其余（@ & # 定义、TO 文本对象等）跳过，仅提取 #Layer_Color。
func parseFeatures(text string) parsedFeatures {
	symbols := make(map[int]OdbSymbol)
	features := []OdbFeature{}
	minX := math.Inf(1)
	minY := math.Inf(1)
	maxX := math.Inf(-1)
	maxY := math.Inf(-1)
	color := ""
	attrNames := make(map[int]string)
	attrTexts := make(map[int]string)

	touch := func(x, y float64, r float64) {
		minX = math.Min(minX, x-r)
		minY = math.Min(minY, y-r)
		maxX = math.Max(maxX, x+r)
		maxY = math.Max(maxY, y+r)
	}

	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	n := len(lines)
	i := 0
	for i < n {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			i++
			continue
		}
		// 符号定义 $N def
		if m := reSymDef.FindStringSubmatch(line); m != nil {
			idx, ok := jsParseInt(m[1])
			if ok {
				symbols[idx] = parseSymbol(m[2])
			}
			i++
			continue
		}
		// Feature attribute lookup tables must be retained for drill classification.
		if line[0] == '@' {
			if m := reAttrName.FindStringSubmatch(line); m != nil { if idx, ok := jsParseInt(m[1]); ok { attrNames[idx] = strings.TrimSpace(m[2]) } }
			i++; continue
		}
		if line[0] == '&' {
			if m := reAttrText.FindStringSubmatch(line); m != nil { if idx, ok := jsParseInt(m[1]); ok { attrTexts[idx] = strings.TrimSpace(m[2]) } }
			i++; continue
		}
		if line[0] == '#' {
			if color == "" { if mc := reLayerClr.FindStringSubmatch(line); mc != nil { if c, ok := parseLayerColor(mc[1]); ok { color = c } } }
			i++; continue
		}
		segments := strings.Split(line, ";")
		parts := strings.Fields(strings.TrimSpace(segments[0]))
		if len(parts) == 0 { i++; continue }
		attrs := parseFeatureAttributes(segments, attrNames, attrTexts)
		code := parts[0]
		if code == "P" && len(parts) >= 5 {
			x := pf(parts[1]) * inchToMm
			y := pf(parts[2]) * inchToMm
			pol := "P"
			if parts[4] == "N" {
				pol = "N"
			}
			symIdx := piIdx(parts[3])
			rotation, mirror := parsePadOrientation(parts[6:])
			f := OdbFeature{Kind: "pad", Symbol: symIdx, Polarity: pol, X: f64(x), Y: f64(y), Rotation: rotation, Mirror: mirror, Attributes: attrs}
			if len(parts) > 5 { f.DCode = piIdx(parts[5]) }
			if v, ok := attrs[".drill"]; ok { f.DrillType = drillOptionName(v) }
			features = append(features, f)
			sy, has := symbols[symIdx]
			r := 0.5
			if has {
				r = symRadiusPad(&sy)
			}
			touch(x, y, r)
			i++
			continue
		}
		if code == "L" && len(parts) >= 7 {
			x1 := pf(parts[1]) * inchToMm
			y1 := pf(parts[2]) * inchToMm
			x2 := pf(parts[3]) * inchToMm
			y2 := pf(parts[4]) * inchToMm
			pol := "P"
			if parts[6] == "N" {
				pol = "N"
			}
			f := OdbFeature{Kind: "line", Symbol: piIdx(parts[5]), Polarity: pol, X1: f64(x1), Y1: f64(y1), X2: f64(x2), Y2: f64(y2), Attributes: attrs}
			if len(parts) > 7 { f.DCode = piIdx(parts[7]) }
			features = append(features, f)
			sy, has := symbols[piIdx(parts[5])]
			r := 0.5
			if has {
				r = symRadiusLine(&sy)
			}
			touch(x1, y1, r)
			touch(x2, y2, r)
			i++
			continue
		}
		if code == "A" && len(parts) >= 9 {
			x1 := pf(parts[1]) * inchToMm
			y1 := pf(parts[2]) * inchToMm
			x2 := pf(parts[3]) * inchToMm
			y2 := pf(parts[4]) * inchToMm
			cx := pf(parts[5]) * inchToMm
			cy := pf(parts[6]) * inchToMm
			pol := "P"
			if parts[8] == "N" {
				pol = "N"
			}
			f := OdbFeature{Kind: "arc", Symbol: piIdx(parts[7]), Polarity: pol, X1: f64(x1), Y1: f64(y1), X2: f64(x2), Y2: f64(y2), Cx: f64(cx), Cy: f64(cy), Attributes: attrs}
			if len(parts) > 9 { f.DCode = piIdx(parts[9]); if len(parts) > 10 { f.ArcCW = strings.EqualFold(parts[10], "Y") } }
			features = append(features, f)
			sy, has := symbols[piIdx(parts[7])]
			r := 0.5
			if has {
				r = symRadiusLine(&sy)
			}
			touch(x1, y1, r)
			touch(x2, y2, r)
			touch(cx, cy, r)
			i++
			continue
		}
		if code == "S" {
			// 表面（填充多边形）：S polarity [window] 随后逐条轮廓，每条以 OB 起始、OS 续点、
			// OE 结束；同一条 S 内第一个 OB 为外轮廓，后续 OB（隔离环等）为内孔。
			// 每条轮廓都是独立多边形，渲染时以 evenodd 规则填充（外填内空）。
			pol := "P"
			if len(parts) > 1 && parts[1] == "N" {
				pol = "N"
			}
			var contours [][][]float64
			var cur [][]float64
			geometryIncomplete := false
			i++
			for i < n {
				l2 := strings.TrimSpace(strings.SplitN(lines[i], ";", 2)[0])
				if l2 == "" {
					i++
					continue
				}
				if strings.HasPrefix(l2, "OB") || strings.HasPrefix(l2, "OH") {
					// 开始一条新轮廓（外轮廓或内孔）；OH 也为部分导出器的孔内轮廓起点
					pp := strings.Fields(l2)
					x := pf(argOrEmpty(pp, 1)) * inchToMm
					y := pf(argOrEmpty(pp, 2)) * inchToMm
					polyType := strings.ToUpper(argOrEmpty(pp, 3))
					if len(contours) == 0 && polyType != "I" || len(contours) > 0 && polyType != "H" {
						// Current surface geometry supports one island with zero or more holes.
						// Additional islands/nested islands need a polygon-set representation.
						geometryIncomplete = true
					}
					c := [][]float64{{x, y}}
					contours = append(contours, c)
					cur = c
					i++
					continue
				}
				if strings.HasPrefix(l2, "OC") {
					// ODB++ surface arcs are not yet converted into exact/flattened contour geometry.
					geometryIncomplete = true
					i++
					continue
				}
				if strings.HasPrefix(l2, "OS") {
					pp := strings.Fields(l2)
					x := pf(argOrEmpty(pp, 1)) * inchToMm
					y := pf(argOrEmpty(pp, 2)) * inchToMm
					if cur != nil {
						// Go 的 append 扩容会更换底层数组（JS 的 push 是引用语义），
						// 必须把新切片写回 contours，否则轮廓点会丢失
						cur = append(cur, []float64{x, y})
						contours[len(contours)-1] = cur
					}
					i++
					continue
				}
				if strings.HasPrefix(l2, "OE") {
					cur = nil
					i++
					continue
				}
				if strings.HasPrefix(l2, "SE") {
					i++
					break
				}
				i++
			}
			if len(contours) > 0 && len(contours[0]) >= 3 {
				f := OdbFeature{Kind: "surface", Symbol: 0, Polarity: pol, Poly: contours[0], GeometryIncomplete: geometryIncomplete}
				if len(contours) > 1 {
					f.Holes = contours[1:]
				}
				features = append(features, f)
				for _, c := range contours {
					for _, p := range c {
						touch(p[0], p[1], 0)
					}
				}
			}
			continue
		}
		// 其余（TO 文本对象等）跳过
		i++
	}

	// Include the complete directed arc sweep in the layer view box.
	for _, f := range features {
		if f.Kind == "arc" {
			r := 0.0
			if sy, ok := symbols[f.Symbol]; ok { r = symRadiusLine(&sy) }
			for _, p := range arcPolyline(&f, symbols) { touch(p[0], p[1], r) }
		}
	}
	vb := ViewBox{MinX: 0, MinY: 0, W: 1, H: 1}
	if !math.IsInf(minX, 0) && !math.IsNaN(minX) {
		vb = ViewBox{MinX: minX, MinY: minY, W: maxX - minX, H: maxY - minY}
	}
	return parsedFeatures{symbols: symbols, features: features, vb: vb, color: color}
}

// argOrEmpty 取 pp[i]，越界时返回空串（JS 的 pp[i] 为 undefined → parseFloat 为 NaN）。
func argOrEmpty(pp []string, i int) string {
	if i < len(pp) {
		return pp[i]
	}
	return ""
}

// symRadiusPad 对应 (sy?.d ?? sy?.w ?? 1)/2 —— pad 的包围半径。
func symRadiusPad(sy *OdbSymbol) float64 {
	if sy.D != nil {
		return *sy.D / 2
	}
	return math.Hypot(sy.W, sy.H) / 2
}

// symRadiusLine 对应 (sy?.d ?? Math.min(sy?.w ?? 1, sy?.h ?? 1))/2 —— 走线/圆弧的半径。
func symRadiusLine(sy *OdbSymbol) float64 {
	if sy.D != nil {
		return *sy.D / 2
	}
	return math.Min(sy.W, sy.H) / 2
}


func parseFeatureAttributes(segments []string, names map[int]string, texts map[int]string) map[string]string {
	out := make(map[string]string)
	if len(segments) < 2 { return out }
	for _, item := range strings.Split(segments[1], ",") {
		kv := strings.SplitN(strings.TrimSpace(item), "=", 2)
		if len(kv) == 0 { continue }
		idx, ok := jsParseInt(kv[0])
		if !ok { continue }
		name := names[idx]
		if name == "" { continue }
		value := ""
		if len(kv) == 2 { value = strings.TrimSpace(kv[1]) }
		// .drill is an OPTION index; do not mistake its numeric value for a TEXT-table index.
		if name != ".drill" {
			if textIdx, ok := jsParseInt(value); ok {
				if text, found := texts[textIdx]; found { value = text }
			}
		}
		out[name] = value
	}
	return out
}
func drillOptionName(value string) string {
	switch strings.TrimSpace(strings.ToLower(value)) { case "0": return "plated"; case "1": return "non_plated"; case "2": return "via"; default: return strings.ToLower(strings.TrimSpace(value)) }
}
func parsePadOrientation(parts []string) (*float64,bool) {
	if len(parts)==0 { return nil,false }; code,ok:=jsParseInt(parts[0]); if !ok { return nil,false }
	switch code { case 0,1,2,3: return f64(float64(code)*90),false; case 4,5,6,7: return f64(float64(code-4)*90),true; case 8,9: angle:=0.0; if len(parts)>1 { angle=pf(parts[1]) }; return f64(angle),code==9 }
	return nil,false
}
