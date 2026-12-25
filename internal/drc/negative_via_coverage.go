package drc

import (
	"fmt"
	"sort"
	"strings"

	"pcb-exploder/internal/odb"
)

// negativePlaneViaCoverageFindings makes an explicit coverage gap visible:
// warn only when a plated via spans a negative layer whose copper geometry or net ownership is incomplete.
func negativePlaneViaCoverageFindings(design *odb.OdbDesign) []Finding {
	if design==nil { return nil }
	findings:=make([]Finding,0)
	for li:=range design.Layers {
		plane:=&design.Layers[li]
		if !strings.EqualFold(strings.TrimSpace(plane.Polarity),"NEGATIVE") || !isCopperMatrixType(plane.Type) { continue }
		covered:=false
		for _,drill:=range design.Layers {
			if !strings.EqualFold(drill.Type,"DRILL") || strings.EqualFold(drill.AddType,"BACKDRILL") { continue }
			span,ok:=drillSpan(drill,negativePlaneCopperLayers(design))
			if !ok { continue }
			spansPlane:=false
			for _,entry:=range span { if strings.EqualFold(entry.layer.Name,plane.Name) { spansPlane=true; break } }
			if !spansPlane { continue }
			for _,hole:=range drill.Features {
				if hole.Kind=="pad" && hole.X!=nil && hole.Y!=nil && (normalizeDrillType(hole.DrillType)=="plated" || normalizeDrillType(hole.DrillType)=="via") {
					covered=true; break
				}
			}
			if covered { break }
		}
		if covered {
			incomplete:=!plane.CopperGeometryReconstructed
			for _,component:=range plane.CopperComponents {
				if component.NetName=="" || component.NetConflict { incomplete=true; break }
			}
			if incomplete {
				findings=append(findings,Finding{ID:"DRC-NEGATIVE-PLANE-VIA-"+plane.Name,Severity:"warning",Rule:"PCB-NEGATIVE-PLANE-VIA-CONNECTIVITY-PARTIAL",Layer:plane.Name,Message:fmt.Sprintf("检测到镀铜钻孔跨越负极性层 %s；该层铜几何未重建或存在未唯一归属 PLN 网络的铜连通区域，相关负片区域未完整纳入 Via 桶壁接触与跨层短路判定",plane.Name)})
			}
		}
	}
	return findings
}

func negativePlaneCopperLayers(design *odb.OdbDesign) []drillCopperLayer {
	out:=make([]drillCopperLayer,0)
	for i:=range design.Layers {
		layer:=&design.Layers[i]
		if isCopperMatrixType(layer.Type) && layer.Row!=nil { out=append(out,drillCopperLayer{layer:layer,row:*layer.Row}) }
	}
	sort.Slice(out,func(i,j int)bool{return out[i].row<out[j].row})
	return out
}
