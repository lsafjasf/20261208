package datagen

import "math/rand/v2"

// RiskyBatch 构造一个故意带风险的合成批次，用于验证检查链路：
// 含真实样本的近似副本、未脱敏的联系方式以及明显的类别分布偏移。
func RiskyBatch(real []Record) Batch {
	base := real[0]
	nearDup := Record{
		ID:          "syn-r1",
		Source:      "synthetic",
		DerivedFrom: base.ID,
		City:        base.City,
		Category:    base.Category,
		Age:         base.Age + 1,
		Phone:       base.Phone,
		Email:       base.Email,
		Note:        base.Note + "（轻微改写）",
	}
	rng := rand.New(rand.NewPCG(77, 7))
	recs := []Record{nearDup}
	for i := range 5 {
		recs = append(recs, Record{
			ID:       "syn-r" + itoa(i+2, 1),
			Source:   "synthetic",
			City:     cities[rng.IntN(len(cities))],
			Category: skewCats[i],
			Age:      20 + rng.IntN(45),
			Phone:    "155" + itoa(20000000+i*131, 8),
			Email:    "leak" + itoa(i+1, 1) + "@corp.test",
			Note:     "联系电话 155" + itoa(20000000+i*131, 8) + " 待回拨",
		})
	}
	return Batch{
		ID:        "batch-20261208-risky",
		Purpose:   "model-training",
		Recipient: "team-research",
		Records:   recs,
	}
}

var skewCats = []string{"A", "A", "A", "A", "B"}

// CleanBatch 构造一个通过全部检查的干净批次：
// 联系方式已掩码、类别分布与真实样本一致、无逐字近似副本。
func CleanBatch(real []Record) Batch {
	rng := rand.New(rand.NewPCG(99, 11))
	recs := make([]Record, 0, 9)
	for i := range 9 {
		src := real[i%len(real)]
		recs = append(recs, Record{
			ID:          "syn-c" + itoa(i+1, 1),
			Source:      "synthetic",
			DerivedFrom: src.ID,
			City:        src.City,
			Category:    cats[i%3],
			Age:         25 + rng.IntN(30),
			Phone:       "138-****-" + itoa(1000+i, 4),
			Note:        "已脱敏的通用描述，不含个人联系方式",
		})
	}
	return Batch{
		ID:        "batch-20261208-clean",
		Purpose:   "model-training",
		Recipient: "team-research",
		Records:   recs,
	}
}
