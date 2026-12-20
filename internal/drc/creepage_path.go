package drc

import (
	"container/heap"
	"math"
	"sort"
	"strings"

	"pcb-exploder/internal/odb"
)

type pathNode struct { point [2]float64; distance float64; node int; index int }
type pathQueue []pathNode
func (q pathQueue) Len() int { return len(q) }
func (q pathQueue) Less(i,j int) bool { return q[i].distance < q[j].distance }
func (q pathQueue) Swap(i,j int) { q[i],q[j]=q[j],q[i]; q[i].index=i; q[j].index=j }
func (q *pathQueue) Push(v interface{}) { n:=v.(pathNode); n.index=len(*q); *q=append(*q,n) }
func (q *pathQueue) Pop() interface{} { old:=*q; n:=old[len(old)-1]; *q=old[:len(old)-1]; return n }

// shortestBoardSurfacePath computes a polygonal shortest path on the PCB surface.
// Profile holes (routed slots/cut-outs) are obstacles; the outer profile constrains
// the path to board material. Distances are in mm. The returned path is nil when
// either endpoint is outside the board or no surface route can be established.
func shortestBoardSurfacePath(start,end [2]float64, profile []odb.OdbContour) (float64,[][2]float64,bool) {
	if len(profile)==0 || !pointOnBoardMaterial(start,profile) || !pointOnBoardMaterial(end,profile) { return 0,nil,false }
	nodes:=[][2]float64{start,end}
	for _,p:=range surfaceVisibilityVertices(profile) {
		if pointDistance(p,start)>1e-9 && pointDistance(p,end)>1e-9 { nodes=append(nodes,p) }
	}
	// Bound worst-case O(V^2 * profileEdges) visibility checks on highly
	// tessellated mechanical profiles. The caller still emits the universal
	// Euclidean lower-bound warning when this estimate is unavailable.
	if len(nodes)>128 { return 0,nil,false }
	if len(nodes)==2 {
		if surfaceSegmentVisible(start,end,profile) { return pointDistance(start,end),[][2]float64{start,end},true }
		return 0,nil,false
	}
	const inf=math.MaxFloat64
	dist:=make([]float64,len(nodes)); prev:=make([]int,len(nodes)); visited:=make([]bool,len(nodes))
	for i:=range dist { dist[i]=inf; prev[i]=-1 }; dist[0]=0
	q:=&pathQueue{{point:start,distance:0,index:0}}; heap.Init(q)
	for q.Len()>0 {
		cur:=heap.Pop(q).(pathNode); u:=cur.node
		if visited[u] { continue }; visited[u]=true
		if u==1 { break }
		for v:=range nodes {
			if v==u || visited[v] || !surfaceSegmentVisible(nodes[u],nodes[v],profile) { continue }
			nd:=dist[u]+pointDistance(nodes[u],nodes[v])
			if nd+1e-10<dist[v] { dist[v]=nd; prev[v]=u; heap.Push(q,pathNode{point:nodes[v],distance:nd,node:v}) }
		}
	}
	if dist[1]==inf { return 0,nil,false }
	path:=[][2]float64{}
	for at:=1;at>=0;at=prev[at] { path=append(path,nodes[at]); if at==0 { break }; if prev[at]<0 { return 0,nil,false } }
	for i,j:=0,len(path)-1;i<j;i,j=i+1,j-1 { path[i],path[j]=path[j],path[i] }
	return dist[1],path,true
}

func pointOnBoardMaterial(p [2]float64, profile []odb.OdbContour) bool {
	inside:=false
	for _,c:=range profile {
		ring:=contourPoints(c)
		if len(ring)<3 { continue }
		if pointOnRingBoundary(p,ring) {
			if strings.EqualFold(c.Type,"I") { inside=true }
			continue // the physical profile edge is traversable
		}
		if pointInRingStrict(p,ring) {
			if strings.EqualFold(c.Type,"H") { return false }
			if strings.EqualFold(c.Type,"I") { inside=true }
		}
	}
	return inside
}
func pointOnRingBoundary(p [2]float64, ring [][2]float64) bool {
	for i,a:=range ring { if pointOnSegment(p,a,ring[(i+1)%len(ring)]) { return true } }
	return false
}

func surfaceSegmentVisible(a,b [2]float64, profile []odb.OdbContour) bool {
	// A routed cut-out that touches the outer profile must not create a
	// zero-width topological bridge between the two sides of the cut.
	if pointOnHoleOuterIntersection(a,profile) || pointOnHoleOuterIntersection(b,profile) { return false }
	// Split the candidate segment at every profile-edge intersection and test
	// one point in each open interval. Unlike raster sampling, this cannot step
	// over a narrow routed slot or a small board-profile notch.
	ts:=[]float64{0,1}
	dx,dy:=b[0]-a[0],b[1]-a[1]
	for _,c:=range profile {
		ring:=contourPoints(c)
		for i,p:=range ring {
			q:=ring[(i+1)%len(ring)]
			ex,ey:=q[0]-p[0],q[1]-p[1]
			den:=dx*ey-dy*ex
			if math.Abs(den)>1e-12 {
				t:=((p[0]-a[0])*ey-(p[1]-a[1])*ex)/den
				u:=((p[0]-a[0])*dy-(p[1]-a[1])*dx)/den
				if t>1e-10 && t<1-1e-10 && u>=-1e-10 && u<=1+1e-10 { ts=append(ts,t) }
			} else if math.Abs((p[0]-a[0])*dy-(p[1]-a[1])*dx)<=1e-9 {
				denom:=dx*dx+dy*dy
				if denom>1e-20 {
					for _,v:=range [][2]float64{p,q} {
						t:=((v[0]-a[0])*dx+(v[1]-a[1])*dy)/denom
						if t>1e-10 && t<1-1e-10 { ts=append(ts,t) }
					}
				}
			}
		}
	}
	sort.Float64s(ts)
	for i:=0;i+1<len(ts);i++ {
		if ts[i+1]-ts[i]<=1e-12 { continue }
		t:=(ts[i]+ts[i+1])/2
		p:=[2]float64{a[0]+dx*t,a[1]+dy*t}
		if !pointOnBoardMaterial(p,profile) { return false }
	}
	return true
}

func contourPoints(c odb.OdbContour) [][2]float64 {
	out:=make([][2]float64,0,len(c.Points))
	for _,p:=range c.Points { if len(p)>=2 { out=append(out,[2]float64{p[0],p[1]}) } }
	return out
}
func pointInRingStrict(p [2]float64, ring [][2]float64) bool {
	inside:=false
	for i,a:=range ring {
		b:=ring[(i+1)%len(ring)]
		if pointOnSegment(p,a,b) { return false }
		if (a[1]>p[1])!=(b[1]>p[1]) && p[0]<(b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])+a[0] { inside=!inside }
	}
	return inside
}
func pointOnSegment(p,a,b [2]float64) bool {
	cross:=(p[0]-a[0])*(b[1]-a[1])-(p[1]-a[1])*(b[0]-a[0])
	if math.Abs(cross)>1e-9 { return false }
	dot:=(p[0]-a[0])*(p[0]-b[0])+(p[1]-a[1])*(p[1]-b[1])
	return dot<=1e-9
}
func pointDistance(a,b [2]float64) float64 { return math.Hypot(a[0]-b[0],a[1]-b[1]) }
func finitePoint(p [2]float64) bool { return !math.IsNaN(p[0])&&!math.IsNaN(p[1])&&!math.IsInf(p[0],0)&&!math.IsInf(p[1],0) }


// primitiveSurfaceEndpoints returns closest points on the copper boundaries of
// two primitives. Tracks/arcs are represented by their centerline and expanded
// by half-width; pads and surfaces use their explicit polygon boundaries.
func primitiveSurfaceEndpoints(a,b primitive) ([2]float64,[2]float64,bool) {
	type edge struct { a,b [2]float64; radius float64 }
	edges:=func(p primitive) []edge {
		out:=[]edge{}
		if len(p.contours)>0 {
			for _,ring:=range p.contours {
				if len(ring)<2 { continue }
				for i,v:=range ring { out=append(out,edge{a:v,b:ring[(i+1)%len(ring)]}) }
			}
			return out
		}
		path:=primitivePath(p)
		for i:=0;i+1<len(path);i++ { out=append(out,edge{a:path[i],b:path[i+1],radius:p.r}) }
		return out
	}
	ea,eb:=edges(a),edges(b)
	best:=math.Inf(1)
	var bestA,bestB [2]float64
	for _,x:=range ea { for _,y:=range eb {
		pa,pb:=segmentClosest(x.a[0],x.a[1],x.b[0],x.b[1],y.a[0],y.a[1],y.b[0],y.b[1])
		dx,dy:=pb[0]-pa[0],pb[1]-pa[1]
		d:=math.Hypot(dx,dy)
		if d<best {
			best=d
			if d>1e-12 {
				ux,uy:=dx/d,dy/d
				bestA=[2]float64{pa[0]+ux*x.radius,pa[1]+uy*x.radius}
				bestB=[2]float64{pb[0]-ux*y.radius,pb[1]-uy*y.radius}
			} else { bestA,bestB=pa,pb }
		}
	} }
	return bestA,bestB,!math.IsInf(best,1) && finitePoint(bestA) && finitePoint(bestB)
}


// surfaceVisibilityVertices keeps only polygon vertices where a shortest path
// may need to turn: convex corners of cut-outs and reflex corners of the board
// outline. Convex outer corners and reflex hole corners cannot improve a
// shortest path through the free surface.
func surfaceVisibilityVertices(profile []odb.OdbContour) [][2]float64 {
	out:=[][2]float64{}
	seen:=map[[2]int64]bool{}
	for _,contour:=range profile {
		ring:=contourPoints(contour)
		if len(ring)<3 { continue }
		area2:=0.0
		for i,p:=range ring { q:=ring[(i+1)%len(ring)]; area2+=p[0]*q[1]-q[0]*p[1] }
		if math.Abs(area2)<1e-12 { continue }
		for i,p:=range ring {
			prev:=ring[(i+len(ring)-1)%len(ring)]
			next:=ring[(i+1)%len(ring)]
			cross:=(p[0]-prev[0])*(next[1]-p[1])-(p[1]-prev[1])*(next[0]-p[0])
			if math.Abs(cross)<1e-10 { continue }
			isHole:=strings.EqualFold(contour.Type,"H")
			turnsTowardObstacle:=cross*area2>0
			if (!isHole && turnsTowardObstacle) || (isHole && !turnsTowardObstacle) { continue }
			key:=[2]int64{int64(math.Round(p[0]*1e8)),int64(math.Round(p[1]*1e8))}
			if !seen[key] { seen[key]=true; out=append(out,p) }
		}
	}
	return out
}


func pointOnHoleOuterIntersection(p [2]float64, profile []odb.OdbContour) bool {
	onOuter,onHole:=false,false
	for _,contour:=range profile {
		if !pointOnRingBoundary(p,contourPoints(contour)) { continue }
		if strings.EqualFold(contour.Type,"I") { onOuter=true }
		if strings.EqualFold(contour.Type,"H") { onHole=true }
	}
	return onOuter && onHole
}
