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
	minX,maxX float64
	shape primitive
	isPad bool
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
		primitiveByIndex:=map[int]primitive{}
		for _,p:=range buildPrimitives(&layer) { primitiveByIndex[p.index]=p }
		for i,hole:=range layer.Features {
			if hole.Kind!="pad" && hole.Kind!="line" && hole.Kind!="arc" { continue }
			if normalizeDrillType(hole.DrillType)=="" {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-DRILL-TYPE-%s-%d",layer.Name,i),Severity:"warning",Rule:"PCB-DRILL-TYPE-UNSUPPORTED",Layer:layer.Name,X:value(hole.X),Y:value(hole.Y),Message:"钻孔工具类型未知，跳过孔到孔间距检查"})
				continue
			}
			shape,valid:=primitiveByIndex[i]
			if !valid {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-DRILL-GEOMETRY-%s-%d",layer.Name,i),Severity:"warning",Rule:"PCB-DRILL-GEOMETRY-UNSUPPORTED",Layer:layer.Name,Message:"钻孔或槽孔几何无法解析，跳过孔到孔间距检查"})
				continue
			}
			isPad:=hole.Kind=="pad"
			x,y:=shape.x1,shape.y1
			diameter:=2*shape.r
			if isPad {
				if hole.X==nil || hole.Y==nil { continue }
				x,y=*hole.X,*hole.Y
				if dia,valid:=symbolDiameter(layer.Symbols,hole.Symbol); valid { diameter=dia } else { continue }
			} else {
				path:=primitivePath(shape)
				if len(path)>0 { x=(path[0][0]+path[len(path)-1][0])/2; y=(path[0][1]+path[len(path)-1][1])/2 }
			}
			minX,maxX:=primitiveXBounds(shape)
			holes=append(holes,drillHoleRecord{layer:layer.Name,index:i,x:x,y:y,diameter:diameter,minX:minX,maxX:maxX,shape:shape,isPad:isPad,span:spanSet})
		}
	}
	sort.Slice(holes,func(i,j int)bool{ if holes[i].minX==holes[j].minX { return holes[i].y<holes[j].y }; return holes[i].minX<holes[j].minX })
	for i:=0;i<len(holes);i++ {
		for j:=i+1;j<len(holes);j++ {
			a,b:=holes[i],holes[j]
			if b.minX-a.maxX>rules.MinDrillToDrillClearanceMM { break }
			if a.isPad && b.isPad && math.Hypot(a.x-b.x,a.y-b.y)<=0.02 { continue } // Same XY location is a stepped/multi-process hole.
			overlaps:=false
			for name:=range a.span { if b.span[name] { overlaps=true; break } }
			if !overlaps { continue }
			var gap,x,y float64
			if a.isPad && b.isPad {
				gap=math.Max(0,math.Hypot(a.x-b.x,a.y-b.y)-(a.diameter+b.diameter)/2)
				x,y=(a.x+b.x)/2,(a.y+b.y)/2
			} else {
				gap,x,y=primitiveDistance(a.shape,b.shape)
			}
			if gap+1e-9<rules.MinDrillToDrillClearanceMM {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-DRILL-%s-%d-%s-%d",a.layer,a.index,b.layer,b.index),Severity:"error",Rule:"PCB-MIN-DRILL-TO-DRILL-CLEARANCE",Layer:a.layer,Message:fmt.Sprintf("钻孔/槽孔 %s 与 %s 的边到边间距 %.4f mm 小于规则要求 %.4f mm",a.layer,b.layer,gap,rules.MinDrillToDrillClearanceMM),X:x,Y:y,ActualMM:gap,RequiredMM:rules.MinDrillToDrillClearanceMM})
			}
		}
	}
	return findings
}

func primitiveXBounds(p primitive)(float64,float64) {
	minX,maxX:=math.Inf(1),math.Inf(-1)
	if len(p.contours)>0 {
		for _,ring:=range p.contours { for _,point:=range ring { minX=math.Min(minX,point[0]); maxX=math.Max(maxX,point[0]) } }
	} else {
		for _,point:=range primitivePath(p) { minX=math.Min(minX,point[0]-p.r); maxX=math.Max(maxX,point[0]+p.r) }
	}
	return minX,maxX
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
