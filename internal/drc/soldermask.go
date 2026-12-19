package drc

import (
	"fmt"
	"math"
	"strings"

	"pcb-exploder/internal/odb"
)

func solderMaskExpansionRulesEnabled(rules Rules) bool {
	if rules.MinSolderMaskExpansionMM>0 { return true }
	for _,classRule:=range rules.NetClasses { if classRule.MinSolderMaskExpansionMM>0 { return true } }
	return false
}

func solderMaskFindings(design *odb.OdbDesign,rules Rules) []Finding {
	findings:=make([]Finding,0)
	maskByKind:=map[string]*odb.OdbLayer{}
	for i:=range design.Layers {
		kind:=design.Layers[i].Meta.Kind
		if kind=="topSolderMask" || kind=="bottomSolderMask" { maskByKind[kind]=&design.Layers[i] }
	}
	for i:=range design.Layers {
		copper:=&design.Layers[i]
		maskKind:=""
		switch copper.Meta.Kind {
		case "topCopper": maskKind="topSolderMask"
		case "bottomCopper": maskKind="bottomSolderMask"
		default: continue
		}
		mask:=maskByKind[maskKind]
		if mask==nil {
			findings=append(findings,Finding{ID:"DRC-SOLDER-MASK-MISSING-"+copper.Name,Severity:"warning",Rule:"PCB-SOLDER-MASK-LAYER-MISSING",Layer:copper.Name,Message:"已启用阻焊扩展规则，但未找到对应面的阻焊层"})
			continue
		}
		if strings.EqualFold(strings.TrimSpace(mask.Polarity),"NEGATIVE") || hasNegativeFeature(mask) {
			findings=append(findings,Finding{ID:"DRC-SOLDER-MASK-POLARITY-"+mask.Name,Severity:"warning",Rule:"PCB-SOLDER-MASK-GEOMETRY-UNSUPPORTED",Layer:mask.Name,Message:"阻焊层包含负极性语义，当前未执行布尔合成，阻焊扩展检查已跳过"})
			continue
		}
		if hasNegativeFeature(copper) {
			findings=append(findings,Finding{ID:"DRC-SOLDER-MASK-COPPER-POLARITY-"+copper.Name,Severity:"warning",Rule:"PCB-SOLDER-MASK-GEOMETRY-UNSUPPORTED",Layer:copper.Name,Message:"铜层包含负极性图元，当前未完成铜区差集，阻焊扩展检查已跳过"})
			continue
		}
		missingOpeningCount:=0
		for fi,pad:=range copper.Features {
			if pad.Kind!="pad" || strings.EqualFold(strings.TrimSpace(pad.Polarity),"N") || pad.X==nil || pad.Y==nil { continue }
			required:=rules.MinSolderMaskExpansionMM
			for _,netName:=range featureNetNames(copper,fi) {
				if className:=netClassName(netName,rules); className!="" {
					if classRule,ok:=rules.NetClasses[className]; ok { required=math.Max(required,classRule.MinSolderMaskExpansionMM) }
				}
			}
			if required<=0 { continue }
			copperDia,ok:=symbolDiameter(copper.Symbols,pad.Symbol)
			if !ok {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-SOLDER-MASK-COPPER-SYMBOL-%s-%d",copper.Name,fi),Severity:"warning",Rule:"PCB-SOLDER-MASK-GEOMETRY-UNSUPPORTED",Layer:copper.Name,X:value(pad.X),Y:value(pad.Y),Message:"铜焊盘符号尺寸无效，无法计算阻焊扩展"})
				continue
			}
			maskDia:=0.0
			maskIndex:=-1
			for mi,opening:=range mask.Features {
				if opening.Kind!="pad" || strings.EqualFold(strings.TrimSpace(opening.Polarity),"N") || opening.X==nil || opening.Y==nil { continue }
				if math.Hypot(*opening.X-*pad.X,*opening.Y-*pad.Y)>0.02 { continue }
				dia,valid:=symbolDiameter(mask.Symbols,opening.Symbol)
				if valid && dia>maskDia { maskDia,maskIndex=dia,mi }
			}
			if maskIndex<0 { missingOpeningCount++; continue } // No opening may be intentional tenting; report coverage below.
			expansion:=(maskDia-copperDia)/2
			if expansion+1e-9<required {
				names:=featureNetNames(copper,fi)
				netName:=""
				if len(names)>0 { netName=names[0] }
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-SOLDER-MASK-%s-%d-%d",copper.Name,fi,maskIndex),Severity:"error",Rule:"PCB-MIN-SOLDER-MASK-EXPANSION",Layer:copper.Name,NetA:netName,NetClassA:netClassName(netName,rules),Message:fmt.Sprintf("阻焊开窗相对铜焊盘扩展 %.4f mm 小于规则要求 %.4f mm",expansion,required),X:*pad.X,Y:*pad.Y,ActualMM:expansion,RequiredMM:required})
			}
		}
		if missingOpeningCount>0 {
			findings=append(findings,Finding{ID:"DRC-SOLDER-MASK-NO-OPENING-"+copper.Name,Severity:"warning",Rule:"PCB-SOLDER-MASK-OPENING-COVERAGE",Layer:copper.Name,Message:fmt.Sprintf("%d 个正极性铜焊盘未找到同心阻焊开窗；可能为盖油焊盘，也可能是缺失开窗，当前不作通过判定",missingOpeningCount)})
		}
	}
	return findings
}


// solderMaskSliverFindings checks the minimum solder-mask web between openings.
func solderMaskSliverFindings(design *odb.OdbDesign,rules Rules) []Finding {
	if rules.MinSolderMaskSliverMM<=0 { return nil }
	findings:=make([]Finding,0)
	maskKinds:=map[string]bool{}
	for i:=range design.Layers { if design.Layers[i].Meta.Kind=="topSolderMask" || design.Layers[i].Meta.Kind=="bottomSolderMask" { maskKinds[design.Layers[i].Meta.Kind]=true } }
	if !solderMaskExpansionRulesEnabled(rules) {
		for i:=range design.Layers {
			copper:=design.Layers[i]
			maskKind:=""
			if copper.Meta.Kind=="topCopper" { maskKind="topSolderMask" } else if copper.Meta.Kind=="bottomCopper" { maskKind="bottomSolderMask" }
			if maskKind!="" && !maskKinds[maskKind] { findings=append(findings,Finding{ID:"DRC-SOLDER-MASK-SLIVER-MISSING-"+copper.Name,Severity:"warning",Rule:"PCB-SOLDER-MASK-LAYER-MISSING",Layer:copper.Name,Message:"已启用阻焊桥宽度规则，但未找到对应面的阻焊层"}) }
		}
	}
	for i:=range design.Layers {
		mask:=&design.Layers[i]
		if mask.Meta.Kind!="topSolderMask" && mask.Meta.Kind!="bottomSolderMask" { continue }
		if strings.EqualFold(strings.TrimSpace(mask.Polarity),"NEGATIVE") || hasNegativeFeature(mask) {
			findings=append(findings,Finding{ID:"DRC-SOLDER-MASK-SLIVER-POLARITY-"+mask.Name,Severity:"warning",Rule:"PCB-SOLDER-MASK-GEOMETRY-UNSUPPORTED",Layer:mask.Name,Message:"阻焊层包含负极性语义，未执行布尔合成，阻焊桥宽度检查已跳过"})
			continue
		}
		prims:=buildPrimitives(mask)
		for a:=0;a<len(prims);a++ {
			for b:=a+1;b<len(prims);b++ {
				d,x,y:=primitiveDistance(prims[a],prims[b])
				if d+1e-9<rules.MinSolderMaskSliverMM {
					findings=append(findings,Finding{ID:fmt.Sprintf("DRC-SOLDER-MASK-SLIVER-%s-%d-%d",mask.Name,prims[a].index,prims[b].index),Severity:"error",Rule:"PCB-MIN-SOLDER-MASK-SLIVER",Layer:mask.Name,Message:fmt.Sprintf("阻焊开窗之间的最小阻焊桥宽度 %.4f mm 小于规则要求 %.4f mm",d,rules.MinSolderMaskSliverMM),X:x,Y:y,ActualMM:d,RequiredMM:rules.MinSolderMaskSliverMM})
				}
			}
		}
	}
	return findings
}
