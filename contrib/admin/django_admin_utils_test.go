package admin_test

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_quote
func TestUtilsQuote(t *testing.T) {
	djangotest.AssertEqual(t, admin.Quote("something\nor\nother"), "something_0Aor_0Aother")
}

// No Django test exists: Django checks unquote through the admin views of a
// model with a string primary key. The test checks that Unquote undoes Quote
// for every character that Quote escapes.
func TestUtilsUnquoteUndoesQuote(t *testing.T) {
	const pk = "abcdefghijklmnopqrstuvwxyz ABCDEFGHIJKLMNOPQRSTUVWXYZ 1234567890 " +
		`-_.!~*'() ;/?:@&=+$, <>#%" {}|\^[]` + "`\n"
	djangotest.AssertEqual(t, admin.Unquote(admin.Quote(pk)), pk)
	djangotest.AssertEqual(t, admin.Quote("123/history"), "123_2Fhistory")
}

// utilsEmptyValue is the empty value placeholder of Django's UtilsTests.
const utilsEmptyValue = "-empty-"

// UtilsDisplay holds a field of each kind that Django's UtilsTests passes to
// display_for_field.
type UtilsDisplay struct {
	ID       int64
	Char     string       `orm:"max_length=100"`
	NullChar *string      `orm:"max_length=100;null"`
	Date     *orm.Date    `orm:"null"`
	Decimal  *orm.Decimal `orm:"null;max_digits=10;decimal_places=4"`
	Float    *float64     `orm:"null"`
	URL      string       `orm:"type=url"`
	JSON     any          `orm:"type=json;null"`
	Time     *orm.Time    `orm:"null"`
	NullBool *bool        `orm:"null"`
	Choice   *string      `orm:"max_length=10;null"`
	Integer  int64
	Password string `orm:"max_length=200"`
}

// Choices gives Choice Django's choices=((None, "test_none"),).
func (UtilsDisplay) Choices() map[string][]orm.Choice {
	return map[string][]orm.Choice{"Choice": {{Label: "test_none"}}}
}

// utilsDisplayModel returns the model of UtilsDisplay and of auth.User.
func utilsDisplayModel(t *testing.T) (display, user *orm.Model) {
	t.Helper()
	reg := djangotest.NewRegistry(t, auth.App{}, djangotest.App("admin_utils", &UtilsDisplay{}))
	display, ok := reg.ModelOf(&UtilsDisplay{})
	if !ok {
		t.Fatal("UtilsDisplay is not registered")
	}
	user, ok = reg.ModelOf(&auth.User{})
	if !ok {
		t.Fatal("auth.User is not registered")
	}
	return display, user
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_empty_value_display_for_field
// Go: a field holds only the empty values of its Go type: nil for a pointer
// or an interface, "" for a string, and an empty slice or map for JSON.
// Django tries every value of EMPTY_VALUES on every field.
func TestUtilsEmptyValueDisplayForField(t *testing.T) {
	m, _ := utilsDisplayModel(t)
	tests := []struct {
		field string
		value any
	}{
		{"Char", ""},
		{"NullChar", nil},
		{"NullChar", new("")},
		{"Date", nil},
		{"Decimal", nil},
		{"Float", nil},
		{"URL", ""},
		{"JSON", nil},
		{"JSON", ""},
		{"JSON", []any{}},
		{"JSON", map[string]any{}},
		{"Time", nil},
	}
	for _, tt := range tests {
		djangotest.AssertEqual(t, admin.DisplayForField(m, tt.field, tt.value, utilsEmptyValue), utilsEmptyValue)
	}
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_empty_value_display_choices
func TestUtilsEmptyValueDisplayChoices(t *testing.T) {
	m, _ := utilsDisplayModel(t)
	djangotest.AssertEqual(t, admin.DisplayForField(m, "Choice", nil, utilsEmptyValue), "test_none")
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_empty_value_display_booleanfield
func TestUtilsEmptyValueDisplayBooleanField(t *testing.T) {
	m, _ := utilsDisplayModel(t)
	djangotest.AssertHTMLEqual(t, admin.DisplayForField(m, "NullBool", nil, utilsEmptyValue),
		`<img src="/static/admin/img/icon-unknown.svg" alt="None" />`)
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_json_display_for_field
// Go: Django's invalid JSON is a dict with a tuple key; the Go counterpart
// is a map with an array key, which encoding/json rejects too. The admin
// then shows the value as display_for_value does, in Go's notation.
func TestUtilsJSONDisplayForField(t *testing.T) {
	m, _ := utilsDisplayModel(t)
	tests := []struct {
		value any
		want  string
	}{
		{map[string]any{"a": map[string]any{"b": "c"}}, `{"a": {"b": "c"}}`},
		{[]any{"a", "b"}, `["a", "b"]`},
		{"a", `"a"`},
		{map[string]any{"a": "你好 世界"}, `{"a": "你好 世界"}`},
		{map[[2]string]string{{"a", "b"}: "c"}, "map[[a b]:c]"},
	}
	for _, tt := range tests {
		djangotest.AssertEqual(t, admin.DisplayForField(m, "JSON", tt.value, utilsEmptyValue), forms.Escape(tt.want))
	}
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_url_display_for_field
func TestUtilsURLDisplayForField(t *testing.T) {
	m, _ := utilsDisplayModel(t)
	djangotest.AssertHTMLEqual(t, admin.DisplayForField(m, "URL", "http://example.com", utilsEmptyValue),
		`<a href="http://example.com">http://example.com</a>`)
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_number_formats_display_for_field
func TestUtilsNumberFormatsDisplayForField(t *testing.T) {
	m, _ := utilsDisplayModel(t)
	djangotest.AssertEqual(t, admin.DisplayForField(m, "Float", new(12345.6789), utilsEmptyValue), "12345.6789")
	djangotest.AssertEqual(t, admin.DisplayForField(m, "Decimal", new(orm.MustDecimal("12345.6789")), utilsEmptyValue), "12345.6789")
	djangotest.AssertEqual(t, admin.DisplayForField(m, "Integer", int64(12345), utilsEmptyValue), "12345")
}

// No Go counterpart: tests/admin_utils/tests.py::UtilsTests.test_number_formats_with_thousand_separator_display_for_field: USE_THOUSAND_SEPARATOR is a localization setting, and localization is out of scope.

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_display_for_field_password_name_not_user_model
func TestUtilsDisplayForFieldPasswordNameNotUserModel(t *testing.T) {
	m, _ := utilsDisplayModel(t)
	djangotest.AssertEqual(t, admin.DisplayForField(m, "Password", "test", utilsEmptyValue), "test")
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_password_display_for_field_user_model
func TestUtilsPasswordDisplayForFieldUserModel(t *testing.T) {
	_, user := utilsDisplayModel(t)
	for _, password := range []string{
		"invalid",
		"md5$zjIiKM8EiyfXEGiexlQRw4$a59a82cf344546e7bc09cb5f2246370a",
		"!b7pk7RNudAXGTNLK6fW5YnBCLVE6UUmeoJJYQHaO",
	} {
		djangotest.AssertEqual(t, admin.DisplayForField(user, "Password", password, utilsEmptyValue), auth.RenderPasswordAsHash(password))
	}
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_list_display_for_value
func TestUtilsListDisplayForValue(t *testing.T) {
	djangotest.AssertEqual(t, admin.DisplayForValue([]int{1, 2, 3}, utilsEmptyValue, false), "1, 2, 3")
	djangotest.AssertEqual(t, admin.DisplayForValue([]any{1, 2, "buckle", "my", "shoe"}, utilsEmptyValue, false), "1, 2, buckle, my, shoe")
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_list_display_for_value_boolean
func TestUtilsListDisplayForValueBoolean(t *testing.T) {
	djangotest.AssertEqual(t, admin.DisplayForValue(true, "", true), `<img src="/static/admin/img/icon-yes.svg" alt="True">`)
	djangotest.AssertEqual(t, admin.DisplayForValue(false, "", true), `<img src="/static/admin/img/icon-no.svg" alt="False">`)
	djangotest.AssertEqual(t, admin.DisplayForValue(true, "", false), "True")
	djangotest.AssertEqual(t, admin.DisplayForValue(false, "", false), "False")
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_list_display_for_value_empty
// Go: Django's EMPTY_VALUES are None, "", [], () and {}; their Go
// counterparts are nil, "", an empty slice and an empty map.
func TestUtilsListDisplayForValueEmpty(t *testing.T) {
	for _, value := range []any{nil, "", []any{}, [0]int{}, map[string]any{}} {
		djangotest.AssertEqual(t, admin.DisplayForValue(value, utilsEmptyValue, false), utilsEmptyValue)
	}
}

// utilsSite returns an admin site with the admin of LogArticle that the
// admin_utils tests use: the columns of Django's MockModelAdmin and of the
// callables that the tests pass to lookup_field and label_for_field.
func utilsSite(t *testing.T, cols map[string]admin.DisplayColumn) *admin.AdminSite {
	t.Helper()
	db := djangotest.NewDB(t, logEntryModels()...)
	site, err := admin.NewAdminSite(db)
	if err != nil {
		t.Fatalf("NewAdminSite: %v", err)
	}
	admin.Register[LogArticle](site, admin.ModelAdmin{DisplayColumns: cols})
	return site
}

// TestFromModel is Django's Article.test_from_model.
func (LogArticle) TestFromModel() string { return "nothing" }

// TestFromModelWithOverride is Django's Article.test_from_model_with_override;
// the DisplayColumns of the tests give it its description.
func (LogArticle) TestFromModelWithOverride() string { return "nothing" }

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_values_from_lookup_field
// Go: the method of the model admin and the callable are DisplayColumns.
// Django's instance attribute non_field has no counterpart: a Go model has
// no attributes besides its struct fields and methods.
func TestUtilsValuesFromLookupField(t *testing.T) {
	site := utilsSite(t, map[string]admin.DisplayColumn{
		"get_admin_value": {Value: func(any) any { return "admin method" }},
		"simple_function": {Value: func(any) any { return "function" }},
	})
	created := time.Time{}
	article := &LogArticle{Title: "Some title", Created: &created}
	article.Site.SetObject(&LogSite{ID: 1, Domain: "example.com"}, int64(1))
	wantCreated, _ := templates.Localize(created)
	for _, tt := range []struct{ name, want string }{
		{"site", "example.com"},
		{"created", wantCreated},
		{"title", "Some title"},
		{"get_admin_value", "admin method"},
		{"simple_function", "function"},
		{"test_from_model", article.TestFromModel()},
		{"site__domain", "example.com"},
	} {
		got, err := admin.ColumnCell(site, "admin_utils", "logarticle", tt.name, article)
		if err != nil {
			t.Fatalf("ColumnCell(%q): %v", tt.name, err)
		}
		djangotest.AssertEqual(t, got, forms.Escape(tt.want))
	}
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_label_for_field
// Go: the label is the column header, which Django capitalizes in the
// template; the test checks the header. A callable is a DisplayColumn, which
// always has a name, so Django's "--" of a lambda has no counterpart.
// return_attr returns a Python attribute and has none either.
func TestUtilsLabelForField(t *testing.T) {
	site := utilsSite(t, map[string]admin.DisplayColumn{
		"test_callable":                 {Value: func(any) any { return "nothing" }},
		"test_from_model_with_override": {Description: "not What you Expect"},
	})
	label := func(name string) string {
		t.Helper()
		got, ok := admin.ColumnLabel(site, "admin_utils", "logarticle", name)
		if !ok {
			t.Fatalf("ColumnLabel(%q) found no column", name)
		}
		return got
	}
	djangotest.AssertEqual(t, label("title"), "Title")
	djangotest.AssertEqual(t, label("hist"), "History")
	djangotest.AssertEqual(t, label("__str__"), "Article")
	if _, ok := admin.ColumnLabel(site, "admin_utils", "logarticle", "unknown"); ok {
		t.Error(`ColumnLabel("unknown") found a column`)
	}
	djangotest.AssertEqual(t, label("test_callable"), "Test callable")
	djangotest.AssertEqual(t, label("test_from_model"), "Test from model")
	djangotest.AssertEqual(t, label("test_from_model_with_override"), "Not What you Expect")
	djangotest.AssertEqual(t, label("site_id"), "Site id")
	// The correct name is returned when "__" is in the field name.
	djangotest.AssertEqual(t, label("site__domain"), "Site  domain")
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_label_for_field_failed_lookup
func TestUtilsLabelForFieldFailedLookup(t *testing.T) {
	site := utilsSite(t, map[string]admin.DisplayColumn{
		"test_from_model": {Description: "not Really the Model"},
	})
	if _, ok := admin.ColumnLabel(site, "admin_utils", "logarticle", "site__unknown"); ok {
		t.Error(`ColumnLabel("site__unknown") found a column`)
	}
	got, _ := admin.ColumnLabel(site, "admin_utils", "logarticle", "test_from_model")
	djangotest.AssertEqual(t, got, "Not Really the Model")
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_label_for_field_form_argument
//
// Go: a name that the model, the ModelAdmin and the form all lack gets its
// pretty name, where Django raises AttributeError: the system checks report
// it in ReadonlyFields (admin.E035), and the form of the page reports it in
// the fieldsets.
func TestUtilsLabelForFieldFormArgument(t *testing.T) {
	site := utilsSite(t, nil)
	form := forms.NewModelForm[LogArticle](site.DB(), forms.WithFormField("extra_form_field", forms.NewBooleanField()))
	label, _ := admin.ReadonlyLabel(site, "admin_utils", "logarticle", "extra_form_field", form.Form)
	djangotest.AssertEqual(t, label, "Extra form field")
}

// No Django test exists for the label and the help text of a field that only
// the form declares: Django shows the pretty name of the name and no help
// text, Go the label and the help text of the form field, as the editable
// form does.
func TestUtilsReadonlyFormFieldLabelAndHelpText(t *testing.T) {
	site := utilsSite(t, nil)
	form := forms.NewModelForm[LogArticle](site.DB(), forms.WithFormField("extra_form_field",
		forms.NewBooleanField(forms.Label("Approved"), forms.HelpText("Set by an editor."))))
	label, help := admin.ReadonlyLabel(site, "admin_utils", "logarticle", "extra_form_field", form.Form)
	djangotest.AssertEqual(t, label, "Approved")
	djangotest.AssertEqual(t, help, "Set by an editor.")
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_label_for_property
// Go: a property of the model admin is a DisplayColumn.
func TestUtilsLabelForProperty(t *testing.T) {
	site := utilsSite(t, map[string]admin.DisplayColumn{
		"test_from_property": {
			Description: "property short description",
			Value:       func(any) any { return "this if from property" },
		},
	})
	got, _ := admin.ColumnLabel(site, "admin_utils", "logarticle", "test_from_property")
	djangotest.AssertEqual(t, got, "Property short description")
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_help_text_for_field
func TestUtilsHelpTextForField(t *testing.T) {
	site := utilsSite(t, nil)
	for _, tt := range []struct{ name, want string }{
		{"article", ""},
		{"unknown", ""},
		{"hist", "History help text"},
	} {
		djangotest.AssertEqual(t, admin.ReadonlyHelpText(site, "admin_utils", "logarticle", tt.name), tt.want)
	}
}

// UtilsEvent stands in for tests/admin_utils/models.py::Event.
type UtilsEvent struct {
	ID   int64
	Date time.Time `orm:"auto_now_add"`
}

// UtilsLocation stands in for tests/admin_utils/models.py::Location.
type UtilsLocation struct {
	ID    int64
	Event orm.O2O[UtilsEvent] `orm:"on_delete=cascade;verbose_name=awesome event;related_name=location"`
}

// Meta gives UtilsLocation Django's verbose name.
func (UtilsLocation) Meta() orm.Meta { return orm.Meta{VerboseName: "location"} }

// UtilsGuest stands in for tests/admin_utils/models.py::Guest.
type UtilsGuest struct {
	ID    int64
	Event orm.O2O[UtilsEvent] `orm:"on_delete=cascade;related_name=guest"`
	Name  string              `orm:"max_length=255"`
}

// Meta gives UtilsGuest Django's verbose name.
func (UtilsGuest) Meta() orm.Meta { return orm.Meta{VerboseName: "awesome guest"} }

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_related_name
// Go: related_name gives the reverse relations Django's accessor names,
// which the prefixed Go model names change. The label is the column header,
// which Django capitalizes in the template; return_attr has no counterpart.
func TestUtilsRelatedName(t *testing.T) {
	db := djangotest.NewDB(t, append(logEntryModels(),
		djangotest.App("admin_utils", &UtilsEvent{}, &UtilsLocation{}, &UtilsGuest{}))...)
	site, err := admin.NewAdminSite(db)
	if err != nil {
		t.Fatalf("NewAdminSite: %v", err)
	}
	admin.Register[UtilsEvent](site, admin.ModelAdmin{})
	admin.Register[UtilsLocation](site, admin.ModelAdmin{})
	label := func(slug, name string) string {
		t.Helper()
		got, ok := admin.ColumnLabel(site, "admin_utils", slug, name)
		if !ok {
			t.Fatalf("ColumnLabel(%s, %q) found no column", slug, name)
		}
		return got
	}
	djangotest.AssertEqual(t, label("utilsevent", "location"), "Location")
	djangotest.AssertEqual(t, label("utilslocation", "event"), "Awesome event")
	djangotest.AssertEqual(t, label("utilsevent", "guest"), "Awesome guest")
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_safestring_in_field_label
// Go: a form label is text, which the label tag escapes; Django's labels
// marked safe have no counterpart. The test checks the escaped labels.
func TestUtilsSafestringInFieldLabel(t *testing.T) {
	form := forms.New(
		forms.NamedField{Name: "text", Field: forms.NewCharField(forms.Label("&text"))},
		forms.NamedField{Name: "cb", Field: forms.NewBooleanField(forms.Label("&cb"))},
	)
	djangotest.AssertHTMLEqual(t, admin.AdminFieldLabelTag(form, "text", false),
		`<label for="id_text" class="required inline">&amp;text:</label>`)
	djangotest.AssertHTMLEqual(t, admin.AdminFieldLabelTag(form, "cb", false),
		`<label for="id_cb" class="vCheckboxLabel required inline">&amp;cb</label>`)
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_flatten
func TestUtilsFlatten(t *testing.T) {
	flatAll := []string{"url", "title", "content", "sites"}
	tests := []struct {
		layout []any
		want   []string
	}{
		{nil, nil},
		{[]any{"url", "title", []string{"content", "sites"}}, flatAll},
		{[]any{"url", "title", "content", "sites"}, flatAll},
		{[]any{[]string{"url", "title"}, []string{"content", "sites"}}, flatAll},
	}
	for _, tt := range tests {
		djangotest.AssertEqual(t, admin.FlattenFields(tt.layout), tt.want)
	}
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_flatten_fieldsets
// Go: Django's second fieldset holds a list where the first holds a tuple;
// both are a []string in Go, so one fieldset covers both.
func TestUtilsFlattenFieldsets(t *testing.T) {
	fieldsets := []admin.Fieldset{{Fields: []any{"url", "title", []string{"content", "sites"}}}}
	djangotest.AssertEqual(t, admin.FlattenFieldsets(fieldsets), []string{"url", "title", "content", "sites"})
}

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_build_q_object_from_lookup_parameters
// Go: the changelist builds the filter of the query parameters, so the test
// checks the rows that the changelist of a query with these parameters
// lists. A comma separates the values of an __in lookup in a query string.
func TestUtilsBuildQObjectFromLookupParameters(t *testing.T) {
	djangotest.EachDB(t, logEntryModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		s1 := mustCreate(t, db, &LogSite{Domain: "one.example"})
		s2 := mustCreate(t, db, &LogSite{Domain: "two.example"})
		s3 := mustCreate(t, db, &LogSite{Domain: "three.example"})
		for _, a := range []struct {
			title, hist string
			site        *LogSite
		}{
			{"Article 1", "History", s1},
			{"Article 2", "history", s2},
			{"Article 3", "history", s1},
			{"Article 1", "other", s1},
			{"Article 2", "history", s3},
		} {
			article := &LogArticle{Title: a.title, Hist: a.hist}
			article.Site.SetPK(a.site.ID)
			mustCreate(t, db, article)
		}
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[LogArticle](site, admin.ModelAdmin{ListDisplay: []string{"title", "hist", "site"}})
		})
		env.client.ForceLogin(super)
		resp := env.client.Get("/admin/admin_utils/logarticle/", djangotest.Query(url.Values{
			"title__in":    {"Article 1,Article 2"},
			"hist__iexact": {"history"},
			"site__pk":     {strconv.FormatInt(s1.ID, 10), strconv.FormatInt(s2.ID, 10)},
		}))
		djangotest.AssertStatus(t, resp, 200)
		djangotest.AssertContains(t, resp, "2 articles")
	})
}
