package orm_test

import (
	"reflect"
	"testing"

	"github.com/oliverhaas/djangogo/orm"
)

// Django's normalize_choices turns the many Python spellings of choices
// (mappings, iterators, lists instead of tuples, enumeration classes,
// callables) into a list of (value, label) tuples. Go choices are already a
// []orm.Choice, and Field.ChoicesFunc is the callable form, so the other
// spellings do not compile and there is nothing to normalize.
//
// No Go counterpart: tests/utils_tests/test_choices.py::ChoiceIteratorTests.test_not_implemented_error_on_missing_iter: BaseChoiceIterator is a Python iterable class.
// No Go counterpart: tests/utils_tests/test_choices.py::ChoiceIteratorTests.test_eq: BaseChoiceIterator is a Python iterable class.
// No Go counterpart: tests/utils_tests/test_choices.py::ChoiceIteratorTests.test_eq_instances: BaseChoiceIterator is a Python iterable class.
// No Go counterpart: tests/utils_tests/test_choices.py::ChoiceIteratorTests.test_not_equal_subset: BaseChoiceIterator is a Python iterable class.
// No Go counterpart: tests/utils_tests/test_choices.py::ChoiceIteratorTests.test_not_equal_superset: BaseChoiceIterator is a Python iterable class.
// No Go counterpart: tests/utils_tests/test_choices.py::ChoiceIteratorTests.test_getitem: BaseChoiceIterator is a Python iterable class.
// No Go counterpart: tests/utils_tests/test_choices.py::ChoiceIteratorTests.test_getitem_indexerror: BaseChoiceIterator is a Python iterable class.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_empty: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_mapping: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_iterable: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_iterator: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_nested_mapping: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_nested_iterable: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_nested_iterator: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_callable_non_canonical: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_iterable_non_canonical: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_iterator_non_canonical: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_nested_callable_non_canonical: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_nested_iterable_non_canonical: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_nested_iterator_non_canonical: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_nested_mixed_mapping_and_iterable: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_iterable_set: no other spelling of choices.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_unsupported_values_returned_unmodified: invalid choices do not compile.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_unsupported_values_from_callable_returned_unmodified: invalid choices do not compile.
// No Go counterpart: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_unsupported_values_from_iterator_returned_unmodified: invalid choices do not compile.

// suits are the choices of Django's FlattenChoicesTests.test_non_empty.
func suits() []orm.Choice {
	return []orm.Choice{
		orm.ChoiceOf("C", "Club"),
		orm.ChoiceOf("D", "Diamond"),
		orm.ChoiceOf("H", "Heart"),
		orm.ChoiceOf("S", "Spade"),
	}
}

// media are the nested choices of Django's FlattenChoicesTests.
func media() []orm.Choice {
	return []orm.Choice{
		orm.ChoiceGroup("Audio", orm.ChoiceOf("vinyl", "Vinyl"), orm.ChoiceOf("cd", "CD")),
		orm.ChoiceGroup("Video", orm.ChoiceOf("vhs", "VHS Tape"), orm.ChoiceOf("dvd", "DVD")),
		orm.ChoiceOf("unknown", "Unknown"),
	}
}

// assertChoices checks that got and want are the same choices.
func assertChoices(t *testing.T, got, want []orm.Choice) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("choices = %+v, want %+v", got, want)
	}
}

// Ported from Django: tests/utils_tests/test_choices.py::FlattenChoicesTests.test_empty
// Go: flatten_choices is Field.FlatChoices, which returns nil without
// choices.
func TestFlattenChoicesEmpty(t *testing.T) {
	for _, choices := range [][]orm.Choice{nil, {}} {
		if got := (&orm.Field{Choices: choices}).FlatChoices(); len(got) != 0 {
			t.Errorf("FlatChoices(%#v) = %+v, want none", choices, got)
		}
	}
}

// Ported from Django: tests/utils_tests/test_choices.py::FlattenChoicesTests.test_non_empty
func TestFlattenChoicesNonEmpty(t *testing.T) {
	assertChoices(t, (&orm.Field{Choices: suits()}).FlatChoices(), suits())
}

// Ported from Django: tests/utils_tests/test_choices.py::FlattenChoicesTests.test_nested_choices
func TestFlattenChoicesNestedChoices(t *testing.T) {
	assertChoices(t, (&orm.Field{Choices: media()}).FlatChoices(), []orm.Choice{
		orm.ChoiceOf("vinyl", "Vinyl"),
		orm.ChoiceOf("cd", "CD"),
		orm.ChoiceOf("vhs", "VHS Tape"),
		orm.ChoiceOf("dvd", "DVD"),
		orm.ChoiceOf("unknown", "Unknown"),
	})
}

// Ported from Django: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_choices
// Go: an orm.Enum takes the place of the TextChoices class.
func TestNormalizeChoicesEnum(t *testing.T) {
	medal := orm.NewEnum(
		orm.Member("GOLD", "GOLD", "Gold"),
		orm.Member("SILVER", "SILVER", "Silver"),
		orm.Member("BRONZE", "BRONZE", "Bronze"),
	)
	assertChoices(t, medal.Choices(), []orm.Choice{
		orm.ChoiceOf("GOLD", "Gold"),
		orm.ChoiceOf("SILVER", "Silver"),
		orm.ChoiceOf("BRONZE", "Bronze"),
	})
}

// Ported from Django: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_callable
// Go: Field.ChoicesFunc is the callable. It runs when the choices are read,
// not when the field is declared.
func TestNormalizeChoicesCallable(t *testing.T) {
	calls := 0
	f := &orm.Field{ChoicesFunc: func() []orm.Choice {
		calls++
		return suits()
	}}
	if calls != 0 {
		t.Fatalf("ChoicesFunc called %d times before the choices are read, want 0", calls)
	}
	assertChoices(t, f.EffectiveChoices(), suits())
	if calls != 1 {
		t.Errorf("ChoicesFunc called %d times, want 1", calls)
	}
}

// Ported from Django: tests/utils_tests/test_choices.py::NormalizeFieldChoicesTests.test_nested_callable
// Go: the groups of a Go choice hold choices, not callables; ChoicesFunc
// returns the whole nested list.
func TestNormalizeChoicesNestedCallable(t *testing.T) {
	calls := 0
	f := &orm.Field{ChoicesFunc: func() []orm.Choice {
		calls++
		return media()
	}}
	if calls != 0 {
		t.Fatalf("ChoicesFunc called %d times before the choices are read, want 0", calls)
	}
	assertChoices(t, f.EffectiveChoices(), media())
	if calls != 1 {
		t.Errorf("ChoicesFunc called %d times, want 1", calls)
	}
}
