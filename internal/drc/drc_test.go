package drc

import (
	"testing"
	"math"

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

func TestRunUsesNetClassWidthAndClearanceMatrix(t *testing.T) {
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
	rules := Rules{
		Name: "company",
		NetClassAssignments: map[string]string{"HV_BUS": "HIGH_VOLTAGE", "GND": "RETURN"},
		NetClasses: map[string]NetClassRule{
			"HIGH_VOLTAGE": {MinTrackWidthMM: 0.25, WorkingVoltageV: 270, DesignCurrentA: 8, CopperThicknessUM: 70},
			"RETURN": {MinTrackWidthMM: 0.10},
		},
		ClearanceMatrix: map[string]map[string]float64{
			"HIGH_VOLTAGE": {"RETURN": 0.25},
			"RETURN": {"HIGH_VOLTAGE": 0.25},
		},
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, rules)
	if report.Summary.Errors != 2 {
		t.Fatalf("expected class-based width and matrix clearance findings, got %+v", report.Summary)
	}
	var width, clearance bool
	for _, finding := range report.Findings {
		if finding.Rule == "PCB-MIN-TRACK-WIDTH" && finding.NetA == "HV_BUS" && math.Abs(finding.RequiredMM-0.25) < 1e-9 { width = true }
		if finding.Rule == "PCB-MIN-COPPER-CLEARANCE" && math.Abs(finding.RequiredMM-0.25) < 1e-9 { clearance = true }
	}
	if !width || !clearance { t.Fatalf("missing expected class-based findings: %+v", report.Findings) }
}

func TestClearanceMatrixContributesToCandidateSearchRange(t *testing.T) {
	rules := Rules{ClearanceMatrix: map[string]map[string]float64{"A": {"B": 1.25}}}
	if got := maximumClearanceRequirement(rules); math.Abs(got-1.25) > 1e-9 {
		t.Fatalf("expected matrix maximum 1.25 mm, got %.4f", got)
	}
}

func TestRunWarnsWhenHighVoltageAndCurrentInputsAreIncomplete(t *testing.T) {
	report := Run(&odb.OdbDesign{}, Rules{
		Name: "company",
		NetClasses: map[string]NetClassRule{
			"HV_POWER": {WorkingVoltageV: 270, DesignCurrentA: 10},
		},
	})
	if report.Summary.Warnings != 2 {
		t.Fatalf("expected two configuration warnings for incomplete HV/current rules, got %+v", report.Summary)
	}
	var hv, current bool
	for _, finding := range report.Findings {
		if finding.Rule == "PCB-HV-INSULATION-RULE-INCOMPLETE" { hv = true }
		if finding.Rule == "PCB-CURRENT-CAPACITY-RULE-INCOMPLETE" { current = true }
	}
	if !hv || !current { t.Fatalf("expected HV and current rule warnings, got %+v", report.Findings) }
}


func TestRunWarnsForCopperGeometryNotCoveredByClearanceEngine(t *testing.T) {
	nets := []odb.Net{{ID: 1, Name: "HV", Explicit: true, PrimitiveIdxs: []int{0, 1, 2}}}
	layer := odb.OdbLayer{
		Name: "TOP",
		Symbols: map[int]odb.OdbSymbol{
			1: {Kind: "rect", W: 1, H: 0.5},
			2: {Kind: "round", W: 0.2, H: 0.2},
		},
		Features: []odb.OdbFeature{
			{Kind: "pad", Symbol: 1, Polarity: "P", X: ptr(1), Y: ptr(1)},
			{Kind: "arc", Symbol: 2, Polarity: "P", X1: ptr(0), Y1: ptr(0), X2: ptr(1), Y2: ptr(1), Cx: ptr(0), Cy: ptr(1)},
			{Kind: "surface", Polarity: "P", Poly: [][]float64{{0, 0}, {1, 0}, {1, 1}}},
		},
		Nets: &nets,
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{Name: "test"})
	if report.Summary.Warnings != 1 {
		t.Fatalf("expected warning for unsupported surface geometry, got %+v", report.Summary)
	}
	for _, finding := range report.Findings {
		if finding.Rule != "DRC-GEOMETRY-UNSUPPORTED" || finding.Message == "" {
			t.Fatalf("unexpected finding: %+v", finding)
		}
	}
}

func TestPolygonPadClearanceUsesRotatedCopperOutline(t *testing.T) {
	nets := []odb.Net{
		{ID: 1, Name: "HV", Explicit: true, PrimitiveIdxs: []int{0}},
		{ID: 2, Name: "GND", Explicit: true, PrimitiveIdxs: []int{1}},
	}
	rot := 45.0
	layer := odb.OdbLayer{
		Name: "TOP",
		Symbols: map[int]odb.OdbSymbol{1: {Kind: "rect", W: 2, H: 0.2}},
		Features: []odb.OdbFeature{
			{Kind: "pad", Symbol: 1, Polarity: "P", X: ptr(0), Y: ptr(0), Rotation: &rot},
			{Kind: "line", Symbol: 1, Polarity: "P", X1: ptr(0), Y1: ptr(0.5), X2: ptr(1), Y2: ptr(0.5)},
		},
		Nets: &nets,
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{Name: "test", MinClearanceMM: 0.1})
	found := false
	for _, f := range report.Findings { if f.Rule == "PCB-MIN-COPPER-CLEARANCE" { found=true } }
	if !found { t.Fatalf("expected rotated rectangular pad clearance violation, got %+v", report.Findings) }
	for _, f := range report.Findings { if f.Rule == "DRC-GEOMETRY-UNSUPPORTED" { t.Fatalf("supported pad should not be reported unsupported: %+v", f) } }
}

func TestOvalPadCopperOutlineClearance(t *testing.T) {
	nets := []odb.Net{
		{ID: 1, Name: "A", Explicit: true, PrimitiveIdxs: []int{0}},
		{ID: 2, Name: "B", Explicit: true, PrimitiveIdxs: []int{1}},
	}
	layer := odb.OdbLayer{
		Name: "TOP",
		Symbols: map[int]odb.OdbSymbol{1: {Kind: "oval", W: 2, H: 0.4}},
		Features: []odb.OdbFeature{
			{Kind: "pad", Symbol: 1, Polarity: "P", X: ptr(0), Y: ptr(0)},
			{Kind: "line", Symbol: 1, Polarity: "P", X1: ptr(0), Y1: ptr(0.25), X2: ptr(1), Y2: ptr(0.25)},
		},
		Nets: &nets,
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{Name: "test", MinClearanceMM: 0.1})
	for _, f := range report.Findings { if f.Rule == "PCB-MIN-COPPER-CLEARANCE" { return } }
	t.Fatalf("expected oval pad clearance violation, got %+v", report.Findings)
}

func TestDonutPadHoleIsNotTreatedAsCopper(t *testing.T) {
	nets := []odb.Net{
		{ID: 1, Name: "RING", Explicit: true, PrimitiveIdxs: []int{0}},
		{ID: 2, Name: "CENTER", Explicit: true, PrimitiveIdxs: []int{1}},
	}
	layer := odb.OdbLayer{
		Name: "TOP",
		Symbols: map[int]odb.OdbSymbol{
			1: {Kind: "donut", W: 2, H: 2, D: ptr(2), Inner: ptr(1)},
			2: {Kind: "round", W: 0.2, H: 0.2},
		},
		Features: []odb.OdbFeature{
			{Kind: "pad", Symbol: 1, Polarity: "P", X: ptr(0), Y: ptr(0)},
			{Kind: "pad", Symbol: 2, Polarity: "P", X: ptr(0), Y: ptr(0)},
		},
		Nets: &nets,
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{Name: "test", MinClearanceMM: 0.1})
	for _, f := range report.Findings {
		if f.Rule == "PCB-MIN-COPPER-CLEARANCE" {
			t.Fatalf("pad located entirely inside donut hole must not be treated as overlapping copper: %+v", f)
		}
	}
}

func TestArcCopperClearanceAndWidthAreChecked(t *testing.T) {
	nets := []odb.Net{
		{ID: 1, Name: "SW", Explicit: true, PrimitiveIdxs: []int{0}},
		{ID: 2, Name: "HV", Explicit: true, PrimitiveIdxs: []int{1}},
	}
	layer := odb.OdbLayer{
		Name: "TOP",
		Symbols: map[int]odb.OdbSymbol{1: {Kind: "round", W: 0.1, H: 0.1}},
		Features: []odb.OdbFeature{
			{Kind: "arc", Symbol: 1, Polarity: "P", X1: ptr(1), Y1: ptr(0), X2: ptr(-1), Y2: ptr(0), Cx: ptr(0), Cy: ptr(0), ArcCW: false},
			{Kind: "line", Symbol: 1, Polarity: "P", X1: ptr(-1), Y1: ptr(1.08), X2: ptr(1), Y2: ptr(1.08)},
		},
		Nets: &nets,
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{Name: "test", MinTrackWidthMM: 0.12, MinClearanceMM: 0.1})
	var arcWidth, clearance bool
	for _, f := range report.Findings {
		if f.Rule == "PCB-MIN-TRACK-WIDTH" && f.NetA == "SW" { arcWidth=true }
		if f.Rule == "PCB-MIN-COPPER-CLEARANCE" { clearance=true }
		if f.Rule == "DRC-GEOMETRY-UNSUPPORTED" { t.Fatalf("valid arc should be included in geometry checks: %+v", f) }
	}
	if !arcWidth || !clearance { t.Fatalf("expected arc width and clearance findings, got %+v", report.Findings) }
}
