package odb

import (
	"math"
	"strings"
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
