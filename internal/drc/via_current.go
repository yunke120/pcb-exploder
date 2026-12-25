package drc

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"pcb-exploder/internal/odb"
)

// viaCurrentFindings compares configured per-via continuous-current capacity with
// the number of geometrically confirmed plated circular vias on each net.
// Capacity is a company-qualified input, never inferred from drill diameter.
type viaCurrentCandidate struct {
	link odb.ViaConnection
	drillDiameterMM float64
}

func viaCurrentFindings(design *odb.OdbDesign, rules Rules) []Finding {
	if design == nil {
		return nil
	}
	enabled := false
	for _, classRule := range rules.NetClasses {
		if classRule.ViaCurrentCapacityA > 0 {
			enabled = true
			break
		}
	}
	if !enabled {
		return nil
	}

	findings := make([]Finding, 0)
	for className, classRule := range rules.NetClasses {
		if classRule.ViaCurrentCapacityA <= 0 {
			continue
		}
		factor := classRule.ViaCurrentDeratingFactor
		if factor == 0 {
			factor = 1
		}
		if math.IsNaN(factor) || math.IsInf(factor, 0) || factor <= 0 || factor > 1 {
			findings = append(findings, Finding{
				ID: "DRC-VIA-CURRENT-CONFIG-" + className, Severity: "warning",
				Rule: "PCB-VIA-CURRENT-CONFIG-INVALID", NetClassA: className,
				Message: fmt.Sprintf("网络类别 %s 的 viaCurrentDeratingFactor 必须在 (0, 1] 范围内；当前值 %.4g，已跳过载流过孔数量判定", className, factor),
			})
		} else {
			missing := []string{}
			if classRule.DesignCurrentA <= 0 || math.IsNaN(classRule.DesignCurrentA) || math.IsInf(classRule.DesignCurrentA, 0) {
				missing = append(missing, "designCurrentA")
			}
			if strings.TrimSpace(classRule.ViaCurrentQualification) == "" {
				missing = append(missing, "viaCurrentQualification")
			}
			if classRule.ViaCurrentMinDrillDiameterMM <= 0 ||
				classRule.ViaCurrentMaxDrillDiameterMM < classRule.ViaCurrentMinDrillDiameterMM {
				missing = append(missing, "有效的 viaCurrentMinDrillDiameterMm/viaCurrentMaxDrillDiameterMm")
			}
			if strings.TrimSpace(classRule.ViaCurrentStartLayer) == "" || strings.TrimSpace(classRule.ViaCurrentEndLayer) == "" {
				missing = append(missing, "viaCurrentStartLayer/viaCurrentEndLayer")
			}
			if len(missing) > 0 {
				findings = append(findings, Finding{
					ID: "DRC-VIA-CURRENT-CONFIG-INCOMPLETE-" + className, Severity: "warning",
					Rule: "PCB-VIA-CURRENT-CONFIG-INCOMPLETE", NetClassA: className,
					Message: fmt.Sprintf("网络类别 %s 的 Via 载流配置缺少或无效：%s；该类别不参与载流过孔数量判定", className, strings.Join(missing, ", ")),
				})
			}
		}
	}
	candidates := map[string][]viaCurrentCandidate{}
	knownNets := map[string]bool{}
	addNet := func(name string) {
		name = strings.TrimSpace(name)
		if name != "" {
			knownNets[name] = true
		}
	}
	for _, name := range design.NetNames {
		addNet(name)
	}
	for name := range rules.NetClassAssignments {
		addNet(name)
	}
	// EDAData is available during in-memory DRC runs. Parsed ODB designs also
	// copy these names into OdbDesign.NetNames so the web JSON round-trip keeps them.
	if design.EDAData != nil {
		for _, net := range design.EDAData.Nets {
			addNet(net.Name)
		}
	}
	seen := map[string]bool{}
	for _, link := range design.ViaLinks {
		layerSet := map[string]bool{}
		for _, pad := range link.Pads {
			if strings.TrimSpace(pad.LayerName) != "" {
				layerSet[strings.ToLower(strings.TrimSpace(pad.LayerName))] = true
			}
		}
		if len(layerSet) < 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(link.DrillLayer)) + "|" +
			strings.ToLower(strings.TrimSpace(link.StartLayer)) + "|" +
			strings.ToLower(strings.TrimSpace(link.EndLayer)) +
			fmt.Sprintf("@%.4f,%.4f", link.X, link.Y)
		if seen[key] {
			continue
		}
		seen[key] = true

		drillDiameter, geometryOK := circularPlatedDrillDiameter(design, link)
		if !geometryOK {
			findings = append(findings, Finding{
				ID: fmt.Sprintf("DRC-VIA-CURRENT-GEOMETRY-%d", len(findings)+1),
				Severity: "warning", Rule: "PCB-VIA-CURRENT-GEOMETRY-UNSUPPORTED",
				Layer: link.DrillLayer, X: link.X, Y: link.Y,
				Message: "该跨层连接未能匹配到镀铜圆形 Via；槽孔或未知钻孔几何不计入并联 Via 数量，需单独评估",
			})
			continue
		}

		names := viaLinkNetNames(link)
		if len(names) != 1 {
			rule := "PCB-VIA-CURRENT-NET-UNRESOLVED"
			message := "该 Via 缺少唯一显式网络归属，不能计入任何网络的有效并联过孔数量"
			if len(names) > 1 {
				rule = "PCB-VIA-CURRENT-NET-AMBIGUOUS"
				message = "该 Via 的 EDA/铜层网络归属存在冲突，不能计入有效并联过孔数量：" + strings.Join(names, ", ")
			}
			findings = append(findings, Finding{
				ID: fmt.Sprintf("DRC-VIA-CURRENT-NET-%d", len(findings)+1),
				Severity: "warning", Rule: rule, Layer: link.DrillLayer,
				X: link.X, Y: link.Y, Message: message,
			})
			continue
		}
		net := names[0]
		addNet(net)
		candidates[net] = append(candidates[net], viaCurrentCandidate{link: link, drillDiameterMM: drillDiameter})
	}

	netNames := make([]string, 0, len(knownNets))
	for net := range knownNets {
		netNames = append(netNames, net)
	}
	sort.Strings(netNames)
	for _, net := range netNames {
		className := netClassName(net, rules)
		classRule, ok := rules.NetClasses[className]
		if !ok || classRule.ViaCurrentCapacityA <= 0 ||
			strings.TrimSpace(classRule.ViaCurrentQualification) == "" ||
			classRule.ViaCurrentMinDrillDiameterMM <= 0 ||
			classRule.ViaCurrentMaxDrillDiameterMM < classRule.ViaCurrentMinDrillDiameterMM ||
			strings.TrimSpace(classRule.ViaCurrentStartLayer) == "" ||
			strings.TrimSpace(classRule.ViaCurrentEndLayer) == "" ||
			classRule.DesignCurrentA <= 0 {
			continue
		}
		factor := classRule.ViaCurrentDeratingFactor
		if factor == 0 {
			factor = 1
		}
		if math.IsNaN(factor) || math.IsInf(factor, 0) || factor <= 0 || factor > 1 ||
			classRule.DesignCurrentA <= 0 || math.IsNaN(classRule.DesignCurrentA) || math.IsInf(classRule.DesignCurrentA, 0) {
			continue
		}
		allowance := classRule.ViaCurrentCapacityA * factor
		if allowance <= 0 || math.IsNaN(allowance) || math.IsInf(allowance, 0) {
			continue
		}
		required := int(math.Ceil(classRule.DesignCurrentA / allowance))
		actual := 0
		var firstQualified odb.ViaConnection
		for _, candidate := range candidates[net] {
			if candidate.drillDiameterMM+1e-9 < classRule.ViaCurrentMinDrillDiameterMM ||
				candidate.drillDiameterMM-1e-9 > classRule.ViaCurrentMaxDrillDiameterMM ||
				!viaCurrentSpanMatches(candidate.link, classRule.ViaCurrentStartLayer, classRule.ViaCurrentEndLayer) {
				continue
			}
			actual++
			if firstQualified.DrillLayer == "" {
				firstQualified = candidate.link
			}
		}
		if actual == 0 && len(candidates[net]) > 0 {
			link := candidates[net][0].link
			findings = append(findings, Finding{
				ID: "DRC-VIA-CURRENT-QUALIFICATION-" + net, Severity: "warning",
				Rule: "PCB-VIA-CURRENT-GEOMETRY-OUT-OF-QUALIFICATION",
				Layer: link.DrillLayer, NetA: net, NetClassA: className, X: link.X, Y: link.Y,
				Message: fmt.Sprintf("网络 %s 的已识别 Via 孔径或起止铜层跨度不符合企业载流资格 %s（孔径 %.3f–%.3f mm，层跨度 %s↔%s），未计入并联 Via 数量",
					net, classRule.ViaCurrentQualification, classRule.ViaCurrentMinDrillDiameterMM, classRule.ViaCurrentMaxDrillDiameterMM, classRule.ViaCurrentStartLayer, classRule.ViaCurrentEndLayer),
			})
		}
		if actual >= required {
			continue
		}
		// When no via was recognized at all, require evidence that the net is
		// present on both configured copper layers. A single-layer net does not
		// need an inter-layer via. If at least one via candidate exists, its own
		// connectivity record is sufficient evidence to enforce the count.
		if len(candidates[net]) == 0 &&
			(!netPresentOnLayer(design, net, classRule.ViaCurrentStartLayer) ||
				!netPresentOnLayer(design, net, classRule.ViaCurrentEndLayer)) {
			continue
		}
		link := firstQualified
		if link.DrillLayer == "" && len(candidates[net]) > 0 {
			link = candidates[net][0].link
		}
		findings = append(findings, Finding{
			ID: fmt.Sprintf("DRC-VIA-CURRENT-COUNT-%s", net),
			Severity: "error", Rule: "PCB-MIN-VIA-COUNT-FOR-CURRENT",
			Layer: link.DrillLayer, NetA: net, NetClassA: className,
			X: link.X, Y: link.Y, ActualCount: intPointer(actual), RequiredCount: intPointer(required),
			Message: fmt.Sprintf("网络 %s 设计电流 %.3f A；企业载流资格 %s（孔径 %.3f–%.3f mm，层跨度 %s↔%s）给定单 Via 连续载流能力 %.3f A，降额系数 %.3f 后为 %.3f A/Via；已确认且符合资格的镀铜圆形 Via %d 个，按数量估算至少需要 %d 个。该检查不证明并联 Via 均流或满足温升要求",
				net, classRule.DesignCurrentA, classRule.ViaCurrentQualification, classRule.ViaCurrentMinDrillDiameterMM, classRule.ViaCurrentMaxDrillDiameterMM, classRule.ViaCurrentStartLayer, classRule.ViaCurrentEndLayer, classRule.ViaCurrentCapacityA, factor, allowance, actual, required),
		})
	}
	return findings
}

func viaLinkNetNames(link odb.ViaConnection) []string {
	seen := map[string]bool{}
	for _, name := range link.HoleNetNames {
		name = strings.TrimSpace(name)
		if name != "" {
			seen[name] = true
		}
	}
	for _, pad := range link.Pads {
		if strings.TrimSpace(pad.NetName) != "" {
			seen[strings.TrimSpace(pad.NetName)] = true
		}
		for _, name := range pad.NetNames {
			name = strings.TrimSpace(name)
			if name != "" {
				seen[name] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func circularPlatedDrillDiameter(design *odb.OdbDesign, link odb.ViaConnection) (float64, bool) {
	for _, layer := range design.Layers {
		if !strings.EqualFold(layer.Name, link.DrillLayer) || !strings.EqualFold(layer.Type, "DRILL") {
			continue
		}
		for _, feature := range layer.Features {
			if feature.Kind != "pad" || normalizeDrillType(feature.DrillType) != "plated" || feature.X == nil || feature.Y == nil {
				continue
			}
			if math.Hypot(*feature.X-link.X, *feature.Y-link.Y) <= 0.02 {
				diameter, ok := symbolDiameter(layer.Symbols, feature.Symbol)
				return diameter, ok
			}
		}
	}
	return 0, false
}

func intPointer(value int) *int { return &value }

func viaCurrentSpanMatches(link odb.ViaConnection, startLayer, endLayer string) bool {
	return (strings.EqualFold(strings.TrimSpace(link.StartLayer), strings.TrimSpace(startLayer)) &&
		strings.EqualFold(strings.TrimSpace(link.EndLayer), strings.TrimSpace(endLayer))) ||
		(strings.EqualFold(strings.TrimSpace(link.StartLayer), strings.TrimSpace(endLayer)) &&
			strings.EqualFold(strings.TrimSpace(link.EndLayer), strings.TrimSpace(startLayer)))
}

func netPresentOnLayer(design *odb.OdbDesign, netName, layerName string) bool {
	if design == nil || strings.TrimSpace(netName) == "" || strings.TrimSpace(layerName) == "" {
		return false
	}
	for i := range design.Layers {
		layer := &design.Layers[i]
		if !strings.EqualFold(strings.TrimSpace(layer.Name), strings.TrimSpace(layerName)) {
			continue
		}
		if layer.Nets != nil {
			for _, assigned := range *layer.Nets {
				if strings.EqualFold(strings.TrimSpace(assigned.Name), strings.TrimSpace(netName)) {
					return true
				}
			}
		}
		for _, component := range layer.CopperComponents {
			if strings.EqualFold(strings.TrimSpace(component.NetName), strings.TrimSpace(netName)) {
				return true
			}
			for _, assigned := range component.NetNames {
				if strings.EqualFold(strings.TrimSpace(assigned), strings.TrimSpace(netName)) {
					return true
				}
			}
		}
	}
	return false
}
