package odb

import "testing"

func TestParseSurfaceMarksUnsupportedArcAndIslandTopology(t *testing.T) {
	arc := parseFeatures(`S P 0
OB 0 0 I
OS 1 0
OC 1 1 0.5 0.5 Y
OS 0 1
OE
SE`)
	if len(arc.features) != 1 || !arc.features[0].GeometryIncomplete {
		t.Fatalf("surface containing OC arc must be marked incomplete: %+v", arc.features)
	}

	islands := parseFeatures(`S P 0
OB 0 0 I
OS 1 0
OS 1 1
OS 0 1
OE
OB 2 0 I
OS 3 0
OS 3 1
OS 2 1
OE
SE`)
	if len(islands.features) != 1 || !islands.features[0].GeometryIncomplete {
		t.Fatalf("multi-island surface must be marked incomplete: %+v", islands.features)
	}

	supported := parseFeatures(`S P 0
OB 0 0 I
OS 2 0
OS 2 2
OS 0 2
OE
OB 0.5 0.5 H
OS 1.5 0.5
OS 1.5 1.5
OS 0.5 1.5
OE
SE`)
	if len(supported.features) != 1 || supported.features[0].GeometryIncomplete {
		t.Fatalf("single island with a hole should remain supported: %+v", supported.features)
	}
}
