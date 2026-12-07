package track

import (
	"fmt"
	"sort"
	"time"
)

const parentSourceField = "amount"
const childSourceField = "qty"

// Join 执行一对多连接。
// 每个父-子配对都产出独立 JoinedRow，保留全部原始行，绝不合并为单个对象；
// 连接版本写入每一行的血缘。声明的子记录任一缺失即标记为不完整。
func Join(ds Dataset, version string, at time.Time) ResultSet {
	byParent := make(map[string][]ChildRecord)
	for _, child := range ds.Children {
		byParent[child.ParentID] = append(byParent[child.ParentID], child)
	}

	missing := make([]MissingChild, 0, len(ds.Expected))
	for _, link := range ds.Expected {
		if _, ok := indexOfRef(byParent[link.ParentRef.RecordID], link.ExpectedChildRef); !ok {
			missing = append(missing, MissingChild{
				ParentRef:        link.ParentRef,
				ExpectedChildRef: link.ExpectedChildRef,
				Reason:           "expected child record not found in child source",
			})
		}
	}

	parents := append([]ParentRecord(nil), ds.Parents...)
	sort.SliceStable(parents, func(i, j int) bool {
		return parents[i].Ref.Key() < parents[j].Ref.Key()
	})

	rows := make([]JoinedRow, 0, len(ds.Children))
	seq := 0
	for _, parent := range parents {
		kids := append([]ChildRecord(nil), byParent[parent.Ref.RecordID]...)
		sort.SliceStable(kids, func(i, j int) bool {
			return kids[i].Ref.Key() < kids[j].Ref.Key()
		})
		for _, child := range kids {
			seq++
			rows = append(rows, JoinedRow{
				RowID:        fmt.Sprintf("%s:R%04d", version, seq),
				JoinVersion:  version,
				ParentID:     parent.Ref.RecordID,
				ChildID:      child.Ref.RecordID,
				ParentAmount: parent.Amount,
				ChildQty:     child.Qty,
				Lineage: Lineage{
					JoinVersion: version,
					Parent:      parent.Ref,
					Child:       child.Ref,
					Sources: []SourceLine{
						{Role: "parent", Ref: parent.Ref, FieldsUsed: []string{parentSourceField}},
						{Role: "child", Ref: child.Ref, FieldsUsed: []string{childSourceField}},
					},
				},
			})
		}
	}

	return ResultSet{
		Name:        ds.Name,
		JoinVersion: version,
		GeneratedAt: at.UTC(),
		Complete:    len(missing) == 0,
		Missing:     missing,
		Rows:        rows,
	}
}

func indexOfRef(kids []ChildRecord, ref RecordRef) (int, bool) {
	for i, kid := range kids {
		if kid.Ref.Key() == ref.Key() {
			return i, true
		}
	}
	return 0, false
}
