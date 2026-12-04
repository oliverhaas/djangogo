package djangotest

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/oliverhaas/djangogo/forms"
)

// AssertFormError asserts that a field of a form has exactly the given errors
// (Django's assertFormError). form is a *forms.Form, a type that embeds one
// such as a forms.ModelForm, or the form of a rendered template context, as
// resp.Context("form") returns it. An empty field name checks the errors of the
// form as a whole (Django's field=None), and no errors checks that there are
// none. MsgPrefix is the only option that applies.
//
// The form is validated if it has not been. The failure messages are Django's,
// with the form described by forms.Form.Repr.
func AssertFormError(t TB, form any, field string, want []string, opts ...AssertOption) {
	t.Helper()
	c := newAssertConfig(0, opts)
	f, ok := forms.FormOf(form)
	if !ok {
		t.Errorf("%sAssertFormError needs a form, got %T", c.msgPrefix, form)
		return
	}
	assertFormErrors(t, c, f, "form "+f.Repr(), field, want)
}

// AssertFormSetError asserts that a form of a formset has exactly the given
// errors, Django's assertFormSetError. formIndex picks the form, and field and
// errors work as for AssertFormError. A formIndex of -1 stands for Django's
// form_index=None and checks the errors of the formset as a whole, its
// non-form errors; field must then be empty. MsgPrefix is the only option
// that applies.
//
// A bound formset is validated if it has not been. The failure messages are
// Django's, with the formset described by forms.FormSet.Repr.
func AssertFormSetError(t TB, formset *forms.FormSet, formIndex int, field string, want []string, opts ...AssertOption) {
	t.Helper()
	if formIndex < 0 && field != "" {
		t.Fatalf("You must use field=None with form_index=None.") //nolint:revive,staticcheck // The text is Django's message.
		return
	}
	c := newAssertConfig(0, opts)
	if !formset.IsBound() {
		t.Errorf("%sThe formset %s is not bound, it will never have any errors.", c.msgPrefix, formset.Repr())
		return
	}
	formset.Errors()
	if formIndex >= 0 && formIndex >= formset.TotalFormCount() {
		count := formset.TotalFormCount()
		noun := "form"
		if count > 1 {
			noun = "forms"
		}
		t.Errorf("%sThe formset %s only has %d %s.", c.msgPrefix, formset.Repr(), count, noun)
		return
	}
	if formIndex >= 0 {
		desc := fmt.Sprintf("form %d of formset %s", formIndex, formset.Repr())
		assertFormErrors(t, c, formset.Forms()[formIndex], desc, field, want)
		return
	}
	got := formset.NonFormErrors().Messages()
	if !slices.Equal(got, want) {
		t.Errorf("%sThe non-form errors of formset %s don't match.\n%s != %s", c.msgPrefix, formset.Repr(), pyList(got), pyList(want))
	}
}

// assertFormErrors checks the errors of field on f, the common part of
// AssertFormError and AssertFormSetError. desc names the form in the
// messages: "form <repr>", or "form 0 of formset <repr>".
func assertFormErrors(t TB, c *assertConfig, f *forms.Form, desc, field string, want []string) {
	t.Helper()
	if !f.IsBound() {
		t.Errorf("%sThe %s is not bound, it will never have any errors.", c.msgPrefix, desc)
		return
	}
	if _, ok := f.FieldDef(field); field != "" && !ok {
		t.Errorf("%sThe %s does not contain the field %s.", c.msgPrefix, desc, pyRepr(field))
		return
	}
	var got []string
	if field == "" {
		got = f.NonFieldErrors().Messages()
	} else {
		got = f.Errors().Get(field).Messages()
	}
	if slices.Equal(got, want) {
		return
	}
	if field == "" {
		t.Errorf("%sThe non-field errors of %s don't match.\n%s != %s", c.msgPrefix, desc, pyList(got), pyList(want))
	} else {
		t.Errorf("%sThe errors of field %s on %s don't match.\n%s != %s", c.msgPrefix, pyRepr(field), desc, pyList(got), pyList(want))
	}
}

// AssertFieldOutput asserts that a form field cleans inputs as expected,
// Django's assertFieldOutput. newField builds the field: it is called once
// with no option for the required variant and once with forms.Required(false)
// for the optional one, so a field with fixed options wraps its constructor.
// valid maps an input to its cleaned value and invalid maps an input to its
// error messages, the same for both variants. The empty inputs nil, "" and
// []string{} must fail the required variant with its "required" message and
// clean to emptyValue on the optional one.
//
// The inputs are strings, as a form submits them. Django also builds a
// CharField with min_length and max_length to check that it accepts them; a
// Go constructor takes them as options, which the compiler checks.
func AssertFieldOutput[F forms.Field](t TB, newField func(opts ...forms.FieldOption) F, valid map[string]any, invalid map[string][]string, emptyValue any) {
	t.Helper()
	variants := []struct {
		name  string
		field F
	}{
		{"required", newField()},
		{"optional", newField(forms.Required(false))},
	}
	for _, input := range sortedInputs(valid) {
		for _, v := range variants {
			got, err := v.field.Clean(input)
			if err != nil {
				t.Errorf("%s field: Clean(%s) returned %v, want %#v", v.name, pyRepr(input), err, valid[input])
			} else if !reflect.DeepEqual(got, valid[input]) {
				t.Errorf("%s field: Clean(%s) = %#v, want %#v", v.name, pyRepr(input), got, valid[input])
			}
		}
	}
	for _, input := range sortedInputs(invalid) {
		for _, v := range variants {
			_, err := v.field.Clean(input)
			assertCleanErrors(t, v.name, pyRepr(input), err, invalid[input])
		}
	}
	required := variants[0].field
	errRequired := []string{required.Base().ErrorMessages["required"]}
	for _, input := range []any{nil, "", []string{}} {
		_, err := required.Clean(input)
		assertCleanErrors(t, "required", fmt.Sprintf("%#v", input), err, errRequired)
		got, err := variants[1].field.Clean(input)
		if err != nil {
			t.Errorf("optional field: Clean(%#v) returned %v, want %#v", input, err, emptyValue)
		} else if !reflect.DeepEqual(got, emptyValue) {
			t.Errorf("optional field: Clean(%#v) = %#v, want %#v", input, got, emptyValue)
		}
	}
}

// assertCleanErrors checks that the Clean error err of the variant has the
// messages want. input is the input as the messages show it.
func assertCleanErrors(t TB, variant, input string, err error, want []string) {
	t.Helper()
	if err == nil {
		t.Errorf("%s field: Clean(%s) returned no error, want %s", variant, input, pyList(want))
		return
	}
	var ve *forms.ValidationError
	if !errors.As(err, &ve) {
		t.Errorf("%s field: Clean(%s) returned %v, want a ValidationError with %s", variant, input, err, pyList(want))
		return
	}
	if got := ve.Messages(); !slices.Equal(got, want) {
		t.Errorf("%s field: the errors of Clean(%s) don't match.\n%s != %s", variant, input, pyList(got), pyList(want))
	}
}

// sortedInputs returns the keys of m in order, so the failures come in the
// same order on every run.
func sortedInputs[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// pyList renders a list of strings the way Python's repr() renders it, as
// unittest shows the two sides of a failed assertEqual: ['a', 'b'].
func pyList(items []string) string {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = pyRepr(s)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// pyRepr quotes s the way Python's repr() quotes a string: in single quotes,
// or in double quotes when s contains a single quote and no double quote.
func pyRepr(s string) string {
	quote := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		quote = `"`
	}
	r := strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`, "\t", `\t`, quote, `\`+quote)
	return quote + r.Replace(s) + quote
}
