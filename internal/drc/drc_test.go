package drc

import (
	"encoding/json"
	"strings"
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
	if report.Summary.Warnings != 3 {
		t.Fatalf("expected three configuration warnings for incomplete HV/current/insulation context rules, got %+v", report.Summary)
	}
	var hv, current, context bool
	for _, finding := range report.Findings {
		if finding.Rule == "PCB-HV-INSULATION-RULE-INCOMPLETE" { hv = true }
		if finding.Rule == "PCB-CURRENT-CAPACITY-RULE-INCOMPLETE" { current = true }
		if finding.Rule == "PCB-HV-INSULATION-CONTEXT-INCOMPLETE" { context = true }
	}
	if !hv || !current || !context { t.Fatalf("expected HV, current and insulation-context warnings, got %+v", report.Findings) }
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
			{Kind: "surface", Polarity: "P", Poly: [][]float64{{0, 0}, {1, 0}}},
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



func TestNegativePolarityCopperIsExplicitlyReportedUnsupported(t *testing.T) {
	layer := odb.OdbLayer{
		Name: "L2",
		Features: []odb.OdbFeature{
			{Kind: "surface", Polarity: "N", Poly: [][]float64{{0, 0}, {2, 0}, {2, 2}, {0, 2}}},
		},
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{Name: "test"})
	if report.Summary.Warnings < 2 {
		t.Fatalf("expected a per-feature warning and a layer-level skip warning for negative-polarity copper, got %+v", report.Summary)
	}
	var featureWarning, layerWarning bool
	for _, finding := range report.Findings {
		if finding.Rule != "DRC-GEOMETRY-UNSUPPORTED" {
			t.Fatalf("unexpected finding for negative-polarity copper: %+v", finding)
		}
		if strings.Contains(finding.Message, "负极性图元") {
			layerWarning = true
		} else {
			featureWarning = true
		}
	}
	if !featureWarning || !layerWarning {
		t.Fatalf("expected both feature-level and layer-level warnings, got %+v", report.Findings)
	}
}

func TestSurfaceClearanceAgainstTrack(t *testing.T) {
	nets := []odb.Net{
		{ID: 1, Name: "GND", Explicit: true, PrimitiveIdxs: []int{0}},
		{ID: 2, Name: "HV", Explicit: true, PrimitiveIdxs: []int{1}},
	}
	layer := odb.OdbLayer{
		Name: "TOP",
		Symbols: map[int]odb.OdbSymbol{1: {Kind: "round", W: 0.1, H: 0.1}},
		Features: []odb.OdbFeature{
			{Kind: "surface", Polarity: "P", Poly: [][]float64{{0, 0}, {2, 0}, {2, 1}, {0, 1}}},
			{Kind: "line", Symbol: 1, Polarity: "P", X1: ptr(0.2), Y1: ptr(1.08), X2: ptr(1.8), Y2: ptr(1.08)},
		},
		Nets: &nets,
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{Name: "test", MinClearanceMM: 0.1})
	for _, f := range report.Findings {
		if f.Rule == "PCB-MIN-COPPER-CLEARANCE" && f.NetA == "GND" && f.NetB == "HV" {
			if math.Abs(f.ActualMM-0.03) > 1e-6 { t.Fatalf("expected 0.03 mm edge clearance, got %.6f", f.ActualMM) }
			return
		}
		if f.Rule == "DRC-GEOMETRY-UNSUPPORTED" { t.Fatalf("valid surface should be supported: %+v", f) }
	}
	t.Fatalf("expected surface-to-track clearance violation, got %+v", report.Findings)
}

func TestSurfaceHoleDoesNotCountAsCopper(t *testing.T) {
	nets := []odb.Net{
		{ID: 1, Name: "GND", Explicit: true, PrimitiveIdxs: []int{0}},
		{ID: 2, Name: "SIGNAL", Explicit: true, PrimitiveIdxs: []int{1}},
	}
	layer := odb.OdbLayer{
		Name: "TOP",
		Symbols: map[int]odb.OdbSymbol{1: {Kind: "round", W: 0.1, H: 0.1}},
		Features: []odb.OdbFeature{
			{Kind: "surface", Polarity: "P", Poly: [][]float64{{0, 0}, {4, 0}, {4, 4}, {0, 4}},
				Holes: [][][]float64{{{1, 1}, {3, 1}, {3, 3}, {1, 3}}}},
			{Kind: "line", Symbol: 1, Polarity: "P", X1: ptr(1.5), Y1: ptr(2), X2: ptr(2.5), Y2: ptr(2)},
		},
		Nets: &nets,
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{Name: "test", MinClearanceMM: 0.1})
	for _, f := range report.Findings {
		if f.Rule == "PCB-MIN-COPPER-CLEARANCE" { t.Fatalf("track fully inside copper void must not overlap surface copper: %+v", f) }
		if f.Rule == "DRC-GEOMETRY-UNSUPPORTED" { t.Fatalf("valid surface should be supported: %+v", f) }
	}
}

func TestSurfaceToSurfaceClearance(t *testing.T) {
	nets := []odb.Net{
		{ID: 1, Name: "VIN", Explicit: true, PrimitiveIdxs: []int{0}},
		{ID: 2, Name: "GND", Explicit: true, PrimitiveIdxs: []int{1}},
	}
	layer := odb.OdbLayer{
		Name: "L2",
		Features: []odb.OdbFeature{
			{Kind: "surface", Polarity: "P", Poly: [][]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
			{Kind: "surface", Polarity: "P", Poly: [][]float64{{1.08, 0}, {2.08, 0}, {2.08, 1}, {1.08, 1}}},
		},
		Nets: &nets,
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{Name: "test", MinClearanceMM: 0.1})
	for _, f := range report.Findings {
		if f.Rule == "PCB-MIN-COPPER-CLEARANCE" {
			if math.Abs(f.ActualMM-0.08) > 1e-6 { t.Fatalf("expected 0.08 mm surface gap, got %.6f", f.ActualMM) }
			return
		}
	}
	t.Fatalf("expected surface-to-surface clearance violation, got %+v", report.Findings)
}

func TestSurfaceVoidDoesNotCreateFalseSurfaceOverlap(t *testing.T) {
	nets := []odb.Net{
		{ID: 1, Name: "GND", Explicit: true, PrimitiveIdxs: []int{0}},
		{ID: 2, Name: "ISLAND", Explicit: true, PrimitiveIdxs: []int{1}},
	}
	layer := odb.OdbLayer{
		Name: "L3",
		Features: []odb.OdbFeature{
			{Kind: "surface", Polarity: "P", Poly: [][]float64{{0, 0}, {4, 0}, {4, 4}, {0, 4}},
				Holes: [][][]float64{{{1, 1}, {3, 1}, {3, 3}, {1, 3}}}},
			{Kind: "surface", Polarity: "P", Poly: [][]float64{{1.5, 1.5}, {2.5, 1.5}, {2.5, 2.5}, {1.5, 2.5}}},
		},
		Nets: &nets,
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{Name: "test", MinClearanceMM: 0.1})
	for _, f := range report.Findings {
		if f.Rule == "PCB-MIN-COPPER-CLEARANCE" { t.Fatalf("copper island entirely inside another surface's hole must not overlap: %+v", f) }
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


func TestNegativePolarityLayerSkipsCopperGeometryChecks(t *testing.T) {
	nets := []odb.Net{{ID: 1, Name: "BAD", Explicit: false, Conflict: true, ConflictNetNames: []string{"VIN", "GND"}, PrimitiveIdxs: []int{0}}}
	layer := odb.OdbLayer{
		Name: "NEG_CU", Polarity: "NEGATIVE",
		Symbols: map[int]odb.OdbSymbol{1: {Kind: "round", W: 0.05, H: 0.05}},
		Features: []odb.OdbFeature{
			{Kind: "line", Symbol: 1, Polarity: "P", X1: ptr(0), Y1: ptr(0), X2: ptr(1), Y2: ptr(0)},
		},
		Nets: &nets,
	}
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{
		Name: "test", CheckNetConflicts: true, MinTrackWidthMM: 0.2, MinClearanceMM: 0.2,
	})
	if report.Summary.Errors != 0 {
		t.Fatalf("negative-polarity layer must not emit geometry/net findings based on incomplete image semantics: %+v", report.Findings)
	}
	if report.Summary.Warnings != 1 || report.Findings[0].Rule != "DRC-GEOMETRY-UNSUPPORTED" {
		t.Fatalf("expected one explicit negative-layer coverage warning, got %+v", report)
	}
}

func TestNegativePolarityFeatureUsesReconstructedCopperGeometry(t *testing.T) {
	nets := []odb.Net{
		{ID: 1, Name: "VIN", Explicit: true, PrimitiveIdxs: []int{0}},
		{ID: 2, Name: "GND", Explicit: true, PrimitiveIdxs: []int{1, 2}},
	}
	layer := odb.OdbLayer{
		Name: "TOP", Polarity: "POSITIVE",
		Symbols: map[int]odb.OdbSymbol{1: {Kind: "round", W: 0.05, H: 0.05}},
		Features: []odb.OdbFeature{
			{Kind: "line", Symbol: 1, Polarity: "P", X1: ptr(0), Y1: ptr(0), X2: ptr(1), Y2: ptr(0)},
			{Kind: "line", Symbol: 1, Polarity: "P", X1: ptr(0), Y1: ptr(0.08), X2: ptr(1), Y2: ptr(0.08)},
			{Kind: "surface", Polarity: "N", Poly: [][]float64{{0.2, -0.2}, {0.8, -0.2}, {0.8, 0.2}, {0.2, 0.2}}},
		},
		Nets: &nets,
	}
	region,err:=odb.ReconstructCopperRegion(layer,nil)
	if err!=nil { t.Fatal(err) }
	layer.CopperContours=region.Contours
	layer.CopperComponents=region.Components
	layer.CopperGeometryReconstructed=true
	odb.AssignPositiveCopperNets(&layer)
	report := Run(&odb.OdbDesign{Layers: []odb.OdbLayer{layer}}, Rules{
		Name: "test", MinTrackWidthMM: 0.2, MinClearanceMM: 0.2,
	})
	foundClearance:=false
	foundWidthCoverage:=false
	for _,finding:=range report.Findings {
		if finding.Rule=="PCB-MIN-COPPER-CLEARANCE" { foundClearance=true }
		if finding.Rule=="PCB-TRACK-WIDTH-CHECK-PARTIAL" { foundWidthCoverage=true }
	}
	if !foundClearance { t.Fatalf("reconstructed P/N copper should be checked for inter-net clearance: %+v",report.Findings) }
	if !foundWidthCoverage { t.Fatalf("track-width coverage gap after negative-feature clipping must be explicit: %+v",report.Findings) }
}


func TestSurfaceCopperContoursUsesAllNestedRingsWithEvenOddFill(t *testing.T) {
	f := odb.OdbFeature{Kind: "surface", Contours: []odb.OdbContour{
		{Type: "I", Points: [][]float64{{0,0},{10,0},{10,10},{0,10}}},
		{Type: "H", Points: [][]float64{{2,2},{8,2},{8,8},{2,8}}},
		{Type: "I", Points: [][]float64{{4,4},{6,4},{6,6},{4,6}}},
		{Type: "I", Points: [][]float64{{20,0},{22,0},{22,2},{20,2}}},
	}}
	contours := surfaceCopperContours(f)
	if len(contours) != 4 { t.Fatalf("expected all 4 contours, got %d", len(contours)) }
	if !polygonContains(contours, 1, 1) { t.Fatal("outer island should contain copper") }
	if polygonContains(contours, 3, 3) { t.Fatal("hole should be empty") }
	if !polygonContains(contours, 5, 5) { t.Fatal("nested island inside hole should contain copper") }
	if !polygonContains(contours, 21, 1) { t.Fatal("second independent island should contain copper") }
}

func TestPolygonPolygonDistanceDetectsNestedCopperButNotHole(t *testing.T) {
	surface := [][][2]float64{
		{{0,0},{10,0},{10,10},{0,10}},
		{{2,2},{8,2},{8,8},{2,8}},
		{{4,4},{6,4},{6,6},{4,6}},
	}
	insideNestedIsland := [][][2]float64{{{4.5,4.5},{5.5,4.5},{5.5,5.5},{4.5,5.5}}}
	if dist, _, _ := polygonPolygonDistance(surface, insideNestedIsland); dist != 0 {
		t.Fatalf("nested copper island overlap should be zero, got %g", dist)
	}
	insideHole := [][][2]float64{{{3,3},{3.5,3},{3.5,3.5},{3,3.5}}}
	if dist, _, _ := polygonPolygonDistance(surface, insideHole); dist <= 0 {
		t.Fatalf("copper wholly inside a hole must not overlap, got %g", dist)
	}
}

func TestNegativeLayerReconstructionReportsPartialNetCoverage(t *testing.T) {
	layer := odb.OdbLayer{Name:"NEG_CU",Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperGeometryApproximate:true,CopperComponents:[]odb.OdbCopperComponent{
		{Index:0,Contours:[]odb.OdbContour{{Type:"I",Points:[][]float64{{0,0},{1,0},{1,1},{0,1},{0,0}}}}},
	}}
	report := Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer}},Rules{Name:"test",MinClearanceMM:0.2})
	if report.Summary.Errors != 0 || report.Summary.Warnings != 1 { t.Fatalf("expected only a coverage warning, got %+v",report) }
	if report.Findings[0].Rule != "DRC-GEOMETRY-PARTIAL-NET-ATTRIBUTION" { t.Fatalf("unexpected finding: %+v",report.Findings[0]) }
}

func TestRunReportsMalformedEDADataCoverageWarning(t *testing.T) {
	design:=&odb.OdbDesign{EDAData:&odb.EDAData{Warnings:[]string{"bad FID index","unknown type"}}}
	report:=Run(design,Rules{Name:"test"})
	found:=false
	for _,f:=range report.Findings { if f.Rule=="ODB-EDA-DATA-WARNINGS" { found=true } }
	if !found { t.Fatalf("expected EDA data coverage warning, got %+v",report.Findings) }
}

func boardEdgeTestSquare(x1,y1,x2,y2 float64, typ string) odb.OdbContour {
	return odb.OdbContour{Type:typ,Points:[][]float64{{x1,y1},{x2,y1},{x2,y2},{x1,y2},{x1,y1}}}
}

func TestRunChecksCopperToOuterBoardEdge(t *testing.T) {
	nets:=[]odb.Net{{ID:0,Name:"HV_BUS",PrimitiveIdxs:[]int{0},Explicit:true}}
	layer:=odb.OdbLayer{Name:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.5,H:0.5}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(0.5),Y:ptr(5)},
	},Nets:&nets}
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{layer},ProfileContours:[]odb.OdbContour{boardEdgeTestSquare(0,0,10,10,"I")}}
	report:=Run(design,Rules{Name:"test",MinCopperToBoardEdgeMM:0.5})
	found:=false
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-COPPER-TO-BOARD-EDGE" { found=true; if math.Abs(f.ActualMM-0.25)>0.03 || f.RequiredMM!=0.5 { t.Fatalf("unexpected board edge measurement: %+v",f) } } }
	if !found { t.Fatalf("expected board edge clearance finding: %+v",report.Findings) }
}

func TestRunUsesNetClassBoardEdgeRequirement(t *testing.T) {
	nets:=[]odb.Net{{ID:0,Name:"HV_BUS",PrimitiveIdxs:[]int{0},Explicit:true}}
	layer:=odb.OdbLayer{Name:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.5,H:0.5}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(0.5),Y:ptr(5)},
	},Nets:&nets}
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{layer},ProfileContours:[]odb.OdbContour{boardEdgeTestSquare(0,0,10,10,"I")}}
	report:=Run(design,Rules{Name:"test",MinCopperToBoardEdgeMM:0.1,NetClassAssignments:map[string]string{"HV_BUS":"HIGH_VOLTAGE"},NetClasses:map[string]NetClassRule{"HIGH_VOLTAGE":{MinBoardEdgeClearanceMM:0.6}}})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-COPPER-TO-BOARD-EDGE" { if f.RequiredMM!=0.6 { t.Fatalf("net class requirement not applied: %+v",f) }; return } }
	t.Fatalf("expected net class board-edge finding: %+v",report.Findings)
}

func TestRunChecksReconstructedNegativeCopperAtBoardEdge(t *testing.T) {
	layer:=odb.OdbLayer{Name:"plane",Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperComponents:[]odb.OdbCopperComponent{{Index:0,Contours:[]odb.OdbContour{boardEdgeTestSquare(0,0,10,10,"I")}}}}
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{layer},ProfileContours:[]odb.OdbContour{boardEdgeTestSquare(0,0,10,10,"I")}}
	report:=Run(design,Rules{Name:"test",MinCopperToBoardEdgeMM:0.2})
	found:=false
	for _,f:=range report.Findings { if f.Rule=="PCB-COPPER-OUTSIDE-BOARD" { found=true; if f.ActualMM>1e-6 { t.Fatalf("copper touching board edge should have zero clearance: %+v",f) } } }
	if !found { t.Fatalf("expected negative-plane board edge finding: %+v",report.Findings) }
}

func TestRunWarnsWhenBoardProfileUnavailableForEdgeRule(t *testing.T) {
	report:=Run(&odb.OdbDesign{},Rules{Name:"test",MinCopperToBoardEdgeMM:0.3})
	found:=false
	for _,f:=range report.Findings { if f.Rule=="PCB-BOARD-EDGE-CHECK-UNAVAILABLE" { found=true } }
	if !found { t.Fatalf("expected profile coverage warning: %+v",report.Findings) }
}

func TestRunChecksCopperToBoardCutoutEdge(t *testing.T) {
	nets:=[]odb.Net{{ID:0,Name:"HV_BUS",PrimitiveIdxs:[]int{0},Explicit:true}}
	layer:=odb.OdbLayer{Name:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.5,H:0.5}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(3.5),Y:ptr(5)},
	},Nets:&nets}
	profile:=[]odb.OdbContour{boardEdgeTestSquare(0,0,10,10,"I"),boardEdgeTestSquare(4,4,6,6,"H")}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer},ProfileContours:profile},Rules{Name:"test",MinCopperToBoardEdgeMM:0.5})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-COPPER-TO-BOARD-EDGE" { if math.Abs(f.ActualMM-0.25)>0.03 { t.Fatalf("unexpected cutout edge distance: %+v",f) }; return } }
	t.Fatalf("expected clearance to the internal profile cutout to be checked: %+v",report.Findings)
}

func TestRunChecksMinimumAnnularRing(t *testing.T) {
	row:=1
	drill:=odb.OdbLayer{Name:"drill",Type:"DRILL",StartName:"top",EndName:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,DrillType:"plated",X:ptr(5),Y:ptr(5)},
	}}
	nets:=[]odb.Net{{ID:0,Name:"VIA_NET",PrimitiveIdxs:[]int{0},Explicit:true}}
	copper:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&row,Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)},
	},Nets:&nets}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,copper}},Rules{Name:"test",MinAnnularRingMM:0.25})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-ANNULAR-RING" { if math.Abs(f.ActualMM-0.2)>0.001 { t.Fatalf("unexpected annular ring: %+v",f) }; return } }
	t.Fatalf("expected annular ring finding: %+v",report.Findings)
}

func TestRunChecksNonPlatedDrillToCopperClearance(t *testing.T) {
	row:=1
	drill:=odb.OdbLayer{Name:"npth",Type:"DRILL",StartName:"top",EndName:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,DrillType:"nonplated",X:ptr(5),Y:ptr(5)},
	}}
	copper:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&row,Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.2,H:0.2}},Features:[]odb.OdbFeature{
		{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(4),Y1:ptr(5.5),X2:ptr(6),Y2:ptr(5.5)},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,copper}},Rules{Name:"test",MinDrillToCopperClearanceMM:0.2})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-DRILL-TO-COPPER-CLEARANCE" { if math.Abs(f.ActualMM-0.1)>0.03 { t.Fatalf("unexpected drill clearance: %+v",f) }; return } }
	t.Fatalf("expected NPTH-to-copper clearance finding: %+v",report.Findings)
}

func TestRunChecksNonPlatedDrillAgainstNegativeCopperRegion(t *testing.T) {
	row:=1
	drill:=odb.OdbLayer{Name:"npth",Type:"DRILL",StartName:"plane",EndName:"plane",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,DrillType:"npth",X:ptr(5),Y:ptr(5)},
	}}
	plane:=odb.OdbLayer{Name:"plane",Type:"POWER_GROUND",Row:&row,Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperComponents:[]odb.OdbCopperComponent{
		{Index:0,Contours:[]odb.OdbContour{boardEdgeTestSquare(0,0,10,10,"I")}},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,plane}},Rules{Name:"test",MinDrillToCopperClearanceMM:0.2})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-DRILL-TO-COPPER-CLEARANCE" { if f.ActualMM!=0 { t.Fatalf("hole center inside copper should have zero clearance: %+v",f) }; return } }
	t.Fatalf("expected NPTH clearance finding on negative copper: %+v",report.Findings)
}

func TestRunChecksPlatedDrillClearanceToOtherNet(t *testing.T) {
	row:=1
	drill:=odb.OdbLayer{Name:"pth",Type:"DRILL",StartName:"top",EndName:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,DrillType:"plated",X:ptr(5),Y:ptr(5)},
	}}
	nets:=[]odb.Net{{ID:0,Name:"GND",PrimitiveIdxs:[]int{0},Explicit:true},{ID:1,Name:"VIN",PrimitiveIdxs:[]int{1},Explicit:true}}
	copper:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&row,Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:1,H:1},2:{Kind:"round",W:0.2,H:0.2}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)},
		{Kind:"line",Symbol:2,Polarity:"P",X1:ptr(4),Y1:ptr(5.5),X2:ptr(6),Y2:ptr(5.5)},
	},Nets:&nets}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,copper}},Rules{Name:"test",MinDrillToCopperClearanceMM:0.2})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-DRILL-TO-COPPER-CLEARANCE" && f.NetA=="VIN" { if math.Abs(f.ActualMM-0.1)>0.03 { t.Fatalf("unexpected plated drill clearance: %+v",f) }; return } }
	t.Fatalf("expected PTH-to-other-net clearance finding: %+v",report.Findings)
}

func TestRunDoesNotTreatSameNetPTHPadAsClearanceViolation(t *testing.T) {
	row:=1
	drill:=odb.OdbLayer{Name:"pth",Type:"DRILL",StartName:"top",EndName:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,DrillType:"plated",X:ptr(5),Y:ptr(5)},
	}}
	nets:=[]odb.Net{{ID:0,Name:"GND",PrimitiveIdxs:[]int{0},Explicit:true}}
	copper:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&row,Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)},
	},Nets:&nets}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,copper}},Rules{Name:"test",MinDrillToCopperClearanceMM:0.2})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-DRILL-TO-COPPER-CLEARANCE" { t.Fatalf("same-net via pad must not be treated as clearance violation: %+v",f) } }
}

func TestRunChecksMinimumSolderMaskExpansion(t *testing.T) {
	nets:=[]odb.Net{{ID:0,Name:"HV_BUS",PrimitiveIdxs:[]int{0},Explicit:true}}
	copper:=odb.OdbLayer{Name:"top",Meta:odb.LayerMeta{Kind:"topCopper"},Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)},
	},Nets:&nets}
	mask:=odb.OdbLayer{Name:"soldermask_top",Meta:odb.LayerMeta{Kind:"topSolderMask"},Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:1.2,H:1.2}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{copper,mask}},Rules{Name:"test",MinSolderMaskExpansionMM:0.15})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-SOLDER-MASK-EXPANSION" { if math.Abs(f.ActualMM-0.1)>0.001 || f.RequiredMM!=0.15 { t.Fatalf("unexpected mask expansion: %+v",f) }; return } }
	t.Fatalf("expected solder mask expansion finding: %+v",report.Findings)
}

func TestRunAcceptsSufficientSolderMaskExpansion(t *testing.T) {
	copper:=odb.OdbLayer{Name:"top",Meta:odb.LayerMeta{Kind:"topCopper"},Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]odb.OdbFeature{{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)}}}
	mask:=odb.OdbLayer{Name:"soldermask_top",Meta:odb.LayerMeta{Kind:"topSolderMask"},Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:1.4,H:1.4}},Features:[]odb.OdbFeature{{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)}}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{copper,mask}},Rules{Name:"test",MinSolderMaskExpansionMM:0.15})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-SOLDER-MASK-EXPANSION" { t.Fatalf("sufficient mask expansion was reported: %+v",f) } }
}

func TestRunWarnsWhenSolderMaskPadHasNoMatchingOpening(t *testing.T) {
	copper:=odb.OdbLayer{Name:"top",Meta:odb.LayerMeta{Kind:"topCopper"},Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]odb.OdbFeature{{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)}}}
	mask:=odb.OdbLayer{Name:"soldermask_top",Meta:odb.LayerMeta{Kind:"topSolderMask"}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{copper,mask}},Rules{Name:"test",MinSolderMaskExpansionMM:0.15})
	for _,f:=range report.Findings { if f.Rule=="PCB-SOLDER-MASK-OPENING-COVERAGE" { return } }
	t.Fatalf("expected missing-opening coverage warning: %+v",report.Findings)
}

func TestRunChecksMinimumSolderMaskSliver(t *testing.T) {
	mask:=odb.OdbLayer{Name:"soldermask_top",Meta:odb.LayerMeta{Kind:"topSolderMask"},Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)},
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(6.5),Y:ptr(5)},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{mask}},Rules{Name:"test",MinSolderMaskSliverMM:0.6})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-SOLDER-MASK-SLIVER" { if math.Abs(f.ActualMM-0.5)>0.03 { t.Fatalf("unexpected mask sliver: %+v",f) }; return } }
	t.Fatalf("expected minimum mask sliver finding: %+v",report.Findings)
}

func TestRunChecksSilkscreenToMaskOpeningClearance(t *testing.T) {
	silk:=odb.OdbLayer{Name:"top_silk",Meta:odb.LayerMeta{Kind:"topSilkscreen"},Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.2,H:0.2}},Features:[]odb.OdbFeature{
		{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(4),Y1:ptr(5.8),X2:ptr(6),Y2:ptr(5.8)},
	}}
	mask:=odb.OdbLayer{Name:"top_mask",Meta:odb.LayerMeta{Kind:"topSolderMask"},Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{silk,mask}},Rules{Name:"test",MinSilkToMaskClearanceMM:0.25})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-SILK-TO-MASK-CLEARANCE" { if math.Abs(f.ActualMM-0.2)>0.03 { t.Fatalf("unexpected silk-to-mask distance: %+v",f) }; return } }
	t.Fatalf("expected silk-to-mask opening clearance finding: %+v",report.Findings)
}

func TestRunWarnsForUnsupportedSilkscreenTextFeatures(t *testing.T) {
	silk:=odb.OdbLayer{Name:"top_silk",Meta:odb.LayerMeta{Kind:"topSilkscreen"},SourceFeatureCount:3,Features:[]odb.OdbFeature{{Kind:"line",Polarity:"P"}}}
	mask:=odb.OdbLayer{Name:"top_mask",Meta:odb.LayerMeta{Kind:"topSolderMask"}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{silk,mask}},Rules{Name:"test",MinSilkToMaskClearanceMM:0.2})
	for _,f:=range report.Findings { if f.Rule=="PCB-SILK-GEOMETRY-COVERAGE" { return } }
	t.Fatalf("expected unsupported silk feature coverage warning: %+v",report.Findings)
}

func TestRunEnforcesConfiguredNetClassElectricalClearance(t *testing.T) {
	nets:=[]odb.Net{
		{ID:0,Name:"HV_BUS",PrimitiveIdxs:[]int{0},Explicit:true},
		{ID:1,Name:"GND",PrimitiveIdxs:[]int{1},Explicit:true},
	}
	layer:=odb.OdbLayer{Name:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)},
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5.8),Y:ptr(5)},
	},Nets:&nets}
	rules:=Rules{Name:"test",MinClearanceMM:0.2,NetClassAssignments:map[string]string{"HV_BUS":"HIGH_VOLTAGE","GND":"GROUND"},NetClasses:map[string]NetClassRule{
		"HIGH_VOLTAGE":{MinCopperClearanceMM:0.2,MinElectricalClearanceMM:1.2},
		"GROUND":{MinCopperClearanceMM:0.2},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer}},rules)
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-ELECTRICAL-CLEARANCE" { if f.RequiredMM!=1.2 { t.Fatalf("electrical clearance requirement not applied: %+v",f) }; return } }
	t.Fatalf("expected configured electrical clearance finding: %+v",report.Findings)
}

func TestRunChecksDrillToDrillClearanceAcrossOverlappingSpans(t *testing.T) {
	rowTop,rowBottom:=1,2
	top:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&rowTop}
	bottom:=odb.OdbLayer{Name:"bottom",Type:"SIGNAL",Row:&rowBottom}
	drillA:=odb.OdbLayer{Name:"pth_a",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{{Kind:"pad",Symbol:1,DrillType:"plated",X:ptr(5),Y:ptr(5)}}}
	drillB:=odb.OdbLayer{Name:"pth_b",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{{Kind:"pad",Symbol:1,DrillType:"nonplated",X:ptr(6),Y:ptr(5)}}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{top,bottom,drillA,drillB}},Rules{Name:"test",MinDrillToDrillClearanceMM:0.5})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-DRILL-TO-DRILL-CLEARANCE" { if math.Abs(f.ActualMM-0.4)>1e-9 { t.Fatalf("unexpected hole-to-hole gap: %+v",f) }; return } }
	t.Fatalf("expected drill-to-drill clearance finding: %+v",report.Findings)
}

func TestRunSkipsDrillPairsWithNonOverlappingZSpans(t *testing.T) {
	rowTop,rowBottom:=1,2
	top:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&rowTop}
	bottom:=odb.OdbLayer{Name:"bottom",Type:"SIGNAL",Row:&rowBottom}
	drillA:=odb.OdbLayer{Name:"blind_top",Type:"DRILL",StartName:"top",EndName:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{{Kind:"pad",Symbol:1,DrillType:"plated",X:ptr(5),Y:ptr(5)}}}
	drillB:=odb.OdbLayer{Name:"blind_bottom",Type:"DRILL",StartName:"bottom",EndName:"bottom",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{{Kind:"pad",Symbol:1,DrillType:"plated",X:ptr(5.5),Y:ptr(5)}}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{top,bottom,drillA,drillB}},Rules{Name:"test",MinDrillToDrillClearanceMM:0.5})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-DRILL-TO-DRILL-CLEARANCE" { t.Fatalf("non-overlapping blind holes must not be compared: %+v",f) } }
}

func TestRunChecksDrillSlotsWithoutUnsupportedCoverageWarning(t *testing.T) {
	row:=1
	drill:=odb.OdbLayer{Name:"drill",Type:"DRILL",StartName:"top",EndName:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{
		{Kind:"line",Symbol:1,DrillType:"nonplated",X1:ptr(4),Y1:ptr(5),X2:ptr(6),Y2:ptr(5)},
	}}
	top:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&row}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,top}},Rules{Name:"test",MinDrillToCopperClearanceMM:0.2,MinDrillToDrillClearanceMM:0.2})
	for _,f:=range report.Findings { if f.Rule=="PCB-DRILL-SLOT-UNSUPPORTED" { t.Fatalf("slot geometry is now supported and should not emit the old blanket warning: %+v",f) } }
}

func TestRunReportsCreepageStraightLineLowerBound(t *testing.T) {
	nets:=[]odb.Net{{ID:0,Name:"HV_BUS",PrimitiveIdxs:[]int{0},Explicit:true},{ID:1,Name:"GND",PrimitiveIdxs:[]int{1},Explicit:true}}
	layer:=odb.OdbLayer{Name:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)},
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(6),Y:ptr(5)},
	},Nets:&nets}
	rules:=Rules{Name:"test",NetClassAssignments:map[string]string{"HV_BUS":"HIGH_VOLTAGE","GND":"GROUND"},NetClasses:map[string]NetClassRule{
		"HIGH_VOLTAGE":{MinCreepageMM:1.0},
		"GROUND":{},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer}},rules)
	for _,f:=range report.Findings { if f.Rule=="PCB-CREEPAGE-STRAIGHT-LINE-LOWER-BOUND" { if f.Severity!="warning" || math.Abs(f.ActualMM-0.6)>0.03 || f.RequiredMM!=1.0 { t.Fatalf("unexpected creepage screening finding: %+v",f) }; return } }
	t.Fatalf("expected creepage lower-bound warning: %+v",report.Findings)
}

func TestIPC2221MinimumTrackWidthExternalAndInternal(t *testing.T) {
	external,ok:=ipc2221MinimumTrackWidth(10,35,10,true)
	if !ok || math.Abs(external-7.18)>0.15 { t.Fatalf("unexpected IPC-2221 external width: %.4f mm, ok=%v",external,ok) }
	internal,ok:=ipc2221MinimumTrackWidth(10,35,10,false)
	if !ok || internal<=external*2 { t.Fatalf("internal layer should require materially wider copper: %.4f vs %.4f",internal,external) }
}

func TestRunUsesIPC2221CurrentSizingModelForTrackWidth(t *testing.T) {
	nets:=[]odb.Net{{ID:0,Name:"PWR",PrimitiveIdxs:[]int{0},Explicit:true}}
	layer:=odb.OdbLayer{Name:"top",Meta:odb.LayerMeta{Kind:"topCopper"},Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.5,H:0.5}},Features:[]odb.OdbFeature{
		{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(0),Y1:ptr(0),X2:ptr(10),Y2:ptr(0)},
	},Nets:&nets}
	rules:=Rules{Name:"test",NetClassAssignments:map[string]string{"PWR":"HIGH_CURRENT"},NetClasses:map[string]NetClassRule{
		"HIGH_CURRENT":{DesignCurrentA:10,CopperThicknessUM:35,MaxTempRiseC:10,CurrentSizingModel:"IPC-2221"},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer}},rules)
	for _,f:=range report.Findings { if f.Rule=="PCB-IPC2221-MIN-TRACK-WIDTH" { if f.RequiredMM<7.0 { t.Fatalf("derived width too small: %+v",f) }; return } }
	t.Fatalf("expected IPC-2221 current width finding: %+v",report.Findings)
}

func TestRunChecksClearanceBetweenPLNAssignedNegativeCopperComponents(t *testing.T) {
	layer:=odb.OdbLayer{Name:"plane",Polarity:"NEGATIVE",CopperGeometryReconstructed:true,NetAssignmentSource:"eda-pln-fid-l",CopperComponents:[]odb.OdbCopperComponent{
		{Index:0,NetName:"GND",NetNames:[]string{"GND"},Contours:[]odb.OdbContour{boardEdgeTestSquare(0,0,4,4,"I")}},
		{Index:1,NetName:"HV_BUS",NetNames:[]string{"HV_BUS"},Contours:[]odb.OdbContour{boardEdgeTestSquare(4.5,0,8.5,4,"I")}},
	}}
	rules:=Rules{Name:"test",MinClearanceMM:0.2,NetClassAssignments:map[string]string{"GND":"GROUND","HV_BUS":"HIGH_VOLTAGE"},NetClasses:map[string]NetClassRule{
		"GROUND":{MinCopperClearanceMM:0.2},
		"HIGH_VOLTAGE":{MinElectricalClearanceMM:1.0},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer}},rules)
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-ELECTRICAL-CLEARANCE" && f.Layer=="plane" { if math.Abs(f.ActualMM-0.5)>0.03 || f.RequiredMM!=1.0 { t.Fatalf("unexpected negative-plane clearance: %+v",f) }; return } }
	t.Fatalf("expected negative-plane net clearance finding: %+v",report.Findings)
}

func TestRunReportsNegativeCopperComponentNetConflict(t *testing.T) {
	layer:=odb.OdbLayer{Name:"plane",Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperComponents:[]odb.OdbCopperComponent{
		{Index:0,NetNames:[]string{"GND","HV_BUS"},NetConflict:true,Contours:[]odb.OdbContour{boardEdgeTestSquare(0,0,4,4,"I")}},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer}},Rules{Name:"test",CheckNetConflicts:true})
	for _,f:=range report.Findings { if f.Rule=="ODB-COPPER-NET-CONFLICT" && f.Layer=="plane" { return } }
	t.Fatalf("expected negative copper component net conflict: %+v",report.Findings)
}

func TestRunChecksPlatedDrillAgainstPLNAssignedNegativePlane(t *testing.T) {
	rowTop,rowPlane:=1,2
	drill:=odb.OdbLayer{Name:"pth",Type:"DRILL",StartName:"top",EndName:"plane",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{{Kind:"pad",Symbol:1,DrillType:"plated",X:ptr(5),Y:ptr(5)}}}
	nets:=[]odb.Net{{ID:0,Name:"GND",PrimitiveIdxs:[]int{0},Explicit:true}}
	top:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&rowTop,Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:1,H:1}},Features:[]odb.OdbFeature{{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)}},Nets:&nets}
	plane:=odb.OdbLayer{Name:"plane",Type:"POWER_GROUND",Row:&rowPlane,Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperComponents:[]odb.OdbCopperComponent{{Index:0,NetName:"HV_BUS",NetNames:[]string{"HV_BUS"},Contours:[]odb.OdbContour{boardEdgeTestSquare(0,0,10,10,"I")}}}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,top,plane}},Rules{Name:"test",MinDrillToCopperClearanceMM:0.2})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-DRILL-TO-COPPER-CLEARANCE" && f.Layer=="plane" { if f.ActualMM!=0 || f.NetA!="HV_BUS" || f.NetB!="GND" { t.Fatalf("unexpected PTH-to-plane finding: %+v",f) }; return } }
	t.Fatalf("expected plated drill conflict with different-net plane copper: %+v",report.Findings)
}

func TestRunUsesEDAFIDHoleAssignmentForPlatedDrillNet(t *testing.T) {
	data:=&odb.EDAData{LayerNames:[]string{"drill","top","plane"},Nets:[]odb.EDANet{{Index:0,Name:"GND",Subnets:[]odb.EDASubnet{{Type:"VIA",Features:[]odb.EDAFeatureRef{{Type:"H",LayerIndex:0,LayerName:"drill",FeatureIndex:0}}}}}}}
	rowTop,rowPlane:=1,2
	drill:=odb.OdbLayer{Name:"drill",Type:"DRILL",StartName:"top",EndName:"plane",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{{SourceIndex:0,Kind:"pad",Symbol:1,DrillType:"plated",X:ptr(5),Y:ptr(5)}}}
	top:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&rowTop}
	plane:=odb.OdbLayer{Name:"plane",Type:"POWER_GROUND",Row:&rowPlane,Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperComponents:[]odb.OdbCopperComponent{{Index:0,NetName:"HV_BUS",NetNames:[]string{"HV_BUS"},Contours:[]odb.OdbContour{boardEdgeTestSquare(0,0,10,10,"I")}}}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,top,plane},EDAData:data},Rules{Name:"test",MinDrillToCopperClearanceMM:0.2})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-DRILL-TO-COPPER-CLEARANCE" && f.Layer=="plane" { if f.NetB!="GND" || f.NetA!="HV_BUS" { t.Fatalf("EDA FID H net was not used: %+v",f) }; return } }
	t.Fatalf("expected EDA-assigned PTH net to be checked against plane copper: %+v",report.Findings)
}

func TestRunUsesNetClassBoardEdgeRequirementForNegativePlane(t *testing.T) {
	profile:=boardEdgeTestSquare(0,0,10,10,"I")
	plane:=odb.OdbLayer{Name:"plane",Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperComponents:[]odb.OdbCopperComponent{
		{Index:0,NetName:"HV_BUS",NetNames:[]string{"HV_BUS"},Contours:[]odb.OdbContour{boardEdgeTestSquare(0.25,2,4,6,"I")}},
	}}
	rules:=Rules{Name:"test",NetClassAssignments:map[string]string{"HV_BUS":"HIGH_VOLTAGE"},NetClasses:map[string]NetClassRule{"HIGH_VOLTAGE":{MinBoardEdgeClearanceMM:0.5}}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{plane},ProfileContours:[]odb.OdbContour{profile}},rules)
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-COPPER-TO-BOARD-EDGE" { if f.RequiredMM!=0.5 || math.Abs(f.ActualMM-0.25)>0.03 { t.Fatalf("unexpected class board-edge requirement: %+v",f) }; return } }
	t.Fatalf("expected negative plane class board-edge finding: %+v",report.Findings)
}

func TestRunWarnsWhenIPC2221SizingExceedsPublishedRange(t *testing.T) {
	nets:=[]odb.Net{{ID:0,Name:"PWR",PrimitiveIdxs:[]int{0},Explicit:true}}
	layer:=odb.OdbLayer{Name:"top",Meta:odb.LayerMeta{Kind:"topCopper"},Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.5,H:0.5}},Features:[]odb.OdbFeature{{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(0),Y1:ptr(0),X2:ptr(10),Y2:ptr(0)}},Nets:&nets}
	rules:=Rules{Name:"test",NetClassAssignments:map[string]string{"PWR":"HIGH_CURRENT"},NetClasses:map[string]NetClassRule{"HIGH_CURRENT":{DesignCurrentA:40,CopperThicknessUM:35,MaxTempRiseC:10,CurrentSizingModel:"IPC-2221"}}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer}},rules)
	for _,f:=range report.Findings { if f.Rule=="PCB-CURRENT-SIZING-OUT-OF-RANGE" { return } }
	t.Fatalf("expected IPC-2221 range warning: %+v",report.Findings)
}

func TestRunDetectsCopperOutsideBoardWithoutClearanceRule(t *testing.T) {
	profile:=boardEdgeTestSquare(0,0,10,10,"I")
	nets:=[]odb.Net{{ID:0,Name:"VIN",PrimitiveIdxs:[]int{0},Explicit:true}}
	layer:=odb.OdbLayer{Name:"top",Meta:odb.LayerMeta{Kind:"topCopper"},Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.5,H:0.5}},Features:[]odb.OdbFeature{{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(10.2),Y:ptr(5)}},Nets:&nets}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer},ProfileContours:[]odb.OdbContour{profile}},Rules{Name:"test"})
	for _,f:=range report.Findings { if f.Rule=="PCB-COPPER-OUTSIDE-BOARD" { return } }
	t.Fatalf("expected outside-board finding even without a configured clearance: %+v",report.Findings)
}

func TestRunDetectsNegativePlaneOutsideBoardWithoutClearanceRule(t *testing.T) {
	profile:=boardEdgeTestSquare(0,0,10,10,"I")
	plane:=odb.OdbLayer{Name:"plane",Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperComponents:[]odb.OdbCopperComponent{{Index:0,NetName:"GND",NetNames:[]string{"GND"},Contours:[]odb.OdbContour{boardEdgeTestSquare(9,2,11,6,"I")}}}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{plane},ProfileContours:[]odb.OdbContour{profile}},Rules{Name:"test"})
	for _,f:=range report.Findings { if f.Rule=="PCB-COPPER-OUTSIDE-BOARD" { return } }
	t.Fatalf("expected negative plane outside-board finding: %+v",report.Findings)
}

func TestRunWarnsWhenViaCrossesNegativePlaneNotIncludedInViaGraph(t *testing.T) {
	row1,row2,row3:=1,2,3
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{
		{Name:"top",Type:"SIGNAL",Row:&row1,Polarity:"POSITIVE"},
		{Name:"plane",Type:"POWER_GROUND",Row:&row2,Polarity:"NEGATIVE",CopperGeometryReconstructed:false},
		{Name:"bottom",Type:"SIGNAL",Row:&row3,Polarity:"POSITIVE"},
		{Name:"drill",Type:"DRILL",StartName:"top",EndName:"bottom",Features:[]odb.OdbFeature{{Kind:"pad",DrillType:"plated",X:ptr(5),Y:ptr(5)}}},
	}}
	report:=Run(design,Rules{Name:"test",CheckShorts:true})
	for _,f:=range report.Findings { if f.Rule=="PCB-NEGATIVE-PLANE-VIA-CONNECTIVITY-PARTIAL" && f.Layer=="plane" { return } }
	t.Fatalf("expected negative-plane via connectivity coverage warning: %+v",report.Findings)
}

func TestNegativePlaneViaCoverageDoesNotWarnWhenNoPlatedViaSpansPlane(t *testing.T) {
	row1,row2,row3:=1,2,3
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{
		{Name:"top",Type:"SIGNAL",Row:&row1,Polarity:"POSITIVE"},
		{Name:"plane",Type:"POWER_GROUND",Row:&row2,Polarity:"NEGATIVE",CopperGeometryReconstructed:true},
		{Name:"bottom",Type:"SIGNAL",Row:&row3,Polarity:"POSITIVE"},
		{Name:"drill",Type:"DRILL",StartName:"top",EndName:"top",Features:[]odb.OdbFeature{{Kind:"pad",DrillType:"plated",X:ptr(5),Y:ptr(5)}}},
	}}
	findings:=negativePlaneViaCoverageFindings(design)
	if len(findings)!=0 { t.Fatalf("unexpected warning for a via not spanning the plane: %+v",findings) }
}

func TestMinimumAnnularRingUsesRectangularPadNarrowDimension(t *testing.T) {
	pad:=odb.OdbFeature{Kind:"pad",X:ptr(0),Y:ptr(0)}
	hole:=odb.OdbFeature{Kind:"pad",X:ptr(0),Y:ptr(0)}
	symbols:=map[int]odb.OdbSymbol{1:{Kind:"rect",W:1.0,H:0.5}}
	pad.Symbol=1
	ring,ok:=minimumAnnularRingWidth(pad,hole,symbols,0.4)
	if !ok || math.Abs(ring-0.05)>0.01 { t.Fatalf("expected narrow-side annular ring ~0.05 mm, got %.4f (ok=%v)",ring,ok) }
}

func TestMinimumAnnularRingDetectsDonutApertureAsZeroCopperAtCenter(t *testing.T) {
	pad:=odb.OdbFeature{Kind:"pad",X:ptr(0),Y:ptr(0),Symbol:1}
	hole:=odb.OdbFeature{Kind:"pad",X:ptr(0),Y:ptr(0)}
	symbols:=map[int]odb.OdbSymbol{1:{Kind:"donut",W:1.0,H:1.0,D:ptr(1.0),Inner:ptr(0.6)}}
	ring,ok:=minimumAnnularRingWidth(pad,hole,symbols,0.4)
	if !ok || ring!=0 { t.Fatalf("expected zero annular ring for bore inside donut aperture, got %.4f (ok=%v)",ring,ok) }
}

func TestMinimumAnnularRingRespectsRotatedOvalPad(t *testing.T) {
	pad:=odb.OdbFeature{Kind:"pad",X:ptr(0),Y:ptr(0),Symbol:1}
	hole:=odb.OdbFeature{Kind:"pad",X:ptr(0),Y:ptr(0)}
	symbols:=map[int]odb.OdbSymbol{1:{Kind:"oval",W:1.0,H:0.5,Rot:ptr(45)}}
	ring,ok:=minimumAnnularRingWidth(pad,hole,symbols,0.4)
	if !ok || ring<=0 || ring>0.06 { t.Fatalf("expected minimum ring near oval minor radius minus bore radius, got %.4f (ok=%v)",ring,ok) }
}

func TestRunDetectsTrackCopperExtendingBeyondBoardWithoutClearanceRule(t *testing.T) {
	profile:=boardEdgeTestSquare(0,0,10,10,"I")
	nets:=[]odb.Net{{ID:0,Name:"VIN",PrimitiveIdxs:[]int{0},Explicit:true}}
	layer:=odb.OdbLayer{Name:"top",Meta:odb.LayerMeta{Kind:"topCopper"},Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]odb.OdbFeature{
		{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(0.1),Y1:ptr(5),X2:ptr(2),Y2:ptr(5)},
	},Nets:&nets}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer},ProfileContours:[]odb.OdbContour{profile}},Rules{Name:"test"})
	for _,f:=range report.Findings { if f.Rule=="PCB-COPPER-OUTSIDE-BOARD" && f.Layer=="top" { return } }
	t.Fatalf("expected trace copper width crossing the board boundary to be detected: %+v",report.Findings)
}

func TestMinimumPadMaskExpansionUsesActualRectangularContours(t *testing.T) {
	copper:=odb.OdbFeature{Kind:"pad",Symbol:1,X:ptr(0),Y:ptr(0)}
	mask:=odb.OdbFeature{Kind:"pad",Symbol:2,X:ptr(0),Y:ptr(0)}
	copperSymbols:=map[int]odb.OdbSymbol{1:{Kind:"rect",W:1,H:0.5}}
	maskSymbols:=map[int]odb.OdbSymbol{2:{Kind:"rect",W:1.4,H:0.9}}
	expansion,ok:=minimumPadMaskExpansion(copper,mask,copperSymbols,maskSymbols)
	if !ok || math.Abs(expansion-0.2)>0.015 { t.Fatalf("expected 0.2 mm actual contour expansion, got %.4f (ok=%v)",expansion,ok) }
}

func TestMinimumPadMaskExpansionRejectsOpeningSmallerThanCopper(t *testing.T) {
	copper:=odb.OdbFeature{Kind:"pad",Symbol:1,X:ptr(0),Y:ptr(0)}
	mask:=odb.OdbFeature{Kind:"pad",Symbol:2,X:ptr(0),Y:ptr(0)}
	copperSymbols:=map[int]odb.OdbSymbol{1:{Kind:"rect",W:1,H:0.5}}
	maskSymbols:=map[int]odb.OdbSymbol{2:{Kind:"rect",W:0.8,H:0.4}}
	expansion,ok:=minimumPadMaskExpansion(copper,mask,copperSymbols,maskSymbols)
	if !ok || expansion!=0 { t.Fatalf("smaller mask opening must report zero expansion, got %.4f (ok=%v)",expansion,ok) }
}

func TestMinimumPadMaskExpansionAccountsForOpeningOffset(t *testing.T) {
	copper:=odb.OdbFeature{Kind:"pad",Symbol:1,X:ptr(0),Y:ptr(0)}
	mask:=odb.OdbFeature{Kind:"pad",Symbol:2,X:ptr(0.01),Y:ptr(0)}
	copperSymbols:=map[int]odb.OdbSymbol{1:{Kind:"round",W:1,H:1}}
	maskSymbols:=map[int]odb.OdbSymbol{2:{Kind:"round",W:1.4,H:1.4}}
	expansion,ok:=minimumPadMaskExpansion(copper,mask,copperSymbols,maskSymbols)
	if !ok || expansion<=0.18 || expansion>=0.21 { t.Fatalf("expected offset-aware expansion near 0.19 mm, got %.4f (ok=%v)",expansion,ok) }
}

func TestDrillSlotClearanceChecksStraightSlotAgainstCopperTrack(t *testing.T) {
	row:=1
	drill:=odb.OdbLayer{Name:"npth",Type:"DRILL",StartName:"top",EndName:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]odb.OdbFeature{
		{Kind:"line",Symbol:1,DrillType:"nonplated",X1:ptr(1),Y1:ptr(5),X2:ptr(3),Y2:ptr(5)},
	}}
	copper:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&row,Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.2,H:0.2}},Features:[]odb.OdbFeature{
		{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(2),Y1:ptr(5.25),X2:ptr(4),Y2:ptr(5.25)},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,copper}},Rules{Name:"test",MinDrillToCopperClearanceMM:0.1})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-DRILL-TO-COPPER-CLEARANCE" && f.Layer=="top" { if f.ActualMM>0.001 { t.Fatalf("expected slot/track overlap, got %+v",f) }; return } }
	t.Fatalf("expected straight slot-to-copper finding: %+v",report.Findings)
}

func TestDrillSlotClearanceWarnsForUnknownSlotToolType(t *testing.T) {
	row:=1
	drill:=odb.OdbLayer{Name:"npth",Type:"DRILL",StartName:"top",EndName:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]odb.OdbFeature{
		{Kind:"line",Symbol:1,DrillType:"",X1:ptr(1),Y1:ptr(5),X2:ptr(3),Y2:ptr(5)},
	}}
	copper:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&row}
	findings:=drillSlotClearanceFindings(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,copper}},Rules{MinDrillToCopperClearanceMM:0.1})
	for _,f:=range findings { if f.Rule=="PCB-DRILL-SLOT-TYPE-UNSUPPORTED" { return } }
	t.Fatalf("expected unknown slot tool type warning: %+v",findings)
}

func TestDrillSlotClearanceRejectsConflictingFIDHNetworks(t *testing.T) {
	row:=1
	drill:=odb.OdbLayer{Name:"drill",Type:"DRILL",StartName:"top",EndName:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]odb.OdbFeature{
		{SourceIndex:0,Kind:"line",Symbol:1,DrillType:"plated",X1:ptr(1),Y1:ptr(5),X2:ptr(3),Y2:ptr(5)},
	}}
	copper:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&row}
	eda:=&odb.EDAData{Nets:[]odb.EDANet{
		{Index:0,Name:"GND",Subnets:[]odb.EDASubnet{{Features:[]odb.EDAFeatureRef{{Type:"H",LayerName:"drill",FeatureIndex:0}}}}},
		{Index:1,Name:"VIN",Subnets:[]odb.EDASubnet{{Features:[]odb.EDAFeatureRef{{Type:"H",LayerName:"drill",FeatureIndex:0}}}}},
	}}
	findings:=drillSlotClearanceFindings(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,copper},EDAData:eda},Rules{MinDrillToCopperClearanceMM:0.2,CheckNetConflicts:true})
	for _,f:=range findings { if f.Rule=="PCB-DRILL-NET-CONFLICT" && f.Severity=="error" { return } }
	t.Fatalf("expected conflicting FID H slot ownership error: %+v",findings)
}

func TestRunChecksDrillSlotToSlotClearance(t *testing.T) {
	rowTop,rowBottom:=1,2
	top:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&rowTop}
	bottom:=odb.OdbLayer{Name:"bottom",Type:"SIGNAL",Row:&rowBottom}
	slots:=odb.OdbLayer{Name:"slots",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]odb.OdbFeature{
		{Kind:"line",Symbol:1,DrillType:"nonplated",X1:ptr(1),Y1:ptr(5),X2:ptr(3),Y2:ptr(5)},
		{Kind:"line",Symbol:1,DrillType:"nonplated",X1:ptr(1),Y1:ptr(5.35),X2:ptr(3),Y2:ptr(5.35)},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{top,bottom,slots}},Rules{Name:"test",MinDrillToDrillClearanceMM:0.1})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-DRILL-TO-DRILL-CLEARANCE" { if f.ActualMM>0.001 { t.Fatalf("expected overlapping slot-to-slot clearance, got %+v",f) }; return } }
	t.Fatalf("expected slot-to-slot clearance finding: %+v",report.Findings)
}

func TestRunChecksArcSlotAgainstRoundDrill(t *testing.T) {
	rowTop,rowBottom:=1,2
	top:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&rowTop}
	bottom:=odb.OdbLayer{Name:"bottom",Type:"SIGNAL",Row:&rowBottom}
	arcSlot:=odb.OdbLayer{Name:"arc_slot",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]odb.OdbFeature{
		{Kind:"arc",Symbol:1,DrillType:"nonplated",X1:ptr(6),Y1:ptr(5),X2:ptr(4),Y2:ptr(5),Cx:ptr(5),Cy:ptr(5)},
	}}
	round:=odb.OdbLayer{Name:"round",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,DrillType:"nonplated",X:ptr(5),Y:ptr(6)},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{top,bottom,arcSlot,round}},Rules{Name:"test",MinDrillToDrillClearanceMM:0.1})
	for _,f:=range report.Findings { if f.Rule=="PCB-MIN-DRILL-TO-DRILL-CLEARANCE" { if f.ActualMM>0.001 { t.Fatalf("expected arc slot and round hole to intersect, got %+v",f) }; return } }
	t.Fatalf("expected arc-slot-to-round-hole clearance finding: %+v",report.Findings)
}

func TestMinimumSlotAnnularRingUsesCopperPadOutline(t *testing.T) {
	slot:=primitive{kind:"line",x1:-0.2,y1:0,x2:0.2,y2:0,r:0.1}
	pad:=odb.OdbFeature{Kind:"pad",Symbol:1,X:ptr(0),Y:ptr(0)}
	symbols:=map[int]odb.OdbSymbol{1:{Kind:"oval",W:1,H:0.6}}
	ring,ok:=minimumSlotAnnularRingWidth(slot,pad,symbols)
	if !ok || math.Abs(ring-0.2)>0.02 { t.Fatalf("expected ~0.2 mm slot annular ring, got %.4f (ok=%v)",ring,ok) }
}

func TestMinimumSlotAnnularRingReturnsZeroWhenSlotExitsPad(t *testing.T) {
	slot:=primitive{kind:"line",x1:-0.6,y1:0,x2:0.6,y2:0,r:0.1}
	pad:=odb.OdbFeature{Kind:"pad",Symbol:1,X:ptr(0),Y:ptr(0)}
	symbols:=map[int]odb.OdbSymbol{1:{Kind:"oval",W:1,H:0.6}}
	ring,ok:=minimumSlotAnnularRingWidth(slot,pad,symbols)
	if !ok || ring!=0 { t.Fatalf("slot extending beyond pad must have zero ring, got %.4f (ok=%v)",ring,ok) }
}

func TestDrillSlotAnnularRingReportsInsufficientCopperPad(t *testing.T) {
	row:=1
	nets:=[]odb.Net{{ID:0,Name:"VIA_NET",PrimitiveIdxs:[]int{0},Explicit:true}}
	drill:=odb.OdbLayer{Name:"drill",Type:"DRILL",StartName:"top",EndName:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.2,H:0.2}},Features:[]odb.OdbFeature{
		{SourceIndex:0,Kind:"line",Symbol:1,DrillType:"plated",X1:ptr(4.8),Y1:ptr(5),X2:ptr(5.2),Y2:ptr(5)},
	}}
	copper:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&row,Symbols:map[int]odb.OdbSymbol{1:{Kind:"oval",W:0.5,H:0.3}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(5),Y:ptr(5)},
	},Nets:&nets}
	eda:=&odb.EDAData{Nets:[]odb.EDANet{{Index:0,Name:"VIA_NET",Subnets:[]odb.EDASubnet{{Features:[]odb.EDAFeatureRef{{Type:"H",LayerName:"drill",FeatureIndex:0}}}}}}}
	findings:=drillSlotAnnularRingFindings(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,copper},EDAData:eda},Rules{MinAnnularRingMM:0.1})
	for _,f:=range findings { if f.Rule=="PCB-MIN-ANNULAR-RING" { if f.ActualMM>=0.1 { t.Fatalf("expected insufficient slot annular ring, got %+v",f) }; return } }
	t.Fatalf("expected insufficient plated slot annular ring finding: %+v",findings)
}

func TestDrillSlotAnnularRingIgnoresUnrelatedSameNetPadElsewhere(t *testing.T) {
	row:=1
	drill:=odb.OdbLayer{Name:"drill",Type:"DRILL",StartName:"top",EndName:"top",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.2,H:0.2}},Features:[]odb.OdbFeature{
		{SourceIndex:0,Kind:"line",Symbol:1,DrillType:"plated",X1:ptr(4.8),Y1:ptr(5),X2:ptr(5.2),Y2:ptr(5)},
	}}
	nets:=[]odb.Net{{ID:0,Name:"VIA_NET",PrimitiveIdxs:[]int{0},Explicit:true}}
	copper:=odb.OdbLayer{Name:"top",Type:"SIGNAL",Row:&row,Symbols:map[int]odb.OdbSymbol{1:{Kind:"oval",W:0.5,H:0.3}},Features:[]odb.OdbFeature{
		{Kind:"pad",Symbol:1,Polarity:"P",X:ptr(50),Y:ptr(50)},
	},Nets:&nets}
	eda:=&odb.EDAData{Nets:[]odb.EDANet{{Index:0,Name:"VIA_NET",Subnets:[]odb.EDASubnet{{Features:[]odb.EDAFeatureRef{{Type:"H",LayerName:"drill",FeatureIndex:0}}}}}}}
	findings:=drillSlotAnnularRingFindings(&odb.OdbDesign{Layers:[]odb.OdbLayer{drill,copper},EDAData:eda},Rules{MinAnnularRingMM:0.1})
	for _,f:=range findings { if f.Rule=="PCB-MIN-ANNULAR-RING" { t.Fatalf("unrelated same-net pad must not be treated as the slot's annular pad: %+v",f) } }
}

func TestSlotAnnularPadMatcherRejectsBoundingBoxOnlyOverlap(t *testing.T) {
	slot:=primitive{kind:"line",x1:-1,y1:0,x2:0,y2:0,r:0.1}
	pad:=odb.OdbFeature{Kind:"pad",Symbol:1,X:ptr(0.15),Y:ptr(0.15)}
	symbols:=map[int]odb.OdbSymbol{1:{Kind:"round",W:0.2,H:0.2}}
	if slotPadBoundsOverlap(slot,pad,symbols) { t.Fatal("bounding-box overlap without physical slot/pad intersection must not match an annular pad") }
}

func TestNegativePlaneViaCoverageDoesNotWarnWhenAllCopperRegionsAreMapped(t *testing.T) {
	row1,row2,row3:=1,2,3
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{
		{Name:"top",Type:"SIGNAL",Row:&row1,Polarity:"POSITIVE"},
		{Name:"plane",Type:"POWER_GROUND",Row:&row2,Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperComponents:[]odb.OdbCopperComponent{
			{Index:0,NetName:"GND",NetNames:[]string{"GND"}},
		}},
		{Name:"bottom",Type:"SIGNAL",Row:&row3,Polarity:"POSITIVE"},
		{Name:"drill",Type:"DRILL",StartName:"top",EndName:"bottom",Features:[]odb.OdbFeature{{Kind:"pad",DrillType:"plated",X:ptr(5),Y:ptr(5)}}},
	}}
	findings:=negativePlaneViaCoverageFindings(design)
	if len(findings)!=0 { t.Fatalf("fully reconstructed and assigned negative plane should not emit partial Via coverage warning: %+v",findings) }
}

func TestRunWarnsWhenPlatedSlotIsNotInViaConnectivityGraph(t *testing.T) {
	rowTop,rowBottom:=1,2
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{
		{Name:"top",Type:"SIGNAL",Row:&rowTop},
		{Name:"bottom",Type:"SIGNAL",Row:&rowBottom},
		{Name:"drill",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]odb.OdbFeature{
			{Kind:"line",Symbol:1,DrillType:"plated",X1:ptr(1),Y1:ptr(2),X2:ptr(3),Y2:ptr(2)},
		}},
	}}
	findings:=platedSlotViaCoverageFindings(design)
	for _,f:=range findings { if f.Rule=="PCB-PLATED-SLOT-VIA-CONNECTIVITY-INCOMPLETE" { return } }
	t.Fatalf("expected plated slot cross-layer connectivity warning: %+v",findings)
}

func TestPlatedSlotViaCoverageIgnoresNonPlatedSlots(t *testing.T) {
	rowTop,rowBottom:=1,2
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{
		{Name:"top",Type:"SIGNAL",Row:&rowTop},
		{Name:"bottom",Type:"SIGNAL",Row:&rowBottom},
		{Name:"drill",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.4,H:0.4}},Features:[]odb.OdbFeature{
			{Kind:"line",Symbol:1,DrillType:"nonplated",X1:ptr(1),Y1:ptr(2),X2:ptr(3),Y2:ptr(2)},
		}},
	}}
	if findings:=platedSlotViaCoverageFindings(design); len(findings)!=0 { t.Fatalf("NPTH slots should not create electrical Via coverage warnings: %+v",findings) }
}

func TestPlatedViaConnectivityCoverageWarnsWhenNoTwoLayerLinkExists(t *testing.T) {
	rowTop,rowBottom:=1,2
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{
		{Name:"top",Type:"SIGNAL",Row:&rowTop},
		{Name:"bottom",Type:"SIGNAL",Row:&rowBottom},
		{Name:"drill",Type:"DRILL",StartName:"top",EndName:"bottom",Features:[]odb.OdbFeature{{Kind:"pad",DrillType:"plated",X:ptr(5),Y:ptr(5)}}},
	}}
	findings:=platedViaConnectivityCoverageFindings(design)
	for _,f:=range findings { if f.Rule=="PCB-VIA-CONNECTIVITY-INCOMPLETE" { return } }
	t.Fatalf("expected warning when plated via has no board-level copper link: %+v",findings)
}

func TestPlatedViaConnectivityCoverageAcceptsTwoLayerLink(t *testing.T) {
	rowTop,rowBottom:=1,2
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{
		{Name:"top",Type:"SIGNAL",Row:&rowTop},
		{Name:"bottom",Type:"SIGNAL",Row:&rowBottom},
		{Name:"drill",Type:"DRILL",StartName:"top",EndName:"bottom",Features:[]odb.OdbFeature{{Kind:"pad",DrillType:"plated",X:ptr(5),Y:ptr(5)}}},
	},ViaLinks:[]odb.ViaConnection{{DrillLayer:"drill",X:5,Y:5,Pads:[]odb.ViaPadRef{{LayerName:"top",FeatureIndex:1,NetName:"GND",NetNames:[]string{"GND"}},{LayerName:"bottom",FeatureIndex:2,NetName:"GND",NetNames:[]string{"GND"}}}}}}
	if findings:=platedViaConnectivityCoverageFindings(design); len(findings)!=0 { t.Fatalf("two-layer via link should be covered: %+v",findings) }
}

func TestPlatedViaConnectivityCoverageWarnsWhenLayerNetIsUnassigned(t *testing.T) {
	rowTop,rowBottom:=1,2
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{
		{Name:"top",Type:"SIGNAL",Row:&rowTop},
		{Name:"bottom",Type:"SIGNAL",Row:&rowBottom},
		{Name:"drill",Type:"DRILL",StartName:"top",EndName:"bottom",Features:[]odb.OdbFeature{{Kind:"pad",DrillType:"plated",X:ptr(5),Y:ptr(5)}}},
	},ViaLinks:[]odb.ViaConnection{{DrillLayer:"drill",X:5,Y:5,Pads:[]odb.ViaPadRef{{LayerName:"top",FeatureIndex:1,NetName:"GND",NetNames:[]string{"GND"}},{LayerName:"bottom",FeatureIndex:2}}}}}
	findings:=platedViaConnectivityCoverageFindings(design)
	for _,f:=range findings { if f.Rule=="PCB-VIA-NET-ATTRIBUTION-INCOMPLETE" { return } }
	t.Fatalf("expected warning for a via layer without explicit net ownership: %+v",findings)
}

func TestIPC2221SizingUsesPerLayerCopperThicknessOverride(t *testing.T) {
	class:=NetClassRule{DesignCurrentA:10,CopperThicknessUM:35,MaxTempRiseC:10,CurrentSizingModel:"IPC-2221",LayerCopperThicknessUM:map[string]float64{"top":70}}
	top:=odb.OdbLayer{Name:"top",Meta:odb.LayerMeta{Kind:"topCopper"}}
	bottom:=odb.OdbLayer{Name:"bottom",Meta:odb.LayerMeta{Kind:"bottomCopper"}}
	rules:=Rules{NetClassAssignments:map[string]string{"PWR":"HIGH"},NetClasses:map[string]NetClassRule{"HIGH":class}}
	topWidth,topModel:=trackWidthRequirement("PWR",&top,rules)
	bottomWidth,bottomModel:=trackWidthRequirement("PWR",&bottom,rules)
	if topModel!="IPC-2221" || bottomModel!="IPC-2221" { t.Fatalf("expected IPC-2221 sizing for both layers: %q %q",topModel,bottomModel) }
	if math.Abs(topWidth*2-bottomWidth)>0.02 { t.Fatalf("70 um layer should require about half the width of 35 um layer: top %.4f bottom %.4f",topWidth,bottomWidth) }
}

func TestRunDoesNotWarnForFullyMappedNegativeCopperComponents(t *testing.T) {
	layer:=odb.OdbLayer{Name:"plane",Type:"POWER_GROUND",Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperComponents:[]odb.OdbCopperComponent{
		{Index:0,NetName:"GND",NetNames:[]string{"GND"},Contours:[]odb.OdbContour{{Type:"I",Points:[][]float64{{0,0},{10,0},{10,10},{0,10},{0,0}}}}},
	}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer}},Rules{Name:"test",CheckNetConflicts:true})
	for _,f:=range report.Findings { if f.Rule=="DRC-GEOMETRY-PARTIAL-NET-ATTRIBUTION" { t.Fatalf("fully mapped negative copper should not be reported as partial: %+v",f) } }
}


func TestRunChecksClearanceOnReconstructedPositiveCopperComponents(t *testing.T) {
	layer:=odb.OdbLayer{
		Name:"TOP",Polarity:"POSITIVE",CopperGeometryReconstructed:true,
		Features:[]odb.OdbFeature{{Kind:"surface",Polarity:"N"}},
		CopperComponents:[]odb.OdbCopperComponent{
			{Index:0,NetName:"GND",NetNames:[]string{"GND"},Contours:[]odb.OdbContour{{Type:"I",Points:[][]float64{{0,0},{1,0},{1,1},{0,1},{0,0}}}}},
			{Index:1,NetName:"VIN",NetNames:[]string{"VIN"},Contours:[]odb.OdbContour{{Type:"I",Points:[][]float64{{1.1,0},{2.1,0},{2.1,1},{1.1,1},{1.1,0}}}}},
		},
	}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer}},Rules{Name:"test",MinClearanceMM:0.2})
	found:=false
	for _,finding:=range report.Findings { if finding.Rule=="PCB-MIN-COPPER-CLEARANCE" && finding.NetA=="GND" && finding.NetB=="VIN" { found=true } }
	if !found { t.Fatalf("expected clearance finding between reconstructed positive copper components: %+v",report.Findings) }
}


func TestBackdrillFindingsValidatesStopLayerAndMatchesPrimaryVia(t *testing.T) {
	rowTop,rowMid,rowBottom:=1,2,3
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{
		{Name:"top",Type:"SIGNAL",Row:&rowTop},
		{Name:"mid",Type:"SIGNAL",Row:&rowMid},
		{Name:"bottom",Type:"SIGNAL",Row:&rowBottom},
		{Name:"primary",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.3,H:0.3}},Features:[]odb.OdbFeature{
			{Kind:"pad",Symbol:1,DrillType:"plated",X:ptr(5),Y:ptr(8)},
		}},
		{Name:"back",Type:"DRILL",AddType:"BACKDRILL",StartName:"top",EndName:"mid",Attributes:map[string]string{
			".backdrill_penetrate_stop_layer":"mid",
			".drill_layer_direction":"bottom2top",
		},Symbols:map[int]odb.OdbSymbol{2:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{
			{Kind:"pad",Symbol:2,DrillType:"nonplated",X:ptr(5),Y:ptr(8)},
		}},
	}}
	raw,err:=json.Marshal(design)
	if err!=nil { t.Fatal(err) }
	var decoded odb.OdbDesign
	if err:=json.Unmarshal(raw,&decoded); err!=nil { t.Fatal(err) }
	findings:=backdrillFindings(&decoded)
	for _,finding:=range findings {
		if finding.Rule=="PCB-BACKDRILL-RESIDUAL-STUB-UNVERIFIED" { return }
	}
	t.Fatalf("expected matched backdrill with unverified residual stub warning, got %+v",findings)
}

func TestBackdrillFindingsWarnsWhenStopLayerIsOutsideSpan(t *testing.T) {
	rowTop,rowMid,rowBottom:=1,2,3
	design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{
		{Name:"top",Type:"SIGNAL",Row:&rowTop},
		{Name:"mid",Type:"SIGNAL",Row:&rowMid},
		{Name:"bottom",Type:"SIGNAL",Row:&rowBottom},
		{Name:"primary",Type:"DRILL",StartName:"top",EndName:"bottom",Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.3,H:0.3}},Features:[]odb.OdbFeature{
			{Kind:"pad",Symbol:1,DrillType:"plated",X:ptr(5),Y:ptr(8)},
		}},
		{Name:"back",Type:"DRILL",AddType:"BACKDRILL",StartName:"top",EndName:"mid",Attributes:map[string]string{
			".backdrill_penetrate_stop_layer":"bottom",
		},Symbols:map[int]odb.OdbSymbol{2:{Kind:"round",W:0.6,H:0.6}},Features:[]odb.OdbFeature{
			{Kind:"pad",Symbol:2,DrillType:"nonplated",X:ptr(5),Y:ptr(8)},
		}},
	}}
	for _,finding:=range backdrillFindings(design) {
		if finding.Rule=="PCB-BACKDRILL-STOP-LAYER-OUTSIDE-SPAN" { return }
	}
	t.Fatalf("expected stop-layer-outside-span warning")
}

func TestRunReportsIncompleteHighVoltageInsulationContext(t *testing.T) {
	report:=Run(&odb.OdbDesign{},Rules{
		Name:"test",
		NetClasses:map[string]NetClassRule{"HV":{WorkingVoltageV:400}},
	})
	for _,f:=range report.Findings {
		if f.Rule=="PCB-HV-INSULATION-CONTEXT-INCOMPLETE" { return }
	}
	t.Fatalf("expected missing IEC insulation context warning, got %+v",report.Findings)
}

func TestRunAcceptsExplicitHighVoltageInsulationContext(t *testing.T) {
	report:=Run(&odb.OdbDesign{},Rules{
		Name:"test",
		NetClasses:map[string]NetClassRule{"HV":{
			WorkingVoltageV:400,OvervoltageCategory:"II",PollutionDegree:2,
			MaterialGroup:"IIIa",AltitudeM:ptr(0),InsulationType:"reinforced",
			CoatingCondition:"uncoated",MinElectricalClearanceMM:1.0,MinCreepageMM:2.0,
		}},
	})
	for _,f:=range report.Findings {
		if f.Rule=="PCB-HV-INSULATION-CONTEXT-INCOMPLETE" { t.Fatalf("complete insulation context was rejected: %+v",f) }
	}
}

func TestRunWarnsForMissingCreepageMatrixPairs(t *testing.T) {
	report:=Run(&odb.OdbDesign{},Rules{
		Name:"test",
		NetClasses:map[string]NetClassRule{
			"HV_A":{WorkingVoltageV:400},
			"HV_B":{WorkingVoltageV:400},
			"RETURN":{},
		},
		CreepageMatrix:map[string]map[string]float64{
			"HV_A":{"HV_B":2.0},
			"HV_B":{"HV_A":2.0},
		},
	})
	missing:=0
	for _,f:=range report.Findings {
		if f.Rule=="PCB-HV-CREEPAGE-PAIR-RULE-MISSING" { missing++ }
	}
	if missing!=4 { t.Fatalf("expected four uncovered HV class pairs including same-class pairs, got %d findings: %+v",missing,report.Findings) }
}




func TestCurrentSizingConfigWarnsWhenIPC2221InputsAreIncomplete(t *testing.T) {
	report := Run(&odb.OdbDesign{}, Rules{
		Name: "test",
		NetClasses: map[string]NetClassRule{
			"POWER": {CurrentSizingModel: "IPC-2221", DesignCurrentA: 0, CopperThicknessUM: 0, MaxTempRiseC: 0},
		},
	})
	for _, finding := range report.Findings {
		if finding.Rule == "PCB-CURRENT-SIZING-CONFIG-INCOMPLETE" {
			if !strings.Contains(finding.Message, "designCurrentA") ||
				!strings.Contains(finding.Message, "copperThicknessUm") ||
				!strings.Contains(finding.Message, "maxTempRiseC") {
				t.Fatalf("missing IPC-2221 inputs were not fully identified: %+v", finding)
			}
			return
		}
	}
	t.Fatalf("expected IPC-2221 configuration warning, got %+v", report.Findings)
}

func TestCurrentSizingConfigWarnsOnUnsupportedModelAndLayerOverrides(t *testing.T) {
	design := &odb.OdbDesign{Layers: []odb.OdbLayer{{Name: "top"}, {Name: "bottom"}}}
	report := Run(design, Rules{
		Name: "test",
		NetClasses: map[string]NetClassRule{
			"UNKNOWN": {CurrentSizingModel: "IPC-2152"},
			"POWER": {
				CurrentSizingModel: "IPC-2221", DesignCurrentA: 10,
				CopperThicknessUM: 35, MaxTempRiseC: 10,
				LayerCopperThicknessUM: map[string]float64{"top": 0, "inner1": 35},
			},
		},
	})
	got := map[string]bool{}
	for _, finding := range report.Findings {
		got[finding.Rule] = true
	}
	for _, rule := range []string{
		"PCB-CURRENT-SIZING-MODEL-UNSUPPORTED",
		"PCB-CURRENT-SIZING-LAYER-THICKNESS-INVALID",
		"PCB-CURRENT-SIZING-LAYER-UNKNOWN",
	} {
		if !got[rule] {
			t.Fatalf("expected %s finding, got %+v", rule, report.Findings)
		}
	}
}

func TestCurrentSizingConfigAcceptsCompleteIPC2221Inputs(t *testing.T) {
	report := Run(&odb.OdbDesign{}, Rules{
		Name: "test",
		NetClasses: map[string]NetClassRule{
			"POWER": {
				CurrentSizingModel: "IPC-2221", DesignCurrentA: 10,
				CopperThicknessUM: 35, MaxTempRiseC: 10,
			},
		},
	})
	for _, finding := range report.Findings {
		if strings.HasPrefix(finding.Rule, "PCB-CURRENT-SIZING-") {
			t.Fatalf("complete IPC-2221 configuration should not warn: %+v", finding)
		}
	}
}

func TestCurrentSizingConfigAcceptsCompletePerLayerCopperThicknessOverrides(t *testing.T) {
	design := &odb.OdbDesign{Layers: []odb.OdbLayer{
		{Name: "top", Meta: odb.LayerMeta{Kind: "topCopper"}},
		{Name: "inner1", Meta: odb.LayerMeta{Kind: "innerCopper"}},
		{Name: "bottom", Meta: odb.LayerMeta{Kind: "bottomCopper"}},
	}}
	report := Run(design, Rules{
		Name: "test",
		NetClasses: map[string]NetClassRule{
			"POWER": {
				CurrentSizingModel: "IPC-2221", DesignCurrentA: 10,
				MaxTempRiseC: 10,
				LayerCopperThicknessUM: map[string]float64{"top": 35, "inner1": 35, "bottom": 35},
			},
		},
	})
	for _, finding := range report.Findings {
		if finding.Rule == "PCB-CURRENT-SIZING-CONFIG-INCOMPLETE" {
			t.Fatalf("complete per-layer thickness overrides should satisfy copper thickness input: %+v", finding)
		}
	}
}

func TestViaCurrentFindingsReportsZeroViasWhenNetSpansQualifiedLayers(t *testing.T) {
	topNets := []odb.Net{{Name: "PWR", Explicit: true}}
	bottomNets := []odb.Net{{Name: "PWR", Explicit: true}}
	design := &odb.OdbDesign{
		NetNames: []string{"PWR"},
		Layers: []odb.OdbLayer{
			{Name: "top", Type: "SIGNAL", Nets: &topNets},
			{Name: "bottom", Type: "SIGNAL", Nets: &bottomNets},
		},
	}
	rules := Rules{
		NetClassAssignments: map[string]string{"PWR": "POWER"},
		NetClasses: map[string]NetClassRule{"POWER": {
			DesignCurrentA: 9, ViaCurrentCapacityA: 5, ViaCurrentDeratingFactor: 0.8,
			ViaCurrentQualification: "QUAL-2026-01",
			ViaCurrentMinDrillDiameterMM: 0.3, ViaCurrentMaxDrillDiameterMM: 0.4,
			ViaCurrentStartLayer: "top", ViaCurrentEndLayer: "bottom",
		}},
	}
	findings := viaCurrentFindings(design, rules)
	for _, finding := range findings {
		if finding.Rule == "PCB-MIN-VIA-COUNT-FOR-CURRENT" {
			if finding.ActualCount == nil || finding.RequiredCount == nil ||
				*finding.ActualCount != 0 || *finding.RequiredCount != 3 {
				t.Fatalf("expected zero installed vias versus three required: %+v", finding)
			}
			return
		}
	}
	t.Fatalf("expected zero-via count error for net spanning both qualified layers, got %+v", findings)
}

func TestViaCurrentFindingsDoesNotRequireViaForSingleLayerNet(t *testing.T) {
	topNets := []odb.Net{{Name: "PWR", Explicit: true}}
	design := &odb.OdbDesign{
		NetNames: []string{"PWR"},
		Layers: []odb.OdbLayer{{Name: "top", Type: "SIGNAL", Nets: &topNets}},
	}
	rules := Rules{
		NetClassAssignments: map[string]string{"PWR": "POWER"},
		NetClasses: map[string]NetClassRule{"POWER": {
			DesignCurrentA: 9, ViaCurrentCapacityA: 5, ViaCurrentDeratingFactor: 0.8,
			ViaCurrentQualification: "QUAL-2026-01",
			ViaCurrentMinDrillDiameterMM: 0.3, ViaCurrentMaxDrillDiameterMM: 0.4,
			ViaCurrentStartLayer: "top", ViaCurrentEndLayer: "bottom",
		}},
	}
	for _, finding := range viaCurrentFindings(design, rules) {
		if finding.Rule == "PCB-MIN-VIA-COUNT-FOR-CURRENT" {
			t.Fatalf("single-layer net must not require an interlayer via: %+v", finding)
		}
	}
}

func TestViaCurrentFindingsRequiresEnoughQualifiedParallelVias(t *testing.T) {
	rowTop, rowBottom := 1, 2
	design := &odb.OdbDesign{
		Layers: []odb.OdbLayer{
			{Name: "top", Type: "SIGNAL", Row: &rowTop},
			{Name: "bottom", Type: "SIGNAL", Row: &rowBottom},
			{Name: "drill", Type: "DRILL", Symbols: map[int]odb.OdbSymbol{1: {Kind: "round", W: 0.3, H: 0.3}}, Features: []odb.OdbFeature{
				{Kind: "pad", Symbol: 1, DrillType: "plated", X: ptr(1), Y: ptr(1)},
				{Kind: "pad", Symbol: 1, DrillType: "plated", X: ptr(2), Y: ptr(2)},
			}},
		},
		ViaLinks: []odb.ViaConnection{
			{DrillLayer: "drill", X: 1, Y: 1, StartLayer: "top", EndLayer: "bottom", Pads: []odb.ViaPadRef{{LayerName: "top", NetName: "PWR"}, {LayerName: "bottom", NetName: "PWR"}}},
			{DrillLayer: "drill", X: 2, Y: 2, StartLayer: "top", EndLayer: "bottom", Pads: []odb.ViaPadRef{{LayerName: "top", NetName: "PWR"}, {LayerName: "bottom", NetName: "PWR"}}},
		},
	}
	rules := Rules{
		NetClassAssignments: map[string]string{"PWR": "POWER"},
		NetClasses: map[string]NetClassRule{"POWER": {
			DesignCurrentA: 9, ViaCurrentCapacityA: 5, ViaCurrentDeratingFactor: 0.8, ViaCurrentQualification: "QUAL-2026-01", ViaCurrentMinDrillDiameterMM: 0.3, ViaCurrentMaxDrillDiameterMM: 0.4, ViaCurrentStartLayer: "top", ViaCurrentEndLayer: "bottom",
		}},
	}
	findings := viaCurrentFindings(design, rules)
	for _, finding := range findings {
		if finding.Rule == "PCB-MIN-VIA-COUNT-FOR-CURRENT" {
			if finding.ActualCount == nil || finding.RequiredCount == nil || *finding.ActualCount != 2 || *finding.RequiredCount != 3 {
				t.Fatalf("expected two installed vias versus three required: %+v", finding)
			}
			return
		}
	}
	t.Fatalf("expected insufficient parallel via count finding, got %+v", findings)
}

func TestViaCurrentFindingsAcceptsSufficientParallelVias(t *testing.T) {
	rowTop, rowBottom := 1, 2
	features := []odb.OdbFeature{}
	links := []odb.ViaConnection{}
	for i := 1; i <= 3; i++ {
		x := float64(i)
		features = append(features, odb.OdbFeature{Kind: "pad", Symbol: 1, DrillType: "plated", X: ptr(x), Y: ptr(1)})
		links = append(links, odb.ViaConnection{DrillLayer: "drill", X: x, Y: 1, StartLayer: "top", EndLayer: "bottom", Pads: []odb.ViaPadRef{
			{LayerName: "top", NetName: "PWR"}, {LayerName: "bottom", NetName: "PWR"},
		}})
	}
	design := &odb.OdbDesign{Layers: []odb.OdbLayer{
		{Name: "top", Type: "SIGNAL", Row: &rowTop},
		{Name: "bottom", Type: "SIGNAL", Row: &rowBottom},
		{Name: "drill", Type: "DRILL", Symbols: map[int]odb.OdbSymbol{1: {Kind: "round", W: 0.3, H: 0.3}}, Features: features},
	}, ViaLinks: links}
	rules := Rules{NetClassAssignments: map[string]string{"PWR": "POWER"}, NetClasses: map[string]NetClassRule{
		"POWER": {DesignCurrentA: 9, ViaCurrentCapacityA: 5, ViaCurrentDeratingFactor: 0.8, ViaCurrentQualification: "QUAL-2026-01", ViaCurrentMinDrillDiameterMM: 0.3, ViaCurrentMaxDrillDiameterMM: 0.4, ViaCurrentStartLayer: "top", ViaCurrentEndLayer: "bottom"},
	}}
	if findings := viaCurrentFindings(design, rules); len(findings) != 0 {
		t.Fatalf("three qualified vias should satisfy 9 A at 4 A per via: %+v", findings)
	}
}

func TestViaCurrentFindingsWarnsOnAmbiguousViaNetAttribution(t *testing.T) {
	rowTop, rowBottom := 1, 2
	design := &odb.OdbDesign{Layers: []odb.OdbLayer{
		{Name: "top", Type: "SIGNAL", Row: &rowTop},
		{Name: "bottom", Type: "SIGNAL", Row: &rowBottom},
		{Name: "drill", Type: "DRILL", Symbols: map[int]odb.OdbSymbol{1: {Kind: "round", W: 0.3, H: 0.3}}, Features: []odb.OdbFeature{
			{Kind: "pad", Symbol: 1, DrillType: "plated", X: ptr(1), Y: ptr(1)},
		}},
	}, ViaLinks: []odb.ViaConnection{{DrillLayer: "drill", X: 1, Y: 1, StartLayer: "top", EndLayer: "bottom", Pads: []odb.ViaPadRef{
		{LayerName: "top", NetNames: []string{"PWR", "GND"}},
		{LayerName: "bottom", NetName: "PWR"},
	}}}}
	rules := Rules{NetClasses: map[string]NetClassRule{"POWER": {DesignCurrentA: 9, ViaCurrentCapacityA: 5}}}
	for _, finding := range viaCurrentFindings(design, rules) {
		if finding.Rule == "PCB-VIA-CURRENT-NET-AMBIGUOUS" {
			return
		}
	}
	t.Fatalf("expected ambiguous via-net attribution coverage warning")
}

func TestViaCurrentDeratingFactorMustBeWithinZeroToOne(t *testing.T) {
	rules := Rules{NetClassAssignments: map[string]string{"PWR": "POWER"}, NetClasses: map[string]NetClassRule{
		"POWER": {DesignCurrentA: 9, ViaCurrentCapacityA: 5, ViaCurrentDeratingFactor: 1.2},
	}}
	findings := viaCurrentFindings(&odb.OdbDesign{}, rules)
	for _, finding := range findings {
		if finding.Rule == "PCB-VIA-CURRENT-CONFIG-INVALID" {
			return
		}
	}
	t.Fatalf("expected invalid derating factor warning")
}
