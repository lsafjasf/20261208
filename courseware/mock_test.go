package courseware

import "testing"

func TestMockLoadIsDeepCopy(t *testing.T) {
	source := NewMockSource()
	first, err := source.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	first.Pages[0].Regions[0].Summary = "外部篡改"

	second, err := source.Load()
	if err != nil {
		t.Fatalf("second Load: %v", err)
	}
	if second.Pages[0].Regions[0].Summary == "外部篡改" {
		t.Fatal("Load 返回的不是深拷贝，mock 内部状态被污染")
	}
}

func TestMutateImageKeepsRegionAndBumpsVersion(t *testing.T) {
	source := NewMockSource()
	before, err := source.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	_, regionBefore, err := before.Region("p-01", "r-bar")
	if err != nil {
		t.Fatalf("Region: %v", err)
	}

	newVersion, err := source.MutateImage("p-01", "r-bar", "换版后的柱状图", &ChartFacts{
		ChartType: "bar",
		Title:     "2026 Q4 产品线销售额",
		Unit:      "万元",
		Series:    []string{"耳机"},
	}, nil)
	if err != nil {
		t.Fatalf("MutateImage: %v", err)
	}
	if newVersion != "v4" {
		t.Fatalf("页面版本应为 v4，实际 %s", newVersion)
	}

	after, err := source.Load()
	if err != nil {
		t.Fatalf("Load after mutate: %v", err)
	}
	pageAfter, regionAfter, err := after.Region("p-01", "r-bar")
	if err != nil {
		t.Fatalf("Region after mutate: %v", err)
	}
	if pageAfter.Version != "v4" {
		t.Fatalf("页面版本未持久化：%s", pageAfter.Version)
	}
	if regionAfter.Revision == regionBefore.Revision {
		t.Fatal("图像内容变化后修订号未变化")
	}
	if regionAfter.Box != regionBefore.Box {
		t.Fatal("换图不应改变图像区域坐标")
	}
	if regionAfter.RegionID != regionBefore.RegionID {
		t.Fatal("换图不应改变区域 ID")
	}
}

func TestRegionNotFound(t *testing.T) {
	source := NewMockSource()
	course, err := source.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, _, err := course.Region("p-01", "missing"); err != ErrNotFound {
		t.Fatalf("期望 ErrNotFound，实际 %v", err)
	}
	if _, _, err := course.Region("p-99", "r-bar"); err != ErrNotFound {
		t.Fatalf("期望 ErrNotFound，实际 %v", err)
	}
}

func TestBumpVersion(t *testing.T) {
	cases := map[string]string{
		"v1": "v2", "v9": "v10", "v2026": "v2027", "draft": "draft-r1",
	}
	for in, want := range cases {
		if got := bumpVersion(in); got != want {
			t.Errorf("bumpVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
