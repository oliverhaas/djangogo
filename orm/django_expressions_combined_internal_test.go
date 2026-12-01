package orm

import "testing"

// The tests of Django's CombinedExpressionTests read the output_field of a
// CombinedExpression. Go has no output_field: combinedType gives the type
// of a combination of two value types, and checkOutputType refuses one that
// Django's table does not hold. Every integer field, PositiveIntegerField
// and AutoField included, holds a value of one integer type.

// Ported from Django: tests/expressions/tests.py::CombinedExpressionTests.test_resolve_output_field_positive_integer
func TestCombinedTypePositiveInteger(t *testing.T) {
	for _, op := range []string{"+", "*", "/", "%", opPow} {
		if got, ok := combinedType(op, typeInt, typeInt); !ok || got != typeInt {
			t.Errorf("combinedType(%q, int, int) = %v, %v, want int", op, got, ok)
		}
	}
}

// Ported from Django: tests/expressions/tests.py::CombinedExpressionTests.test_resolve_output_field_number
func TestCombinedTypeNumber(t *testing.T) {
	tests := []struct{ left, right, want valueType }{
		{typeInt, typeInt, typeInt},
		{typeInt, typeDecimal, typeDecimal},
		{typeDecimal, typeInt, typeDecimal},
		{typeInt, typeFloat, typeFloat},
		{typeFloat, typeInt, typeFloat},
	}
	for _, tt := range tests {
		for _, op := range []string{"+", "-", "*", "/", "%"} {
			if got, ok := combinedType(op, tt.left, tt.right); !ok || got != tt.want {
				t.Errorf("combinedType(%q, %v, %v) = %v, %v, want %v", op, tt.left, tt.right, got, ok, tt.want)
			}
		}
	}
}

// No Go counterpart: tests/expressions/tests.py::CombinedExpressionTests.test_resolve_output_field_with_null
// passes a Value as the output_field of an Expression. A Go expression has
// no output_field, and Value(nil) has no type: it passes checkOutputType.

// Ported from Django: tests/expressions/tests.py::CombinedExpressionTests.test_resolve_output_field_numbers_with_null
func TestCombinedTypeNumbersWithNull(t *testing.T) {
	tests := []struct {
		left, right any
		want        valueType
	}{
		{3.14159, nil, typeFloat},
		{nil, 3.14159, typeFloat},
		{nil, 42, typeInt},
		{42, nil, typeInt},
		{nil, MustDecimal("3.14"), typeDecimal},
		{MustDecimal("3.14"), nil, typeDecimal},
	}
	c := &compiler{}
	for _, tt := range tests {
		for _, op := range []string{"+", "-", "*", "/", "%", opPow} {
			n := binaryNode{op: op, left: paramNode{value: tt.left}, right: paramNode{value: tt.right}}
			if err := c.checkOutputType(n); err != nil {
				t.Errorf("%v %s %v: %v", tt.left, op, tt.right, err)
			}
			if got := n.vtype(); got != tt.want {
				t.Errorf("%v %s %v: type %v, want %v", tt.left, op, tt.right, got, tt.want)
			}
		}
	}
}

// Ported from Django: tests/expressions/tests.py::CombinedExpressionTests.test_resolve_output_field_dates
//
// Go: typeTime is a DateTimeField and typeTimeOfDay a TimeField. A
// combination without a type is Django's FieldError.
func TestCombinedTypeDates(t *testing.T) {
	const none = typeUnknown
	tests := []struct {
		left        valueType
		op          string
		right, want valueType
	}{
		// Add, same type.
		{typeDate, "+", typeDate, none},
		{typeTime, "+", typeTime, none},
		{typeTimeOfDay, "+", typeTimeOfDay, none},
		{typeDuration, "+", typeDuration, typeDuration},
		// Add, different type.
		{typeDate, "+", typeDuration, typeTime},
		{typeTime, "+", typeDuration, typeTime},
		{typeTimeOfDay, "+", typeDuration, typeTimeOfDay},
		{typeDuration, "+", typeDate, typeTime},
		{typeDuration, "+", typeTime, typeTime},
		{typeDuration, "+", typeTimeOfDay, typeTimeOfDay},
		// Subtract, same type.
		{typeDate, "-", typeDate, typeDuration},
		{typeTime, "-", typeTime, typeDuration},
		{typeTimeOfDay, "-", typeTimeOfDay, typeDuration},
		{typeDuration, "-", typeDuration, typeDuration},
		// Subtract, different type.
		{typeDate, "-", typeDuration, typeTime},
		{typeTime, "-", typeDuration, typeTime},
		{typeTimeOfDay, "-", typeDuration, typeTimeOfDay},
		{typeDuration, "-", typeDate, none},
		{typeDuration, "-", typeTime, none},
	}
	for _, tt := range tests {
		got, ok := combinedType(tt.op, tt.left, tt.right)
		if ok != (tt.want != none) || got != tt.want {
			t.Errorf("combinedType(%q, %v, %v) = %v, %v, want %v", tt.op, tt.left, tt.right, got, ok, tt.want)
		}
	}
}
