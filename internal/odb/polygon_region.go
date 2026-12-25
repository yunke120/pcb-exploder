package odb

import (
	"fmt"
	"math"
	"strings"

	"github.com/engelsjk/polygol"
)

// CopperRegion is a reconstructed copper image. Contours use I/H rings and
// preserve islands and holes. Approximate is true when source curves/strokes
// were polygonized rather than represented as exact curves.
type CopperRegion struct {
	Contours   []OdbContour
	Components []OdbCopperComponent
	Approximate bool
}

// ReconstructCopperRegion reconstructs a layer image in board coordinates.
// For a POSITIVE layer, P features add copper and N features erase copper.
// For a NEGATIVE layer, P/N features build the laminate image first, then the
// board profile minus that laminate image becomes copper.
func ReconstructCopperRegion(layer OdbLayer, boardProfile []OdbContour) (CopperRegion, error) {
	var image polygol.Geom
	approximate := false
	for i := range layer.Features {
		feature := layer.Features[i]
		shape, approx, err := featureRegionGeom(feature, layer.Symbols)
		if err != nil { return CopperRegion{}, fmt.Errorf("feature %d (%s): %w", i, feature.Kind, err) }
		approximate = approximate || approx
		if len(shape) == 0 { continue }
		polarity := feature.Polarity
		if polarity == "" { polarity = "P" }
		switch polarity {
		case "P":
			if len(image) == 0 { image = shape; continue }
			image, err = polygol.Union(image, shape)
		case "N":
			if len(image) == 0 { continue }
			image, err = polygol.Difference(image, shape)
		default:
			return CopperRegion{}, fmt.Errorf("unsupported feature polarity %q", polarity)
		}
		if err != nil { return CopperRegion{}, fmt.Errorf("boolean operation for feature %d: %w", i, err) }
	}
	if len(image) == 0 && !isNegativeLayer(layer) {
		return CopperRegion{Contours: []OdbContour{}, Components: []OdbCopperComponent{}, Approximate: approximate}, nil
	}
	if isNegativeLayer(layer) {
		if len(boardProfile) == 0 { return CopperRegion{}, fmt.Errorf("negative layer requires a complete board profile") }
		board, err := contoursToGeom(boardProfile)
		if err != nil { return CopperRegion{}, fmt.Errorf("invalid board profile: %w", err) }
		if len(image) == 0 { image = polygol.Geom{} }
		if len(image) == 0 {
			components, contours, err := geomToComponents(board)
			if err != nil { return CopperRegion{}, err }
			return CopperRegion{Contours: contours, Components: components, Approximate: true}, nil
		}
		image, err = polygol.Difference(board, image)
		if err != nil { return CopperRegion{}, fmt.Errorf("subtract laminate image from board profile: %w", err) }
	}
	components, contours, err := geomToComponents(image)
	if err != nil { return CopperRegion{}, err }
	return CopperRegion{Contours: contours, Components: components, Approximate: approximate}, nil
}

func isNegativeLayer(layer OdbLayer) bool {
	return equalFoldTrim(layer.Polarity, "NEGATIVE")
}

func equalFoldTrim(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), b) }

func cloneContours(in []OdbContour) []OdbContour {
	out := make([]OdbContour, len(in))
	for i, c := range in {
		out[i].Type = c.Type
		out[i].Points = make([][]float64, len(c.Points))
		for j, p := range c.Points { out[i].Points[j] = append([]float64(nil), p...) }
	}
	return out
}

func featureRegionGeom(f OdbFeature, symbols map[int]OdbSymbol) (polygol.Geom, bool, error) {
	if f.GeometryIncomplete { return nil, false, fmt.Errorf("feature geometry is incomplete") }
	switch f.Kind {
	case "surface":
		contours := f.Contours
		if len(contours) == 0 {
			if len(f.Poly) < 3 { return nil, false, fmt.Errorf("surface has no usable outer contour") }
			contours = append(contours, OdbContour{Type: "I", Points: f.Poly})
			for _, h := range f.Holes { contours = append(contours, OdbContour{Type: "H", Points: h}) }
		}
		g, err := contoursToGeom(contours)
		return g, true, err
	case "pad":
		sym, ok := symbols[f.Symbol]
		if !ok { return nil, false, fmt.Errorf("pad symbol %d is missing", f.Symbol) }
		rings := PadCopperContours(f, sym)
		if len(rings) == 0 { return nil, false, fmt.Errorf("pad outline cannot be generated") }
		contours := make([]OdbContour, len(rings))
		for i, ring := range rings {
			points := make([][]float64, 0, len(ring)+1)
			for _, p := range ring { points = append(points, []float64{p[0], p[1]}) }
			points = closeRing(points)
			typ := "H"
			if sym.Kind=="thermal" || i==0 { typ = "I" }
			contours[i] = OdbContour{Type: typ, Points: points}
		}
		g, err := contoursToGeom(contours)
		return g, true, err
	case "line", "arc":
		sym, ok := symbols[f.Symbol]
		if !ok { return nil, false, fmt.Errorf("trace symbol %d is missing", f.Symbol) }
		width := math.Min(sym.W, sym.H)
		if sym.D != nil { width = *sym.D }
		if width <= 0 || math.IsNaN(width) || math.IsInf(width, 0) { return nil, false, fmt.Errorf("invalid trace width") }
		var path [][2]float64
		if f.Kind == "line" {
			if f.X1 == nil || f.Y1 == nil || f.X2 == nil || f.Y2 == nil { return nil, false, fmt.Errorf("line endpoints are missing") }
			path = [][2]float64{{*f.X1, *f.Y1}, {*f.X2, *f.Y2}}
		} else {
			path = FeatureArcPolyline(&f, symbols)
			if len(path) < 2 { return nil, false, fmt.Errorf("arc path cannot be generated") }
		}
		g, err := strokePolylineGeom(path, width)
		return g, true, err
	default:
		return nil, false, fmt.Errorf("unsupported feature kind %q", f.Kind)
	}
}

func closeRing(points [][]float64) [][]float64 {
	if len(points) == 0 { return points }
	first, last := points[0], points[len(points)-1]
	if len(first) >= 2 && len(last) >= 2 && math.Hypot(first[0]-last[0], first[1]-last[1]) <= 1e-9 { return points }
	return append(points, append([]float64(nil), first...))
}

type contourNode struct {
	ring [][]float64
	typ string
	area float64
	probe [2]float64
	parent int
}

func contoursToGeom(contours []OdbContour) (polygol.Geom, error) {
	nodes := make([]contourNode, len(contours))
	for i, c := range contours {
		if c.Type != "I" && c.Type != "H" { return nil, fmt.Errorf("contour %d has invalid type %q", i, c.Type) }
		for _, p := range c.Points {
			if len(p) < 2 || math.IsNaN(p[0]) || math.IsNaN(p[1]) || math.IsInf(p[0], 0) || math.IsInf(p[1], 0) { return nil, fmt.Errorf("contour %d contains invalid coordinates", i) }
		}
		ring := closeRing(c.Points)
		if len(ring) < 4 { return nil, fmt.Errorf("contour %d has fewer than three edges", i) }
		area := signedRingArea(ring)
		if math.Abs(area) <= 1e-12 { return nil, fmt.Errorf("contour %d has zero area", i) }
		probe, ok := ringInteriorProbe(ring)
		if !ok { return nil, fmt.Errorf("cannot find an interior point for contour %d", i) }
		nodes[i] = contourNode{ring: ring, typ: c.Type, area: math.Abs(area), probe: probe, parent: -1}
	}
	for i := range nodes {
		bestArea := math.Inf(1)
		for j := range nodes {
			if i == j || nodes[j].area <= nodes[i].area+1e-12 { continue }
			if nodes[j].area < bestArea && pointInPoly(nodes[j].ring, nodes[i].probe[0], nodes[i].probe[1]) {
				bestArea, nodes[i].parent = nodes[j].area, j
			}
		}
		if nodes[i].typ == "H" && nodes[i].parent < 0 { return nil, fmt.Errorf("hole contour %d is not contained by an island", i) }
		if nodes[i].parent >= 0 && nodes[i].typ == nodes[nodes[i].parent].typ { return nil, fmt.Errorf("contour %d does not alternate island/hole nesting", i) }
	}
	geom := make(polygol.Geom, 0)
	for i, node := range nodes {
		if node.typ != "I" { continue }
		polygon := [][][]float64{node.ring}
		for _, child := range nodes {
			if child.typ == "H" && child.parent == i { polygon = append(polygon, child.ring) }
		}
		geom = append(geom, polygon)
	}
	return geom, nil
}

func signedRingArea(ring [][]float64) float64 {
	area := 0.0
	for i := 0; i+1 < len(ring); i++ { area += ring[i][0]*ring[i+1][1] - ring[i+1][0]*ring[i][1] }
	return area / 2
}

func ringInteriorProbe(ring [][]float64) ([2]float64, bool) {
	area := signedRingArea(ring)
	if math.Abs(area) <= 1e-12 { return [2]float64{}, false }
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range ring { minX=math.Min(minX,p[0]); minY=math.Min(minY,p[1]); maxX=math.Max(maxX,p[0]); maxY=math.Max(maxY,p[1]) }
	eps := math.Max(1e-10, math.Hypot(maxX-minX,maxY-minY)*1e-8)
	dir := 1.0; if area < 0 { dir = -1 }
	for i:=0;i+1<len(ring);i++ {
		a,b:=ring[i],ring[i+1]; dx,dy:=b[0]-a[0],b[1]-a[1]; length:=math.Hypot(dx,dy)
		if length<=1e-12 { continue }
		delta:=math.Min(eps,length*1e-3)
		probe:=[2]float64{(a[0]+b[0])/2-dir*dy/length*delta,(a[1]+b[1])/2+dir*dx/length*delta}
		if pointInPoly(ring,probe[0],probe[1]) { return probe,true }
	}
	return [2]float64{},false
}

func geomToContours(geom polygol.Geom) ([]OdbContour, error) {
	_, contours, err := geomToComponents(geom)
	return contours, err
}

func geomToComponents(geom polygol.Geom) ([]OdbCopperComponent, []OdbContour, error) {
	components := make([]OdbCopperComponent, 0, len(geom))
	all := make([]OdbContour, 0)
	for pi, polygon := range geom {
		if len(polygon)==0 { continue }
		component := OdbCopperComponent{Index:len(components),Contours:make([]OdbContour,0,len(polygon))}
		for ri, ring := range polygon {
			if len(ring)<4 { return nil,nil,fmt.Errorf("boolean output polygon %d ring %d is degenerate",pi,ri) }
			typ:="H"; if ri==0 { typ="I" }
			points:=make([][]float64,len(ring))
			for i,p:=range ring { if len(p)<2 { return nil,nil,fmt.Errorf("boolean output has invalid coordinate") }; points[i]=[]float64{p[0],p[1]} }
			contour:=OdbContour{Type:typ,Points:points}
			component.Contours=append(component.Contours,contour)
			all=append(all,contour)
		}
		components=append(components,component)
	}
	return components,all,nil
}

func strokePolylineGeom(path [][2]float64, width float64) (polygol.Geom, error) {
	if len(path)<2 || width<=0 { return nil,fmt.Errorf("invalid stroke path") }
	r:=width/2
	operands:=make([]polygol.Geom,0,(len(path)-1)*3)
	for i:=0;i+1<len(path);i++ {
		a,b:=path[i],path[i+1]; dx,dy:=b[0]-a[0],b[1]-a[1]; length:=math.Hypot(dx,dy)
		if length<=1e-12 { continue }
		nx,ny:=-dy/length*r,dx/length*r
		ring:=[][]float64{{a[0]+nx,a[1]+ny},{b[0]+nx,b[1]+ny},{b[0]-nx,b[1]-ny},{a[0]-nx,a[1]-ny},{a[0]+nx,a[1]+ny}}
		operands=append(operands,polygol.Geom{{ring}})
		operands=append(operands,circleGeom(a[0],a[1],r),circleGeom(b[0],b[1],r))
	}
	if len(operands)==0 { return nil,fmt.Errorf("stroke path has no non-zero segment") }
	if len(operands)==1 { return operands[0],nil }
	return polygol.Union(operands[0],operands[1:]...)
}

func circleGeom(cx,cy,r float64) polygol.Geom {
	const n=32
	ring:=make([][]float64,0,n+1)
	for i:=0;i<n;i++ { a:=2*math.Pi*float64(i)/n; ring=append(ring,[]float64{cx+r*math.Cos(a),cy+r*math.Sin(a)}) }
	ring=append(ring,append([]float64(nil),ring[0]...))
	return polygol.Geom{{ring}}
}
