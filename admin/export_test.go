package admin

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/oliverhaas/djangogo/orm"
)

// TestOps exposes the unexported modelOps closures to external tests so the
// type-erased CRUD operations can be exercised directly. It exists only in test
// builds.
type TestOps struct {
	ops modelOps
}

// OpsFor builds the type-erased operations for model T against db, mirroring what
// Register[T] captures, and wraps them for external tests.
func OpsFor[T any](db *orm.DB) TestOps {
	m, ok := db.Registry().ModelOf(*new(T))
	if !ok {
		panic("admin: OpsFor: no model registered")
	}
	return TestOps{ops: buildOps[T](db, m)}
}

// NewPtr returns a fresh *T as an any.
func (t TestOps) NewPtr() any { return t.ops.newPtr() }

// All returns every row ordered by ordering, as []any of *T.
func (t TestOps) All(ctx context.Context, ordering []string) ([]any, error) {
	return t.ops.all(ctx, ordering)
}

// Get returns the *T of the default manager with the given primary key, or
// orm.ErrDoesNotExist.
func (t TestOps) Get(ctx context.Context, pk int64) (any, error) {
	return t.ops.get(ctx, querySpec{}, pk)
}

// Create inserts obj (a *T).
func (t TestOps) Create(ctx context.Context, obj any) error {
	return t.ops.create(ctx, obj)
}

// Update writes obj's fields onto the row with the given primary key.
func (t TestOps) Update(ctx context.Context, pk int64, obj any) error {
	return t.ops.update(ctx, pk, obj)
}

// Del removes the row with the given primary key.
func (t TestOps) Del(ctx context.Context, pk int64) error {
	return t.ops.del(ctx, nil, pk)
}

// Queryset returns the rows that the ModelAdmin of the model app.slug of site
// gives r, Django's ModelAdmin.get_queryset: the rows of GetQueryset,
// filtered by GetQuerysetFilter and ordered by GetOrdering, Ordering or
// OrderingExprs when the queryset has no ordering of its own.
func Queryset(ctx context.Context, site *AdminSite, app, slug string, r *http.Request) ([]any, error) {
	e := site.byKey[entryKey{app: app, slug: slug}]
	spec, ordering, err := e.rootSpec(r)
	if err != nil {
		return nil, err
	}
	spec.ordering = ordering
	return e.ops.query(ctx, spec)
}

// DeterministicOrdering returns ordering as the changelist of the model
// app.slug of site completes it, Django's
// ChangeList._get_deterministic_ordering.
func DeterministicOrdering(site *AdminSite, app, slug string, ordering []any) []any {
	return deterministicOrdering(site.byKey[entryKey{app: app, slug: slug}].ops, ordering)
}

// AddPreservedFilters returns u with the preserved filters added for the model
// app.slug of site, as Django's add_preserved_filters template tag.
func AddPreservedFilters(site *AdminSite, app, slug, u, preserved string) string {
	return site.addPreservedFilters(site.byKey[entryKey{app: app, slug: slug}], u, preserved, nil, false, "")
}

// EditedObjectPKs returns the primary keys that data submits for the formset
// with prefix on the changelist of the model app.slug of site, Django's
// ModelAdmin._get_edited_object_pks.
func EditedObjectPKs(site *AdminSite, app, slug string, data url.Values, prefix string) []string {
	e := site.byKey[entryKey{app: app, slug: slug}]
	return editedObjectPKs(data, prefix, e.model.PrimaryKey().Attr)
}

// ListEditableCount counts the rows that the changelist of the model
// app.slug of site binds to the formset with prefix for data, Django's
// ModelAdmin._get_list_editable_queryset(...).count().
func ListEditableCount(ctx context.Context, site *AdminSite, app, slug string, data url.Values, prefix string) (int64, error) {
	e := site.byKey[entryKey{app: app, slug: slug}]
	spec := listEditableSpec(e, querySpec{}, editedObjectPKs(data, prefix, e.model.PrimaryKey().Attr))
	return e.ops.count(ctx, spec)
}

// ViewOnSiteURL returns the URL of the "View on site" link of obj on the
// change page of the model app.slug of site, Django's
// ModelAdmin.get_view_on_site_url.
func ViewOnSiteURL(ctx context.Context, site *AdminSite, app, slug string, obj any) string {
	e := site.byKey[entryKey{app: app, slug: slug}]
	return site.viewOnSiteURL(ctx, e, e.admin.ViewOnSite, e.admin.ViewOnSiteURL, obj)
}

// ChangeListError returns the error of building the changelist of the model
// app.slug of site for r, the exception of Django's
// ModelAdmin.get_changelist_instance.
func ChangeListError(site *AdminSite, app, slug string, r *http.Request) error {
	e := site.byKey[entryKey{app: app, slug: slug}]
	_, err := site.buildChangeList(r, e, site.allowedActions(r, e))
	return err
}

// ErrIncorrectLookup is errIncorrectLookup for external tests.
var ErrIncorrectLookup = errIncorrectLookup

// DateHierarchyBounds returns the range that the date hierarchy parameters of
// field in params select, the bounded lookup parameters of Django's
// ChangeList.get_filters.
func DateHierarchyBounds(ctx context.Context, params url.Values, field string) (from, to time.Time, err error) {
	from, to, _, err = dateHierarchyBounds(params, field, currentZone(ctx))
	return from, to, err
}

// URLParamsFromLookups returns the query parameters of the lookups of cond,
// Django's url_params_from_lookup_dict.
func URLParamsFromLookups(cond orm.Cond) map[string]string {
	return urlParamsFromLookups(cond).values
}

// LookupAllowed reports whether the changelist of the model app.slug of site
// accepts the query parameter lookup=value from r, Django's
// ModelAdmin.lookup_allowed with the list filters of get_list_filter.
func LookupAllowed(site *AdminSite, app, slug, lookup, value string, r *http.Request) bool {
	e := site.byKey[entryKey{app: app, slug: slug}]
	return lookupAllowed(e, lookup, value, e.listFilter(r))
}

// ModelPermissions returns what r may do with the model app.slug of site:
// "add", "change", "delete" and "view" of Django's
// ModelAdmin.get_model_perms, and "module" of has_module_permission.
func ModelPermissions(site *AdminSite, app, slug string, r *http.Request) map[string]bool {
	e := site.byKey[entryKey{app: app, slug: slug}]
	perms := e.modelPerms(site, r)
	perms["module"] = e.hasModulePermission(site, r)
	return perms
}

// GetDeletedObjects returns what deleting objs of the model app.slug of site
// deletes or what blocks it for r, Django's ModelAdmin.get_deleted_objects.
func GetDeletedObjects(site *AdminSite, app, slug string, r *http.Request, objs []any) (*DeletedObjects, error) {
	return site.getDeletedObjects(r, site.byKey[entryKey{app: app, slug: slug}], objs)
}
