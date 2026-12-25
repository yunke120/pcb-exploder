package odb

import "testing"

func TestParseEDADataMapsSubnetsAndFeatureReferences(t *testing.T) {
	input:=`HDR Example
UNITS=MM
LYR top
 plane bottom
@0 .electrical_class
&0 POWER
NET GND ;0=0;ID=net-10
SNT PLN S C 0
FID C 1 12
FID L 1 13
SNT TRC
FID C 0 5
NET VIN
SNT VIA
FID H 2 8`
	data,err:=parseEDAData(input)
	if err!=nil { t.Fatal(err) }
	if data.Units!="MM" { t.Fatalf("units not parsed: %+v",data) }
	if len(data.LayerNames)!=3 || data.LayerNames[1]!="plane" || data.LayerNames[2]!="bottom" { t.Fatalf("LYR continuation failed: %+v",data.LayerNames) }
	if data.NetAttributeNames[0]!=".electrical_class" || data.NetAttributeText[0]!="POWER" { t.Fatalf("attribute lookup tables not parsed: %+v",data) }
	if len(data.Nets)!=2 || data.Nets[0].Name!="GND" || data.Nets[0].ID!="net-10" { t.Fatalf("NET records not parsed: %+v",data.Nets) }
	pln:=data.Nets[0].Subnets[0]
	if pln.Type!="PLN" || len(pln.Parameters)!=3 || pln.Parameters[0]!="S" { t.Fatalf("plane subnet parameters incorrect: %+v",pln) }
	if len(pln.Features)!=2 || pln.Features[0].LayerName!="plane" || pln.Features[1].Type!="L" || pln.Features[1].FeatureIndex!=13 { t.Fatalf("FID mapping incorrect: %+v",pln.Features) }
	if data.Nets[1].Subnets[0].Features[0].Type!="H" { t.Fatal("hole FID type was not preserved") }
}

func TestParseEDADataWarnsOnInvalidFeatureLayerIndex(t *testing.T) {
	data,err:=parseEDAData(`LYR top
NET GND
SNT PLN S C 0
FID C 4 12`)
	if err!=nil { t.Fatal(err) }
	if len(data.Warnings)==0 { t.Fatal("out-of-range FID layer index should be reported") }
	if data.Nets[0].Subnets[0].Features[0].LayerName!="" { t.Fatal("invalid layer index must not be assigned a name") }
}

func TestEDAFeatureAssignmentsPreserveSubnetAndFeatureKind(t *testing.T) {
	data,err:=parseEDAData(`LYR top plane
NET GND
SNT PLN S C 0
FID C 1 4
FID L 1 5`)
	if err!=nil { t.Fatal(err) }
	copper:=data.FeatureAssignments("plane","C")
	if len(copper[4])!=1 || copper[4][0].NetName!="GND" || copper[4][0].SubnetType!="PLN" { t.Fatalf("copper feature assignment lost: %+v",copper) }
	laminate:=data.FeatureAssignments("plane","L")
	if len(laminate[5])!=1 || laminate[5][0].FeatureType!="L" { t.Fatalf("laminate feature assignment lost: %+v",laminate) }
}

func TestPlaneFeatureAssignmentsOnlyReturnsLaminateFIDFromPLNSubnets(t *testing.T) {
	data,err:=parseEDAData(`LYR plane top
NET GND
SNT PLN S C 0
FID L 0 4
FID C 0 5
SNT TOP
FID L 0 6
NET VIN
SNT PLN S C 0
FID L 0 7`)
	if err!=nil { t.Fatal(err) }
	assignments:=data.PlaneFeatureAssignments("plane")
	if len(assignments)!=2 || len(assignments[4])!=1 || assignments[4][0].NetName!="GND" || assignments[7][0].NetName!="VIN" {
		t.Fatalf("unexpected PLN FID L assignments: %+v",assignments)
	}
	if _,ok:=assignments[5];ok { t.Fatal("FID C must not be treated as laminate on a negative layer") }
	if _,ok:=assignments[6];ok { t.Fatal("non-PLN subnet FID L must not assign a plane component") }
}

func TestBuildViaConnectivityIncludesEDAFeatureHoleNetNames(t *testing.T) {
	topNets:=[]Net{{ID:0,Name:"GND",PrimitiveIdxs:[]int{0},Explicit:true}}
	bottomNets:=[]Net{{ID:0,Name:"VIN",PrimitiveIdxs:[]int{0},Explicit:true}}
	layers:=[]OdbLayer{
		{Name:"top",Type:"SIGNAL",Nets:&topNets,Features:[]OdbFeature{{Kind:"pad",Polarity:"P",X:floatPtrODB(5),Y:floatPtrODB(5)}}},
		{Name:"bottom",Type:"SIGNAL",Nets:&bottomNets,Features:[]OdbFeature{{Kind:"pad",Polarity:"P",X:floatPtrODB(5),Y:floatPtrODB(5)}}},
		{Name:"drill",Type:"DRILL",StartName:"top",EndName:"bottom",Features:[]OdbFeature{{SourceIndex:0,Kind:"pad",DrillType:" PTH ",X:floatPtrODB(5),Y:floatPtrODB(5)}}},
	}
	eda:=&EDAData{Nets:[]EDANet{{Index:0,Name:"GND",Subnets:[]EDASubnet{{Features:[]EDAFeatureRef{{Type:"H",LayerName:"drill",FeatureIndex:0}}}}}}}
	links,shorts:=buildViaConnectivity(layers,[]MatrixLayer{{Row:1,Name:"top"},{Row:2,Name:"bottom"}},eda)
	if len(links)!=1 { t.Fatalf("expected one via link, got %+v",links) }
	if len(links[0].HoleNetNames)!=1 || links[0].HoleNetNames[0]!="GND" { t.Fatalf("expected FID H net label in via link: %+v",links[0]) }
	if len(shorts)!=1 || len(shorts[0].NetNames)!=2 || shorts[0].NetNames[0]!="GND" || shorts[0].NetNames[1]!="VIN" {
		t.Fatalf("EDA FID H net must be compared with layer pad nets: %+v",shorts)
	}
}

func TestBuildViaConnectivityIncludesTouchingNegativePlaneCopperComponent(t *testing.T) {
	topNets:=[]Net{{ID:0,Name:"GND",PrimitiveIdxs:[]int{0},Explicit:true}}
	bottomNets:=[]Net{{ID:0,Name:"GND",PrimitiveIdxs:[]int{0},Explicit:true}}
	rowTop,rowPlane,rowBottom:=1,2,3
	layers:=[]OdbLayer{
		{Name:"top",Type:"SIGNAL",Row:&rowTop,Nets:&topNets,Features:[]OdbFeature{{Kind:"pad",Symbol:1,Polarity:"P",X:floatPtrODB(5),Y:floatPtrODB(5)}}},
		{Name:"plane",Type:"POWER_GROUND",Row:&rowPlane,Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperComponents:[]OdbCopperComponent{{Index:0,NetName:"HV_BUS",NetNames:[]string{"HV_BUS"},Contours:[]OdbContour{
			{Type:"I",Points:[][]float64{{0,0},{10,0},{10,10},{0,10},{0,0}}},
			{Type:"H",Points:[][]float64{{4.8,4.8},{5.2,4.8},{5.2,5.2},{4.8,5.2},{4.8,4.8}}},
		}}}},
		{Name:"bottom",Type:"SIGNAL",Row:&rowBottom,Nets:&bottomNets,Features:[]OdbFeature{{Kind:"pad",Symbol:1,Polarity:"P",X:floatPtrODB(5),Y:floatPtrODB(5)}}},
		{Name:"drill",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]OdbFeature{{SourceIndex:0,Kind:"pad",Symbol:1,DrillType:"plated",X:floatPtrODB(5),Y:floatPtrODB(5)}}},
	}
	links,shorts:=buildViaConnectivity(layers,[]MatrixLayer{{Row:1,Name:"top"},{Row:2,Name:"plane"},{Row:3,Name:"bottom"}},nil)
	if len(links)!=1 || len(links[0].Pads)!=3 { t.Fatalf("expected via link to include both outer pads and negative plane copper component: %+v",links) }
	if links[0].Pads[1].ComponentIndex==nil || *links[0].Pads[1].ComponentIndex!=0 { t.Fatalf("negative plane component reference missing: %+v",links[0].Pads) }
	if len(shorts)!=1 || len(shorts[0].NetNames)!=2 { t.Fatalf("different net on touching negative plane must produce a via short: %+v",shorts) }
}

func TestBuildViaConnectivityDoesNotTieNegativePlaneAcrossAntipadGap(t *testing.T) {
	topNets:=[]Net{{ID:0,Name:"GND",PrimitiveIdxs:[]int{0},Explicit:true}}
	bottomNets:=[]Net{{ID:0,Name:"GND",PrimitiveIdxs:[]int{0},Explicit:true}}
	rowTop,rowPlane,rowBottom:=1,2,3
	layers:=[]OdbLayer{
		{Name:"top",Type:"SIGNAL",Row:&rowTop,Nets:&topNets,Features:[]OdbFeature{{Kind:"pad",Symbol:1,Polarity:"P",X:floatPtrODB(5),Y:floatPtrODB(5)}}},
		{Name:"plane",Type:"POWER_GROUND",Row:&rowPlane,Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperComponents:[]OdbCopperComponent{{Index:0,NetName:"HV_BUS",NetNames:[]string{"HV_BUS"},Contours:[]OdbContour{
			{Type:"I",Points:[][]float64{{0,0},{10,0},{10,10},{0,10},{0,0}}},
			{Type:"H",Points:[][]float64{{4.5,4.5},{5.5,4.5},{5.5,5.5},{4.5,5.5},{4.5,4.5}}},
		}}}},
		{Name:"bottom",Type:"SIGNAL",Row:&rowBottom,Nets:&bottomNets,Features:[]OdbFeature{{Kind:"pad",Symbol:1,Polarity:"P",X:floatPtrODB(5),Y:floatPtrODB(5)}}},
		{Name:"drill",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]OdbFeature{{SourceIndex:0,Kind:"pad",Symbol:1,DrillType:"plated",X:floatPtrODB(5),Y:floatPtrODB(5)}}},
	}
	links,shorts:=buildViaConnectivity(layers,[]MatrixLayer{{Row:1,Name:"top"},{Row:2,Name:"plane"},{Row:3,Name:"bottom"}},nil)
	if len(links)!=1 || len(links[0].Pads)!=2 || len(shorts)!=0 { t.Fatalf("antipad gap must not be treated as an electrical via tie: links=%+v shorts=%+v",links,shorts) }
}

func TestMergeNetNamesIncludesEDANetsAndDeduplicatesCaseInsensitively(t *testing.T) {
	data := &EDAData{Nets: []EDANet{
		{Name: "PWR"},
		{Name: "GND"},
		{Name: "pwr"},
		{Name: "SENSE"},
	}}
	got := mergeNetNames([]string{"PWR", "VIN"}, data)
	want := []string{"PWR", "VIN", "GND", "SENSE"}
	if len(got) != len(want) {
		t.Fatalf("unexpected merged net names: got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unexpected merged net names: got %v want %v", got, want)
		}
	}
}
