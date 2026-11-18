package odb

import (
	"math"
	"regexp"
	"strings"
)

var (
	reNetName        = regexp.MustCompile(`^\$\d+`)
	reNetIdx         = regexp.MustCompile(`^\$(\d+)`)
	reNetStrip       = regexp.MustCompile(`^\$\d+\s+`)
	reNetlistPoints = regexp.MustCompile(`(?i)netlist points`)
)

// NetlistSeed 网表种子点（坐标 mm）。
type NetlistSeed struct {
	Netref int
	X      float64
	Y      float64
}

// Netlist 对应 odb.ts 的 Netlist。
type Netlist struct {
	NetNames []string
	Seeds    []NetlistSeed
}

// parseNetlist 对应 odb.ts 的 parseNetlist（odb.ts:398）。
// `$N 网名` 定义 + `#netlist points` 段的 `(netref, 直径, x, y)` 种子点。
// netNames 按 $N 索引存放（跳号时留空串，等价 TS 稀疏数组的 JSON null，
// 前端 `netNames[nr] || fallback` 对两者行为一致）。
func parseNetlist(text string) Netlist {
	netNames := []string{}
	seeds := []NetlistSeed{}
	inPoints := false
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "#") {
			if reNetlistPoints.MatchString(line) {
				inPoints = true
			}
			continue
		}
		if reNetName.MatchString(line) {
			idx, ok := jsParseInt(reNetIdx.FindStringSubmatch(line)[1])
			if !ok {
				continue
			}
			name := strings.TrimSpace(reNetStrip.ReplaceAllString(line, ""))
			for len(netNames) <= idx {
				netNames = append(netNames, "")
			}
			netNames[idx] = name
			continue
		}
		if inPoints {
			p := strings.Fields(line)
			if len(p) < 4 {
				continue
			}
			netref, ok := jsParseInt(p[0])
			if !ok {
				continue // JS parseInt 非数字开头为 NaN，随后仅过滤坐标非有限值；此处等效跳过
			}
			x := pf(p[2]) * inchToMm
			y := pf(p[3]) * inchToMm
			if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
				continue
			}
			seeds = append(seeds, NetlistSeed{Netref: netref, X: x, Y: y})
		}
	}
	return Netlist{NetNames: netNames, Seeds: seeds}
}
