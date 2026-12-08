package forms

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"reflect"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/orm"
)

// ErrInvalid is returned by ModelForm.Save for a form whose data did not
// validate. Check IsValid before saving.
var ErrInvalid = errors.New("forms: the data didn't validate")

// invalidSaveError is the error of Save for a form that is not valid, with
// the message of Django's ValueError. It wraps ErrInvalid.
type invalidSaveError string

// Error returns the message.
func (e invalidSaveError) Error() string { return string(e) }

// Unwrap returns ErrInvalid.
func (invalidSaveError) Unwrap() error { return ErrInvalid }

// FromModel derives an unbound form from a model, as a Django ModelForm does.
// Each editable model field becomes a form field named after its attribute
// ("created_at"); the auto primary key and non-editable fields are left out.
// Required follows the blank option, the label verbose_name, and help text and
// default carry over. A foreign key becomes a ModelChoiceField whose options
// the caller sets with Form.SetChoices; NewModelForm loads them itself.
func FromModel(m *orm.Model, opts ...ModelFormOption) *Form {
	form, _ := buildModelForm(nil, m, newModelFormConfig(m, opts))
	return form
}

// buildModelForm derives the form of a model; db may be nil. It also returns
// the set of model field attribute names included by WithFields/WithExclude
// (excluding fields declared only via WithFormField outside Meta.fields or
// inside Meta.exclude). A WithFields name that the form cannot have makes the
// form fail with the FieldError message of Django's ModelFormMetaclass and
// fields_for_model.
func buildModelForm(db *orm.DB, m *orm.Model, cfg *modelFormConfig) (*Form, map[string]bool) {
	cfg.normalize(m)
	var all []string
	for _, mf := range formModelFields(m) {
		if editable(mf) {
			all = append(all, mf.Attr)
		}
	}
	form := New()
	included := map[string]bool{}
	var unknown []string
	for _, name := range cfg.includedNames(all) {
		field := cfg.formFields[name]
		mf, isModelField := modelField(m, name)
		switch {
		case isModelField && !editable(mf) && !isAutoPK(mf):
			form.fail(fmt.Errorf("forms: '%s' cannot be specified for %s model form as it is a non-editable field",
				name, m.Name()))
			continue
		case field != nil:
		case !isModelField:
			if name != AllFields {
				unknown = append(unknown, name)
			}
			continue
		case isAutoPK(mf):
			continue
		default:
			var err error
			field, err = formFieldFor(db, mf, cfg.factories[name], cfg.classes[name], cfg.choiceClasses[name], cfg.extraOptions[name])
			if err != nil {
				form.fail(err)
				continue
			}
			if field != nil {
				field = customFormField(mf, field)
			}
			if cfg.callback != nil && field != nil {
				field = cfg.callback(mf, field)
			}
		}
		if field == nil {
			continue
		}
		if isModelField {
			included[name] = true
		}
		cfg.apply(name, field)
		form.AddField(name, field)
	}
	// The declared fields that WithFields leaves out or WithExclude drops are
	// part of the form all the same, as in Django.
	for _, name := range cfg.declared {
		if _, ok := form.FieldDef(name); !ok {
			cfg.apply(name, cfg.formFields[name])
			form.AddField(name, cfg.formFields[name])
		}
	}
	for _, fn := range cfg.cleaners {
		form.CleanWith(fn)
	}
	for name, fn := range cfg.fieldCleaners {
		form.CleanFieldWith(name, fn)
	}
	if len(unknown) > 0 {
		form.fail(fmt.Errorf("forms: Unknown field(s) (%s) specified for %s", strings.Join(unknown, ", "), m.Name()))
	}
	return form, included
}

// editable reports whether a model field appears in a model form.
func editable(mf *orm.Field) bool {
	if isM2M(mf) {
		return mf.Editable
	}
	return mf.Editable && mf.Kind != orm.KindAuto && !mf.AutoNow && !mf.AutoNowAdd
}

// isM2M reports whether mf is a forward many-to-many field.
func isM2M(mf *orm.Field) bool { return mf.Rel != nil && mf.Rel.Kind == orm.RelM2M }

// isAutoPK reports whether mf is an auto primary key. A many-to-many field has
// the zero Kind as well, but it is not one.
func isAutoPK(mf *orm.Field) bool { return mf.Kind == orm.KindAuto && !isM2M(mf) }

// formModelFields returns the fields of m that a model form can have: the
// concrete fields and the many-to-many fields, in declaration order, as
// Django's fields_for_model sorts them.
func formModelFields(m *orm.Model) []*orm.Field {
	fields := slices.Concat(m.Fields(), m.ManyToMany())
	slices.SortStableFunc(fields, func(a, b *orm.Field) int { return slices.Compare(a.Index, b.Index) })
	return fields
}

// modelField returns the concrete or many-to-many field of m with the given
// attribute name.
func modelField(m *orm.Model, name string) (*orm.Field, bool) {
	if mf, ok := m.FieldByAttr(name); ok {
		return mf, true
	}
	if mf, ok := m.ManyToManyField(name); ok && mf.Attr == name {
		return mf, true
	}
	return nil, false
}

// fieldLabel returns the label of a model field: its verbose name, or its
// attribute name with spaces, with the first letter capitalized.
func fieldLabel(mf *orm.Field) string {
	name := mf.VerboseName
	if name == "" {
		name = strings.ReplaceAll(mf.Attr, "_", " ")
	}
	return capfirst(name)
}

// structValue returns the struct that obj is or points to.
func structValue(obj any) (reflect.Value, bool) {
	rv := reflect.ValueOf(obj)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return reflect.Value{}, false
		}
		rv = rv.Elem()
	}
	return rv, rv.Kind() == reflect.Struct
}

// FromInstance derives an unbound form from a model for obj, a pointer to an
// instance of it, and validates the bound form against the model as a
// ModelForm does: validation fills obj from the cleaned data, also when the
// form is invalid, and runs the model validation and the unique checks of
// orm.Model.FullClean and orm.ValidateUnique with db. Unlike FromStruct, it
// leaves the initial values to the caller, and unlike NewModelForm, the
// foreign key fields get their options from the caller, through
// Form.SetChoices; only the fields of WithQuerySet read their rows from db.
// It accepts the options of FromModel and WithQuerySet.
//
//	form := forms.FromInstance(db, model, post, forms.WithFields("title")).Bind(r.PostForm)
//	if form.IsValid() {
//		// post holds the cleaned data.
//	}
func FromInstance(db *orm.DB, m *orm.Model, obj any, opts ...ModelFormOption) *Form {
	cfg := newModelFormConfig(m, opts)
	for name, factory := range cfg.factories {
		cfg.factories[name] = func(_ *orm.DB, mf *orm.Field, opts []FieldOption) Field { return factory(db, mf, opts) }
	}
	form, included := buildModelForm(nil, m, cfg)
	side := newModelSide(db, m, cfg, included)
	adding := !hasPK(m, obj)
	form.postCleaners = []func(*Form){func(f *Form) {
		side.postClean(f, obj, func() bool { return adding })
	}}
	return form
}

// InitialFromStruct returns the initial values of a model form for obj, an
// instance of the model or a pointer to one, Django's model_to_dict. Only the
// named fields are included; without names, all are. A field that is not
// editable is left out, as in Django; a parent link of multi-table
// inheritance stays, as Django's is editable and only has no form field.
func InitialFromStruct(m *orm.Model, obj any, names ...string) map[string]any {
	out := map[string]any{}
	rv, ok := structValue(obj)
	if !ok || rv.Type() != m.GoType() {
		return out
	}
	wanted := map[string]bool{}
	for _, n := range names {
		wanted[n] = true
	}
	for _, mf := range m.Fields() {
		if len(wanted) > 0 && !wanted[mf.Attr] {
			continue
		}
		if !mf.Editable && (mf.Rel == nil || !mf.Rel.ParentLink) {
			continue
		}
		out[mf.Attr] = fieldInitial(mf, rv.FieldByIndex(mf.Index))
	}
	return out
}

// FromStruct derives an unbound form from a model and fills its initial
// values from obj, an instance of the model or a pointer to one, as a Django
// ModelForm does for instance=obj. It accepts the options of FromModel.
func FromStruct(m *orm.Model, obj any, opts ...ModelFormOption) *Form {
	f := FromModel(m, opts...)
	f.Initial = InitialFromStruct(m, obj, f.names...)
	return f
}

// PopulateStruct copies cleaned form data into dest, a pointer to an instance
// of the model, Django's construct_instance. Entries are matched by attribute
// name; a model field without an entry keeps its value. A nil value sets the
// field to its zero value, and a relation takes a primary key (int64 or
// string) or an instance of the related model; a pointer to an instance is
// kept on the relation. A file field takes its value as Field.SaveFormData
// does: nil keeps the file, false clears it, and an upload is stored when
// dest is saved.
func PopulateStruct(m *orm.Model, cleaned map[string]any, dest any) error {
	rv := reflect.ValueOf(dest)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("forms: PopulateStruct requires a pointer to a struct, got %T", dest)
	}
	elem := rv.Elem()
	if elem.Type() != m.GoType() {
		return fmt.Errorf("forms: PopulateStruct: %T is not an instance of the model %s", dest, m.Name())
	}
	for _, mf := range m.Fields() {
		val, ok := cleaned[mf.Attr]
		if !ok {
			continue
		}
		fv := elem.FieldByIndex(mf.Index)
		if mf.Rel != nil {
			key, err := relatedKey(mf, val)
			if err != nil {
				return err
			}
			// An instance stays on the relation, as Django's
			// construct_instance assigns it; saving takes its primary key
			// then, also when it was saved after the form was cleaned.
			if obj := reflect.ValueOf(val); obj.Kind() == reflect.Pointer && !obj.IsNil() &&
				obj.Elem().Type() == mf.Rel.Target.GoType() {
				if setObject := fv.Addr().MethodByName("SetObject"); setObject.IsValid() &&
					obj.Type().AssignableTo(setObject.Type().In(0)) {
					setObject.Call([]reflect.Value{obj, reflect.ValueOf(&key).Elem()})
					continue
				}
			}
			keyed, ok := fv.Addr().Interface().(interface{ SetKey(key any) })
			if !ok {
				return fmt.Errorf("forms: field %s: relation type %s has no SetKey method", mf.Attr, fv.Type())
			}
			keyed.SetKey(key)
			continue
		}
		if mf.Kind.IsFile() {
			if err := mf.SaveFormData(dest, val); err != nil {
				return err
			}
			continue
		}
		if err := setScalar(mf, fv, val); err != nil {
			return err
		}
	}
	return nil
}

// relatedKey converts the cleaned value of a relation to the target key of
// the related row, the primary key or the field of its to_field, typed as
// that field; nil and "" mean no row.
func relatedKey(mf *orm.Field, val any) (any, error) {
	switch v := val.(type) {
	case nil:
		return nil, nil
	case string:
		if strings.TrimSpace(v) == "" {
			return nil, nil
		}
		key, err := mf.Rel.ParseKey(v)
		if err != nil {
			return nil, fmt.Errorf("forms: field %s: %q is not a key of %s", mf.Attr, v, mf.Rel.Target.Name())
		}
		return key, nil
	}
	if n, ok := toInt(val); ok {
		return n, nil
	}
	if key, ok := instanceKeyValue(mf.Rel.Target, mf.Rel.TargetKey(), val); ok {
		return key, nil
	}
	if u, ok := val.(orm.UUID); ok {
		return u, nil
	}
	return nil, fmt.Errorf("forms: field %s: cannot use %T as a key of %s", mf.Attr, val, mf.Rel.Target.Name())
}

// instanceKeyValue returns the value of the field key of m, the primary key
// when key is nil, of value, an instance of m or of a model that shares its
// table: the concrete model of m or a proxy of it. The second result is
// false when value is none of these.
func instanceKeyValue(m *orm.Model, key *orm.Field, value any) (any, bool) {
	rv := reflect.ValueOf(value)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, false
		}
		rv = rv.Elem()
	}
	concrete := m.ConcreteModel()
	field := concrete.PrimaryKey()
	if key != nil {
		field, _ = concrete.FieldByAttr(key.Attr)
	}
	if field == nil {
		return nil, false
	}
	// A proxy struct embeds the model it stands for as its first field.
	for rv.Type() != concrete.GoType() {
		if rv.Kind() != reflect.Struct || rv.NumField() == 0 || !rv.Type().Field(0).Anonymous {
			return nil, false
		}
		rv = rv.Field(0)
	}
	v := rv.FieldByIndex(field.Index).Interface()
	if rel, ok := v.(interface{ Key() any }); ok && field.Rel != nil {
		return rel.Key(), true
	}
	return v, true
}

// ModelForm is a form derived from the model T that saves an instance of it,
// the counterpart of Django's ModelForm. It embeds the Form, so everything a
// form does is available on it.
//
//	form := forms.NewModelForm[Post](db, forms.WithFields("title", "slug")).Bind(r.PostForm)
//	form.SetContext(r.Context())
//	if form.IsValid() {
//		post, err := form.Save(r.Context())
//	}
//
// Validation fills the instance from the cleaned data, runs model validation
// (orm.Model.FullClean without the database checks), and validates unique
// and unique_together constraints (orm.ValidateUnique) and Meta.Constraints
// (orm.ValidateConstraints) against the database, attaching errors to form
// fields or non-field errors just as Django's BaseModelForm._post_clean does.
//
// The form does its work in the embedded DynamicModelForm; ModelForm gives
// the instance its Go type.
type ModelForm[T any] struct {
	*DynamicModelForm
}

// DynamicModelForm is a model form for a model known only at run time, such
// as the model of an admin, ModelForm for code without the Go type of the
// model. Its instance is a pointer to an instance of the model, held as any.
type DynamicModelForm struct {
	*Form
	modelSide

	instance any    // a pointer to an instance of the model
	own      bool   // the caller supplied the instance
	pkWidget Widget // the WithWidget of the primary key, for a model formset
}

// modelSide is the part of a model form that does not depend on the Go type
// of the instance: what the model validation of FromInstance and ModelForm
// needs.
type modelSide struct {
	db                    *orm.DB
	model                 *orm.Model
	includedFields        map[string]bool
	nonFieldErrorMessages map[string]string
}

// newModelSide returns the model side of a form built from cfg, with the
// model fields the form includes.
func newModelSide(db *orm.DB, m *orm.Model, cfg *modelFormConfig, included map[string]bool) modelSide {
	side := modelSide{db: db, model: m, includedFields: included}
	if msgs, ok := cfg.errorMessages[NonFieldErrors]; ok && len(msgs) > 0 {
		side.nonFieldErrorMessages = maps.Clone(msgs)
	}
	return side
}

// NewModelForm returns an unbound form for a new instance of T. A foreign key
// field loads its options from the database when the form renders or
// validates. T must be registered with the database's registry; otherwise the
// form has no fields and Err reports the mistake.
func NewModelForm[T any](db *orm.DB, opts ...ModelFormOption) *ModelForm[T] {
	m, ok := db.Registry().ModelOf(new(T))
	if !ok {
		mf := &DynamicModelForm{Form: New(), modelSide: modelSide{db: db}, instance: new(T)}
		mf.fail(fmt.Errorf("forms: %T is not a registered model", *new(T)))
		return &ModelForm[T]{mf}
	}
	return &ModelForm[T]{NewDynamicModelForm(db, m, opts...)}
}

// NewDynamicModelForm returns an unbound form for a new instance of the model
// m, NewModelForm for a model known only at run time.
func NewDynamicModelForm(db *orm.DB, m *orm.Model, opts ...ModelFormOption) *DynamicModelForm {
	mf := &DynamicModelForm{modelSide: modelSide{db: db}}
	if m == nil {
		mf.Form = New()
		mf.fail(errors.New("forms: NewDynamicModelForm needs a model"))
		return mf
	}
	cfg := newModelFormConfig(m, opts)
	mf.model = m
	mf.instance = mf.newInstance()
	form, included := buildModelForm(db, m, cfg)
	mf.Form, mf.modelSide = form, newModelSide(db, m, cfg, included)
	if pk := m.PrimaryKey(); pk != nil {
		mf.pkWidget = cfg.widgets[pk.Attr]
	}
	mf.install()
	return mf
}

// newInstance returns a pointer to a new instance of the model with the
// defaults of the model fields, as Django's Model() starts with them.
func (mf *DynamicModelForm) newInstance() any {
	if mf.model == nil {
		if mf.instance == nil {
			return nil
		}
		return reflect.New(reflect.TypeOf(mf.instance).Elem()).Interface()
	}
	ptr := reflect.New(mf.model.GoType())
	obj := ptr.Interface()
	rv := ptr.Elem()
	for _, field := range mf.model.Fields() {
		// The ORM calls a function of Meta.DefaultFunc when it saves the
		// object, with the context of the save.
		if !field.HasDefault || field.DefaultFunc != nil {
			continue
		}
		fv := rv.FieldByIndex(field.Index)
		if field.Rel != nil {
			if field.Default != nil {
				if keyed, ok := fv.Addr().Interface().(interface{ SetKey(key any) }); ok {
					keyed.SetKey(field.Default)
				}
			}
			continue
		}
		// A file field takes the name of its default, as Django's model
		// instance gets it on construction; setScalar cannot set a
		// FieldFile.
		if field.Kind.IsFile() {
			_ = field.SaveFormData(obj, field.Default)
			continue
		}
		// A default that does not fit the Go field is left to the ORM.
		_ = setScalar(field, fv, field.Default)
	}
	return obj
}

// install makes the form run the model validation of this model form.
func (mf *DynamicModelForm) install() {
	mf.postCleaners = []func(*Form){mf.postClean}
}

// WithInstance returns a copy of the form that edits obj: the form shows the
// values of obj, validation writes the cleaned data into it, and Save updates
// its row when it has a primary key. A nil obj is a new instance, as
// Django's instance=None.
func (mf *ModelForm[T]) WithInstance(obj *T) *ModelForm[T] {
	if obj == nil {
		return &ModelForm[T]{mf.DynamicModelForm.WithInstance(nil)}
	}
	return &ModelForm[T]{mf.DynamicModelForm.WithInstance(obj)}
}

// WithInstance returns a copy of the form that edits obj, a pointer to an
// instance of the model; see ModelForm.WithInstance. A nil obj, or a nil
// pointer, is a new instance. A pointer to another type makes the form fail
// (Err).
func (mf *DynamicModelForm) WithInstance(obj any) *DynamicModelForm {
	c := *mf
	c.Form = mf.clone()
	c.bound, c.data = mf.bound, mf.data
	if rv := reflect.ValueOf(obj); obj == nil || (rv.Kind() == reflect.Pointer && rv.IsNil()) {
		c.instance, c.own = mf.newInstance(), false
		c.install()
		return &c
	}
	if mf.model != nil && reflect.TypeOf(obj) != reflect.PointerTo(mf.model.GoType()) {
		c.fail(fmt.Errorf("forms: the instance of a %s form must be a *%s, not %T",
			mf.model.Name(), mf.model.GoType().Name(), obj))
		return &c
	}
	c.instance, c.own = obj, true
	if mf.model != nil {
		c.Initial = InitialFromStruct(mf.model, obj, c.names...)
		for k, v := range mf.Initial {
			c.Initial[k] = v
		}
		c.loadInitial = c.manyInitial(obj)
		c.resolved = false
	}
	c.install()
	return &c
}

// manyInitial returns the loader of the initial values of the many-to-many
// fields of the form, Django's model_to_dict for them: the primary keys of
// the rows related to obj, and none for an unsaved obj. A field with
// ToFieldName gets the keys of the rows instead, which Django's prepare_value
// takes from the related objects. An initial value the caller set wins.
func (mf *DynamicModelForm) manyInitial(obj any) func(ctx context.Context, f *Form) error {
	model, db, included := mf.model, mf.db, mf.includedFields
	return func(ctx context.Context, f *Form) error {
		for _, field := range model.ManyToMany() {
			if !included[field.Attr] {
				continue
			}
			if _, set := f.Initial[field.Attr]; set {
				continue
			}
			if f.Initial == nil {
				f.Initial = map[string]any{}
			}
			if !hasPK(model, obj) {
				f.Initial[field.Attr] = []any{}
				continue
			}
			pks, err := orm.ManyValues(ctx, db, obj, field)
			if err != nil {
				return fmt.Errorf("forms: initial value of %s: %w", field.Attr, err)
			}
			f.Initial[field.Attr] = pks
			if err := keyedInitial(ctx, f, field, pks); err != nil {
				return err
			}
		}
		return nil
	}
}

// keyedInitial replaces the initial primary keys of the many-to-many field
// with the keys of a form field that has ToFieldName, which it queries.
func keyedInitial(ctx context.Context, f *Form, field *orm.Field, pks []any) error {
	mf, ok := f.fields[field.Attr].(*ModelMultipleChoiceField)
	if !ok || mf.toFieldName == "" {
		return nil
	}
	keys, err := mf.keysOfPKs(ctx, field.Rel.Target, pks)
	if err != nil {
		return fmt.Errorf("forms: initial value of %s: %w", field.Attr, err)
	}
	f.Initial[field.Attr] = keys
	return nil
}

// hasPK reports whether obj, an instance of m, has a primary key value.
func hasPK(m *orm.Model, obj any) bool {
	pk := m.PrimaryKey()
	rv, ok := structValue(obj)
	return ok && pk != nil && !rv.FieldByIndex(pk.Index).IsZero()
}

// Bind returns a copy of the form bound to data. Without WithInstance the
// copy edits a new instance of its own.
func (mf *ModelForm[T]) Bind(data url.Values) *ModelForm[T] {
	return &ModelForm[T]{mf.DynamicModelForm.BindFiles(data, nil)}
}

// BindFiles returns a copy of the form bound to data and to the uploaded
// files, as Bind does.
func (mf *ModelForm[T]) BindFiles(data url.Values, uploaded files.UploadedFiles) *ModelForm[T] {
	return &ModelForm[T]{mf.DynamicModelForm.BindFiles(data, uploaded)}
}

// Instance returns the instance the form edits. After validation it holds the
// cleaned data.
func (mf *ModelForm[T]) Instance() *T {
	obj, _ := mf.instance.(*T)
	return obj
}

// Bind returns a copy of the form bound to data; see ModelForm.Bind.
func (mf *DynamicModelForm) Bind(data url.Values) *DynamicModelForm {
	return mf.BindFiles(data, nil)
}

// BindFiles returns a copy of the form bound to data and to the uploaded
// files; see ModelForm.BindFiles.
func (mf *DynamicModelForm) BindFiles(data url.Values, uploaded files.UploadedFiles) *DynamicModelForm {
	c := *mf
	c.Form = mf.Form.BindFiles(data, uploaded)
	if !mf.own {
		c.instance = mf.newInstance()
	}
	c.install()
	return &c
}

// Instance returns the instance the form edits, a pointer to an instance of
// the model. After validation it holds the cleaned data.
func (mf *DynamicModelForm) Instance() any { return mf.instance }

// Model returns the model of the form.
func (mf *DynamicModelForm) Model() *orm.Model { return mf.model }

// Adding reports whether saving the form creates a row, Django's
// instance._state.adding: the form made its own instance, or the instance of
// WithInstance has no primary key yet.
func (mf *DynamicModelForm) Adding() bool {
	if !mf.own {
		return true
	}
	return !hasPK(mf.model, mf.instance)
}

// constructData returns the cleaned data that goes into the instance, Django's
// construct_instance: model fields omitted by WithFields/WithExclude are
// skipped, and a field with a model default keeps that default when the data
// has no value for it and its cleaned value is empty.
func (mf *modelSide) constructData(f *Form) map[string]any {
	data, cloned := f.cleaned, false
	cloneIfNeeded := func() {
		if !cloned {
			data, cloned = maps.Clone(f.cleaned), true
		}
	}
	for _, field := range mf.model.Fields() {
		value, ok := data[field.Attr]
		if !ok {
			continue
		}
		if !editable(field) || !mf.includedFields[field.Attr] {
			cloneIfNeeded()
			delete(data, field.Attr)
			continue
		}
		if !field.HasDefault || !isEmpty(value) {
			continue
		}
		def, ok := f.fields[field.Attr]
		if !ok || !widgetOmitted(def.Base().Widget, f.data, f.files, f.AddPrefix(field.Attr)) {
			continue
		}
		cloneIfNeeded()
		delete(data, field.Attr)
	}
	return data
}

// validationExclusions returns the model field attribute names excluded from
// model validation and uniqueness checks, matching Django's
// BaseModelForm._get_validation_exclusions.
func (mf *modelSide) validationExclusions(f *Form) []string {
	var exclude []string
	for _, field := range mf.model.Fields() {
		name := field.Attr
		formField, onForm := f.fields[name]
		switch {
		case !onForm:
			exclude = append(exclude, name)
		case !mf.includedFields[name]:
			exclude = append(exclude, name)
		case f.HasError(name):
			exclude = append(exclude, name)
		case !field.Blank && !formField.Base().Required && isEmpty(f.cleaned[name]):
			exclude = append(exclude, name)
		}
	}
	return exclude
}

// updateErrors merges a model-level *ValidationError into f, overriding
// message templates by code from the matching form field (or
// WithErrorMessages(NonFieldErrors, ...)) as Django's
// BaseModelForm._update_errors does.
func (mf *modelSide) updateErrors(f *Form, ve *ValidationError) {
	errorDict := ve.Fields
	if !ve.IsDict() {
		errorDict = map[string][]*ValidationError{NonFieldErrors: ve.ErrorList()}
	}
	patched := make(map[string][]*ValidationError, len(errorDict))
	for field, list := range errorDict {
		var overrides map[string]string
		if field == NonFieldErrors {
			overrides = mf.nonFieldErrorMessages
		} else if ff, ok := f.fields[field]; ok {
			overrides = ff.Base().ErrorMessages
		}
		target := field
		if field != NonFieldErrors && f.fields[field] == nil {
			target = NonFieldErrors
		}
		for _, item := range list {
			cp := *item
			if overrides != nil && cp.Code != "" {
				if msg, ok := overrides[cp.Code]; ok {
					cp.Message = msg
				}
			}
			patched[target] = append(patched[target], &cp)
		}
	}
	f.AddError("", &ValidationError{Fields: patched})
}

// postClean runs the model validation of the form for its instance.
func (mf *DynamicModelForm) postClean(f *Form) {
	if mf.model == nil || mf.instance == nil {
		return
	}
	mf.modelSide.postClean(f, mf.instance, mf.Adding)
}

// postClean is the model part of validation, Django's BaseModelForm._post_clean:
// it fills instance, a pointer to an instance of the model, from the cleaned
// data, runs instance.FullClean with validate_unique and validate_constraints
// disabled, and then runs orm.ValidateUnique and orm.ValidateConstraints with
// recomputed exclusions. adding reports whether the
// instance is a new row, Django's instance._state.adding.
func (mf *modelSide) postClean(f *Form, instance any, adding func() bool) {
	if err := PopulateStruct(mf.model, mf.constructData(f), instance); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			mf.updateErrors(f, ve)
		} else {
			f.fail(err)
			return
		}
	}

	exclude := mf.validationExclusions(f)
	// The foreign key of an inline formset holds a parent that may not be
	// saved yet, so model validation leaves it out.
	for name, field := range f.fields {
		if _, ok := field.(*InlineForeignKeyField); ok {
			exclude = append(exclude, name)
		}
	}
	if err := mf.model.FullClean(f.Context(), mf.db, instance,
		orm.WithExclude(exclude...),
		orm.WithValidateUnique(false),
		orm.WithValidateConstraints(false),
	); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			mf.updateErrors(f, ve)
		} else {
			f.fail(fmt.Errorf("forms: model clean: %w", err))
		}
	}

	if mf.db != nil {
		uniqueExclude := mf.validationExclusions(f)
		if err := orm.ValidateUnique(f.Context(), mf.db, instance,
			orm.WithExclude(uniqueExclude...),
			orm.WithAdding(adding()),
		); err != nil {
			var ve *ValidationError
			if errors.As(err, &ve) {
				mf.updateErrors(f, ve)
			} else {
				f.fail(fmt.Errorf("forms: unique check: %w", err))
			}
		}
		if err := orm.ValidateConstraints(f.Context(), mf.db, instance,
			orm.WithExclude(mf.validationExclusions(f)...),
			orm.WithAdding(adding()),
		); err != nil {
			var ve *ValidationError
			if errors.As(err, &ve) {
				mf.updateErrors(f, ve)
			} else {
				f.fail(fmt.Errorf("forms: constraint check: %w", err))
			}
		}
	}
}

// Save validates the form when that has not happened yet and writes the
// instance to the database: an INSERT when the form creates a row (it has no
// WithInstance, or the instance has no primary key), the ORM's Save of the
// instance otherwise, which updates its row and inserts it when the UPDATE
// finds no row, as Django's Model.save does. Then it writes the many-to-many
// fields with SaveM2M. It returns the saved instance. For a form that is not valid it returns an error wrapping
// ErrInvalid and writes nothing.
func (mf *ModelForm[T]) Save(ctx context.Context) (*T, error) {
	return mf.SaveCommit(ctx, true)
}

// SaveCommit is Save with Django's commit argument. With commit false it
// validates the form as Save does and returns the instance, filled from the
// cleaned data, without writing it: the caller saves the instance and then
// calls SaveM2M, as after Django's save(commit=False).
func (mf *ModelForm[T]) SaveCommit(ctx context.Context, commit bool) (*T, error) {
	obj, err := mf.DynamicModelForm.SaveCommit(ctx, commit)
	t, _ := obj.(*T)
	return t, err
}

// Save validates the form and writes the instance to the database; see
// ModelForm.Save. It returns the saved instance.
func (mf *DynamicModelForm) Save(ctx context.Context) (any, error) {
	return mf.SaveCommit(ctx, true)
}

// SaveCommit is Save with Django's commit argument; see
// ModelForm.SaveCommit.
func (mf *DynamicModelForm) SaveCommit(ctx context.Context, commit bool) (any, error) {
	if mf.model == nil {
		return nil, mf.Err()
	}
	if mf.ctx == nil {
		mf.SetContext(ctx)
	}
	adding := mf.Adding()
	if !mf.IsValid() {
		if err := mf.Err(); err != nil {
			return nil, err
		}
		verb := "changed"
		if adding {
			verb = "created"
		}
		return nil, invalidSaveError(fmt.Sprintf("forms: The %s could not be %s because the data didn't validate.",
			mf.model.Name(), verb))
	}
	if !commit {
		return mf.instance, nil
	}
	if err := mf.saveInstance(ctx, adding); err != nil {
		return nil, err
	}
	if err := mf.SaveM2M(ctx); err != nil {
		return nil, err
	}
	return mf.instance, nil
}

// saveInstance writes the instance: an INSERT when adding, otherwise the
// Save of the ORM, Django's Model.save: it stamps the auto_now fields,
// stores new file content, updates the row and inserts it when the UPDATE
// finds no row.
func (mf *DynamicModelForm) saveInstance(ctx context.Context, adding bool) error {
	if adding {
		return mf.create(ctx)
	}
	return orm.QueryModel(mf.db, mf.model).Save(ctx, mf.instance)
}

// create inserts the instance. From then on the form edits the saved row, as
// a Django instance is no longer adding after its save.
func (mf *DynamicModelForm) create(ctx context.Context) error {
	if err := orm.QueryModel(mf.db, mf.model).Create(ctx, mf.instance); err != nil {
		return err
	}
	mf.own = true
	return nil
}

// SaveM2M writes the many-to-many fields of a valid form for its saved
// instance, Django's save_m2m: the related rows of each field become those of
// its cleaned value, a list of primary keys or of related objects. Save calls
// it after it writes the instance. A caller that saves the instance itself,
// after SaveCommit with commit false, calls it afterwards. A
// many-to-many field that WithFields or WithExclude leaves out is not written.
func (mf *DynamicModelForm) SaveM2M(ctx context.Context) error {
	if mf.model == nil {
		return mf.Err()
	}
	if mf.ctx == nil {
		mf.SetContext(ctx)
	}
	if !mf.IsValid() {
		if err := mf.Err(); err != nil {
			return err
		}
		return fmt.Errorf("forms: SaveM2M: %w", ErrInvalid)
	}
	cleaned := mf.CleanedData()
	for _, field := range mf.model.ManyToMany() {
		if !mf.includedFields[field.Attr] {
			continue
		}
		value, ok := cleaned[field.Attr]
		if !ok {
			continue
		}
		items, isList := listItems(value)
		if !isList && value != nil {
			return fmt.Errorf("forms: field %s: cannot use %T as a list of related rows", field.Attr, value)
		}
		if err := orm.SetManyPKs(ctx, mf.db, mf.instance, field, items); err != nil {
			return err
		}
	}
	return nil
}
