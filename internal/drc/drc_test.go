package drc

import (
	"testing"

	"pcb-exploder/internal/odb"
)

func ptr(v float64) *float64 { return &v }

func TestRunReportsTrackWidthAndClearance(t *testing.T) {
	nets := []odb.Net{
		{ID: 1, Name: "VIN", Explicit: true, PrimitiveIdxs: []int{0}},
		{ID: 2, Name: "SW", Explicit: true, PrimitiveIdxs: []int{1}},
	}
	layer := odb.OdbLayer{
		Name: "TOP", Symbols: map[int]odb.OdbSymbol{1: {Kind: "round", W: 0.10, H: 0.10}},
		Features: []odb.OdbFeature{
			{Kind: "line", Symbol: 1, Polarity: "P", X1: ptr(0), Y1: ptr(0), X2: ptr(1), Y2: ptr(0)},
			{Kind: "line", Symbol: 1, Polarity: "P", X1: ptr(0), Y1: ptr(0.20), X2: ptr(1), Y2: ptr(0.20)},
		},
		Nets: &nets,
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{
		Name: "test", MinTrackWidthMM: 0.12, MinClearanceMM: 0.15,
	})
	if report.Summary.Errors != 3 {
		t.Fatalf("expected 3 violations (2 widths + 1 clearance), got %+v", report.Summary)
	}
	if report.Findings[0].Rule != "PCB-MIN-COPPER-CLEARANCE" {
		t.Fatalf("expected clearance finding first, got %s", report.Findings[0].Rule)
	}
}

func TestRunReportsCrossLayerShort(t *testing.T) {
	design := &odb.OdbDesign{ShortCircuits: []odb.ShortCircuit{{
		DrillLayer: "drill", X: 12.5, Y: 8.25, NetNames: []string{"VIN", "GND"},
	}}}
	report := Run(design, DefaultRules())
	if report.Summary.Errors != 1 || report.Findings[0].Rule != "ODB-CROSS-LAYER-SHORT" {
		t.Fatalf("unexpected short-circuit report: %+v", report)
	}
}

func TestRunUsesPerNetRules(t *testing.T) {
	nets := []odb.Net{
		{ID: 1, Name: "HV_BUS", Explicit: true, PrimitiveIdxs: []int{0}},
		{ID: 2, Name: "GND", Explicit: true, PrimitiveIdxs: []int{1}},
	}
	layer := odb.OdbLayer{
		Name: "TOP", Symbols: map[int]odb.OdbSymbol{1: {Kind: "round", W: 0.20, H: 0.20}},
		Features: []odb.OdbFeature{
			{Kind: "line", Symbol: 1, Polarity: "P", X1: ptr(0), Y1: ptr(0), X2: ptr(1), Y2: ptr(0)},
			{Kind: "line", Symbol: 1, Polarity: "P", X1: ptr(0), Y1: ptr(0.30), X2: ptr(1), Y2: ptr(0.30)},
		},
		Nets: &nets,
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{
		Name: "test", NetRules: map[string]NetRule{
			"HV_BUS": {MinTrackWidthMM: 0.25, MinClearanceMM: 0.25},
		},
	})
	if report.Summary.Errors != 2 {
		t.Fatalf("expected per-net width and clearance findings, got %+v", report.Summary)
	}
}
