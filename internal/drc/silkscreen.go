package drc

import (
	"fmt"
	"strings"

	"pcb-exploder/internal/odb"
)

func silkMaskFindings(design *odb.OdbDesign,rules Rules) []Finding {
	findings:=make([]Finding,0)
	maskByKind:=map[string]*odb.OdbLayer{}
	for i:=range design.Layers {
		kind:=design.Layers[i].Meta.Kind
		if kind=="topSolderMask" || kind=="bottomSolderMask" { maskByKind[kind]=&design.Layers[i] }
	}
	for i:=range design.Layers {
		silk:=&design.Layers[i]
		maskKind:=""
		switch silk.Meta.Kind {
		case "topSilkscreen": maskKind="topSolderMask"
		case "bottomSilkscreen": maskKind="bottomSolderMask"
		default: continue
		}
		mask:=maskByKind[maskKind]
		if mask==nil {
			findings=append(findings,Finding{ID:"DRC-SILK-MASK-MISSING-"+silk.Name,Severity:"warning",Rule:"PCB-SILK-MASK-CHECK-UNAVAILABLE",Layer:silk.Name,Message:"已启用丝印到阻焊开窗间距规则，但未找到对应面的阻焊层"})
			continue
		}
		if strings.EqualFold(strings.TrimSpace(mask.Polarity),"NEGATIVE") || hasNegativeFeature(mask) {
			findings=append(findings,Finding{ID:"DRC-SILK-MASK-POLARITY-"+mask.Name,Severity:"warning",Rule:"PCB-SILK-MASK-GEOMETRY-UNSUPPORTED",Layer:mask.Name,Message:"阻焊层包含负极性语义，未执行布尔合成，丝印间距检查已跳过"})
			continue
		}
		if strings.EqualFold(strings.TrimSpace(silk.Polarity),"NEGATIVE") || hasNegativeFeature(silk) {
			findings=append(findings,Finding{ID:"DRC-SILK-POLARITY-"+silk.Name,Severity:"warning",Rule:"PCB-SILK-MASK-GEOMETRY-UNSUPPORTED",Layer:silk.Name,Message:"丝印层包含负极性语义，当前未执行布尔合成，丝印间距检查已跳过"})
			continue
		}
		if silk.SourceFeatureCount>len(silk.Features) {
			findings=append(findings,Finding{ID:"DRC-SILK-UNSUPPORTED-"+silk.Name,Severity:"warning",Rule:"PCB-SILK-GEOMETRY-COVERAGE",Layer:silk.Name,Message:fmt.Sprintf("丝印层有 %d 条原始 feature 记录，但仅解析 %d 条几何；文本或其他不支持图元未参与间距检查",silk.SourceFeatureCount,len(silk.Features))})
		}
		silkPrims:=buildPrimitives(silk)
		maskPrims:=buildPrimitives(mask)
		for _,sp:=range silkPrims {
			for _,mp:=range maskPrims {
				d,x,y:=primitiveDistance(sp,mp)
				if d+1e-9<rules.MinSilkToMaskClearanceMM {
					findings=append(findings,Finding{ID:fmt.Sprintf("DRC-SILK-MASK-%s-%d-%d",silk.Name,sp.index,mp.index),Severity:"error",Rule:"PCB-MIN-SILK-TO-MASK-CLEARANCE",Layer:silk.Name,Message:fmt.Sprintf("丝印到阻焊开窗间距 %.4f mm 小于规则要求 %.4f mm",d,rules.MinSilkToMaskClearanceMM),X:x,Y:y,ActualMM:d,RequiredMM:rules.MinSilkToMaskClearanceMM})
				}
			}
		}
	}
	return findings
}
