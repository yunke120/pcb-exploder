package drc

import (
	"fmt"
	"math"
	"strings"

	"pcb-exploder/internal/odb"
)

func platedViaConnectivityCoverageFindings(design *odb.OdbDesign) []Finding {
	if design==nil { return nil }
	copper:=negativePlaneCopperLayers(design)
	findings:=make([]Finding,0)
	for _,drill:=range design.Layers {
		if !strings.EqualFold(drill.Type,"DRILL") || strings.EqualFold(drill.AddType,"BACKDRILL") { continue }
		span,ok:=drillSpan(drill,copper)
		if !ok || len(span)<2 { continue }
		for fi,hole:=range drill.Features {
			if hole.Kind!="pad" || hole.X==nil || hole.Y==nil { continue }
			if normalizeDrillType(hole.DrillType)!="plated" { continue }
			matched:=false
			for _,link:=range design.ViaLinks {
				if !strings.EqualFold(link.DrillLayer,drill.Name) || math.Hypot(link.X-*hole.X,link.Y-*hole.Y)>0.02 { continue }
				layers:=map[string]bool{}
				for _,pad:=range link.Pads { layers[strings.ToLower(pad.LayerName)]=true }
				if len(layers)>=2 { matched=true; break }
			}
			if !matched {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-VIA-CONNECTIVITY-%s-%d",drill.Name,fi),Severity:"warning",Rule:"PCB-VIA-CONNECTIVITY-INCOMPLETE",Layer:drill.Name,X:*hole.X,Y:*hole.Y,Message:"镀铜钻孔跨越多个铜层，但未建立至少两个铜层的几何连接引用；该 Via 的跨层短路关系未被完整检查"})
				continue
			}
			for _,link:=range design.ViaLinks {
				if !strings.EqualFold(link.DrillLayer,drill.Name) || math.Hypot(link.X-*hole.X,link.Y-*hole.Y)>0.02 { continue }
				missingNet:=false
				for _,ref:=range link.Pads { if len(ref.NetNames)==0 && ref.NetName=="" { missingNet=true; break } }
				if missingNet {
					findings=append(findings,Finding{ID:fmt.Sprintf("DRC-VIA-NET-ATTRIBUTION-%s-%d",drill.Name,fi),Severity:"warning",Rule:"PCB-VIA-NET-ATTRIBUTION-INCOMPLETE",Layer:drill.Name,X:*hole.X,Y:*hole.Y,Message:"Via 已匹配多个铜层连接区域，但至少一个区域缺少唯一显式网名；FID H 标签不能替代各铜层的独立网名归属，跨层网名短路检查不完整"})
				}
				break
			}
		}
	}
	return findings
}
