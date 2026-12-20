package odb

import "testing"

func TestAssignPositiveCopperNetsRejectsBoundaryOnlyComponentContact(t *testing.T) {
	layer := OdbLayer{
		Name: "top",
		Features: []OdbFeature{{
			Kind: "pad", Symbol: 1, Polarity: "P",
			X: floatPtrODB(0), Y: floatPtrODB(0),
		}},
		Symbols: map[int]OdbSymbol{1: {Kind: "round", W: 1, H: 1, D: floatPtrODB(1)}},
		CopperComponents: []OdbCopperComponent{{
			Index: 0,
			Contours: []OdbContour{{
				Type: "I",
				// The component begins exactly at the pad's rightmost edge.
				// Their intersection has zero area: boundary contact alone must
				// not transfer this pad's explicit net ownership.
				Points: [][]float64{{0.5, -1}, {2, -1}, {2, 1}, {0.5, 1}, {0.5, -1}},
			}},
		}},
	}
	nets := []Net{{ID: 0, Name: "+12V7", PrimitiveIdxs: []int{0}, Explicit: true}}
	layer.Nets = &nets

	warnings := AssignPositiveCopperNets(&layer)
	if len(warnings) == 0 {
		t.Fatal("unassigned reconstructed component should remain visible as a warning")
	}
	if len(layer.CopperComponents[0].NetNames) != 0 || layer.CopperComponents[0].NetName != "" {
		t.Fatalf("boundary-only contact must not assign a net to the component: %+v", layer.CopperComponents[0])
	}
}

func TestAssignPositiveCopperNetsAcceptsPositiveAreaOverlap(t *testing.T) {
	layer := OdbLayer{
		Name: "top",
		Features: []OdbFeature{{
			Kind: "pad", Symbol: 1, Polarity: "P",
			X: floatPtrODB(0), Y: floatPtrODB(0),
		}},
		Symbols: map[int]OdbSymbol{1: {Kind: "round", W: 1, H: 1, D: floatPtrODB(1)}},
		CopperComponents: []OdbCopperComponent{{
			Index: 0,
			Contours: []OdbContour{{
				Type: "I",
				Points: [][]float64{{0.4, -1}, {2, -1}, {2, 1}, {0.4, 1}, {0.4, -1}},
			}},
		}},
	}
	nets := []Net{{ID: 0, Name: "+12V7", PrimitiveIdxs: []int{0}, Explicit: true}}
	layer.Nets = &nets

	AssignPositiveCopperNets(&layer)
	if layer.CopperComponents[0].NetName != "+12V7" {
		t.Fatalf("positive-area overlap should preserve net attribution: %+v", layer.CopperComponents[0])
	}
}
