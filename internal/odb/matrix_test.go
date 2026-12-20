package odb

import "testing"

func TestParseMatrixPolarity(t *testing.T) {
	input := `STEP {
NAME=pcb
}
LAYER {
ROW=1
TYPE=SIGNAL
NAME=top
POLARITY=POSITIVE
}
LAYER {
ROW=2
TYPE=POWER_GROUND
NAME=plane
POLARITY=negative
}
LAYER {
ROW=3
TYPE=SIGNAL
NAME=inner
}`

	layers := parseMatrix(input)
	if len(layers) != 3 {
		t.Fatalf("expected 3 matrix layers, got %d", len(layers))
	}
	if layers[0].Polarity != "POSITIVE" {
		t.Fatalf("positive polarity was not preserved: %+v", layers[0])
	}
	if layers[1].Polarity != "NEGATIVE" {
		t.Fatalf("lowercase negative polarity was not recognized: %+v", layers[1])
	}
	if layers[2].Polarity != "POSITIVE" {
		t.Fatalf("missing polarity should default to positive: %+v", layers[2])
	}
}


func TestParseLayerAttributesPreservesBackdrillMetadata(t *testing.T) {
	attrs:=parseLayerAttributes(`.backdrill_penetrate_stop_layer=signal_2
.drill_layer_direction=bottom2top
.backdrill_max_depth=125.0
`)
	if attrs[".backdrill_penetrate_stop_layer"]!="signal_2" { t.Fatalf("unexpected stop layer: %+v",attrs) }
	if attrs[".drill_layer_direction"]!="bottom2top" { t.Fatalf("unexpected drill direction: %+v",attrs) }
	if attrs[".backdrill_max_depth"]!="125.0" { t.Fatalf("unexpected max depth: %+v",attrs) }
}
