package odb

import (
	"math"
	"testing"
)

func TestParseProfileContoursPreservesBoardOutlineAndHoleInMM(t *testing.T) {
	input := `UNITS=MM
ID=58
F 1
S P 0
OB 0 0 I
OS 20 0
OC 20 20 20 10 Y
OS 0 20
OS 0 0
OE
OB 5 5 H
OS 5 10
OS 10 10
OS 10 5
OS 5 5
OE
SE`
	contours, complete := parseProfileContours(input)
	if !complete { t.Fatalf("expected complete profile, got %+v", contours) }
	if len(contours) != 2 || contours[0].Type != "I" || contours[1].Type != "H" { t.Fatalf("unexpected contour topology: %+v", contours) }
	if math.Abs(contours[0].Points[1][0]-20) > 1e-9 { t.Fatalf("MM units were not preserved: %v", contours[0].Points[1]) }
	if len(contours[0].Points) < 10 { t.Fatalf("profile OC arc was not flattened: %d points", len(contours[0].Points)) }
}

func TestParseProfileContoursConvertsInchesToMM(t *testing.T) {
	input := `UNITS=INCH
S P 0
OB 0 0 I
OS 1 0
OS 1 1
OS 0 1
OS 0 0
OE
SE`
	contours, complete := parseProfileContours(input)
	if !complete || len(contours) != 1 { t.Fatalf("unexpected profile: complete=%v contours=%+v", complete, contours) }
	if math.Abs(contours[0].Points[1][0]-25.4) > 1e-9 { t.Fatalf("inch conversion failed: %v", contours[0].Points[1]) }
}

func TestParseProfileContoursMarksMissingUnitsAndOpenContourIncomplete(t *testing.T) {
	missingUnits := `S P 0
OB 0 0 I
OS 1 0
OS 1 1
OS 0 0
OE
SE`
	if contours, complete := parseProfileContours(missingUnits); complete || contours != nil { t.Fatalf("missing units must be rejected: %+v complete=%v", contours, complete) }
	openContour := `UNITS=MM
S P 0
OB 0 0 I
OS 1 0
OS 1 1
OS 0 1
OE
SE`
	if _, complete := parseProfileContours(openContour); complete { t.Fatal("open contour must be marked incomplete") }
}
