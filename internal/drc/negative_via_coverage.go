package drc

import (
	"fmt"
	"sort"
	"strings"

	"pcb-exploder/internal/odb"
)

// negativePlaneViaCoverageFindings makes an explicit coverage gap visible:
// current board-level viaLinks are derived from positive-layer pads only.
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
			findings=append(findings,Finding{ID:"DRC-NEGATIVE-PLANE-VIA-"+plane.Name,Severity:"warning",Rule:"PCB-NEGATIVE-PLANE-VIA-CONNECTIVITY-UNSUPPORTED",Layer:plane.Name,Message:fmt.Sprintf("检测到镀铜钻孔跨越负极性层 %s；当前跨层 viaLinks/短路图使用正极性焊盘及 EDA FID H 网络标签，仅将与钻孔桶壁接触且已解析网络的 PLN 负片铜连通区域纳入跨层连通判定；未归属区域仍不作通过判定，因此该层不能据此判定跨层无短路",plane.Name)})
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
