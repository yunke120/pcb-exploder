package odb

import (
	"encoding/json"
	"testing"
)

func TestOdbDesignJSONPreservesBoardProfileGeometry(t *testing.T) {
	original:=OdbDesign{
		ProfileContours:[]OdbContour{
			{Type:"I",Points:[][]float64{{0,0},{10,0},{10,5},{0,5}}},
			{Type:"H",Points:[][]float64{{4,1},{6,1},{6,4},{4,4}}},
		},
		ProfileGeometryIncomplete:true,
		EDADataWarnings:[]string{"unsupported FID"},
		Layers:[]OdbLayer{{Name:"GND_PLANE",CopperGeometryReconstructed:true,Attributes:map[string]string{".backdrill_penetrate_stop_layer":"L3"},CopperComponents:[]OdbCopperComponent{
			{Index:3,NetName:"GND",NetNames:[]string{"GND"},NetAssignmentSource:"eda-pln-fid-l",Contours:[]OdbContour{{Type:"I",Points:[][]float64{{1,1},{2,1},{2,2},{1,2}}}}},
			{Index:4,NetNames:[]string{"HV","GND"},NetConflict:true,Contours:[]OdbContour{{Type:"I",Points:[][]float64{{3,1},{4,1},{4,2},{3,2}}}}},
		}}},
	}
	raw,err:=json.Marshal(original)
	if err!=nil { t.Fatal(err) }
	var decoded OdbDesign
	if err:=json.Unmarshal(raw,&decoded); err!=nil { t.Fatal(err) }
	if len(decoded.ProfileContours)!=2 || decoded.ProfileContours[1].Type!="H" {
		t.Fatalf("board profile contours were lost in JSON round trip: %s",raw)
	}
	if !decoded.ProfileGeometryIncomplete {
		t.Fatalf("profile completeness flag was lost in JSON round trip: %s",raw)
	}
	if len(decoded.EDADataWarnings)!=1 || decoded.EDADataWarnings[0]!="unsupported FID" {
		t.Fatalf("EDA coverage warnings were lost in JSON round trip: %+v",decoded.EDADataWarnings)
	}
	if len(decoded.Layers)!=1 || len(decoded.Layers[0].CopperComponents)!=2 {
		t.Fatalf("reconstructed copper components were lost in JSON round trip: %s",raw)
	}
	component:=decoded.Layers[0].CopperComponents[0]
	if component.NetName!="GND" || component.NetAssignmentSource!="eda-pln-fid-l" {
		t.Fatalf("copper component network attribution was lost in JSON round trip: %+v",component)
	}
	if decoded.Layers[0].Attributes[".backdrill_penetrate_stop_layer"]!="L3" {
		t.Fatalf("layer attributes were lost in JSON round trip: %+v",decoded.Layers[0].Attributes)
	}
	if !decoded.Layers[0].CopperComponents[1].NetConflict {
		t.Fatalf("copper component conflict flag was lost in JSON round trip")
	}
}
