package odb

import (
	"fmt"
	"math"
	"strings"
	"strconv"
)

// parseProfile 对应 odb.ts 的 parseProfile（odb.ts:429）。
// 解析 OS/OB 轮廓点 → 只取包围盒（非真实轮廓形状）。
func parseProfile(text string) (ViewBox, bool) {
	var pts [][]float64
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "OS") || strings.HasPrefix(line, "OB") {
			p := strings.Fields(line)
			if len(p) >= 3 {
				pts = append(pts, []float64{pf(p[1]) * inchToMm, pf(p[2]) * inchToMm})
			}
		}
	}
	if len(pts) < 3 {
		return ViewBox{}, false
	}
	minX := math.Inf(1)
	minY := math.Inf(1)
	maxX := math.Inf(-1)
	maxY := math.Inf(-1)
	for _, pt := range pts {
		minX = math.Min(minX, pt[0])
		minY = math.Min(minY, pt[1])
		maxX = math.Max(maxX, pt[0])
		maxY = math.Max(maxY, pt[1])
	}
	return ViewBox{MinX: minX, MinY: minY, W: maxX - minX, H: maxY - minY}, true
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
	reason := ""
	markIncomplete := func(why string) { complete = false; if reason == "" { reason = why } }
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(strings.SplitN(raw, ";", 2)[0])
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(strings.ToUpper(line), "UNITS=") { continue }
		fields := strings.Fields(line)
		if len(fields) == 0 { continue }
		switch strings.ToUpper(fields[0]) {
		case "S":
			if seenSurface { markIncomplete("multiple S records") }
			seenSurface = true
		case "OB":
			if !seenSurface || current != nil || len(fields) < 4 { markIncomplete("invalid OB start"); continue }
			x, errX := strconv.ParseFloat(fields[1], 64); y, errY := strconv.ParseFloat(fields[2], 64)
			okX, okY := errX == nil, errY == nil
			typ := strings.ToUpper(fields[3])
			if !okX || !okY || (typ != "I" && typ != "H") { markIncomplete("invalid OB coordinates/type"); continue }
			current = [][]float64{{x*unitFactor, y*unitFactor}}
			currentType = typ
		case "OS":
			if current == nil || len(fields) < 3 { markIncomplete("OS without OB or missing coordinates"); continue }
			x, errX := strconv.ParseFloat(fields[1], 64); y, errY := strconv.ParseFloat(fields[2], 64)
			okX, okY := errX == nil, errY == nil
			if !okX || !okY { markIncomplete("invalid OS coordinates"); continue }
			current = append(current, []float64{x*unitFactor, y*unitFactor})
		case "OC":
			if current == nil || len(fields) < 6 { markIncomplete("OC without OB or missing fields"); continue }
			vals := make([]float64, 4)
			valid := true
			for i := 0; i < 4; i++ { v, err := strconv.ParseFloat(fields[i+1], 64); if err != nil { valid = false; break }; vals[i] = v*unitFactor }
			if !valid { markIncomplete("invalid OC numeric fields"); continue }
			start := current[len(current)-1]
			arc, ok := flattenSurfaceArc(start[0], start[1], vals[0], vals[1], vals[2], vals[3], strings.EqualFold(fields[5], "Y"))
			if !ok { markIncomplete("invalid OC arc geometry"); continue }
			current = append(current, arc...)
		case "OE":
			if current == nil { markIncomplete("OE without OB"); continue }
			if len(current) < 4 { markIncomplete("contour has fewer than three edges") }
			if len(current) >= 2 {
				diff := math.Hypot(current[0][0]-current[len(current)-1][0], current[0][1]-current[len(current)-1][1])
				if diff > 0.001 { markIncomplete(fmt.Sprintf("contour endpoint is not closed (start=%v end=%v diff=%g)", current[0], current[len(current)-1], diff)) }
			}
			contours = append(contours, OdbContour{Type: currentType, Points: current})
			current, currentType = nil, ""
		case "SE":
			if current != nil { markIncomplete("SE reached before OE") }
		}
	}
	if current != nil { markIncomplete("profile ended with open contour") }
	islands, holes := 0, 0
	for _, c := range contours { if c.Type == "I" { islands++ } else if c.Type == "H" { holes++ } else { markIncomplete("unknown contour type") } }
	if !seenSurface || islands < 1 || len(contours) != islands+holes { markIncomplete("profile must contain at least one island and valid holes") }
	if len(contours) == 0 { return nil, false }
	if !complete { fmt.Printf("PROFILE_CONTOUR_DEBUG: %s; islands=%d holes=%d contours=%d\\n", reason, islands, holes, len(contours)) }
	return contours, complete
}
