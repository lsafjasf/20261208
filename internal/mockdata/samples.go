package mockdata

import "fieldmap/internal/fieldmap"

// ExtraCatalog returns the cross-table schemas used for homonym separation.
func ExtraCatalog() fieldmap.Catalog {
	return fieldmap.Catalog{Schemas: []fieldmap.Schema{
		{
			Table:      "order_items",
			Version:    "order_items-v1",
			ReleasedAt: "2026-01-01",
			Fields: []fieldmap.Field{
				{
					Ref:      fieldmap.Ref{Table: "order_items", SchemaVersion: "order_items-v1", Name: "item_id"},
					DataType: "string", Label: "明细标识",
					Dimensions: fieldmap.Dimensions{
						Meaning: "order_item_identifier", Unit: "identifier", Grain: "order_item",
					},
				},
				{
					Ref:      fieldmap.Ref{Table: "order_items", SchemaVersion: "order_items-v1", Name: "order_id"},
					DataType: "string", Label: "所属订单号",
					Aliases: []string{"order id"},
					Dimensions: fieldmap.Dimensions{
						Meaning: "order_identifier", Unit: "identifier", Grain: "order_item",
					},
				},
				{
					Ref:      AmountItem(),
					DataType: "float64", Label: "明细金额(元)",
					Aliases: []string{"line_amount", "item_amount", "明细金额"},
					Dimensions: fieldmap.Dimensions{
						Meaning: "item_line_amount", Unit: "CNY_yuan", Grain: "order_item",
					},
				},
			},
		},
		{
			Table:      "payments",
			Version:    "payments-v1",
			ReleasedAt: "2026-01-01",
			Fields: []fieldmap.Field{
				{
					Ref:      fieldmap.Ref{Table: "payments", SchemaVersion: "payments-v1", Name: "payment_id"},
					DataType: "string", Label: "收款标识",
					Dimensions: fieldmap.Dimensions{
						Meaning: "payment_identifier", Unit: "identifier", Grain: "payment",
					},
				},
				{
					Ref:      fieldmap.Ref{Table: "payments", SchemaVersion: "payments-v1", Name: "order_id"},
					DataType: "string", Label: "关联订单号",
					Aliases: []string{"order id"},
					Dimensions: fieldmap.Dimensions{
						Meaning: "order_identifier", Unit: "identifier", Grain: "payment",
					},
				},
				{
					Ref:      AmountPayment(),
					DataType: "float64", Label: "收款金额(元)",
					Aliases: []string{"payment_amount", "received_amount", "收款金额"},
					Dimensions: fieldmap.Dimensions{
						Meaning: "payment_received_amount", Unit: "CNY_yuan", Grain: "payment",
					},
				},
			},
		},
	}}
}

// FullCatalog combines all maintained schema versions.
func FullCatalog() fieldmap.Catalog {
	base := Catalog()
	extra := ExtraCatalog()
	base.Schemas = append(base.Schemas, extra.Schemas...)
	return base
}

// Lexicon supplies deterministic abbreviation and synonym hints.
func Lexicon() fieldmap.Lexicon {
	return fieldmap.Lexicon{
		Abbreviations: map[string]string{
			"gmv": "gross merchandise value",
			"amt": "amount",
		},
		Synonyms: map[string][]string{
			"成交总额": {"GMV", "成交金额", "gross merchandise value"},
		},
	}
}

// Records returns raw field samples. Old and new orders use disjoint schema
// versions so a stale physical-ID query reports the same metric twice.
func Records() []fieldmap.Record {
	return []fieldmap.Record{
		{Table: "orders", SchemaVersion: "orders-v1", Values: map[string]string{
			"order_id": "O-1001", "gmv": "100.00", "order_date": "2026-01-05",
		}},
		{Table: "orders", SchemaVersion: "orders-v1", Values: map[string]string{
			"order_id": "O-1002", "gmv": "200.00", "order_date": "2026-01-12",
		}},
		{Table: "orders", SchemaVersion: "orders-v1", Values: map[string]string{
			"order_id": "O-1003", "gmv": "300.00", "order_date": "2026-01-20",
		}},
		{Table: "orders", SchemaVersion: "orders-v2", Values: map[string]string{
			"order_key": "O-2001", "gross_merchandise_value": "400.25", "order_date": "2026-06-03",
		}},
		{Table: "orders", SchemaVersion: "orders-v2", Values: map[string]string{
			"order_key": "O-2002", "gross_merchandise_value": "599.75", "order_date": "2026-06-18",
		}},
		{Table: "order_items", SchemaVersion: "order_items-v1", Values: map[string]string{
			"item_id": "I-9001", "order_id": "O-1001", "amount": "100.00",
		}},
		{Table: "order_items", SchemaVersion: "order_items-v1", Values: map[string]string{
			"item_id": "I-9002", "order_id": "O-1002", "amount": "120.00",
		}},
		{Table: "payments", SchemaVersion: "payments-v1", Values: map[string]string{
			"payment_id": "P-7001", "order_id": "O-1001", "amount": "80.00",
		}},
		{Table: "payments", SchemaVersion: "payments-v1", Values: map[string]string{
			"payment_id": "P-7002", "order_id": "O-1002", "amount": "220.00",
		}},
	}
}

// MetricRoutes declares the gated average order GMV metric and its denominator.
func MetricRoutes() []fieldmap.MetricRoute {
	return []fieldmap.MetricRoute{{
		MetricID:              "avg_order_gmv",
		MetricName:            "平均每单成交金额",
		CanonicalMeaning:      "gross_merchandise_value",
		Unit:                  "CNY_yuan",
		Grain:                 "order",
		NumeratorMappingIDs:   []string{GMVMappingID()},
		DenominatorType:       "count_distinct",
		DenominatorMeaning:    "order_identifier",
		DenominatorMappingIDs: []string{OrderIDMappingID()},
		Enabled:               false,
	}}
}

// Reviewer is the deterministic human reviewer used by the local demo.
const Reviewer = "field-governance-analyst"

// GoodGMVReview confirms all three dimensions for the abbreviation rename.
func GoodGMVReview(decidedAt string) fieldmap.Review {
	return fieldmap.Review{
		Reviewer: Reviewer, Meaning: "gross_merchandise_value", Unit: "CNY_yuan", Grain: "order",
		Note:      "gmv 是 gross_merchandise_value 的缩写；两版均为订单粒度人民币元。",
		DecidedAt: decidedAt,
	}
}

// WrongUnitGMVReview intentionally uses fen while schema metadata uses yuan.
func WrongUnitGMVReview(decidedAt string) fieldmap.Review {
	return fieldmap.Review{
		Reviewer: Reviewer, Meaning: "gross_merchandise_value", Unit: "CNY_fen", Grain: "order",
		Note:      "模拟人工只看名称、未核对单位的错误确认。",
		DecidedAt: decidedAt,
	}
}

// GoodOrderIDReview confirms the denominator key rename.
func GoodOrderIDReview(decidedAt string) fieldmap.Review {
	return fieldmap.Review{
		Reviewer: Reviewer, Meaning: "order_identifier", Unit: "identifier", Grain: "order",
		Note:      "order_id 与 order_key 都是订单表的订单稳定标识；分母按去重订单数计算。",
		DecidedAt: decidedAt,
	}
}

// CollisionReview matches the item field but not the payment homonym.
func CollisionReview(decidedAt string) fieldmap.Review {
	return fieldmap.Review{
		Reviewer: Reviewer, Meaning: "item_line_amount", Unit: "CNY_yuan", Grain: "order_item",
		Note:      "尝试把两个 amount 同名跨表字段对应起来，但含义和粒度不同。",
		DecidedAt: decidedAt,
	}
}
