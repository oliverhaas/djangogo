package pyjson_test

import (
	"math"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/internal/pyjson"
)

// userList is a named slice type, for UserList.
type userList []int

// Ported from Django: tests/utils_tests/test_json.py::JSONNormalizeTestCase.test_converts_json_types
//
// Go: a named slice type stands for UserList, an array for the tuple, and a
// map of slices for the defaultdict.
func TestJSONNormalizeConvertsJSONTypes(t *testing.T) {
	// Add at run time: Go adds constants exactly, where Python rounds 1e23
	// first.
	huge := 1e23
	for _, tc := range []struct {
		value any
		want  string
	}{
		{nil, "null"},
		{true, "true"},
		{false, "false"},
		{2, "2"},
		{3.0, "3.0"},
		{huge + 1, "1e+23"},
		{"1", `"1"`},
		{[]byte("hello"), `"hello"`},
		{[]any{}, "[]"},
		{userList{1, 2}, "[1, 2]"},
		{map[string]any{}, "{}"},
		{map[int]string{1: "a"}, `{"1": "a"}`},
		{map[string]any{"foo": [3]int{1, 2, 3}}, `{"foo": [1, 2, 3]}`},
		{map[string][]int{}, "{}"},
		{math.NaN(), "NaN"},
		{math.Inf(1), "Infinity"},
		{math.Inf(-1), "-Infinity"},
	} {
		normalized, err := pyjson.Normalize(tc.value)
		if err != nil {
			t.Fatalf("Normalize(%#v): %v", tc.value, err)
		}
		// Ensure that the normalized result is serializable.
		got, err := pyjson.Marshal(normalized, pyjson.Options{Indent: -1})
		if err != nil {
			t.Fatalf("Marshal(%#v): %v", normalized, err)
		}
		if got != tc.want {
			t.Errorf("Normalize(%#v) = %s; want %s", tc.value, got, tc.want)
		}
	}
}

// Ported from Django: tests/utils_tests/test_json.py::JSONNormalizeTestCase.test_bytes_decode_error
func TestJSONNormalizeBytesDecodeError(t *testing.T) {
	_, err := pyjson.Normalize([]byte{0xff})
	if err == nil || !strings.Contains(err.Error(), "Unsupported value") {
		t.Fatalf("error = %v; want Unsupported value", err)
	}
}

// Ported from Django: tests/utils_tests/test_json.py::JSONNormalizeTestCase.test_encode_error
//
// Go: a struct stands for the test case and object(), a function for any, a
// map of empty structs for the set, and a *big.Float for the Decimal.
func TestJSONNormalizeEncodeError(t *testing.T) {
	for _, value := range []any{
		t,
		func() {},
		struct{}{},
		time.Now(),
		map[string]struct{}{"a": {}},
		big.NewFloat(3.42),
	} {
		_, err := pyjson.Normalize(value)
		if err == nil || !strings.Contains(err.Error(), "Unsupported type") {
			t.Errorf("Normalize(%T) error = %v; want Unsupported type", value, err)
		}
	}
}
