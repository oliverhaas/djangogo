package validators_test

import (
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/validators"
)

// Ported from Django: tests/test_exceptions/test_validation_error.py::TestValidationError.test_messages_concatenates_error_dict_values
func TestValidationErrorMessagesConcatenatesErrorDictValues(t *testing.T) {
	sorted := func(e *validators.ValidationError) []string {
		messages := e.Messages()
		slices.Sort(messages)
		return messages
	}
	messageDict := map[string]any{}
	djangotest.AssertEqual(t, sorted(validators.ValidationErrorDict(messageDict)), []string{})
	messageDict["field1"] = []string{"E1", "E2"}
	djangotest.AssertEqual(t, sorted(validators.ValidationErrorDict(messageDict)), []string{"E1", "E2"})
	messageDict["field2"] = []string{"E3", "E4"}
	djangotest.AssertEqual(t, sorted(validators.ValidationErrorDict(messageDict)), []string{"E1", "E2", "E3", "E4"})
}

// Django's ValidationError defines __eq__ and __hash__, which compare the
// message, code and params, in any order of the dictionary keys and params.
// A Go error has no operator overloads: errors.Is compares the values by
// identity, and a *ValidationError is not a map key by its content.
//
// No Go counterpart: tests/test_exceptions/test_validation_error.py::TestValidationError.test_eq: Python __eq__
// No Go counterpart: tests/test_exceptions/test_validation_error.py::TestValidationError.test_eq_nested: Python __eq__
// No Go counterpart: tests/test_exceptions/test_validation_error.py::TestValidationError.test_hash: Python __hash__
// No Go counterpart: tests/test_exceptions/test_validation_error.py::TestValidationError.test_hash_nested: Python __hash__
