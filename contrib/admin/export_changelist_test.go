package admin

import (
	"context"
	"net/http"

	"github.com/oliverhaas/djangogo/views"
)

// TestChangeList is the changelist of one request, Django's ChangeList
// after get_results, for external tests.
type TestChangeList struct {
	cl *changeList
	r  *http.Request
	// ResultCount is the number of rows that match the filters and the
	// search.
	ResultCount int
	// Distinct reports whether the query of the rows is distinct.
	Distinct bool
	// ResultList holds the rows of the current page.
	ResultList []any
	// ListFilter is the list_filter of the request.
	ListFilter []any
	// SearchFields is the search_fields of the request.
	SearchFields []string
	// Paginator is the paginator of the rows, Django's cl.paginator.
	Paginator *views.Paginator[any]
}

// GetChangeList builds the changelist of the model app.slug of site for r
// and loads its results, Django's get_changelist_instance followed by
// get_results, for external tests.
func GetChangeList(site *AdminSite, app, slug string, r *http.Request) (*TestChangeList, error) {
	e := testEntry(site, app, slug)
	cl, err := site.buildChangeList(r, e, site.allowedActions(r, e))
	if err != nil {
		return nil, err
	}
	if err := cl.loadResults(r); err != nil {
		return nil, err
	}
	return &TestChangeList{
		cl:           cl,
		r:            r,
		ResultCount:  cl.resultCount,
		Distinct:     cl.filteredSpec.distinct,
		ResultList:   cl.objects,
		ListFilter:   e.listFilter(r),
		SearchFields: cl.searchFields,
		Paginator:    cl.paginator,
	}, nil
}

// All returns every row of the changelist query, Django's cl.queryset.
func (t *TestChangeList) All(ctx context.Context) ([]any, error) {
	return t.cl.entry.ops.query(ctx, t.cl.filteredSpec)
}

// Count counts the rows of the changelist query, Django's
// cl.queryset.count().
func (t *TestChangeList) Count(ctx context.Context) (int64, error) {
	return t.cl.entry.ops.count(ctx, t.cl.filteredSpec)
}

// Delete deletes the rows of the changelist query, Django's
// cl.queryset.delete().
func (t *TestChangeList) Delete(ctx context.Context) (int64, error) {
	return t.cl.entry.ops.deleteSpec(ctx, t.cl.filteredSpec)
}

// OrderingFieldColumns returns the sorted columns by their index in
// list_display, counting the action checkbox, and "asc" or "desc", Django's
// get_ordering_field_columns.
func (t *TestChangeList) OrderingFieldColumns() map[int]string {
	out := map[int]string{}
	for _, c := range t.cl.orderingFieldColumns(t.r) {
		out[c.index] = c.dir
	}
	return out
}
