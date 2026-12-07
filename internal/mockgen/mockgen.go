// Package mockgen 生成分组答题样本的本地 mock 数据，不依赖任何外部服务。
package mockgen

import (
	"fmt"
	"math/rand"

	"difcheck/internal/model"
)

type groupSpec struct {
	group model.Group
	n     int
}

type itemBehavior struct {
	// correctProb 是该题在每个群体中的真实正确率（mock 用）。
	correctProb map[string]float64
	// distractorBias 给出特定群体在错误选项上的权重（选项 -> 权重）。
	distractorBias map[string]map[string]float64
}

// GroupSpecs 返回 mock 群体：语言 × 课程版本的 2×2 设计，其中一个群体样本很小。
func GroupSpecs() []groupSpec {
	return []groupSpec{
		{model.Group{ID: "G1", Language: "zh", Curriculum: "v2024", Label: "中文-新课程(参照组)"}, 200},
		{model.Group{ID: "G2", Language: "en", Curriculum: "v2024", Label: "English-新课程"}, 180},
		{model.Group{ID: "G3", Language: "zh", Curriculum: "v2018", Label: "中文-旧课程"}, 160},
		{model.Group{ID: "G4", Language: "en", Curriculum: "v2018", Label: "English-旧课程(小样本)"}, 24},
	}
}

// Behaviors 描述每道题在各群体下的 mock 行为，覆盖不同异常场景。
func Behaviors() map[string]itemBehavior {
	return map[string]itemBehavior{
		// I1：翻译版本导致英语群体正确率偏低，与能力无关。
		"I1": {correctProb: map[string]float64{"G1": .78, "G2": .50, "G3": .76, "G4": .50}},
		// I2：旧课程版本未覆盖该知识点，正确率偏低，属于课程差异。
		"I2": {correctProb: map[string]float64{"G1": .80, "G2": .78, "G3": .45, "G4": .42}},
		// I3：各群体基本一致，无差异。
		"I3": {correctProb: map[string]float64{"G1": .66, "G2": .64, "G3": .65, "G4": .63}},
		// I4：小样本群体表面差异很大，但证据不足，不能归咎题目。
		"I4": {correctProb: map[string]float64{"G1": .60, "G2": .60, "G3": .58, "G4": .20}},
		// I5：正确率一致，但英语群体错误选项分布异常（集中在 C）。
		"I5": {
			correctProb:    map[string]float64{"G1": .70, "G2": .71, "G3": .69, "G4": .70},
			distractorBias: map[string]map[string]float64{"G2": {"C": 2.5}, "G4": {"C": 2.5}},
		},
	}
}

// Generate 基于题目定义与确定性种子生成 mock 答题文件。
func Generate(seed int64, items []model.Item, generatedAt string) model.ResponseFile {
	rng := rand.New(rand.NewSource(seed))
	specs := GroupSpecs()
	behaviors := Behaviors()

	groups := make([]model.Group, 0, len(specs))
	for _, s := range specs {
		groups = append(groups, s.group)
	}

	file := model.ResponseFile{Seed: int(seed), GeneratedAt: generatedAt, Groups: groups}
	seq := 1
	for _, item := range items {
		version := item.CurrentVersion
		ver := findVersion(item, version)
		behavior := behaviors[item.ID]
		for _, spec := range specs {
			for k := 0; k < spec.n; k++ {
				correct := rng.Float64() < behavior.correctProb[spec.group.ID]
				selected := ver.Answer
				if !correct {
					selected = pickDistractor(rng, ver.Options, ver.Answer, behavior.distractorBias[spec.group.ID])
				}
				file.Responses = append(file.Responses, model.Response{
					ID:          fmt.Sprintf("R%05d", seq),
					GroupID:     spec.group.ID,
					ItemID:      item.ID,
					ItemVersion: version,
					Language:    spec.group.Language,
					Curriculum:  spec.group.Curriculum,
					Selected:    selected,
					Correct:     correct,
				})
				seq++
			}
		}
	}
	return file
}

func findVersion(item model.Item, version string) model.ItemVersion {
	for _, ver := range item.Versions {
		if ver.Version == version {
			return ver
		}
	}
	return item.Versions[0]
}

// GenerateForVersion 仅为指定题目版本生成 mock 作答，用于题目修订后的补充取样，
// 不触碰任何旧样本。
func GenerateForVersion(seed int64, item model.Item, version, generatedAt string,
	startSeq int, groups []model.Group) []model.Response {

	rng := rand.New(rand.NewSource(seed))
	behaviors := Behaviors()
	behavior := behaviors[item.ID]
	ver := findVersion(item, version)

	specByID := map[string]groupSpec{}
	for _, s := range GroupSpecs() {
		specByID[s.group.ID] = s
	}

	var out []model.Response
	seq := startSeq + 1
	for _, group := range groups {
		spec := specByID[group.ID]
		for k := 0; k < spec.n; k++ {
			correct := rng.Float64() < behavior.correctProb[group.ID]
			selected := ver.Answer
			if !correct {
				selected = pickDistractor(rng, ver.Options, ver.Answer, behavior.distractorBias[group.ID])
			}
			out = append(out, model.Response{
				ID:          fmt.Sprintf("R%05d", seq),
				GroupID:     group.ID,
				ItemID:      item.ID,
				ItemVersion: version,
				Language:    group.Language,
				Curriculum:  group.Curriculum,
				Selected:    selected,
				Correct:     correct,
			})
			seq++
		}
	}
	return out
}

func pickDistractor(rng *rand.Rand, options map[string]map[string]string, answer string, bias map[string]float64) string {
	weighted := make(map[string]float64)
	for opt := range options {
		switch {
		case opt == answer:
			continue
		case bias != nil && bias[opt] > 0:
			weighted[opt] = bias[opt]
		default:
			weighted[opt] = 1
		}
	}
	total := 0.0
	for _, w := range weighted {
		total += w
	}
	roll := rng.Float64() * total
	for opt, w := range weighted {
		roll -= w
		if roll <= 0 {
			return opt
		}
	}
	for opt := range weighted {
		return opt
	}
	return answer
}
