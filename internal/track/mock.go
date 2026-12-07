package track

// MockDataset 用本地文件模拟父表 orders.csv 与子表 order_items.csv。
// 子表刻意缺失一条子记录（items.csv 第 6 行），用于还原缺失子行场景。
func MockDataset() Dataset {
	parents := []ParentRecord{
		{Ref: RecordRef{Source: "mock/orders.csv", Line: 2, RecordID: "ORD-1001"}, Amount: 100},
		{Ref: RecordRef{Source: "mock/orders.csv", Line: 3, RecordID: "ORD-1002"}, Amount: 250},
		{Ref: RecordRef{Source: "mock/orders.csv", Line: 4, RecordID: "ORD-1003"}, Amount: 400},
	}

	children := []ChildRecord{
		{Ref: RecordRef{Source: "mock/order_items.csv", Line: 2, RecordID: "ITM-1"}, ParentID: "ORD-1001", Qty: 2},
		{Ref: RecordRef{Source: "mock/order_items.csv", Line: 3, RecordID: "ITM-2"}, ParentID: "ORD-1001", Qty: 5},
		{Ref: RecordRef{Source: "mock/order_items.csv", Line: 4, RecordID: "ITM-3"}, ParentID: "ORD-1002", Qty: 1},
		{Ref: RecordRef{Source: "mock/order_items.csv", Line: 5, RecordID: "ITM-4"}, ParentID: "ORD-1002", Qty: 3},
		// ITM-5（原应为 items.csv 第 6 行，归属 ORD-1003）缺失。
		{Ref: RecordRef{Source: "mock/order_items.csv", Line: 7, RecordID: "ITM-6"}, ParentID: "ORD-1003", Qty: 4},
	}

	expected := []ExpectedLink{
		{
			ParentRef:        RecordRef{Source: "mock/orders.csv", Line: 4, RecordID: "ORD-1003"},
			ExpectedChildRef: RecordRef{Source: "mock/order_items.csv", Line: 6, RecordID: "ITM-5"},
		},
	}

	return Dataset{
		Name:     "local-mock-orders",
		Parents:  parents,
		Children: children,
		Expected: expected,
	}
}

// MissingChildRefs 返回 mock 中声明但不存在的子记录引用。
func (d Dataset) MissingChildRefs() []RecordRef {
	present := make(map[string]bool, len(d.Children))
	for _, c := range d.Children {
		present[c.Ref.Key()] = true
	}
	var missing []RecordRef
	for _, link := range d.Expected {
		if !present[link.ExpectedChildRef.Key()] {
			missing = append(missing, link.ExpectedChildRef)
		}
	}
	return missing
}
