package odb

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/engelsjk/polygol"
)

// AssignPositiveCopperNets transfers source feature net ownership to the
// boolean-reconstructed copper components. Only positive source features are
// considered; negative features are clearances and never own a net.
// geomHasPositiveArea rejects boundary-only intersections. A point/edge touch
// between two independently reconstructed regions is not sufficient evidence
// to transfer a feature's net ownership to the other copper component.
func geomHasPositiveArea(geom polygol.Geom) bool {
	for _, polygon := range geom {
		if len(polygon) == 0 || len(polygon[0]) < 4 {
			continue
		}
		area := math.Abs(signedRingArea(polygon[0]))
		for _, hole := range polygon[1:] {
			area -= math.Abs(signedRingArea(hole))
		}
		if area > 1e-12 {
			return true
		}
	}
	return false
}

func AssignPositiveCopperNets(layer *OdbLayer) []string {
	if layer==nil || isNegativeLayer(*layer) { return nil }
	for i:=range layer.CopperComponents {
		c:=&layer.CopperComponents[i]
		c.NetName=""
		c.NetNames=nil
		c.NetConflict=false
		c.NetAssignmentSource=""
	}
	featureNets:=make(map[int]map[string]bool)
	if layer.Nets!=nil {
		for _,net:=range *layer.Nets {
			if !net.Explicit && !net.Conflict { continue }
			for _,idx:=range net.PrimitiveIdxs {
				if featureNets[idx]==nil { featureNets[idx]=make(map[string]bool) }
				if net.Conflict {
					for _,name:=range net.ConflictNetNames { if name!="" { featureNets[idx][name]=true } }
				} else if net.Name!="" { featureNets[idx][net.Name]=true }
			}
		}
	}
	warnings:=make([]string,0)
	for fi,feature:=range layer.Features {
		polarity:=strings.ToUpper(strings.TrimSpace(feature.Polarity))
		if polarity=="N" { continue }
		if len(featureNets[fi])==0 { continue }
		shape,_,err:=featureRegionGeom(feature,layer.Symbols)
		if err!=nil {
			warnings=append(warnings,fmt.Sprintf("positive layer %s feature %d cannot be mapped to reconstructed copper: %v",layer.Name,fi,err))
			continue
		}
		for ci:=range layer.CopperComponents {
			component:=&layer.CopperComponents[ci]
			componentGeom,geomErr:=contoursToGeom(component.Contours)
			if geomErr!=nil { warnings=append(warnings,fmt.Sprintf("positive layer %s copper component %d has invalid contours: %v",layer.Name,component.Index,geomErr)); continue }
			intersection,intersectionErr:=polygol.Intersection(shape,componentGeom)
			if intersectionErr!=nil { warnings=append(warnings,fmt.Sprintf("positive layer %s feature %d/component %d intersection failed: %v",layer.Name,fi,component.Index,intersectionErr)); continue }
			if !geomHasPositiveArea(intersection) { continue }
			for name:=range featureNets[fi] {
				found:=false
				for _,existing:=range component.NetNames { if existing==name { found=true; break } }
				if !found { component.NetNames=append(component.NetNames,name) }
			}
		}
	}
	assigned:=0
	for i:=range layer.CopperComponents {
		c:=&layer.CopperComponents[i]
		sort.Strings(c.NetNames)
		if len(c.NetNames)==1 {
			c.NetName=c.NetNames[0]
			c.NetAssignmentSource="reconstructed-feature-intersection"
			assigned++
		} else if len(c.NetNames)>1 {
			c.NetConflict=true
			c.NetAssignmentSource="reconstructed-feature-intersection"
			assigned++
		}
	}
	if assigned>0 { layer.NetAssignmentSource="reconstructed-feature-intersection" }
	if assigned<len(layer.CopperComponents) {
		warnings=append(warnings,fmt.Sprintf("positive layer %s mapped %d of %d reconstructed copper components to explicit nets; remaining components are unassigned",layer.Name,assigned,len(layer.CopperComponents)))
	}
	return warnings
}
