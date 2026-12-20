package drc

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"pcb-exploder/internal/odb"
)

// viaCurrentFindings compares configured per-via continuous-current capacity with
// the number of geometrically confirmed plated circular through vias on each net.
// Capacity is a company-qualified input, never inferred from drill diameter.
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
		} else if classRule.DesignCurrentA <= 0 || math.IsNaN(classRule.DesignCurrentA) || math.IsInf(classRule.DesignCurrentA, 0) {
			findings = append(findings, Finding{
				ID: "DRC-VIA-CURRENT-DESIGN-CURRENT-" + className, Severity: "warning",
				Rule: "PCB-VIA-CURRENT-CONFIG-INCOMPLETE", NetClassA: className,
				Message: fmt.Sprintf("网络类别 %s 已配置单 Via 载流能力，但 designCurrentA 未设置为正数，无法计算并联过孔数量", className),
			})
		}
	}
	counts := map[string]int{}
	firstVia := map[string]odb.ViaConnection{}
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
		key := strings.ToLower(strings.TrimSpace(link.DrillLayer)) + fmt.Sprintf("@%.4f,%.4f", link.X, link.Y)
		if seen[key] {
			continue
		}
		seen[key] = true

		if !hasCircularPlatedDrillFeature(design, link) {
			findings = append(findings, Finding{
				ID: fmt.Sprintf("DRC-VIA-CURRENT-GEOMETRY-%d", len(findings)+1),
				Severity: "warning", Rule: "PCB-VIA-CURRENT-GEOMETRY-UNSUPPORTED",
				Layer: link.DrillLayer, X: link.X, Y: link.Y,
				Message: "该跨层连接未能匹配到镀铜圆形通孔；槽孔或未知钻孔几何不计入并联通孔数量，需单独评估",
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
		counts[net]++
		if _, ok := firstVia[net]; !ok {
			firstVia[net] = link
		}
	}

	netNames := make([]string, 0, len(counts))
	for net := range counts {
		netNames = append(netNames, net)
	}
	sort.Strings(netNames)
	for _, net := range netNames {
		className := netClassName(net, rules)
		classRule, ok := rules.NetClasses[className]
		if !ok || classRule.ViaCurrentCapacityA <= 0 {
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
		actual := counts[net]
		if actual >= required {
			continue
		}
		link := firstVia[net]
		findings = append(findings, Finding{
			ID: fmt.Sprintf("DRC-VIA-CURRENT-COUNT-%s", net),
			Severity: "error", Rule: "PCB-MIN-VIA-COUNT-FOR-CURRENT",
			Layer: link.DrillLayer, NetA: net, NetClassA: className,
			X: link.X, Y: link.Y, ActualCount: actual, RequiredCount: required,
			Message: fmt.Sprintf("网络 %s 设计电流 %.3f A；企业标定单 Via 连续载流能力 %.3f A，降额系数 %.3f 后为 %.3f A/Via；已确认镀铜圆形通孔 %d 个，按数量估算至少需要 %d 个。该检查不证明并联 Via 均流或满足温升要求",
				net, classRule.DesignCurrentA, classRule.ViaCurrentCapacityA, factor, allowance, actual, required),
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

func hasCircularPlatedDrillFeature(design *odb.OdbDesign, link odb.ViaConnection) bool {
	for _, layer := range design.Layers {
		if !strings.EqualFold(layer.Name, link.DrillLayer) || !strings.EqualFold(layer.Type, "DRILL") {
			continue
		}
		for _, feature := range layer.Features {
			if feature.Kind != "pad" || normalizeDrillType(feature.DrillType) != "plated" || feature.X == nil || feature.Y == nil {
				continue
			}
			if math.Hypot(*feature.X-link.X, *feature.Y-link.Y) <= 0.02 {
				return true
			}
		}
	}
	return false
}
