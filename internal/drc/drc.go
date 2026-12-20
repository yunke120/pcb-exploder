package drc

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"pcb-exploder/internal/odb"
)

type Rules struct {
	Name                 string  `json:"name"`
	Version              int     `json:"version"`
	CheckShorts          bool    `json:"checkShorts"`
	CheckNetConflicts    bool    `json:"checkNetConflicts"`
	MinTrackWidthMM      float64 `json:"minTrackWidthMm"`
	MinClearanceMM       float64 `json:"minClearanceMm"`
	MinCopperToBoardEdgeMM float64 `json:"minCopperToBoardEdgeMm,omitempty"`
	MinAnnularRingMM float64 `json:"minAnnularRingMm,omitempty"`
	MinDrillToCopperClearanceMM float64 `json:"minDrillToCopperClearanceMm,omitempty"`
	MinSolderMaskExpansionMM float64 `json:"minSolderMaskExpansionMm,omitempty"`
	MinDrillToDrillClearanceMM float64 `json:"minDrillToDrillClearanceMm,omitempty"`
	MinSolderMaskSliverMM float64 `json:"minSolderMaskSliverMm,omitempty"`
	MinSilkToMaskClearanceMM float64 `json:"minSilkToMaskClearanceMm,omitempty"`
	NetRules             map[string]NetRule `json:"netRules,omitempty"`
	NetClassAssignments  map[string]string `json:"netClassAssignments,omitempty"`
	NetClasses           map[string]NetClassRule `json:"netClasses,omitempty"`
	ClearanceMatrix      map[string]map[string]float64 `json:"clearanceMatrix,omitempty"`
	CreepageMatrix       map[string]map[string]float64 `json:"creepageMatrix,omitempty"`
}

type NetRule struct {
	MinTrackWidthMM float64 `json:"minTrackWidthMm,omitempty"`
	MinClearanceMM  float64 `json:"minClearanceMm,omitempty"`
}

// NetClassRule contains design inputs and enforceable geometric limits for a named net class.
// Current inputs are used only when an explicit supported current-sizing model is selected;
// voltage and creepage metadata never imply automatic standards compliance.
type NetClassRule struct {
	MinTrackWidthMM float64 `json:"minTrackWidthMm,omitempty"`
	MinCopperClearanceMM float64 `json:"minCopperClearanceMm,omitempty"`
	WorkingVoltageV float64 `json:"workingVoltageV,omitempty"`
	OvervoltageCategory string `json:"overvoltageCategory,omitempty"`
	PollutionDegree int `json:"pollutionDegree,omitempty"`
	MaterialGroup string `json:"materialGroup,omitempty"`
	AltitudeM *float64 `json:"altitudeM,omitempty"`
	InsulationType string `json:"insulationType,omitempty"`
	CoatingCondition string `json:"coatingCondition,omitempty"`
	DesignCurrentA float64 `json:"designCurrentA,omitempty"`
	CopperThicknessUM float64 `json:"copperThicknessUm,omitempty"`
	MaxTempRiseC float64 `json:"maxTempRiseC,omitempty"`
	MinCreepageMM float64 `json:"minCreepageMm,omitempty"`
	MinElectricalClearanceMM float64 `json:"minElectricalClearanceMm,omitempty"`
	MinBoardEdgeClearanceMM float64 `json:"minBoardEdgeClearanceMm,omitempty"`
	MinSolderMaskExpansionMM float64 `json:"minSolderMaskExpansionMm,omitempty"`
	CurrentSizingModel string `json:"currentSizingModel,omitempty"`
	LayerCopperThicknessUM map[string]float64 `json:"layerCopperThicknessUm,omitempty"`
	// ViaCurrentCapacityA is a company-qualified continuous current capacity per plated through via.
	// It is intentionally not inferred from drill diameter or an unvalidated generic formula.
	ViaCurrentCapacityA float64 `json:"viaCurrentCapacityA,omitempty"`
	// Optional 0..1 derating factor; zero means 1.0 (no additional derating).
	ViaCurrentDeratingFactor float64 `json:"viaCurrentDeratingFactor,omitempty"`
	ViaCurrentQualification string `json:"viaCurrentQualification,omitempty"`
	ViaCurrentMinDrillDiameterMM float64 `json:"viaCurrentMinDrillDiameterMm,omitempty"`
	ViaCurrentMaxDrillDiameterMM float64 `json:"viaCurrentMaxDrillDiameterMm,omitempty"`
	ViaCurrentStartLayer string `json:"viaCurrentStartLayer,omitempty"`
	ViaCurrentEndLayer string `json:"viaCurrentEndLayer,omitempty"`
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
	ActualCount *int `json:"actualCount,omitempty"`
	RequiredCount *int `json:"requiredCount,omitempty"`
	PathLengthMM float64 `json:"pathLengthMm,omitempty"`
	Path        [][2]float64 `json:"path,omitempty"`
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
	contours [][][2]float64
	path [][2]float64
}

func Run(design *odb.OdbDesign, rules Rules) Report {
	report := Report{RuleSet: rules.Name, Findings: []Finding{}, Notes: []string{}}
	if design == nil {
		report.Notes = append(report.Notes, "没有可审查的 PCB 数据")
		return report
	}
	report.Findings = append(report.Findings, backdrillFindings(design)...)
	report.Findings = append(report.Findings, viaCurrentFindings(design, rules)...)
	report.Findings = append(report.Findings, currentSizingConfigFindings(design, rules)...)
	if design.EDADataError != "" {
		report.Findings = append(report.Findings, Finding{ID:"DRC-EDA-DATA-PARSE",Severity:"warning",Rule:"ODB-EDA-DATA-PARSE",Message:"EDA connectivity data could not be parsed: "+design.EDADataError})
	}
	edaWarnings:=design.EDADataWarnings
	if len(edaWarnings)==0 && design.EDAData!=nil { edaWarnings=design.EDAData.Warnings }
	if len(edaWarnings)>0 {
		report.Findings = append(report.Findings, Finding{ID:"DRC-EDA-DATA-WARNINGS",Severity:"warning",Rule:"ODB-EDA-DATA-WARNINGS",Message:fmt.Sprintf("EDA data contains %d incomplete or unsupported FID/metadata records; EDA-based net assignments may be incomplete",len(edaWarnings))})
	}
	if rules.MinAnnularRingMM > 0 || rules.MinDrillToCopperClearanceMM > 0 {
		report.Findings = append(report.Findings, drillFindings(design, rules)...)
	}
	if rules.MinAnnularRingMM>0 {
		report.Findings=append(report.Findings,drillSlotAnnularRingFindings(design,rules)...)
	}
	if rules.MinDrillToCopperClearanceMM>0 {
		report.Findings=append(report.Findings,drillSlotClearanceFindings(design,rules)...)
	}
	if rules.MinDrillToDrillClearanceMM>0 {
		report.Findings = append(report.Findings, drillDrillFindings(design,rules)...)
	}
	if solderMaskExpansionRulesEnabled(rules) {
		report.Findings = append(report.Findings, solderMaskFindings(design, rules)...)
	}
	if rules.MinSolderMaskSliverMM>0 {
		report.Findings = append(report.Findings, solderMaskSliverFindings(design, rules)...)
	}
	if rules.MinSilkToMaskClearanceMM>0 {
		report.Findings = append(report.Findings, silkMaskFindings(design, rules)...)
	}
	boardEdgeEnabled := boardEdgeRulesEnabled(rules)
	boardProfileReady := len(design.ProfileContours) > 0 && !design.ProfileGeometryIncomplete
	if boardEdgeEnabled && !boardProfileReady {
		report.Findings = append(report.Findings, Finding{ID:"DRC-BOARD-EDGE-PROFILE",Severity:"warning",Rule:"PCB-BOARD-EDGE-CHECK-UNAVAILABLE",Message:"已启用铜到板边间距规则，但 ODB++ step profile 缺失或不完整，无法执行该项检查"})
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
		report.Findings = append(report.Findings, negativePlaneViaCoverageFindings(design)...)
		report.Findings = append(report.Findings, platedSlotViaCoverageFindings(design)...)
		report.Findings = append(report.Findings, platedViaConnectivityCoverageFindings(design)...)
	}
	for _, layer := range design.Layers {
		// Reconstructed negative-layer copper and unique PLN net assignments feed
		// same-layer checks and via-barrel contact matching; unassigned regions remain
		// excluded from cross-layer net conclusions and are reported as coverage gaps.
		if strings.EqualFold(strings.TrimSpace(layer.Polarity), "NEGATIVE") {
			if layer.CopperGeometryReconstructed {
				if boardProfileReady { report.Findings = append(report.Findings, negativeLayerBoardEdgeFindings(&layer, design.ProfileContours, rules)...) }
				report.Findings = append(report.Findings, negativeLayerNetFindings(&layer,rules,design.ProfileContours,boardProfileReady)...)
				assigned,total:=negativeLayerNetCoverage(&layer)
				message:=fmt.Sprintf("负极性铜区已按 step profile 与图元 P/N 极性完成布尔重建；PLN FID L 几何归属已覆盖 %d/%d 个铜连通区域",assigned,total)
				if layer.CopperGeometryApproximate { message += "（包含圆弧/焊盘/线段的多边形离散近似）" }
				message += "；仅已唯一归属的区域参与网名冲突和异网间距检查，未归属区域不作通过判定；负片铺铜线宽及跨层网络判定仍未覆盖"
				if assigned<total {
					report.Findings=append(report.Findings,Finding{ID:"DRC-NEGATIVE-NET-COVERAGE-"+layer.Name,Severity:"warning",Rule:"DRC-GEOMETRY-PARTIAL-NET-ATTRIBUTION",Layer:layer.Name,Message:message})
				}
			} else {
				message := "该负极性铜层尚未重建："
				if layer.CopperGeometryError != "" { message += layer.CopperGeometryError } else { message += "缺少完整板框或尚有不支持的图元" }
				report.Findings = append(report.Findings, Finding{ID:"DRC-GEOMETRY-UNSUPPORTED-LAYER-"+layer.Name,Severity:"warning",Rule:"DRC-GEOMETRY-UNSUPPORTED",Layer:layer.Name,Message:message})
			}
			continue
		}
		hasNegativeFeature := false
		for _, feature := range layer.Features {
			if strings.EqualFold(strings.TrimSpace(feature.Polarity), "N") { hasNegativeFeature = true; break }
		}
		if hasNegativeFeature {
			if !layer.CopperGeometryReconstructed {
				report.Findings = append(report.Findings, unsupportedGeometryFindings(&layer)...)
				message := "本层包含负极性图元，但 P/N 铜区布尔重建失败或不完整；该层不执行网名冲突、线宽和间距判定"
				if layer.CopperGeometryError != "" { message += "：" + layer.CopperGeometryError }
				report.Findings = append(report.Findings, Finding{ID:"DRC-GEOMETRY-UNSUPPORTED-NEGATIVE-FEATURES-"+layer.Name,Severity:"warning",Rule:"DRC-GEOMETRY-UNSUPPORTED",Layer:layer.Name,Message:message})
				continue
			}
			if boardProfileReady { report.Findings = append(report.Findings, negativeLayerBoardEdgeFindings(&layer,design.ProfileContours,rules)...) }
			report.Findings = append(report.Findings, negativeLayerNetFindings(&layer,rules,design.ProfileContours,boardProfileReady)...)
			assigned,total:=negativeLayerNetCoverage(&layer)
			if assigned<total {
				message:=fmt.Sprintf("正极性层 P/N 布尔重建已完成，但显式网络归属仅覆盖 %d/%d 个铜连通区域；未归属区域不参与异网间距和网络冲突结论",assigned,total)
				report.Findings=append(report.Findings,Finding{ID:"DRC-POSITIVE-NET-COVERAGE-"+layer.Name,Severity:"warning",Rule:"DRC-GEOMETRY-PARTIAL-NET-ATTRIBUTION",Layer:layer.Name,Message:message})
			}
			report.Findings=append(report.Findings,Finding{ID:"DRC-POSITIVE-RECONSTRUCTED-TRACK-WIDTH-"+layer.Name,Severity:"warning",Rule:"PCB-TRACK-WIDTH-CHECK-PARTIAL",Layer:layer.Name,Message:"本层已按 P/N 极性重建最终铜区；原始走线被 N 图元裁剪后的局部线宽尚未求解，因此本层最小线宽检查暂不执行"})
			continue
		}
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
		if boardProfileReady {
			report.Findings = append(report.Findings, positiveLayerBoardEdgeFindings(&layer, prims, design.ProfileContours, rules)...)
		}
		// Sort by copper bounding-box min-X to prune distant clearance candidates.
		sort.Slice(prims, func(i, j int) bool { return primitiveMinX(prims[i]) < primitiveMinX(prims[j]) })
		maxTrackWidth := rules.MinTrackWidthMM
		for _, netRule := range rules.NetRules { maxTrackWidth = math.Max(maxTrackWidth, netRule.MinTrackWidthMM) }
		for _, classRule := range rules.NetClasses { maxTrackWidth = math.Max(maxTrackWidth, classRule.MinTrackWidthMM) }
		unknownSizingLayerWarned:=false
		outOfRangeSizingWarned:=map[string]bool{}
		for _,p:=range prims {
			if p.kind!="line" && p.kind!="arc" { continue }
			className,classRule:=netClassFor(p.net,rules)
			if strings.EqualFold(classRule.CurrentSizingModel,"IPC-2221") {
				external:=layer.Meta.Kind=="topCopper" || layer.Meta.Kind=="bottomCopper"
				knownLayer:=external || layer.Meta.Kind=="innerCopper"
				if !knownLayer && !unknownSizingLayerWarned {
					report.Findings=append(report.Findings,Finding{ID:"DRC-IPC2221-LAYER-KIND-"+layer.Name,Severity:"warning",Rule:"PCB-CURRENT-SIZING-LAYER-UNKNOWN",Layer:layer.Name,Message:"IPC-2221 载流模型无法识别该层是外层还是内层，未推导载流线宽"})
					unknownSizingLayerWarned=true
				} else if knownLayer && !outOfRangeSizingWarned[className] {
					thickness:=classRule.CopperThicknessUM
	for layerName,value:=range classRule.LayerCopperThicknessUM {
		if strings.EqualFold(strings.TrimSpace(layerName),strings.TrimSpace(layer.Name)) && value>0 { thickness=value; break }
	}
	derived,ok:=ipc2221MinimumTrackWidth(classRule.DesignCurrentA,thickness,classRule.MaxTempRiseC,external)
					maxCurrent:=17.5
					if external { maxCurrent=35 }
					if ok && (classRule.DesignCurrentA>maxCurrent || classRule.MaxTempRiseC>100 || derived>10) {
						report.Findings=append(report.Findings,Finding{ID:"DRC-IPC2221-OUT-OF-RANGE-"+className+"-"+layer.Name,Severity:"warning",Rule:"PCB-CURRENT-SIZING-OUT-OF-RANGE",Layer:layer.Name,NetClassA:className,Message:fmt.Sprintf("IPC-2221 线宽估算超出参考计算器适用范围（外层 35 A/内层 17.5 A、温升 100 °C、线宽 10 mm）；当前电流 %.2f A、估算线宽 %.3f mm",classRule.DesignCurrentA,derived)})
					}
					outOfRangeSizingWarned[className]=true
				}
			}
			required,_:=trackWidthRequirement(p.net,&layer,rules)
			maxTrackWidth=math.Max(maxTrackWidth,required)
		}
		if maxTrackWidth > 0 {
			for _, p := range prims {
				if p.kind != "line" && p.kind != "arc" { continue }
				width := 2 * p.r
				required,model := trackWidthRequirement(p.net,&layer,rules)
				if required > 0 && width+1e-9 < required {
					ruleName:="PCB-MIN-TRACK-WIDTH"
					message:=fmt.Sprintf("走线宽度 %.4f mm 小于规则要求 %.4f mm",width,required)
					if model!="" { ruleName="PCB-IPC2221-MIN-TRACK-WIDTH"; message=fmt.Sprintf("按 IPC-2221 经验公式估算，走线宽度 %.4f mm 小于载流要求 %.4f mm",width,required) }
					report.Findings = append(report.Findings, Finding{
						ID: fmt.Sprintf("DRC-WIDTH-%s-%d", layer.Name, p.index), Severity: "error",
						Rule: ruleName, Layer: layer.Name, NetA: p.net, NetClassA: netClassName(p.net, rules),
						Message: message,
						X: (p.x1+p.x2)/2, Y: (p.y1+p.y2)/2, ActualMM: width, RequiredMM: required,
					})
				}
			}
		}
		maxClearance := math.Max(maximumClearanceRequirement(rules), maximumCreepageRequirement(rules))
		if maxClearance > 0 {
			for i := 0; i < len(prims); i++ {
				for j := i+1; j < len(prims); j++ {
					a, b := prims[i], prims[j]
					aMaxX := primitiveMaxX(a)
					bMinX := primitiveMinX(b)
					if bMinX > aMaxX+maxClearance { break }
					if a.net == "" || b.net == "" || a.net == b.net { continue }
					required := clearanceRequirement(a.net, b.net, rules)
					creepageRequired := creepageRequirement(a.net,b.net,rules)
					threshold:=math.Max(required,creepageRequired)
					if threshold <= 0 { continue }
					aMinY, aMaxY := primitiveMinY(a), primitiveMaxY(a)
					bMinY, bMaxY := primitiveMinY(b), primitiveMaxY(b)
					if bMinY > aMaxY+threshold || aMinY > bMaxY+threshold { continue }
					d, x, y := primitiveDistance(a, b)
					if required>0 && d+1e-9 < required {
						report.Findings = append(report.Findings, Finding{
							ID: fmt.Sprintf("DRC-CLEARANCE-%s-%d-%d", layer.Name, a.index, b.index),
							Severity: "error", Rule: clearanceRuleName(a.net,b.net,rules), Layer: layer.Name,
							NetA: a.net, NetB: b.net, NetClassA: netClassName(a.net, rules), NetClassB: netClassName(b.net, rules),
							Message: clearanceFindingMessage(a.net,b.net,d,required,rules),
							X: x, Y: y, ActualMM: d, RequiredMM: required,
						})
					}
					if creepageRequired>0 && d+1e-9<creepageRequired && layer.Meta.Kind!="innerCopper" {
						finding:=Finding{
							ID:fmt.Sprintf("DRC-CREEPAGE-%s-%d-%d",layer.Name,a.index,b.index),
							Severity:"warning",Rule:"PCB-CREEPAGE-STRAIGHT-LINE-LOWER-BOUND",
							Layer:layer.Name,NetA:a.net,NetB:b.net,
							NetClassA:netClassName(a.net,rules),NetClassB:netClassName(b.net,rules),
							Message:fmt.Sprintf("异网铜间欧氏直线距离下界 %.4f mm 低于配置爬电距离 %.4f mm；该项不能判定绝缘合格",d,creepageRequired),
							X:x,Y:y,ActualMM:d,RequiredMM:creepageRequired,
						}
						isOuterCopper:=layer.Meta.Kind=="topCopper" || layer.Meta.Kind=="bottomCopper"
						if d<=1e-9 {
							finding.Message+="；铜几何距离为零或发生重叠，需检查网络冲突/短路"
						} else if isOuterCopper && boardProfileReady {
							start,end,ok:=primitiveSurfaceEndpoints(a,b)
							if ok {
								surfaceDistance,surfacePath,pathOK:=shortestBoardSurfacePath(start,end,design.ProfileContours)
								if pathOK {
									finding.PathLengthMM=surfaceDistance
									finding.Path=surfacePath
									finding.Message+=fmt.Sprintf("；板框/槽孔约束下二维绕行路径估算 %.4f mm，仅作路径参考，不作为通过依据",surfaceDistance)
								} else {
									finding.Message+="；无法建立板框/槽孔约束下的二维路径，需人工复核"
								}
							} else {
								finding.Message+="；无法提取可靠铜边界端点，需人工复核"
							}
						} else if !boardProfileReady {
							finding.Message+="；缺少完整板框，未执行板面路径估算"
						} else {
							finding.Message+="；未识别为外层铜，未执行板面爬电路径估算"
						}
						report.Findings=append(report.Findings,finding)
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
		trackRuleEnabled = trackRuleEnabled || classRule.MinTrackWidthMM > 0 || strings.EqualFold(classRule.CurrentSizingModel,"IPC-2221")
		clearanceRuleEnabled = clearanceRuleEnabled || classRule.MinCopperClearanceMM > 0 || classRule.MinElectricalClearanceMM > 0 || classRule.MinCreepageMM > 0
	}
	for _,row:=range rules.CreepageMatrix { for _,value:=range row { clearanceRuleEnabled=clearanceRuleEnabled || value>0 } }
	for netName, className := range rules.NetClassAssignments {
		if _, ok := rules.NetClasses[className]; !ok {
			report.Notes = append(report.Notes, fmt.Sprintf("网络 %s 指定了未定义的网络类别 %s", netName, className))
		}
	}
	for className, classRule := range rules.NetClasses {
		model:=strings.ToUpper(strings.TrimSpace(classRule.CurrentSizingModel))
		if model!="" && model!="IPC-2221" {
			report.Findings=append(report.Findings,Finding{ID:"DRC-CURRENT-MODEL-UNSUPPORTED-"+className,Severity:"warning",Rule:"PCB-CURRENT-SIZING-MODEL-UNSUPPORTED",Message:fmt.Sprintf("网络类别 %s 配置了不支持的载流模型 %s",className,classRule.CurrentSizingModel)})
		}
		if model=="IPC-2221" && (classRule.DesignCurrentA<=0 || classRule.CopperThicknessUM<=0 || classRule.MaxTempRiseC<=0) {
			missing:=[]string{}
			if classRule.DesignCurrentA<=0 { missing=append(missing,"designCurrentA") }
			if classRule.CopperThicknessUM<=0 { missing=append(missing,"copperThicknessUm") }
			if classRule.MaxTempRiseC<=0 { missing=append(missing,"maxTempRiseC") }
			report.Findings=append(report.Findings,Finding{ID:"DRC-IPC2221-INPUT-INCOMPLETE-"+className,Severity:"warning",Rule:"PCB-CURRENT-SIZING-INPUT-INCOMPLETE",Message:fmt.Sprintf("网络类别 %s 启用 IPC-2221，但缺少：%s",className,join(missing))})
		}
		creepageConfigured:=classRule.MinCreepageMM>0 || creepageMatrixHasClass(className,rules.CreepageMatrix)
		if classRule.WorkingVoltageV > 0 {
			missingContext:=[]string{}
			if strings.TrimSpace(classRule.OvervoltageCategory)=="" { missingContext=append(missingContext,"overvoltageCategory") }
			if classRule.PollutionDegree<1 || classRule.PollutionDegree>4 { missingContext=append(missingContext,"pollutionDegree (1..4)") }
			if strings.TrimSpace(classRule.MaterialGroup)=="" { missingContext=append(missingContext,"materialGroup") }
			if classRule.AltitudeM==nil || *classRule.AltitudeM<0 { missingContext=append(missingContext,"altitudeM") }
			if strings.TrimSpace(classRule.InsulationType)=="" { missingContext=append(missingContext,"insulationType") }
			if strings.TrimSpace(classRule.CoatingCondition)=="" { missingContext=append(missingContext,"coatingCondition") }
			if len(missingContext)>0 {
				report.Findings=append(report.Findings,Finding{ID:"DRC-HV-CONTEXT-INCOMPLETE-"+className,Severity:"warning",Rule:"PCB-HV-INSULATION-CONTEXT-INCOMPLETE",NetClassA:className,Message:fmt.Sprintf("高压网络类别 %s 尚未完整记录绝缘环境参数：%s；系统不会自动假设材料组、污染等级、海拔或涂覆条件",className,join(missingContext))})
			}
		}
		if classRule.WorkingVoltageV > 0 && (classRule.MinElectricalClearanceMM <= 0 || !creepageConfigured) {
			missing := []string{}
			if classRule.MinElectricalClearanceMM <= 0 { missing = append(missing, "minElectricalClearanceMm") }
			if !creepageConfigured { missing = append(missing, "minCreepageMm or creepageMatrix") }
			report.Findings = append(report.Findings, Finding{
				ID: "DRC-HV-RULE-INCOMPLETE-" + className, Severity: "warning",
				Rule: "PCB-HV-INSULATION-RULE-INCOMPLETE",
				Message: fmt.Sprintf("高压网络类别 %s 已设置工作电压 %.1f V，但未配置：%s；本阶段不会自动推导绝缘限值", className, classRule.WorkingVoltageV, join(missing)),
			})
		}
		if classRule.DesignCurrentA > 0 && !strings.EqualFold(classRule.CurrentSizingModel,"IPC-2221") && (classRule.MinTrackWidthMM <= 0 || classRule.CopperThicknessUM <= 0 || classRule.MaxTempRiseC <= 0) {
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
	classNames:=make([]string,0,len(rules.NetClasses))
	for name:=range rules.NetClasses { classNames=append(classNames,name) }
	sort.Strings(classNames)
	for i,classA:=range classNames {
		for j:=i;j<len(classNames);j++ {
			classB:=classNames[j]
			a,b:=rules.NetClasses[classA],rules.NetClasses[classB]
			if a.WorkingVoltageV<=0 && b.WorkingVoltageV<=0 { continue }
			if creepageClassRequirement(classA,classB,rules)>0 { continue }
			if !creepageMatrixHasClass(classA,rules.CreepageMatrix) && !creepageMatrixHasClass(classB,rules.CreepageMatrix) { continue }
			report.Findings=append(report.Findings,Finding{ID:"DRC-HV-CREEPAGE-PAIR-RULE-MISSING-"+classA+"-"+classB,Severity:"warning",Rule:"PCB-HV-CREEPAGE-PAIR-RULE-MISSING",NetClassA:classA,NetClassB:classB,Message:fmt.Sprintf("高压网络类别组合 %s / %s 未配置 minCreepageMm 或 creepageMatrix 配对值；该类别组合不执行爬电距离判定",classA,classB)})
		}
	}
	if !trackRuleEnabled { report.Notes = append(report.Notes, "最小线宽规则未启用：请在企业规则文件中配置 minTrackWidthMm 或 netRules（单位 mm）") }
	if !clearanceRuleEnabled { report.Notes = append(report.Notes, "最小铜间距规则未启用：请根据工作电压、污染等级、材料及企业/安规要求配置 minClearanceMm 或 netRules（单位 mm）") }
	report.Notes = append(report.Notes, "间距检查仅对已支持几何执行；每个未纳入检查的正极性铜图元会生成 DRC-GEOMETRY-UNSUPPORTED 警告。正极性铺铜面的多岛/内孔轮廓已纳入几何检查；独立负极性铜层已按 step profile 与 P/N 图元重建。正极性铜层内 N 极性图元的布尔差集合成、热焊盘/避让重建尚未实现。")
	report.Notes = append(report.Notes, "线宽检查覆盖直线和圆弧走线；网络类别可显式启用 IPC-2221 经验公式估算载流线宽，但这不是 IPC-2152 热设计或热仿真，载流温升和压降仍未自动求解。电气间隙使用用户配置的二维阈值，不按工作电压自动推导标准限值；爬电距离以欧氏直线下界产生风险 warning；可附加板框/槽孔约束下二维绕行路径估算，仅作参考，不等于含槽壁、其他铜、阻焊和材料条件的最短爬电路径。")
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

func trackWidthRequirement(netName string, layer *odb.OdbLayer, rules Rules) (float64,string) {
	_, classRule := netClassFor(netName, rules)
	required:=math.Max(rules.MinTrackWidthMM,math.Max(rules.NetRules[netName].MinTrackWidthMM,classRule.MinTrackWidthMM))
	if !strings.EqualFold(strings.TrimSpace(classRule.CurrentSizingModel),"IPC-2221") { return required,"" }
	external:=false
	switch layer.Meta.Kind {
	case "topCopper","bottomCopper": external=true
	case "innerCopper":
	default: return required,""
	}
	thickness:=classRule.CopperThicknessUM
	for layerName,value:=range classRule.LayerCopperThicknessUM {
		if strings.EqualFold(strings.TrimSpace(layerName),strings.TrimSpace(layer.Name)) && value>0 { thickness=value; break }
	}
	derived,ok:=ipc2221MinimumTrackWidth(classRule.DesignCurrentA,thickness,classRule.MaxTempRiseC,external)
	if !ok { return required,"" }
	if derived>required { return derived,"IPC-2221" }
	return required,""
}

func ipc2221MinimumTrackWidth(currentA,copperThicknessUM,tempRiseC float64,external bool) (float64,bool) {
	if currentA<=0 || copperThicknessUM<=0 || tempRiseC<=0 || math.IsNaN(currentA) || math.IsNaN(copperThicknessUM) || math.IsNaN(tempRiseC) { return 0,false }
	k:=0.024
	if external { k=0.048 }
	areaMil2:=math.Pow(currentA/(k*math.Pow(tempRiseC,0.44)),1/0.725)
	thicknessMil:=copperThicknessUM/25.4
	widthMM:=areaMil2/thicknessMil*0.0254
	return widthMM,widthMM>0 && !math.IsInf(widthMM,0) && !math.IsNaN(widthMM)
}

func clearanceRequirement(netA, netB string, rules Rules) float64 {
	classA, ruleA := netClassFor(netA, rules)
	classB, ruleB := netClassFor(netB, rules)
	required := math.Max(rules.MinClearanceMM, math.Max(rules.NetRules[netA].MinClearanceMM, rules.NetRules[netB].MinClearanceMM))
	required = math.Max(required, math.Max(ruleA.MinCopperClearanceMM, ruleB.MinCopperClearanceMM))
	required = math.Max(required, math.Max(ruleA.MinElectricalClearanceMM, ruleB.MinElectricalClearanceMM))
	if classA != "" && classB != "" {
		required = math.Max(required, rules.ClearanceMatrix[classA][classB])
		required = math.Max(required, rules.ClearanceMatrix[classB][classA])
	}
	return required
}



func creepageMatrixHasClass(className string,matrix map[string]map[string]float64) bool {
	if className=="" { return false }
	if row,ok:=matrix[className]; ok { for _,value:=range row { if value>0 { return true } } }
	for other,row:=range matrix { if value:=row[className]; value>0 && other!="" { return true } }
	return false
}

func creepageClassRequirement(classA,classB string,rules Rules) float64 {
	a,b:=rules.NetClasses[classA],rules.NetClasses[classB]
	required:=math.Max(a.MinCreepageMM,b.MinCreepageMM)
	if classA!="" && classB!="" {
		required=math.Max(required,rules.CreepageMatrix[classA][classB])
		required=math.Max(required,rules.CreepageMatrix[classB][classA])
	}
	return required
}

func creepageRequirement(netA,netB string,rules Rules) float64 {
	classA,_:=netClassFor(netA,rules)
	classB,_:=netClassFor(netB,rules)
	return creepageClassRequirement(classA,classB,rules)
}

func maximumCreepageRequirement(rules Rules) float64 {
	maximum:=0.0
	for _,classRule:=range rules.NetClasses { maximum=math.Max(maximum,classRule.MinCreepageMM) }
	for _,row:=range rules.CreepageMatrix { for _,value:=range row { maximum=math.Max(maximum,value) } }
	return maximum
}

func clearanceRuleName(netA,netB string,rules Rules) string {
	classA,ruleA:=netClassFor(netA,rules)
	classB,ruleB:=netClassFor(netB,rules)
	base:=math.Max(rules.MinClearanceMM,math.Max(rules.NetRules[netA].MinClearanceMM,rules.NetRules[netB].MinClearanceMM))
	base=math.Max(base,math.Max(ruleA.MinCopperClearanceMM,ruleB.MinCopperClearanceMM))
	if classA!="" && classB!="" {
		base=math.Max(base,math.Max(rules.ClearanceMatrix[classA][classB],rules.ClearanceMatrix[classB][classA]))
	}
	electrical:=math.Max(ruleA.MinElectricalClearanceMM,ruleB.MinElectricalClearanceMM)
	if electrical>base { return "PCB-MIN-ELECTRICAL-CLEARANCE" }
	return "PCB-MIN-COPPER-CLEARANCE"
}

func clearanceFindingMessage(netA,netB string,actual,required float64,rules Rules) string {
	if clearanceRuleName(netA,netB,rules)=="PCB-MIN-ELECTRICAL-CLEARANCE" {
		return fmt.Sprintf("异网铜间电气间隙 %.4f mm 小于配置要求 %.4f mm",actual,required)
	}
	return fmt.Sprintf("异网铜间距 %.4f mm 小于规则要求 %.4f mm",actual,required)
}

func maximumClearanceRequirement(rules Rules) float64 {
	maximum := rules.MinClearanceMM
	for _, netRule := range rules.NetRules { maximum = math.Max(maximum, netRule.MinClearanceMM) }
	for _, classRule := range rules.NetClasses { maximum = math.Max(maximum, classRule.MinCopperClearanceMM); maximum = math.Max(maximum, classRule.MinElectricalClearanceMM) }
	for _, row := range rules.ClearanceMatrix {
		for _, value := range row { maximum = math.Max(maximum, value) }
	}
	return maximum
}


 // surfaceCopperContours converts an ODB++ positive-polarity surface into board-space
 // contours. The first ring is copper's outer boundary; following rings are voids.
 // ODB++ surfaces are already stored in board coordinates by the parser.
 func surfaceCopperContours(f odb.OdbFeature) [][][2]float64 {
	if f.GeometryIncomplete { return nil }
	convert := func(points [][]float64) [][2]float64 {
		if len(points) < 3 { return nil }
		out := make([][2]float64, 0, len(points))
		for _, point := range points {
			if len(point) < 2 || math.IsNaN(point[0]) || math.IsNaN(point[1]) ||
				math.IsInf(point[0], 0) || math.IsInf(point[1], 0) { return nil }
			out = append(out, [2]float64{point[0], point[1]})
		}
		return out
	}
	if len(f.Contours) > 0 {
		contours := make([][][2]float64, 0, len(f.Contours))
		for _, contour := range f.Contours {
			if contour.Type != "I" && contour.Type != "H" { return nil }
			ring := convert(contour.Points)
			if len(ring) < 3 { return nil }
			contours = append(contours, ring)
		}
		return contours
	}
	outer := convert(f.Poly)
	if len(outer) < 3 { return nil }
	contours := [][][2]float64{outer}
	for _, hole := range f.Holes {
		ring := convert(hole)
		if len(ring) < 3 { return nil }
		contours = append(contours, ring)
	}
	return contours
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
		if f.Kind == "surface" {
			contours := surfaceCopperContours(f)
			if len(contours) > 0 {
				out = append(out, primitive{index: i, net: netByIndex[i], kind: "surface", contours: contours})
			}
			continue
		}
		s, ok := layer.Symbols[f.Symbol]
		if !ok { continue }
		r := math.Min(s.W, s.H)/2
		if s.D != nil { r = *s.D/2 }
		if r <= 0 || math.IsNaN(r) || math.IsInf(r, 0) { continue }
		switch f.Kind {
		case "pad":
			if f.X != nil && f.Y != nil {
				contours := odb.PadCopperContours(f, s)
				if len(contours) > 0 {
					out = append(out, primitive{index:i, net:netByIndex[i], kind:"pad", x1:*f.X, y1:*f.Y, x2:*f.X, y2:*f.Y, r:r, contours:contours})
				}
			}
		case "line":
			if f.X1 != nil && f.Y1 != nil && f.X2 != nil && f.Y2 != nil {
				out = append(out, primitive{index:i, net:netByIndex[i], kind:"line", x1:*f.X1, y1:*f.Y1, x2:*f.X2, y2:*f.Y2, r:r})
			}
		case "arc":
			path := odb.FeatureArcPolyline(&f, layer.Symbols)
			if len(path) >= 2 {
				out = append(out, primitive{index:i, net:netByIndex[i], kind:"arc", x1:path[0][0], y1:path[0][1], x2:path[len(path)-1][0], y2:path[len(path)-1][1], r:r, path:path})
			}
		}
	}
	return out
}

func primitiveDistance(a, b primitive) (float64, float64, float64) {
	if len(a.contours) > 0 && len(b.contours) > 0 { return polygonPolygonDistance(a.contours, b.contours) }
	if len(a.contours) > 0 { return polygonPathDistance(a.contours, primitivePath(b), b.r) }
	if len(b.contours) > 0 { return polygonPathDistance(b.contours, primitivePath(a), a.r) }
	pa,pb:=primitivePath(a),primitivePath(b)
	if len(pa)>0 && len(pb)>0 { d,x,y:=pathPathDistance(pa,pb); d-=a.r+b.r; if d<0 { d=0 }; return d,x,y }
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
		if f.Polarity == "N" {
			findings = append(findings, Finding{
				ID: fmt.Sprintf("DRC-GEOMETRY-UNSUPPORTED-%s-%d", layer.Name, i),
				Severity: "warning", Rule: "DRC-GEOMETRY-UNSUPPORTED", Layer: layer.Name,
				NetA: netByIndex[i],
				Message: fmt.Sprintf("图元 #%d 为负极性铜图元，必须先与同层正极性图形执行反向布尔合成；当前未参与间距检查", i),
			})
			continue
		}
		reason := ""
		switch f.Kind {
		case "line":
			if _, ok := layer.Symbols[f.Symbol]; !ok { reason = "走线引用了缺失的符号定义" }
		case "pad":
			sym, ok := layer.Symbols[f.Symbol]
			if !ok {
				reason = "焊盘引用了缺失的符号定义"
			} else if sym.Kind == "thermal" && !supportedPadSymbol(sym) {
				reason = fmt.Sprintf("ODB++ 热焊盘符号 %s（外形 %.3f×%.3f mm，%d 根辐条）尚未完成该形状的隔离环布尔重建或参数无效", sym.ThermalStyle, sym.W, sym.H, sym.ThermalSpokes)
			} else if !supportedPadSymbol(sym) {
				reason = fmt.Sprintf("%s 焊盘尚未纳入间距几何计算", sym.Kind)
			} else if sym.W <= 0 || sym.H <= 0 {
				reason = "焊盘符号尺寸无效，无法生成铜轮廓"
			}
		case "arc":
			if _, ok := layer.Symbols[f.Symbol]; !ok { reason = "圆弧走线引用了缺失的符号定义" } else if len(odb.FeatureArcPolyline(&f, layer.Symbols)) < 2 { reason = "圆弧参数无效，无法生成走线轮廓" }
		case "surface":
			if f.GeometryIncomplete {
				reason = "铺铜面包含尚未支持的 OC 圆弧或多岛/嵌套岛拓扑"
			} else if len(surfaceCopperContours(f)) == 0 { reason = "铺铜面外轮廓无效或缺少有效坐标" }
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

func supportedPadSymbol(sym odb.OdbSymbol) bool {
	switch sym.Kind {
	case "round", "unknown", "donut", "oval", "oct", "square", "rect": return true
	case "thermal":
		switch sym.ThermalStyle {
		case "thr","ths":
			if sym.Inner==nil || *sym.Inner<=0 || sym.W<=*sym.Inner || sym.ThermalSpokes<1 || sym.ThermalSpokes>16 || sym.ThermalGap<=0 { return false }
			midR:=(sym.W/2+*sym.Inner/2)/2
			span:=sym.ThermalGap/midR
			return midR>0 && span>0 && span<2*math.Pi/float64(sym.ThermalSpokes) && len(odb.PadCopperContours(odb.OdbFeature{X:new(float64),Y:new(float64)},sym))>0
		case "s_ths","s_tho","sr_ths":
			if sym.Inner==nil || *sym.Inner<=0 || sym.W<=*sym.Inner || sym.ThermalSpokes<1 || sym.ThermalSpokes>16 || sym.ThermalGap<=0 || sym.ThermalCornerRadius>0 || sym.ThermalCorners!="" { return false }
			return len(odb.PadCopperContours(odb.OdbFeature{X:new(float64),Y:new(float64)},sym))>0
		}
		return false
	}
	return false
}

func primitiveMinX(p primitive) float64 {
	if len(p.path)>0 { v:=math.Inf(1); for _,q:=range p.path { v=math.Min(v,q[0]) }; return v-p.r }
	if len(p.contours)==0 { return math.Min(p.x1,p.x2)-p.r }
	v:=math.Inf(1); for _,c:=range p.contours { for _,q:=range c { v=math.Min(v,q[0]) } }; return v
}
func primitiveMaxX(p primitive) float64 {
	if len(p.path)>0 { v:=math.Inf(-1); for _,q:=range p.path { v=math.Max(v,q[0]) }; return v+p.r }
	if len(p.contours)==0 { return math.Max(p.x1,p.x2)+p.r }
	v:=math.Inf(-1); for _,c:=range p.contours { for _,q:=range c { v=math.Max(v,q[0]) } }; return v
}
func primitiveMinY(p primitive) float64 {
	if len(p.path)>0 { v:=math.Inf(1); for _,q:=range p.path { v=math.Min(v,q[1]) }; return v-p.r }
	if len(p.contours)==0 { return math.Min(p.y1,p.y2)-p.r }
	v:=math.Inf(1); for _,c:=range p.contours { for _,q:=range c { v=math.Min(v,q[1]) } }; return v
}
func primitiveMaxY(p primitive) float64 {
	if len(p.path)>0 { v:=math.Inf(-1); for _,q:=range p.path { v=math.Max(v,q[1]) }; return v+p.r }
	if len(p.contours)==0 { return math.Max(p.y1,p.y2)+p.r }
	v:=math.Inf(-1); for _,c:=range p.contours { for _,q:=range c { v=math.Max(v,q[1]) } }; return v
}
func polygonContains(contours [][][2]float64, x,y float64) bool {
	inside:=false
	for _,poly:=range contours { if pointInPolygon(poly,x,y) { inside=!inside } }
	return inside
}
func contourInteriorPoint(poly [][2]float64) ([2]float64, bool) {
	if len(poly) < 3 { return [2]float64{}, false }
	minX, minY, maxX, maxY := poly[0][0], poly[0][1], poly[0][0], poly[0][1]
	for _, p := range poly[1:] {
		minX = math.Min(minX, p[0]); minY = math.Min(minY, p[1])
		maxX = math.Max(maxX, p[0]); maxY = math.Max(maxY, p[1])
	}
	span := math.Max(maxX-minX, maxY-minY)
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		dx, dy := b[0]-a[0], b[1]-a[1]
		length := math.Hypot(dx, dy)
		if length == 0 { continue }
		eps := math.Min(length*0.1, math.Max(1e-9, span*1e-7))
		mx, my := (a[0]+b[0])/2, (a[1]+b[1])/2
		candidates := [][2]float64{{mx-dy/length*eps, my+dx/length*eps}, {mx+dy/length*eps, my-dx/length*eps}}
		for _, candidate := range candidates { if pointInPolygon(poly, candidate[0], candidate[1]) { return candidate, true } }
		_ = i
	}
	return [2]float64{}, false
}

func pointInPolygon(poly [][2]float64,x,y float64) bool {
	inside:=false
	for i,j:=0,len(poly)-1;i<len(poly);j,i=i,i+1 {
		a,b:=poly[i],poly[j]
		if (a[1]>y)!=(b[1]>y) && x<(b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0] { inside=!inside }
	}
	return inside
}
func polygonPolygonDistance(a,b [][][2]float64) (float64,float64,float64) {
	best:=math.Inf(1); var bx,by float64
	for _,pa:=range a { for i,p:=range pa { q:=pa[(i+1)%len(pa)]
		for _,pb:=range b { for j,r:=range pb { z:=pb[(j+1)%len(pb)]
			d,x,y:=segmentPairDistance(p,q,r,z); if d<best { best,bx,by=d,x,y }
		} }
	} }
	// Probe a point just inside each contour (not on its boundary). This avoids
	// treating hole boundaries as copper while still detecting fully nested islands.
	for _, contour := range a { if p, ok := contourInteriorPoint(contour); ok && polygonContains(a,p[0],p[1]) && polygonContains(b,p[0],p[1]) { return 0,p[0],p[1] } }
	for _, contour := range b { if p, ok := contourInteriorPoint(contour); ok && polygonContains(b,p[0],p[1]) && polygonContains(a,p[0],p[1]) { return 0,p[0],p[1] } }
	return best,bx,by
}
func polygonSegmentDistance(contours [][][2]float64, ax,ay,bx,by,radius float64) (float64,float64,float64) {
	if polygonContains(contours,ax,ay) || polygonContains(contours,bx,by) || polygonContains(contours,(ax+bx)/2,(ay+by)/2) { return 0,(ax+bx)/2,(ay+by)/2 }
	best:=math.Inf(1); var px,py float64
	for _,poly:=range contours { for i,p:=range poly { q:=poly[(i+1)%len(poly)]
		d,x,y:=segmentPairDistance([2]float64{ax,ay},[2]float64{bx,by},p,q)
		if d<best { best,px,py=d,x,y }
	} }
	best-=radius; if best<0 { best=0 }
	return best,px,py
}
func segmentPairDistance(a,b,c,d [2]float64) (float64,float64,float64) {
	p,q:=segmentClosest(a[0],a[1],b[0],b[1],c[0],c[1],d[0],d[1])
	return math.Hypot(q[0]-p[0],q[1]-p[1]),(p[0]+q[0])/2,(p[1]+q[1])/2
}

func primitivePath(p primitive) [][2]float64 {
	if len(p.path)>0 { return p.path }
	return [][2]float64{{p.x1,p.y1},{p.x2,p.y2}}
}
func pathPathDistance(a,b [][2]float64) (float64,float64,float64) {
	best:=math.Inf(1); var bx,by float64
	for i:=0;i+1<len(a);i++ { for j:=0;j+1<len(b);j++ {
		d,x,y:=segmentPairDistance(a[i],a[i+1],b[j],b[j+1])
		if d<best { best,bx,by=d,x,y }
	} }
	return best,bx,by
}
func polygonPathDistance(contours [][][2]float64,path [][2]float64,radius float64) (float64,float64,float64) {
	for _,p:=range path { if polygonContains(contours,p[0],p[1]) { return 0,p[0],p[1] } }
	best:=math.Inf(1); var bx,by float64
	for _,poly:=range contours { for i,p:=range poly { q:=poly[(i+1)%len(poly)]
		for j:=0;j+1<len(path);j++ {
			d,x,y:=segmentPairDistance(path[j],path[j+1],p,q)
			if d<best { best,bx,by=d,x,y }
		}
	} }
	best-=radius; if best<0 { best=0 }
	return best,bx,by
}
