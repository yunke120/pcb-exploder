package drc

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"pcb-exploder/internal/odb"
)

type drillCopperLayer struct {
	layer *odb.OdbLayer
	row int
}

func drillFindings(design *odb.OdbDesign, rules Rules) []Finding {
	copper := make([]drillCopperLayer,0)
	for i:=range design.Layers {
		layer:=&design.Layers[i]
		if !isCopperMatrixType(layer.Type) || layer.Row==nil { continue }
		copper=append(copper,drillCopperLayer{layer:layer,row:*layer.Row})
	}
	sort.Slice(copper,func(i,j int)bool{return copper[i].row<copper[j].row})
	findings:=make([]Finding,0)
	for _,drill:=range design.Layers {
		if !strings.EqualFold(drill.Type,"DRILL") { continue }
		if strings.EqualFold(drill.AddType,"BACKDRILL") {
			findings=append(findings,Finding{ID:"DRC-DRILL-BACKDRILL-"+drill.Name,Severity:"warning",Rule:"PCB-BACKDRILL-CHECK-UNSUPPORTED",Layer:drill.Name,Message:"BACKDRILL 已识别，但残桩长度与反钻深度规则尚未实现"})
			continue
		}
		span,ok:=drillSpan(drill,copper)
		if !ok {
			findings=append(findings,Finding{ID:"DRC-DRILL-SPAN-"+drill.Name,Severity:"warning",Rule:"PCB-DRILL-SPAN-UNSUPPORTED",Layer:drill.Name,Message:"无法根据 START_NAME/END_NAME 确定钻孔跨层范围，本层钻孔间距检查已跳过"})
			continue
		}
		unsupportedSlotCount:=0
		for holeIndex,hole:=range drill.Features {
			if hole.Kind=="line" || hole.Kind=="arc" { unsupportedSlotCount++; continue }
			if hole.Kind!="pad" || hole.X==nil || hole.Y==nil { continue }
			typ:=normalizeDrillType(hole.DrillType)
			if typ=="" {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-TYPE-%s-%d",drill.Name,holeIndex),Severity:"warning",Rule:"PCB-DRILL-TYPE-UNSUPPORTED",Layer:drill.Name,X:value(hole.X),Y:value(hole.Y),Message:"钻孔工具类型未知，无法判断是否需要镀铜孔环或非镀铜孔间距"})
				continue
			}
			drillDia,ok:=symbolDiameter(drill.Symbols,hole.Symbol)
			if !ok {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-SYMBOL-%s-%d",drill.Name,holeIndex),Severity:"warning",Rule:"PCB-DRILL-GEOMETRY-UNSUPPORTED",Layer:drill.Name,X:value(hole.X),Y:value(hole.Y),Message:"钻孔引用的符号缺失或直径无效"})
				continue
			}
			holeNets:=map[string]bool{}
				matchedPads:=map[string]map[int]bool{}
				matchedPadCount:=0
			if typ=="plated" {
				for _,name:=range drillHoleFeatureNetNames(design.EDAData,drill.Name,hole.SourceIndex) { holeNets[name]=true }
				for _,cl:=range span {
					if strings.EqualFold(strings.TrimSpace(cl.layer.Polarity),"NEGATIVE") { continue }
					for fi,pad:=range cl.layer.Features {
						if !isMatchingCopperPad(pad,hole) { continue }
						if matchedPads[strings.ToLower(cl.layer.Name)]==nil { matchedPads[strings.ToLower(cl.layer.Name)]=map[int]bool{} }
						matchedPads[strings.ToLower(cl.layer.Name)][fi]=true
						matchedPadCount++
						for _,name:=range featureNetNames(cl.layer,fi) { holeNets[name]=true }
						if rules.MinAnnularRingMM>0 {
							ring,found:=minimumAnnularRingWidth(pad,hole,cl.layer.Symbols,drillDia)
							if !found {
								findings=append(findings,Finding{ID:fmt.Sprintf("DRC-ANNULAR-SYMBOL-%s-%d-%s-%d",drill.Name,holeIndex,cl.layer.Name,fi),Severity:"warning",Rule:"PCB-ANNULAR-RING-GEOMETRY-UNSUPPORTED",Layer:cl.layer.Name,X:value(hole.X),Y:value(hole.Y),Message:"焊盘轮廓缺失或无效，无法计算真实最小孔环"})
								continue
							}
							if ring+1e-9<rules.MinAnnularRingMM {
								findings=append(findings,Finding{ID:fmt.Sprintf("DRC-ANNULAR-%s-%d-%s-%d",drill.Name,holeIndex,cl.layer.Name,fi),Severity:"error",Rule:"PCB-MIN-ANNULAR-RING",Layer:cl.layer.Name,NetA:firstSorted(holeNets),Message:fmt.Sprintf("镀铜孔环宽度 %.4f mm 小于规则要求 %.4f mm",ring,rules.MinAnnularRingMM),X:value(hole.X),Y:value(hole.Y),ActualMM:ring,RequiredMM:rules.MinAnnularRingMM})
							}
						}
					}
				}
				if rules.MinAnnularRingMM>0 && matchedPadCount==0 {
					findings=append(findings,Finding{ID:fmt.Sprintf("DRC-ANNULAR-COVERAGE-%s-%d",drill.Name,holeIndex),Severity:"warning",Rule:"PCB-ANNULAR-RING-COVERAGE",Layer:drill.Name,X:value(hole.X),Y:value(hole.Y),Message:"镀铜孔跨层范围内未找到同心正极性铜焊盘，无法计算孔环"})
				}
			}
			if typ=="plated" && len(holeNets)>1 {
				severity:="warning"
				if rules.CheckNetConflicts { severity="error" }
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-NET-CONFLICT-%s-%d",drill.Name,holeIndex),Severity:severity,Rule:"PCB-DRILL-NET-CONFLICT",Layer:drill.Name,NetA:firstSorted(holeNets),Message:"同一镀铜钻孔被多个 EDA FID H/铜焊盘网络归属，后续孔到铜判定跳过："+strings.Join(sortedKeys(holeNets),", "),X:value(hole.X),Y:value(hole.Y)})
			}
			if rules.MinDrillToCopperClearanceMM<=0 { continue }
			if typ=="plated" && len(holeNets)>1 { continue }
			if typ=="plated" && len(holeNets)==0 {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-NET-%s-%d",drill.Name,holeIndex),Severity:"warning",Rule:"PCB-DRILL-NET-UNRESOLVED",Layer:drill.Name,X:value(hole.X),Y:value(hole.Y),Message:"镀铜孔未能从跨层焊盘解析出网络，跳过其异网铜间距检查"})
				continue
			}
			for _,cl:=range span {
				layer:=cl.layer
				if strings.EqualFold(strings.TrimSpace(layer.Polarity),"NEGATIVE") {
					if !layer.CopperGeometryReconstructed {
						findings=append(findings,Finding{ID:"DRC-DRILL-NEGATIVE-"+drill.Name+"-"+layer.Name,Severity:"warning",Rule:"PCB-DRILL-CLEARANCE-COVERAGE",Layer:layer.Name,Message:"负极性层铜区未重建，无法执行钻孔到铜间距检查"})
						continue
					}
					for _,component:=range layer.CopperComponents {
						if typ=="plated" {
							if component.NetConflict || component.NetName=="" {
								findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-PTH-NEGATIVE-UNASSIGNED-%s-%d-%s-C%d",drill.Name,holeIndex,layer.Name,component.Index),Severity:"warning",Rule:"PCB-DRILL-CLEARANCE-COVERAGE",Layer:layer.Name,Message:"负极性铜区域未唯一归属 PLN 网络，镀铜孔异网间距未覆盖该区域"})
								continue
							}
							if holeNets[component.NetName] { continue }
						}
						contours:=componentToRings(component)
						d:=pointToCopperRingsDistance(*hole.X,*hole.Y,drillDia/2,contours)
						if d+1e-9<rules.MinDrillToCopperClearanceMM {
							message:=fmt.Sprintf("钻孔到负极性铜区间距 %.4f mm 小于规则要求 %.4f mm",d,rules.MinDrillToCopperClearanceMM)
							findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-CLEARANCE-%s-%d-%s-C%d",drill.Name,holeIndex,layer.Name,component.Index),Severity:"error",Rule:"PCB-MIN-DRILL-TO-COPPER-CLEARANCE",Layer:layer.Name,NetA:component.NetName,NetB:firstSorted(holeNets),Message:message,X:value(hole.X),Y:value(hole.Y),ActualMM:d,RequiredMM:rules.MinDrillToCopperClearanceMM})
						}
					}
					if typ=="plated" && len(holeNets)==0 {
						findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-PTH-NET-UNRESOLVED-%s-%d",drill.Name,holeIndex),Severity:"warning",Rule:"PCB-DRILL-CLEARANCE-COVERAGE",Layer:layer.Name,Message:"镀铜孔未解析到正极性焊盘网络，负极性层异网间距可能不完整"})
					}
					continue
				}
				if hasNegativeFeature(layer) {
					findings=append(findings,Finding{ID:"DRC-DRILL-POLARITY-"+drill.Name+"-"+layer.Name,Severity:"warning",Rule:"PCB-DRILL-CLEARANCE-COVERAGE",Layer:layer.Name,Message:"正极性铜层包含负极性图元，尚未执行布尔合成，钻孔间距检查已跳过"})
					continue
				}
				prims:=buildPrimitives(layer)
				unassignedSeen:=false
				for _,p:=range prims {
					if typ=="plated" {
						if matchedPads[strings.ToLower(layer.Name)][p.index] { continue }
						if p.net=="" { unassignedSeen=true; continue }
						if holeNets[p.net] { continue }
					}
				d,x,y:=pointToPrimitiveCopperDistance(*hole.X,*hole.Y,drillDia/2,p)
					if d+1e-9<rules.MinDrillToCopperClearanceMM {
						findings=append(findings,Finding{ID:fmt.Sprintf("DRC-DRILL-CLEARANCE-%s-%d-%s-%d",drill.Name,holeIndex,layer.Name,p.index),Severity:"error",Rule:"PCB-MIN-DRILL-TO-COPPER-CLEARANCE",Layer:layer.Name,NetA:p.net,Message:fmt.Sprintf("钻孔到铜间距 %.4f mm 小于规则要求 %.4f mm",d,rules.MinDrillToCopperClearanceMM),X:x,Y:y,ActualMM:d,RequiredMM:rules.MinDrillToCopperClearanceMM})
					}
				}
				if unassignedSeen {
					findings=append(findings,Finding{ID:"DRC-DRILL-UNASSIGNED-"+drill.Name+"-"+layer.Name,Severity:"warning",Rule:"PCB-DRILL-CLEARANCE-COVERAGE",Layer:layer.Name,Message:"存在未能归属网络的铜图元，镀铜孔异网间距检查未覆盖这些图元"})
				}
			}
		}
		if unsupportedSlotCount>0 {
			findings=append(findings,Finding{ID:"DRC-DRILL-SLOTS-"+drill.Name,Severity:"warning",Rule:"PCB-DRILL-SLOT-UNSUPPORTED",Layer:drill.Name,Message:fmt.Sprintf("%d 条线槽/弧槽未参与孔环宽度检查；若启用钻孔到铜间距规则，将由独立槽孔几何检查",unsupportedSlotCount)})
		}
	}
	return findings
}

func isCopperMatrixType(t string) bool {
	switch strings.ToUpper(strings.TrimSpace(t)) { case "SIGNAL","POWER_GROUND","MIXED","PLANE": return true }
	return false
}

func drillSpan(drill odb.OdbLayer,copper []drillCopperLayer) ([]drillCopperLayer,bool) {
	if len(copper)==0 { return nil,false }
	rows:=map[string]int{}
	for _,cl:=range copper { rows[strings.ToLower(cl.layer.Name)]=cl.row }
	start,end:=drill.StartName,drill.EndName
	if start=="" { start=copper[0].layer.Name }
	if end=="" { end=copper[len(copper)-1].layer.Name }
	r1,ok1:=rows[strings.ToLower(start)]; r2,ok2:=rows[strings.ToLower(end)]
	if !ok1 || !ok2 { return nil,false }
	lo,hi:=r1,r2; if lo>hi { lo,hi=hi,lo }
	out:=make([]drillCopperLayer,0)
	for _,cl:=range copper { if cl.row>=lo && cl.row<=hi { out=append(out,cl) } }
	return out,len(out)>0
}

func normalizeDrillType(t string) string {
	s:=strings.ToLower(strings.TrimSpace(t))
	s=strings.ReplaceAll(strings.ReplaceAll(s,"_",""),"-","")
	switch s { case "plated","via","pth": return "plated"; case "nonplated","unplated","npth","nonplatedhole": return "nonplated" }
	return ""
}

func symbolDiameter(symbols map[int]odb.OdbSymbol,index int) (float64,bool) {
	s,ok:=symbols[index]; if !ok { return 0,false }
	d:=math.Min(s.W,s.H)
	if s.D!=nil && *s.D>0 { d=*s.D }
	return d,d>0 && !math.IsNaN(d) && !math.IsInf(d,0)
}

func isMatchingCopperPad(pad,hole odb.OdbFeature) bool {
	return pad.Kind=="pad" && !strings.EqualFold(pad.Polarity,"N") && pad.X!=nil && pad.Y!=nil && hole.X!=nil && hole.Y!=nil && math.Hypot(*pad.X-*hole.X,*pad.Y-*hole.Y)<=0.02
}

func featureNetNames(layer *odb.OdbLayer,index int) []string {
	if layer.Nets==nil { return nil }
	out:=make([]string,0)
	seen:=map[string]bool{}
	for _,net:=range *layer.Nets {
		contains:=false
		for _,idx:=range net.PrimitiveIdxs { if idx==index { contains=true; break } }
		if !contains { continue }
		candidates:=[]string{}
		if net.Conflict { candidates=net.ConflictNetNames } else if net.Explicit { candidates=[]string{net.Name} }
		for _,name:=range candidates { if name!="" && !seen[name] { seen[name]=true; out=append(out,name) } }
	}
	return out
}

func firstSorted(names map[string]bool) string {
	items:=make([]string,0,len(names)); for name:=range names { items=append(items,name) }; sort.Strings(items)
	if len(items)>0 { return items[0] }; return ""
}

func pointToPrimitiveCopperDistance(x,y,drillRadius float64,p primitive) (float64,float64,float64) {
	if p.kind=="line" || p.kind=="arc" {
		path:=primitivePath(p); best:=math.Inf(1); var bx,by float64
		point:=[2]float64{x,y}
		for i:=0;i+1<len(path);i++ { d,px,py:=segmentPairDistance(point,point,path[i],path[i+1]); if d<best { best,bx,by=d,px,py } }
		return math.Max(0,best-p.r-drillRadius),bx,by
	}
	d:=pointToCopperRingsDistance(x,y,drillRadius,p.contours)
	return d,x,y
}

func pointToCopperRingsDistance(x,y,drillRadius float64,rings [][][2]float64) float64 {
	if polygonContains(rings,x,y) { return 0 }
	best:=math.Inf(1); point:=[2]float64{x,y}
	for _,ring:=range rings { for i,a:=range ring {
		b:=ring[(i+1)%len(ring)]
		d,_,_:=segmentPairDistance(point,point,a,b)
		if d<best { best=d }
	} }
	if math.IsInf(best,1) { return math.Inf(1) }
	return math.Max(0,best-drillRadius)
}

func componentToRings(component odb.OdbCopperComponent) [][][2]float64 {
	out:=make([][][2]float64,0,len(component.Contours))
	for _,c:=range component.Contours {
		ring:=make([][2]float64,0,len(c.Points))
		for _,p:=range c.Points { if len(p)>=2 { ring=append(ring,[2]float64{p[0],p[1]}) } }
		if len(ring)>=3 { out=append(out,ring) }
	}
	return out
}

func hasNegativeFeature(layer *odb.OdbLayer) bool {
	for _,f:=range layer.Features { if strings.EqualFold(strings.TrimSpace(f.Polarity),"N") { return true } }
	return false
}

func value(p *float64) float64 { if p==nil { return 0 }; return *p }

func drillHoleFeatureNetNames(data *odb.EDAData,layerName string,sourceIndex int) []string {
	if data==nil || sourceIndex<0 { return nil }
	assignments:=data.FeatureAssignments(layerName,"H")
	seen:=map[string]bool{}
	for _,assignment:=range assignments[sourceIndex] {
		if !strings.EqualFold(assignment.FeatureType,"H") || assignment.NetName=="" { continue }
		seen[assignment.NetName]=true
	}
	return sortedKeys(seen)
}

func sortedKeys(values map[string]bool) []string {
	keys:=make([]string,0,len(values))
	for key:=range values { keys=append(keys,key) }
	sort.Strings(keys)
	return keys
}


// minimumAnnularRingWidth computes the minimum radial copper ligament from the
// drill boundary to the actual pad outline. It handles rectangles, capsules,
// octagons, rotated pads and donut apertures; a bore centered in a pad void has
// zero annular ring. Polygonized curves are conservative approximations.
func minimumAnnularRingWidth(pad,hole odb.OdbFeature,symbols map[int]odb.OdbSymbol,drillDiameter float64)(float64,bool) {
	if hole.X==nil || hole.Y==nil || drillDiameter<=0 { return 0,false }
	sym,ok:=symbols[pad.Symbol]
	if !ok { return 0,false }
	contours:=odb.PadCopperContours(pad,sym)
	if len(contours)==0 { return 0,false }
	inside:=false
	best:=math.Inf(1)
	point:=[2]float64{*hole.X,*hole.Y}
	for _,ring:=range contours {
		if len(ring)<3 { continue }
		if pointInPolygon(ring,*hole.X,*hole.Y) { inside=!inside }
		for i,a:=range ring {
			b:=ring[(i+1)%len(ring)]
			d,_,_:=segmentPairDistance(point,point,a,b)
			if d<best { best=d }
		}
	}
	if math.IsInf(best,1) { return 0,false }
	if !inside { return 0,true }
	return math.Max(0,best-drillDiameter/2),true
}
