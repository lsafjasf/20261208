package privacy

import (
	"testing"

	"synthgov/internal/datagen"
)

func TestSimHashNearDuplicate(t *testing.T) {
	real := datagen.Record{
		ID: "r1", City: "北京", Category: "A", Age: 30,
		Phone: "13800001234", Email: "a@example.test", Note: "真实备注",
	}
	near := real
	near.ID = "s1"
	near.Age = 31
	near.Note = "真实备注（改写）"

	dist := HammingDistance(SimHash(real), SimHash(near))
	if dist > NearDupThreshold {
		t.Fatalf("近似记录汉明距离 %d 超过阈值 %d", dist, NearDupThreshold)
	}

	diff := datagen.Record{
		ID: "s2", City: "深圳", Category: "C", Age: 58,
		Phone: "139-****-0000", Note: "完全不同的通用描述文本",
	}
	if d := HammingDistance(SimHash(real), SimHash(diff)); d <= NearDupThreshold {
		t.Fatalf("不相关记录被误判为近重复，距离=%d", d)
	}
}

func TestExactFingerprintStable(t *testing.T) {
	r := datagen.Record{City: "上海", Category: "B", Age: 27, Note: "x"}
	if ExactFingerprint(r) != ExactFingerprint(r) {
		t.Fatal("同一记录指纹不稳定")
	}
	r2 := r
	r2.ID = "other-id"
	if ExactFingerprint(r) != ExactFingerprint(r2) {
		t.Fatal("ID 不应参与内容指纹")
	}
}

func TestScanSensitive(t *testing.T) {
	b := datagen.Batch{Records: []datagen.Record{
		{ID: "s1", Phone: "13812345678", Note: "身份证 11010119900307123X 备用"},
		{ID: "s2", Phone: "138-****-5678", Note: "已脱敏，无个人联系方式"},
		{ID: "s3", Email: "leak@corp.test"},
	}}
	hits := ScanSensitive(b)
	kinds := map[string]int{}
	for _, h := range hits {
		kinds[h.Kind]++
	}
	if kinds["mobile"] != 1 {
		t.Fatalf("手机号命中数=%d，期望1", kinds["mobile"])
	}
	if kinds["id-card"] != 1 {
		t.Fatalf("身份证命中数=%d，期望1", kinds["id-card"])
	}
	if kinds["email"] != 1 {
		t.Fatalf("邮箱命中数=%d，期望1", kinds["email"])
	}
}

func TestTVD(t *testing.T) {
	a := map[string]float64{"A": 0.5, "B": 0.5}
	b := map[string]float64{"A": 0.5, "B": 0.5}
	if TVD(a, b) != 0 {
		t.Fatal("相同分布 TVD 应为 0")
	}
	c := map[string]float64{"A": 1, "B": 0}
	if d := TVD(a, c); d != 0.5 {
		t.Fatalf("TVD=%v，期望0.5", d)
	}
}

func TestCheckBatchOutcomes(t *testing.T) {
	real := datagen.RealSamples()
	risky := datagen.RiskyBatch(real)
	clean := datagen.CleanBatch(real)
	th := DefaultThresholds()

	riskyRep := CheckBatch(real, risky, th)
	if riskyRep.Passed {
		t.Fatal("风险批次不应通过检查")
	}
	if len(riskyRep.Duplicates) == 0 {
		t.Fatal("风险批次应检出重复指纹")
	}
	if len(riskyRep.Sensitive) == 0 {
		t.Fatal("风险批次应检出敏感模式")
	}

	cleanRep := CheckBatch(real, clean, th)
	if !cleanRep.Passed {
		t.Fatalf("干净批次应通过检查，发现: %+v", cleanRep.Findings)
	}
}
