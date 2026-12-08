package forms

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/orm"
)

// ChangedObject is a row that ModelFormSet.Save changed, with the names of the
// fields that changed, an entry of Django's changed_objects. P is the type of
// a pointer to the row: *T of a ModelFormSet of T, any of a
// DynamicModelFormSet.
type ChangedObject[P any] struct {
	// Object is the saved row.
	Object P
	// Fields are the names of the changed fields, Django's form.changed_data.
	Fields []string
}

// ModelFormSet is a formset of model forms for the rows of T, Django's
// modelformset_factory and BaseModelFormSet. It embeds the FormSet, so the
// settings and methods of a formset are available on it. The initial forms
// edit the rows of QuerySet, one form per row, and the extra forms add rows:
//
//	fs := forms.NewModelFormSet[Author](db, forms.WithFields("name"))
//	fs.QuerySet = orm.Query[Author](db).Filter("name__startswith", "O")
//	bound := fs.Bind(r.PostForm)
//	bound.SetContext(r.Context())
//	if bound.IsValid() {
//		authors, err := bound.Save(r.Context())
//	}
//
// Each form carries the primary key of its row in a hidden field, so a bound
// form edits the row it was rendered for. Validation also checks the unique
// fields across the forms: two forms that would create the same unique value
// fail with Django's "Please correct the duplicate values below." Initial
// holds the initial data of the extra forms, Django's initial argument of a
// model formset.
//
// The formset does its work in the embedded DynamicModelFormSet. The fields
// of ModelFormSet take the place of the fields of the same names of the
// DynamicModelFormSet, which it does not use.
type ModelFormSet[T any] struct {
	*DynamicModelFormSet
	// QuerySet selects the rows of the initial forms; nil selects the rows of
	// the default manager.
	// Rows that the queryset does not order completely are also ordered by
	// primary key, so that a form stays with its row between requests.
	QuerySet *orm.QuerySet[T]
	// Objects holds the rows of the initial forms when the caller has loaded
	// them already. It takes the place of QuerySet, as Django's queryset
	// argument takes an evaluated queryset; the formset keeps their order.
	Objects []*T
	// NewForm returns a new form for one row, Django's form argument. It
	// defaults to NewModelForm with the options of NewModelFormSet.
	NewForm func() *ModelForm[T]
	// SaveNew saves the instance of an extra form, Django's save_new. Nil
	// saves it with the form; with commit false it only returns the instance.
	SaveNew func(ctx context.Context, form *ModelForm[T], commit bool) (*T, error)
	// SaveExisting saves the changed row of an initial form, Django's
	// save_existing. Nil saves it with the form; with commit false it only
	// returns the instance.
	SaveExisting func(ctx context.Context, form *ModelForm[T], obj *T, commit bool) (*T, error)
	// DeleteExisting deletes a row whose form is marked for deletion,
	// Django's delete_existing. Nil deletes the row when commit is true.
	DeleteExisting func(ctx context.Context, obj *T, commit bool) error
}

// DynamicModelFormSet is a model formset for a model known only at run time,
// such as the model of an admin, ModelFormSet for code without the Go type of
// the model. A row is a pointer to an instance of the model, held as any.
type DynamicModelFormSet struct {
	*FormSet
	// QuerySet selects the rows of the initial forms, a *orm.QuerySet or an
	// *orm.ModelQuerySet of the model; nil selects the rows of the default
	// manager. See ModelFormSet.QuerySet.
	QuerySet orm.AnyQuerySet
	// Objects holds the rows of the initial forms when the caller has loaded
	// them already; see ModelFormSet.Objects.
	Objects []any
	// EditOnly makes Save change and delete the existing rows only and never
	// add one, Django's edit_only.
	EditOnly bool
	// NewForm returns a new form for one row, Django's form argument. Nil
	// makes NewDynamicModelForm with the options of NewDynamicModelFormSet.
	NewForm func() *DynamicModelForm
	// SaveNew saves the instance of an extra form; see ModelFormSet.SaveNew.
	SaveNew func(ctx context.Context, form *DynamicModelForm, commit bool) (any, error)
	// SaveExisting saves the changed row of an initial form; see
	// ModelFormSet.SaveExisting.
	SaveExisting func(ctx context.Context, form *DynamicModelForm, obj any, commit bool) (any, error)
	// DeleteExisting deletes a row whose form is marked for deletion; see
	// ModelFormSet.DeleteExisting.
	DeleteExisting func(ctx context.Context, obj any, commit bool) error

	db       *orm.DB
	model    *orm.Model
	formOpts []ModelFormOption
	inline   *inlineSpec
	st       *modelFormSetState
	// cfg holds the settings that apply: those of the ModelFormSet that
	// embeds the formset, nil for its own.
	cfg formSetConfig
}

// formSetConfig gives a DynamicModelFormSet the settings that the caller set
// on it or on the ModelFormSet that embeds it.
type formSetConfig interface {
	configQuerySet() orm.AnyQuerySet
	configObjects() ([]any, bool)
	newModelForm() *DynamicModelForm
	saveNewHook() func(ctx context.Context, form *DynamicModelForm, commit bool) (any, error)
	saveExistingHook() func(ctx context.Context, form *DynamicModelForm, obj any, commit bool) (any, error)
	deleteExistingHook() func(ctx context.Context, obj any, commit bool) error
}

// modelFormSetState is what a model formset learns while it builds,
// validates and saves its forms.
type modelFormSetState struct {
	objects      []any
	loaded       bool
	byPK         map[string]any
	pkRows       []modelRow
	pkRowsLoaded bool
	data         url.Values // the data of the forms when it differs from the formset's
	forms        map[*Form]*DynamicModelForm
	// addPrefix is the Form.AddPrefixFunc of the forms, nil until the first
	// form is made.
	addPrefix func(prefix, name string) string

	newObjects     []any
	changedObjects []ChangedObject[any]
	deletedObjects []any
	savedForms     []*DynamicModelForm
}

// NewModelFormSet returns an unbound formset of model forms for T, built
// with opts as NewModelForm builds one form. T must be registered with the
// database's registry; otherwise Err reports the mistake.
func NewModelFormSet[T any](db *orm.DB, opts ...ModelFormOption) *ModelFormSet[T] {
	m, ok := db.Registry().ModelOf(new(T))
	core := newModelFormSet(db, m, opts)
	if !ok {
		core.fail(fmt.Errorf("forms: %T is not a registered model", *new(T)))
	}
	s := &ModelFormSet[T]{DynamicModelFormSet: core}
	s.NewForm = func() *ModelForm[T] { return NewModelForm[T](db, opts...) }
	core.cfg = s
	return s
}

// NewDynamicModelFormSet returns an unbound formset of model forms for the
// model m, NewModelFormSet for a model known only at run time.
func NewDynamicModelFormSet(db *orm.DB, m *orm.Model, opts ...ModelFormOption) *DynamicModelFormSet {
	s := newModelFormSet(db, m, opts)
	if m == nil {
		s.fail(errors.New("forms: NewDynamicModelFormSet needs a model"))
	}
	return s
}

// newModelFormSet returns an unbound formset of the model m, nil for a model
// that is not registered.
func newModelFormSet(db *orm.DB, m *orm.Model, opts []ModelFormOption) *DynamicModelFormSet {
	s := &DynamicModelFormSet{FormSet: NewFormSet(nil), db: db, model: m, formOpts: opts}
	s.install()
	return s
}

// config returns the settings that apply to the formset.
func (s *DynamicModelFormSet) config() formSetConfig {
	if s.cfg == nil {
		return s
	}
	return s.cfg
}

// configQuerySet returns QuerySet.
func (s *DynamicModelFormSet) configQuerySet() orm.AnyQuerySet { return s.QuerySet }

// configObjects returns Objects, and whether they are set.
func (s *DynamicModelFormSet) configObjects() ([]any, bool) { return s.Objects, s.Objects != nil }

// newModelForm returns a new form of NewForm.
func (s *DynamicModelFormSet) newModelForm() *DynamicModelForm {
	if s.NewForm == nil {
		return NewDynamicModelForm(s.db, s.model, s.formOpts...)
	}
	return s.NewForm()
}

// saveNewHook returns SaveNew.
func (s *DynamicModelFormSet) saveNewHook() func(context.Context, *DynamicModelForm, bool) (any, error) {
	return s.SaveNew
}

// saveExistingHook returns SaveExisting.
func (s *DynamicModelFormSet) saveExistingHook() func(context.Context, *DynamicModelForm, any, bool) (any, error) {
	return s.SaveExisting
}

// deleteExistingHook returns DeleteExisting.
func (s *DynamicModelFormSet) deleteExistingHook() func(context.Context, any, bool) error {
	return s.DeleteExisting
}

// configQuerySet returns QuerySet.
func (s *ModelFormSet[T]) configQuerySet() orm.AnyQuerySet {
	if s.QuerySet == nil {
		return nil
	}
	return s.QuerySet
}

// configObjects returns Objects, and whether they are set.
func (s *ModelFormSet[T]) configObjects() ([]any, bool) {
	if s.Objects == nil {
		return nil, false
	}
	out := make([]any, len(s.Objects))
	for i, obj := range s.Objects {
		out[i] = obj
	}
	return out, true
}

// newModelForm returns a new form of NewForm.
func (s *ModelFormSet[T]) newModelForm() *DynamicModelForm {
	if s.NewForm == nil {
		return s.DynamicModelFormSet.newModelForm()
	}
	return s.NewForm().DynamicModelForm
}

// saveNewHook returns SaveNew.
func (s *ModelFormSet[T]) saveNewHook() func(context.Context, *DynamicModelForm, bool) (any, error) {
	if s.SaveNew == nil {
		return nil
	}
	return func(ctx context.Context, form *DynamicModelForm, commit bool) (any, error) {
		return s.SaveNew(ctx, &ModelForm[T]{form}, commit)
	}
}

// saveExistingHook returns SaveExisting.
func (s *ModelFormSet[T]) saveExistingHook() func(context.Context, *DynamicModelForm, any, bool) (any, error) {
	if s.SaveExisting == nil {
		return nil
	}
	return func(ctx context.Context, form *DynamicModelForm, obj any, commit bool) (any, error) {
		t, _ := obj.(*T)
		return s.SaveExisting(ctx, &ModelForm[T]{form}, t, commit)
	}
}

// deleteExistingHook returns DeleteExisting.
func (s *ModelFormSet[T]) deleteExistingHook() func(context.Context, any, bool) error {
	if s.DeleteExisting == nil {
		return nil
	}
	return func(ctx context.Context, obj any, commit bool) error {
		t, _ := obj.(*T)
		return s.DeleteExisting(ctx, t, commit)
	}
}

// install gives the formset fresh state and the hooks that build its forms
// from rows.
func (s *DynamicModelFormSet) install() {
	s.st = &modelFormSetState{forms: map[*Form]*DynamicModelForm{}}
	s.hooks = &formSetHooks{
		form:         func(_ *FormSet, i int) *Form { return s.makeForm(i) },
		bind:         func(_ *FormSet, i int, f *Form) *Form { return s.bindForm(i, f) },
		initialCount: func(*FormSet) int { return s.initialCount() },
		initial:      func(_ *FormSet, i int) map[string]any { return s.extraInitial(i) },
		addFields:    func(_ *FormSet, f *Form, i int) { s.addFields(f, i) },
		clean:        func(*FormSet) error { return s.validateUnique() },
	}
}

// derive returns a copy of the formset around fs with fresh state. The copy
// uses its own settings; a ModelFormSet that embeds it points it at its
// own.
func (s *DynamicModelFormSet) derive(fs *FormSet) *DynamicModelFormSet {
	c := *s
	c.FormSet = fs
	c.cfg = nil
	if s.inline != nil {
		in := *s.inline
		c.inline = &in
	}
	c.install()
	return &c
}

// wrap returns a copy of s around core, which uses the settings of the copy.
func (s *ModelFormSet[T]) wrap(core *DynamicModelFormSet) *ModelFormSet[T] {
	c := *s
	c.DynamicModelFormSet = core
	core.cfg = &c
	return &c
}

// Bind returns a copy of the formset bound to data. The receiver stays
// unbound.
func (s *ModelFormSet[T]) Bind(data url.Values) *ModelFormSet[T] {
	return s.BindFiles(data, nil)
}

// BindFiles returns a copy of the formset bound to data and to the uploaded
// files. The receiver stays unbound.
func (s *ModelFormSet[T]) BindFiles(data url.Values, uploaded files.UploadedFiles) *ModelFormSet[T] {
	return s.wrap(s.bindFiles(data, uploaded))
}

// Bind returns a copy of the formset bound to data. The receiver stays
// unbound.
func (s *DynamicModelFormSet) Bind(data url.Values) *DynamicModelFormSet {
	return s.BindFiles(data, nil)
}

// BindFiles returns a copy of the formset bound to data and to the uploaded
// files. The receiver stays unbound.
func (s *DynamicModelFormSet) BindFiles(data url.Values, uploaded files.UploadedFiles) *DynamicModelFormSet {
	return s.bindFiles(data, uploaded)
}

// bindFiles returns a copy of the formset bound to data and to the uploaded
// files.
func (s *DynamicModelFormSet) bindFiles(data url.Values, uploaded files.UploadedFiles) *DynamicModelFormSet {
	return s.derive(s.FormSet.BindFiles(data, uploaded))
}

// Model returns the model of the formset.
func (s *DynamicModelFormSet) Model() *orm.Model { return s.model }

// GetQuerySet returns the rows of the initial forms as a queryset, Django's
// get_queryset: QuerySet or the rows of the default manager, ordered by
// primary key after its own ordering unless that ordering is total.
func (s *ModelFormSet[T]) GetQuerySet() *orm.QuerySet[T] {
	if s.model == nil {
		return orm.DefaultQuery[T](s.db)
	}
	qs, _ := orm.AsQuerySet[T](s.DynamicModelFormSet.GetQuerySet())
	return qs
}

// GetQuerySet returns the rows of the initial forms as a queryset; see
// ModelFormSet.GetQuerySet. QuerySet of another model, or of other rows,
// makes the formset fail (Err) and selects no row.
func (s *DynamicModelFormSet) GetQuerySet() *orm.ModelQuerySet {
	qs := orm.DefaultQueryModel(s.db, s.model)
	if s.model == nil {
		return qs // fails with the error of a missing model
	}
	if base := s.config().configQuerySet(); base != nil {
		rows, ok := orm.AsModelQuerySet(base)
		if !ok || rows.Model() != s.model {
			s.fail(fmt.Errorf("forms: the queryset of a %s formset is a %T, not one of %s rows",
				s.model.Name(), base, s.model.Name()))
			return qs.None()
		}
		qs = rows
	}
	if in := s.inline; in != nil {
		switch {
		case !in.parentHasPK():
			// A parent without a primary key has no rows; a filter on a
			// null key would match the rows without a parent.
			qs = qs.None()
		case in.fk != nil:
			qs = qs.Filter(in.fk.Attr, in.parentKeyValue())
		default:
			rows, err := in.genericRows(s.context(), s.db)
			if err != nil {
				s.fail(err)
				qs = qs.None()
			} else {
				qs = qs.Filter(rows)
			}
		}
	}
	if !qs.TotallyOrdered() {
		qs = qs.OrderBy().OrderBy(append(qs.Ordering(), "pk")...)
	}
	return qs
}

// objects returns the rows of the initial forms, loaded on the first call.
func (s *DynamicModelFormSet) objects() []any {
	if s.st.loaded {
		return s.st.objects
	}
	s.st.loaded = true
	s.st.byPK = map[string]any{}
	// An inline formset of a parent without a primary key has no rows,
	// Django's queryset.none().
	if s.model == nil || (s.inline != nil && !s.inline.parentHasPK()) {
		return nil
	}
	if objs, ok := s.config().configObjects(); ok {
		s.st.objects = objs
	} else {
		rows, err := s.GetQuerySet().All(s.context())
		if err != nil {
			s.fail(fmt.Errorf("forms: loading the rows of the formset: %w", err))
			return nil
		}
		s.st.objects = rows
	}
	for _, obj := range s.st.objects {
		if key, ok := instancePK(s.model, obj); ok {
			s.st.byPK[key] = obj
		}
	}
	return s.st.objects
}

// initialCount returns the number of initial forms: none for an inline
// formset that saves as new, the submitted count for a bound formset, and
// one per row otherwise.
func (s *DynamicModelFormSet) initialCount() int {
	if s.inline != nil && *s.inline.saveAsNew {
		return 0
	}
	if s.bound {
		return s.baseInitialFormCount()
	}
	return len(s.objects())
}

// extraInitial returns the entry of Initial for extra form i.
func (s *DynamicModelFormSet) extraInitial(i int) map[string]any {
	n := s.InitialFormCount()
	if i >= n && i-n < len(s.Initial) {
		return s.Initial[i-n]
	}
	return nil
}

// pkKey converts a submitted primary key to the key of its row, as the
// to_python of the primary key field does. The second result is false for a
// value that is not a primary key.
func (s *DynamicModelFormSet) pkKey(raw string) (string, any, bool) {
	pk := s.model.PrimaryKey()
	kind := pk.Kind
	if pk.Rel != nil {
		// A relation is keyed by the integer primary key of its row.
		kind = orm.KindBigInt
	}
	switch kind {
	case orm.KindAuto, orm.KindInt, orm.KindSmallInt, orm.KindBigInt,
		orm.KindPositiveSmallInt, orm.KindPositiveInt, orm.KindPositiveBigInt:
		n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil {
			return "", nil, false
		}
		return strconv.FormatInt(n, 10), n, true
	case orm.KindUUID:
		v, err := NewUUIDField().ToGo(raw)
		key, ok := v.(string)
		if err != nil || !ok {
			return "", nil, false
		}
		return key, key, true
	}
	return raw, raw, true
}

// submittedPK returns the primary key submitted for form i. The forms name
// it with their AddPrefixFunc, as Django builds a form to call its
// overridden add_prefix.
func (s *DynamicModelFormSet) submittedPK(i int) (string, bool) {
	name := s.model.PrimaryKey().Attr
	key := s.AddPrefix(i) + "-" + name
	if s.st.addPrefix != nil {
		key = s.st.addPrefix(s.AddPrefix(i), name)
	}
	values, ok := s.data[key]
	if !ok || len(values) == 0 {
		return "", false
	}
	return values[len(values)-1], true
}

// formObject returns the row that initial form i edits: the row of the
// submitted primary key for a bound formset, row i otherwise. It is nil
// when the submitted key selects no row of the queryset.
func (s *DynamicModelFormSet) formObject(i int) any {
	if !s.bound {
		if objs := s.objects(); i < len(objs) {
			return objs[i]
		}
		return nil
	}
	raw, ok := s.submittedPK(i)
	if !ok {
		return nil
	}
	key, _, ok := s.pkKey(raw)
	if !ok {
		return nil
	}
	s.objects()
	return s.st.byPK[key]
}

// makeForm returns a new form i, -1 for the empty form, Django's
// _construct_form up to the formset settings.
func (s *DynamicModelFormSet) makeForm(i int) *Form {
	mf := s.config().newModelForm()
	// The forms of a formset are alike, so the hook of this one names the
	// primary key of every form.
	s.st.addPrefix = mf.AddPrefixFunc
	if s.inline.fkAttr() != "" && mf.model != nil {
		mf.includedFields = maps.Clone(mf.includedFields)
		mf.includedFields[s.inline.fk.Attr] = true
	}
	if s.model != nil && i >= 0 && i < s.InitialFormCount() {
		if obj := s.formObject(i); obj != nil {
			mf = mf.WithInstance(obj)
		}
	}
	if s.inline.fkAttr() != "" && i >= 0 && !s.bound {
		s.setParentFK(mf)
	}
	s.st.forms[mf.Form] = mf
	return mf.Form
}

// bindForm binds form i to the data of the formset.
func (s *DynamicModelFormSet) bindForm(_ int, f *Form) *Form {
	mf := s.st.forms[f]
	data := s.data
	if s.inline.fkAttr() != "" && *s.inline.saveAsNew {
		// A parent saved as new gets new rows: the forms lose the primary
		// key and the foreign key they were rendered with.
		if s.st.data == nil {
			s.st.data = maps.Clone(s.data)
		}
		data = s.st.data
		data[f.AddPrefix(s.model.PrimaryKey().Attr)] = []string{""}
		data[f.AddPrefix(s.inline.fk.Attr)] = []string{""}
	}
	b := mf.BindFiles(data, s.files)
	if s.inline.fkAttr() != "" {
		s.setParentFK(b)
	}
	s.st.forms[b.Form] = b
	return b.Form
}

// addFields adds the hidden primary key field, ORDER and DELETE, and the
// foreign key of an inline formset to form i, Django's add_fields of
// BaseModelFormSet and BaseInlineFormSet. The primary key is required on
// the initial forms.
func (s *DynamicModelFormSet) addFields(f *Form, i int) {
	mf := s.st.forms[f]
	if s.model == nil || mf == nil {
		s.baseAddFields(f, i)
		return
	}
	pk := s.model.PrimaryKey()
	initial := i >= 0 && i < s.InitialFormCount()
	// A primary key that is not on the form travels in a hidden field, so
	// that the submitted form finds its row again.
	if _, onForm := f.fields[pk.Attr]; isAutoPK(pk) || !pk.Editable || !onForm {
		f.AddField(pk.Attr, s.pkField(mf, initial))
	}
	s.baseAddFields(f, i)
	if s.inline.fkAttr() != "" {
		s.inline.addField(f)
	}
	if field := f.fields[pk.Attr]; initial && field != nil && !field.Base().Required {
		field = copyField(field)
		field.Base().Required = true
		f.fields[pk.Attr] = field
	}
}

// pkField returns the hidden primary key field of a form. It shows the key
// of the row the form edits and cleans to that row.
func (s *DynamicModelFormSet) pkField(mf *DynamicModelForm, required bool) Field {
	widget := mf.pkWidget
	if widget == nil {
		widget = HiddenInput{}
	}
	opts := []FieldOption{Required(required), UseWidget(widget)}
	if !mf.Adding() {
		rv := reflect.ValueOf(mf.instance).Elem()
		opts = append(opts, Initial(rv.FieldByIndex(s.model.PrimaryKey().Index).Interface()))
	}
	field := newModelChoiceField(collectOptions(opts))
	model := s.model
	field.key = keyField(model, "")
	field.keyOf = func(value any) (string, bool) { return instancePK(model, value) }
	field.load = s.loadPKRows
	field.find = s.findPKRows
	return field
}

// findPKRows returns the rows of loadPKRows whose primary keys are pks, the
// find function of the hidden primary key fields.
func (s *DynamicModelFormSet) findPKRows(ctx context.Context, _ string, pks []any) ([]modelRow, error) {
	rows, err := s.loadPKRows(ctx)
	if err != nil {
		return nil, err
	}
	var out []modelRow
	for _, r := range rows {
		for _, pk := range pks {
			if r.key == pyString(pk) {
				out = append(out, r)
				break
			}
		}
	}
	return out, nil
}

// loadPKRows returns the rows the hidden primary key fields accept, loaded
// once for all forms: the rows of the submitted keys for a bound formset, as
// Django's field accepts any row of the default manager of the model, and
// the rows of the queryset for an unbound one.
func (s *DynamicModelFormSet) loadPKRows(ctx context.Context) ([]modelRow, error) {
	if s.st.pkRowsLoaded {
		return s.st.pkRows, nil
	}
	var objs []any
	if s.bound {
		var keys []any
		for i := range s.TotalFormCount() {
			if raw, ok := s.submittedPK(i); ok {
				if _, value, ok := s.pkKey(raw); ok {
					keys = append(keys, value)
				}
			}
		}
		if len(keys) > 0 {
			rows, err := orm.DefaultQueryModel(s.db, s.model).Filter("pk__in", keys).All(ctx)
			if err != nil {
				return nil, err
			}
			objs = rows
		}
	} else {
		objs = s.objects()
	}
	s.st.pkRows = make([]modelRow, len(objs))
	for i, obj := range objs {
		key, _ := instancePK(s.model, obj)
		s.st.pkRows[i] = modelRow{key: key, value: obj}
	}
	s.st.pkRowsLoaded = true
	return s.st.pkRows, nil
}

// copyField returns a shallow copy of a field, for a change that must not
// reach the other forms that share the field.
func copyField(field Field) Field {
	rv := reflect.ValueOf(field)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return field
	}
	cp := reflect.New(rv.Elem().Type())
	cp.Elem().Set(rv.Elem())
	c, ok := cp.Interface().(Field)
	if !ok {
		return field
	}
	if b := c.Base(); b.self == field {
		b.self = c
	}
	return c
}

// ModelForms returns the forms of the formset as model forms, in order.
func (s *ModelFormSet[T]) ModelForms() []*ModelForm[T] {
	forms := s.Forms()
	out := make([]*ModelForm[T], len(forms))
	for i, f := range forms {
		out[i] = &ModelForm[T]{s.st.forms[f]}
	}
	return out
}

// ModelForms returns the forms of the formset as model forms, in order.
func (s *DynamicModelFormSet) ModelForms() []*DynamicModelForm {
	forms := s.Forms()
	out := make([]*DynamicModelForm, len(forms))
	for i, f := range forms {
		out[i] = s.st.forms[f]
	}
	return out
}

// validateUnique checks the unique fields and the unique_for_date,
// unique_for_year and unique_for_month options across the valid forms that
// are not marked for deletion, Django's validate_unique of a model formset. A
// form that repeats the values of an earlier one gets the non-field error
// "Please correct the duplicate values below." and loses those values from
// its cleaned data; the formset gets one error per repetition.
func (s *DynamicModelFormSet) validateUnique() error {
	if s.model == nil {
		return nil
	}
	deleted := map[*Form]bool{}
	if s.canDelete() && s.formsValid() {
		for _, f := range s.deletedForms() {
			deleted[f] = true
		}
	}
	var valid []*Form
	var checks [][]string
	var dateChecks []orm.DateCheck
	seenCheck := map[string]bool{}
	seenDateCheck := map[orm.DateCheck]bool{}
	for _, f := range s.Forms() {
		if !f.IsValid() || deleted[f] {
			continue
		}
		valid = append(valid, f)
		exclude := s.st.forms[f].validationExclusions(f)
		for _, check := range s.model.UniqueChecksWithConstraints(exclude...) {
			if key := strings.Join(check, "\x00"); !seenCheck[key] {
				seenCheck[key] = true
				checks = append(checks, check)
			}
		}
		for _, check := range s.model.DateChecks(exclude...) {
			if !seenDateCheck[check] {
				seenDateCheck[check] = true
				dateChecks = append(dateChecks, check)
			}
		}
	}
	var errs []*ValidationError
	for _, check := range checks {
		seen := map[string]bool{}
		for _, f := range valid {
			key, ok := s.uniqueKey(f, check)
			if !ok {
				continue
			}
			if seen[key] {
				errs = append(errs, NewValidationError(s.uniqueErrorMessage(check), ""))
				f.replaceNonFieldErrors(NewValidationError("Please correct the duplicate values below.", ""))
				for _, name := range check {
					delete(f.cleaned, name)
				}
			}
			seen[key] = true
		}
	}
	for _, check := range dateChecks {
		seen := map[string]bool{}
		for _, f := range valid {
			value, ok := s.uniqueKey(f, []string{check.Field})
			if !ok {
				continue
			}
			period, ok := s.model.DatePeriod(check, f.cleaned[check.DateField])
			if !ok {
				continue
			}
			key := value + "\x00" + period.String()
			if seen[key] {
				errs = append(errs, NewValidationError(fmt.Sprintf(
					"Please correct the duplicate data for %s which must be unique for the %s in %s.",
					check.Field, check.Lookup, check.DateField), ""))
				f.replaceNonFieldErrors(NewValidationError("Please correct the duplicate values below.", ""))
				delete(f.cleaned, check.Field)
			}
			seen[key] = true
		}
	}
	if len(errs) > 0 {
		return &ValidationError{Errors: errs}
	}
	return nil
}

// uniqueKey returns the values of a unique check in the cleaned data of f as
// one comparable key. The second result is false when f has none of the
// values or one of them is empty. Rows are compared by primary key, and the
// foreign key of an inline formset is the same in every form.
func (s *DynamicModelFormSet) uniqueKey(f *Form, check []string) (string, bool) {
	var parts []string
	for _, name := range check {
		value, ok := f.cleaned[name]
		if !ok {
			continue
		}
		if name == s.inline.fkAttr() {
			parts = append(parts, name)
			continue
		}
		if value == nil {
			return "", false
		}
		if m, isModel := s.db.Registry().ModelOf(value); isModel {
			if pk, ok := instancePK(m, value); ok {
				value = pk
			}
		}
		parts = append(parts, fmt.Sprintf("%T:%v", value, value))
	}
	return strings.Join(parts, "\x00"), len(parts) > 0
}

// uniqueErrorMessage returns the error of the formset for a repeated unique
// check, Django's get_unique_error_message. The foreign key of an inline
// formset is left out.
func (s *DynamicModelFormSet) uniqueErrorMessage(check []string) string {
	var names []string
	for _, name := range check {
		if name != s.inline.fkAttr() {
			names = append(names, name)
		}
	}
	if len(names) == 1 {
		return "Please correct the duplicate data for " + names[0] + "."
	}
	return "Please correct the duplicate data for " + textList(names, "and") + ", which must be unique."
}

// textList joins items with commas and lastWord before the last one,
// Django's get_text_list.
func textList(items []string, lastWord string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " " + lastWord + " " + items[len(items)-1]
}

// Save validates the formset when needed and saves it: it changes the rows
// of the changed initial forms, deletes those of the forms marked for
// deletion, and adds a row for each changed extra form not marked for
// deletion, unless EditOnly is set. It returns the changed and the added
// rows. NewObjects, ChangedObjects and DeletedObjects report what it did.
// For a formset that is not valid it returns an error wrapping ErrInvalid
// and writes nothing.
func (s *ModelFormSet[T]) Save(ctx context.Context) ([]*T, error) {
	return s.SaveCommit(ctx, true)
}

// SaveCommit is Save with Django's commit argument. With commit false it
// writes nothing: it returns the instances of the changed and the added
// rows, which the caller saves before calling SaveM2M, and leaves the rows
// of the deleted forms in DeletedObjects for the caller to delete.
func (s *ModelFormSet[T]) SaveCommit(ctx context.Context, commit bool) ([]*T, error) {
	saved, err := s.DynamicModelFormSet.SaveCommit(ctx, commit)
	return typedRows[T](saved), err
}

// typedRows returns rows, pointers to instances of T, as a []*T, nil for
// nil.
func typedRows[T any](rows []any) []*T {
	if rows == nil {
		return nil
	}
	out := make([]*T, len(rows))
	for i, row := range rows {
		out[i], _ = row.(*T)
	}
	return out
}

// Save validates the formset when needed and saves it; see
// ModelFormSet.Save.
func (s *DynamicModelFormSet) Save(ctx context.Context) ([]any, error) {
	return s.SaveCommit(ctx, true)
}

// SaveCommit is Save with Django's commit argument; see
// ModelFormSet.SaveCommit.
func (s *DynamicModelFormSet) SaveCommit(ctx context.Context, commit bool) ([]any, error) {
	if s.ctx == nil {
		s.SetContext(ctx)
	}
	if !s.IsValid() {
		if err := s.Err(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("forms: the formset: %w", ErrInvalid)
	}
	s.st.savedForms = nil
	saved, err := s.saveExistingObjects(ctx, commit)
	if err != nil || s.EditOnly {
		return saved, err
	}
	added, err := s.saveNewObjects(ctx, commit)
	return append(saved, added...), err
}

// saveExistingObjects saves and deletes the rows of the initial forms,
// Django's save_existing_objects.
func (s *DynamicModelFormSet) saveExistingObjects(ctx context.Context, commit bool) ([]any, error) {
	s.st.changedObjects, s.st.deletedObjects = []ChangedObject[any]{}, []any{}
	deleted := map[*Form]bool{}
	for _, f := range s.DeletedForms() {
		deleted[f] = true
	}
	saved := []any{}
	for _, f := range s.InitialForms() {
		mf := s.st.forms[f]
		// A form without its row (a key outside the queryset, or a row
		// deleted meanwhile) has nothing to change.
		if mf.Adding() {
			continue
		}
		obj := mf.instance
		switch {
		case deleted[f]:
			s.st.deletedObjects = append(s.st.deletedObjects, obj)
			if err := s.deleteExisting(ctx, obj, commit); err != nil {
				return saved, err
			}
		case f.HasChanged():
			s.st.changedObjects = append(s.st.changedObjects, ChangedObject[any]{Object: obj, Fields: f.ChangedData()})
			out, err := s.saveExisting(ctx, mf, obj, commit)
			if err != nil {
				return saved, err
			}
			saved = append(saved, out)
			if !commit {
				s.st.savedForms = append(s.st.savedForms, mf)
			}
		}
	}
	return saved, nil
}

// saveNewObjects adds the rows of the changed extra forms, Django's
// save_new_objects.
func (s *DynamicModelFormSet) saveNewObjects(ctx context.Context, commit bool) ([]any, error) {
	s.st.newObjects = []any{}
	for _, f := range s.ExtraForms() {
		if !f.HasChanged() || s.shouldDelete(f) {
			continue
		}
		mf := s.st.forms[f]
		obj, err := s.saveNew(ctx, mf, commit)
		if err != nil {
			return s.st.newObjects, err
		}
		s.st.newObjects = append(s.st.newObjects, obj)
		if !commit {
			s.st.savedForms = append(s.st.savedForms, mf)
		}
	}
	return s.st.newObjects, nil
}

// saveNew saves the instance of an extra form with SaveNew or the form. An
// inline formset first points it at the parent as it is now, which can have
// been saved since the formset was built.
func (s *DynamicModelFormSet) saveNew(ctx context.Context, mf *DynamicModelForm, commit bool) (any, error) {
	switch {
	case s.inline.fkAttr() != "":
		s.setParentFK(mf)
	case s.inline != nil:
		if err := s.setGenericParent(ctx, mf); err != nil {
			return nil, err
		}
	}
	if save := s.config().saveNewHook(); save != nil {
		return save(ctx, mf, commit)
	}
	return mf.SaveCommit(ctx, commit)
}

// saveExisting saves the row of an initial form with SaveExisting or the
// form.
func (s *DynamicModelFormSet) saveExisting(ctx context.Context, mf *DynamicModelForm, obj any, commit bool) (any, error) {
	if save := s.config().saveExistingHook(); save != nil {
		return save(ctx, mf, obj, commit)
	}
	return mf.SaveCommit(ctx, commit)
}

// deleteExisting deletes a row with DeleteExisting, or itself when commit is
// true.
func (s *DynamicModelFormSet) deleteExisting(ctx context.Context, obj any, commit bool) error {
	if del := s.config().deleteExistingHook(); del != nil {
		return del(ctx, obj, commit)
	}
	if !commit {
		return nil
	}
	pk := s.model.PrimaryKey()
	value := reflect.ValueOf(obj).Elem().FieldByIndex(pk.Index).Interface()
	_, err := orm.QueryModel(s.db, s.model).Filter("pk", value).Delete(ctx, orm.WithOrigin(obj))
	return err
}

// SaveM2M writes the many-to-many fields of the forms that SaveCommit with
// commit false returned, once the caller has saved their instances.
func (s *DynamicModelFormSet) SaveM2M(ctx context.Context) error {
	for _, mf := range s.st.savedForms {
		if err := mf.SaveM2M(ctx); err != nil {
			return err
		}
	}
	return nil
}

// NewObjects returns the rows that the last Save added.
func (s *ModelFormSet[T]) NewObjects() []*T { return typedRows[T](s.st.newObjects) }

// ChangedObjects returns the rows that the last Save changed, with the
// changed fields.
func (s *ModelFormSet[T]) ChangedObjects() []ChangedObject[*T] {
	if s.st.changedObjects == nil {
		return nil
	}
	out := make([]ChangedObject[*T], len(s.st.changedObjects))
	for i, c := range s.st.changedObjects {
		obj, _ := c.Object.(*T)
		out[i] = ChangedObject[*T]{Object: obj, Fields: c.Fields}
	}
	return out
}

// DeletedObjects returns the rows whose forms the last Save found marked for
// deletion.
func (s *ModelFormSet[T]) DeletedObjects() []*T { return typedRows[T](s.st.deletedObjects) }

// NewObjects returns the rows that the last Save added.
func (s *DynamicModelFormSet) NewObjects() []any { return s.st.newObjects }

// ChangedObjects returns the rows that the last Save changed, with the
// changed fields.
func (s *DynamicModelFormSet) ChangedObjects() []ChangedObject[any] { return s.st.changedObjects }

// DeletedObjects returns the rows whose forms the last Save found marked for
// deletion.
func (s *DynamicModelFormSet) DeletedObjects() []any { return s.st.deletedObjects }

// setParentFK points the instance of an inline form at the parent, as
// Django's BaseInlineFormSet._construct_form and save_new do.
func (s *DynamicModelFormSet) setParentFK(mf *DynamicModelForm) {
	if mf.model == nil || mf.instance == nil {
		return
	}
	if err := PopulateStruct(mf.model, map[string]any{s.inline.fk.Attr: s.inline.parent}, mf.instance); err != nil {
		s.fail(err)
	}
}

// inlineSpec is what an inline formset adds to a model formset: the foreign
// key of the forms' model to the parent, or the fields of a generic relation
// to it, and the parent instance.
type inlineSpec struct {
	fk *orm.Field // nil for a generic relation
	// ctField and idField are the content type field and the object id
	// field of a generic relation.
	ctField, idField *orm.Field
	parentModel      *orm.Model // nil for a generic relation without a parent
	parent           any        // a pointer to the parent instance
	// ownParent is true while parent is the new row of the formset itself,
	// not one of WithInstance, so that each bound copy gets a new row.
	ownParent bool
	saveAsNew *bool
	// forConcrete points at the ForConcreteModel field of a generic inline
	// formset.
	forConcrete *bool
}

// fkAttr returns the attribute name of the foreign key to the parent, "" for
// a generic relation or a formset that is not inline.
func (in *inlineSpec) fkAttr() string {
	if in == nil || in.fk == nil {
		return ""
	}
	return in.fk.Attr
}

// parentHasPK reports whether the parent has a primary key.
func (in *inlineSpec) parentHasPK() bool {
	return in.parentModel != nil && hasPK(in.parentModel, in.parent)
}

// parentPKValue returns the primary key of the parent.
func (in *inlineSpec) parentPKValue() any {
	rv, ok := structValue(in.parent)
	if !ok {
		return nil
	}
	return rv.FieldByIndex(in.parentModel.PrimaryKey().Index).Interface()
}

// parentKey returns the field of the parent model that the foreign key
// holds: the primary key, or the field of its to_field.
func (in *inlineSpec) parentKey() *orm.Field {
	if in.fk == nil || in.fk.Rel.ToField == "" {
		return in.parentModel.PrimaryKey()
	}
	key, _ := in.parentModel.FieldByAttr(in.fk.Rel.TargetKey().Attr)
	return key
}

// parentKeyValue returns the value of the parent that the foreign key
// holds, Django's fk_value of _construct_form: the primary key, or the value
// of the to_field.
func (in *inlineSpec) parentKeyValue() any {
	key, _ := instanceKeyValue(in.parentModel, in.parentKey(), in.parent)
	return key
}

// parentKeyText returns the value of parentKeyValue as a widget submits it.
// The second result is false while the parent has no such value.
func (in *inlineSpec) parentKeyText() (string, bool) {
	if isZeroKey(in.parentKeyValue()) {
		return "", false
	}
	return instanceKey(in.parentModel, in.parentKey(), in.parent)
}

// isZeroKey reports whether v, a key value, is nil or the zero value of its
// type.
func isZeroKey(v any) bool { return v == nil || reflect.ValueOf(v).IsZero() }

// setParentKeyDefault gives a new parent the default of the to_field of the
// foreign key, as Django's Model() does and its add_fields keeps when the
// formset has data. Django drops that default without data, and always for
// the primary key; Go gives a new parent no defaults, so these keep none.
func (in *inlineSpec) setParentKeyDefault(ctx context.Context) error {
	key := in.parentKey()
	if in.fk == nil || key == nil || key == in.parentModel.PrimaryKey() || !key.HasDefault ||
		in.parentHasPK() || !isZeroKey(in.parentKeyValue()) {
		return nil
	}
	def, err := key.DefaultValue(ctx)
	if err != nil || def == nil {
		return err
	}
	return PopulateStruct(in.parentModel, map[string]any{key.Attr: def}, in.parent)
}

// addField puts the hidden foreign key field on a form, Django's add_fields
// of BaseInlineFormSet. Its label is that of the field it replaces, or the
// verbose name of the foreign key. A foreign key with to_field holds the
// value of that field of the parent.
func (in *inlineSpec) addField(f *Form) {
	name := in.fk.Attr
	field := &InlineForeignKeyField{parent: in.parent, parentKey: in.parentKeyText, pkField: in.fk.PrimaryKey}
	opts := []FieldOption{Required(false)}
	if !in.fk.PrimaryKey {
		label := fieldLabel(in.fk)
		if existing, ok := f.fields[name]; ok && existing.Base().Label != nil {
			label = *existing.Base().Label
		}
		opts = append(opts, Label(label))
	}
	if _, ok := in.parentKeyText(); ok {
		opts = append(opts, Initial(in.parentKeyValue()))
	}
	field.init(field, HiddenInput{}, map[string]string{
		"invalid_choice": "The inline value did not match the parent instance.",
	}, collectOptions(opts))
	f.AddField(name, field)
}

// InlineForeignKeyField is the hidden field of an inline formset's form that
// holds the primary key of the parent, Django's InlineForeignKeyField. It
// cleans to the parent instance whatever was submitted, unless the value
// names another row, which fails with "The inline value did not match the
// parent instance." It never counts as changed. Model validation of a model
// form skips it; the uniqueness checks include it.
type InlineForeignKeyField struct {
	BaseField

	parent any
	// parentKey returns the key of the parent that the foreign key holds as
	// text, false while the parent has none.
	parentKey func() (string, bool)
	pkField   bool
}

// Clean returns the parent for an empty value or the key of the parent;
// when the foreign key is the primary key, an empty value cleans to nil.
func (f *InlineForeignKeyField) Clean(value any) (any, error) {
	if isEmpty(value) {
		if f.pkField {
			return nil, nil
		}
		return f.parent, nil
	}
	orig, ok := f.parentKey()
	if !ok {
		orig = "None"
	}
	if pyString(value) != orig {
		return nil, f.Error("invalid_choice")
	}
	return f.parent, nil
}

// HasChanged returns false: the parent of the form never changes.
func (f *InlineForeignKeyField) HasChanged(_, _ any) bool { return false }

// InlineFormSet is a model formset of the rows of T that point at a parent
// row of P through a foreign key, Django's inlineformset_factory and
// BaseInlineFormSet. The initial forms edit the rows of the parent, and the
// rows the extra forms add point at it:
//
//	fs := forms.NewInlineFormSet[Author, Book](db, "", forms.WithFields("title"))
//	bound := fs.WithInstance(author).Bind(r.PostForm)
//	if bound.IsValid() {
//		books, err := bound.Save(r.Context())
//	}
//
// The forms carry the foreign key in a hidden InlineForeignKeyField instead
// of a choice of parents. The defaults differ from a model formset as in
// Django: three extra forms, CanDelete, a MaxNum of 1 for a unique foreign
// key, and the reverse accessor name of the foreign key ("book_set") as the
// prefix.
type InlineFormSet[P, T any] struct {
	*ModelFormSet[T]
	// SaveAsNew makes every form add a row, for a parent that is saved as a
	// new row ("save as new" in the admin), Django's save_as_new. The forms
	// drop the primary keys and foreign keys they were rendered with.
	SaveAsNew bool
}

// DynamicInlineFormSet is an inline formset for models known only at run
// time, InlineFormSet for code without the Go types of the models. The
// parent is a pointer to an instance of the parent model, held as any.
type DynamicInlineFormSet struct {
	*DynamicModelFormSet
	// SaveAsNew makes every form add a row; see InlineFormSet.SaveAsNew.
	SaveAsNew bool
}

// NewInlineFormSet returns an unbound inline formset of T for a new parent
// of P, built with opts as NewModelForm builds one form. fkName names the
// foreign key of T to P, Django's fk_name; "" finds the only one. A foreign
// key that is missing, ambiguous or not to P makes the formset fail (Err)
// with Django's message.
func NewInlineFormSet[P, T any](db *orm.DB, fkName string, opts ...ModelFormOption) *InlineFormSet[P, T] {
	s := &InlineFormSet[P, T]{ModelFormSet: NewModelFormSet[T](db, opts...)}
	parentModel, ok := db.Registry().ModelOf(new(P))
	if !ok {
		s.Extra, s.CanDelete = 3, true
		s.fail(fmt.Errorf("forms: %T is not a registered model", *new(P)))
		return s
	}
	s.setupInline(parentModel, fkName, &s.SaveAsNew)
	return s
}

// NewDynamicInlineFormSet returns an unbound inline formset of the rows of
// model for a new parent of the model parent, NewInlineFormSet for models
// known only at run time.
func NewDynamicInlineFormSet(db *orm.DB, parent, model *orm.Model, fkName string, opts ...ModelFormOption) *DynamicInlineFormSet {
	s := &DynamicInlineFormSet{DynamicModelFormSet: NewDynamicModelFormSet(db, model, opts...)}
	if parent == nil {
		s.Extra, s.CanDelete = 3, true
		s.fail(errors.New("forms: NewDynamicInlineFormSet needs a parent model"))
		return s
	}
	s.setupInline(parent, fkName, &s.SaveAsNew)
	return s
}

// setupInline makes the formset the inline formset of its rows that point at
// a new parent of parentModel, with the defaults of an inline formset.
func (s *DynamicModelFormSet) setupInline(parentModel *orm.Model, fkName string, saveAsNew *bool) {
	s.Extra, s.CanDelete = 3, true
	if s.model == nil {
		return
	}
	fk, err := inlineForeignKey(parentModel, s.model, fkName)
	if err != nil {
		s.fail(err)
		return
	}
	if fk.Unique || fk.Rel.Kind == orm.RelO2O {
		s.MaxNum = 1
	}
	s.Prefix = accessorName(s.model, fk)
	s.inline = &inlineSpec{
		fk: fk, parentModel: parentModel, parent: newInstance(parentModel),
		ownParent: true, saveAsNew: saveAsNew,
	}
}

// newInstance returns a pointer to a new instance of m.
func newInstance(m *orm.Model) any { return reflect.New(m.GoType()).Interface() }

// withParent returns a copy of the inline formset for the rows of parent, a
// new parent for nil or a nil pointer. A parent that is not a pointer to an
// instance of the parent model makes the copy fail (Err).
func (s *DynamicModelFormSet) withParent(parent any, saveAsNew *bool) *DynamicModelFormSet {
	c := s.derive(s.clone())
	if c.inline == nil {
		return c
	}
	own := parent == nil
	if !own {
		v := reflect.ValueOf(parent)
		want := reflect.PointerTo(c.inline.parentModel.GoType())
		if v.Type() != want {
			c.fail(fmt.Errorf("forms: the parent of a %s formset must be a %s, not %T",
				c.model.Name(), want, parent))
			return c
		}
		own = v.IsNil()
	}
	if own {
		parent = newInstance(c.inline.parentModel)
	}
	c.inline.parent = parent
	c.inline.ownParent = own
	c.inline.saveAsNew = saveAsNew
	return c
}

// bindInline returns a copy of the inline formset bound to data and to the
// uploaded files, Django's BaseInlineFormSet.__init__ with data.
func (s *DynamicModelFormSet) bindInline(data url.Values, uploaded files.UploadedFiles, saveAsNew *bool) *DynamicModelFormSet {
	c := s.bindFiles(data, uploaded)
	if c.inline == nil {
		return c
	}
	c.inline.saveAsNew = saveAsNew
	if c.inline.ownParent {
		c.inline.parent = newInstance(c.inline.parentModel)
	}
	if len(data) > 0 {
		if err := c.inline.setParentKeyDefault(c.context()); err != nil {
			c.fail(err)
		}
	}
	return c
}

// inlineFK returns the foreign key of an inline formset, nil when the
// formset failed to find it.
func (s *DynamicModelFormSet) inlineFK() *orm.Field {
	if s.inline == nil {
		return nil
	}
	return s.inline.fk
}

// inlineForeignKey returns the foreign key of model to parent, Django's
// _get_foreign_key. A key to a proxy model counts for the model the proxy
// stands for and its other proxies, a key to the concrete model counts
// for its proxies, and a key to an ancestor of parent under multi-table
// inheritance counts for parent.
//
// An fk_name that points at parent itself is valid for a proxy of a proxy
// too, where Django raises: Django compares the proxy_for_model of such a
// key with the parents of parent only.
func inlineForeignKey(parent, model *orm.Model, fkName string) (*orm.Field, error) {
	// parents is Django's (*parent_model._meta.all_parents, parent_model).
	parents := []*orm.Model{parent}
	if parent.Proxy() {
		parents = append(parents, parent.ConcreteModel())
	}
	parents = append(parents, parent.Parents()...)
	toParent := func(f *orm.Field) bool {
		if f.Rel == nil || (f.Rel.Kind != orm.RelFK && f.Rel.Kind != orm.RelO2O) {
			return false
		}
		target := f.Rel.Target
		return slices.Contains(parents, target) ||
			(target.Proxy() && slices.Contains(parents, target.ProxyFor()))
	}
	if fkName != "" {
		f, ok := model.FieldByAttr(fkName)
		if !ok {
			return nil, fmt.Errorf("forms: '%s' has no field named '%s'.", model.Label(), fkName) //nolint:revive,staticcheck // Django's message
		}
		if !toParent(f) {
			return nil, fmt.Errorf("forms: fk_name '%s' is not a ForeignKey to '%s'.", fkName, parent.Label()) //nolint:revive,staticcheck // Django's message
		}
		return f, nil
	}
	var found []*orm.Field
	for _, f := range model.Fields() {
		if toParent(f) {
			found = append(found, f)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return nil, fmt.Errorf("forms: '%s' has no ForeignKey to '%s'.", model.Label(), parent.Label()) //nolint:revive,staticcheck // Django's message
	}
	return nil, fmt.Errorf("forms: '%s' has more than one ForeignKey to '%s'. You must specify a 'fk_name' attribute.", //nolint:revive,staticcheck // Django's message
		model.Label(), parent.Label())
}

// accessorName returns the name of the reverse accessor of fk without "+",
// Django's get_default_prefix of an inline formset.
func accessorName(model *orm.Model, fk *orm.Field) string {
	name := fk.Rel.RelatedName
	if name == "" {
		name = strings.ToLower(model.Name())
		if fk.Rel.Kind != orm.RelO2O {
			name += "_set"
		}
	}
	return strings.ReplaceAll(name, "+", "")
}

// WithInstance returns a copy of the formset for the rows of parent,
// Django's instance argument. Without it, or with nil, the parent is a new,
// unsaved row and the formset has no initial forms.
func (s *InlineFormSet[P, T]) WithInstance(parent *P) *InlineFormSet[P, T] {
	var p any
	if parent != nil {
		p = parent
	}
	c := *s
	c.ModelFormSet = s.wrap(s.withParent(p, &c.SaveAsNew))
	return &c
}

// Bind returns a copy of the formset bound to data. The receiver stays
// unbound.
func (s *InlineFormSet[P, T]) Bind(data url.Values) *InlineFormSet[P, T] {
	return s.BindFiles(data, nil)
}

// BindFiles returns a copy of the formset bound to data and to the uploaded
// files. The receiver stays unbound.
func (s *InlineFormSet[P, T]) BindFiles(data url.Values, uploaded files.UploadedFiles) *InlineFormSet[P, T] {
	c := *s
	c.ModelFormSet = s.wrap(s.bindInline(data, uploaded, &c.SaveAsNew))
	return &c
}

// Instance returns the parent of the rows.
func (s *InlineFormSet[P, T]) Instance() *P {
	if s.inline == nil {
		return nil
	}
	parent, _ := s.inline.parent.(*P)
	return parent
}

// FK returns the foreign key of T to P, nil when the formset failed to find
// it.
func (s *InlineFormSet[P, T]) FK() *orm.Field { return s.inlineFK() }

// WithInstance returns a copy of the formset for the rows of parent, a
// pointer to an instance of the parent model; see InlineFormSet.WithInstance.
func (s *DynamicInlineFormSet) WithInstance(parent any) *DynamicInlineFormSet {
	c := *s
	c.DynamicModelFormSet = s.withParent(parent, &c.SaveAsNew)
	return &c
}

// Bind returns a copy of the formset bound to data. The receiver stays
// unbound.
func (s *DynamicInlineFormSet) Bind(data url.Values) *DynamicInlineFormSet {
	return s.BindFiles(data, nil)
}

// BindFiles returns a copy of the formset bound to data and to the uploaded
// files. The receiver stays unbound.
func (s *DynamicInlineFormSet) BindFiles(data url.Values, uploaded files.UploadedFiles) *DynamicInlineFormSet {
	c := *s
	c.DynamicModelFormSet = s.bindInline(data, uploaded, &c.SaveAsNew)
	return &c
}

// Instance returns the parent of the rows, a pointer to an instance of the
// parent model.
func (s *DynamicInlineFormSet) Instance() any {
	if s.inline == nil {
		return nil
	}
	return s.inline.parent
}

// FK returns the foreign key of the rows to the parent, nil when the formset
// failed to find it.
func (s *DynamicInlineFormSet) FK() *orm.Field { return s.inlineFK() }
