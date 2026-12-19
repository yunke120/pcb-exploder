package odb

import "testing"

func TestComputeEDANetsUsesExplicitCopperFIDs(t *testing.T) {
	layer:=OdbLayer{Name:"plane",Features:[]OdbFeature{
		{Kind:"pad",Polarity:"P"},{Kind:"surface",Polarity:"P"},{Kind:"surface",Polarity:"N"},
	}}
	data:=&EDAData{LayerNames:[]string{"top","plane"},Nets:[]EDANet{
		{Index:0,Name:"GND",Subnets:[]EDASubnet{{Type:"PLN",Features:[]EDAFeatureRef{{Type:"C",LayerIndex:1,LayerName:"plane",FeatureIndex:0}}}}},
		{Index:1,Name:"VIN",Subnets:[]EDASubnet{{Type:"PLN",Features:[]EDAFeatureRef{{Type:"C",LayerIndex:1,LayerName:"plane",FeatureIndex:1}}}}},
	}}
	nets,ok:=ComputeEDANets(&layer,data)
	if !ok || len(nets)!=2 { t.Fatalf("expected explicit EDA nets: ok=%v nets=%+v",ok,nets) }
	if nets[0].Name!="GND" || len(nets[0].PrimitiveIdxs)!=1 || nets[0].PrimitiveIdxs[0]!=0 { t.Fatalf("GND FID mapping incorrect: %+v",nets[0]) }
	if nets[1].Name!="VIN" || nets[1].PrimitiveIdxs[0]!=1 { t.Fatalf("VIN FID mapping incorrect: %+v",nets[1]) }
}

func TestComputeEDANetsFailsClosedForIncompleteFeatureMap(t *testing.T) {
	layer:=OdbLayer{Name:"plane",Features:[]OdbFeature{{Kind:"pad",Polarity:"P"},{Kind:"surface",Polarity:"P"}}}
	data:=&EDAData{Nets:[]EDANet{{Index:0,Name:"GND",Subnets:[]EDASubnet{{Type:"PLN",Features:[]EDAFeatureRef{{Type:"C",LayerName:"plane",FeatureIndex:0}}}}}}}
	if _,ok:=ComputeEDANets(&layer,data);ok { t.Fatal("partial EDA map must not be mixed with fallback assignments") }
}

func TestComputeEDANetsMarksFeatureAssignedToMultipleNetsAsConflict(t *testing.T) {
	layer:=OdbLayer{Name:"plane",Features:[]OdbFeature{{Kind:"pad",Polarity:"P"}}}
	data:=&EDAData{Nets:[]EDANet{
		{Index:0,Name:"GND",Subnets:[]EDASubnet{{Type:"PLN",Features:[]EDAFeatureRef{{Type:"C",LayerName:"plane",FeatureIndex:0}}}}},
		{Index:1,Name:"VIN",Subnets:[]EDASubnet{{Type:"PLN",Features:[]EDAFeatureRef{{Type:"C",LayerName:"plane",FeatureIndex:0}}}}},
	}}
	nets,ok:=ComputeEDANets(&layer,data)
	if !ok || len(nets)!=2 || !nets[0].Conflict || !nets[1].Conflict { t.Fatalf("conflicting FID assignment not detected: %+v",nets) }
}
