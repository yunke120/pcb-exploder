package odb

import (
	"math"
	"sort"
)

// viaDrillDiameter reads the drill tool's nominal diameter in mm.
func viaDrillDiameter(symbols map[int]OdbSymbol,index int)(float64,bool) {
	sym,ok:=symbols[index]; if !ok { return 0,false }
	d:=math.Min(sym.W,sym.H); if sym.D!=nil && *sym.D>0 { d=*sym.D }
	return d,d>0 && !math.IsNaN(d) && !math.IsInf(d,0)
}

// copperComponentTouchesDrillBarrel only accepts a negative-plane component
// when its reconstructed copper reaches the drill barrel: the drill center is
// in copper, or the nearest copper boundary is within the bore radius plus a
// 0.01 mm polygonization tolerance. A larger antipad is not treated as a via tie.
func copperComponentTouchesDrillBarrel(component OdbCopperComponent,x,y,drillRadius float64) bool {
	inside:=false
	best:=math.Inf(1)
	for _,contour:=range component.Contours {
		ring:=contour.Points
		if len(ring)<3 { continue }
		if pointInRing2D(ring,x,y) { inside=!inside }
		for i,a:=range ring {
			b:=ring[(i+1)%len(ring)]
			best=math.Min(best,pointSegmentDistance2D(x,y,a[0],a[1],b[0],b[1]))
		}
	}
	return inside || best<=drillRadius+0.01
}

func pointInRing2D(ring [][]float64,x,y float64) bool {
	inside:=false
	for i,j:=0,len(ring)-1;i<len(ring);j,i=i,i+1 {
		a,b:=ring[i],ring[j]
		if len(a)<2 || len(b)<2 { continue }
		if (a[1]>y)!=(b[1]>y) && x<(b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0] { inside=!inside }
	}
	return inside
}

func pointSegmentDistance2D(x,y,ax,ay,bx,by float64) float64 {
	dx,dy:=bx-ax,by-ay
	length:=dx*dx+dy*dy
	t:=0.0
	if length>0 { t=((x-ax)*dx+(y-ay)*dy)/length }
	if t<0 { t=0 }; if t>1 { t=1 }
	return math.Hypot(x-(ax+t*dx),y-(ay+t*dy))
}

func uniqueSortedStrings(values []string) []string {
	seen:=map[string]bool{}
	out:=make([]string,0,len(values))
	for _,v:=range values { if v!="" && !seen[v] { seen[v]=true; out=append(out,v) } }
	sort.Strings(out)
	return out
}
