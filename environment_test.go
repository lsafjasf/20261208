package experimentledger

import "testing"

func TestEnvironmentCompleteness(t *testing.T) {
	missingBoth := testEnvironment(t, nil, nil)
	if missingBoth.Complete() {
		t.Fatal("environment without dependencies or external inputs must be partial")
	}
	if got := missingBoth.MissingFields(); len(got) != 2 {
		t.Fatalf("missing fields = %v, want dependencies and external_inputs", got)
	}

	missingInput := testEnvironment(t, map[string]string{"lib": "1.2.3"}, nil)
	if missingInput.Complete() {
		t.Fatal("environment without external inputs must be partial")
	}
	if got := missingInput.MissingFields(); len(got) != 1 || got[0] != "external_inputs" {
		t.Fatalf("missing fields = %v, want external_inputs", got)
	}

	complete := testEnvironment(t,
		map[string]string{"lib": "1.2.3"},
		map[string]string{"fixture.csv": "sha256:abc"},
	)
	if !complete.Complete() {
		t.Fatal("complete environment reported partial")
	}

	blankVersion := testEnvironment(t, map[string]string{"lib": "  "}, map[string]string{"fixture": "v1"})
	if blankVersion.Complete() {
		t.Fatal("blank dependency version must count as a missing dependency version")
	}
}

func TestEnvironmentFingerprint(t *testing.T) {
	a := testEnvironment(t,
		map[string]string{"a": "1.0", "b": "2.0"},
		map[string]string{"input": "v1"},
	)
	b := testEnvironment(t,
		map[string]string{"b": "2.0", "a": "1.0"},
		map[string]string{"input": "v1"},
	)
	if a.Fingerprint != b.Fingerprint {
		t.Fatalf("fingerprint should not depend on map insertion order: %s != %s", a.Fingerprint, b.Fingerprint)
	}
	c := testEnvironment(t,
		map[string]string{"a": "1.1", "b": "2.0"},
		map[string]string{"input": "v1"},
	)
	if a.Fingerprint == c.Fingerprint {
		t.Fatal("changed dependency version must change fingerprint")
	}
}
