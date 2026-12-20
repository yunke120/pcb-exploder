package odb

import (
	"fmt"
	"math"

	"github.com/engelsjk/polygol"
)

// thermalRoundContours reconstructs the disconnected annular relief-gap sectors
// used by ODB++ thr/ths round thermal symbols. The symbol is the gap geometry,
// not a solid circular pad: callers must apply the feature P/N polarity to it.
func thermalRoundContours(sym OdbSymbol) ([][][]float64, error) {
	if sym.Kind!="thermal" || (sym.ThermalStyle!="thr" && sym.ThermalStyle!="ths") {
		return nil,fmt.Errorf("unsupported thermal symbol style %q",sym.ThermalStyle)
	}
	if sym.Inner==nil || *sym.Inner<=0 || sym.W<=*sym.Inner || sym.ThermalSpokes<1 || sym.ThermalSpokes>16 || sym.ThermalGap<=0 {
		return nil,fmt.Errorf("invalid round thermal dimensions")
	}
	outerR,innerR:=sym.W/2,*sym.Inner/2
	midR:=(outerR+innerR)/2
	span:=sym.ThermalGap/midR
	if span<=0 || span>=2*math.Pi/float64(sym.ThermalSpokes) {
		return nil,fmt.Errorf("thermal gap %.4f mm is too large for %d spokes",sym.ThermalGap,sym.ThermalSpokes)
	}
	const chordError=0.005
	maxStep:=2*math.Acos(1-chordError/outerR)
	if maxStep<=0 || math.IsNaN(maxStep) { return nil,fmt.Errorf("invalid thermal arc tessellation step") }
	segments:=int(math.Ceil(span/maxStep))
	if segments<2 { segments=2 }
	if segments>4096 { return nil,fmt.Errorf("thermal arc tessellation exceeds segment limit") }
	out:=make([][][]float64,0,sym.ThermalSpokes)
	for i:=0;i<sym.ThermalSpokes;i++ {
		center:=(sym.ThermalAngle+float64(i)*360/float64(sym.ThermalSpokes))*math.Pi/180
		start:=center-span/2
		if sym.ThermalStyle=="thr" {
			path:=make([][2]float64,segments+1)
			for j:=0;j<=segments;j++ { a:=start+span*float64(j)/float64(segments); path[j]=[2]float64{midR*math.Cos(a),midR*math.Sin(a)} }
			geom,err:=strokePolylineGeom(path,outerR-innerR)
			if err!=nil { return nil,err }
			_,contours,err:=geomToComponents(geom)
			if err!=nil { return nil,err }
			for _,contour:=range contours {
				if contour.Type=="I" { out=append(out,contour.Points) }
			}
			continue
		}
		// ths has square ends: outer arc, radial end, reversed inner arc, radial start.
		poly:=make([][]float64,0,2*segments+3)
		for j:=0;j<=segments;j++ { a:=start+span*float64(j)/float64(segments); poly=append(poly,[]float64{outerR*math.Cos(a),outerR*math.Sin(a)}) }
		for j:=segments;j>=0;j-- { a:=start+span*float64(j)/float64(segments); poly=append(poly,[]float64{innerR*math.Cos(a),innerR*math.Sin(a)}) }
		poly=closeRing(poly)
		out=append(out,poly)
	}
	return out,nil
}


// thermalSquareContours reconstructs square-family thermal relief copper
// sectors. The outer/inner square (or inner circle for sr_ths) defines the
// annular band; each spoke gap is cut as a constant-width radial slot.
func thermalSquareContours(sym OdbSymbol) ([][][]float64, error) {
	if sym.Kind!="thermal" || (sym.ThermalStyle!="s_ths" && sym.ThermalStyle!="s_tho" && sym.ThermalStyle!="sr_ths") {
		return nil,fmt.Errorf("unsupported square thermal style %q",sym.ThermalStyle)
	}
	if sym.W<=0 || sym.Inner==nil || *sym.Inner<=0 || *sym.Inner>=sym.W || sym.ThermalSpokes<1 || sym.ThermalSpokes>16 || sym.ThermalGap<=0 || sym.ThermalCornerRadius>0 || sym.ThermalCorners!="" {
		return nil,fmt.Errorf("invalid or unsupported square thermal dimensions")
	}
	half,innerHalf:=sym.W/2,*sym.Inner/2
	square:=func(h float64) [][]float64 { return closeRing([][]float64{{-h,-h},{h,-h},{h,h},{-h,h}}) }
	outer,err:=contoursToGeom([]OdbContour{{Type:"I",Points:square(half)}})
	if err!=nil { return nil,err }
	var inner polygol.Geom
	if sym.ThermalStyle=="sr_ths" { inner=circleGeom(0,0,innerHalf) } else {
		inner,err=contoursToGeom([]OdbContour{{Type:"I",Points:square(innerHalf)}})
		if err!=nil { return nil,err }
	}
	image,err:=polygol.Difference(outer,inner)
	if err!=nil { return nil,err }
	for i:=0;i<sym.ThermalSpokes;i++ {
		a:=(sym.ThermalAngle+float64(i)*360/float64(sym.ThermalSpokes))*math.Pi/180
		dx,dy:=math.Cos(a),math.Sin(a)
		outerT:=half/math.Max(math.Abs(dx),math.Abs(dy))
		innerT:=innerHalf/math.Max(math.Abs(dx),math.Abs(dy))
		if sym.ThermalStyle=="sr_ths" { innerT=innerHalf }
		pad:=sym.ThermalGap+0.002
		path:=[][2]float64{{dx*(innerT-pad),dy*(innerT-pad)},{dx*(outerT+pad),dy*(outerT+pad)}}
		cut,cutErr:=strokePolylineGeom(path,sym.ThermalGap)
		if cutErr!=nil { return nil,cutErr }
		image,err=polygol.Difference(image,cut)
		if err!=nil { return nil,err }
	}
	components,_,err:=geomToComponents(image)
	if err!=nil { return nil,err }
	out:=make([][][]float64,0,len(components))
	for _,component:=range components {
		if len(component.Contours)==0 { continue }
		for _,contour:=range component.Contours {
			if contour.Type=="I" { out=append(out,contour.Points); break }
		}
	}
	if len(out)==0 { return nil,fmt.Errorf("thermal geometry produced no copper sectors") }
	return out,nil
}
