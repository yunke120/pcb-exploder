package drc

import (
	"container/heap"
	"math"
	"strings"

	"pcb-exploder/internal/odb"
)

type pathNode struct { point [2]float64; distance float64; index int }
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
	for _,c:=range profile {
		if !strings.EqualFold(c.Type,"H") { continue }
		for _,raw:=range c.Points {
			if len(raw)>=2 && finitePoint([2]float64{raw[0],raw[1]}) { nodes=append(nodes,[2]float64{raw[0],raw[1]}) }
		}
	}
	if len(nodes)==2 {
		if surfaceSegmentVisible(start,end,profile) { return pointDistance(start,end),[][2]float64{start,end},true }
		return 0,nil,false
	}
	const inf=math.MaxFloat64
	dist:=make([]float64,len(nodes)); prev:=make([]int,len(nodes)); visited:=make([]bool,len(nodes))
	for i:=range dist { dist[i]=inf; prev[i]=-1 }; dist[0]=0
	q:=&pathQueue{{point:start,distance:0,index:0}}; heap.Init(q)
	for q.Len()>0 {
		cur:=heap.Pop(q).(pathNode); u:=cur.index
		if visited[u] { continue }; visited[u]=true
		if u==1 { break }
		for v:=range nodes {
			if v==u || visited[v] || !surfaceSegmentVisible(nodes[u],nodes[v],profile) { continue }
			nd:=dist[u]+pointDistance(nodes[u],nodes[v])
			if nd+1e-10<dist[v] { dist[v]=nd; prev[v]=u; heap.Push(q,pathNode{point:nodes[v],distance:nd,index:v}) }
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
		if pointInRingStrict(p,ring) {
			if strings.EqualFold(c.Type,"H") { return false }
			if strings.EqualFold(c.Type,"I") { inside=true }
		}
	}
	return inside
}

func surfaceSegmentVisible(a,b [2]float64, profile []odb.OdbContour) bool {
	length:=pointDistance(a,b)
	steps:=int(math.Ceil(length/0.25))
	if steps<8 { steps=8 }; if steps>512 { steps=512 }
	for i:=1;i<steps;i++ {
		t:=float64(i)/float64(steps)
		p:=[2]float64{a[0]+(b[0]-a[0])*t,a[1]+(b[1]-a[1])*t}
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
