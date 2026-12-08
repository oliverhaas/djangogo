package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// Django's tests in tests/modeladmin/tests.py call ModelAdmin methods that
// the Go admin keeps unexported. These ports reach them through the test
// exports of export_test.go: LookupAllowed, ModelPermissions and
// GetDeletedObjects.

// No Go counterpart: tests/modeladmin/tests.py::ModelAdminTests.test_modeladmin_str
// No Go counterpart: tests/modeladmin/tests.py::ModelAdminTests.test_modeladmin_repr
//
// They read Python's str and repr of a ModelAdmin instance. A Go ModelAdmin
// is a struct of options without a name of its own.

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_default_attributes
func TestModelAdminDefaultAttributes(t *testing.T) {
	var ma admin.ModelAdmin
	djangotest.AssertEqual(t, len(ma.Actions), 0)
	djangotest.AssertEqual(t, len(ma.Inlines), 0)
}

// mockRequest is the module-level request of Django's tests: a GET request
// of the user u, or of no user when u is nil.
func mockRequest(t *testing.T, u auth.BaseUser) *http.Request {
	t.Helper()
	ctx := t.Context()
	if u != nil {
		ctx = auth.WithUser(ctx, u)
	}
	return httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
}

// lookupSite returns a site on a fresh database of models, in the app
// modeladmin, with the admin ma of T, as Django's isolate_apps tests build
// one.
func lookupSite[T any](t *testing.T, ma admin.ModelAdmin, models ...any) *admin.AdminSite {
	t.Helper()
	db := djangotest.NewDB(t, auth.App{}, contenttypes.App{}, admin.App{}, djangotest.App("modeladmin", models...))
	site, err := admin.NewAdminSite(db)
	if err != nil {
		t.Fatalf("NewAdminSite: %v", err)
	}
	admin.Register[T](site, ma)
	return site
}

// assertLookupAllowed asserts what the admin of the model slug of the app
// modeladmin of site answers for lookup=value and r.
func assertLookupAllowed(t *testing.T, site *admin.AdminSite, slug, lookup, value string, r *http.Request, want bool) {
	t.Helper()
	if got := admin.LookupAllowed(site, "modeladmin", slug, lookup, value, r); got != want {
		t.Errorf("lookup_allowed(%q, %q) = %v, want %v", lookup, value, got, want)
	}
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_lookup_allowed_allows_nonexistent_lookup
func TestModelAdminLookupAllowedAllowsNonexistentLookup(t *testing.T) {
	db := djangotest.NewDB(t, modeladminCheckModels()...)
	site := checkSite(t, db, func(site *admin.AdminSite) {
		admin.Register[Band](site, admin.ModelAdmin{Fields: []any{"name"}})
	})
	assertLookupAllowed(t, site, "band", "name__nonexistent", "test_value", mockRequest(t, nil), true)
}

// LookupDepartment is the Department of Django's
// ModelAdminTests.test_lookup_allowed_onetoone.
type LookupDepartment struct {
	ID   int64
	Code string `orm:"max_length=4;unique"`
}

// LookupEmployee is the Employee of Django's
// ModelAdminTests.test_lookup_allowed_onetoone.
type LookupEmployee struct {
	ID         int64
	Department orm.FK[LookupDepartment] `orm:"on_delete=cascade;to_field=code"`
}

// LookupEmployeeProfile is the EmployeeProfile of Django's
// ModelAdminTests.test_lookup_allowed_onetoone.
type LookupEmployeeProfile struct {
	ID       int64
	Employee orm.O2O[LookupEmployee] `orm:"on_delete=cascade"`
}

// LookupEmployeeInfo is the EmployeeInfo of Django's
// ModelAdminTests.test_lookup_allowed_onetoone. Its related name is the
// default query name of Django's model.
type LookupEmployeeInfo struct {
	ID          int64
	Employee    orm.O2O[LookupEmployee] `orm:"on_delete=cascade;related_name=employeeinfo"`
	Description string                  `orm:"max_length=100"`
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_lookup_allowed_onetoone
func TestModelAdminLookupAllowedOneToOne(t *testing.T) {
	site := lookupSite[LookupEmployeeProfile](t, admin.ModelAdmin{ListFilter: []any{
		"employee__employeeinfo__description",
		"employee__department__code",
	}}, &LookupDepartment{}, &LookupEmployee{}, &LookupEmployeeProfile{}, &LookupEmployeeInfo{})
	r := mockRequest(t, nil)
	// Reverse OneToOneField
	assertLookupAllowed(t, site, "lookupemployeeprofile", "employee__employeeinfo__description", "test_value", r, true)
	// OneToOneField and ForeignKey
	assertLookupAllowed(t, site, "lookupemployeeprofile", "employee__department__code", "test_value", r, true)
}

// LocalCountry is the Country of Django's
// ModelAdminTests.test_lookup_allowed_for_local_fk_fields.
type LocalCountry struct {
	ID int64
}

// LocalPlace is the Place of Django's
// ModelAdminTests.test_lookup_allowed_for_local_fk_fields.
type LocalPlace struct {
	ID      int64
	Country orm.FK[LocalCountry] `orm:"on_delete=cascade"`
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_lookup_allowed_for_local_fk_fields
func TestModelAdminLookupAllowedForLocalFKFields(t *testing.T) {
	site := lookupSite[LocalPlace](t, admin.ModelAdmin{}, &LocalCountry{}, &LocalPlace{})
	r := mockRequest(t, nil)
	for _, tc := range []struct{ lookup, value string }{
		{"country", "1"},
		{"country__exact", "1"},
		{"country__id", "1"},
		{"country__id__exact", "1"},
		{"country__isnull", "True"},
		{"country__isnull", "False"},
		{"country__id__isnull", "False"},
	} {
		t.Run(tc.lookup, func(t *testing.T) {
			assertLookupAllowed(t, site, "localplace", tc.lookup, tc.value, r, true)
		})
	}
}

// CodeCountry is the Country of Django's
// ModelAdminTests.test_lookup_allowed_non_autofield_primary_key.
type CodeCountry struct {
	ID string `orm:"pk;max_length=2"`
}

// CodePlace is the Place of Django's
// ModelAdminTests.test_lookup_allowed_non_autofield_primary_key.
type CodePlace struct {
	ID      int64
	Country orm.FK[CodeCountry] `orm:"on_delete=cascade"`
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_lookup_allowed_non_autofield_primary_key
func TestModelAdminLookupAllowedNonAutofieldPrimaryKey(t *testing.T) {
	site := lookupSite[CodePlace](t, admin.ModelAdmin{ListFilter: []any{"country"}}, &CodeCountry{}, &CodePlace{})
	assertLookupAllowed(t, site, "codeplace", "country__id__exact", "DE", mockRequest(t, nil), true)
}

// PrimaryCountry is the Country of Django's
// ModelAdminTests.test_lookup_allowed_foreign_primary.
type PrimaryCountry struct {
	ID   int64
	Name string `orm:"max_length=256"`
}

// PrimaryPlace is the Place of Django's
// ModelAdminTests.test_lookup_allowed_foreign_primary.
type PrimaryPlace struct {
	ID      int64
	Country orm.FK[PrimaryCountry] `orm:"on_delete=cascade"`
}

// PrimaryRestaurant is the Restaurant of Django's
// ModelAdminTests.test_lookup_allowed_foreign_primary: its primary key is
// a one-to-one field.
type PrimaryRestaurant struct {
	Place orm.O2O[PrimaryPlace] `orm:"pk;on_delete=cascade"`
}

// PrimaryWaiter is the Waiter of Django's
// ModelAdminTests.test_lookup_allowed_foreign_primary.
type PrimaryWaiter struct {
	ID         int64
	Restaurant orm.FK[PrimaryRestaurant] `orm:"on_delete=cascade"`
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_lookup_allowed_foreign_primary
func TestModelAdminLookupAllowedForeignPrimary(t *testing.T) {
	site := lookupSite[PrimaryWaiter](t, admin.ModelAdmin{ListFilter: []any{
		"restaurant__place__country",
		"restaurant__place__country__name",
	}}, &PrimaryCountry{}, &PrimaryPlace{}, &PrimaryRestaurant{}, &PrimaryWaiter{})
	r := mockRequest(t, nil)
	assertLookupAllowed(t, site, "primarywaiter", "restaurant__place__country", "1", r, true)
	assertLookupAllowed(t, site, "primarywaiter", "restaurant__place__country__id__exact", "1", r, true)
	assertLookupAllowed(t, site, "primarywaiter", "restaurant__place__country__name", "test_value", r, true)
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_lookup_allowed_considers_dynamic_list_filter
//
// Go: the request of Django's RequestFactory has no user; the request of the
// Go port has none either.
func TestModelAdminLookupAllowedConsidersDynamicListFilter(t *testing.T) {
	db := djangotest.NewDB(t, modeladminCheckModels()...)
	listFilter := []any{"main_band__sign_date"}
	site := checkSite(t, db, func(site *admin.AdminSite) {
		admin.Register[Concert](site, admin.ModelAdmin{
			ListFilter: listFilter,
			GetListFilter: func(r *http.Request) []any {
				if u, err := auth.RequestUser(r); err == nil && u.IsAuthenticated() {
					return append(listFilter[:len(listFilter):len(listFilter)], "main_band__name")
				}
				return listFilter
			},
		})
	})
	requestBandNameFilter := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?main_band__name=test", nil)
	assertLookupAllowed(t, site, "concert", "main_band__sign_date", "?", requestBandNameFilter, true)
	assertLookupAllowed(t, site, "concert", "main_band__name", "?", requestBandNameFilter, false)
	requestWithSuperuser := mockRequest(t, &auth.User{ID: 1, IsActive: true, IsSuperuser: true})
	assertLookupAllowed(t, site, "concert", "main_band__sign_date", "?", requestWithSuperuser, true)
	assertLookupAllowed(t, site, "concert", "main_band__name", "?", requestWithSuperuser, true)
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_field_arguments
func TestModelAdminFieldArguments(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		for _, change := range []bool{false, true} {
			resp := bandAdminPage(t, db, admin.ModelAdmin{Fields: []any{"name"}}, change)
			assertFormInputs(t, resp, "name")
			if n := strings.Count(string(resp.Body), `<fieldset class="module aligned`); n != 1 {
				t.Errorf("page has %d fieldsets, want 1", n)
			}
		}
	})
}

// contextFormFields returns the fields of the context form of resp,
// Django's list(form.base_fields).
func contextFormFields(t *testing.T, resp *djangotest.Response) []string {
	t.Helper()
	form, ok := forms.FormOf(ctxVal(t, resp, "form"))
	if !ok {
		t.Fatal("the context form is not a form")
	}
	return form.FieldNames()
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_field_arguments_restricted_on_form
//
// Go: a Go slice has no tuple form, so the case of exclude as a tuple is
// the case of exclude as a list.
func TestModelAdminFieldArgumentsRestrictedOnForm(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		// Using `fields`.
		for _, change := range []bool{false, true} {
			resp := bandAdminPage(t, db, admin.ModelAdmin{Fields: []any{"name"}}, change)
			djangotest.AssertEqual(t, contextFormFields(t, resp), []string{"name"})
		}

		// Using `fieldsets`.
		for _, change := range []bool{false, true} {
			resp := bandAdminPage(t, db, admin.ModelAdmin{Fieldsets: []admin.Fieldset{{Fields: []any{"name"}}}}, change)
			djangotest.AssertEqual(t, contextFormFields(t, resp), []string{"name"})
		}

		// Using `exclude`.
		resp := bandAdminPage(t, db, admin.ModelAdmin{ExcludeFields: []string{"bio"}}, false)
		djangotest.AssertEqual(t, contextFormFields(t, resp), []string{"name", "sign_date"})

		// Using `fields` and `exclude`.
		resp = bandAdminPage(t, db, admin.ModelAdmin{Fields: []any{"name", "bio"}, ExcludeFields: []string{"bio"}}, false)
		djangotest.AssertEqual(t, contextFormFields(t, resp), []string{"name"})
	})
}

// No Go counterpart: tests/modeladmin/tests.py::ModelAdminTests.test_formset_exclude_kwarg_override
// No Go counterpart: tests/modeladmin/tests.py::ModelAdminTests.test_regression_for_ticket_15820
//
// They override get_formset to change the keyword arguments of the formset
// factory. The Go admin has no such hook: GetExclude, GetFields,
// GetFieldsets and FormOptions configure the forms of an inline.

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_raw_id_fields_widget_override
//
// Go: Django passes the widget to the formset factory in get_formset; the Go
// inline sets it with forms.WithWidget in FormOptions.
func TestModelAdminRawIDFieldsWidgetOverride(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		resp := bandAdminPage(t, db, admin.ModelAdmin{Inlines: []admin.Inline{
			admin.TabularInline[Band, Concert](admin.InlineModelAdmin{
				FKName:      "main_band",
				RawIDFields: []string{"opening_band"},
				FormOptions: []forms.ModelFormOption{forms.WithWidget("opening_band", forms.Select{})},
			}),
		}}, false)
		// Without the override this would be ForeignKeyRawIdWidget.
		djangotest.AssertContains(t, resp, `<select name="main_concerts-0-opening_band"`)
		djangotest.AssertNotContains(t, resp, `vForeignKeyRawIdAdminField`)
	})
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_queryset_override
//
// Go: Django's custom form sets the queryset of the field in __init__; the
// Go admin sets it with forms.WithQuerySet in FormOptions.
func TestModelAdminQuerysetOverride(t *testing.T) {
	// The two halves of the test run on fresh databases, as concertAddPage
	// creates its user and band.
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		band2 := mustCreate(t, db, &Band{Name: "The Beatles", SignDate: orm.Date{Year: 1962, Month: 1, Day: 1}})
		resp, band := concertAddPage(t, db, admin.ModelAdmin{})
		djangotest.AssertInHTML(t, fmt.Sprintf(`<div class="related-widget-wrapper" data-model-ref="band">`+
			`<select data-context="available-source" `+
			`name="main_band" id="id_main_band" required>`+
			`<option value="" selected>---------</option>`+
			`<option value="%d">The Beatles</option>`+
			`<option value="%d">The Doors</option>`+
			`</select></div>`, band2.ID, band.ID), string(resp.Body))
	})

	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		mustCreate(t, db, &Band{Name: "The Beatles", SignDate: orm.Date{Year: 1962, Month: 1, Day: 1}})
		resp, band := concertAddPage(t, db, admin.ModelAdmin{FormOptions: []forms.ModelFormOption{
			forms.WithQuerySet("main_band", orm.Query[Band](db).Filter("name", "The Doors")),
		}})
		djangotest.AssertInHTML(t, fmt.Sprintf(`<div class="related-widget-wrapper" data-model-ref="band">`+
			`<select data-context="available-source" `+
			`name="main_band" id="id_main_band" required>`+
			`<option value="" selected>---------</option>`+
			`<option value="%d">The Doors</option>`+
			`</select></div>`, band.ID), string(resp.Body))
	})
}

// bandContentType returns the content type of Band, Django's
// get_content_type_for_model.
func bandContentType(t *testing.T, db *orm.DB) contenttypes.ContentType {
	t.Helper()
	m, ok := db.Registry().ModelOf(Band{})
	if !ok {
		t.Fatal("Band is not registered")
	}
	ct, err := contenttypes.GetForModel(t.Context(), db, m, contenttypes.ForConcreteModel(false))
	if err != nil {
		t.Fatalf("content type of Band: %v", err)
	}
	return ct
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_log_actions
//
// Go: the ModelAdmin has no log_addition or log_change; the admin records
// them with admin.LogActions, which takes the change message as text.
func TestModelAdminLogActions(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		band := mustCreate(t, db, &Band{Name: "The Doors", SignDate: orm.Date{Year: 1965, Month: 1, Day: 1}})
		user := createTestUser(t, db, "bill", "", false, false)
		contentType := bandContentType(t, db)
		for _, tc := range []struct {
			name    string
			flag    int16
			message string
		}{
			{"log_addition", admin.Addition, `[{"added": {}}]`},
			{"log_change", admin.Change, `[{"changed": {"fields": ["name", "bio"]}}]`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				created, err := admin.LogActions(ctx, db, user.ID, []any{band}, tc.flag, tc.message)
				if err != nil {
					t.Fatalf("LogActions: %v", err)
				}
				fetched, err := orm.Query[admin.LogEntry](db).Filter("action_flag", tc.flag).Latest(ctx, "id")
				if err != nil {
					t.Fatalf("latest entry: %v", err)
				}
				djangotest.AssertEqual(t, created[0].ID, fetched.ID)
				djangotest.AssertEqual(t, fetched.ActionFlag, tc.flag)
				djangotest.AssertEqual(t, fetched.ContentType.PK(), contentType.ID)
				djangotest.AssertEqual(t, *fetched.ObjectID, fmt.Sprint(band.ID))
				djangotest.AssertEqual(t, fetched.User.PK(), user.ID)
				djangotest.AssertEqual(t, fetched.ChangeMessage, tc.message)
				djangotest.AssertEqual(t, fetched.ObjectRepr, band.String())
			})
		}
	})
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_log_deletions
//
// Go: the ModelAdmin has no log_deletions; the admin records deletions with
// admin.LogActions.
func TestModelAdminLogDeletions(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		mustCreate(t, db, &Band{Name: "The Doors", SignDate: orm.Date{Year: 1965, Month: 1, Day: 1}})
		user := createTestUser(t, db, "akash", "", false, false)
		contentType := bandContentType(t, db)
		mustCreate(t, db, &Band{
			Name: "The Beatles", Bio: "A legendary rock band from Liverpool.",
			SignDate: orm.Date{Year: 1962, Month: 1, Day: 1},
		})
		mustCreate(t, db, &Band{
			Name: "Mohiner Ghoraguli", Bio: "A progressive rock band from Calcutta.",
			SignDate: orm.Date{Year: 1975, Month: 1, Day: 1},
		})
		bands, err := orm.Query[Band](db).OrderBy("-id").Limit(3).All(ctx)
		if err != nil {
			t.Fatalf("bands: %v", err)
		}
		djangotest.AssertEqual(t, len(bands), 3)
		objs := make([]any, len(bands))
		for i := range bands {
			objs[i] = &bands[i]
		}
		djangotest.AssertNumQueries(t, db, 1, func() {
			if _, err := admin.LogActions(ctx, db, user.ID, objs, admin.Deletion, ""); err != nil {
				t.Fatalf("LogActions: %v", err)
			}
		})
		logs, err := orm.Query[admin.LogEntry](db).Filter("action_flag", admin.Deletion).OrderBy("id").All(ctx)
		if err != nil {
			t.Fatalf("log entries: %v", err)
		}
		type logRow struct {
			userID, contentType             int64
			objectID, objectRepr, changeMsg string
			actionFlag                      int16
		}
		got := make([]logRow, 0, len(logs))
		for _, l := range logs {
			got = append(got, logRow{l.User.PK(), l.ContentType.PK(), *l.ObjectID, l.ObjectRepr, l.ChangeMessage, l.ActionFlag})
		}
		want := make([]logRow, 0, len(bands))
		for _, b := range bands {
			want = append(want, logRow{user.ID, contentType.ID, fmt.Sprint(b.ID), b.String(), "", admin.Deletion})
		}
		djangotest.AssertEqual(t, got, want)
	})
}

// deletedObjectsOfBand returns what deleting the band of
// ModelAdminTests.setUpTestData deletes, Django's
// ma.get_deleted_objects([self.band], request), with the admin ma of Band
// and a request of a superuser.
func deletedObjectsOfBand(t *testing.T, db *orm.DB, ma admin.ModelAdmin) (*admin.DeletedObjects, *admin.AdminSite, *Band) {
	t.Helper()
	band := mustCreate(t, db, &Band{Name: "The Doors", SignDate: orm.Date{Year: 1965, Month: 1, Day: 1}})
	user := createTestUser(t, db, "bob", "test", true, true)
	site := checkSite(t, db, func(site *admin.AdminSite) { admin.Register[Band](site, ma) })
	deleted, err := admin.GetDeletedObjects(site, "modeladmin", "band", mockRequest(t, user), []any{band})
	if err != nil {
		t.Fatalf("GetDeletedObjects: %v", err)
	}
	return deleted, site, band
}

// assertDeletedBand asserts that deleted lists the band alone, with a link
// to its change page, and counts one band.
func assertDeletedBand(t *testing.T, deleted *admin.DeletedObjects, band *Band) {
	t.Helper()
	if len(deleted.Items) != 1 || len(deleted.Items[0].Children) != 0 {
		t.Fatalf("Items = %#v, want the band alone", deleted.Items)
	}
	djangotest.AssertEqual(t, deleted.Items[0].HTML,
		fmt.Sprintf(`Band: <a href="/admin/modeladmin/band/%d/change/">The Doors</a>`, band.ID))
	djangotest.AssertEqual(t, deleted.ModelCount, []admin.DeletedModelCount{{Name: "bands", Count: 1}})
	djangotest.AssertEqual(t, len(deleted.Protected), 0)
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_get_deleted_objects
//
// Go: Django's site has no URLs in the URLconf of the test, so the band has
// no link; the Go site reverses its own URLs, so the band links to its
// change page.
func TestModelAdminGetDeletedObjects(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		deleted, _, band := deletedObjectsOfBand(t, db, admin.ModelAdmin{})
		assertDeletedBand(t, deleted, band)
		djangotest.AssertEqual(t, len(deleted.PermsNeeded), 0)
	})
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminTests.test_get_deleted_objects_with_custom_has_delete_permission
func TestModelAdminGetDeletedObjectsWithCustomHasDeletePermission(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		deleted, _, band := deletedObjectsOfBand(t, db, admin.ModelAdmin{
			HasDeletePermission: func(*http.Request, any) bool { return false },
		})
		assertDeletedBand(t, deleted, band)
		djangotest.AssertEqual(t, deleted.PermsNeeded, []string{"band"})
	})
}

// mockPermUser is the MockUser of Django's ModelAdminPermissionTests: it holds
// the permission perm and the module permissions of the app modeladmin.
type mockPermUser struct {
	*auth.User
	perm string
}

// HasPerm reports whether perm is the permission of u.
func (u mockPermUser) HasPerm(_ context.Context, _ *orm.DB, perm string) (bool, error) {
	return perm == u.perm, nil
}

// HasModulePerms reports whether appLabel is modeladmin.
func (u mockPermUser) HasModulePerms(_ context.Context, _ *orm.DB, appLabel string) (bool, error) {
	return appLabel == "modeladmin", nil
}

// mockPermUsers are the MockViewUser, MockAddUser, MockChangeUser and
// MockDeleteUser of Django's ModelAdminPermissionTests.
var mockPermUsers = []struct {
	name string
	perm string
}{
	{"MockViewUser", "modeladmin.view_band"},
	{"MockAddUser", "modeladmin.add_band"},
	{"MockChangeUser", "modeladmin.change_band"},
	{"MockDeleteUser", "modeladmin.delete_band"},
}

// assertModelPermission asserts the permission perm ("add", "change",
// "delete", "view" or "module") that the admin of the model app.slug of
// site gives each of mockPermUsers, in order.
func assertModelPermission(t *testing.T, site *admin.AdminSite, app, slug, perm string, want ...bool) {
	t.Helper()
	for i, pu := range mockPermUsers {
		r := mockRequest(t, mockPermUser{User: &auth.User{ID: 1, IsActive: true}, perm: pu.perm})
		if got := admin.ModelPermissions(site, app, slug, r)[perm]; got != want[i] {
			t.Errorf("%s: has_%s_permission = %v, want %v", pu.name, perm, got, want[i])
		}
	}
}

// permSite returns a site with the default admins of Band and of
// auth.Group, a model of another app.
func permSite(t *testing.T) *admin.AdminSite {
	t.Helper()
	db := djangotest.NewDB(t, modeladminCheckModels()...)
	return checkSite(t, db, func(site *admin.AdminSite) {
		admin.Register[Band](site, admin.ModelAdmin{})
		admin.Register[auth.Group](site, admin.ModelAdmin{})
	})
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminPermissionTests.test_has_view_permission
func TestModelAdminHasViewPermission(t *testing.T) {
	assertModelPermission(t, permSite(t), "modeladmin", "band", "view", true, false, true, false)
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminPermissionTests.test_has_add_permission
func TestModelAdminHasAddPermission(t *testing.T) {
	assertModelPermission(t, permSite(t), "modeladmin", "band", "add", false, true, false, false)
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminPermissionTests.test_has_change_permission
func TestModelAdminHasChangePermission(t *testing.T) {
	assertModelPermission(t, permSite(t), "modeladmin", "band", "change", false, false, true, false)
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminPermissionTests.test_has_delete_permission
func TestModelAdminHasDeletePermission(t *testing.T) {
	assertModelPermission(t, permSite(t), "modeladmin", "band", "delete", false, false, false, true)
}

// Ported from Django: tests/modeladmin/tests.py::ModelAdminPermissionTests.test_has_module_permission
//
// Go: Django changes the app label of the ModelAdmin to "anotherapp"; the
// Go port asks the admin of auth.Group, a model of another app.
func TestModelAdminHasModulePermission(t *testing.T) {
	site := permSite(t)
	assertModelPermission(t, site, "modeladmin", "band", "module", true, true, true, true)
	assertModelPermission(t, site, "auth", "group", "module", false, false, false, false)
}
