package forms_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// JSONModel is Django's model_fields JSONModel: a JSON field that is not
// null.
type JSONModel struct {
	ID    int64
	Value json.RawMessage
}

// Ported from Django: tests/model_fields/test_jsonfield.py::TestFormField.test_formfield
func TestJSONFieldFormFieldFormfield(t *testing.T) {
	models := []any{djangotest.App("model_fields", &JSONModel{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		form := forms.NewModelForm[JSONModel](db, forms.WithFields("value"))
		formField, _ := form.FieldDef("value")
		if _, ok := formField.(*forms.JSONField); !ok {
			t.Errorf("value is %T, want a *forms.JSONField", formField)
		}
	})
}

// CustomJSON is the value of a JSON field with Django's DjangoJSONEncoder
// and CustomJSONDecoder of tests/model_fields/models.py. Go: the type is the
// encoder and the decoder. A UUID encodes as its text, and UnmarshalJSON
// turns the key "uuid" into a UUID, as CustomJSONDecoder.as_uuid.
type CustomJSON map[string]any

// UnmarshalJSON decodes the object and reads the key "uuid" as a UUID.
func (c *CustomJSON) UnmarshalJSON(b []byte) error {
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	if s, ok := m["uuid"].(string); ok {
		u, err := orm.ParseUUID(s)
		if err != nil {
			return err
		}
		m["uuid"] = u
	}
	*c = m
	return nil
}

// CustomJSONModel holds the JSON field of
// test_formfield_custom_encoder_decoder.
type CustomJSONModel struct {
	ID    int64
	Value CustomJSON `orm:"type=json"`
}

// Ported from Django: tests/model_fields/test_jsonfield.py::TestFormField.test_formfield_custom_encoder_decoder
//
// Go: the Go type of the model field is its encoder and decoder, and the
// form field decodes as the model field does, into a value of the type.
func TestJSONFieldFormFieldFormfieldCustomEncoderDecoder(t *testing.T) {
	models := []any{djangotest.App("model_fields", &CustomJSONModel{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		const id = "d85e2076-b67c-4ee7-8c3a-2bf5a2cc2475"
		form := forms.NewModelForm[CustomJSONModel](db, forms.WithFields("value")).
			Bind(url.Values{"value": {`{"uuid": "` + id + `"}`}})
		djangotest.AssertEqual(t, form.Errors().Messages(), map[string][]string{})
		djangotest.AssertEqual(t, form.CleanedData()["value"], any(CustomJSON{"uuid": orm.MustUUID(id)}))
	})
}
