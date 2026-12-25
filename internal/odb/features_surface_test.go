package odb

import (
	"math"
	"testing"
)

func TestParseSurfacePreservesMultipleIslandsHolesAndArcs(t *testing.T) {
	parsed := parseFeatures(`S P 0
OB 0 0 I
OC 1 0 0.5 0 Y
OS 1 1
OS 0 1
OS 0 0
OE
OB 0.2 0.2 H
OS 0.8 0.2
OS 0.8 0.8
OS 0.2 0.8
OS 0.2 0.2
OE
OB 0.35 0.35 I
OS 0.65 0.35
OS 0.65 0.65
OS 0.35 0.65
OS 0.35 0.35
OE
OB 2 0 I
OS 3 0
OS 3 1
OS 2 1
OS 2 0
OE
SE`)
	if len(parsed.features) != 1 { t.Fatalf("expected one surface feature, got %d", len(parsed.features)) }
	f := parsed.features[0]
	if f.GeometryIncomplete { t.Fatalf("valid arcs and nested contours must not be incomplete: %+v", f) }
	if len(f.Contours) != 4 { t.Fatalf("expected 4 retained contours, got %d", len(f.Contours)) }
	if f.Contours[0].Type != "I" || f.Contours[1].Type != "H" || f.Contours[2].Type != "I" || f.Contours[3].Type != "I" {
		t.Fatalf("contour types/order were not preserved: %+v", f.Contours)
	}
	if len(f.Contours[0].Points) < 10 { t.Fatalf("OC arc was not flattened into a sufficiently detailed contour: %d points", len(f.Contours[0].Points)) }
	for _, p := range f.Contours[0].Points {
		if math.IsNaN(p[0]) || math.IsNaN(p[1]) || math.IsInf(p[0], 0) || math.IsInf(p[1], 0) { t.Fatalf("invalid arc point: %v", p) }
	}
}

func TestFlattenSurfaceArcRejectsInvalidRadius(t *testing.T) {
	if _, ok := flattenSurfaceArc(1, 0, 0, 2, 0, 0, false); ok {
		t.Fatal("arc with inconsistent start/end radii must be rejected")
	}
}

func TestParseSurfaceRejectsOpenContour(t *testing.T) {
	parsed := parseFeatures(`S P 0
OB 0 0 I
OS 1 0
OS 1 1
OS 0 1
OE
SE`)
	if len(parsed.features) != 1 { t.Fatalf("expected surface to be retained with warning metadata, got %d", len(parsed.features)) }
	if !parsed.features[0].GeometryIncomplete { t.Fatal("open contour must be marked incomplete") }
}

func TestParseFeaturesCountsTextAndBarcodeInFIDSequence(t *testing.T) {
	parsed:=parseFeatures(`$0 r10
P 1 1 0 P 0 0
T 2 2 standard P 8 1 1 1 1 'TEXT'
B 3 3 0 P 0 0
P 4 4 0 P 0 0`)
	if len(parsed.features)!=2 { t.Fatalf("expected two parsed pads, got %d",len(parsed.features)) }
	if parsed.features[0].SourceIndex!=0 || parsed.features[1].SourceIndex!=3 { t.Fatalf("unsupported text/barcode records shifted FID sequence: %+v",parsed.features) }
	if parsed.sourceFeatureCount!=4 { t.Fatalf("expected four source feature records, got %d",parsed.sourceFeatureCount) }
}

func TestParseProfileViewBoxIncludesSurfaceArcExtents(t *testing.T) {
	input:=`UNITS=MM
S P 0
OB 0 0 I
OS 20 0
OC 20 20 20 10 N
OS 0 20
OS 0 0
OE
SE`
	vb,ok:=parseProfile(input)
	if !ok { t.Fatal("expected valid profile view box") }
	if math.Abs((vb.MinX+vb.W)-30)>0.02 { t.Fatalf("arc extremum missing from profile view box: %+v",vb) }
}

func TestFeatureUnitsScaleCoordinatesAndSymbolDimensions(t *testing.T) {
	metric:=parseFeatures("UNITS=MM\n$0 r100\n$1 rect20x60 I\nP 10 20 0 P 0 0")
	if len(metric.features)!=1 { t.Fatalf("expected metric pad: %+v",metric) }
	if math.Abs(*metric.features[0].X-10)>1e-9 || math.Abs(*metric.features[0].Y-20)>1e-9 { t.Fatalf("MM coordinates were not kept in mm: %+v",metric.features[0]) }
	if math.Abs(metric.symbols[0].W-0.1)>1e-9 { t.Fatalf("UNITS=MM standard symbol should default to microns: %+v",metric.symbols[0]) }
	if math.Abs(metric.symbols[1].W-20*milToMm)>1e-9 { t.Fatalf("explicit I suffix should select mils: %+v",metric.symbols[1]) }
	imperial:=parseFeatures("UNITS=INCH\n$0 r100\nP 1 2 0 P 0 0")
	if math.Abs(*imperial.features[0].X-25.4)>1e-9 || math.Abs(imperial.symbols[0].W-100*milToMm)>1e-9 { t.Fatalf("imperial units conversion mismatch: %+v",imperial) }
}

func TestParseThermalSymbolRoundedSquareParameters(t *testing.T) {
	sym,ok:=parseThermalSymbolScale("s_ths40x30x90x4x4xr4x123",micronToMm)
	if !ok { t.Fatal("rounded square thermal should parse") }
	if math.Abs(sym.W-0.04)>1e-9 || math.Abs(*sym.Inner-0.03)>1e-9 || math.Abs(sym.ThermalCornerRadius-0.004)>1e-9 || sym.ThermalCorners!="123" { t.Fatalf("rounded-square parameters not retained: %+v",sym) }
}

func TestParseMetricSurfaceCoordinatesAndArc(t *testing.T) {
	parsed:=parseFeatures("UNITS=MM\nS P 0\nOB 0 0 I\nOC 10 0 5 0 N\nOS 10 10\nOS 0 10\nOS 0 0\nOE\nSE")
	if len(parsed.features)!=1 || parsed.features[0].GeometryIncomplete { t.Fatalf("expected valid metric surface: %+v",parsed.features) }
	pts:=parsed.features[0].Contours[0].Points
	maxX:=math.Inf(-1)
	for _,p:=range pts { maxX=math.Max(maxX,p[0]) }
	if math.Abs(pts[0][0])>1e-9 || math.Abs(maxX-10)>1e-9 { t.Fatalf("surface coordinates were not interpreted as mm: %+v",pts) }
	if parsed.vb.W<10 || parsed.vb.W>10.1 { t.Fatalf("metric arc viewbox has wrong scale: %+v",parsed.vb) }
}
