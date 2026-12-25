package drc

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"pcb-exploder/internal/odb"
)

// backdrillFindings validates ODB++ backdrill intent using matrix spans and
// layer attributes. It does not invent a residual stub length: that requires
// physical stackup thickness and manufacturing process data.
func backdrillFindings(design *odb.OdbDesign) []Finding {
	if design==nil { return nil }
	copper:=negativePlaneCopperLayers(design)
	rows:=map[string]int{}
	for _,entry:=range copper { rows[strings.ToLower(entry.layer.Name)]=entry.row }
	findings:=make([]Finding,0)
	for _,back:=range design.Layers {
		if !strings.EqualFold(back.Type,"DRILL") || !strings.EqualFold(strings.TrimSpace(back.AddType),"BACKDRILL") { continue }
		span,spanOK:=drillSpan(back,copper)
		if !spanOK {
			findings=append(findings,Finding{ID:"DRC-BACKDRILL-SPAN-"+back.Name,Severity:"warning",Rule:"PCB-BACKDRILL-SPAN-UNSUPPORTED",Layer:back.Name,Message:"BACKDRILL 的 START_NAME/END_NAME 无法映射到有效铜层，无法验证背钻范围"})
			continue
		}
		stop:=strings.TrimSpace(back.Attributes[".backdrill_penetrate_stop_layer"])
		stopRow,stopExists:=rows[strings.ToLower(stop)]
		if stop=="" || !stopExists {
			findings=append(findings,Finding{ID:"DRC-BACKDRILL-STOP-"+back.Name,Severity:"warning",Rule:"PCB-BACKDRILL-STOP-LAYER-MISSING",Layer:back.Name,Message:"缺少有效的 .backdrill_penetrate_stop_layer，无法验证背钻是否避开禁止穿透层"})
		} else {
			lo,hi:=span[0].row,span[len(span)-1].row
			if stopRow<lo || stopRow>hi {
				findings=append(findings,Finding{ID:"DRC-BACKDRILL-STOP-SPAN-"+back.Name,Severity:"warning",Rule:"PCB-BACKDRILL-STOP-LAYER-OUTSIDE-SPAN",Layer:back.Name,Message:fmt.Sprintf("禁止穿透层 %s 不在背钻 START_NAME/END_NAME 跨层范围内",stop)})
				stopExists=false
			}
		}
		direction:=strings.ToLower(strings.TrimSpace(back.Attributes[".drill_layer_direction"]))
		if direction=="" { direction="top2bottom" }
		if direction!="top2bottom" && direction!="bottom2top" {
			findings=append(findings,Finding{ID:"DRC-BACKDRILL-DIRECTION-"+back.Name,Severity:"warning",Rule:"PCB-BACKDRILL-DIRECTION-UNSUPPORTED",Layer:back.Name,Message:"背钻方向属性无效；仅支持 top2bottom/bottom2top，无法确定实际钻入侧"})
		}
		if depthText:=strings.TrimSpace(back.Attributes[".backdrill_max_depth"]); depthText!="" {
			depth,err:=strconv.ParseFloat(depthText,64)
			if err!=nil || math.IsNaN(depth) || math.IsInf(depth,0) || depth<0 {
				findings=append(findings,Finding{ID:"DRC-BACKDRILL-DEPTH-"+back.Name,Severity:"warning",Rule:"PCB-BACKDRILL-DEPTH-INVALID",Layer:back.Name,Message:"背钻最大深度属性不是有效的非负数值"})
			}
		}
		matchedCount:=0
		for fi,hole:=range back.Features {
			if hole.Kind!="pad" || hole.X==nil || hole.Y==nil {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-BACKDRILL-GEOMETRY-%s-%d",back.Name,fi),Severity:"warning",Rule:"PCB-BACKDRILL-GEOMETRY-UNSUPPORTED",Layer:back.Name,Message:"当前背钻与原始镀铜孔的自动配对仅覆盖圆形钻孔图元"})
				continue
			}
			matched:=false
			for _,primary:=range design.Layers {
				if !strings.EqualFold(primary.Type,"DRILL") || strings.EqualFold(strings.TrimSpace(primary.AddType),"BACKDRILL") { continue }
				for _,via:=range primary.Features {
					if via.Kind!="pad" || via.X==nil || via.Y==nil || normalizeDrillType(via.DrillType)!="plated" { continue }
					if math.Hypot(*via.X-*hole.X,*via.Y-*hole.Y)<=0.02 { matched=true; break }
				}
				if matched { break }
			}
			if !matched {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-BACKDRILL-VIA-%s-%d",back.Name,fi),Severity:"warning",Rule:"PCB-BACKDRILL-PRIMARY-VIA-NOT-FOUND",Layer:back.Name,X:*hole.X,Y:*hole.Y,Message:"未找到同坐标的原始镀铜 Via，无法确认该背钻对应的残桩对象"})
				continue
			}
			matchedCount++
			if stopExists && (direction=="top2bottom" || direction=="bottom2top") {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-BACKDRILL-STUB-%s-%d",back.Name,fi),Severity:"warning",Rule:"PCB-BACKDRILL-RESIDUAL-STUB-UNVERIFIED",Layer:back.Name,X:*hole.X,Y:*hole.Y,Message:fmt.Sprintf("已匹配原始镀铜 Via，禁止穿透层为 %s；当前 ODB++ 数据不足以可靠计算实际残桩长度，仍需叠层厚度、钻尖角度、深度公差及制造商实测数据",stop)})
			}
		}
		if matchedCount==0 && len(back.Features)==0 {
			findings=append(findings,Finding{ID:"DRC-BACKDRILL-NO-FEATURES-"+back.Name,Severity:"warning",Rule:"PCB-BACKDRILL-GEOMETRY-EMPTY",Layer:back.Name,Message:"背钻层没有可用于配对原始镀铜 Via 的钻孔图元"})
		}
	}
	return findings
}
