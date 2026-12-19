package drc

import (
	"fmt"
	"math"
	"sort"

	"pcb-exploder/internal/odb"
)

type Rules struct {
	Name                 string  `json:"name"`
	Version              int     `json:"version"`
	CheckShorts          bool    `json:"checkShorts"`
	CheckNetConflicts    bool    `json:"checkNetConflicts"`
	MinTrackWidthMM      float64 `json:"minTrackWidthMm"`
	MinClearanceMM       float64 `json:"minClearanceMm"`
	NetRules             map[string]NetRule `json:"netRules,omitempty"`
	NetClassAssignments  map[string]string `json:"netClassAssignments,omitempty"`
	NetClasses           map[string]NetClassRule `json:"netClasses,omitempty"`
	ClearanceMatrix      map[string]map[string]float64 `json:"clearanceMatrix,omitempty"`
}

type NetRule struct {
	MinTrackWidthMM float64 `json:"minTrackWidthMm,omitempty"`
	MinClearanceMM  float64 `json:"minClearanceMm,omitempty"`
}

// NetClassRule contains design inputs and enforceable geometric limits for a named net class.
// Current/voltage/creepage metadata are retained for later analysis; they are not
// converted into automatic ampacity or insulation-safety conclusions in this phase.
type NetClassRule struct {
	MinTrackWidthMM float64 `json:"minTrackWidthMm,omitempty"`
	MinCopperClearanceMM float64 `json:"minCopperClearanceMm,omitempty"`
	WorkingVoltageV float64 `json:"workingVoltageV,omitempty"`
	DesignCurrentA float64 `json:"designCurrentA,omitempty"`
	CopperThicknessUM float64 `json:"copperThicknessUm,omitempty"`
	MaxTempRiseC float64 `json:"maxTempRiseC,omitempty"`
	MinCreepageMM float64 `json:"minCreepageMm,omitempty"`
	MinElectricalClearanceMM float64 `json:"minElectricalClearanceMm,omitempty"`
}

func DefaultRules() Rules {
	return Rules{Name: "company", Version: 1, CheckShorts: true, CheckNetConflicts: true}
}

type Finding struct {
	ID          string  `json:"id"`
	Severity    string  `json:"severity"`
	Rule        string  `json:"rule"`
	Message     string  `json:"message"`
	Layer       string  `json:"layer,omitempty"`
	NetA        string  `json:"netA,omitempty"`
	NetB        string  `json:"netB,omitempty"`
	NetClassA   string  `json:"netClassA,omitempty"`
	NetClassB   string  `json:"netClassB,omitempty"`
	X           float64 `json:"x,omitempty"`
	Y           float64 `json:"y,omitempty"`
	ActualMM    float64 `json:"actualMm,omitempty"`
	RequiredMM  float64 `json:"requiredMm,omitempty"`
}

type Summary struct {
	Errors   int `json:"errors"`
	Warnings int `json:"warnings"`
	Info     int `json:"info"`
}

type Report struct {
	RuleSet  string    `json:"ruleSet"`
	Summary  Summary   `json:"summary"`
	Findings []Finding `json:"findings"`
	Notes    []string  `json:"notes"`
}

type primitive struct {
	index int
	net string
	kind string
	x1, y1, x2, y2 float64
	r float64
}

func Run(design *odb.OdbDesign, rules Rules) Report {
	report := Report{RuleSet: rules.Name, Findings: []Finding{}, Notes: []string{}}
	if design == nil {
		report.Notes = append(report.Notes, "没有可审查的 PCB 数据")
		return report
	}
	if rules.CheckShorts {
		for i, s := range design.ShortCircuits {
			x, y := s.X, s.Y
			report.Findings = append(report.Findings, Finding{
				ID: fmt.Sprintf("DRC-SHORT-%04d", i+1), Severity: "error", Rule: "ODB-CROSS-LAYER-SHORT",
				Message: "镀铜钻孔连接了不同网络：" + join(s.NetNames), Layer: s.DrillLayer,
				NetA: first(s.NetNames), NetB: second(s.NetNames), X: x, Y: y,
			})
		}
	}
	for _, layer := range design.Layers {
		if rules.CheckNetConflicts && layer.Nets != nil {
			for _, n := range *layer.Nets {
				if n.Conflict {
					report.Findings = append(report.Findings, Finding{
						ID: fmt.Sprintf("DRC-NET-CONFLICT-%s-%d", layer.Name, n.ID), Severity: "error",
						Rule: "ODB-COPPER-NET-CONFLICT", Layer: layer.Name,
						Message: "同一物理连通铜区域包含多个网名：" + join(n.ConflictNetNames),
					})
				}
			}
		}
		prims := buildPrimitives(&layer)
		report.Findings = append(report.Findings, unsupportedGeometryFindings(&layer)...)
		// Sort by copper bounding-box min-X to prune distant clearance candidates.
		sort.Slice(prims, func(i, j int) bool {
			return math.Min(prims[i].x1, prims[i].x2)-prims[i].r < math.Min(prims[j].x1, prims[j].x2)-prims[j].r
		})
		maxTrackWidth := rules.MinTrackWidthMM
		for _, netRule := range rules.NetRules { maxTrackWidth = math.Max(maxTrackWidth, netRule.MinTrackWidthMM) }
		for _, classRule := range rules.NetClasses { maxTrackWidth = math.Max(maxTrackWidth, classRule.MinTrackWidthMM) }
		if maxTrackWidth > 0 {
			for _, p := range prims {
				if p.kind != "line" { continue }
				width := 2 * p.r
				required := trackWidthRequirement(p.net, rules)
				if required > 0 && width+1e-9 < required {
					report.Findings = append(report.Findings, Finding{
						ID: fmt.Sprintf("DRC-WIDTH-%s-%d", layer.Name, p.index), Severity: "error",
						Rule: "PCB-MIN-TRACK-WIDTH", Layer: layer.Name, NetA: p.net, NetClassA: netClassName(p.net, rules),
						Message: fmt.Sprintf("走线宽度 %.4f mm 小于规则要求 %.4f mm", width, required),
						X: (p.x1+p.x2)/2, Y: (p.y1+p.y2)/2, ActualMM: width, RequiredMM: required,
					})
				}
			}
		}
		maxClearance := maximumClearanceRequirement(rules)
		if maxClearance > 0 {
			for i := 0; i < len(prims); i++ {
				for j := i+1; j < len(prims); j++ {
					a, b := prims[i], prims[j]
					aMaxX := math.Max(a.x1, a.x2) + a.r
					bMinX := math.Min(b.x1, b.x2) - b.r
					if bMinX > aMaxX+maxClearance { break }
					if a.net == "" || b.net == "" || a.net == b.net { continue }
					required := clearanceRequirement(a.net, b.net, rules)
					if required <= 0 { continue }
					aMinY, aMaxY := math.Min(a.y1, a.y2)-a.r, math.Max(a.y1, a.y2)+a.r
					bMinY, bMaxY := math.Min(b.y1, b.y2)-b.r, math.Max(b.y1, b.y2)+b.r
					if bMinY > aMaxY+required || aMinY > bMaxY+required { continue }
					d, x, y := primitiveDistance(a, b)
					if d+1e-9 < required {
						report.Findings = append(report.Findings, Finding{
							ID: fmt.Sprintf("DRC-CLEARANCE-%s-%d-%d", layer.Name, a.index, b.index),
							Severity: "error", Rule: "PCB-MIN-COPPER-CLEARANCE", Layer: layer.Name,
							NetA: a.net, NetB: b.net, NetClassA: netClassName(a.net, rules), NetClassB: netClassName(b.net, rules),
							Message: fmt.Sprintf("异网铜间距 %.4f mm 小于规则要求 %.4f mm", d, required),
							X: x, Y: y, ActualMM: d, RequiredMM: required,
						})
					}
				}
			}
		}
	}
	sort.Slice(report.Findings, func(i, j int) bool {
		if report.Findings[i].Severity != report.Findings[j].Severity { return severityRank(report.Findings[i].Severity) < severityRank(report.Findings[j].Severity) }
		if report.Findings[i].Layer != report.Findings[j].Layer { return report.Findings[i].Layer < report.Findings[j].Layer }
		return report.Findings[i].ID < report.Findings[j].ID
	})
	for _, f := range report.Findings {
		switch f.Severity { case "error": report.Summary.Errors++; case "warning": report.Summary.Warnings++; default: report.Summary.Info++ }
	}
	trackRuleEnabled, clearanceRuleEnabled := rules.MinTrackWidthMM > 0, rules.MinClearanceMM > 0
	for _, netRule := range rules.NetRules {
		trackRuleEnabled = trackRuleEnabled || netRule.MinTrackWidthMM > 0
		clearanceRuleEnabled = clearanceRuleEnabled || netRule.MinClearanceMM > 0
	}
	for _, classRule := range rules.NetClasses {
		trackRuleEnabled = trackRuleEnabled || classRule.MinTrackWidthMM > 0
		clearanceRuleEnabled = clearanceRuleEnabled || classRule.MinCopperClearanceMM > 0
	}
	for netName, className := range rules.NetClassAssignments {
		if _, ok := rules.NetClasses[className]; !ok {
			report.Notes = append(report.Notes, fmt.Sprintf("网络 %s 指定了未定义的网络类别 %s", netName, className))
		}
	}
	for className, classRule := range rules.NetClasses {
		if classRule.WorkingVoltageV > 0 && (classRule.MinElectricalClearanceMM <= 0 || classRule.MinCreepageMM <= 0) {
			missing := []string{}
			if classRule.MinElectricalClearanceMM <= 0 { missing = append(missing, "minElectricalClearanceMm") }
			if classRule.MinCreepageMM <= 0 { missing = append(missing, "minCreepageMm") }
			report.Findings = append(report.Findings, Finding{
				ID: "DRC-HV-RULE-INCOMPLETE-" + className, Severity: "warning",
				Rule: "PCB-HV-INSULATION-RULE-INCOMPLETE",
				Message: fmt.Sprintf("高压网络类别 %s 已设置工作电压 %.1f V，但未配置：%s；本阶段不会自动推导绝缘限值", className, classRule.WorkingVoltageV, join(missing)),
			})
		}
		if classRule.DesignCurrentA > 0 && (classRule.MinTrackWidthMM <= 0 || classRule.CopperThicknessUM <= 0 || classRule.MaxTempRiseC <= 0) {
			missing := []string{}
			if classRule.MinTrackWidthMM <= 0 { missing = append(missing, "minTrackWidthMm") }
			if classRule.CopperThicknessUM <= 0 { missing = append(missing, "copperThicknessUm") }
			if classRule.MaxTempRiseC <= 0 { missing = append(missing, "maxTempRiseC") }
			report.Findings = append(report.Findings, Finding{
				ID: "DRC-CURRENT-RULE-INCOMPLETE-" + className, Severity: "warning",
				Rule: "PCB-CURRENT-CAPACITY-RULE-INCOMPLETE",
				Message: fmt.Sprintf("大电流网络类别 %s 已设置设计电流 %.2f A，但缺少：%s；本阶段不会自动判定载流能力", className, classRule.DesignCurrentA, join(missing)),
			})
		}
	}
	if !trackRuleEnabled { report.Notes = append(report.Notes, "最小线宽规则未启用：请在企业规则文件中配置 minTrackWidthMm 或 netRules（单位 mm）") }
	if !clearanceRuleEnabled { report.Notes = append(report.Notes, "最小铜间距规则未启用：请根据工作电压、污染等级、材料及企业/安规要求配置 minClearanceMm 或 netRules（单位 mm）") }
	report.Notes = append(report.Notes, "间距检查仅对已支持几何执行；每个未纳入检查的正极性铜图元会生成 DRC-GEOMETRY-UNSUPPORTED 警告。负极性铜图元的反向合成与铺铜热焊盘/避让重建尚未实现。")
	report.Notes = append(report.Notes, "线宽检查当前覆盖直线走线；载流能力、温升、压降、爬电距离和电气间隙尚未自动判定。网络类别中的电压、电流、铜厚、温升及绝缘参数仅作为规则输入元数据。")
	// Configuration findings are appended after geometry checks; rebuild ordering and totals.
	sort.Slice(report.Findings, func(i, j int) bool {
		if report.Findings[i].Severity != report.Findings[j].Severity { return severityRank(report.Findings[i].Severity) < severityRank(report.Findings[j].Severity) }
		if report.Findings[i].Layer != report.Findings[j].Layer { return report.Findings[i].Layer < report.Findings[j].Layer }
		return report.Findings[i].ID < report.Findings[j].ID
	})
	report.Summary = Summary{}
	for _, finding := range report.Findings {
		switch finding.Severity { case "error": report.Summary.Errors++; case "warning": report.Summary.Warnings++; default: report.Summary.Info++ }
	}
	return report
}


func netClassName(netName string, rules Rules) string { return rules.NetClassAssignments[netName] }

func netClassFor(netName string, rules Rules) (string, NetClassRule) {
	className := rules.NetClassAssignments[netName]
	return className, rules.NetClasses[className]
}

func trackWidthRequirement(netName string, rules Rules) float64 {
	_, classRule := netClassFor(netName, rules)
	return math.Max(rules.MinTrackWidthMM, math.Max(rules.NetRules[netName].MinTrackWidthMM, classRule.MinTrackWidthMM))
}

func clearanceRequirement(netA, netB string, rules Rules) float64 {
	classA, ruleA := netClassFor(netA, rules)
	classB, ruleB := netClassFor(netB, rules)
	required := math.Max(rules.MinClearanceMM, math.Max(rules.NetRules[netA].MinClearanceMM, rules.NetRules[netB].MinClearanceMM))
	required = math.Max(required, math.Max(ruleA.MinCopperClearanceMM, ruleB.MinCopperClearanceMM))
	if classA != "" && classB != "" {
		required = math.Max(required, rules.ClearanceMatrix[classA][classB])
		required = math.Max(required, rules.ClearanceMatrix[classB][classA])
	}
	return required
}

func maximumClearanceRequirement(rules Rules) float64 {
	maximum := rules.MinClearanceMM
	for _, netRule := range rules.NetRules { maximum = math.Max(maximum, netRule.MinClearanceMM) }
	for _, classRule := range rules.NetClasses { maximum = math.Max(maximum, classRule.MinCopperClearanceMM) }
	for _, row := range rules.ClearanceMatrix {
		for _, value := range row { maximum = math.Max(maximum, value) }
	}
	return maximum
}

func buildPrimitives(layer *odb.OdbLayer) []primitive {
	netByIndex := map[int]string{}
	if layer.Nets != nil {
		for _, n := range *layer.Nets {
			if n.Explicit && !n.Conflict {
				for _, idx := range n.PrimitiveIdxs { netByIndex[idx] = n.Name }
			}
		}
	}
	out := make([]primitive, 0, len(layer.Features))
	for i, f := range layer.Features {
		if f.Polarity == "N" { continue }
		s, ok := layer.Symbols[f.Symbol]
		if !ok { continue }
		r := math.Min(s.W, s.H)/2
		if s.D != nil { r = *s.D/2 }
		if r <= 0 || math.IsNaN(r) || math.IsInf(r, 0) { continue }
		switch f.Kind {
		case "pad":
			// Only round/donut pads are represented exactly by this circular primitive.
			// Rectangular/oval/rotated pads are excluded until transformed outlines are evaluated.
			if (s.Kind == "round" || s.Kind == "donut") && f.X != nil && f.Y != nil {
				out = append(out, primitive{index:i, net:netByIndex[i], kind:"pad", x1:*f.X, y1:*f.Y, x2:*f.X, y2:*f.Y, r:r})
			}
		case "line":
			if f.X1 != nil && f.Y1 != nil && f.X2 != nil && f.Y2 != nil {
				out = append(out, primitive{index:i, net:netByIndex[i], kind:"line", x1:*f.X1, y1:*f.Y1, x2:*f.X2, y2:*f.Y2, r:r})
			}
		}
	}
	return out
}

func primitiveDistance(a, b primitive) (float64, float64, float64) {
	p, q := segmentClosest(a.x1, a.y1, a.x2, a.y2, b.x1, b.y1, b.x2, b.y2)
	d := math.Hypot(q[0]-p[0], q[1]-p[1]) - a.r - b.r
	if d < 0 { d = 0 }
	return d, (p[0]+q[0])/2, (p[1]+q[1])/2
}

func segmentClosest(px, py, qx, qy, rx, ry, sx, sy float64) ([2]float64, [2]float64) {
	// Robust endpoint/segment candidates; sufficient for pad/track clearance primitives.
	best := math.Inf(1)
	var bp, bq [2]float64
	try := func(ax, ay, bx, by float64) {
		d := math.Hypot(bx-ax, by-ay)
		if d < best { best=d; bp=[2]float64{ax,ay}; bq=[2]float64{bx,by} }
	}
	pointSeg := func(x,y,x0,y0,x1,y1 float64) (float64,float64) {
		dx,dy:=x1-x0,y1-y0; l:=dx*dx+dy*dy; t:=0.0
		if l>0 { t=((x-x0)*dx+(y-y0)*dy)/l }
		if t<0 {t=0}; if t>1 {t=1}
		return x0+t*dx,y0+t*dy
	}
	for _, v := range [][2]float64{{px,py},{qx,qy}} { x,y:=pointSeg(v[0],v[1],rx,ry,sx,sy); try(v[0],v[1],x,y) }
	for _, v := range [][2]float64{{rx,ry},{sx,sy}} { x,y:=pointSeg(v[0],v[1],px,py,qx,qy); try(x,y,v[0],v[1]) }
	// Segment intersection check.
	den := (qx-px)*(sy-ry)-(qy-py)*(sx-rx)
	if math.Abs(den)>1e-12 {
		t:=((rx-px)*(sy-ry)-(ry-py)*(sx-rx))/den
		u:=((rx-px)*(qy-py)-(ry-py)*(qx-px))/den
		if t>=0 && t<=1 && u>=0 && u<=1 { return [2]float64{px+t*(qx-px),py+t*(qy-py)}, [2]float64{px+t*(qx-px),py+t*(qy-py)} }
	}
	return bp,bq
}

func severityRank(s string) int { if s=="error" { return 0 }; if s=="warning" { return 1 }; return 2 }
func first(a []string) string { if len(a)>0{return a[0]}; return "" }
func second(a []string) string { if len(a)>1{return a[1]}; return "" }
func join(a []string) string { out:=""; for i,v:=range a { if i>0 {out+=" / "}; out+=v }; return out }


// unsupportedGeometryFindings makes geometry coverage gaps visible instead of silently
// treating unhandled copper features as clean. It intentionally does not estimate
// clearance for these shapes until an exact geometry implementation is available.
func unsupportedGeometryFindings(layer *odb.OdbLayer) []Finding {
	netByIndex := map[int]string{}
	if layer.Nets != nil {
		for _, n := range *layer.Nets {
			if n.Explicit && !n.Conflict {
				for _, idx := range n.PrimitiveIdxs { netByIndex[idx] = n.Name }
			}
		}
	}
	findings := []Finding{}
	for i, f := range layer.Features {
		if f.Polarity == "N" { continue }
		reason := ""
		switch f.Kind {
		case "line":
			if _, ok := layer.Symbols[f.Symbol]; !ok { reason = "走线引用了缺失的符号定义" }
		case "pad":
			sym, ok := layer.Symbols[f.Symbol]
			if !ok {
				reason = "焊盘引用了缺失的符号定义"
			} else if sym.Kind != "round" && sym.Kind != "donut" {
				reason = fmt.Sprintf("%s 焊盘尚未纳入间距几何计算", sym.Kind)
			}
		case "arc":
			reason = "圆弧走线尚未纳入间距几何计算"
		case "surface":
			reason = "铺铜面及其内孔尚未纳入间距几何计算"
		default:
			reason = "未知铜图元类型 " + f.Kind
		}
		if reason == "" { continue }
		findings = append(findings, Finding{
			ID: fmt.Sprintf("DRC-GEOMETRY-UNSUPPORTED-%s-%d", layer.Name, i),
			Severity: "warning", Rule: "DRC-GEOMETRY-UNSUPPORTED", Layer: layer.Name,
			NetA: netByIndex[i],
			Message: fmt.Sprintf("图元 #%d 未参与自动间距检查：%s；不能据此判定该图元满足间距规则", i, reason),
		})
	}
	return findings
}
