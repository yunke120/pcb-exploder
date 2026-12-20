package drc

import (
	"strings"
	"testing"

	"pcb-exploder/internal/odb"
)

func TestUnsupportedGeometryFindingsReportsThermalRelief(t *testing.T) {
	 sym:=odb.OdbSymbol{Kind:"thermal",W:1.524,H:1.016,ThermalStyle:"s_ths",ThermalSpokes:4,ThermalGap:0.254}
	layer:=odb.OdbLayer{Name:"INNER1",Symbols:map[int]odb.OdbSymbol{1:sym},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(2),Y:ptr(3)},
	}}
	findings:=unsupportedGeometryFindings(&layer)
	if len(findings)!=1 || findings[0].Rule!="DRC-GEOMETRY-UNSUPPORTED" || !strings.Contains(findings[0].Message,"热焊盘") {
		t.Fatalf("thermal relief must produce an explicit geometry-coverage warning: %+v",findings)
	}
}
