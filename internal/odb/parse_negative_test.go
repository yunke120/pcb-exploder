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
	design, err := Parse([]FileEntry{
		{Path:"job/matrix/matrix",Bytes:[]byte(matrix)},
		{Path:"job/steps/pcb/profile",Bytes:[]byte(profile)},
		{Path:"job/steps/pcb/layers/plane/features",Bytes:[]byte(features)},
	})
	if err != nil { t.Fatal(err) }
	if len(design.Layers)!=1 { t.Fatalf("expected one layer, got %d",len(design.Layers)) }
	layer:=design.Layers[0]
	if !layer.CopperGeometryReconstructed { t.Fatalf("negative copper geometry was not reconstructed: %s",layer.CopperGeometryError) }
	if layer.Nets != nil { t.Fatal("negative-layer laminate features must not be treated as copper nets") }
	if len(layer.CopperContours)<2 { t.Fatalf("expected board outline plus a clearance hole, got %+v",layer.CopperContours) }
	if !regionContains(t,layer.CopperContours,1,1) { t.Fatal("board background should be copper") }
	if regionContains(t,layer.CopperContours,5,5) { t.Fatal("positive laminate pad feature should become a copper clearance") }
}
