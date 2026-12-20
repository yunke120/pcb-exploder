package odb

import (
	"strings"
	"testing"
)

func TestAssignNegativeCopperNetsFromPLNFIDLaminateHole(t *testing.T) {
	data,err:=parseEDAData(`LYR plane
NET GND
SNT PLN S C 0
FID L 0 0`)
	if err!=nil { t.Fatal(err) }
	layer:=OdbLayer{Name:"plane",Polarity:"NEGATIVE",Symbols:map[int]OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]OdbFeature{
		{SourceIndex:0,Kind:"pad",Symbol:1,Polarity:"P",X:floatPtrODB(5),Y:floatPtrODB(5)},
	},CopperComponents:[]OdbCopperComponent{{Index:0,Contours:[]OdbContour{
		{Type:"I",Points:[][]float64{{0,0},{10,0},{10,10},{0,10},{0,0}}},
		{Type:"H",Points:[][]float64{{4,4},{6,4},{6,6},{4,6},{4,4}}},
	}}}}
	warnings:=AssignNegativeCopperNets(&layer,data)
	if len(warnings)!=0 { t.Fatalf("unexpected mapping warnings: %v",warnings) }
	if layer.NetAssignmentSource!="eda-pln-fid-l" || layer.CopperComponents[0].NetName!="GND" { t.Fatalf("negative copper net not assigned: %+v",layer) }
}

func TestAssignNegativeCopperNetsMarksConflictingPLNOwners(t *testing.T) {
	data,err:=parseEDAData(`LYR plane
NET GND
SNT PLN S C 0
FID L 0 0
NET VIN
SNT PLN S C 0
FID L 0 0`)
	if err!=nil { t.Fatal(err) }
	layer:=OdbLayer{Name:"plane",Polarity:"NEGATIVE",Symbols:map[int]OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]OdbFeature{
		{SourceIndex:0,Kind:"pad",Symbol:1,Polarity:"P",X:floatPtrODB(5),Y:floatPtrODB(5)},
	},CopperComponents:[]OdbCopperComponent{{Index:0,Contours:[]OdbContour{
		{Type:"I",Points:[][]float64{{0,0},{10,0},{10,10},{0,10},{0,0}}},
		{Type:"H",Points:[][]float64{{4,4},{6,4},{6,6},{4,6},{4,4}}},
	}}}}
	AssignNegativeCopperNets(&layer,data)
	c:=layer.CopperComponents[0]
	if !c.NetConflict || len(c.NetNames)!=2 || c.NetName!="" { t.Fatalf("expected a multi-net component conflict: %+v",c) }
}

func floatPtrODB(v float64)*float64{return &v}

func TestAssignNegativeCopperNFeatureToCopperIsland(t *testing.T) {
	data,err:=parseEDAData(`LYR plane
NET GND
SNT PLN S C 0
FID L 0 0`)
	if err!=nil { t.Fatal(err) }
	layer:=OdbLayer{Name:"plane",Polarity:"NEGATIVE",Symbols:map[int]OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]OdbFeature{
		{SourceIndex:0,Kind:"pad",Symbol:1,Polarity:"N",X:floatPtrODB(5),Y:floatPtrODB(5)},
	},CopperComponents:[]OdbCopperComponent{{Index:0,Contours:[]OdbContour{{Type:"I",Points:[][]float64{{4.4,4.4},{5.6,4.4},{5.6,5.6},{4.4,5.6},{4.4,4.4}}}}}}}
	warnings:=AssignNegativeCopperNets(&layer,data)
	if len(warnings)!=0 { t.Fatalf("unexpected N-island mapping warnings: %v",warnings) }
	if layer.CopperComponents[0].NetName!="GND" { t.Fatalf("N copper island not mapped to PLN net: %+v",layer.CopperComponents[0]) }
}

func TestAssignNegativeCopperNetsWarnsForUnmatchedPLNFeature(t *testing.T) {
	data,err:=parseEDAData(`LYR plane
NET GND
SNT PLN S C 0
FID L 0 0`)
	if err!=nil { t.Fatal(err) }
	layer:=OdbLayer{Name:"plane",Polarity:"NEGATIVE",Symbols:map[int]OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]OdbFeature{
		{SourceIndex:0,Kind:"pad",Symbol:1,Polarity:"P",X:floatPtrODB(20),Y:floatPtrODB(20)},
	},CopperComponents:[]OdbCopperComponent{{Index:0,Contours:[]OdbContour{{Type:"I",Points:[][]float64{{0,0},{10,0},{10,10},{0,10},{0,0}}}}}}}
	warnings:=AssignNegativeCopperNets(&layer,data)
	found:=false
	for _,warning:=range warnings { if strings.Contains(warning,"does not match any reconstructed copper component") { found=true } }
	if !found { t.Fatalf("expected explicit warning for unmatched PLN FID L geometry: %v",warnings) }
}
