package main

// InvalidateOnFilterChange 在筛选条件变化时，只让引用了这些筛选键的
// 句子过期，其余表述保持有效。返回被置为过期的句子 ID。
func InvalidateOnFilterChange(sents []Sentence, prov *Provenance, changed []string) []string {
	changedSet := map[string]bool{}
	for _, k := range changed {
		changedSet[k] = true
	}
	var stale []string
	for i := range sents {
		if sents[i].Stale {
			continue
		}
		for k := range sents[i].FilterKeys(prov) {
			if changedSet[k] {
				sents[i].Stale = true
				stale = append(stale, sents[i].ID)
				break
			}
		}
	}
	return stale
}
