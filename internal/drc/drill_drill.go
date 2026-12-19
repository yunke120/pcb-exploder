package drc

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"pcb-exploder/internal/odb"
)

type drillHoleRecord struct {
	layer string
	index int
	x,y,diameter float64
	span map[string]bool
}

func drillDrillFindings(design *odb.OdbDesign,rules Rules) []Finding {
	copper:=make([]drillCopperLayer,0)
	for i:=range design.Layers {
		layer:=&design.Layers[i]
		if isCopperMatrixType(layer.Type) && layer.Row!=nil { copper=append(copper,drillCopperLayer{layer:layer,row:*layer.Row}) }
	}
	sort.Slice(copper,func(i,j int)bool{return copper[i].row<copper[j].row})
	holes:=make([]drillHoleRecord,0)
	findings:=make([]Finding,0)
	for _,layer:=range design.Layers {
		if !strings.EqualFold(layer.Type,"DRILL") { continue }
		if strings.EqualFold(layer.AddType,"BACKDRILL") {
			findings=append(findings,Finding{ID:"DRC-DRILL-DRILL-BACKDRILL-"+layer.Name,Severity:"warning",Rule:"PCB-BACKDRILL-CHECK-UNSUPPORTED",Layer:layer.Name,Message:"BACKDRILL 残桩长度尚未纳入钻孔间距模型"})
			continue
		}
		span,ok:=drillSpan(layer,copper)
		if !ok {
			findings=append(findings,Finding{ID:"DRC-DRILL-DRILL-SPAN-"+layer.Name,Severity:"warning",Rule:"PCB-DRILL-SPAN-UNSUPPORTED",Layer:layer.Name,Message:"无法确定钻孔跨层范围，跳过孔到孔间距检查"})
			continue
		}
		spanSet:=map[string]bool{}
		for _,cl:=range span { spanSet[strings.ToLower(cl.layer.Name)]=true }
		unsupportedSlotCount:=0
		for i,hole:=range layer.Features {
			if hole.Kind=="line" || hole.Kind=="arc" { unsupportedSlotCount++; continue }
			if hole.Kind!="pad" || hole.X==nil || hole.Y==nil { continue }
			if normalizeDrillType(hole.DrillType)=="" {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-DRILL-TYPE-%s-%d",layer.Name,i),Severity:"warning",Rule:"PCB-DRILL-TYPE-UNSUPPORTED",Layer:layer.Name,X:*hole.X,Y:*hole.Y,Message:"钻孔工具类型未知，跳过孔到孔间距检查"})
				continue
			}
			dia,valid:=symbolDiameter(layer.Symbols,hole.Symbol)
			if !valid { continue }
			holes=append(holes,drillHoleRecord{layer:layer.Name,index:i,x:*hole.X,y:*hole.Y,diameter:dia,span:spanSet})
		}
		if unsupportedSlotCount>0 {
			findings=append(findings,Finding{ID:"DRC-DRILL-DRILL-SLOTS-"+layer.Name,Severity:"warning",Rule:"PCB-DRILL-SLOT-UNSUPPORTED",Layer:layer.Name,Message:fmt.Sprintf("%d 条线槽/弧槽钻孔未参与孔到孔间距检查",unsupportedSlotCount)})
		}
	}
	sort.Slice(holes,func(i,j int)bool{ if holes[i].x==holes[j].x { return holes[i].y<holes[j].y }; return holes[i].x<holes[j].x })
	maxDiameter:=0.0
	for _,hole:=range holes { maxDiameter=math.Max(maxDiameter,hole.diameter) }
	for i:=0;i<len(holes);i++ {
		for j:=i+1;j<len(holes);j++ {
			a,b:=holes[i],holes[j]
			if b.x-a.x>(a.diameter+maxDiameter)/2+rules.MinDrillToDrillClearanceMM { break }
			if math.Hypot(a.x-b.x,a.y-b.y)<=0.02 { continue } // Same XY location is a stepped/multi-process hole.
			overlaps:=false
			for name:=range a.span { if b.span[name] { overlaps=true; break } }
			if !overlaps { continue }
			d:=math.Max(0,math.Hypot(a.x-b.x,a.y-b.y)-(a.diameter+b.diameter)/2)
			if d+1e-9<rules.MinDrillToDrillClearanceMM {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-DRILL-%s-%d-%s-%d",a.layer,a.index,b.layer,b.index),Severity:"error",Rule:"PCB-MIN-DRILL-TO-DRILL-CLEARANCE",Layer:a.layer,Message:fmt.Sprintf("钻孔 %s 与 %s 的边到边间距 %.4f mm 小于规则要求 %.4f mm",a.layer,b.layer,d,rules.MinDrillToDrillClearanceMM),X:(a.x+b.x)/2,Y:(a.y+b.y)/2,ActualMM:d,RequiredMM:rules.MinDrillToDrillClearanceMM})
			}
		}
	}
	return findings
}
