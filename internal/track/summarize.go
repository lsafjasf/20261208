package track

// Summarize 对连接结果做汇总。
// 规则一：结果不完整（缺任一子记录）时停止汇总，不产出任何总额。
// 规则二：父表金额按去重父行求和，避免一对多产生重复行后放大数字；
// 同时给出“若直接累加重复行会得到的虚高值”作为对照。
// 每个数字都附带逐行来源证据。
func Summarize(rs ResultSet) Summary {
	if !rs.Complete {
		return Summary{
			JoinVersion: rs.JoinVersion,
			Complete:    false,
			Halted:      true,
			HaltReason:  "join incomplete: at least one expected child record is missing; aggregation is halted until manual correction",
		}
	}

	distinctParents := make(map[string]ParentRecord, len(rs.Rows))
	seenEvidence := make(map[string]RowEvidence, len(rs.Rows))
	var inflatedParentTotal, childQtyTotal int64

	for _, row := range rs.Rows {
		// 虚高对照：把重复出现的父行金额逐行相加。
		inflatedParentTotal += row.ParentAmount
		childQtyTotal += row.ChildQty

		if _, ok := distinctParents[row.Lineage.Parent.Key()]; !ok {
			distinctParents[row.Lineage.Parent.Key()] = ParentRecord{
				Ref:    row.Lineage.Parent,
				Amount: row.ParentAmount,
			}
		}

		seenEvidence[row.RowID] = RowEvidence{
			RowID:                  row.RowID,
			Parent:                 row.Lineage.Parent,
			Child:                  row.Lineage.Child,
			ParentAmountConsidered: true,
			ChildQtyConsidered:     true,
		}
	}

	var parentAmountTotal int64
	for _, parent := range distinctParents {
		parentAmountTotal += parent.Amount
	}

	evidence := make([]RowEvidence, 0, len(rs.Rows))
	for _, row := range rs.Rows {
		evidence = append(evidence, seenEvidence[row.RowID])
	}

	return Summary{
		JoinVersion:                   rs.JoinVersion,
		Complete:                      true,
		DistinctParentCount:           len(distinctParents),
		JoinedRowCount:                len(rs.Rows),
		ParentAmountTotal:             parentAmountTotal,
		ChildQtyTotal:                 childQtyTotal,
		InflatedParentAmountOnDupRows: inflatedParentTotal,
		Evidence:                      evidence,
	}
}
