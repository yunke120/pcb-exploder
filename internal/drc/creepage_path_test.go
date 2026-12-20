package drc

import (
	"math"
	"testing"

	"pcb-exploder/internal/odb"
)

func TestShortestBoardSurfacePathRoutesAroundSlot(t *testing.T) {
	profile:=[]odb.OdbContour{
		{Type:"I",Points:[][]float64{{-2,-3},{12,-3},{12,3},{-2,3}}},
		{Type:"H",Points:[][]float64{{4,-1},{6,-1},{6,1},{4,1}}},
	}
	d,path,ok:=shortestBoardSurfacePath([2]float64{0,0},[2]float64{10,0},profile)
	if !ok { t.Fatal("expected a route around the slot") }
	want:=2*math.Hypot(4,1)+2
	if math.Abs(d-want)>1e-6 { t.Fatalf("path length %.6f, want %.6f (path=%v)",d,want,path) }
	if len(path)<3 { t.Fatalf("expected a detour path, got %v",path) }
}

func TestShortestBoardSurfacePathRejectsEndpointInsideCutout(t *testing.T) {
	profile:=[]odb.OdbContour{
		{Type:"I",Points:[][]float64{{-2,-3},{12,-3},{12,3},{-2,3}}},
		{Type:"H",Points:[][]float64{{4,-1},{6,-1},{6,1},{4,1}}},
	}
	if _,_,ok:=shortestBoardSurfacePath([2]float64{5,0},[2]float64{10,0},profile); ok {
		t.Fatal("endpoint inside a routed cutout must not be treated as PCB surface")
	}
}

func TestShortestBoardSurfacePathRoutesAroundConcaveBoardNotch(t *testing.T) {
	profile:=[]odb.OdbContour{{Type:"I",Points:[][]float64{
		{0,0},{10,0},{10,10},{6,10},{6,4},{4,4},{4,10},{0,10},
	}}}
	d,path,ok:=shortestBoardSurfacePath([2]float64{2,8},[2]float64{8,8},profile)
	if !ok { t.Fatal("expected a route around the concave board notch") }
	want:=2*math.Hypot(2,4)+2
	if math.Abs(d-want)>1e-6 { t.Fatalf("path length %.6f, want %.6f (path=%v)",d,want,path) }
}

func TestShortestBoardSurfacePathDoesNotCrossSlotTouchingBoardEdge(t *testing.T) {
	profile:=[]odb.OdbContour{
		{Type:"I",Points:[][]float64{{0,0},{10,0},{10,10},{0,10}}},
		{Type:"H",Points:[][]float64{{4,0},{6,0},{6,10},{4,10}}},
	}
	if _,_,ok:=shortestBoardSurfacePath([2]float64{2,5},[2]float64{8,5},profile); ok {
		t.Fatal("slot touching both board edges must not create a zero-width surface connection")
	}
}

func TestShortestBoardSurfacePathBoundsDenseProfileComplexity(t *testing.T) {
	outer:=odb.OdbContour{Type:"I",Points:[][]float64{{0,0},{100,0},{100,100},{0,100}}}
	hole:=odb.OdbContour{Type:"H",Points:make([][]float64,130)}
	for i:=0;i<130;i++ {
		angle:=2*math.Pi*float64(i)/130
		hole.Points[i]=[]float64{50+10*math.Cos(angle),50+10*math.Sin(angle)}
	}
	if _,_,ok:=shortestBoardSurfacePath([2]float64{20,50},[2]float64{80,50},[]odb.OdbContour{outer,hole}); ok {
		t.Fatal("dense profile should use the bounded fallback rather than an unbounded visibility graph")
	}
}
