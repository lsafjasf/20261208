package boundary

import "testing"

func TestBuildMockProbeRecordsBoundaryDifferences(t *testing.T) {
	document, err := BuildMockProbe()
	if err != nil {
		t.Fatalf("BuildMockProbe: %v", err)
	}
	if len(document.DateProbes) != 6 {
		t.Fatalf("date probes = %d, want 6", len(document.DateProbes))
	}
	if len(document.TransitionEdgeProbes) != 8 {
		t.Fatalf("edge probes = %d, want 8", len(document.TransitionEdgeProbes))
	}

	var springGap, fallAmbiguous *DateProbe
	for i := range document.DateProbes {
		probe := &document.DateProbes[i]
		switch probe.Label {
		case "spring-missing-hour-start":
			springGap = probe
		case "fall-ambiguous-hour-start":
			fallAmbiguous = probe
		}
	}
	if springGap == nil || springGap.ReturnedWallMatchesInput {
		t.Fatalf("spring gap probe must show Go normalization mismatch: %+v", springGap)
	}
	if fallAmbiguous == nil || !fallAmbiguous.ReturnedWallMatchesInput {
		t.Fatalf("fall ambiguous probe should preserve wall text: %+v", fallAmbiguous)
	}

	foundFirst := false
	for _, edge := range document.TransitionEdgeProbes {
		if edge.Label == "fall-repeated-hour-first-start" {
			foundFirst = true
			if edge.Local != "2026-11-01T01:00:00" || edge.ZoneAbbreviation != "LDT" {
				t.Fatalf("first fall edge = %+v", edge)
			}
		}
	}
	if !foundFirst {
		t.Fatal("missing explicit first fall occurrence edge")
	}
}
