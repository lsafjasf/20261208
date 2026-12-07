// Package mockdata provides deterministic local schema and row samples for
// the field-mapping workflow. No network or external data is required.
package mockdata

import "fieldmap/internal/fieldmap"

// UID matches the feedback workspace directory.
const UID = "4-0018"

// GMVSource is the legacy abbreviated GMV field in orders schema v1.
func GMVSource() fieldmap.Ref {
	return fieldmap.Ref{Table: "orders", SchemaVersion: "orders-v1", Name: "gmv"}
}

// GMVTarget is the expanded semantic field in orders schema v2.
func GMVTarget() fieldmap.Ref {
	return fieldmap.Ref{Table: "orders", SchemaVersion: "orders-v2", Name: "gross_merchandise_value"}
}

// OrderIDSource is the legacy denominator identifier in orders schema v1.
func OrderIDSource() fieldmap.Ref {
	return fieldmap.Ref{Table: "orders", SchemaVersion: "orders-v1", Name: "order_id"}
}

// OrderIDTarget is the renamed denominator identifier in orders schema v2.
func OrderIDTarget() fieldmap.Ref {
	return fieldmap.Ref{Table: "orders", SchemaVersion: "orders-v2", Name: "order_key"}
}

// AmountItem is the same physical name as payments.amount but lives in items.
func AmountItem() fieldmap.Ref {
	return fieldmap.Ref{Table: "order_items", SchemaVersion: "order_items-v1", Name: "amount"}
}

// AmountPayment is the cross-table homonym in the payments table.
func AmountPayment() fieldmap.Ref {
	return fieldmap.Ref{Table: "payments", SchemaVersion: "payments-v1", Name: "amount"}
}

// GMVCandidateID is the deterministic candidate ID for the GMV rename.
func GMVCandidateID() string {
	return fieldmap.StableID("cand", GMVSource().Key(), GMVTarget().Key())
}

// GMVMappingID is the deterministic persisted mapping ID for the GMV rename.
func GMVMappingID() string {
	return fieldmap.StableID("map", GMVSource().Key(), GMVTarget().Key())
}

// OrderIDCandidateID is the deterministic candidate ID for denominator rename.
func OrderIDCandidateID() string {
	return fieldmap.StableID("cand", OrderIDSource().Key(), OrderIDTarget().Key())
}

// OrderIDMappingID is the deterministic denominator mapping ID.
func OrderIDMappingID() string {
	return fieldmap.StableID("map", OrderIDSource().Key(), OrderIDTarget().Key())
}

// AmountCollisionCandidateID is the cross-table same-name candidate.
func AmountCollisionCandidateID() string {
	return fieldmap.StableID("cand", AmountItem().Key(), AmountPayment().Key())
}

// Catalog returns the maintained table schema versions and field metadata.
func Catalog() fieldmap.Catalog {
	return fieldmap.Catalog{Schemas: []fieldmap.Schema{
		{
			Table:       "orders",
			Version:     "orders-v1",
			ReleasedAt:  "2026-01-01",
			Description: "历史订单表头结构；GMV 使用缩写 gmv，订单标识为 order_id。",
			Fields: []fieldmap.Field{
				{
					Ref:      fieldmap.Ref{Table: "orders", SchemaVersion: "orders-v1", Name: "order_id"},
					DataType: "string", Label: "订单号",
					Aliases: []string{"order id", "订单编号"},
					Dimensions: fieldmap.Dimensions{
						Meaning: "order_identifier", Unit: "identifier", Grain: "order",
					},
				},
				{
					Ref:      GMVSource(),
					DataType: "float64", Label: "成交金额(元)",
					Aliases:     []string{"gmv_amount", "gross_merchandise_value", "成交总额", "GMV"},
					Description: "gmv 是 gross merchandise value 的本地缩写样本。",
					Dimensions: fieldmap.Dimensions{
						Meaning: "gross_merchandise_value", Unit: "CNY_yuan", Grain: "order",
					},
				},
				{
					Ref:      fieldmap.Ref{Table: "orders", SchemaVersion: "orders-v1", Name: "order_date"},
					DataType: "date", Label: "下单日期",
					Dimensions: fieldmap.Dimensions{
						Meaning: "order_date", Unit: "ISO_date", Grain: "order",
					},
				},
			},
		},
		{
			Table:       "orders",
			Version:     "orders-v2",
			ReleasedAt:  "2026-06-01",
			Description: "新版订单表头结构；字段展开为 gross_merchandise_value，分母键改名为 order_key。",
			Fields: []fieldmap.Field{
				{
					Ref:      OrderIDTarget(),
					DataType: "string", Label: "订单标识",
					Aliases: []string{"order_id", "order_no", "订单号", "订单编号"},
					Dimensions: fieldmap.Dimensions{
						Meaning: "order_identifier", Unit: "identifier", Grain: "order",
					},
				},
				{
					Ref:      GMVTarget(),
					DataType: "float64", Label: "成交金额(元)",
					Aliases: []string{"gmv", "gmv_amount", "成交总额", "GMV"},
					Dimensions: fieldmap.Dimensions{
						Meaning: "gross_merchandise_value", Unit: "CNY_yuan", Grain: "order",
					},
				},
				{
					Ref:      fieldmap.Ref{Table: "orders", SchemaVersion: "orders-v2", Name: "order_date"},
					DataType: "date", Label: "下单日期",
					Dimensions: fieldmap.Dimensions{
						Meaning: "order_date", Unit: "ISO_date", Grain: "order",
					},
				},
			},
		},
	}}
}
