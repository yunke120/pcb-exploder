package odb

import "testing"

func fp(v float64) *float64 { return &v }

func testLine(x1, y1, x2, y2 float64) OdbFeature {
	return OdbFeature{Kind: "line", Symbol: 1, Polarity: "P", X1: fp(x1), Y1: fp(y1), X2: fp(x2), Y2: fp(y2)}
}

func testLayer(features ...OdbFeature) OdbLayer {
	return OdbLayer{
		Features: features,
		Symbols: map[int]OdbSymbol{1: {Kind: "round", W: 0.2, H: 0.2, D: fp(0.2)}},
	}
}

func TestSegmentDistanceCrossingAndTConnection(t *testing.T) {
	if d := segmentDistance(0, 0, 2, 2, 0, 2, 2, 0); d != 0 {
		t.Fatalf("crossing segments distance = %g, want 0", d)
	}
	if d := segmentDistance(0, 0, 2, 0, 1, 0, 1, 1); d != 0 {
		t.Fatalf("T-connected segments distance = %g, want 0", d)
	}
	if d := segmentDistance(0, 0, 2, 0, 0, 0.5, 2, 0.5); d < 0.499999 || d > 0.500001 {
		t.Fatalf("parallel segments distance = %g, want 0.5", d)
	}
}

func TestComputeOdbNetsJoinsCrossingTracks(t *testing.T) {
	layer := testLayer(
		testLine(0, 0, 10, 10),
		testLine(0, 10, 10, 0),
	)
	nets := ComputeOdbNets(&layer, &Netlist{})
	if len(nets) != 1 || len(nets[0].PrimitiveIdxs) != 2 {
		t.Fatalf("crossing tracks should form one copper component, got %#v", nets)
	}
}

func TestComputeOdbNetsJoinsTTracks(t *testing.T) {
	layer := testLayer(
		testLine(0, 0, 10, 0),
		testLine(5, 0, 5, 5),
	)
	nets := ComputeOdbNets(&layer, &Netlist{})
	if len(nets) != 1 || len(nets[0].PrimitiveIdxs) != 2 {
		t.Fatalf("T-connected tracks should form one copper component, got %#v", nets)
	}
}

func TestComputeOdbNetsDoesNotJoinSeparatedTracks(t *testing.T) {
	layer := testLayer(
		testLine(0, 0, 10, 0),
		testLine(0, 1, 10, 1),
	)
	nets := ComputeOdbNets(&layer, &Netlist{})
	if len(nets) != 2 {
		t.Fatalf("separated tracks should remain separate, got %#v", nets)
	}
}

func TestComputeOdbNetsDetectsLineCrossingNarrowSurface(t *testing.T) {
	line := testLine(-1, 0, 1, 0)
	surface := OdbFeature{
		Kind: "surface", Polarity: "P",
		Poly: [][]float64{{-0.05, -0.2}, {0.05, -0.2}, {0.05, 0.2}, {-0.05, 0.2}},
	}
	layer := testLayer(line, surface)
	nets := ComputeOdbNets(&layer, &Netlist{})
	if len(nets) != 1 || len(nets[0].PrimitiveIdxs) != 2 {
		t.Fatalf("line crossing narrow surface should connect even when sample points miss it, got %#v", nets)
	}
}

func TestSegmentDoesNotJoinSurfaceOnlyInsideHole(t *testing.T) {
	surface := &OdbFeature{
		Kind: "surface",
		Poly: [][]float64{{-2, -2}, {2, -2}, {2, 2}, {-2, 2}},
		Holes: [][][]float64{{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}},
	}
	if segmentTouchesSurface(surface, -0.5, 0, 0.5, 0) {
		t.Fatal("segment entirely inside a surface hole must not connect to copper")
	}
}
