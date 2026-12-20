package drc

import (
	"fmt"
	"strings"

	"pcb-exploder/internal/odb"
)

// drillSlotClearanceFindings checks straight and curved drill slots using their
// actual centerline and tool radius. Annular-ring geometry for plated slots is
// still a separate unsupported check.
func drillSlotClearanceFindings(design *odb.OdbDesign,rules Rules) []Finding {
	if design==nil || rules.MinDrillToCopperClearanceMM<=0 { return nil }
	copper:=negativePlaneCopperLayers(design)
	findings:=make([]Finding,0)
	for _,drill:=range design.Layers {
		if !strings.EqualFold(drill.Type,"DRILL") || strings.EqualFold(drill.AddType,"BACKDRILL") { continue }
		span,ok:=drillSpan(drill,copper)
		if !ok { continue }
		primsByIndex:=map[int]primitive{}
		for _,p:=range buildPrimitives(&drill) { primsByIndex[p.index]=p }
		for fi,hole:=range drill.Features {
			if hole.Kind!="line" && hole.Kind!="arc" { continue }
			typ:=normalizeDrillType(hole.DrillType)
			if typ=="" {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-TYPE-%s-%d",drill.Name,fi),Severity:"warning",Rule:"PCB-DRILL-SLOT-TYPE-UNSUPPORTED",Layer:drill.Name,Message:"线槽/弧槽的钻孔工具类型未知，无法执行槽孔到铜间距检查"})
				continue
			}
			slot,exists:=primsByIndex[fi]
			if !exists {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-GEOMETRY-%s-%d",drill.Name,fi),Severity:"warning",Rule:"PCB-DRILL-SLOT-GEOMETRY-UNSUPPORTED",Layer:drill.Name,Message:"线槽/弧槽中心线或刀具直径无效，无法执行槽孔到铜间距检查"})
				continue
			}
			holeNets:=map[string]bool{}
			if typ=="plated" {
				for _,name:=range drillHoleFeatureNetNames(design.EDAData,drill.Name,hole.SourceIndex) { holeNets[name]=true }
				if len(holeNets)==0 {
					findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-NET-%s-%d",drill.Name,fi),Severity:"warning",Rule:"PCB-DRILL-SLOT-NET-UNRESOLVED",Layer:drill.Name,Message:"镀铜线槽/弧槽未解析到 FID H 网络，跳过异网铜间距检查"})
					continue
				}
				if len(holeNets)>1 {
					severity:="warning"; if rules.CheckNetConflicts { severity="error" }
					findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-NET-CONFLICT-%s-%d",drill.Name,fi),Severity:severity,Rule:"PCB-DRILL-NET-CONFLICT",Layer:drill.Name,NetA:firstSorted(holeNets),Message:"同一镀铜槽孔被多个 EDA FID H 网络归属，异网间距检查跳过："+strings.Join(sortedKeys(holeNets),", "),X:slot.x1,Y:slot.y1})
					continue
				}
				if rules.MinAnnularRingMM>0 {
					findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-ANNULAR-%s-%d",drill.Name,fi),Severity:"warning",Rule:"PCB-ANNULAR-RING-SLOT-UNSUPPORTED",Layer:drill.Name,Message:"已解析槽孔几何，但镀铜槽孔的局部孔环宽度尚未实现"})
				}
			}
			for _,entry:=range span {
				layer:=entry.layer
				if strings.EqualFold(strings.TrimSpace(layer.Polarity),"NEGATIVE") {
					if !layer.CopperGeometryReconstructed {
						findings=append(findings,Finding{ID:"DRILL-SLOT-NEGATIVE-"+drill.Name+"-"+layer.Name,Severity:"warning",Rule:"PCB-DRILL-SLOT-CLEARANCE-COVERAGE",Layer:layer.Name,Message:"负极性层铜区未重建，槽孔到铜间距检查跳过"})
						continue
					}
					for _,component:=range layer.CopperComponents {
						if typ=="plated" {
							if component.NetConflict || component.NetName=="" {
								findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-NEGATIVE-UNASSIGNED-%s-%d-%s-C%d",drill.Name,fi,layer.Name,component.Index),Severity:"warning",Rule:"PCB-DRILL-SLOT-CLEARANCE-COVERAGE",Layer:layer.Name,Message:"负极性铜区域未唯一归属 PLN 网络，镀铜槽孔异网间距未覆盖该区域"})
								continue
							}
							if holeNets[component.NetName] { continue }
						}
						copperPrimitive:=primitive{kind:"surface",contours:componentToRings(component)}
						d,x,y:=primitiveDistance(slot,copperPrimitive)
						if d+1e-9<rules.MinDrillToCopperClearanceMM {
							findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-CLEARANCE-%s-%d-%s-C%d",drill.Name,fi,layer.Name,component.Index),Severity:"error",Rule:"PCB-MIN-DRILL-TO-COPPER-CLEARANCE",Layer:layer.Name,NetA:component.NetName,NetB:firstSorted(holeNets),Message:fmt.Sprintf("槽孔到负极性铜区间距 %.4f mm 小于规则要求 %.4f mm",d,rules.MinDrillToCopperClearanceMM),X:x,Y:y,ActualMM:d,RequiredMM:rules.MinDrillToCopperClearanceMM})
						}
					}
					continue
				}
				if hasNegativeFeature(layer) {
					findings=append(findings,Finding{ID:"DRILL-SLOT-POLARITY-"+drill.Name+"-"+layer.Name,Severity:"warning",Rule:"PCB-DRILL-SLOT-CLEARANCE-COVERAGE",Layer:layer.Name,Message:"正极性铜层含负极性图元，尚未布尔合成，槽孔间距检查跳过"})
					continue
				}
				unassigned:=false
				for _,p:=range buildPrimitives(layer) {
					if typ=="plated" {
						if p.net=="" { unassigned=true; continue }
						if holeNets[p.net] { continue }
					}
					d,x,y:=primitiveDistance(slot,p)
					if d+1e-9<rules.MinDrillToCopperClearanceMM {
						findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-CLEARANCE-%s-%d-%s-%d",drill.Name,fi,layer.Name,p.index),Severity:"error",Rule:"PCB-MIN-DRILL-TO-COPPER-CLEARANCE",Layer:layer.Name,NetA:p.net,NetB:firstSorted(holeNets),Message:fmt.Sprintf("槽孔到铜间距 %.4f mm 小于规则要求 %.4f mm",d,rules.MinDrillToCopperClearanceMM),X:x,Y:y,ActualMM:d,RequiredMM:rules.MinDrillToCopperClearanceMM})
					}
				}
				if unassigned { findings=append(findings,Finding{ID:"DRILL-SLOT-UNASSIGNED-"+drill.Name+"-"+layer.Name,Severity:"warning",Rule:"PCB-DRILL-SLOT-CLEARANCE-COVERAGE",Layer:layer.Name,Message:"存在未归属网络的铜图元，镀铜槽孔异网间距未覆盖这些图元"}) }
			}
		}
	}
	return findings
}
