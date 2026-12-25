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
const micronToMm = 0.001

// featureUnitScales follows ODB++ features-file UNITS. If absent, the product
// model default is imperial; standard symbol dimensions are mils in INCH files
// and microns in MM files unless an explicit I/M suffix overrides the unit.
func featureUnitScales(text string) (float64,float64) {
	coord:=inchToMm
	for _,raw:=range strings.Split(strings.ReplaceAll(text,"\r\n","\n"),"\n") {
		line:=strings.ToUpper(strings.TrimSpace(raw))
		if strings.HasPrefix(line,"UNITS=") {
			switch strings.TrimSpace(strings.TrimPrefix(line,"UNITS=")) {
			case "MM": coord=1
			case "INCH": coord=inchToMm
			}
			break
		}
	}
	if coord==1 { return coord,micronToMm }
	return coord,milToMm
}

type parsedFeatures struct {
	symbols  map[int]OdbSymbol
	features []OdbFeature
	sourceFeatureCount int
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
	// ODB++ feature coordinates follow the file UNITS directive. If absent,
	// the product-model default is imperial; this parser retains that legacy default.
	coordinateScale, symbolScale := featureUnitScales(text)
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
	sourceFeatureIndex := 0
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
				symbols[idx] = parseSymbolWithScale(m[2], symbolScale)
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
		code := strings.ToUpper(parts[0])
		featureSourceIndex := -1
		switch code {
		case "P", "L", "A", "S", "T", "B":
			featureSourceIndex = sourceFeatureIndex
			sourceFeatureIndex++
		}
		if code == "P" && len(parts) >= 5 {
			x := pf(parts[1]) * coordinateScale
			y := pf(parts[2]) * coordinateScale
			pol := "P"
			if parts[4] == "N" {
				pol = "N"
			}
			symIdx := piIdx(parts[3])
			var orientationParts []string
			if len(parts) > 6 { orientationParts = parts[6:] }
			rotation, mirror := parsePadOrientation(orientationParts)
			f := OdbFeature{SourceIndex: featureSourceIndex, Kind: "pad", Symbol: symIdx, Polarity: pol, X: f64(x), Y: f64(y), Rotation: rotation, Mirror: mirror, Attributes: attrs}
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
			x1 := pf(parts[1]) * coordinateScale
			y1 := pf(parts[2]) * coordinateScale
			x2 := pf(parts[3]) * coordinateScale
			y2 := pf(parts[4]) * coordinateScale
			pol := "P"
			if parts[6] == "N" {
				pol = "N"
			}
			f := OdbFeature{SourceIndex: featureSourceIndex, Kind: "line", Symbol: piIdx(parts[5]), Polarity: pol, X1: f64(x1), Y1: f64(y1), X2: f64(x2), Y2: f64(y2), Attributes: attrs}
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
			x1 := pf(parts[1]) * coordinateScale
			y1 := pf(parts[2]) * coordinateScale
			x2 := pf(parts[3]) * coordinateScale
			y2 := pf(parts[4]) * coordinateScale
			cx := pf(parts[5]) * coordinateScale
			cy := pf(parts[6]) * coordinateScale
			pol := "P"
			if parts[8] == "N" {
				pol = "N"
			}
			f := OdbFeature{SourceIndex: featureSourceIndex, Kind: "arc", Symbol: piIdx(parts[7]), Polarity: pol, X1: f64(x1), Y1: f64(y1), X2: f64(x2), Y2: f64(y2), Cx: f64(cx), Cy: f64(cy), Attributes: attrs}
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
			var contours []OdbContour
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
					// 每个 OB 开始一个独立岛/孔轮廓；轮廓类型决定语义，
					// DRC 对完整轮廓集合采用 even-odd 填充，支持任意嵌套层级。
					pp := strings.Fields(l2)
					x := pf(argOrEmpty(pp, 1)) * coordinateScale
					y := pf(argOrEmpty(pp, 2)) * coordinateScale
					polyType := strings.ToUpper(argOrEmpty(pp, 3))
					if polyType != "I" && polyType != "H" { geometryIncomplete = true }
					c := [][]float64{{x, y}}
					contours = append(contours, OdbContour{Type: polyType, Points: c})
					cur = c
					i++
					continue
				}
				if strings.HasPrefix(l2, "OC") {
					pp := strings.Fields(l2)
					if cur == nil || len(pp) < 6 {
						geometryIncomplete = true
						i++
						continue
					}
					start := cur[len(cur)-1]
					endX, endY := pf(pp[1])*coordinateScale, pf(pp[2])*coordinateScale
					centerX, centerY := pf(pp[3])*coordinateScale, pf(pp[4])*coordinateScale
					arcPoints, ok := flattenSurfaceArc(start[0], start[1], endX, endY, centerX, centerY, strings.EqualFold(pp[5], "Y"))
					if !ok {
						geometryIncomplete = true
					} else {
						cur = append(cur, arcPoints...)
						contours[len(contours)-1].Points = cur
					}
					i++
					continue
				}
				if strings.HasPrefix(l2, "OS") {
					pp := strings.Fields(l2)
					x := pf(argOrEmpty(pp, 1)) * coordinateScale
					y := pf(argOrEmpty(pp, 2)) * coordinateScale
					if cur != nil {
						// Go 的 append 扩容会更换底层数组（JS 的 push 是引用语义），
						// 必须把新切片写回 contours，否则轮廓点会丢失
						cur = append(cur, []float64{x, y})
						contours[len(contours)-1].Points = cur
					}
					i++
					continue
				}
				if strings.HasPrefix(l2, "OE") {
					if cur == nil {
						geometryIncomplete = true
					} else if len(cur) < 4 || math.Hypot(cur[0][0]-cur[len(cur)-1][0], cur[0][1]-cur[len(cur)-1][1]) > 0.001 {
						// ODB++ requires an explicit closing endpoint equal to OB.
						// Do not silently close malformed contours in the DRC geometry model.
						geometryIncomplete = true
					}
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
			if cur != nil { geometryIncomplete = true } // 缺少 OE 的轮廓不能安全用于 DRC
			validContours := make([]OdbContour, 0, len(contours))
			for _, contour := range contours {
				if len(contour.Points) < 3 || (contour.Type != "I" && contour.Type != "H") { geometryIncomplete = true; continue }
				validContours = append(validContours, contour)
			}
			if len(validContours) > 0 {
				f := OdbFeature{SourceIndex: featureSourceIndex, Kind: "surface", Symbol: 0, Polarity: pol, Contours: validContours, GeometryIncomplete: geometryIncomplete}
				// 保留旧 Poly/Holes 字段供旧版前端兼容；完整 DRC 几何使用 Contours。
				for _, contour := range validContours {
					if contour.Type == "I" && len(f.Poly) == 0 { f.Poly = contour.Points }
					if contour.Type == "H" { f.Holes = append(f.Holes, contour.Points) }
					for _, p := range contour.Points { touch(p[0], p[1], 0) }
				}
				if len(f.Poly) > 0 { features = append(features, f) }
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
	return parsedFeatures{symbols: symbols, features: features, sourceFeatureCount: sourceFeatureIndex, vb: vb, color: color}
}


 // flattenSurfaceArc converts an ODB++ OC segment into a polyline. The maximum
 // chord error is 0.01 mm; invalid radii or impractically large tessellations are
 // rejected so DRC never silently treats a malformed arc as a straight edge.
func flattenSurfaceArc(sx, sy, ex, ey, cx, cy float64, clockwise bool) ([][]float64, bool) {
	const maxChordError = 0.01
	const maxSegments = 4096
	rx, ry := sx-cx, sy-cy
	r := math.Hypot(rx, ry)
	rer := math.Hypot(ex-cx, ey-cy)
	if r <= 0 || math.IsNaN(r) || math.IsInf(r, 0) || math.Abs(r-rer) > math.Max(0.02, r*1e-4) {
		return nil, false
	}
	a0, a1 := math.Atan2(ry, rx), math.Atan2(ey-cy, ex-cx)
	delta := a1-a0
	if clockwise {
		for delta >= 0 { delta -= 2*math.Pi }
	} else {
		for delta <= 0 { delta += 2*math.Pi }
	}
	maxStep := math.Pi
	if maxChordError < r { maxStep = 2 * math.Acos(1-maxChordError/r) }
	if maxStep <= 0 || math.IsNaN(maxStep) { return nil, false }
	segments := int(math.Ceil(math.Abs(delta)/maxStep))
	if segments < 1 { segments = 1 }
	if segments > maxSegments { return nil, false }
	points := make([][]float64, 0, segments)
	for i := 1; i <= segments; i++ {
		if i == segments { points = append(points, []float64{ex, ey}); continue }
		a := a0 + delta*float64(i)/float64(segments)
		points = append(points, []float64{cx+r*math.Cos(a), cy+r*math.Sin(a)})
	}
	return points, true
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
