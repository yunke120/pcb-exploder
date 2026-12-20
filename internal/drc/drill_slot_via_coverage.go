package drc

import (
	"fmt"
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
			findings=append(findings,Finding{ID:fmt.Sprintf("DRC-PLATED-SLOT-VIA-%s-%d",drill.Name,fi),Severity:"warning",Rule:"PCB-PLATED-SLOT-VIA-CONNECTIVITY-UNSUPPORTED",Layer:drill.Name,Message:"该镀铜槽孔跨越多个铜层，槽孔几何间距/孔环已检查，但尚未加入 board-level Via 连接与跨层短路图"})
		}
	}
	return findings
}
