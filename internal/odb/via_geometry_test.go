package odb

import "testing"

func TestBuildViaConnectivityDoesNotTreatPositiveLayerClearanceAsCopper(t *testing.T) {
	component:=OdbCopperComponent{Index:0,NetName:"GND",NetNames:[]string{"GND"},Contours:[]OdbContour{
		squareContour(0,0,10,10,"I"),
		squareContour(4.5,4.5,5.5,5.5,"H"),
	}}
	top:=OdbLayer{Name:"top",Type:"SIGNAL",Polarity:"POSITIVE",CopperGeometryReconstructed:true,CopperComponents:[]OdbCopperComponent{component}}
	bottomNets:=[]Net{{ID:0,Name:"GND",Explicit:true,PrimitiveIdxs:[]int{0}}}
	bottom:=OdbLayer{Name:"bottom",Type:"SIGNAL",Polarity:"POSITIVE",Symbols:map[int]OdbSymbol{2:{Kind:"round",W:1,H:1}},Features:[]OdbFeature{
		{Kind:"pad",Symbol:2,Polarity:"P",X:regionFloat(5),Y:regionFloat(5)},
	},Nets:&bottomNets}
	drill:=OdbLayer{Name:"drill",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]OdbFeature{
		{Kind:"pad",Symbol:1,DrillType:"plated",X:regionFloat(5),Y:regionFloat(5)},
	}}
	links,shorts:=buildViaConnectivity([]OdbLayer{top,bottom,drill},[]MatrixLayer{{Row:1,Name:"top"},{Row:2,Name:"bottom"}},nil)
	if len(links)!=0 || len(shorts)!=0 { t.Fatalf("via centered in a reconstructed clearance must not connect to positive copper: links=%+v shorts=%+v",links,shorts) }
}

func TestBuildViaConnectivityIncludesPositiveReconstructedCopperComponent(t *testing.T) {
	component:=OdbCopperComponent{Index:0,NetName:"GND",NetNames:[]string{"GND"},Contours:[]OdbContour{squareContour(0,0,10,10,"I")}}
	top:=OdbLayer{Name:"top",Type:"SIGNAL",Polarity:"POSITIVE",CopperGeometryReconstructed:true,CopperComponents:[]OdbCopperComponent{component}}
	bottomNets:=[]Net{{ID:0,Name:"GND",Explicit:true,PrimitiveIdxs:[]int{0}}}
	bottom:=OdbLayer{Name:"bottom",Type:"SIGNAL",Polarity:"POSITIVE",Symbols:map[int]OdbSymbol{2:{Kind:"round",W:1,H:1}},Features:[]OdbFeature{
		{Kind:"pad",Symbol:2,Polarity:"P",X:regionFloat(5),Y:regionFloat(5)},
	},Nets:&bottomNets}
	drill:=OdbLayer{Name:"drill",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]OdbFeature{
		{Kind:"pad",Symbol:1,DrillType:"plated",X:regionFloat(5),Y:regionFloat(5)},
	}}
	links,_:=buildViaConnectivity([]OdbLayer{top,bottom,drill},[]MatrixLayer{{Row:1,Name:"top"},{Row:2,Name:"bottom"}},nil)
	if len(links)!=1 { t.Fatalf("expected a via link through reconstructed positive copper, got %+v",links) }
	found:=false
	for _,ref:=range links[0].Pads { if ref.LayerName=="top" && ref.ComponentIndex!=nil && *ref.ComponentIndex==0 && ref.NetName=="GND" { found=true } }
	if !found { t.Fatalf("expected reconstructed copper component reference on top layer: %+v",links[0].Pads) }
}
