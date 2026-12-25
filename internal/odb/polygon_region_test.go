package odb

import (
	"math"
	"testing"
)

func regionFloat(v float64) *float64 { return &v }

func regionContains(t *testing.T, contours []OdbContour, x, y float64) bool {
	t.Helper()
	geom, err := contoursToGeom(contours)
	if err != nil { t.Fatalf("invalid region contours: %v", err) }
	for _, polygon := range geom {
		if len(polygon)==0 || !pointInPoly(polygon[0],x,y) { continue }
		inHole:=false
		for _, hole := range polygon[1:] { if pointInPoly(hole,x,y) { inHole=true; break } }
		if !inHole { return true }
	}
	return false
}

func squareContour(x1,y1,x2,y2 float64, typ string) OdbContour {
	return OdbContour{Type:typ,Points:[][]float64{{x1,y1},{x2,y1},{x2,y2},{x1,y2},{x1,y1}}}
}

func TestReconstructNegativeLayerSubtractsLaminateFromBoard(t *testing.T) {
	layer:=OdbLayer{Polarity:"NEGATIVE",Symbols:map[int]OdbSymbol{
		1:{Kind:"square",W:6,H:6},2:{Kind:"square",W:2,H:2},
	},Features:[]OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:regionFloat(5),Y:regionFloat(5)},
		{Kind:"pad",Symbol:2,Polarity:"N",X:regionFloat(5),Y:regionFloat(5)},
	}}
	region,err:=ReconstructCopperRegion(layer,[]OdbContour{squareContour(0,0,10,10,"I")})
	if err!=nil { t.Fatal(err) }
	if !region.Approximate { t.Fatal("polygonized pad geometry must be marked approximate") }
	if !regionContains(t,region.Contours,1,1) { t.Fatal("background board area should remain copper") }
	if regionContains(t,region.Contours,3,3) { t.Fatal("positive laminate feature should remove copper") }
	if !regionContains(t,region.Contours,5,5) { t.Fatal("negative feature should erase laminate and restore copper") }
}

func TestReconstructNegativeLayerPreservesBoardCutout(t *testing.T) {
	profile:=[]OdbContour{squareContour(0,0,10,10,"I"),squareContour(4,4,6,6,"H")}
	region,err:=ReconstructCopperRegion(OdbLayer{Polarity:"NEGATIVE"},profile)
	if err!=nil { t.Fatal(err) }
	if !regionContains(t,region.Contours,2,2) { t.Fatal("board copper outside profile cutout was lost") }
	if regionContains(t,region.Contours,5,5) { t.Fatal("profile cutout must remain non-copper") }
}

func TestReconstructPositiveLayerAppliesFeatureClearanceInOrder(t *testing.T) {
	layer:=OdbLayer{Polarity:"POSITIVE",Symbols:map[int]OdbSymbol{
		1:{Kind:"square",W:6,H:6},2:{Kind:"square",W:2,H:2},
	},Features:[]OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:regionFloat(5),Y:regionFloat(5)},
		{Kind:"pad",Symbol:2,Polarity:"N",X:regionFloat(5),Y:regionFloat(5)},
	}}
	region,err:=ReconstructCopperRegion(layer,nil)
	if err!=nil { t.Fatal(err) }
	if !regionContains(t,region.Contours,3,3) || regionContains(t,region.Contours,5,5) { t.Fatalf("positive feature polarity composition is wrong: %+v",region.Contours) }
}

func TestReconstructNegativeLayerRequiresProfile(t *testing.T) {
	_,err:=ReconstructCopperRegion(OdbLayer{Polarity:"NEGATIVE"},nil)
	if err==nil { t.Fatal("negative layer without board profile must fail closed") }
}

func TestReconstructNegativeLayerBuffersLineGeometry(t *testing.T) {
	layer:=OdbLayer{Polarity:"NEGATIVE",Symbols:map[int]OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]OdbFeature{
		{Kind:"line",Symbol:1,Polarity:"P",X1:regionFloat(2),Y1:regionFloat(5),X2:regionFloat(8),Y2:regionFloat(5)},
	}}
	region,err:=ReconstructCopperRegion(layer,[]OdbContour{squareContour(0,0,10,10,"I")})
	if err!=nil { t.Fatal(err) }
	if regionContains(t,region.Contours,5,5) { t.Fatal("laminate trace must subtract copper along its center") }
	if !regionContains(t,region.Contours,5,6) { t.Fatal("copper outside the trace width must remain") }
}

func TestContoursToGeomRejectsInvalidCoordinatesAndNesting(t *testing.T) {
	bad:=OdbContour{Type:"I",Points:[][]float64{{0,0},{math.NaN(),1},{1,1},{0,0}}}
	if _,err:=contoursToGeom([]OdbContour{bad});err==nil { t.Fatal("NaN coordinates must be rejected") }
	if _,err:=contoursToGeom([]OdbContour{squareContour(1,1,2,2,"H")});err==nil { t.Fatal("orphan hole must be rejected") }
}

func TestReconstructNegativeLayerPreservesDisconnectedComponents(t *testing.T) {
	profile:=[]OdbContour{
		squareContour(0,0,4,4,"I"),
		squareContour(6,0,10,4,"I"),
		squareContour(1,1,2,2,"H"),
	}
	region,err:=ReconstructCopperRegion(OdbLayer{Polarity:"NEGATIVE"},profile)
	if err!=nil { t.Fatal(err) }
	if len(region.Components)!=2 { t.Fatalf("expected two disconnected copper components, got %+v",region.Components) }
	if len(region.Components[0].Contours)==0 || len(region.Components[1].Contours)==0 { t.Fatalf("component contours missing: %+v",region.Components) }
}


func TestAssignPositiveCopperNetsMapsReconstructedComponents(t *testing.T) {
	layer:=OdbLayer{
		Polarity:"POSITIVE",
		Symbols:map[int]OdbSymbol{1:{Kind:"square",W:2,H:2}},
		Features:[]OdbFeature{
			{Kind:"pad",Symbol:1,Polarity:"P",X:regionFloat(2),Y:regionFloat(2)},
			{Kind:"pad",Symbol:1,Polarity:"P",X:regionFloat(8),Y:regionFloat(2)},
			{Kind:"pad",Symbol:1,Polarity:"N",X:regionFloat(2),Y:regionFloat(2)},
		},
		Nets:&[]Net{
			{ID:0,Name:"GND",Explicit:true,PrimitiveIdxs:[]int{0}},
			{ID:1,Name:"VIN",Explicit:true,PrimitiveIdxs:[]int{1}},
		},
		CopperComponents:[]OdbCopperComponent{
			{Index:0,Contours:[]OdbContour{squareContour(1,1,3,3,"I")}},
			{Index:1,Contours:[]OdbContour{squareContour(7,1,9,3,"I")}},
		},
	}
	warnings:=AssignPositiveCopperNets(&layer)
	if layer.CopperComponents[0].NetName!="GND" || layer.CopperComponents[1].NetName!="VIN" { t.Fatalf("component net attribution mismatch: %+v",layer.CopperComponents) }
	if len(warnings)!=0 { t.Fatalf("fully attributed components should not warn: %v",warnings) }
}

func TestAssignPositiveCopperNetsDetectsMergedDifferentNets(t *testing.T) {
	layer:=OdbLayer{
		Polarity:"POSITIVE",
		Symbols:map[int]OdbSymbol{1:{Kind:"square",W:2,H:2}},
		Features:[]OdbFeature{
			{Kind:"pad",Symbol:1,Polarity:"P",X:regionFloat(2),Y:regionFloat(2)},
			{Kind:"pad",Symbol:1,Polarity:"P",X:regionFloat(4),Y:regionFloat(2)},
		},
		Nets:&[]Net{
			{ID:0,Name:"GND",Explicit:true,PrimitiveIdxs:[]int{0}},
			{ID:1,Name:"VIN",Explicit:true,PrimitiveIdxs:[]int{1}},
		},
		CopperComponents:[]OdbCopperComponent{{Index:0,Contours:[]OdbContour{squareContour(1,1,5,3,"I")}}},
	}
	AssignPositiveCopperNets(&layer)
	if !layer.CopperComponents[0].NetConflict || len(layer.CopperComponents[0].NetNames)!=2 { t.Fatalf("merged component must preserve both net owners as a conflict: %+v",layer.CopperComponents[0]) }
}


func TestReconstructPositiveLayerSubtractsRoundThermalReliefSectors(t *testing.T) {
	sym,ok:=parseThermalSymbol("thr60x40x45x4x10")
	if !ok { t.Fatal("round thermal symbol should parse") }
	layer:=OdbLayer{Polarity:"POSITIVE",Symbols:map[int]OdbSymbol{1:sym},Features:[]OdbFeature{
		{Kind:"surface",Polarity:"P",Contours:[]OdbContour{squareContour(0,0,10,10,"I")}},
		{Kind:"pad",Symbol:1,Polarity:"N",X:regionFloat(5),Y:regionFloat(5)},
	}}
	region,err:=ReconstructCopperRegion(layer,nil)
	if err!=nil { t.Fatal(err) }
	// The first gap sector is centered at 45 degrees; a point at 0 degrees
	// remains copper, demonstrating that the symbol is not treated as a disk.
	if regionContains(t,region.Contours,5+0.45,5+0.45) { t.Fatal("N-polarity thermal sector must remove copper at its configured angle") }
	if !regionContains(t,region.Contours,5+0.635,5) { t.Fatal("copper outside the thermal gap sectors should remain") }
}

func TestReconstructPositiveLayerSubtractsSquareThermalSpokeGaps(t *testing.T) {
	sym,ok:=parseThermalSymbol("s_ths60x40x45x4x10")
	if !ok { t.Fatal("square thermal symbol should parse") }
	layer:=OdbLayer{Polarity:"POSITIVE",Symbols:map[int]OdbSymbol{1:sym},Features:[]OdbFeature{
		{Kind:"surface",Polarity:"P",Contours:[]OdbContour{squareContour(0,0,10,10,"I")}},
		{Kind:"pad",Symbol:1,Polarity:"N",X:regionFloat(5),Y:regionFloat(5)},
	}}
	region,err:=ReconstructCopperRegion(layer,nil)
	if err!=nil { t.Fatal(err) }
	if regionContains(t,region.Contours,5,5.65) { t.Fatal("N-polarity square thermal copper sector must be removed") }
	if !regionContains(t,region.Contours,5.6,5.6) { t.Fatal("45-degree spoke gap should remain copper in the surrounding plane") }
}
