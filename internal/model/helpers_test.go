package model

import "testing"

func TestNormalizeNameIsConservative(t *testing.T) {
	cases := map[string]string{
		" 李 伟 ":   "李伟",
		"ＬＩ　ＷＥＩ":  "liwei",
		"王\t秀\n英": "王秀英",
	}
	for in, want := range cases {
		if got := NormalizeName(in); got != want {
			t.Fatalf("NormalizeName(%q)=%q want %q", in, got, want)
		}
	}
}

func TestTimeSpanOverlapAndGap(t *testing.T) {
	a := TimeSpan{StartYear: 1912, EndYear: 1915}
	b := TimeSpan{StartYear: 1913, EndYear: 1913}
	if !a.Overlaps(b) {
		t.Fatal("expected overlap")
	}
	if got := a.GapYears(b); got != 0 {
		t.Fatalf("overlap gap=%d", got)
	}
	c := TimeSpan{StartYear: 1982, EndYear: 1985}
	if a.Overlaps(c) {
		t.Fatal("cross-era spans must not overlap")
	}
	if got := a.GapYears(c); got != 67 {
		t.Fatalf("gap=%d want 67", got)
	}
	var unknown TimeSpan
	if unknown.Overlaps(a) || unknown.Known() {
		t.Fatal("unknown time must not be treated as fact")
	}
}

func TestChainDetectsTampering(t *testing.T) {
	st := NewState(Now())
	if _, err := st.AppendRevision(Now(), "tester", "import", func(r *Revision) {
		r.Note = "first"
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendRevision(Now(), "tester", "merge", func(r *Revision) {
		r.OutputIDs = []string{"ent-1"}
	}); err != nil {
		t.Fatal(err)
	}
	if err := VerifyState(st); err != nil {
		t.Fatalf("fresh state: %v", err)
	}
	st.Revisions[0].Note = "tampered"
	if err := VerifyState(st); err == nil {
		t.Fatal("expected revision tamper to be detected")
	}
}
