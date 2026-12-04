package orm_test

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// ixReporter is Django's introspection.Reporter.
type ixReporter struct {
	ID             int64
	FirstName      string `orm:"max_length=30"`
	LastName       string `orm:"max_length=30"`
	Email          string `orm:"type=email"`
	FacebookUserID *int64 `orm:"type=bigint;null"`
	RawData        []byte `orm:"null"`
	SmallInt       int16  `orm:"type=smallint"`
	Interval       time.Duration
}

// Meta sets the unique fields of ixReporter.
func (ixReporter) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{{"first_name", "last_name"}}}
}

// ixArticle is Django's introspection.Article.
type ixArticle struct {
	ID                 int64
	Headline           string `orm:"max_length=100"`
	PubDate            orm.Date
	Body               string              `orm:"type=text;default="`
	Reporter           orm.FK[ixReporter]  `orm:"on_delete=cascade"`
	ResponseTo         orm.FK[ixArticle]   `orm:"null;on_delete=set_null"`
	UnmanagedReporters orm.M2M[ixReporter] `orm:"through=ixArticleReporter;related_name=+"`
}

// Meta sets the ordering and the indexes of ixArticle.
func (ixArticle) Meta() orm.Meta {
	return orm.Meta{
		Ordering: []string{"headline"},
		Indexes: []orm.Index{
			{Fields: []string{"headline", "pub_date"}},
			{Fields: []string{"headline", "response_to", "pub_date", "reporter"}},
		},
	}
}

// ixArticleReporter is Django's introspection.ArticleReporter, an unmanaged
// model.
type ixArticleReporter struct {
	ID       int64
	Article  orm.FK[ixArticle]  `orm:"on_delete=cascade"`
	Reporter orm.FK[ixReporter] `orm:"on_delete=cascade"`
}

// Meta makes ixArticleReporter unmanaged.
func (ixArticleReporter) Meta() orm.Meta { return orm.Meta{Unmanaged: true} }

// ixModels returns the models of Django's introspection test app.
func ixModels() []any {
	return []any{djangotest.App("introspection", &ixReporter{}, &ixArticle{}, &ixArticleReporter{},
		&ixCity{}, &ixDistrict{}, &ixComment{}, &ixCheckConstraintModel{}, &ixUniqueConstraintConditionModel{},
		&ixDbCommentModel{})}
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_table_names
func TestIntrospectionTableNames(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		tl, err := db.TableNames(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, slices.IsSorted(tl), true)
		djangotest.AssertEqual(t, slices.Contains(tl, "introspection_ixreporter"), true)
		djangotest.AssertEqual(t, slices.Contains(tl, "introspection_ixarticle"), true)
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_get_table_description_names
func TestIntrospectionGetTableDescriptionNames(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		m, _ := db.Registry().ModelOf(&ixReporter{})
		desc, err := db.ColumnNames(context.Background(), m.Table())
		if err != nil {
			t.Fatal(err)
		}
		columns := make([]string, 0, len(m.Fields()))
		for _, f := range m.Fields() {
			columns = append(columns, f.Column)
		}
		djangotest.AssertEqual(t, desc, columns)
	})
}

// ixCity is Django's introspection.City.
type ixCity struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// ixDistrict is Django's introspection.District, whose primary key is a
// foreign key.
type ixDistrict struct {
	City orm.FK[ixCity] `orm:"pk;on_delete=cascade"`
	Name string         `orm:"max_length=50"`
}

// ixComment is Django's introspection.Comment.
type ixComment struct {
	ID      int64
	Ref     orm.UUID          `orm:"unique"`
	Article orm.FK[ixArticle] `orm:"on_delete=cascade;index"`
	Email   string            `orm:"type=email"`
	PubDate time.Time
	Body    string `orm:"type=text"`
}

// Meta sets the constraint and the index of ixComment.
func (ixComment) Meta() orm.Meta {
	return orm.Meta{
		Constraints: []orm.Constraint{
			orm.UniqueConstraint{Fields: []string{"article", "email", "pub_date"}, Name: "article_email_pub_date_uniq"},
		},
		Indexes: []orm.Index{{Fields: []string{"email", "pub_date"}, Name: "email_pub_date_idx"}},
	}
}

// ixCheckConstraintModel is Django's introspection.CheckConstraintModel.
type ixCheckConstraintModel struct {
	ID           int64
	UpVotes      int64 `orm:"type=positive_int"`
	VotingNumber int64 `orm:"type=positive_int;unique"`
}

// Meta sets the check constraint of ixCheckConstraintModel.
func (ixCheckConstraintModel) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{Name: "up_votes_gte_0_check", Condition: orm.Q("up_votes__gte", 0)},
	}}
}

// ixUniqueConstraintConditionModel is Django's
// introspection.UniqueConstraintConditionModel.
type ixUniqueConstraintConditionModel struct {
	ID    int64
	Name  string  `orm:"max_length=255"`
	Color *string `orm:"max_length=32;null"`
}

// Meta sets the partial unique constraint of
// ixUniqueConstraintConditionModel.
func (ixUniqueConstraintConditionModel) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{
			Fields: []string{"name"}, Name: "cond_name_without_color_uniq",
			Condition: orm.Q("color__isnull", true),
		},
	}}
}

// ixDbCommentModel is Django's introspection.DbCommentModel.
type ixDbCommentModel struct {
	ID   int64
	Name string `orm:"max_length=15;db_comment='Name' column comment"`
}

// Meta sets the comment of the table of ixDbCommentModel.
func (ixDbCommentModel) Meta() orm.Meta { return orm.Meta{TableComment: "Custom table comment"} }

// ixTable returns the table of the model of v.
func ixTable(t *testing.T, db *orm.DB, v any) string {
	t.Helper()
	m, ok := db.Registry().ModelOf(v)
	if !ok {
		t.Fatalf("no model for %T", v)
	}
	return m.Table()
}

// ixDescription returns the columns of table.
func ixDescription(t *testing.T, db *orm.DB, table string) []orm.ColumnInfo {
	t.Helper()
	desc, err := db.TableDescription(context.Background(), table)
	if err != nil {
		t.Fatal(err)
	}
	return desc
}

// ixFieldTypes returns the field types of the columns.
func ixFieldTypes(db *orm.DB, desc []orm.ColumnInfo) []string {
	out := make([]string, len(desc))
	for i, c := range desc {
		out[i], _ = db.FieldType(c)
	}
	return out
}

// ixIntrospected returns the field type that the introspection of db reports
// for a column of a field of the Django field type, Django's
// features.introspected_field_types.
func ixIntrospected(db *orm.DB, fieldType string) string {
	if db.Dialect().Name() == "postgres" {
		switch fieldType {
		case "PositiveBigIntegerField":
			return "BigIntegerField"
		case "PositiveIntegerField":
			return "IntegerField"
		case "PositiveSmallIntegerField":
			return "SmallIntegerField"
		}
		return fieldType
	}
	switch fieldType {
	case "BigAutoField", "SmallAutoField":
		return "AutoField"
	case "DurationField":
		return "BigIntegerField"
	case "GenericIPAddressField":
		return "CharField"
	}
	return fieldType
}

// ixConstraints returns the constraints of table.
func ixConstraints(t *testing.T, db *orm.DB, table string) map[string]orm.ConstraintInfo {
	t.Helper()
	constraints, err := db.Constraints(context.Background(), table)
	if err != nil {
		t.Fatal(err)
	}
	return constraints
}

// No Go counterpart: tests/introspection/tests.py::IntrospectionTests.test_django_table_names,
// tests/introspection/tests.py::IntrospectionTests.test_django_table_names_retval_type,
// tests/introspection/tests.py::IntrospectionTests.test_unmanaged_through_model and
// tests/introspection/tests.py::IntrospectionTests.test_installed_models:
// Django's django_table_names and installed_models serve its commands; the Go
// commands list the tables of the registry themselves.

// Go: TableList holds the views, as Django's table_names(include_views=True)
// does.
//
// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_table_names_with_views
func TestIntrospectionTableNamesWithViews(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		if _, err := db.Exec(ctx, "CREATE VIEW introspection_article_view AS SELECT headline FROM introspection_ixarticle"); err != nil {
			t.Fatal(err)
		}
		defer func() { _, _ = db.Exec(ctx, "DROP VIEW introspection_article_view") }()
		tables, err := db.TableList(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, slices.Contains(tables, orm.TableInfo{Name: "introspection_article_view", Type: "v"}), true)
		names, err := db.TableNames(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, slices.Contains(names, "introspection_article_view"), false)
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_sequence_list
func TestIntrospectionSequenceList(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		sequences, err := db.SequenceList(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		table := ixTable(t, db, &ixReporter{})
		var reporterSeqs []orm.SequenceInfo
		for _, seq := range sequences {
			if seq.Table == table {
				reporterSeqs = append(reporterSeqs, seq)
			}
		}
		if len(reporterSeqs) != 1 {
			t.Fatalf("Reporter sequence not found in sequence_list(): %v", sequences)
		}
		djangotest.AssertEqual(t, reporterSeqs[0].Column, "id")
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_get_table_description_types
func TestIntrospectionGetTableDescriptionTypes(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		desc := ixDescription(t, db, ixTable(t, db, &ixReporter{}))
		want := []string{
			"BigAutoField", "CharField", "CharField", "CharField", "BigIntegerField",
			"BinaryField", "SmallIntegerField", "DurationField",
		}
		for i, ft := range want {
			want[i] = ixIntrospected(db, ft)
		}
		djangotest.AssertEqual(t, ixFieldTypes(db, desc), want)
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_get_table_description_col_lengths
func TestIntrospectionGetTableDescriptionColLengths(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		var lengths []int
		for _, c := range ixDescription(t, db, ixTable(t, db, &ixReporter{})) {
			if ft, _ := db.FieldType(c); ft == "CharField" {
				lengths = append(lengths, c.Size)
			}
		}
		djangotest.AssertEqual(t, lengths, []int{30, 30, 254})
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_get_table_description_nullable
func TestIntrospectionGetTableDescriptionNullable(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		desc := ixDescription(t, db, ixTable(t, db, &ixReporter{}))
		nullable := make([]bool, len(desc))
		for i, c := range desc {
			nullable[i] = c.Null
		}
		djangotest.AssertEqual(t, nullable, []bool{false, false, false, false, true, true, false, false})
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_bigautofield
func TestIntrospectionBigautofield(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		types := ixFieldTypes(db, ixDescription(t, db, ixTable(t, db, &ixCity{})))
		djangotest.AssertEqual(t, slices.Contains(types, ixIntrospected(db, "BigAutoField")), true)
	})
}

// No Go counterpart: tests/introspection/tests.py::IntrospectionTests.test_smallautofield:
// the orm has no small auto field; every auto field is a 64-bit integer.

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_db_comments
func TestIntrospectionDbComments(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		if !db.Features().Comments {
			t.Skip("Database doesn't support feature(s): supports_comments")
		}
		var comments []string
		for _, c := range ixDescription(t, db, ixTable(t, db, &ixDbCommentModel{})) {
			if c.Name == "name" {
				comments = append(comments, c.Comment)
			}
		}
		djangotest.AssertEqual(t, comments, []string{"'Name' column comment"})
		tables, err := db.TableList(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		var tableComments []string
		for _, ti := range tables {
			if ti.Name == "introspection_ixdbcommentmodel" {
				tableComments = append(tableComments, ti.Comment)
			}
		}
		djangotest.AssertEqual(t, tableComments, []string{"Custom table comment"})
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_postgresql_real_type
func TestIntrospectionPostgresqlRealType(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() != "postgres" {
			t.Skip("Database doesn't support feature(s): has_real_datatype")
		}
		ctx := context.Background()
		if _, err := db.Exec(ctx, "CREATE TABLE django_ixn_real_test_table (number REAL)"); err != nil {
			t.Fatal(err)
		}
		desc := ixDescription(t, db, "django_ixn_real_test_table")
		if _, err := db.Exec(ctx, "DROP TABLE django_ixn_real_test_table"); err != nil {
			t.Fatal(err)
		}
		ft, _ := db.FieldType(desc[0])
		djangotest.AssertEqual(t, ft, "FloatField")
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_get_relations
func TestIntrospectionGetRelations(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		table := ixTable(t, db, &ixArticle{})
		relations, err := db.Relations(ctx, table)
		if err != nil {
			t.Fatal(err)
		}
		// That's {field_name: (field_name_other_table, other_table)}
		expected := map[string]orm.ForeignKeyInfo{
			"reporter_id":    {Column: "id", Table: ixTable(t, db, &ixReporter{})},
			"response_to_id": {Column: "id", Table: table},
		}
		djangotest.AssertEqual(t, relations, expected)

		// Removing a field shouldn't disturb get_relations (#17785)
		before := migrations.StateFromRegistry(db.Registry())
		op := migrations.RemoveField{Model: "ixArticle", Field: "Body"}
		after := before.Clone()
		if err := op.StateForwards("introspection", after); err != nil {
			t.Fatal(err)
		}
		if err := migrations.WithSchemaEditor(ctx, db, func(e *migrations.SchemaEditor) error {
			return op.DatabaseForwards(ctx, "introspection", e, before, after)
		}); err != nil {
			t.Fatal(err)
		}
		relations, err = db.Relations(ctx, table)
		if err != nil {
			t.Fatal(err)
		}
		if err := migrations.WithSchemaEditor(ctx, db, func(e *migrations.SchemaEditor) error {
			return op.DatabaseBackwards(ctx, "introspection", e, after, before)
		}); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, relations, expected)
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_get_primary_key_column
func TestIntrospectionGetPrimaryKeyColumn(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		primaryKey, err := db.PrimaryKeyColumns(ctx, ixTable(t, db, &ixArticle{}))
		if err != nil {
			t.Fatal(err)
		}
		pkFK, err := db.PrimaryKeyColumns(ctx, ixTable(t, db, &ixDistrict{}))
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, primaryKey, []string{"id"})
		djangotest.AssertEqual(t, pkFK, []string{"city_id"})
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_get_constraints_index_types
func TestIntrospectionGetConstraintsIndexTypes(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		var index, index2 orm.ConstraintInfo
		for _, val := range ixConstraints(t, db, ixTable(t, db, &ixArticle{})) {
			if slices.Equal(val.Columns, []string{"headline", "pub_date"}) {
				index = val
			}
			if slices.Equal(val.Columns, []string{"headline", "response_to_id", "pub_date", "reporter_id"}) {
				index2 = val
			}
		}
		djangotest.AssertEqual(t, index.Type, "idx")
		djangotest.AssertEqual(t, index2.Type, "idx")
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_get_constraints_indexes_orders
func TestIntrospectionGetConstraintsIndexesOrders(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		expected := [][]string{
			{"headline", "pub_date"},
			{"headline", "response_to_id", "pub_date", "reporter_id"},
			// Both databases index foreign keys.
			{"reporter_id"},
			{"response_to_id"},
		}
		verified := 0
		for name, val := range ixConstraints(t, db, ixTable(t, db, &ixArticle{})) {
			if !val.Index || val.PrimaryKey || val.Unique {
				continue
			}
			if !slices.ContainsFunc(expected, func(cols []string) bool { return slices.Equal(cols, val.Columns) }) {
				t.Errorf("index %s has the columns %v", name, val.Columns)
			}
			want := make([]string, len(val.Columns))
			for i := range want {
				want[i] = "ASC"
			}
			djangotest.AssertEqual(t, val.Orders, want)
			verified++
		}
		djangotest.AssertEqual(t, verified, len(expected))
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_get_constraints_unique_indexes_orders
func TestIntrospectionGetConstraintsUniqueIndexesOrders(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		constraints := ixConstraints(t, db, ixTable(t, db, &ixUniqueConstraintConditionModel{}))
		constraint, ok := constraints["cond_name_without_color_uniq"]
		if !ok {
			t.Fatalf("no cond_name_without_color_uniq in %v", constraints)
		}
		djangotest.AssertEqual(t, constraint.Unique, true)
		djangotest.AssertEqual(t, constraint.Columns, []string{"name"})
		djangotest.AssertEqual(t, constraint.Orders, []string{"ASC"})
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_get_constraints
func TestIntrospectionGetConstraints(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		assertDetails := func(details orm.ConstraintInfo, cols []string, want orm.ConstraintInfo) {
			t.Helper()
			// Different backends have different values for same constraints:
			//              PRIMARY KEY     UNIQUE CONSTRAINT    UNIQUE INDEX
			// Postgres  pk=1 uniq=1 idx=0  pk=0 uniq=1 idx=0  pk=0 uniq=1 idx=1
			// SQLite    pk=1 uniq=0 idx=0  pk=0 uniq=1 idx=0  pk=0 uniq=1 idx=1
			if details.PrimaryKey {
				details.Unique = true
			}
			if details.Unique {
				details.Index = false
			}
			djangotest.AssertEqual(t, details.Columns, cols)
			djangotest.AssertEqual(t, details.PrimaryKey, want.PrimaryKey)
			djangotest.AssertEqual(t, details.Unique, want.Unique)
			djangotest.AssertEqual(t, details.Index, want.Index)
			djangotest.AssertEqual(t, details.Check, want.Check)
			djangotest.AssertEqual(t, details.ForeignKey, want.ForeignKey)
		}

		// Test custom constraints
		custom := map[string]bool{"article_email_pub_date_uniq": true, "email_pub_date_idx": true}
		constraints := ixConstraints(t, db, ixTable(t, db, &ixComment{}))
		maps.Copy(constraints, ixConstraints(t, db, ixTable(t, db, &ixCheckConstraintModel{})))
		custom["up_votes_gte_0_check"] = true
		assertDetails(constraints["up_votes_gte_0_check"], []string{"up_votes"}, orm.ConstraintInfo{Check: true})
		assertDetails(constraints["article_email_pub_date_uniq"],
			[]string{"article_id", "email", "pub_date"}, orm.ConstraintInfo{Unique: true})
		assertDetails(constraints["email_pub_date_idx"], []string{"email", "pub_date"}, orm.ConstraintInfo{Index: true})
		// Test field constraints
		field := map[string]bool{}
		for name, details := range constraints {
			cols := details.Columns
			switch {
			case custom[name]:
				continue
			case slices.Equal(cols, []string{"up_votes"}) && details.Check,
				slices.Equal(cols, []string{"voting_number"}) && details.Check:
				assertDetails(details, cols, orm.ConstraintInfo{Check: true})
			case slices.Equal(cols, []string{"ref"}) && details.Unique,
				slices.Equal(cols, []string{"voting_number"}) && details.Unique:
				assertDetails(details, cols, orm.ConstraintInfo{Unique: true})
			case slices.Equal(cols, []string{"article_id"}) && details.Index:
				assertDetails(details, cols, orm.ConstraintInfo{Index: true})
			case slices.Equal(cols, []string{"id"}) && details.PrimaryKey:
				assertDetails(details, cols, orm.ConstraintInfo{PrimaryKey: true, Unique: true})
			case slices.Equal(cols, []string{"article_id"}) && details.ForeignKey != nil:
				assertDetails(details, cols, orm.ConstraintInfo{ForeignKey: []string{"introspection_ixarticle", "id"}})
			case details.Check:
			default:
				continue
			}
			field[name] = true
		}
		// All constraints are accounted for.
		for name := range constraints {
			if !custom[name] && !field[name] {
				t.Errorf("constraint %s %+v is not accounted for", name, constraints[name])
			}
		}
	})
}
