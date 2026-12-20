package odb

import (
	"math"
)

// padContours returns the actual copper outline approximation in pad-local coordinates.
// Donut holes are retained as inner contours; they are never filled by the connectivity test.
func padContours(sym OdbSymbol) [][][]float64 {
	w,h:=sym.W,sym.H
	if w<=0 || h<=0 { return nil }
	const circleSteps=96
	circle:=func(rx,ry float64) [][]float64 { p:=make([][]float64,circleSteps); for i:=0;i<circleSteps;i++ { a:=2*math.Pi*float64(i)/circleSteps; p[i]=[]float64{rx*math.Cos(a),ry*math.Sin(a)} }; return p }
	switch sym.Kind {
	case "thermal":
		if contours,err:=thermalRoundContours(sym); err==nil { return contours }
		contours,err:=thermalSquareContours(sym)
		if err!=nil { return nil }
		return contours
	case "round","unknown":
		d:=w; if sym.D!=nil { d=*sym.D }; r:=d/2; return [][][]float64{circle(r,r)}
	case "donut":
		d:=w; if sym.D!=nil { d=*sym.D }; inner:=d*0.5; if sym.Inner!=nil { inner=*sym.Inner }
		if inner<0 { inner=0 }; if inner>=d { return nil }
		return [][][]float64{circle(d/2,d/2),circle(inner/2,inner/2)}
	case "oval":
		// ODB++ oval is a capsule: a rectangle with semicircular ends.
		if w>=h { r:=h/2; half:=w/2-r; p:=make([][]float64,0,50); for i:=0;i<=24;i++ { a:=-math.Pi/2+math.Pi*float64(i)/24; p=append(p,[]float64{half+r*math.Cos(a),r*math.Sin(a)}) }; for i:=0;i<=24;i++ { a:=math.Pi/2+math.Pi*float64(i)/24; p=append(p,[]float64{-half+r*math.Cos(a),r*math.Sin(a)}) }; return [][][]float64{p} }
		r:=w/2; half:=h/2-r; p:=make([][]float64,0,50); for i:=0;i<=24;i++ { a:=math.Pi*float64(i)/24; p=append(p,[]float64{r*math.Cos(a),half+r*math.Sin(a)}) }; for i:=0;i<=24;i++ { a:=math.Pi+math.Pi*float64(i)/24; p=append(p,[]float64{r*math.Cos(a),-half+r*math.Sin(a)}) }; return [][][]float64{p}
	case "oct":
		p:=make([][]float64,8); for i:=0;i<8;i++ { a:=math.Pi/8+2*math.Pi*float64(i)/8; p[i]=[]float64{w/2*math.Cos(a),h/2*math.Sin(a)} }; return [][][]float64{p}
	case "square","rect":
		r:=0.0; if sym.R!=nil { r=*sym.R }; r=math.Max(0,math.Min(r,math.Min(w,h)/2))
		if r==0 { return [][][]float64{{{-w/2,-h/2},{w/2,-h/2},{w/2,h/2},{-w/2,h/2}}} }
		p:=make([][]float64,0,36); corners:=[][2]float64{{w/2-r,-h/2+r},{w/2-r,h/2-r},{-w/2+r,h/2-r},{-w/2+r,-h/2+r}}
		starts:=[]float64{-math.Pi/2,0,math.Pi/2,math.Pi}
		for k,c:=range corners { for j:=0;j<=8;j++ { a:=starts[k]+math.Pi/2*float64(j)/8; p=append(p,[]float64{c[0]+r*math.Cos(a),c[1]+r*math.Sin(a)}) } }
		return [][][]float64{p}
	}
	return [][][]float64{{{-w/2,-h/2},{w/2,-h/2},{w/2,h/2},{-w/2,h/2}}}
}

func transformPadPoint(p []float64, pad OdbFeature, sym OdbSymbol) (float64,float64) {
	a:=0.0; if sym.Rot!=nil { a+=*sym.Rot }; if pad.Rotation!=nil { a+=*pad.Rotation }
	x,y:=p[0],p[1]; rad:=a*math.Pi/180; xr:=x*math.Cos(rad)-y*math.Sin(rad); yr:=x*math.Sin(rad)+y*math.Cos(rad)
	if pad.Mirror { yr=-yr }
	return *pad.X+xr,*pad.Y+yr
}

func pointInContours(contours [][][]float64,x,y float64) bool {
	inside:=false
	for _,poly:=range contours { if pointInPoly(poly,x,y) { inside=!inside } }
	return inside
}

func contourSegmentDistance(poly [][]float64, ax,ay,bx,by float64) float64 {
	best:=math.Inf(1)
	for i:=range poly { j:=(i+1)%len(poly); d:=segmentDistance(ax,ay,bx,by,poly[i][0],poly[i][1],poly[j][0],poly[j][1]); if d<best { best=d } }
	return best
}

func padTouchesPolyline(pad OdbFeature, sym OdbSymbol, line [][2]float64, traceRadius float64) bool {
	if pad.X == nil || pad.Y == nil || len(line) < 2 { return false }
	local := padContours(sym)
	if len(local) == 0 { return false }
	world := make([][][]float64, len(local))
	for i, poly := range local {
		world[i] = make([][]float64, len(poly))
		for j, p := range poly { x, y := transformPadPoint(p, pad, sym); world[i][j] = []float64{x, y} }
	}
	for i := 0; i+1 < len(line); i++ {
		p, q := line[i], line[i+1]
		if pointInContours(world, p[0], p[1]) || pointInContours(world, q[0], q[1]) || pointInContours(world, (p[0]+q[0])/2, (p[1]+q[1])/2) { return true }
		for _, poly := range world {
			if contourSegmentDistance(poly, p[0], p[1], q[0], q[1]) <= traceRadius+1e-9 { return true }
		}
	}
	return false
}

func padTouchesSurface(pad OdbFeature, sym OdbSymbol, surface *OdbFeature) bool {
	if pad.X == nil || pad.Y == nil || surface == nil { return false }
	local := padContours(sym)
	if len(local) == 0 { return false }
	world := make([][][]float64, len(local))
	for i, poly := range local {
		world[i] = make([][]float64, len(poly))
		for j, p := range poly { x, y := transformPadPoint(p, pad, sym); world[i][j] = []float64{x, y} }
	}
	for _, poly := range world {
		for i, p := range poly {
			q := poly[(i+1)%len(poly)]
			if pointInSurface(surface, p[0], p[1]) { return true }
			for k, r := range surface.Poly {
				s := surface.Poly[(k+1)%len(surface.Poly)]
				if segmentsIntersect(p[0], p[1], q[0], q[1], r[0], r[1], s[0], s[1]) { return true }
			}
			for _, hole := range surface.Holes {
				for k, r := range hole {
					s := hole[(k+1)%len(hole)]
					if segmentsIntersect(p[0], p[1], q[0], q[1], r[0], r[1], s[0], s[1]) { return true }
				}
			}
		}
	}
	if len(surface.Poly) > 0 && len(surface.Poly[0]) >= 2 && pointInContours(world, surface.Poly[0][0], surface.Poly[0][1]) { return true }
	return pointInSurface(surface, *pad.X, *pad.Y) && len(local) == 1
}

// arcPolyline approximates an ODB++ arc with a bounded sagitta error and honors CW/CCW direction.
func arcPolyline(f *OdbFeature,symbols map[int]OdbSymbol) [][2]float64 {
	if f.X1==nil || f.Y1==nil || f.X2==nil || f.Y2==nil || f.Cx==nil || f.Cy==nil { return nil }
	r:=math.Hypot(*f.X1-*f.Cx,*f.Y1-*f.Cy); if r<=1e-12 { return [][2]float64{{*f.X1,*f.Y1},{*f.X2,*f.Y2}} }
	a1:=math.Atan2(*f.Y1-*f.Cy,*f.X1-*f.Cx); a2:=math.Atan2(*f.Y2-*f.Cy,*f.X2-*f.Cx)
	da:=a2-a1
	if f.ArcCW { for da>=0 { da-=2*math.Pi }; if math.Hypot(*f.X1-*f.X2,*f.Y1-*f.Y2)<1e-9 { da=-2*math.Pi } } else { for da<=0 { da+=2*math.Pi }; if math.Hypot(*f.X1-*f.X2,*f.Y1-*f.Y2)<1e-9 { da=2*math.Pi } }
	err:=0.0001; if _,ok:=symbols[f.Symbol]; ok { if w:=featureTraceRadius(f,symbols); w>0 { err=math.Min(err,w/50) } }
	step:=2*math.Acos(math.Max(-1,math.Min(1,1-err/r))); if step<=0 || math.IsNaN(step) { step=math.Pi/180 }
	n:=int(math.Ceil(math.Abs(da)/step)); if n<2 { n=2 }; if n>8192 { n=8192 }
	pts:=make([][2]float64,n+1); for i:=0;i<=n;i++ { a:=a1+da*float64(i)/float64(n); pts[i]=[2]float64{*f.Cx+r*math.Cos(a),*f.Cy+r*math.Sin(a)} }; return pts
}


func padTouchesPad(a OdbFeature, sa OdbSymbol, b OdbFeature, sb OdbSymbol) bool {
	if a.X==nil || a.Y==nil || b.X==nil || b.Y==nil { return false }
	ca,cb:=padContours(sa),padContours(sb); if len(ca)==0 || len(cb)==0 { return false }
	world:=func(contours [][][]float64,pad OdbFeature,sym OdbSymbol) [][][]float64 {
		out:=make([][][]float64,len(contours)); for i,poly:=range contours { out[i]=make([][]float64,len(poly)); for j,p:=range poly { x,y:=transformPadPoint(p,pad,sym); out[i][j]=[]float64{x,y} } }; return out
	}
	wa,wb:=world(ca,a,sa),world(cb,b,sb)
	// Filled-region containment tests vertices, not pad centers: the center of an annular pad
	// lies in its hole and must not create a false connection to copper placed inside that hole.
	for _, poly := range wa { for _, p := range poly { if pointInContours(wb, p[0], p[1]) { return true } } }
	for _, poly := range wb { for _, p := range poly { if pointInContours(wa, p[0], p[1]) { return true } } }

	for _,pa:=range wa { for i,p:=range pa { q:=pa[(i+1)%len(pa)]
		for _,pb:=range wb { for j,r:=range pb { s:=pb[(j+1)%len(pb)]; if segmentsIntersect(p[0],p[1],q[0],q[1],r[0],r[1],s[0],s[1]) { return true } } }
	} }
	return false
}


func polylineDistance(a,b [][2]float64) float64 {
	best:=math.Inf(1)
	for i:=0;i+1<len(a);i++ { for j:=0;j+1<len(b);j++ { d:=segmentDistance(a[i][0],a[i][1],a[i+1][0],a[i+1][1],b[j][0],b[j][1],b[j+1][0],b[j+1][1]); if d<best { best=d }; if best<=1e-12 { return 0 } } }
	return best
}


func padBounds(pad OdbFeature,sym OdbSymbol) box {
	bounds:=box{minX:math.Inf(1),minY:math.Inf(1),maxX:math.Inf(-1),maxY:math.Inf(-1)}
	if pad.X==nil || pad.Y==nil { return bounds }
	for _,poly:=range padContours(sym) { for _,p:=range poly { x,y:=transformPadPoint(p,pad,sym); bounds.minX=math.Min(bounds.minX,x); bounds.minY=math.Min(bounds.minY,y); bounds.maxX=math.Max(bounds.maxX,x); bounds.maxY=math.Max(bounds.maxY,y) } }
	return bounds
}
func segmentTouchesSurfaceWithRadius(f *OdbFeature,ax,ay,bx,by,radius float64) bool {
	if segmentTouchesSurface(f,ax,ay,bx,by) { return true }
	if radius<=0 { return false }
	check:=func(poly [][]float64) bool { if len(poly)<2 { return false }; for i:=range poly { j:=(i+1)%len(poly); if segmentDistance(ax,ay,bx,by,poly[i][0],poly[i][1],poly[j][0],poly[j][1])<=radius+1e-9 { return true } }; return false }
	if check(f.Poly) { return true }; for _,h:=range f.Holes { if check(h) { return true } }; return false
}

 // PadCopperContours returns transformed pad copper contours in board coordinates.
 // The first contour is the outer boundary; subsequent contours represent holes.
 func PadCopperContours(pad OdbFeature, sym OdbSymbol) [][][2]float64 {
   if pad.X == nil || pad.Y == nil { return nil }
   local := padContours(sym)
   out := make([][][2]float64, len(local))
   for i, poly := range local {
     out[i] = make([][2]float64, len(poly))
     for j, p := range poly {
       x, y := transformPadPoint(p, pad, sym)
       out[i][j] = [2]float64{x, y}
     }
   }
   return out
 }

// CopperFeatureTouchesPolyline reports whether a plated slot's swept tool
// footprint touches a copper feature. All paths and dimensions are in mm.
func CopperFeatureTouchesPolyline(feature OdbFeature, symbols map[int]OdbSymbol, path [][2]float64, toolRadius float64) bool {
	if len(path) < 2 || toolRadius < 0 { return false }
	switch feature.Kind {
	case "pad":
		sym, ok := symbols[feature.Symbol]
		return ok && padTouchesPolyline(feature, sym, path, toolRadius)
	case "line", "arc":
		var copperPath [][2]float64
		if feature.Kind == "line" {
			if feature.X1 == nil || feature.Y1 == nil || feature.X2 == nil || feature.Y2 == nil { return false }
			copperPath = [][2]float64{{*feature.X1,*feature.Y1},{*feature.X2,*feature.Y2}}
		} else {
			copperPath = arcPolyline(&feature, symbols)
		}
		if len(copperPath) < 2 { return false }
		radius := featureCopperRadius(feature, symbols)
		return polylineDistance(path, copperPath) <= toolRadius+radius+1e-9
	case "surface":
		for i:=0; i+1<len(path); i++ {
			a,b:=path[i],path[i+1]
			if pointInSurface(&feature,a[0],a[1]) || pointInSurface(&feature,b[0],b[1]) ||
				segmentTouchesSurfaceWithRadius(&feature,a[0],a[1],b[0],b[1],toolRadius) { return true }
		}
	}
	return false
}

// CopperComponentTouchesPolyline checks a slot footprint against reconstructed
// copper islands, respecting holes with even-odd contour filling.
func CopperComponentTouchesPolyline(component OdbCopperComponent, path [][2]float64, toolRadius float64) bool {
	if len(path)<2 || toolRadius<0 { return false }
	contours:=make([][][]float64,0,len(component.Contours))
	for _,c:=range component.Contours {
		if len(c.Points)>=3 { contours=append(contours,c.Points) }
	}
	if len(contours)==0 { return false }
	for i:=0;i+1<len(path);i++ {
		a,b:=path[i],path[i+1]
		if pointInContours(contours,a[0],a[1]) || pointInContours(contours,b[0],b[1]) ||
			pointInContours(contours,(a[0]+b[0])/2,(a[1]+b[1])/2) { return true }
		for _,ring:=range contours {
			if contourSegmentDistance(ring,a[0],a[1],b[0],b[1])<=toolRadius+1e-9 { return true }
		}
	}
	return false
}

func featureCopperRadius(feature OdbFeature, symbols map[int]OdbSymbol) float64 {
	sym,ok:=symbols[feature.Symbol]
	if !ok { return 0 }
	d:=math.Min(sym.W,sym.H)
	if sym.D!=nil && *sym.D>0 { d=*sym.D }
	if d<=0 || math.IsNaN(d) || math.IsInf(d,0) { return 0 }
	return d/2
}

func FeatureArcPolyline(f *OdbFeature, symbols map[int]OdbSymbol) [][2]float64 {
	return arcPolyline(f, symbols)
}
