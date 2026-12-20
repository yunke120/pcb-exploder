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
}
