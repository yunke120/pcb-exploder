package odb

import (
	"math"
	"strings"
	"strconv"
)

// parseProfile 对应 odb.ts 的 parseProfile（odb.ts:429）。
// 优先用完整 OB/OS/OC 轮廓计算包含圆弧极值的包围盒；缺少单位时回退旧版 OS/OB 近似。
func parseProfile(text string) (ViewBox, bool) {
	if contours, complete := parseProfileContours(text); complete && len(contours) > 0 {
		var pts [][]float64
		for _, contour := range contours { pts = append(pts, contour.Points...) }
		return profileBounds(pts)
	}
	// Legacy fallback for profile files without an explicit UNITS record. This
	// preserves the previous view-box behavior, but such data is never used for
	// negative-layer reconstruction because its unit scale is ambiguous.
	var pts [][]float64
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "OS") || strings.HasPrefix(line, "OB") {
			p := strings.Fields(line)
			if len(p) >= 3 { pts = append(pts, []float64{pf(p[1]) * inchToMm, pf(p[2]) * inchToMm}) }
		}
	}
	return profileBounds(pts)
}

func profileBounds(pts [][]float64) (ViewBox, bool) {
	if len(pts) < 3 { return ViewBox{}, false }
	minX,minY,maxX,maxY:=math.Inf(1),math.Inf(1),math.Inf(-1),math.Inf(-1)
	for _,pt:=range pts {
		if len(pt)<2 || math.IsNaN(pt[0]) || math.IsNaN(pt[1]) { continue }
		minX=math.Min(minX,pt[0]); minY=math.Min(minY,pt[1])
		maxX=math.Max(maxX,pt[0]); maxY=math.Max(maxY,pt[1])
	}
	if math.IsInf(minX,0) || math.IsInf(minY,0) { return ViewBox{},false }
	return ViewBox{MinX:minX,MinY:minY,W:maxX-minX,H:maxY-minY},true
}


// parseProfileContours preserves the actual step outline (one island plus optional
// holes) for later negative-layer image reconstruction. The legacy Profile ViewBox
// remains untouched to preserve the existing JSON/golden contract.
func parseProfileContours(text string) ([]OdbContour, bool) {
	unitFactor := 0.0
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		upper := strings.ToUpper(line)
		if strings.HasPrefix(upper, "UNITS=") {
			switch strings.TrimSpace(strings.TrimPrefix(upper, "UNITS=")) {
			case "MM": unitFactor = 1
			case "INCH": unitFactor = inchToMm
			default: return nil, false
			}
			break
		}
	}
	if unitFactor == 0 { return nil, false } // ODB++ profile requires an explicit UNITS record.
	var contours []OdbContour
	var current [][]float64
	currentType := ""
	seenSurface, complete := false, true
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(strings.SplitN(raw, ";", 2)[0])
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(strings.ToUpper(line), "UNITS=") { continue }
		fields := strings.Fields(line)
		if len(fields) == 0 { continue }
		switch strings.ToUpper(fields[0]) {
		case "S":
			if current != nil { complete = false }
			seenSurface = true
		case "OB":
			if !seenSurface || current != nil || len(fields) < 4 { complete = false; continue }
			x, errX := strconv.ParseFloat(fields[1], 64); y, errY := strconv.ParseFloat(fields[2], 64)
			okX, okY := errX == nil, errY == nil
			typ := strings.ToUpper(fields[3])
			if !okX || !okY || (typ != "I" && typ != "H") { complete = false; continue }
			current = [][]float64{{x*unitFactor, y*unitFactor}}
			currentType = typ
		case "OS":
			if current == nil || len(fields) < 3 { complete = false; continue }
			x, errX := strconv.ParseFloat(fields[1], 64); y, errY := strconv.ParseFloat(fields[2], 64)
			okX, okY := errX == nil, errY == nil
			if !okX || !okY { complete = false; continue }
			current = append(current, []float64{x*unitFactor, y*unitFactor})
		case "OC":
			if current == nil || len(fields) < 6 { complete = false; continue }
			vals := make([]float64, 4)
			valid := true
			for i := 0; i < 4; i++ { v, err := strconv.ParseFloat(fields[i+1], 64); if err != nil { valid = false; break }; vals[i] = v*unitFactor }
			if !valid { complete = false; continue }
			start := current[len(current)-1]
			arc, ok := flattenSurfaceArc(start[0], start[1], vals[0], vals[1], vals[2], vals[3], strings.EqualFold(fields[5], "Y"))
			if !ok { complete = false; continue }
			current = append(current, arc...)
		case "OE":
			if current == nil { complete = false; continue }
			if len(current) < 4 { complete = false }
			if len(current) >= 2 && math.Hypot(current[0][0]-current[len(current)-1][0], current[0][1]-current[len(current)-1][1]) > 0.001 { complete = false }
			contours = append(contours, OdbContour{Type: currentType, Points: current})
			current, currentType = nil, ""
		case "SE":
			if current != nil { complete = false }
		}
	}
	if current != nil { complete = false }
	islands, holes := 0, 0
	for _, c := range contours { if c.Type == "I" { islands++ } else if c.Type == "H" { holes++ } else { complete = false } }
	if !seenSurface || islands < 1 || len(contours) != islands+holes { complete = false }
	if len(contours) == 0 { return nil, false }
	return contours, complete
}
