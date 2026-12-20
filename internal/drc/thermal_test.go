package drc

import (
	"strings"
	"testing"

	"pcb-exploder/internal/odb"
)

func TestUnsupportedGeometryFindingsReportsThermalRelief(t *testing.T) {
	  sym:=odb.OdbSymbol{Kind:"thermal",W:1.524,H:1.524,ThermalStyle:"o_ths",ThermalSpokes:4,ThermalGap:0.254}
	layer:=odb.OdbLayer{Name:"INNER1",Symbols:map[int]odb.OdbSymbol{1:sym},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(2),Y:ptr(3)},
	}}
	findings:=unsupportedGeometryFindings(&layer)
	if len(findings)!=1 || findings[0].Rule!="DRC-GEOMETRY-UNSUPPORTED" || !strings.Contains(findings[0].Message,"热焊盘") {
		t.Fatalf("thermal relief must produce an explicit geometry-coverage warning: %+v",findings)
	}
	invalid:=odb.OdbLayer{Name:"INNER2",Symbols:map[int]odb.OdbSymbol{1:{Kind:"thermal",ThermalStyle:"thr",W:1.5,H:1.5,ThermalSpokes:4,ThermalGap:0.2}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(2),Y:ptr(3)},
	}}
	if got:=unsupportedGeometryFindings(&invalid); len(got)!=1 || !strings.Contains(got[0].Message,"参数无效") { t.Fatalf("invalid thermal parameters must not be treated as supported: %+v",got) }
}

func TestUnsupportedGeometryFindingsAcceptsReconstructedSquareThermal(t *testing.T) {
	inner:=1.016
	sym:=odb.OdbSymbol{Kind:"thermal",W:1.524,H:1.524,Inner:&inner,ThermalStyle:"s_ths",ThermalAngle:45,ThermalSpokes:4,ThermalGap:0.254}
	layer:=odb.OdbLayer{Name:"INNER3",Symbols:map[int]odb.OdbSymbol{1:sym},Features:[]odb.OdbFeature{{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(2),Y:ptr(3)}}}
	if got:=unsupportedGeometryFindings(&layer); len(got)!=0 { t.Fatalf("supported square thermal must participate in DRC without an unsupported warning: %+v",got) }
}
