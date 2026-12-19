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


func TestComputeOdbNetsReportsConflictingNetNames(t *testing.T) {
	layer := testLayer(
		OdbFeature{Kind: "pad", Symbol: 1, Polarity: "P", X: fp(0), Y: fp(0)},
		testLine(0, 0, 2, 0),
		OdbFeature{Kind: "pad", Symbol: 1, Polarity: "P", X: fp(2), Y: fp(0)},
	)
	nl := &Netlist{
		NetNames: []string{"", "POWER_A", "POWER_B"},
		Seeds: []NetlistSeed{
			{Netref: 1, X: 0, Y: 0},
			{Netref: 2, X: 2, Y: 0},
		},
	}
	nets := ComputeOdbNets(&layer, nl)
	if len(nets) != 1 {
		t.Fatalf("physically connected copper with conflicting net refs should remain one component, got %#v", nets)
	}
	got := nets[0]
	if !got.Conflict {
		t.Fatalf("expected a net-name conflict, got %#v", got)
	}
	if got.Explicit {
		t.Fatalf("conflicted component must not be exposed as a valid explicit net: %#v", got)
	}
	if len(got.PrimitiveIdxs) != 3 {
		t.Fatalf("conflict component should contain both pads and connecting track, got %#v", got.PrimitiveIdxs)
	}
	if len(got.ConflictNetNames) != 2 || got.ConflictNetNames[0] != "POWER_A" || got.ConflictNetNames[1] != "POWER_B" {
		t.Fatalf("unexpected conflicting net names: %#v", got.ConflictNetNames)
	}
}

func TestComputeOdbNetsKeepsSingleNetNameAcrossComponent(t *testing.T) {
	layer := testLayer(
		OdbFeature{Kind: "pad", Symbol: 1, Polarity: "P", X: fp(0), Y: fp(0)},
		testLine(0, 0, 2, 0),
		OdbFeature{Kind: "pad", Symbol: 1, Polarity: "P", X: fp(2), Y: fp(0)},
	)
	nl := &Netlist{
		NetNames: []string{"", "POWER_A"},
		Seeds: []NetlistSeed{
			{Netref: 1, X: 0, Y: 0},
			{Netref: 1, X: 2, Y: 0},
		},
	}
	nets := ComputeOdbNets(&layer, nl)
	if len(nets) != 1 || !nets[0].Explicit || nets[0].Conflict || nets[0].Name != "POWER_A" {
		t.Fatalf("a single netref should retain normal explicit-net behavior, got %#v", nets)
	}
	if len(nets[0].PrimitiveIdxs) != 3 {
		t.Fatalf("all connected primitives should inherit the single netref, got %#v", nets[0].PrimitiveIdxs)
	}
}
