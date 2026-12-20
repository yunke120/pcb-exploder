package odb

import (
	"math"
	"testing"
)

func TestParseStandardThermalSymbols(t *testing.T) {
	tests:=[]struct{
		name string
		style string
		w,h,inner,gap float64
		spokes int
	}{
		{name:"thr60x40x45x4x10",style:"thr",w:60*milToMm,h:60*milToMm,inner:40*milToMm,gap:10*milToMm,spokes:4},
		{name:"ths60x40x45x2x8",style:"ths",w:60*milToMm,h:60*milToMm,inner:40*milToMm,gap:8*milToMm,spokes:2},
		{name:"s_tho60x40x45x4x10",style:"s_tho",w:60*milToMm,h:60*milToMm,inner:40*milToMm,gap:10*milToMm,spokes:4},
		{name:"rc_ths60x40x45x4x10x5",style:"rc_ths",w:60*milToMm,h:40*milToMm,gap:10*milToMm,spokes:4},
	}
	for _,tt:=range tests {
		t.Run(tt.name,func(t *testing.T){
			sym,ok:=parseThermalSymbol(tt.name)
			if !ok { t.Fatalf("failed to parse standard thermal symbol %q",tt.name) }
			if sym.Kind!="thermal" || sym.ThermalStyle!=tt.style || sym.ThermalSpokes!=tt.spokes { t.Fatalf("wrong thermal metadata: %+v",sym) }
			if math.Abs(sym.W-tt.w)>1e-9 || math.Abs(sym.H-tt.h)>1e-9 || math.Abs(sym.ThermalGap-tt.gap)>1e-9 { t.Fatalf("thermal dimensions were not converted from mil to mm: %+v",sym) }
			if tt.inner>0 && (sym.Inner==nil || math.Abs(*sym.Inner-tt.inner)>1e-9) { t.Fatalf("inner diameter mismatch: %+v",sym) }
		})
	}
}

func TestRoundThermalPadReconstructsSpokeGapSectors(t *testing.T) {
	sym,ok:=parseThermalSymbol("thr60x40x45x4x10")
	if !ok { t.Fatal("thermal symbol should be recognized") }
	contours:=padContours(sym)
	if len(contours)!=4 { t.Fatalf("expected four relief sectors, got %d",len(contours)) }
	if !pointInPoly(contours[0],0.45,0.45) { t.Fatal("expected a relief sector near the configured 45-degree spoke angle") }
	if pointInPoly(contours[0],0.6,0) { t.Fatal("relief sector should not occupy the 0-degree gap") }
	if len(padContours(OdbSymbol{Kind:"thermal",ThermalStyle:"s_ths",W:1,H:1}))!=0 { t.Fatal("unsupported square thermal must fail closed") }
}

func TestFeatureUnitOverridesAndThermalFamilyParameterOrder(t *testing.T) {
	metric:=parseFeatures("UNITS=MM\n$0 r120\n$1 rect3x5 I\n$2 o_ths5x3x0.5x90x4x1\n$3 rc_ths10x7x90x4x2x1xr2x123\nP 1 2 0 P 0 0")
	if math.Abs(metric.symbols[0].W-0.12)>1e-9 { t.Fatalf("MM default symbol unit must be micron: %+v",metric.symbols[0]) }
	if math.Abs(metric.symbols[1].W-3*milToMm)>1e-9 || math.Abs(metric.symbols[1].H-5*milToMm)>1e-9 { t.Fatalf("I suffix must override MM and use mil: %+v",metric.symbols[1]) }
	oval:=metric.symbols[2]
	if oval.Kind!="thermal" || oval.ThermalStyle!="o_ths" || oval.ThermalSpokes!=4 || math.Abs(oval.ThermalAngle-90)>1e-9 || math.Abs(oval.ThermalLineWidth-0.0005)>1e-9 || math.Abs(oval.ThermalGap-0.001)>1e-9 { t.Fatalf("oval thermal parameters were not decoded in documented order: %+v",oval) }
	rounded:=metric.symbols[3]
	if rounded.Kind!="thermal" || math.Abs(rounded.ThermalLineWidth-0.001)>1e-9 || math.Abs(rounded.ThermalCornerRadius-0.002)>1e-9 || rounded.ThermalCorners!="123" { t.Fatalf("rounded rectangle thermal metadata missing: %+v",rounded) }
}

func TestMalformedThermalPrefixDoesNotDowngradeToUnknownPad(t *testing.T) {
	sym:=parseSymbolWithScale("o_ths5x3x0.5x90x90x1",micronToMm)
	if sym.Kind!="thermal" { t.Fatalf("malformed thermal must remain explicitly unsupported thermal, got %+v",sym) }
}

func TestSquareThermalPadReconstructsFourCopperSectors(t *testing.T) {
	sym,ok:=parseThermalSymbol("s_ths60x40x45x4x10")
	if !ok { t.Fatal("square thermal should parse") }
	contours:=padContours(sym)
	if len(contours)!=4 { t.Fatalf("expected four disconnected square thermal sectors, got %d",len(contours)) }
	contains:=func(x,y float64) bool { for _,p:=range contours { if pointInPoly(p,x,y) { return true } }; return false }
	if !contains(0,0.65) { t.Fatal("top copper sector should remain between the inner and outer square") }
	if contains(0.6,0.6) { t.Fatal("45-degree spoke gap should be removed from the copper image") }
}

func TestSquareRoundThermalUsesCircularInnerClearance(t *testing.T) {
	sym,ok:=parseThermalSymbol("sr_ths60x40x45x4x10")
	if !ok { t.Fatal("square-round thermal should parse") }
	contours:=padContours(sym)
	if len(contours)!=4 { t.Fatalf("expected four square-round sectors, got %d",len(contours)) }
	contains:=func(x,y float64) bool { for _,p:=range contours { if pointInPoly(p,x,y) { return true } }; return false }
	if contains(0,0) { t.Fatal("inner circular clearance must remain empty") }
	if !contains(0,0.65) { t.Fatal("square outer copper sector should remain") }
}
