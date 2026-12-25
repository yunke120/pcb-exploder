package odb

import (
	"fmt"
	"sort"
	"strings"

	"github.com/engelsjk/polygol"
)

// AssignNegativeCopperNets conservatively maps negative-layer copper components
// to nets using FID L references in PLN subnets. A reference is accepted only
// when its geometry is fully contained in exactly one reconstructed copper hole
// (P laminate feature) or one copper component (N island feature).
func AssignNegativeCopperNets(layer *OdbLayer,data *EDAData) []string {
	if layer==nil || data==nil || !isNegativeLayer(*layer) { return nil }
	layer.NetAssignmentSource=""
	for i:=range layer.CopperComponents {
		component:=&layer.CopperComponents[i]
		component.NetName=""
		component.NetNames=nil
		component.NetConflict=false
		component.NetAssignmentSource=""
	}
	assignments:=data.PlaneFeatureAssignments(layer.Name)
	if len(assignments)==0 {
		return []string{fmt.Sprintf("negative layer %s has no PLN FID L references; background copper net ownership remains unresolved",layer.Name)}
	}
	sourceToFeature:=map[int]int{}
	for i,feature:=range layer.Features {
		if _,exists:=sourceToFeature[feature.SourceIndex];exists {
			return []string{fmt.Sprintf("negative layer %s has duplicate source feature index %d; PLN mapping skipped",layer.Name,feature.SourceIndex)}
		}
		sourceToFeature[feature.SourceIndex]=i
	}
	warnings:=make([]string,0)
	for sourceIndex,refs:=range assignments {
		featureIndex,ok:=sourceToFeature[sourceIndex]
		if !ok {
			warnings=append(warnings,fmt.Sprintf("negative layer %s PLN FID L source feature %d is not present in parsed geometry",layer.Name,sourceIndex))
			continue
		}
		feature:=layer.Features[featureIndex]
		shape,_,err:=featureRegionGeom(feature,layer.Symbols)
		if err!=nil {
			warnings=append(warnings,fmt.Sprintf("negative layer %s PLN FID L feature %d geometry unavailable: %v",layer.Name,sourceIndex,err))
			continue
		}
		polarity:=strings.ToUpper(strings.TrimSpace(feature.Polarity))
		if polarity=="" { polarity="P" }
		matches:=make([]int,0)
		for ci,component:=range layer.CopperComponents {
			componentMatched:=false
			if polarity=="N" {
				componentGeom,geomErr:=contoursToGeom(component.Contours)
				if geomErr==nil {
					diff,diffErr:=polygol.Difference(shape,componentGeom)
					componentMatched=diffErr==nil && len(diff)==0
				}
			} else {
				for _,contour:=range component.Contours {
					if contour.Type!="H" { continue }
					region,geomErr:=contoursToGeom([]OdbContour{{Type:"I",Points:contour.Points}})
					if geomErr!=nil { continue }
					diff,diffErr:=polygol.Difference(shape,region)
					if diffErr==nil && len(diff)==0 { componentMatched=true; break }
				}
			}
			if componentMatched { matches=append(matches,ci) }
		}
		if len(matches)!=1 {
			if len(matches)>1 {
				warnings=append(warnings,fmt.Sprintf("negative layer %s PLN FID L feature %d matches multiple copper components; assignment rejected",layer.Name,sourceIndex))
			} else {
				warnings=append(warnings,fmt.Sprintf("negative layer %s PLN FID L feature %d does not match any reconstructed copper component; assignment skipped",layer.Name,sourceIndex))
			}
			continue
		}
		component:=&layer.CopperComponents[matches[0]]
		for _,ref:=range refs {
			if ref.NetName=="" { continue }
			found:=false
			for _,name:=range component.NetNames { if name==ref.NetName { found=true; break } }
			if !found { component.NetNames=append(component.NetNames,ref.NetName) }
		}
	}
	assigned:=0
	for i:=range layer.CopperComponents {
		component:=&layer.CopperComponents[i]
		sort.Strings(component.NetNames)
		if len(component.NetNames)==1 {
			component.NetName=component.NetNames[0]
			component.NetAssignmentSource="eda-pln-fid-l"
			assigned++
		} else if len(component.NetNames)>1 {
			component.NetName=""
			component.NetConflict=true
			component.NetAssignmentSource="eda-pln-fid-l"
			assigned++
		}
	}
	if assigned>0 { layer.NetAssignmentSource="eda-pln-fid-l" }
	if assigned<len(layer.CopperComponents) {
		warnings=append(warnings,fmt.Sprintf("negative layer %s PLN FID L mapped %d of %d copper components; remaining components are unassigned",layer.Name,assigned,len(layer.CopperComponents)))
	}
	return warnings
}
