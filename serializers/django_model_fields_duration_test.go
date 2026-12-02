package serializers_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/serializers"
)

// DurationModel is Django's model_fields.DurationModel.
type DurationModel struct {
	ID    int64
	Field time.Duration
}

// durationTestData is TestSerialization.test_data of
// tests/model_fields/test_durationfield.py.
const durationTestData = `[{"fields": {"field": "1 01:00:00"}, ` +
	`"model": "model_fields.durationmodel", "pk": null}]`

// Ported from Django: tests/model_fields/test_durationfield.py::TestSerialization.test_dumping
func TestDurationSerializationDumping(t *testing.T) {
	djangotest.EachDB(t, []any{djangotest.App("model_fields", &DurationModel{})}, func(t *testing.T, db *orm.DB) {
		instance := &DurationModel{Field: 25 * time.Hour}
		data, err := serializers.Serialize(context.Background(), db, "json", []any{instance})
		if err != nil {
			t.Fatalf("Serialize: %v", err)
		}
		var got, want any
		if err := json.Unmarshal([]byte(data), &got); err != nil {
			t.Fatalf("Unmarshal(data): %v", err)
		}
		if err := json.Unmarshal([]byte(durationTestData), &want); err != nil {
			t.Fatalf("Unmarshal(test_data): %v", err)
		}
		djangotest.AssertEqual(t, got, want)
	})
}

// Ported from Django: tests/model_fields/test_durationfield.py::TestSerialization.test_loading
func TestDurationSerializationLoading(t *testing.T) {
	djangotest.EachDB(t, []any{djangotest.App("model_fields", &DurationModel{})}, func(t *testing.T, db *orm.DB) {
		objs, err := collectDeserialized(context.Background(), db, "json", durationTestData)
		if err != nil {
			t.Fatalf("Deserialize: %v", err)
		}
		djangotest.AssertEqual(t, objs[0].Object.(*DurationModel).Field, 25*time.Hour)
	})
}
