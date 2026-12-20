package drc

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"pcb-exploder/internal/odb"
)

// currentSizingConfigFindings prevents an explicitly selected IPC-2221 sizing
// model from silently falling back to manual widths when its inputs are invalid.
func currentSizingConfigFindings(design *odb.OdbDesign, rules Rules) []Finding {
	findings := make([]Finding, 0)
	classNames := make([]string, 0, len(rules.NetClasses))
	for name := range rules.NetClasses {
		classNames = append(classNames, name)
	}
	sort.Strings(classNames)

	layerNames := map[string]bool{}
	if design != nil {
		for _, layer := range design.Layers {
			layerNames[strings.ToLower(strings.TrimSpace(layer.Name))] = true
		}
	}

	for _, className := range classNames {
		classRule := rules.NetClasses[className]
		model := strings.TrimSpace(classRule.CurrentSizingModel)
		if model == "" {
			continue
		}
		if !strings.EqualFold(model, "IPC-2221") {
			findings = append(findings, Finding{
				ID: "DRC-CURRENT-SIZING-MODEL-" + className,
				Severity: "warning", Rule: "PCB-CURRENT-SIZING-MODEL-UNSUPPORTED",
				NetClassA: className,
				Message: fmt.Sprintf("网络类别 %s 配置了不支持的 currentSizingModel=%q；当前仅支持 IPC-2221，未执行公式线宽估算", className, model),
			})
			continue
		}

		missing := make([]string, 0)
		if !positiveFinite(classRule.DesignCurrentA) {
			missing = append(missing, "designCurrentA")
		}
		if !positiveFinite(classRule.CopperThicknessUM) &&
			!hasCompleteLayerThicknessOverrides(design, classRule.LayerCopperThicknessUM) {
			missing = append(missing, "copperThicknessUm（或覆盖全部铜层的 layerCopperThicknessUm）")
		}
		if !positiveFinite(classRule.MaxTempRiseC) {
			missing = append(missing, "maxTempRiseC")
		}
		if len(missing) > 0 {
			findings = append(findings, Finding{
				ID: "DRC-CURRENT-SIZING-INCOMPLETE-" + className,
				Severity: "warning", Rule: "PCB-CURRENT-SIZING-CONFIG-INCOMPLETE",
				NetClassA: className,
				Message: fmt.Sprintf("网络类别 %s 启用了 IPC-2221 线宽估算，但缺少或未正确设置：%s；该类别不会执行公式估算，当前仅应用手工线宽规则", className, strings.Join(missing, ", ")),
			})
		}

		overrideNames := make([]string, 0, len(classRule.LayerCopperThicknessUM))
		for layerName := range classRule.LayerCopperThicknessUM {
			overrideNames = append(overrideNames, layerName)
		}
		sort.Strings(overrideNames)
		for _, layerName := range overrideNames {
			value := classRule.LayerCopperThicknessUM[layerName]
			if !positiveFinite(value) {
				findings = append(findings, Finding{
					ID: "DRC-CURRENT-SIZING-LAYER-THICKNESS-" + className + "-" + layerName,
					Severity: "warning", Rule: "PCB-CURRENT-SIZING-LAYER-THICKNESS-INVALID",
					NetClassA: className, Layer: layerName,
					Message: fmt.Sprintf("网络类别 %s 的图层铜厚覆盖 %q=%.4g um 无效；该层将回退到类别默认铜厚（若有效）", className, layerName, value),
				})
				continue
			}
			if design != nil && len(layerNames) > 0 && !layerNames[strings.ToLower(strings.TrimSpace(layerName))] {
				findings = append(findings, Finding{
					ID: "DRC-CURRENT-SIZING-LAYER-UNKNOWN-" + className + "-" + layerName,
					Severity: "warning", Rule: "PCB-CURRENT-SIZING-LAYER-UNKNOWN",
					NetClassA: className, Layer: layerName,
					Message: fmt.Sprintf("网络类别 %s 配置了铜厚覆盖层 %q，但 ODB++ 设计中不存在该图层；该覆盖值不会生效", className, layerName),
				})
			}
		}
	}
	return findings
}

func positiveFinite(value float64) bool {
	return value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func hasCompleteLayerThicknessOverrides(design *odb.OdbDesign, overrides map[string]float64) bool {
	if design == nil || len(overrides) == 0 {
		return false
	}
	byName := map[string]float64{}
	for name, value := range overrides {
		byName[strings.ToLower(strings.TrimSpace(name))] = value
	}
	copperLayers := 0
	for _, layer := range design.Layers {
		switch layer.Meta.Kind {
		case "topCopper", "bottomCopper", "innerCopper":
			copperLayers++
			value, ok := byName[strings.ToLower(strings.TrimSpace(layer.Name))]
			if !ok || !positiveFinite(value) {
				return false
			}
		}
	}
	return copperLayers > 0
}
