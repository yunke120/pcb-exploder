package drc

import (
	"fmt"
	"math"

	"pcb-exploder/internal/odb"
)

func negativeLayerNetCoverage(layer *odb.OdbLayer)(int,int) {
	if layer==nil { return 0,0 }
	assigned:=0
	for _,component:=range layer.CopperComponents { if component.NetName!="" || component.NetConflict { assigned++ } }
	return assigned,len(layer.CopperComponents)
}

func negativeLayerNetFindings(layer *odb.OdbLayer,rules Rules) []Finding {
	if layer==nil { return nil }
	findings:=make([]Finding,0)
	if rules.CheckNetConflicts {
		for _,component:=range layer.CopperComponents {
			if component.NetConflict {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-NET-CONFLICT-%s-C%d",layer.Name,component.Index),Severity:"error",Rule:"ODB-COPPER-NET-CONFLICT",Layer:layer.Name,Message:"同一负极性铜连通区域被多个 PLN 子网归属："+join(component.NetNames)})
			}
		}
	}
	for i:=0;i<len(layer.CopperComponents);i++ {
		a:=layer.CopperComponents[i]
		if a.NetName=="" || a.NetConflict { continue }
		for j:=i+1;j<len(layer.CopperComponents);j++ {
			b:=layer.CopperComponents[j]
			if b.NetName=="" || b.NetConflict || a.NetName==b.NetName { continue }
			required:=clearanceRequirement(a.NetName,b.NetName,rules)
			creepage:=creepageRequirement(a.NetName,b.NetName,rules)
			threshold:=math.Max(required,creepage)
			if threshold<=0 { continue }
			d,x,y:=contourSetBoundaryDistance(componentToRings(a),componentToRings(b))
			if required>0 && d+1e-9<required {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-CLEARANCE-%s-C%d-C%d",layer.Name,a.Index,b.Index),Severity:"error",Rule:clearanceRuleName(a.NetName,b.NetName,rules),Layer:layer.Name,NetA:a.NetName,NetB:b.NetName,NetClassA:netClassName(a.NetName,rules),NetClassB:netClassName(b.NetName,rules),Message:clearanceFindingMessage(a.NetName,b.NetName,d,required,rules),X:x,Y:y,ActualMM:d,RequiredMM:required})
			}
			if creepage>0 && d+1e-9<creepage {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-CREEPAGE-%s-C%d-C%d",layer.Name,a.Index,b.Index),Severity:"warning",Rule:"PCB-CREEPAGE-STRAIGHT-LINE-LOWER-BOUND",Layer:layer.Name,NetA:a.NetName,NetB:b.NetName,NetClassA:netClassName(a.NetName,rules),NetClassB:netClassName(b.NetName,rules),Message:fmt.Sprintf("负极性铜区二维直线距离 %.4f mm 低于配置爬电距离 %.4f mm；尚未沿板面槽孔路径计算",d,creepage),X:x,Y:y,ActualMM:d,RequiredMM:creepage})
			}
		}
	}
	return findings
}
