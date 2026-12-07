package main

func builtinChanges() []ChangeSpec {
	return []ChangeSpec{
		{
			ID: "map-order_identity", LogicalKey: "order_identity",
			ChangeKind: "rename", MappingMode: "rename", Transform: "rename-physical-field",
			Old:        &FieldSpec{Key: "order_identity", Name: "order_id", Type: "int64"},
			New:        &FieldSpec{Key: "order_identity", Name: "order_key", Type: "int64", Required: true},
			ValueField: "order_id",
			Inverse:    &InverseMapping{MappingID: "map-order_identity", OldField: "order_id", NewField: "order_key", Transform: "rename-physical-field"},
			Deps: []DepSpec{
				{TaskID: "task-current-dashboard", Reference: "orders-v2:order_key", Usage: "join key"},
				{TaskID: "task-order-stream", Reference: "orders-v1:order_id", Usage: "join key"},
			},
		},
		{
			ID: "map-order_amount", LogicalKey: "order_amount",
			ChangeKind: "type_change", MappingMode: "type_change", Transform: "widen-int32-to-int64-preserve-value",
			Old:        &FieldSpec{Key: "order_amount", Name: "amount_cents", Type: "int32"},
			New:        &FieldSpec{Key: "order_amount", Name: "amount_cents", Type: "int64", Required: true},
			ValueField: "amount_cents",
			Inverse:    &InverseMapping{MappingID: "map-order_amount", OldField: "amount_cents", NewField: "amount_cents", Transform: "widen-int32-to-int64-preserve-value"},
			Deps: []DepSpec{
				{TaskID: "task-current-dashboard", Reference: "orders-v2:amount_cents", Usage: "sum cents"},
				{TaskID: "task-order-stream", Reference: "orders-v1:amount_cents", Usage: "sum cents"},
			},
		},
		{
			ID: "map-order_status", LogicalKey: "order_status",
			ChangeKind: "type_change", MappingMode: "type_change",
			Old:        &FieldSpec{Key: "order_status", Name: "status", Type: "string"},
			New:        &FieldSpec{Key: "order_status", Name: "status", Type: "enum<created,paid,shipped,canceled>", Required: true},
			ValueField: "status",
			Deps: []DepSpec{
				{TaskID: "task-invoice-queue", Reference: "orders-v1:status", Usage: "eligible status filter"},
			},
		},
		{
			ID: "map-trace_identifier", LogicalKey: "trace_identifier",
			ChangeKind: "type_change", MappingMode: "type_change", Transform: "validate-containment-preserve-value",
			Old:        &FieldSpec{Key: "trace_identifier", Name: "trace_id", Type: "string"},
			New:        &FieldSpec{Key: "trace_identifier", Name: "trace_id", Type: "uuid"},
			ValueField: "trace_id",
			Inverse:    &InverseMapping{MappingID: "map-trace_identifier", OldField: "trace_id", NewField: "trace_id", Transform: "validate-containment-preserve-value"},
			Deps: []DepSpec{
				{TaskID: "task-order-stream", Reference: "orders-v1:trace_id", Usage: "trace correlation"},
			},
		},
		{
			ID: "map-event_payload", LogicalKey: "event_payload",
			ChangeKind: "type_change", MappingMode: "type_change",
			Old:        &FieldSpec{Key: "event_payload", Name: "event_payload", Type: "any"},
			New:        &FieldSpec{Key: "event_payload", Name: "event_payload", Type: "object"},
			ValueField: "event_payload",
			Deps: []DepSpec{
				{TaskID: "task-risk-signal", Reference: "orders-v1:event_payload", Usage: "payload features"},
			},
		},
		{
			ID: "map-mixed_signal", LogicalKey: "mixed_signal",
			ChangeKind: "type_change", MappingMode: "type_change",
			Old:        &FieldSpec{Key: "mixed_signal", Name: "mixed_signal", Type: "any"},
			New:        &FieldSpec{Key: "mixed_signal", Name: "mixed_signal", Type: "string"},
			ValueField: "mixed_signal",
			Deps: []DepSpec{
				{TaskID: "task-risk-signal", Reference: "orders-v1:mixed_signal", Usage: "mixed signal normalization"},
			},
		},
		{
			ID: "map-archived_at", LogicalKey: "archived_at",
			ChangeKind: "deleted", MappingMode: "delete",
			Old: &FieldSpec{Key: "archived_at", Name: "archived_at", Type: "datetime"},
			Deps: []DepSpec{
				{TaskID: "task-order-archive", Reference: "orders-v1:archived_at", Usage: "archive watermark"},
			},
		},
		{
			ID: "map-legacy_flag", LogicalKey: "legacy_flag",
			ChangeKind: "deleted", MappingMode: "delete",
			Old: &FieldSpec{Key: "legacy_flag", Name: "deprecated_flag", Type: "bool"},
			Deps: []DepSpec{
				{TaskID: "task-legacy-report", Reference: "orders-v1:deprecated_flag", Usage: "legacy filter"},
			},
		},
		{
			ID: "map-customer_note", LogicalKey: "customer_note",
			ChangeKind: "rename", MappingMode: "rename", Transform: "rename-physical-field",
			Old:        &FieldSpec{Key: "customer_note", Name: "customer_note", Type: "string"},
			New:        &FieldSpec{Key: "customer_note", Name: "customer_comment", Type: "string"},
			ValueField: "customer_note",
			Inverse:    &InverseMapping{MappingID: "map-customer_note", OldField: "customer_note", NewField: "customer_comment", Transform: "rename-physical-field"},
			Deps: []DepSpec{
				{TaskID: "task-order-stream", Reference: "orders-v1:customer_note", Usage: "comment extraction"},
			},
		},
		{
			ID: "map-sales_channel", LogicalKey: "sales_channel",
			ChangeKind: "added", MappingMode: "add-optional", Transform: "leave-absent-until-upstream-writes",
			New: &FieldSpec{Key: "sales_channel", Name: "channel", Type: "string"},
		},
	}
}

func builtinRecords() RecordSet {
	return RecordSet{
		Seed:   40007,
		Source: "deterministic-local-mock:mixed-json-types",
		Rows: []map[string]any{
			{
				"amount_cents": 1299, "archived_at": "2026-11-01T08:00:00Z",
				"customer_note": "发票抬头：上海示例公司", "deprecated_flag": true,
				"event_payload": map[string]any{"score": 0.91, "tags": []any{"vip", "fast"}},
				"mixed_signal":  100, "order_id": 1001, "status": "paid",
				"trace_id": "11111111-1111-4111-8111-111111111111",
			},
			{
				"amount_cents": 499, "archived_at": "2026-11-02T09:15:00Z",
				"customer_note": "放在前台货架", "deprecated_flag": false,
				"event_payload": map[string]any{"region": "cn", "score": 0.77},
				"mixed_signal":  "beta", "order_id": 1002, "status": "created",
				"trace_id": "22222222-2222-4222-8222-222222222222",
			},
			{
				"amount_cents": 199999, "archived_at": "2026-11-03T10:30:00Z",
				"customer_note": "周末配送", "deprecated_flag": true,
				"event_payload": map[string]any{"item_count": 3},
				"mixed_signal":  true, "order_id": 1003, "status": "shipped",
				"trace_id": "33333333-3333-4333-8333-333333333333",
			},
			{
				"amount_cents": 2147483647, "archived_at": "2026-11-04T11:45:00Z",
				"customer_note": "加急取消", "deprecated_flag": false,
				"event_payload": map[string]any{"confirmed": true},
				"mixed_signal":  nil, "order_id": 1004, "status": "canceled",
				"trace_id": "44444444-4444-4444-8444-444444444444",
			},
			{
				"amount_cents": 1000, "archived_at": "2026-11-05T12:00:00Z",
				"customer_note": "联系前台", "deprecated_flag": true,
				"event_payload": map[string]any{"score": 0.5},
				"mixed_signal":  3.25, "order_id": 1005, "status": "paid",
				"trace_id": "55555555-5555-4555-8555-555555555555",
			},
			{
				"amount_cents": 888, "archived_at": "2026-11-06T13:20:00Z",
				"customer_note": "备注 A", "deprecated_flag": false,
				"event_payload": map[string]any{"channel": "app"},
				"mixed_signal":  map[string]any{"source": "mock"}, "order_id": 1006, "status": "created",
				"trace_id": "66666666-6666-4666-8666-666666666666",
			},
			{
				"amount_cents": 50, "archived_at": "2026-11-07T14:35:00Z",
				"customer_note": "备注 B", "deprecated_flag": true,
				"event_payload": map[string]any{"score": 0.2},
				"mixed_signal":  []any{"x"}, "order_id": 1007, "status": "refunded",
				"trace_id": "77777777-7777-4777-8777-777777777777",
			},
			{
				"amount_cents": 2500, "archived_at": "2026-11-08T15:50:00Z",
				"customer_note": "合并发货", "deprecated_flag": false,
				"event_payload": map[string]any{"trace": "mock-observed"},
				"mixed_signal":  "7", "order_id": 1008, "status": "paid",
				"trace_id": "88888888-8888-4888-8888-888888888888",
			},
		},
	}
}
