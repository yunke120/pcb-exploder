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

func negativeLayerNetFindings(layer *odb.OdbLayer,rules Rules,profile []odb.OdbContour,profileReady bool) []Finding {
	if layer==nil { return nil }
	findings:=make([]Finding,0)
	if rules.CheckNetConflicts {
		for _,component:=range layer.CopperComponents {
			if component.NetConflict {
				findings=append(findings,Finding{ID:fmt.Sprintf("DRC-NET-CONFLICT-%s-C%d",layer.Name,component.Index),Severity:"error",Rule:"ODB-COPPER-NET-CONFLICT",Layer:layer.Name,Message:"同一重建铜连通区域被多个源网络归属："+join(component.NetNames)})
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
			isOuterCopper:=layer.Meta.Kind=="topCopper" || layer.Meta.Kind=="bottomCopper"
			if creepage>0 && isOuterCopper && d+1e-9<creepage {
				finding:=Finding{ID:fmt.Sprintf("DRC-CREEPAGE-%s-C%d-C%d",layer.Name,a.Index,b.Index),Severity:"warning",Rule:"PCB-CREEPAGE-STRAIGHT-LINE-LOWER-BOUND",Layer:layer.Name,NetA:a.NetName,NetB:b.NetName,NetClassA:netClassName(a.NetName,rules),NetClassB:netClassName(b.NetName,rules),Message:fmt.Sprintf("重建铜区欧氏直线距离下界 %.4f mm 低于配置爬电距离 %.4f mm；该项不能判定绝缘合格",d,creepage),X:x,Y:y,ActualMM:d,RequiredMM:creepage}
				if profileReady && d>1e-9 {
					pa:=primitive{kind:"surface",contours:componentToRings(a)}
					pb:=primitive{kind:"surface",contours:componentToRings(b)}
					start,end,ok:=primitiveSurfaceEndpoints(pa,pb)
					if ok {
						if surfaceDistance,surfacePath,pathOK:=shortestBoardSurfacePath(start,end,profile); pathOK {
							finding.PathLengthMM=surfaceDistance
							finding.Path=surfacePath
							finding.Message+=fmt.Sprintf("；板框/槽孔约束下二维绕行路径估算 %.4f mm，仅作路径参考，不作为通过依据",surfaceDistance)
						} else { finding.Message+="；无法建立板框/槽孔约束下的二维路径，需人工复核" }
					} else { finding.Message+="；无法提取可靠铜边界端点，需人工复核" }
				} else if !profileReady { finding.Message+="；缺少完整板框，未执行板面路径估算" }
				findings=append(findings,finding)
			}
		}
	}
	return findings
}
