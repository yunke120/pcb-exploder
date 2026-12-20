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
