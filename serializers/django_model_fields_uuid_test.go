package serializers_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/serializers"
)

// UUIDModel is Django's model_fields.UUIDModel.
type UUIDModel struct {
	ID    int64
	Field orm.UUID
}

// NullableUUIDModel is Django's model_fields.NullableUUIDModel.
type NullableUUIDModel struct {
	ID    int64
	Field *orm.UUID `orm:"null"`
}

// uuidSerializationModels returns the models of TestSerialization in
// tests/model_fields/test_uuid.py.
func uuidSerializationModels() []any {
	return []any{djangotest.App("model_fields", &UUIDModel{}, &NullableUUIDModel{})}
}

const (
	// uuidTestData is TestSerialization.test_data.
	uuidTestData = `[{"fields": {"field": "550e8400-e29b-41d4-a716-446655440000"}, ` +
		`"model": "model_fields.uuidmodel", "pk": null}]`
	// uuidNullableTestData is TestSerialization.nullable_test_data.
	uuidNullableTestData = `[{"fields": {"field": null}, ` +
		`"model": "model_fields.nullableuuidmodel", "pk": null}]`
)

// Ported from Django: tests/model_fields/test_uuid.py::TestSerialization.test_dumping
func TestUUIDSerializationDumping(t *testing.T) {
	djangotest.EachDB(t, uuidSerializationModels(), func(t *testing.T, db *orm.DB) {
		instance := &UUIDModel{Field: orm.MustUUID("550e8400e29b41d4a716446655440000")}
		data, err := serializers.Serialize(context.Background(), db, "json", []any{instance})
		if err != nil {
			t.Fatalf("Serialize: %v", err)
		}
		var got, want any
		if err := json.Unmarshal([]byte(data), &got); err != nil {
			t.Fatalf("Unmarshal(data): %v", err)
		}
		if err := json.Unmarshal([]byte(uuidTestData), &want); err != nil {
			t.Fatalf("Unmarshal(test_data): %v", err)
		}
		djangotest.AssertEqual(t, got, want)
	})
}

// Ported from Django: tests/model_fields/test_uuid.py::TestSerialization.test_loading
func TestUUIDSerializationLoading(t *testing.T) {
	djangotest.EachDB(t, uuidSerializationModels(), func(t *testing.T, db *orm.DB) {
		objs, err := collectDeserialized(context.Background(), db, "json", uuidTestData)
		if err != nil {
			t.Fatalf("Deserialize: %v", err)
		}
		instance := objs[0].Object.(*UUIDModel)
		djangotest.AssertEqual(t, instance.Field, orm.MustUUID("550e8400-e29b-41d4-a716-446655440000"))
	})
}

// Ported from Django: tests/model_fields/test_uuid.py::TestSerialization.test_nullable_loading
func TestUUIDSerializationNullableLoading(t *testing.T) {
	djangotest.EachDB(t, uuidSerializationModels(), func(t *testing.T, db *orm.DB) {
		objs, err := collectDeserialized(context.Background(), db, "json", uuidNullableTestData)
		if err != nil {
			t.Fatalf("Deserialize: %v", err)
		}
		instance := objs[0].Object.(*NullableUUIDModel)
		if instance.Field != nil {
			t.Fatalf("Field = %v, want nil", *instance.Field)
		}
	})
}
