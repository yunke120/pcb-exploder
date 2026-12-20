package drc

import (
	"fmt"
	"math"
	"strings"

	"pcb-exploder/internal/odb"
)

func drillSlotAnnularRingFindings(design *odb.OdbDesign,rules Rules) []Finding {
	if design==nil || rules.MinAnnularRingMM<=0 { return nil }
	copper:=negativePlaneCopperLayers(design)
	findings:=make([]Finding,0)
	for _,drill:=range design.Layers {
		if !strings.EqualFold(drill.Type,"DRILL") || strings.EqualFold(drill.AddType,"BACKDRILL") { continue }
		span,ok:=drillSpan(drill,copper)
		if !ok { continue }
		prims:=map[int]primitive{}
		for _,p:=range buildPrimitives(&drill) { prims[p.index]=p }
		for fi,hole:=range drill.Features {
			if hole.Kind!="line" && hole.Kind!="arc" || normalizeDrillType(hole.DrillType)!="plated" { continue }
			slot,exists:=prims[fi]
			if !exists { findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-ANNULAR-GEOMETRY-%s-%d",drill.Name,fi),Severity:"warning",Rule:"PCB-ANNULAR-RING-SLOT-COVERAGE",Layer:drill.Name,Message:"槽孔几何无法解析，跳过局部孔环检查"}); continue }
			names:=drillHoleFeatureNetNames(design.EDAData,drill.Name,hole.SourceIndex)
			if len(names)!=1 {
				message:="镀铜槽孔未解析到唯一 FID H 网络，无法匹配同网络铜焊盘计算孔环"
				if len(names)>1 { message="镀铜槽孔被多个 FID H 网络归属，无法确定对应铜焊盘孔环" }
				findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-ANNULAR-NET-%s-%d",drill.Name,fi),Severity:"warning",Rule:"PCB-ANNULAR-RING-SLOT-COVERAGE",Layer:drill.Name,Message:message})
				continue
			}
			matched:=0
			for _,entry:=range span {
				layer:=entry.layer
				if strings.EqualFold(strings.TrimSpace(layer.Polarity),"NEGATIVE") {
					findings=append(findings,Finding{ID:"DRILL-SLOT-ANNULAR-NEGATIVE-"+drill.Name+"-"+layer.Name,Severity:"warning",Rule:"PCB-ANNULAR-RING-SLOT-COVERAGE",Layer:layer.Name,Message:"负极性铜区尚未建立槽孔局部孔环轮廓，跳过该层镀铜槽孔孔环检查"})
					continue
				}
				if hasNegativeFeature(layer) {
					findings=append(findings,Finding{ID:"DRILL-SLOT-ANNULAR-POLARITY-"+drill.Name+"-"+layer.Name,Severity:"warning",Rule:"PCB-ANNULAR-RING-SLOT-COVERAGE",Layer:layer.Name,Message:"铜层含负极性图元，尚未布尔合成，跳过槽孔孔环检查"})
					continue
				}
				if layer.Nets==nil { continue }
				for fiPad,pad:=range layer.Features {
					if pad.Kind!="pad" || strings.EqualFold(pad.Polarity,"N") || pad.X==nil || pad.Y==nil { continue }
					belongs:=false
					for _,netName:=range featureNetNames(layer,fiPad) { if netName==names[0] { belongs=true; break } }
					if !belongs { continue }
					if _,ok:=layer.Symbols[pad.Symbol]; !ok {
						findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-ANNULAR-SYMBOL-%s-%d-%s-%d",drill.Name,fi,layer.Name,fiPad),Severity:"warning",Rule:"PCB-ANNULAR-RING-SLOT-COVERAGE",Layer:layer.Name,Message:"同网络铜焊盘符号缺失，无法计算槽孔孔环"})
						continue
					}
					if !slotPadBoundsOverlap(slot,pad,layer.Symbols) { continue }
					ring,valid:=minimumSlotAnnularRingWidth(slot,pad,layer.Symbols)
					if !valid {
						findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-ANNULAR-GEOMETRY-%s-%d-%s-%d",drill.Name,fi,layer.Name,fiPad),Severity:"warning",Rule:"PCB-ANNULAR-RING-SLOT-COVERAGE",Layer:layer.Name,Message:"同网络铜焊盘轮廓无法生成，槽孔孔环未覆盖"})
						continue
					}
					matched++
					if ring+1e-9<rules.MinAnnularRingMM {
						findings=append(findings,Finding{ID:fmt.Sprintf("DRC-ANNULAR-SLOT-%s-%d-%s-%d",drill.Name,fi,layer.Name,fiPad),Severity:"error",Rule:"PCB-MIN-ANNULAR-RING",Layer:layer.Name,NetA:names[0],Message:fmt.Sprintf("镀铜槽孔最小孔环宽度 %.4f mm 小于规则要求 %.4f mm",ring,rules.MinAnnularRingMM),X:slot.x1,Y:slot.y1,ActualMM:ring,RequiredMM:rules.MinAnnularRingMM})
					}
				}
			}
			if matched==0 { findings=append(findings,Finding{ID:fmt.Sprintf("DRILL-SLOT-ANNULAR-PAD-%s-%d",drill.Name,fi),Severity:"warning",Rule:"PCB-ANNULAR-RING-SLOT-COVERAGE",Layer:drill.Name,Message:"跨层范围内未找到可唯一匹配 FID H 网络的铜焊盘，槽孔孔环未覆盖"}) }
		}
	}
	return findings
}

func minimumSlotAnnularRingWidth(slot primitive,pad odb.OdbFeature,symbols map[int]odb.OdbSymbol)(float64,bool) {
	if pad.X==nil || pad.Y==nil { return 0,false }
	sym,ok:=symbols[pad.Symbol]; if !ok || sym.Kind=="unknown" { return 0,false }
	contours:=padContourRings(odb.PadCopperContours(pad,sym))
	path:=primitivePath(slot)
	if len(contours)==0 || len(path)<2 { return 0,false }
	for i,p:=range path {
		if !polygonContains(contours,p[0],p[1]) { return 0,true }
		if i+1<len(path) {
			next:=path[i+1]
			mid:=[2]float64{(p[0]+next[0])/2,(p[1]+next[1])/2}
			if !polygonContains(contours,mid[0],mid[1]) { return 0,true }
		}
	}
	best:=math.Inf(1)
	for _,ring:=range contours {
		for i,a:=range ring {
			b:=ring[(i+1)%len(ring)]
			for j:=0;j+1<len(path);j++ {
				d,_,_:=segmentPairDistance(path[j],path[j+1],a,b)
				if d<best { best=d }
			}
		}
	}
	if math.IsInf(best,1) || math.IsNaN(best) { return 0,false }
	return math.Max(0,best-slot.r),true
}

func slotPadBoundsOverlap(slot primitive,pad odb.OdbFeature,symbols map[int]odb.OdbSymbol) bool {
	if pad.X==nil || pad.Y==nil { return false }
	sym,ok:=symbols[pad.Symbol]; if !ok || sym.Kind=="unknown" { return false }
	contours:=odb.PadCopperContours(pad,sym)
	path:=primitivePath(slot)
	if len(contours)==0 || len(path)==0 { return false }
	padMinX,padMinY,padMaxX,padMaxY:=math.Inf(1),math.Inf(1),math.Inf(-1),math.Inf(-1)
	for _,ring:=range contours { for _,p:=range ring {
		padMinX=math.Min(padMinX,p[0]); padMaxX=math.Max(padMaxX,p[0])
		padMinY=math.Min(padMinY,p[1]); padMaxY=math.Max(padMaxY,p[1])
	} }
	slotMinX,slotMinY,slotMaxX,slotMaxY:=math.Inf(1),math.Inf(1),math.Inf(-1),math.Inf(-1)
	for _,p:=range path {
		slotMinX=math.Min(slotMinX,p[0]-slot.r); slotMaxX=math.Max(slotMaxX,p[0]+slot.r)
		slotMinY=math.Min(slotMinY,p[1]-slot.r); slotMaxY=math.Max(slotMaxY,p[1]+slot.r)
	}
	if !(slotMaxX>=padMinX && padMaxX>=slotMinX && slotMaxY>=padMinY && padMaxY>=slotMinY) { return false }
	return slotPadFootprintRelated(slot,padContourRings(contours))
}

func slotPadFootprintRelated(slot primitive,contours [][][2]float64) bool {
	path:=primitivePath(slot)
	if len(path)<2 || len(contours)==0 { return false }
	for _,p:=range path { if polygonContains(contours,p[0],p[1]) { return true } }
	best:=math.Inf(1)
	for _,ring:=range contours {
		for i,a:=range ring {
			b:=ring[(i+1)%len(ring)]
			for j:=0;j+1<len(path);j++ {
				d,_,_:=segmentPairDistance(path[j],path[j+1],a,b)
				if d<best { best=d }
			}
		}
	}
	return best<=slot.r+1e-9
}
