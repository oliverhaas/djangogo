package orm_test

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// gfFoo stands for Django's model_fields Foo, the target of the foreign
// key of the generated models.
type gfFoo struct {
	ID int64
	A  string      `orm:"max_length=10"`
	D  orm.Decimal `orm:"max_digits=5;decimal_places=2"`
}

// gfModel is Django's GeneratedModel: Field is the stored sum of A and B.
// Field is a smallint, whose range on PostgreSQL lets
// TestGeneratedFieldOutputFieldLookups look beyond its bounds.
type gfModel struct {
	orm.RelCache
	ID    int64
	A     int
	B     int
	Field int16         `orm:"generated=stored"`
	Fk    orm.FK[gfFoo] `orm:"null;blank;on_delete=cascade"`
}

// Meta gives Field its expression.
func (gfModel) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Field": orm.F("a").Add(orm.F("b"))}}
}

// gfModelVirtual is Django's GeneratedModelVirtual, gfModel with a virtual
// column.
type gfModelVirtual struct {
	orm.RelCache
	ID    int64
	A     int
	B     int
	Field int16         `orm:"generated=virtual"`
	Fk    orm.FK[gfFoo] `orm:"null;blank;on_delete=cascade"`
}

// Meta gives Field its expression.
func (gfModelVirtual) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Field": orm.F("a").Add(orm.F("b"))}}
}

// gfSum is the surface of gfModel and gfModelVirtual that the ports of
// Django's GeneratedFieldTestMixin use.
type gfSum interface {
	ab() (*int, *int)
	total() int
	fk() *orm.FK[gfFoo]
	key() *int64
}

func (m *gfModel) ab() (*int, *int)          { return &m.A, &m.B }
func (m *gfModel) total() int                { return int(m.Field) }
func (m *gfModel) fk() *orm.FK[gfFoo]        { return &m.Fk }
func (m *gfModel) key() *int64               { return &m.ID }
func (m *gfModelVirtual) ab() (*int, *int)   { return &m.A, &m.B }
func (m *gfModelVirtual) total() int         { return int(m.Field) }
func (m *gfModelVirtual) fk() *orm.FK[gfFoo] { return &m.Fk }
func (m *gfModelVirtual) key() *int64        { return &m.ID }

// gfNew returns a new object of T with the values a and b.
func gfNew[T any, P interface {
	*T
	gfSum
}](a, b int) *T {
	obj := new(T)
	pa, pb := P(obj).ab()
	*pa, *pb = a, b
	return obj
}

// gfNull is Django's GeneratedModelNull: LowerName is the stored lower case
// of Name, NULL with it.
type gfNull struct {
	ID        int64
	Name      *string `orm:"max_length=10"`
	LowerName *string `orm:"max_length=10;null;generated=stored"`
}

// Meta gives LowerName its expression.
func (gfNull) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"LowerName": orm.Lower("name")}}
}

// gfNullVirtual is Django's GeneratedModelNullVirtual.
type gfNullVirtual struct {
	ID        int64
	Name      *string `orm:"max_length=10"`
	LowerName *string `orm:"max_length=10;null;generated=virtual"`
}

// Meta gives LowerName its expression.
func (gfNullVirtual) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"LowerName": orm.Lower("name")}}
}

// gfParams is Django's GeneratedModelParams: the expression is a literal.
type gfParams struct {
	ID    int64
	Field string `orm:"max_length=10;generated=stored"`
}

// Meta gives Field its expression.
func (gfParams) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Field": orm.Value("Constant")}}
}

// gfParamsVirtual is Django's GeneratedModelParamsVirtual.
type gfParamsVirtual struct {
	ID    int64
	Field string `orm:"max_length=10;generated=virtual"`
}

// Meta gives Field its expression.
func (gfParamsVirtual) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Field": orm.Value("Constant")}}
}

// gfSquareMeta returns the Meta of the models of Django's
// GeneratedModelBase and GeneratedModelVirtualBase with the constraint c.
func gfSquareMeta(c orm.Constraint) orm.Meta {
	return orm.Meta{
		Generated:   map[string]orm.Expr{"ASquared": orm.F("a").Mul(orm.F("a"))},
		Constraints: []orm.Constraint{c},
	}
}

// gfCheck is Django's GeneratedModelCheckConstraint.
type gfCheck struct {
	ID       int64
	A        int
	ASquared int `orm:"generated=stored"`
}

// Meta declares the check constraint.
func (gfCheck) Meta() orm.Meta {
	return gfSquareMeta(orm.CheckConstraint{Condition: orm.Q("a__gt", 0), Name: "Generated model check constraint a > 0"})
}

// gfCheckVirtual is Django's GeneratedModelCheckConstraintVirtual.
type gfCheckVirtual struct {
	ID       int64
	A        int
	ASquared int `orm:"generated=virtual"`
}

// Meta declares the check constraint.
func (gfCheckVirtual) Meta() orm.Meta {
	return gfSquareMeta(orm.CheckConstraint{Condition: orm.Q("a__gt", 0), Name: "Generated model check constraint virtual a > 0"})
}

// gfUnique is Django's GeneratedModelUniqueConstraint.
type gfUnique struct {
	ID       int64
	A        int
	ASquared int `orm:"generated=stored"`
}

// Meta declares the unique constraint.
func (gfUnique) Meta() orm.Meta {
	return gfSquareMeta(orm.UniqueConstraint{Expressions: []orm.Expr{orm.F("a")}, Name: "Generated model unique constraint a"})
}

// gfUniqueVirtual is Django's GeneratedModelUniqueConstraintVirtual.
type gfUniqueVirtual struct {
	ID       int64
	A        int
	ASquared int `orm:"generated=virtual"`
}

// Meta declares the unique constraint.
func (gfUniqueVirtual) Meta() orm.Meta {
	return gfSquareMeta(orm.UniqueConstraint{Expressions: []orm.Expr{orm.F("a")}, Name: "Generated model unique constraint virtual a"})
}

// gfLowerMeta is the Meta of Django's GeneratedModelOutputFieldDbCollation
// and its virtual variant.
func gfLowerMeta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"LowerName": orm.Lower("name")}}
}

// gfCollationSQLite is Django's GeneratedModelOutputFieldDbCollation with
// the test collation of SQLite.
type gfCollationSQLite struct {
	ID        int64
	Name      string `orm:"max_length=10"`
	LowerName string `orm:"max_length=11;db_collation=nocase;generated=stored"`
}

// Meta gives LowerName its expression.
func (gfCollationSQLite) Meta() orm.Meta { return gfLowerMeta() }

// gfCollationPostgres is Django's GeneratedModelOutputFieldDbCollation with
// the test collation of PostgreSQL.
type gfCollationPostgres struct {
	ID        int64
	Name      string `orm:"max_length=10"`
	LowerName string `orm:"max_length=11;db_collation=sv-x-icu;generated=stored"`
}

// Meta gives LowerName its expression.
func (gfCollationPostgres) Meta() orm.Meta { return gfLowerMeta() }

// gfCollationVirtual is Django's GeneratedModelOutputFieldDbCollationVirtual
// with the test collation of SQLite.
type gfCollationVirtual struct {
	ID        int64
	Name      string `orm:"max_length=10"`
	LowerName string `orm:"max_length=11;db_collation=nocase;generated=virtual"`
}

// Meta gives LowerName its expression.
func (gfCollationVirtual) Meta() orm.Meta { return gfLowerMeta() }

// gfConverters is Django's GeneratedModelFieldWithConverters.
type gfConverters struct {
	ID        int64
	Field     orm.UUID
	FieldCopy orm.UUID `orm:"generated=stored"`
}

// Meta gives FieldCopy its expression.
func (gfConverters) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"FieldCopy": orm.F("field")}}
}

// gfNonAutoPK is Django's GeneratedModelNonAutoPk.
type gfNonAutoPK struct {
	ID int64 `orm:"pk;type=int"`
	A  int
	B  int `orm:"generated=stored"`
}

// Meta gives B its expression.
func (gfNonAutoPK) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"B": orm.F("a")}}
}

// gfStoredModels returns the models of Django's StoredGeneratedFieldTests.
func gfStoredModels() []any {
	return []any{&gfFoo{}, &gfModel{}, &gfNull{}, &gfParams{}, &gfCheck{}, &gfUnique{}, &gfConverters{}, &gfNonAutoPK{}}
}

// gfVirtualModels returns the models of Django's VirtualGeneratedFieldTests.
func gfVirtualModels() []any {
	return []any{&gfFoo{}, &gfModelVirtual{}, &gfNullVirtual{}, &gfParamsVirtual{}, &gfCheckVirtual{}, &gfUniqueVirtual{}, &gfCollationVirtual{}}
}

// gfEach runs fn as Django runs a test of GeneratedFieldTestMixin: with the
// stored models on each database (StoredGeneratedFieldTests) and with the
// virtual ones on SQLite (VirtualGeneratedFieldTests). PostgreSQL does not
// support virtual generated columns, Django's
// supports_virtual_generated_columns.
func gfEach(t *testing.T, fn func(t *testing.T, db *orm.DB, stored bool)) {
	t.Helper()
	t.Run("stored", func(t *testing.T) {
		djangotest.EachDB(t, gfStoredModels(), func(t *testing.T, db *orm.DB) { fn(t, db, true) })
	})
	t.Run("virtual", func(t *testing.T) {
		t.Run("sqlite", func(t *testing.T) { fn(t, djangotest.NewDB(t, gfVirtualModels()...), false) })
		t.Run("postgres", func(t *testing.T) {
			t.Skip("PostgreSQL does not support virtual generated columns.")
		})
	})
}

// gfAssertRegisterError checks that registering model fails with an error
// that contains want.
func gfAssertRegisterError(t *testing.T, want string, model any) {
	t.Helper()
	_, err := orm.NewRegistry().RegisterApp("model_fields", model)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("RegisterApp(%T) = %v, want an error that contains %q", model, err, want)
	}
}

// gfEditable has an editable generated field.
type gfEditable struct {
	ID    int64
	Name  string `orm:"max_length=255"`
	Lower string `orm:"max_length=255;editable=true;generated=virtual"`
}

// Meta gives Lower its expression.
func (gfEditable) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Lower": orm.Lower("name")}}
}

// Ported from Django: tests/model_fields/test_generatedfield.py::BaseGeneratedFieldTests.test_editable_unsupported
func TestGeneratedFieldEditableUnsupported(t *testing.T) {
	gfAssertRegisterError(t, "GeneratedField cannot be editable.", &gfEditable{})
}

// gfBare is Django's BareModel with a generated field whose expression names
// a field that does not exist.
type gfBare struct {
	ID   int64
	Name int `orm:"generated=stored"`
}

// Meta gives Name its expression.
func (gfBare) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Name": orm.Lower("nonexistent")}}
}

// Ported from Django: tests/model_fields/test_generatedfield.py::BaseGeneratedFieldTests.test_contribute_to_class
//
// Go: the registration of a model does not resolve the expression, as
// Django adds the field before the apps are loaded; creating the table
// reports the unknown field.
func TestGeneratedFieldContributeToClass(t *testing.T) {
	m, err := orm.NewRegistry().RegisterApp("model_fields", &gfBare{})
	if err != nil {
		t.Fatalf("RegisterApp: %v", err)
	}
	f, ok := m.FieldByAttr("name")
	if !ok || f.Generated == nil {
		t.Fatalf("field name = %+v, want a generated field", f)
	}
}

// No Go counterpart: tests/model_fields/test_generatedfield.py::BaseGeneratedFieldTests.test_blank_unsupported
//
// Go: no tag unsets blank; a generated field is always blank.

// gfDefault has a generated field with a default.
type gfDefault struct {
	ID    int64
	Name  string `orm:"max_length=255"`
	Lower string `orm:"max_length=255;default=;generated=virtual"`
}

// Meta gives Lower its expression.
func (gfDefault) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Lower": orm.Lower("name")}}
}

// gfDefaultFunc has a generated field with a default function.
type gfDefaultFunc struct {
	ID    int64
	Name  string `orm:"max_length=255"`
	Lower string `orm:"max_length=255;generated=virtual"`
}

// Meta gives Lower its expression and a default function.
func (gfDefaultFunc) Meta() orm.Meta {
	return orm.Meta{
		Generated:   map[string]orm.Expr{"Lower": orm.Lower("name")},
		DefaultFunc: map[string]orm.ValueFunc{"Lower": func(context.Context) (any, error) { return "", nil }},
	}
}

// Ported from Django: tests/model_fields/test_generatedfield.py::BaseGeneratedFieldTests.test_default_unsupported
func TestGeneratedFieldDefaultUnsupported(t *testing.T) {
	gfAssertRegisterError(t, "GeneratedField cannot have a default.", &gfDefault{})
	gfAssertRegisterError(t, "GeneratedField cannot have a default.", &gfDefaultFunc{})
}

// gfDBDefault has a generated field with a database default.
type gfDBDefault struct {
	ID    int64
	Name  string `orm:"max_length=255"`
	Lower string `orm:"max_length=255;db_default=;generated=virtual"`
}

// Meta gives Lower its expression.
func (gfDBDefault) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Lower": orm.Lower("name")}}
}

// gfMetaDBDefault has a generated field with a Meta.DBDefault.
type gfMetaDBDefault struct {
	ID    int64
	Name  string `orm:"max_length=255"`
	Lower string `orm:"max_length=255;generated=virtual"`
}

// Meta gives Lower its expression and a database default.
func (gfMetaDBDefault) Meta() orm.Meta {
	return orm.Meta{
		Generated: map[string]orm.Expr{"Lower": orm.Lower("name")},
		DBDefault: map[string]orm.Expr{"Lower": orm.Value("")},
	}
}

// Ported from Django: tests/model_fields/test_generatedfield.py::BaseGeneratedFieldTests.test_database_default_unsupported
func TestGeneratedFieldDatabaseDefaultUnsupported(t *testing.T) {
	gfAssertRegisterError(t, "GeneratedField cannot have a database default.", &gfDBDefault{})
	gfAssertRegisterError(t, "GeneratedField cannot have a database default.", &gfMetaDBDefault{})
}

// gfNoPersist has a generated expression but no generated= tag.
type gfNoPersist struct {
	ID    int64
	Name  string `orm:"max_length=255"`
	Lower string `orm:"max_length=255"`
}

// Meta gives Lower its expression.
func (gfNoPersist) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Lower": orm.Lower("name")}}
}

// gfBadPersist has a generated= tag that is neither stored nor virtual.
type gfBadPersist struct {
	ID    int64
	Name  string `orm:"max_length=255"`
	Lower string `orm:"max_length=255;generated=maybe"`
}

// Meta gives Lower its expression.
func (gfBadPersist) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Lower": orm.Lower("name")}}
}

// gfNoExpression has a generated= tag but no expression.
type gfNoExpression struct {
	ID    int64
	Lower string `orm:"max_length=255;generated=stored"`
}

// Ported from Django: tests/model_fields/test_generatedfield.py::BaseGeneratedFieldTests.test_db_persist_required
//
// Go: the tag generated=stored or generated=virtual is Django's db_persist
// True or False. A field in Meta.Generated without the tag, or the tag
// without an expression, is refused as Django raises a TypeError for the
// missing argument.
func TestGeneratedFieldDBPersistRequired(t *testing.T) {
	gfAssertRegisterError(t, `Meta.Generated names field "Lower", which has no tag generated=stored or generated=virtual`, &gfNoPersist{})
	gfAssertRegisterError(t, "GeneratedField.db_persist must be True or False.", &gfBadPersist{})
	gfAssertRegisterError(t, `field "Lower" is tagged generated= but Meta.Generated gives it no expression`, &gfNoExpression{})
}

// No Go counterpart: tests/model_fields/test_generatedfield.py::BaseGeneratedFieldTests.test_get_col
// No Go counterpart: tests/model_fields/test_generatedfield.py::BaseGeneratedFieldTests.test_cached_col
//
// Go: the struct field is the output field of the generated column; a
// query has no Col objects that could carry another one.

// No Go counterpart: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_unsaved_error
// No Go counterpart: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_unsaved_error
// No Go counterpart: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_unsaved_error
//
// Go: a struct field holds its zero value before the save; no deferred
// attribute raises.

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_full_clean
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_full_clean
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_full_clean
func TestGeneratedFieldFullClean(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		if stored {
			gfFullClean[gfModel](t, db)
		} else {
			gfFullClean[gfModelVirtual](t, db)
		}
	})
}

// gfFullClean is test_full_clean with the model T.
func gfFullClean[T any, P interface {
	*T
	gfSum
}](t *testing.T, db *orm.DB) {
	ctx := context.Background()
	m := gfNew[T, P](1, 2)
	// FullClean ignores generated fields.
	if err := orm.FullClean(ctx, db, m); err != nil {
		t.Fatalf("FullClean: %v", err)
	}
	if err := orm.Query[T](db).Save(ctx, m); err != nil {
		t.Fatalf("Save: %v", err)
	}
	djangotest.AssertNumQueries(t, db, 0, func() { djangotest.AssertEqual(t, P(m).total(), 3) })
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_full_clean_with_check_constraint
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_full_clean_with_check_constraint
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_full_clean_with_check_constraint
func TestGeneratedFieldFullCleanWithCheckConstraint(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		ctx := context.Background()
		if stored {
			m := &gfCheck{A: 2}
			djangotest.AssertEqual(t, orm.FullClean(ctx, db, m), nil)
			create(t, db, m)
			djangotest.AssertEqual(t, m.ASquared, 4)
			assertMessageDict(t, orm.FullClean(ctx, db, &gfCheck{A: -1}), map[string][]string{
				orm.NonFieldErrors: {"Constraint “Generated model check constraint a > 0” is violated."},
			})
			return
		}
		m := &gfCheckVirtual{A: 2}
		djangotest.AssertEqual(t, orm.FullClean(ctx, db, m), nil)
		create(t, db, m)
		djangotest.AssertEqual(t, m.ASquared, 4)
		assertMessageDict(t, orm.FullClean(ctx, db, &gfCheckVirtual{A: -1}), map[string][]string{
			orm.NonFieldErrors: {"Constraint “Generated model check constraint virtual a > 0” is violated."},
		})
	})
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_full_clean_with_unique_constraint_expression
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_full_clean_with_unique_constraint_expression
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_full_clean_with_unique_constraint_expression
func TestGeneratedFieldFullCleanWithUniqueConstraintExpression(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		ctx := context.Background()
		if stored {
			m := &gfUnique{A: 2}
			djangotest.AssertEqual(t, orm.FullClean(ctx, db, m), nil)
			create(t, db, m)
			djangotest.AssertEqual(t, m.ASquared, 4)
			assertMessageDict(t, orm.FullClean(ctx, db, &gfUnique{A: 2}), map[string][]string{
				orm.NonFieldErrors: {"Constraint “Generated model unique constraint a” is violated."},
			})
			return
		}
		m := &gfUniqueVirtual{A: 2}
		djangotest.AssertEqual(t, orm.FullClean(ctx, db, m), nil)
		create(t, db, m)
		djangotest.AssertEqual(t, m.ASquared, 4)
		assertMessageDict(t, orm.FullClean(ctx, db, &gfUniqueVirtual{A: 2}), map[string][]string{
			orm.NonFieldErrors: {"Constraint “Generated model unique constraint virtual a” is violated."},
		})
	})
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_create
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_create
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_create
func TestGeneratedFieldCreate(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		if stored {
			gfCreate[gfModel](t, db)
		} else {
			gfCreate[gfModelVirtual](t, db)
		}
	})
}

// gfCreate is test_create with the model T.
func gfCreate[T any, P interface {
	*T
	gfSum
}](t *testing.T, db *orm.DB) {
	m := create(t, db, gfNew[T, P](1, 2))
	djangotest.AssertNumQueries(t, db, 0, func() { djangotest.AssertEqual(t, P(m).total(), 3) })
}

// No Go counterpart: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_non_nullable_create
// No Go counterpart: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_non_nullable_create
// No Go counterpart: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_non_nullable_create
//
// Go: an int field holds 0, not NULL, so an object without values inserts.

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_save
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_save
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_save
func TestGeneratedFieldSave(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		if stored {
			gfSave[gfModel](t, db)
		} else {
			gfSave[gfModelVirtual](t, db)
		}
	})
}

// gfSave is test_save with the model T.
func gfSave[T any, P interface {
	*T
	gfSum
}](t *testing.T, db *orm.DB) {
	ctx := context.Background()
	qs := orm.Query[T](db)
	// Insert.
	m := gfNew[T, P](2, 4)
	djangotest.AssertEqual(t, qs.Save(ctx, m), nil)
	djangotest.AssertEqual(t, P(m).total(), 6)
	// Update.
	a, _ := P(m).ab()
	*a = 4
	djangotest.AssertEqual(t, qs.Save(ctx, m), nil)
	djangotest.AssertEqual(t, P(m).total(), 8)
	// Update non-dependent field.
	if _, err := orm.Query[T](db).Filter("pk", *P(m).key()).Update(ctx, "a", 6); err != nil {
		t.Fatalf("Update: %v", err)
	}
	djangotest.AssertEqual(t, qs.Save(ctx, m, orm.UpdateFields("fk")), nil)
	djangotest.AssertEqual(t, P(m).total(), 8)
	// Update dependent field without persisting local changes.
	djangotest.AssertEqual(t, qs.Save(ctx, m, orm.UpdateFields("b")), nil)
	djangotest.AssertEqual(t, P(m).total(), 10)
	// Update dependent field while persisting local changes.
	*a = 8
	djangotest.AssertEqual(t, qs.Save(ctx, m, orm.UpdateFields("a")), nil)
	djangotest.AssertEqual(t, P(m).total(), 12)
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_save_model_with_pk
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_save_model_with_pk
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_save_model_with_pk
func TestGeneratedFieldSaveModelWithPK(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		if stored {
			gfSaveWithPK[gfModel](t, db)
		} else {
			gfSaveWithPK[gfModelVirtual](t, db)
		}
	})
}

// gfSaveWithPK is test_save_model_with_pk with the model T.
func gfSaveWithPK[T any, P interface {
	*T
	gfSum
}](t *testing.T, db *orm.DB) {
	m := gfNew[T, P](1, 2)
	*P(m).key() = 1
	djangotest.AssertEqual(t, orm.Query[T](db).Save(context.Background(), m), nil)
	djangotest.AssertEqual(t, P(m).total(), 3)
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_save_model_with_foreign_key
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_save_model_with_foreign_key
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_save_model_with_foreign_key
func TestGeneratedFieldSaveModelWithForeignKey(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		if stored {
			gfSaveWithFK[gfModel](t, db)
		} else {
			gfSaveWithFK[gfModelVirtual](t, db)
		}
	})
}

// gfSaveWithFK is test_save_model_with_foreign_key with the model T.
func gfSaveWithFK[T any, P interface {
	*T
	gfSum
}](t *testing.T, db *orm.DB) {
	foo := create(t, db, &gfFoo{A: "abc", D: orm.MustDecimal("12.34")})
	m := gfNew[T, P](1, 2)
	*P(m).fk() = fkOf(foo)
	djangotest.AssertEqual(t, orm.Query[T](db).Save(context.Background(), m), nil)
	djangotest.AssertEqual(t, P(m).total(), 3)
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_generated_fields_can_be_deferred
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_generated_fields_can_be_deferred
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_generated_fields_can_be_deferred
func TestGeneratedFieldCanBeDeferred(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		if stored {
			gfDeferred[gfModel](t, db)
		} else {
			gfDeferred[gfModelVirtual](t, db)
		}
	})
}

// gfDeferred is test_generated_fields_can_be_deferred with the model T.
func gfDeferred[T any, P interface {
	*T
	gfSum
}](t *testing.T, db *orm.DB) {
	foo := create(t, db, &gfFoo{A: "abc", D: orm.MustDecimal("12.34")})
	m := gfNew[T, P](1, 2)
	*P(m).fk() = fkOf(foo)
	create(t, db, m)
	got := mustGet(t, orm.Query[T](db).Defer("field"), "id", *P(m).key())
	djangotest.AssertEqual(t, orm.DeferredFields(&got), []string{"field"})
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_update
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_update
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_update
func TestGeneratedFieldUpdate(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		if stored {
			gfUpdate[gfModel](t, db)
		} else {
			gfUpdate[gfModelVirtual](t, db)
		}
	})
}

// gfUpdate is test_update with the model T.
func gfUpdate[T any, P interface {
	*T
	gfSum
}](t *testing.T, db *orm.DB) {
	m := create(t, db, gfNew[T, P](1, 2))
	if _, err := orm.Query[T](db).Update(context.Background(), "b", 3); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got := mustGet(t, orm.Query[T](db), "pk", *P(m).key())
	djangotest.AssertEqual(t, P(&got).total(), 4)
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_bulk_create
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_bulk_create
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_bulk_create
func TestGeneratedFieldBulkCreate(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		if stored {
			gfBulkCreate[gfModel](t, db)
		} else {
			gfBulkCreate[gfModelVirtual](t, db)
		}
	})
}

// gfBulkCreate is test_bulk_create with the model T.
func gfBulkCreate[T any, P interface {
	*T
	gfSum
}](t *testing.T, db *orm.DB) {
	m := gfNew[T, P](3, 4)
	if err := orm.Query[T](db).BulkCreate(context.Background(), []*T{m}); err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}
	djangotest.AssertEqual(t, P(m).total(), 7)
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_bulk_update
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_bulk_update
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_bulk_update
func TestGeneratedFieldBulkUpdate(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		if stored {
			gfBulkUpdate[gfModel](t, db)
		} else {
			gfBulkUpdate[gfModelVirtual](t, db)
		}
	})
}

// gfBulkUpdate is test_bulk_update with the model T.
func gfBulkUpdate[T any, P interface {
	*T
	gfSum
}](t *testing.T, db *orm.DB) {
	m := create(t, db, gfNew[T, P](1, 2))
	a, _ := P(m).ab()
	*a = 3
	if _, err := orm.Query[T](db).BulkUpdate(context.Background(), []*T{m}, []string{"a"}); err != nil {
		t.Fatalf("BulkUpdate: %v", err)
	}
	got := mustGet(t, orm.Query[T](db), "pk", *P(m).key())
	djangotest.AssertEqual(t, P(&got).total(), 5)
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_output_field_lookups
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_output_field_lookups
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_output_field_lookups
//
// Go: Django's output field is an IntegerField; the Go field is a smallint.
// No Go value lies beyond the int64 range of an SQLite column, so SQLite
// skips the test, as Django does for a backend without the bounds.
func TestGeneratedFieldOutputFieldLookups(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		if stored {
			gfOutputFieldLookups[gfModel](t, db)
		} else {
			gfOutputFieldLookups[gfModelVirtual](t, db)
		}
	})
}

// gfOutputFieldLookups is test_output_field_lookups with the model T.
func gfOutputFieldLookups[T any, P interface {
	*T
	gfSum
}](t *testing.T, db *orm.DB) {
	ctx := context.Background()
	f, ok := modelOf(t, db, new(T)).FieldByAttr("field")
	if !ok {
		t.Fatal("no field field")
	}
	minVal, maxVal, _ := orm.IntegerFieldRange(db.Dialect(), f)
	if minVal == math.MinInt64 {
		t.Skip("Backend doesn't define an integer min value.")
	}
	if maxVal == math.MaxInt64 {
		t.Skip("Backend doesn't define an integer max value.")
	}
	qs := orm.Query[T](db)
	for _, lookup := range []string{"field", "field__lt", "field__lte"} {
		djangotest.AssertNumQueries(t, db, 0, func() {
			_, err := qs.Get(ctx, lookup, minVal-1)
			djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)
		})
	}
	for _, lookup := range []string{"field", "field__gt", "field__gte"} {
		djangotest.AssertNumQueries(t, db, 0, func() {
			_, err := qs.Get(ctx, lookup, maxVal+1)
			djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)
		})
	}
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_output_field_db_collation
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_output_field_db_collation
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_output_field_db_collation
//
// Go: Django compares db_parameters with the collation and the type of the
// output field; the Go test compares the field and the collation of the
// column.
func TestGeneratedFieldOutputFieldDBCollation(t *testing.T) {
	t.Run("stored", func(t *testing.T) {
		t.Run("sqlite", func(t *testing.T) {
			gfOutputFieldDBCollation(t, djangotest.NewDB(t, &gfCollationSQLite{}), &gfCollationSQLite{Name: "NAME"})
		})
		t.Run("postgres", func(t *testing.T) {
			gfOutputFieldDBCollation(t, djangotest.NewPostgresDB(t, &gfCollationPostgres{}), &gfCollationPostgres{Name: "NAME"})
		})
	})
	t.Run("virtual", func(t *testing.T) {
		t.Run("sqlite", func(t *testing.T) {
			gfOutputFieldDBCollation(t, djangotest.NewDB(t, &gfCollationVirtual{}), &gfCollationVirtual{Name: "NAME"})
		})
		t.Run("postgres", func(t *testing.T) {
			t.Skip("PostgreSQL does not support virtual generated columns.")
		})
	})
}

// gfOutputFieldDBCollation creates obj and checks the collation of its
// generated field lower_name.
func gfOutputFieldDBCollation[T any](t *testing.T, db *orm.DB, obj *T) {
	t.Helper()
	collation := djangotest.CollationFor(db, "virtual")
	create(t, db, obj)
	m := modelOf(t, db, obj)
	f, ok := m.FieldByAttr("lower_name")
	if !ok {
		t.Fatal("no field lower_name")
	}
	djangotest.AssertEqual(t, f.DBCollation, collation)
	djangotest.AssertEqual(t, f.Kind, orm.KindChar)
	djangotest.AssertColumnCollation(t, db, m.Table(), "lower_name", collation)
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_db_type_parameters
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_db_type_parameters
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_db_type_parameters
func TestGeneratedFieldDBTypeParameters(t *testing.T) {
	for _, obj := range []any{&gfCollationSQLite{}, &gfCollationVirtual{}} {
		m, err := orm.NewRegistry().RegisterApp("model_fields", obj)
		if err != nil {
			t.Fatalf("RegisterApp: %v", err)
		}
		f, _ := m.FieldByAttr("lower_name")
		djangotest.AssertEqual(t, f.MaxLength, 11)
	}
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_model_with_params
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_model_with_params
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_model_with_params
func TestGeneratedFieldModelWithParams(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		if stored {
			djangotest.AssertEqual(t, create(t, db, &gfParams{}).Field, "Constant")
		} else {
			djangotest.AssertEqual(t, create(t, db, &gfParamsVirtual{}).Field, "Constant")
		}
	})
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_nullable
// Ported from Django: tests/model_fields/test_generatedfield.py::VirtualGeneratedFieldTests.test_nullable
// Ported from Django: tests/model_fields/test_generatedfield.py::GeneratedFieldTestMixin.test_nullable
func TestGeneratedFieldNullable(t *testing.T) {
	gfEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		name := "NaMe"
		if stored {
			djangotest.AssertEqual(t, create(t, db, &gfNull{}).LowerName, (*string)(nil))
			djangotest.AssertEqual(t, *create(t, db, &gfNull{Name: &name}).LowerName, "name")
		} else {
			djangotest.AssertEqual(t, create(t, db, &gfNullVirtual{}).LowerName, (*string)(nil))
			djangotest.AssertEqual(t, *create(t, db, &gfNullVirtual{Name: &name}).LowerName, "name")
		}
	})
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_create_field_with_db_converters
func TestGeneratedFieldCreateFieldWithDBConverters(t *testing.T) {
	djangotest.EachDB(t, gfStoredModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &gfConverters{Field: orm.NewUUID()})
		djangotest.AssertEqual(t, obj.FieldCopy, obj.Field)
	})
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_save_field_with_db_converters
func TestGeneratedFieldSaveFieldWithDBConverters(t *testing.T) {
	djangotest.EachDB(t, gfStoredModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &gfConverters{Field: orm.NewUUID()})
		obj.Field = orm.NewUUID()
		djangotest.AssertEqual(t, orm.Query[gfConverters](db).Save(context.Background(), obj, orm.UpdateFields("field")), nil)
		djangotest.AssertEqual(t, obj.FieldCopy, obj.Field)
	})
}

// Ported from Django: tests/model_fields/test_generatedfield.py::StoredGeneratedFieldTests.test_create_with_non_auto_pk
func TestGeneratedFieldCreateWithNonAutoPK(t *testing.T) {
	djangotest.EachDB(t, gfStoredModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &gfNonAutoPK{ID: 1, A: 2})
		djangotest.AssertEqual(t, obj.ID, int64(1))
		djangotest.AssertEqual(t, obj.A, 2)
		djangotest.AssertEqual(t, obj.B, 2)
	})
}
