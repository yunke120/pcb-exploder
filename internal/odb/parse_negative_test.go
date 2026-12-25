package odb

import "testing"

func TestParseNegativeCopperLayerReconstructsImageAndSkipsNetAssignment(t *testing.T) {
	profile := `UNITS=MM
S P 0
OB 0 0 I
OS 10 0
OS 10 10
OS 0 10
OS 0 0
OE
SE`
	matrix := `STEP {
NAME=pcb
}
LAYER {
ROW=1
TYPE=POWER_GROUND
NAME=plane
POLARITY=NEGATIVE
}`
	features := `$1 square157.48
P 0.1968503937 0.1968503937 1 P 0 0
`
	edadata := `UNITS=MM
LYR drill plane
NET GND
SNT PLN S C 0
FID L 1 0
`
	parsedProfile, profileComplete := parseProfileContours(profile)
	if !profileComplete || len(parsedProfile) == 0 { t.Fatalf("test profile itself is incomplete: %+v", parsedProfile) }
	design, err := Parse([]FileEntry{
		{Path:"job/matrix/matrix",Bytes:[]byte(matrix)},
		{Path:"job/steps/pcb/profile",Bytes:[]byte(profile)},
		{Path:"job/steps/pcb/layers/plane/features",Bytes:[]byte(features)},
		{Path:"job/steps/pcb/eda/data",Bytes:[]byte(edadata)},
	})
	if err != nil { t.Fatal(err) }
	if len(design.Layers)!=1 { t.Fatalf("expected one layer, got %d",len(design.Layers)) }
	layer:=design.Layers[0]
	if !layer.CopperGeometryReconstructed { t.Fatalf("negative copper geometry was not reconstructed: %s (profile=%+v incomplete=%v)",layer.CopperGeometryError,design.ProfileContours,design.ProfileGeometryIncomplete) }
	if layer.Nets != nil { t.Fatal("negative-layer laminate features must not be treated as copper nets") }
	if design.EDAData==nil || len(design.EDAData.Nets)!=1 || design.EDAData.Nets[0].Subnets[0].Features[0].Type!="L" { t.Fatalf("EDA data references were not retained: %+v",design.EDAData) }
	if len(layer.CopperContours)<2 { t.Fatalf("expected board outline plus a clearance hole, got %+v",layer.CopperContours) }
	if !regionContains(t,layer.CopperContours,1,1) { t.Fatal("board background should be copper") }
	if regionContains(t,layer.CopperContours,5,5) { t.Fatal("positive laminate pad feature should become a copper clearance") }
}


func TestParsePositiveCopperLayerReconstructsNegativeClearanceFeature(t *testing.T) {
	matrix:=`STEP {
NAME=pcb
}
LAYER {
ROW=1
TYPE=SIGNAL
NAME=top
POLARITY=POSITIVE
}`
	features:=`$1 square157.48
$2 square50.8
P 0.1968503937 0.1968503937 1 P 0 0
P 0.1968503937 0.1968503937 2 N 0 0
`
	design,err:=Parse([]FileEntry{{Path:"job/matrix/matrix",Bytes:[]byte(matrix)},{Path:"job/steps/pcb/layers/top/features",Bytes:[]byte(features)}})
	if err!=nil { t.Fatal(err) }
	if len(design.Layers)!=1 { t.Fatalf("expected one copper layer, got %d",len(design.Layers)) }
	layer:=design.Layers[0]
	if !layer.CopperGeometryReconstructed { t.Fatalf("positive P/N copper image was not reconstructed: %s",layer.CopperGeometryError) }
	if regionContains(t,layer.CopperContours,5,5) { t.Fatal("N-polarity clearance must be absent from final copper image") }
	if !regionContains(t,layer.CopperContours,3.5,5) { t.Fatal("positive copper outside the N clearance should remain") }
}
