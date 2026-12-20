package drc

import (
	"fmt"
	"math"
	"strings"

	"pcb-exploder/internal/odb"
)

func platedSlotViaCoverageFindings(design *odb.OdbDesign) []Finding {
	if design==nil { return nil }
	copper:=negativePlaneCopperLayers(design)
	findings:=make([]Finding,0)
	for _,drill:=range design.Layers {
		if !strings.EqualFold(drill.Type,"DRILL") || strings.EqualFold(drill.AddType,"BACKDRILL") { continue }
		span,ok:=drillSpan(drill,copper)
		if !ok || len(span)<2 { continue }
		for fi,hole:=range drill.Features {
			if hole.Kind!="line" && hole.Kind!="arc" { continue }
			if normalizeDrillType(hole.DrillType)!="plated" { continue }
			x,y:=0.0,0.0
			if hole.X1!=nil { x=*hole.X1 }; if hole.Y1!=nil { y=*hole.Y1 }
			matched:=false
			for _,link:=range design.ViaLinks {
				if !strings.EqualFold(link.DrillLayer,drill.Name) || math.Hypot(link.X-x,link.Y-y)>0.02 { continue }
				layers:=map[string]bool{}
				for _,ref:=range link.Pads { layers[strings.ToLower(ref.LayerName)]=true }
				if len(layers)>=2 { matched=true }
				missingNet:=false
				for _,ref:=range link.Pads { if len(ref.NetNames)==0 && ref.NetName=="" { missingNet=true; break } }
				if missingNet {
					findings=append(findings,Finding{ID:fmt.Sprintf("DRC-PLATED-SLOT-NET-%s-%d",drill.Name,fi),Severity:"warning",Rule:"PCB-PLATED-SLOT-NET-ATTRIBUTION-INCOMPLETE",Layer:drill.Name,X:x,Y:y,Message:"镀铜槽孔已匹配多个铜层，但至少一个铜层几何缺少唯一显式网名；跨层网名短路检查不完整"})
				}
				break
			}
			if !matched {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-PLATED-SLOT-VIA-%s-%d",drill.Name,fi),Severity:"warning",Rule:"PCB-PLATED-SLOT-VIA-CONNECTIVITY-INCOMPLETE",Layer:drill.Name,X:x,Y:y,Message:"该镀铜槽孔尚未形成至少两个铜层的几何连接引用，跨层短路关系未被完整检查"})
			}
		}
	}
	return findings
}
