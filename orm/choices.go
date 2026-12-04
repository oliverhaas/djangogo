package orm

import (
	"fmt"
	"maps"
	"math"
	"net/netip"
	"reflect"
	"slices"
	"strconv"
	"time"
)

// BlankChoiceDash is Django's BLANK_CHOICE_DASH label ("---------") prepended
// by Field.GetChoices(true) when no blank choice is already declared.
const BlankChoiceDash = "---------"

// ChoiceOf constructs a Choice with a typed value and display label, the Go
// analog of one (value, label) pair in Django's choices=.
func ChoiceOf(value any, label string) Choice {
	return Choice{
		Value: formatChoiceString(value),
		Label: label,
		Raw:   value,
	}
}

// ChoiceGroup constructs a named optgroup of choices, the Go analog of
// ("Group Name", [(value, label), ...]) in Django's choices=.
func ChoiceGroup(label string, choices ...Choice) Choice {
	return Choice{
		Label: label,
		Group: slices.Clone(choices),
	}
}

// EffectiveChoices returns the field's declared choices, invoking ChoicesFunc
// when set, or nil when choices were not declared.
func (f *Field) EffectiveChoices() []Choice {
	if f.ChoicesFunc != nil {
		return f.ChoicesFunc()
	}
	return f.Choices
}

// FlatChoices returns all leaf (value, label) choices in declaration order,
// expanding any optgroups. It is the Go analog of Django's Field.flatchoices.
func (f *Field) FlatChoices() []Choice {
	raw := f.EffectiveChoices()
	if len(raw) == 0 {
		return nil
	}
	return flattenChoices(raw)
}

// flattenChoices recursively expands optgroups in choices into flat entries.
func flattenChoices(choices []Choice) []Choice {
	out := make([]Choice, 0, len(choices))
	for _, ch := range choices {
		if len(ch.Group) > 0 {
			out = append(out, flattenChoices(ch.Group)...)
		} else {
			out = append(out, ch)
		}
	}
	return out
}

// GetChoices returns the field's choices for forms and widgets, optionally
// prepending BlankChoiceDash when includeBlank is true and no blank choice
// (empty string or nil) is already present. It is the Go analog of Django's
// Field.get_choices(include_blank=...).
func (f *Field) GetChoices(includeBlank bool) []Choice {
	choices := f.EffectiveChoices()
	if !includeBlank {
		return slices.Clone(choices)
	}
	for _, ch := range flattenChoices(choices) {
		if ch.Value == "" && (ch.Raw == nil || ch.Raw == "") {
			return slices.Clone(choices)
		}
	}
	out := make([]Choice, 0, len(choices)+1)
	out = append(out, Choice{Value: "", Label: BlankChoiceDash})
	out = append(out, choices...)
	return out
}

// DisplayValue returns the human-readable choice label matching value, or the
// unwrapped value itself when no choice matches. A nil value or nil pointer
// gets the label of a choice of nil, ChoiceOf(nil, label), and else nil. It
// mirrors Django's Model._get_FIELD_display, which looks None up among the
// choices too.
func (f *Field) DisplayValue(value any) any {
	unwrapped, isNull := unwrapChoicePointer(value)
	if isNull {
		for _, ch := range f.FlatChoices() {
			if ch.Raw == nil && ch.Value == "" {
				return ch.Label
			}
		}
		return nil
	}
	for _, ch := range f.FlatChoices() {
		if choiceMatches(f, ch, unwrapped) {
			return ch.Label
		}
	}
	return unwrapped
}

// FieldDisplay returns the display value for fieldName on instance, matching
// Django's instance.get_<field>_display(). If instance defines an explicit
// Get<FieldName>Display() method, that override is called; otherwise the
// field's choices are consulted.
func (m *Model) FieldDisplay(instance any, fieldName string) any {
	return GetDisplay(m, instance, fieldName)
}

// GetDisplay returns the display value for fieldName on instance, the Go
// equivalent of Django's get_FOO_display(). fieldName may be the Go struct
// field name, attribute name, or column name. If instance defines a custom
// Get<StructFieldName>Display() method, that method is called instead.
func GetDisplay(m *Model, instance any, fieldName string) any {
	if m == nil || instance == nil {
		return nil
	}
	f, ok := resolveMetaField(fieldName, m.byName, m.byAttr, m.byColumn)
	if !ok {
		return nil
	}
	// Honor an explicit Get<FieldName>Display() override on the struct type.
	rv := reflect.ValueOf(instance)
	if method := rv.MethodByName("Get" + f.Name + "Display"); method.IsValid() {
		mt := method.Type()
		if mt.NumIn() == 0 && mt.NumOut() == 1 {
			return method.Call(nil)[0].Interface()
		}
	}
	elem := rv
	for elem.Kind() == reflect.Pointer {
		if elem.IsNil() {
			return nil
		}
		elem = elem.Elem()
	}
	if elem.Kind() != reflect.Struct || elem.Type() != m.goType {
		return nil
	}
	return f.DisplayValue(elem.FieldByIndex(f.Index).Interface())
}

// applyWithChoices applies choices from the legacy Choices() hook during model
// registration. Any non-relation field kind is allowed.
func applyWithChoices(modelName string, byName, byAttr, byColumn map[string]*Field, model any) error {
	wc, ok := model.(withChoices)
	if !ok {
		return nil
	}
	for fieldName, choices := range wc.Choices() {
		f, found := resolveMetaField(fieldName, byName, byAttr, byColumn)
		if !found {
			return fmt.Errorf("orm: model %s: Choices() names unknown field %q", modelName, fieldName)
		}
		if f.Rel != nil {
			return fmt.Errorf("orm: model %s: choices on relation field %q are not supported", modelName, fieldName)
		}
		if choices != nil {
			f.HasChoices = true
			f.Choices = cloneChoices(choices)
		}
	}
	return nil
}

// applyMetaFieldHooks applies Meta.Choices, Meta.ChoicesFunc, Meta.Validators,
// Meta.ErrorMessages, Meta.LimitChoicesTo, Meta.LimitChoicesToFunc,
// Meta.DefaultFunc, Meta.DBDefault, Meta.Generated, Meta.OnDeleteSet, Meta.UploadTo,
// Meta.Storage and Meta.Path to the model's fields during registration. A non-nil under limits them to the
// fields under that index sequence, those of an embedded abstract base: a
// key that names a field of the model that replaces a field of the base is
// skipped.
func applyMetaFieldHooks(m *Model, meta Meta, under []int) error {
	for fieldName, choices := range meta.Choices {
		f, ok, err := metaField(m, "Choices", fieldName, under)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if f.Rel != nil {
			return fmt.Errorf("orm: model %s: Meta.Choices on relation field %q is not supported", m.name, fieldName)
		}
		if choices != nil {
			f.HasChoices = true
			f.Choices = cloneChoices(choices)
		}
	}
	for fieldName, fn := range meta.ChoicesFunc {
		f, ok, err := metaField(m, "ChoicesFunc", fieldName, under)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if f.Rel != nil {
			return fmt.Errorf("orm: model %s: Meta.ChoicesFunc on relation field %q is not supported", m.name, fieldName)
		}
		if fn != nil {
			if f.HasChoices {
				return fmt.Errorf("orm: model %s: field %q cannot set both Choices and ChoicesFunc", m.name, f.Name)
			}
			f.HasChoices = true
			f.ChoicesFunc = fn
		}
	}
	for fieldName, vs := range meta.Validators {
		if mf, isM2M := m.ManyToManyField(fieldName); isM2M && len(vs) > 0 {
			return fmt.Errorf("orm: model %s field %s: ManyToManyField does not support validators.", m.name, mf.Name) //nolint:revive,staticcheck // Django's message
		}
		f, ok, err := metaField(m, "Validators", fieldName, under)
		if err != nil {
			return err
		}
		if ok {
			f.Validators = append(f.Validators, vs...)
		}
	}
	for fieldName, msgs := range meta.ErrorMessages {
		f, ok, err := metaField(m, "ErrorMessages", fieldName, under)
		if err != nil {
			return err
		}
		if ok && len(msgs) > 0 {
			if f.ErrorMessages == nil {
				f.ErrorMessages = make(map[string]string, len(msgs))
			}
			maps.Copy(f.ErrorMessages, msgs)
		}
	}
	for fieldName, cond := range meta.LimitChoicesTo {
		f, ok, err := metaRelationField(m, "LimitChoicesTo", fieldName, under)
		if err != nil {
			return err
		}
		if ok {
			f.Rel.limitChoicesTo = func() Cond { return cond }
		}
	}
	for fieldName, fn := range meta.LimitChoicesToFunc {
		f, ok, err := metaRelationField(m, "LimitChoicesToFunc", fieldName, under)
		if err != nil {
			return err
		}
		if !ok || fn == nil {
			continue
		}
		if f.Rel.limitChoicesTo != nil {
			return fmt.Errorf("orm: model %s: field %q cannot set both LimitChoicesTo and LimitChoicesToFunc", m.name, f.Name)
		}
		f.Rel.limitChoicesTo = fn
	}
	// A many-to-many field takes a default too, which only its form field
	// reads as the initial value, as in Django.
	for fieldName, fn := range meta.DefaultFunc {
		f, ok, err := metaAnyField(m, "DefaultFunc", fieldName, under)
		if err != nil {
			return err
		}
		if !ok || fn == nil {
			continue
		}
		if f.generatedTag {
			return fmt.Errorf("orm: model %s field %s: GeneratedField cannot have a default.", m.name, f.Name) //nolint:revive,staticcheck // Django's message
		}
		if f.HasDefault {
			return fmt.Errorf("orm: model %s: field %q cannot have both a default= tag and Meta.DefaultFunc", m.name, f.Name)
		}
		if f.AutoNow || f.AutoNowAdd {
			return fmt.Errorf("orm: model %s field %s: %s", m.name, f.Name, autoNowDefaultMessage)
		}
		f.HasDefault = true
		f.DefaultFunc = fn
	}
	for fieldName, e := range meta.DBDefault {
		f, ok, err := metaField(m, "DBDefault", fieldName, under)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if f.generatedTag {
			return fmt.Errorf("orm: model %s field %s: GeneratedField cannot have a database default.", m.name, f.Name) //nolint:revive,staticcheck // Django's message
		}
		if f.DBDefault != nil || f.hasDBDefaultRaw {
			return fmt.Errorf("orm: model %s: field %q cannot have both a db_default= tag and Meta.DBDefault", m.name, f.Name)
		}
		f.DBDefault = &e
	}
	for fieldName, e := range meta.Generated {
		f, ok, err := metaField(m, "Generated", fieldName, under)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if !f.generatedTag {
			return fmt.Errorf("orm: model %s: Meta.Generated names field %q, which has no tag generated=stored or generated=virtual", m.name, fieldName)
		}
		f.Generated = &e
	}
	for fieldName, fn := range meta.OnDeleteSet {
		f, ok, err := metaField(m, "OnDeleteSet", fieldName, under)
		if err != nil {
			return err
		}
		if !ok || fn == nil {
			continue
		}
		if f.Rel == nil || f.Rel.OnDelete != OnDeleteSet || f.Rel.hasSetValue {
			return fmt.Errorf("orm: model %s: Meta.OnDeleteSet names field %q, which is not tagged on_delete=set", m.name, f.Name)
		}
		f.Rel.setFunc = fn
	}
	for fieldName, fn := range meta.UploadTo {
		f, ok, err := metaFileField(m, "UploadTo", fieldName, under)
		if err != nil {
			return err
		}
		if ok {
			f.UploadToFunc = fn
		}
	}
	for fieldName, s := range meta.Storage {
		f, ok, err := metaFileField(m, "Storage", fieldName, under)
		if err != nil {
			return err
		}
		if ok {
			f.Storage = s
		}
	}
	for fieldName, fn := range meta.Path {
		f, ok, err := metaField(m, "Path", fieldName, under)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if f.Kind != KindFilePath {
			return fmt.Errorf("orm: model %s: Meta.Path names field %q, which is not a file path field", m.name, fieldName)
		}
		f.PathFunc = fn
	}
	return nil
}

// metaFileField is metaField for an option of file fields: a key that names
// another field is an error.
func metaFileField(m *Model, option, name string, under []int) (*Field, bool, error) {
	f, ok, err := metaField(m, option, name, under)
	if err == nil && ok && !f.Kind.IsFile() {
		return nil, false, fmt.Errorf("orm: model %s: Meta.%s names field %q, which is not a file field", m.name, option, name)
	}
	return f, ok, err
}

// checkOnDeleteValues reports a foreign key of m tagged on_delete=set_default
// without a default, as Django's check fields.E321, and one tagged
// on_delete=set without a value.
func checkOnDeleteValues(m *Model) error {
	for _, f := range m.fields {
		if f.Rel == nil || f.inheritedFrom != nil {
			continue
		}
		switch {
		case f.Rel.OnDelete == OnDeleteSetDefault && !f.HasDefault:
			return fmt.Errorf("orm: model %s: field %s: on_delete=set_default requires a default", m.name, f.Name)
		case f.Rel.OnDelete == OnDeleteSet && !f.Rel.hasSetValue && f.Rel.setFunc == nil:
			return fmt.Errorf("orm: model %s: field %s: on_delete=set requires a value: on_delete=set(<value>) or Meta.OnDeleteSet",
				m.name, f.Name)
		}
	}
	return nil
}

// metaField returns the field of m that the Meta option named option keys
// with name. It reports false for a field outside the index sequence under,
// when under is not nil.
func metaField(m *Model, option, name string, under []int) (*Field, bool, error) {
	f, found := resolveMetaField(name, m.byName, m.byAttr, m.byColumn)
	if !found {
		return nil, false, fmt.Errorf("orm: model %s: Meta.%s names unknown field %q", m.name, option, name)
	}
	return metaFieldUnder(m, option, name, f, under)
}

// metaFieldUnder returns f, the field that the Meta option named option keys
// with name, and reports whether it lies under the index sequence under. A
// Meta of the model itself (under is nil) cannot set the options of a field
// that the model inherits from a parent model.
func metaFieldUnder(m *Model, option, name string, f *Field, under []int) (*Field, bool, error) {
	if under != nil {
		return f, hasIndexPrefix(f.Index, under), nil
	}
	if f.inheritedFrom != nil {
		return nil, false, fmt.Errorf("orm: model %s: Meta.%s names the field %q of the parent model %s; set the option there",
			m.name, option, name, f.inheritedFrom.Name())
	}
	return f, true, nil
}

// hasIndexPrefix reports whether the index sequence index starts with
// prefix.
func hasIndexPrefix(index, prefix []int) bool {
	return len(index) >= len(prefix) && slices.Equal(index[:len(prefix)], prefix)
}

// metaAnyField returns the field, a many-to-many one included, that the Meta
// option named option keys with name. It reports false for a field outside
// the index sequence under, as metaField does.
func metaAnyField(m *Model, option, name string, under []int) (*Field, bool, error) {
	f, err := lookupMetaAnyField(m, option, name)
	if err != nil {
		return nil, false, err
	}
	return metaFieldUnder(m, option, name, f, under)
}

// lookupMetaAnyField returns the field, a many-to-many one included, that the
// Meta option named option keys with name.
func lookupMetaAnyField(m *Model, option, name string) (*Field, error) {
	f, found := resolveMetaField(name, m.byName, m.byAttr, m.byColumn)
	if !found {
		f, found = m.ManyToManyField(name)
	}
	if !found {
		return nil, fmt.Errorf("orm: model %s: Meta.%s names unknown field %q", m.name, option, name)
	}
	return f, nil
}

// metaRelationField returns the relation field, a many-to-many one included,
// that the Meta option named option keys with name. It reports false for a
// field outside the index sequence under, as metaField does.
func metaRelationField(m *Model, option, name string, under []int) (*Field, bool, error) {
	f, err := lookupMetaAnyField(m, option, name)
	if err != nil {
		return nil, false, err
	}
	if f.Rel == nil {
		return nil, false, fmt.Errorf("orm: model %s: Meta.%s names field %q, which is not a relation", m.name, option, name)
	}
	return metaFieldUnder(m, option, name, f, under)
}

// cloneChoices returns a deep copy of choices so mutating caller slices cannot
// alter the frozen Model descriptor.
func cloneChoices(choices []Choice) []Choice {
	if choices == nil {
		return nil
	}
	out := make([]Choice, len(choices))
	for i, ch := range choices {
		out[i] = ch
		if ch.Group != nil {
			out[i].Group = cloneChoices(ch.Group)
		}
	}
	return out
}

// unwrapChoicePointer dereferences a single pointer layer for choice matching
// and display, reporting whether the value is nil.
func unwrapChoicePointer(v any) (any, bool) {
	if v == nil {
		return nil, true
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, true
		}
		return rv.Elem().Interface(), false
	}
	return v, false
}

// formatChoiceString converts a typed choice value to its string form for
// Choice.Value (used by forms, templates, and system checks).
func formatChoiceString(v any) string {
	v, isNull := unwrapChoicePointer(v)
	if isNull {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int8:
		return strconv.FormatInt(int64(x), 10)
	case int16:
		return strconv.FormatInt(int64(x), 10)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint:
		return strconv.FormatUint(uint64(x), 10)
	case uint8:
		return strconv.FormatUint(uint64(x), 10)
	case uint16:
		return strconv.FormatUint(uint64(x), 10)
	case uint32:
		return strconv.FormatUint(uint64(x), 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	default:
		if s, ok := formatNamedBasic(x); ok {
			return s
		}
		if s, ok := x.(fmt.Stringer); ok {
			return s.String()
		}
		return fmt.Sprint(x)
	}
}

// formatNamedBasic formats a value of a named type of a basic kind, such as an
// enumeration type Suit int, by its kind, so that a String method that returns
// a label does not replace the value. A time.Duration keeps its String form.
func formatNamedBasic(v any) (string, bool) {
	rv := reflect.ValueOf(v)
	if rv.Type() == reflect.TypeFor[time.Duration]() {
		return "", false
	}
	switch rv.Kind() {
	case reflect.String:
		return rv.String(), true
	case reflect.Bool:
		return strconv.FormatBool(rv.Bool()), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(rv.Int(), 10), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(rv.Uint(), 10), true
	case reflect.Float32:
		return strconv.FormatFloat(rv.Float(), 'g', -1, 32), true
	case reflect.Float64:
		return strconv.FormatFloat(rv.Float(), 'g', -1, 64), true
	default:
		return "", false
	}
}

// choiceMatches reports whether val equals choice ch under the semantics of
// field f (numeric equality for ints/floats/Decimals, instant equality for
// time.Time, and canonical string fallback when ch.Raw is nil).
func choiceMatches(f *Field, ch Choice, val any) bool {
	if ch.Raw != nil {
		return valuesEqualForChoice(ch.Raw, val)
	}
	// Plain Choice{Value: ..., Label: ...} without Raw: compare against Value.
	switch x := val.(type) {
	case string:
		return x == ch.Value
	case Decimal:
		if parsed, err := ParseDecimal(ch.Value); err == nil {
			return x.Equal(parsed)
		}
		return x.String() == ch.Value
	case UUID:
		if parsed, err := ParseUUID(ch.Value); err == nil {
			return x == parsed
		}
		return x.String() == ch.Value
	case Date:
		if parsed, err := ParseDate(ch.Value); err == nil {
			return x == parsed
		}
		return x.String() == ch.Value
	case Time:
		if parsed, err := ParseTime(ch.Value); err == nil {
			return x == parsed
		}
		return x.String() == ch.Value
	case netip.Addr:
		if parsed, err := netip.ParseAddr(ch.Value); err == nil {
			return x == parsed
		}
		return x.String() == ch.Value
	}
	if f != nil && isIntegerKind(f.Kind) {
		if n, ok := asInt64(val); ok {
			if parsed, err := strconv.ParseInt(ch.Value, 10, 64); err == nil {
				return n == parsed
			}
		}
	}
	return formatChoiceString(val) == ch.Value
}

// valuesEqualForChoice compares two typed choice values for equality.
func valuesEqualForChoice(a, b any) bool {
	a, aNull := unwrapChoicePointer(a)
	b, bNull := unwrapChoicePointer(b)
	if aNull || bNull {
		return aNull && bNull
	}
	if ai, ok1 := asInt64(a); ok1 {
		if bi, ok2 := asInt64(b); ok2 {
			return ai == bi
		}
	}
	// Compare a named string type by its text, as a Django TextChoices
	// member equals its value.
	if av, bv := reflect.ValueOf(a), reflect.ValueOf(b); av.Kind() == reflect.String {
		return bv.Kind() == reflect.String && av.String() == bv.String()
	}
	switch x := a.(type) {
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case float64:
		if y, ok := asFloat64(b); ok {
			return x == y
		}
		return false
	case float32:
		if y, ok := asFloat64(b); ok {
			return float64(x) == y
		}
		return false
	case Decimal:
		y, ok := b.(Decimal)
		return ok && x.Equal(y)
	case Date:
		y, ok := b.(Date)
		return ok && x == y
	case Time:
		y, ok := b.(Time)
		return ok && x == y
	case time.Time:
		y, ok := b.(time.Time)
		return ok && x.Equal(y)
	case time.Duration:
		y, ok := b.(time.Duration)
		return ok && x == y
	case UUID:
		y, ok := b.(UUID)
		return ok && x == y
	case netip.Addr:
		y, ok := b.(netip.Addr)
		return ok && x == y
	default:
		return reflect.DeepEqual(a, b)
	}
}

// asInt64 converts any signed or unsigned integer (within int64 range) to int64.
func asInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int8:
		return int64(x), true
	case int16:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	case uint:
		if uint64(x) > math.MaxInt64 {
			return 0, false
		}
		return int64(x), true
	case uint8:
		return int64(x), true
	case uint16:
		return int64(x), true
	case uint32:
		return int64(x), true
	case uint64:
		if x > math.MaxInt64 {
			return 0, false
		}
		return int64(x), true
	default:
		return 0, false
	}
}

// asFloat64 converts a float32 or float64 to float64.
func asFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	default:
		return 0, false
	}
}
