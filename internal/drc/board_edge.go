package drc

import (
	"fmt"
	"math"

	"pcb-exploder/internal/odb"
)

func boardEdgeRulesEnabled(rules Rules) bool {
	if rules.MinCopperToBoardEdgeMM > 0 { return true }
	for _, classRule := range rules.NetClasses { if classRule.MinBoardEdgeClearanceMM > 0 { return true } }
	return false
}

func boardEdgeRequirement(net string, rules Rules) float64 {
	required := rules.MinCopperToBoardEdgeMM
	if className := netClassName(net, rules); className != "" {
		if classRule, ok := rules.NetClasses[className]; ok { required = math.Max(required, classRule.MinBoardEdgeClearanceMM) }
	}
	return required
}

func profileRings(contours []odb.OdbContour) [][][2]float64 {
	rings := make([][][2]float64, 0, len(contours))
	for _, contour := range contours {
		ring := make([][2]float64, 0, len(contour.Points))
		for _, p := range contour.Points { if len(p) >= 2 { ring = append(ring, [2]float64{p[0],p[1]}) } }
		if len(ring) >= 3 { rings = append(rings, ring) }
	}
	return rings
}

func positiveLayerBoardEdgeFindings(layer *odb.OdbLayer, prims []primitive, profile []odb.OdbContour, rules Rules) []Finding {
	profileGeometry:=profileRings(profile)
	findings:=make([]Finding,0)
	for _,p:=range prims {
		insidePoints:=primitiveCopperInteriorPoints(p,layer)
		outside:=false
		for _,point:=range insidePoints { if !polygonContains(profileGeometry,point[0],point[1]) { outside=true; break } }
		d,x,y:=primitiveProfileBoundaryDistance(p,profileGeometry)
		if outside || d < -1e-9 {
			findings=append(findings,Finding{ID:fmt.Sprintf("DRC-COPPER-OUTSIDE-BOARD-%s-%d",layer.Name,p.index),Severity:"error",Rule:"PCB-COPPER-OUTSIDE-BOARD",Layer:layer.Name,NetA:p.net,NetClassA:netClassName(p.net,rules),Message:"铜图元位于板框外、落入板框开槽区域或铜边界越出板框",X:x,Y:y,ActualMM:d})
			continue
		}
		required:=boardEdgeRequirement(p.net,rules)
		if required>0 && d+1e-9<required {
			findings=append(findings,Finding{ID:fmt.Sprintf("DRC-BOARD-EDGE-%s-%d",layer.Name,p.index),Severity:"error",Rule:"PCB-MIN-COPPER-TO-BOARD-EDGE",Layer:layer.Name,NetA:p.net,NetClassA:netClassName(p.net,rules),Message:fmt.Sprintf("铜到板边/开槽间距 %.4f mm 小于规则要求 %.4f mm",d,required),X:x,Y:y,ActualMM:d,RequiredMM:required})
		}
	}
	return findings
}

func negativeLayerBoardEdgeFindings(layer *odb.OdbLayer, profile []odb.OdbContour, rules Rules) []Finding {
	profileGeometry:=profileRings(profile)
	findings:=make([]Finding,0)
	for _,component:=range layer.CopperComponents {
		contours:=make([][][2]float64,0,len(component.Contours))
		outside:=false
		for _,c:=range component.Contours {
			ring:=make([][2]float64,0,len(c.Points))
			for _,pt:=range c.Points { if len(pt)>=2 { ring=append(ring,[2]float64{pt[0],pt[1]}) } }
			if len(ring)>=3 {
				contours=append(contours,ring)
				if c.Type=="I" {
					for i,point:=range ring {
						if !polygonContains(profileGeometry,point[0],point[1]) { outside=true; break }
						next:=ring[(i+1)%len(ring)]
						if !polygonContains(profileGeometry,(point[0]+next[0])/2,(point[1]+next[1])/2) { outside=true; break }
					}
				}
			}
		}
		if len(contours)==0 { continue }
		if outside {
			findings=append(findings,Finding{ID:fmt.Sprintf("DRC-COPPER-OUTSIDE-BOARD-%s-C%d",layer.Name,component.Index),Severity:"error",Rule:"PCB-COPPER-OUTSIDE-BOARD",Layer:layer.Name,NetA:component.NetName,NetClassA:netClassName(component.NetName,rules),Message:"重建后的负极性铜区位于板框外或落入板框开槽区域"})
			continue
		}
		required:=boardEdgeRequirement(component.NetName,rules)
		if required<=0 { continue }
		d,x,y:=contourSetBoundaryDistance(contours,profileGeometry)
		if d+1e-9<required {
			findings=append(findings,Finding{ID:fmt.Sprintf("DRC-BOARD-EDGE-%s-C%d",layer.Name,component.Index),Severity:"error",Rule:"PCB-MIN-COPPER-TO-BOARD-EDGE",Layer:layer.Name,NetA:component.NetName,NetClassA:netClassName(component.NetName,rules),Message:fmt.Sprintf("负极性铜区到板边/开槽间距 %.4f mm 小于规则要求 %.4f mm",d,required),X:x,Y:y,ActualMM:d,RequiredMM:required})
		}
	}
	return findings
}

func primitiveCopperInteriorPoints(p primitive, layer *odb.OdbLayer) [][2]float64 {
	if p.kind=="line" || p.kind=="arc" {
		path:=primitivePath(p)
		if len(path)==0 { return nil }
		points:=make([][2]float64,0,len(path)*2)
		for i,point:=range path {
			points=append(points,point)
			if i+1<len(path) { next:=path[i+1]; points=append(points,[2]float64{(point[0]+next[0])/2,(point[1]+next[1])/2}) }
		}
		return points
	}
	if p.kind=="surface" && p.index>=0 && p.index<len(layer.Features) {
		f:=layer.Features[p.index]
		out:=make([][2]float64,0)
		appendRingSamples:=func(ring [][2]float64) {
			for i,point:=range ring {
				out=append(out,point)
				next:=ring[(i+1)%len(ring)]
				out=append(out,[2]float64{(point[0]+next[0])/2,(point[1]+next[1])/2})
			}
			if point,ok:=contourInteriorPoint(ring); ok { out=append(out,point) }
		}
		if len(f.Contours)>0 {
			for _,c:=range f.Contours {
				if c.Type!="I" { continue }
				ring:=make([][2]float64,0,len(c.Points))
				for _,pt:=range c.Points { if len(pt)>=2 { ring=append(ring,[2]float64{pt[0],pt[1]}) } }
				if len(ring)>=3 { appendRingSamples(ring) }
			}
		} else if len(f.Poly)>0 {
			ring:=make([][2]float64,0,len(f.Poly))
			for _,pt:=range f.Poly { if len(pt)>=2 { ring=append(ring,[2]float64{pt[0],pt[1]}) } }
			if len(ring)>=3 { appendRingSamples(ring) }
		}
		return out
	}
	return [][2]float64{{p.x1,p.y1}}
}

func primitiveProfileBoundaryDistance(p primitive, profile [][][2]float64) (float64,float64,float64) {
	if p.kind=="line" || p.kind=="arc" {
		path:=primitivePath(p)
		best:=math.Inf(1); var bx,by float64
		for i:=0;i+1<len(path);i++ {
			for _,ring:=range profile { for j,a:=range ring {
				b:=ring[(j+1)%len(ring)]
				d,x,y:=segmentPairDistance(path[i],path[i+1],a,b)
				if d<best { best,bx,by=d,x,y }
			} }
		}
		return math.Max(0,best-p.r),bx,by
	}
	return contourSetBoundaryDistance(p.contours,profile)
}

func contourSetBoundaryDistance(a,b [][][2]float64) (float64,float64,float64) {
	best:=math.Inf(1); var bx,by float64
	for _,ra:=range a { for i,p:=range ra {
		q:=ra[(i+1)%len(ra)]
		for _,rb:=range b { for j,r:=range rb {
			s:=rb[(j+1)%len(rb)]
			d,x,y:=segmentPairDistance(p,q,r,s)
			if d<best { best,bx,by=d,x,y }
		} }
	} }
	if math.IsInf(best,1) { return math.Inf(1),0,0 }
	return best,bx,by
}

