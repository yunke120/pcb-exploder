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

func TestComputeOdbNetsDoesNotSnapAcrossRealClearanceGap(t *testing.T) {
	layer := testLayer(
		OdbFeature{Kind: "pad", Symbol: 1, Polarity: "P", X: fp(0), Y: fp(0)},
		testLine(0, 0, 1, 0),
		testLine(1.05, 0, 2.05, 0),
		OdbFeature{Kind: "pad", Symbol: 1, Polarity: "P", X: fp(2.05), Y: fp(0)},
	)
	// 20 um copper width on each trace leaves a 30 um physical gap.
	layer.Symbols[1] = OdbSymbol{Kind: "round", W: 0.02, H: 0.02, D: fp(0.02)}
	nl := &Netlist{
		NetNames: []string{"", "AGND", "+12V7"},
		Seeds: []NetlistSeed{
			{Netref: 1, X: 0, Y: 0},
			{Netref: 2, X: 2.05, Y: 0},
		},
	}
	nets := ComputeOdbNets(&layer, nl)
	if len(nets) != 2 {
		t.Fatalf("traces separated by a real copper gap must remain two nets, got %#v", nets)
	}
	for _, net := range nets {
		if net.Conflict {
			t.Fatalf("a geometric clearance gap must not create a net conflict: %#v", nets)
		}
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


func TestPadShapeTraceContactRespectsDonutHole(t *testing.T) {
	sym:=OdbSymbol{Kind:"donut",W:4,H:4,D:fp(4),Inner:fp(2)}
	pad:=OdbFeature{Kind:"pad",X:fp(0),Y:fp(0)}
	if padTouchesPolyline(pad,sym,[][2]float64{{-0.5,0},{0.5,0}},0.1) { t.Fatal("trace inside donut hole must not connect") }
	if !padTouchesPolyline(pad,sym,[][2]float64{{0.9,0},{1.1,0}},0.1) { t.Fatal("trace touching donut inner ring should connect") }
}
func TestPadShapeRotationAndRectEdge(t *testing.T) {
	sym:=OdbSymbol{Kind:"rect",W:4,H:1}; pad:=OdbFeature{Kind:"pad",X:fp(0),Y:fp(0),Rotation:fp(90)}
	if !padTouchesPolyline(pad,sym,[][2]float64{{0,1.8},{0,2.2}},0.05) { t.Fatal("rotated rectangular pad should connect at long edge") }
	if padTouchesPolyline(pad,sym,[][2]float64{{1.8,0},{2.2,0}},0.05) { t.Fatal("trace outside rotated rectangle should not connect") }
}
func TestParseMatrixDrillSpan(t *testing.T) {
	m:=parseMatrix("STEP {\nNAME=pcb\n}\nLAYER {\nROW=1\nTYPE=SIGNAL\nNAME=top\n}\nLAYER {\nROW=2\nTYPE=DRILL\nNAME=via1\nSTART_NAME=top\nEND_NAME=bottom\n}\nLAYER {\nROW=3\nTYPE=SIGNAL\nNAME=bottom\n}")
	if len(m)!=3||m[1].StartName!="top"||m[1].EndName!="bottom" { t.Fatalf("drill span not parsed: %#v",m) }
}
func TestParseFeatureDrillAttribute(t *testing.T) {
	p:=parseFeatures("$0 r20\n@0 .drill\nP 0 0 0 P 1 0;0=2;ID=9")
	if len(p.features)!=1||p.features[0].DrillType!="via" { t.Fatalf("drill attr not decoded: %#v",p.features) }
}


func TestComputeOdbNetsConnectsTraceToPadCopperOutline(t *testing.T) {
	layer:=testLayer(
		OdbFeature{Kind:"pad",Symbol:2,Polarity:"P",X:fp(0),Y:fp(0)},
		testLine(0.8,0.4,2,0.4),
	)
	layer.Symbols[2]=OdbSymbol{Kind:"rect",W:2,H:1}
	nets:=ComputeOdbNets(&layer,&Netlist{})
	if len(nets)!=1 { t.Fatalf("trace touching rectangular pad edge should connect, got %#v",nets) }
}
func TestComputeOdbNetsDoesNotConnectTraceInsideDonutHole(t *testing.T) {
	layer:=testLayer(
		OdbFeature{Kind:"pad",Symbol:2,Polarity:"P",X:fp(0),Y:fp(0)},
		testLine(-0.5,0,0.5,0),
	)
	layer.Symbols[2]=OdbSymbol{Kind:"donut",W:4,H:4,D:fp(4),Inner:fp(2)}
	nets:=ComputeOdbNets(&layer,&Netlist{})
	if len(nets)!=2 { t.Fatalf("trace entirely in donut hole must remain disconnected, got %#v",nets) }
}
func TestComputeOdbNetsConnectsArcMidpointToTrace(t *testing.T) {
	arc:=OdbFeature{Kind:"arc",Symbol:1,Polarity:"P",X1:fp(1),Y1:fp(0),X2:fp(0),Y2:fp(1),Cx:fp(0),Cy:fp(0)}
	line:=testLine(0.65,0.65,0.85,0.85)
	layer:=testLayer(arc,line)
	nets:=ComputeOdbNets(&layer,&Netlist{})
	if len(nets)!=1 { t.Fatalf("trace touching arc midpoint should connect, got %#v",nets) }
}
func TestBuildViaConnectivityAndCrossLayerShort(t *testing.T) {
	padTop:=OdbFeature{Kind:"pad",Symbol:1,Polarity:"P",X:fp(1),Y:fp(2)}
	padBottom:=OdbFeature{Kind:"pad",Symbol:1,Polarity:"P",X:fp(1),Y:fp(2)}
	top:=OdbLayer{Name:"top",Type:"SIGNAL",Features:[]OdbFeature{padTop},Nets:&[]Net{{ID:0,Name:"VIN",PrimitiveIdxs:[]int{0},Explicit:true}}}
	bottom:=OdbLayer{Name:"bottom",Type:"SIGNAL",Features:[]OdbFeature{padBottom},Nets:&[]Net{{ID:0,Name:"GND",PrimitiveIdxs:[]int{0},Explicit:true}}}
	drill:=OdbLayer{Name:"via1",Type:"DRILL",StartName:"top",EndName:"bottom",Features:[]OdbFeature{{Kind:"pad",X:fp(1),Y:fp(2),DrillType:"via"}}}
	copper:=[]MatrixLayer{{Name:"top",Type:"SIGNAL",Row:1},{Name:"bottom",Type:"SIGNAL",Row:3}}
	links,shorts:=buildViaConnectivity([]OdbLayer{top,bottom,drill},copper,nil)
	if len(links)!=1 || len(links[0].Pads)!=2 { t.Fatalf("expected one two-layer via link, got %#v",links) }
	if len(shorts)!=1 || len(shorts[0].NetNames)!=2 { t.Fatalf("different net names across via must be reported as short, got %#v",shorts) }
}
func TestBuildViaConnectivitySkipsNonPlatedAndBackdrill(t *testing.T) {
	pad:=OdbFeature{Kind:"pad",Symbol:1,Polarity:"P",X:fp(0),Y:fp(0)}
	a:=OdbLayer{Name:"top",Type:"SIGNAL",Features:[]OdbFeature{pad},Nets:&[]Net{{Name:"A",PrimitiveIdxs:[]int{0},Explicit:true}}}
	b:=OdbLayer{Name:"bottom",Type:"SIGNAL",Features:[]OdbFeature{pad},Nets:&[]Net{{Name:"A",PrimitiveIdxs:[]int{0},Explicit:true}}}
	nonplated:=OdbLayer{Name:"npth",Type:"DRILL",StartName:"top",EndName:"bottom",Features:[]OdbFeature{{Kind:"pad",X:fp(0),Y:fp(0),DrillType:"non_plated"}}}
	backdrill:=OdbLayer{Name:"bd",Type:"DRILL",AddType:"BACKDRILL",StartName:"top",EndName:"bottom",Features:[]OdbFeature{{Kind:"pad",X:fp(0),Y:fp(0),DrillType:"via"}}}
	copper:=[]MatrixLayer{{Name:"top",Type:"SIGNAL",Row:1},{Name:"bottom",Type:"SIGNAL",Row:2}}
	links,_:=buildViaConnectivity([]OdbLayer{a,b,nonplated,backdrill},copper,nil)
	if len(links)!=0 { t.Fatalf("non-plated and backdrill features must not create through connections, got %#v",links) }
}


func TestPadTouchesPadRespectsDonutHole(t *testing.T) {
	donut := OdbFeature{Kind:"pad",X:fp(0),Y:fp(0)}
	innerPad := OdbFeature{Kind:"pad",X:fp(0),Y:fp(0)}
	donutSym := OdbSymbol{Kind:"donut",W:4,H:4,D:fp(4),Inner:fp(2)}
	innerSym := OdbSymbol{Kind:"rect",W:0.5,H:0.5}
	if padTouchesPad(donut,donutSym,innerPad,innerSym) {
		t.Fatal("a pad fully inside a donut hole must not connect to the annular copper")
	}
	nearby := OdbFeature{Kind:"pad",X:fp(1.1),Y:fp(0)}
	if !padTouchesPad(donut,donutSym,nearby,innerSym) {
		t.Fatal("a pad overlapping the donut copper ring should connect")
	}
}
