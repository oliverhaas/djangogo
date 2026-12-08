package admin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/oliverhaas/djangogo/contrib/messages"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// Changelist query parameter names, matching django.contrib.admin.views.main.
const (
	allVar         = "all"
	orderVar       = "o"
	pageVar        = "p"
	searchVar      = "q"
	errorFlag      = "e"
	isPopupVar     = "_popup"
	sourceModelVar = "_source_model"
	toFieldVar     = "_to_field"
	isFacetsVar    = "_facets"
)

// defaultListPerPage and defaultListMaxShowAll mirror Django's ModelAdmin defaults.
const (
	defaultListPerPage    = 100
	defaultListMaxShowAll = 200
)

// ignoredFilterParams are query parameters excluded from filter lookup handling.
var ignoredFilterParams = []string{
	allVar,
	orderVar,
	searchVar,
	isFacetsVar,
	isPopupVar,
	sourceModelVar,
	toFieldVar,
}

// changeList holds the resolved state of one changelist request (Django's
// django.contrib.admin.views.main.ChangeList).
type changeList struct {
	site  *AdminSite
	entry *entry

	listDisplay      []resolvedColumn
	listDisplayLinks map[string]bool
	noLinks          bool
	listEditable     []string
	hasActions       bool
	sortableBy       map[string]bool
	sortableRestrict bool
	searchFields     []string
	searchHelpText   string
	listPerPage      int
	listMaxShowAll   int

	params       map[string]string
	filterParams url.Values

	query   string
	pageNum int
	showAll bool
	isPopup bool
	// toField is the _to_field parameter, the field whose value a popup
	// gives its opener; "" is the primary key.
	toField          string
	preservedFilters string
	filterSpecs      []filterSpec
	// appliedFilters are the filters that filter the changelist, and
	// otherConds the conditions of the date hierarchy, the other lookup
	// parameters, and the search.
	appliedFilters []appliedFilter
	otherConds     []orm.Cond
	// addFacets shows the facet counts, and isFacetsOptional the links
	// that toggle them.
	addFacets         bool
	isFacetsOptional  bool
	hasFilters        bool
	hasActiveFilters  bool
	clearAllFiltersQS string
	// dateHierarchyPath is the normalized DateHierarchy path, and
	// dateHierarchyField its date or datetime field, nil without one.
	dateHierarchyPath  string
	dateHierarchyField *orm.Field
	baseSpec           querySpec
	// rootOrdering is the ordering of the rows of baseSpec, which the
	// ordering of the changelist ends with, as in Django.
	rootOrdering        []any
	filteredSpec        querySpec
	resultCount         int
	fullResultCount     int
	showFullResultCount bool
	canShowAll          bool
	multiPage           bool
	showAdminActions    bool
	pageRange           []any
	objects             []any
	// paginator is the paginator of the rows, from ModelAdmin.GetPaginator
	// or views.NewPaginator.
	paginator *views.Paginator[any]
}

// orderedCol records an active sort column index and direction ("asc" or "desc").
type orderedCol struct {
	index int
	dir   string
}

// emptyValue returns e's effective empty-value display string.
func (e *entry) emptyValue(s *AdminSite) string {
	if e.admin.EmptyValueDisplay != "" {
		return e.admin.EmptyValueDisplay
	}
	return s.emptyValue()
}

// listPerPage returns e's configured ListPerPage or Django's default (100).
func (e *entry) listPerPage() int {
	if e.admin.ListPerPage > 0 {
		return e.admin.ListPerPage
	}
	return defaultListPerPage
}

// listMaxShowAll returns e's configured ListMaxShowAll or Django's default (200).
func (e *entry) listMaxShowAll() int {
	if e.admin.ListMaxShowAll > 0 {
		return e.admin.ListMaxShowAll
	}
	return defaultListMaxShowAll
}

// showFullResultCount returns e's ShowFullResultCount (default true).
func (e *entry) showFullResultCount() bool {
	if e.admin.ShowFullResultCount != nil {
		return *e.admin.ShowFullResultCount
	}
	return true
}

// actionsOnTop returns e's ActionsOnTop (default true).
func (e *entry) actionsOnTop() bool {
	if e.admin.ActionsOnTop != nil {
		return *e.admin.ActionsOnTop
	}
	return true
}

// actionsSelectionCounter returns e's ActionsSelectionCounter (default true).
func (e *entry) actionsSelectionCounter() bool {
	if e.admin.ActionsSelectionCounter != nil {
		return *e.admin.ActionsSelectionCounter
	}
	return true
}

// joins returns the relations that the changelist query for r joins and
// those it loads in one more query each, Django's apply_select_related.
// shown are the relations that the columns show. Without ListSelectRelated
// the query joins them; with it, the query joins its relations and loads
// the shown ones that no join covers, since a join of "a__b" loads "a" too.
func (e *entry) joins(r *http.Request, shown []string) (joined, loaded []string) {
	joined = e.admin.ListSelectRelated
	if e.admin.GetListSelectRelated != nil {
		joined = e.admin.GetListSelectRelated(r)
	}
	if joined == nil {
		return shown, nil
	}
	for _, p := range shown {
		if !slices.ContainsFunc(joined, func(j string) bool { return j == p || strings.HasPrefix(j, p+"__") }) {
			loaded = append(loaded, p)
		}
	}
	return joined, loaded
}

// rootSpec returns the query of the rows of e that the admin shows r,
// Django's ModelAdmin.get_queryset: the rows of GetQueryset, else of the
// default manager, filtered by GetQuerysetFilter. ordering is the ordering
// of those rows: the OrderBy terms of the queryset of GetQueryset, or, for
// the default manager, the ordering of the admin, else the OrderBy terms of
// the manager.
func (e *entry) rootSpec(r *http.Request) (spec querySpec, ordering []any, err error) {
	if e.admin.GetQueryset != nil {
		spec.base = e.admin.GetQueryset(r)
	}
	if ordering, err = e.ops.rootOrdering(spec.base); err != nil {
		return querySpec{}, nil, err
	}
	if spec.base == nil || len(ordering) == 0 {
		if own := adminOrdering(r, &e.admin, e.model, false); len(own) > 0 {
			ordering = own
		}
	}
	if e.admin.GetQuerysetFilter != nil {
		if c := e.admin.GetQuerysetFilter(r); c.String() != "(AND: )" {
			spec.filters = append(spec.filters, c)
		}
	}
	return spec, ordering, nil
}

// buildChangeList constructs and executes the changelist query for r and e.
func (s *AdminSite) buildChangeList(r *http.Request, e *entry, actions []Action) (*changeList, error) {
	ctx := r.Context()
	rawQuery := r.URL.Query()

	// Search query validation (reject NUL characters as Django's ChangeListSearchForm does).
	searchTerm := rawQuery.Get(searchVar)
	if strings.ContainsRune(searchTerm, 0) {
		_ = messages.Error(r, "Null characters are not allowed.")
		searchTerm = ""
	}

	pageNum := 1
	if pStr := rawQuery.Get(pageVar); pStr != "" {
		if n, err := strconv.Atoi(pStr); err == nil {
			pageNum = n
		}
	}

	_, showAll := rawQuery[allVar]
	_, isPopup := rawQuery[isPopupVar]

	filterParams := cloneValues(rawQuery)
	delete(filterParams, pageVar)
	delete(filterParams, errorFlag)

	params := make(map[string]string, len(filterParams))
	for k, vals := range filterParams {
		if len(vals) > 0 {
			params[k] = vals[len(vals)-1]
		}
	}

	// Resolve list_display.
	var rawDisplay []string
	if e.admin.GetListDisplay != nil {
		rawDisplay = e.admin.GetListDisplay(r)
	} else {
		rawDisplay = e.admin.ListDisplay
	}
	if len(rawDisplay) == 0 {
		rawDisplay = []string{"__str__"}
	}

	// Resolve list_display_links before prepending action_checkbox.
	var rawLinks []string
	var noLinks bool
	if e.admin.GetListDisplayLinks != nil {
		rawLinks = e.admin.GetListDisplayLinks(r, rawDisplay)
		noLinks = rawLinks != nil && len(rawLinks) == 0
	} else {
		rawLinks = e.admin.ListDisplayLinks
		noLinks = rawLinks != nil && len(rawLinks) == 0
	}
	linkSet := make(map[string]bool)
	if !noLinks {
		if len(rawLinks) > 0 {
			for _, l := range rawLinks {
				linkSet[l] = true
				linkSet[normalizeFieldPath(e.model, l)] = true
			}
		} else if len(rawDisplay) > 0 {
			linkSet[rawDisplay[0]] = true
			linkSet[normalizeFieldPath(e.model, rawDisplay[0])] = true
		}
	}

	hasActions := len(actions) > 0 && !isPopup
	cols := make([]resolvedColumn, 0, len(rawDisplay)+1)
	if hasActions {
		cb, _ := resolveDisplayColumn(e, "action_checkbox")
		cols = append(cols, cb)
	}
	for _, name := range rawDisplay {
		if col, ok := resolveDisplayColumn(e, name); ok {
			cols = append(cols, col)
		}
	}

	sortableBy := e.admin.SortableBy
	if e.admin.GetSortableBy != nil {
		sortableBy = e.admin.GetSortableBy(r)
	}
	var sortableSet map[string]bool
	sortableRestrict := sortableBy != nil
	if sortableRestrict {
		sortableSet = make(map[string]bool, len(sortableBy))
		for _, sb := range sortableBy {
			sortableSet[sb] = true
			sortableSet[normalizeFieldPath(e.model, sb)] = true
		}
	}

	searchFields := e.searchFields(r)

	listFilter := e.listFilter(r)

	// A popup edits nothing in place, as Django's ChangeList drops
	// list_editable there.
	var listEditable []string
	if !isPopup {
		listEditable = e.admin.ListEditable
	}

	baseSpec, rootOrdering, err := e.rootSpec(r)
	if err != nil {
		return nil, err
	}

	cl := &changeList{
		site:                s,
		entry:               e,
		listDisplay:         cols,
		listDisplayLinks:    linkSet,
		noLinks:             noLinks,
		listEditable:        listEditable,
		hasActions:          hasActions,
		sortableBy:          sortableSet,
		sortableRestrict:    sortableRestrict,
		searchFields:        searchFields,
		searchHelpText:      e.admin.SearchHelpText,
		listPerPage:         e.listPerPage(),
		listMaxShowAll:      e.listMaxShowAll(),
		params:              params,
		filterParams:        filterParams,
		query:               searchTerm,
		pageNum:             pageNum,
		showAll:             showAll,
		isPopup:             isPopup,
		toField:             rawQuery.Get(toFieldVar),
		preservedFilters:    s.preservedFilters(r, e),
		baseSpec:            baseSpec,
		rootOrdering:        rootOrdering,
		showFullResultCount: e.showFullResultCount(),
	}
	if cl.dateHierarchyField = dateHierarchyField(e); cl.dateHierarchyField != nil {
		cl.dateHierarchyPath = normalizeFieldPath(e.model, e.admin.DateHierarchy)
	}

	_, hasFacetsVar := rawQuery[isFacetsVar]
	cl.addFacets = e.admin.ShowFacets == ShowFacetsAlways || (e.admin.ShowFacets == ShowFacetsAllow && hasFacetsVar)
	cl.isFacetsOptional = e.admin.ShowFacets == ShowFacetsAllow

	// Build and apply filters.
	fr, err := s.buildFilters(ctx, r, e, cl, listFilter, baseSpec)
	if err != nil {
		return nil, err
	}
	remainingParams := fr.remaining
	cl.filterSpecs = fr.specs
	cl.appliedFilters = fr.applied
	cl.otherConds = fr.otherConds
	cl.hasFilters = len(fr.specs) > 0
	cl.hasActiveFilters = fr.hasActiveFilters

	// Build clear-all-filters link preserving remaining params and non-filter params.
	allFilterKeys := make([]string, 0, len(cl.getFiltersParams()))
	for k := range cl.getFiltersParams() {
		allFilterKeys = append(allFilterKeys, k)
	}
	newRem := make(map[string]any, len(remainingParams))
	for k, vals := range remainingParams {
		newRem[k] = vals
	}
	cl.clearAllFiltersQS = cl.getQueryString(newRem, allFilterKeys)

	joined, loaded := e.joins(r, selectRelatedForColumns(cols))
	// The objects of a generic foreign key column load with one query per
	// content type, where Django's lookup_field queries them row by row.
	for _, col := range cols {
		if col.gfk != nil {
			loaded = append(loaded, col.gfk.Attr)
		}
	}
	spec := querySpec{
		base:            baseSpec.base,
		filters:         append([]orm.Cond(nil), baseSpec.filters...),
		selectRelated:   joined,
		prefetchRelated: loaded,
		distinct:        fr.mayHaveDuplicates,
	}
	spec.filters = append(spec.filters, fr.conds()...)

	// Apply search terms.
	search := e.searchResults(r, searchFields, searchTerm)
	if search.Apply {
		spec.filters = append(spec.filters, search.Cond)
		cl.otherConds = append(cl.otherConds, search.Cond)
	}
	if search.MayHaveDuplicates {
		spec.distinct = true
	}

	// Apply ordering: ?o= -> ModelAdmin.GetOrdering/Ordering -> Model.Ordering -> -pk.
	spec.ordering = cl.resolveOrdering(r)
	if e.admin.GetChangelistQueryset != nil {
		qs := e.admin.GetChangelistQueryset(r, e.ops.querySet(spec))
		// A queryset of another model fails here.
		if _, err := e.ops.rootOrdering(qs); err != nil {
			return nil, err
		}
		spec = querySpec{base: qs}
	}
	cl.filteredSpec = spec

	return cl, nil
}

// loadResults executes pagination and loads the objects for the current page
// of the request r.
func (cl *changeList) loadResults(r *http.Request) error {
	ctx := r.Context()
	objList := &changelistObjectList{
		ops:  cl.entry.ops,
		spec: cl.filteredSpec,
	}
	var pag *views.Paginator[any]
	if cl.entry.admin.GetPaginator != nil {
		pag = cl.entry.admin.GetPaginator(r, objList, cl.listPerPage)
	} else {
		pag = views.NewPaginator[any](objList, cl.listPerPage)
	}
	cl.paginator = pag
	resultCount, err := pag.Count(ctx)
	if err != nil {
		return err
	}
	cl.resultCount = resultCount

	if cl.showFullResultCount {
		fullCount, err := cl.entry.ops.count(ctx, cl.baseSpec)
		if err != nil {
			return err
		}
		cl.fullResultCount = int(fullCount)
	}

	cl.canShowAll = resultCount <= cl.listMaxShowAll
	cl.multiPage = resultCount > cl.listPerPage
	cl.showAdminActions = !cl.showFullResultCount || cl.fullResultCount > 0

	if (cl.showAll && cl.canShowAll) || !cl.multiPage {
		objs, err := cl.entry.ops.query(ctx, cl.filteredSpec)
		if err != nil {
			return err
		}
		cl.objects = objs
	} else {
		page, err := pag.Page(ctx, cl.pageNum)
		if err != nil {
			if errors.Is(err, views.ErrInvalidPage) {
				return fmt.Errorf("%w: %w", errIncorrectLookup, err)
			}
			return err
		}
		cl.objects = page.ObjectList
	}

	paginationRequired := (!cl.showAll || !cl.canShowAll) && cl.multiPage
	if paginationRequired {
		pageRange, err := pag.GetElidedPageRange(ctx, cl.pageNum, views.DefaultOnEachSide, views.DefaultOnEnds)
		if err != nil {
			return err
		}
		cl.pageRange = pageRange
	}
	return nil
}

// facetSpec returns the query whose rows the facets of spec count, Django's
// ChangeList.get_queryset with exclude_parameters: the changelist query
// without the filters that read the same parameters as spec.
func (cl *changeList) facetSpec(spec filterSpec) querySpec {
	exclude := spec.ExpectedParameters()
	filters := slices.Clone(cl.baseSpec.filters)
	for _, a := range cl.appliedFilters {
		if !slices.Equal(a.spec.ExpectedParameters(), exclude) {
			filters = append(filters, a.cond)
		}
	}
	filters = append(filters, cl.otherConds...)
	return querySpec{base: cl.baseSpec.base, filters: filters, distinct: cl.filteredSpec.distinct}
}

// filterContext returns the template context of the sidebar filters, with
// the facet counts when the changelist shows them.
func (cl *changeList) filterContext(ctx context.Context) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(cl.filterSpecs))
	for _, spec := range cl.filterSpecs {
		var counts map[string]int64
		if cl.addFacets {
			var err error
			if counts, err = cl.entry.ops.facetCounts(ctx, cl.facetSpec(spec), spec.Facets()); err != nil {
				return nil, err
			}
		}
		choices := spec.Choices(cl, counts)
		chMaps := make([]map[string]any, len(choices))
		for i, ch := range choices {
			chMaps[i] = map[string]any{
				"selected":     ch.Selected,
				"query_string": ch.QueryString,
				"display":      ch.Display,
			}
		}
		specCtx := map[string]any{
			"title":   spec.Title(),
			"choices": chMaps,
		}
		if ts, ok := spec.(*templatedSpec); ok {
			specCtx["template"] = ts.template
		}
		out = append(out, specCtx)
	}
	return out, nil
}

// changelistObjectList adapts modelOps + querySpec to views.ObjectList[any].
type changelistObjectList struct {
	ops  modelOps
	spec querySpec
}

func (l *changelistObjectList) Count(ctx context.Context) (int, error) {
	n, err := l.ops.count(ctx, l.spec)
	return int(n), err
}

func (l *changelistObjectList) Slice(ctx context.Context, offset, limit int) ([]any, error) {
	s := l.spec
	s.offset = offset
	if limit == 0 {
		s.limitZero = true
	} else {
		s.limit = limit
	}
	return l.ops.query(ctx, s)
}

// getFiltersParams returns a copy of filterParams with ignoredFilterParams removed.
func (cl *changeList) getFiltersParams() url.Values {
	out := cloneValues(cl.filterParams)
	for _, ig := range ignoredFilterParams {
		delete(out, ig)
	}
	return out
}

// getQueryString builds a sorted query string starting with "?" based on the
// current changelist filterParams, removing any keys prefixed by entries in
// remove and setting/deleting entries from newParams (nil deletes a key).
func (cl *changeList) getQueryString(newParams map[string]any, remove []string) string {
	p := cloneValues(cl.filterParams)
	for _, r := range remove {
		for k := range p {
			if strings.HasPrefix(k, r) {
				delete(p, k)
			}
		}
	}
	for k, v := range newParams {
		if v == nil {
			delete(p, k)
			continue
		}
		switch tv := v.(type) {
		case []string:
			p[k] = slices.Clone(tv)
		case string:
			p[k] = []string{tv}
		default:
			p[k] = []string{fmt.Sprint(tv)}
		}
	}
	return "?" + p.Encode()
}

// defaultOrdering returns ModelAdmin.GetOrdering, Ordering or OrderingExprs,
// else Model.Ordering().
func (cl *changeList) defaultOrdering(r *http.Request) []any {
	return adminOrdering(r, &cl.entry.admin, cl.entry.model, true)
}

// adminOrdering returns the ordering that admin gives the rows of m for r,
// Django's ModelAdmin.get_ordering: GetOrdering when it is set, else Ordering
// or OrderingExprs. For the changelist an empty GetOrdering falls back to
// Ordering or OrderingExprs, and those to the default ordering of m, as in
// Django's ChangeList.get_ordering. A key is normalized to its field path.
func adminOrdering(r *http.Request, admin *ModelAdmin, m *orm.Model, changelist bool) []any {
	var raw []any
	custom := admin.GetOrdering != nil && r != nil
	if custom {
		for _, k := range admin.GetOrdering(r) {
			raw = append(raw, k)
		}
	}
	if !custom || (changelist && len(raw) == 0) {
		for _, k := range admin.Ordering {
			raw = append(raw, k)
		}
		if len(raw) == 0 {
			raw = admin.OrderingExprs
		}
	}
	if len(raw) == 0 && changelist {
		raw = m.Ordering()
	}
	if len(raw) == 0 {
		return nil
	}
	out := make([]any, len(raw))
	for i, term := range raw {
		if key, ok := term.(string); ok {
			term = normalizeFieldPath(m, key)
		}
		out[i] = term
	}
	return out
}

// columnOrderExpr returns the ordering term of a column that sorts by expr,
// as Django's ChangeList.get_ordering reads an expression in
// admin_order_field: an OrderExpr is reversed for a descending sort, and any
// other expression is ordered ascending or descending.
func columnOrderExpr(expr any, desc bool) any {
	switch v := expr.(type) {
	case orm.OrderExpr:
		if desc {
			return v.Reverse()
		}
		return v
	case orm.Expr:
		if desc {
			return v.Desc()
		}
		return v.Asc()
	}
	return expr
}

// orderingFieldName returns the field key of an ordering term and whether it
// is descending, Django's reading of a term in
// ChangeList.get_ordering_field_columns: a key, an F expression or an
// OrderExpr or OrderBy of one. It returns false for any other expression.
func orderingFieldName(term any) (string, bool, bool) {
	if e, ok := term.(orm.Expr); ok {
		if o, ordered := e.Ordered(); ordered {
			term = o
		}
	}
	switch v := term.(type) {
	case string:
		bare, desc := strings.CutPrefix(v, "-")
		return bare, desc, true
	case orm.Expr:
		name, ok := v.FieldName()
		return name, false, ok
	case orm.OrderExpr:
		name, ok := v.Expr().FieldName()
		return name, v.Descending(), ok
	}
	return "", false, false
}

// resolveOrdering computes the final ORM OrderBy slice for the changelist:
// ?o= overrides default ordering, and "-pk" is appended unless the ordering
// is total (see deterministicOrdering).
func (cl *changeList) resolveOrdering(r *http.Request) []any {
	var ordering []any
	if oParam, ok := cl.params[orderVar]; ok && oParam != "" {
		for _, token := range strings.Split(oParam, ".") {
			pfx := ""
			idxStr := token
			if strings.HasPrefix(token, "-") {
				pfx = "-"
				idxStr = token[1:]
			}
			idx, err := strconv.Atoi(idxStr)
			if err != nil || idx < 0 || idx >= len(cl.listDisplay) {
				continue
			}
			if expr := cl.listDisplay[idx].orderExpr; expr != nil {
				ordering = append(ordering, columnOrderExpr(expr, pfx == "-"))
				continue
			}
			orderField := cl.listDisplay[idx].orderField
			if orderField == "" {
				continue
			}
			if pfx == "-" && strings.HasPrefix(orderField, "-") {
				ordering = append(ordering, strings.TrimPrefix(orderField, "-"))
			} else {
				ordering = append(ordering, pfx+orderField)
			}
		}
	} else {
		ordering = cl.defaultOrdering(r)
	}
	// Add the ordering of the root queryset, as Django's get_ordering adds
	// queryset.query.order_by; Django's compiler drops a repeated term.
	for _, term := range cl.rootOrdering {
		if !slices.ContainsFunc(ordering, func(o any) bool { return reflect.DeepEqual(o, term) }) {
			ordering = append(ordering, term)
		}
	}
	return deterministicOrdering(cl.entry.ops, ordering)
}

// deterministicOrdering returns ordering, with "-pk" appended unless it
// decides the position of every row, Django's
// ChangeList._get_deterministic_ordering.
func deterministicOrdering(ops modelOps, ordering []any) []any {
	if ops.totallyOrdered(ordering) {
		return ordering
	}
	return append(slices.Clip(ordering), "-pk")
}

// orderingFieldColumns returns the active ordered columns in priority order,
// matching Django's ChangeList.get_ordering_field_columns.
func (cl *changeList) orderingFieldColumns(r *http.Request) []orderedCol {
	var out []orderedCol
	seen := make(map[int]bool)

	if oParam, hasO := cl.params[orderVar]; !hasO {
		for _, term := range cl.defaultOrdering(r) {
			bare, desc, ok := orderingFieldName(term)
			if !ok {
				continue
			}
			bare = normalizeFieldPath(cl.entry.model, bare)
			dir := "asc"
			if desc {
				dir = "desc"
			}
			for i, col := range cl.listDisplay {
				if col.orderField == bare && !seen[i] {
					seen[i] = true
					out = append(out, orderedCol{index: i, dir: dir})
					break
				}
			}
		}
	} else if oParam != "" {
		for _, token := range strings.Split(oParam, ".") {
			dir := "asc"
			idxStr := token
			if strings.HasPrefix(token, "-") {
				dir = "desc"
				idxStr = token[1:]
			}
			idx, err := strconv.Atoi(idxStr)
			if err != nil || idx < 0 || idx >= len(cl.listDisplay) || seen[idx] {
				continue
			}
			seen[idx] = true
			out = append(out, orderedCol{index: idx, dir: dir})
		}
	}
	return out
}

// isColumnSortable reports whether col is sortable under ModelAdmin.SortableBy
// and column metadata.
func (cl *changeList) isColumnSortable(col resolvedColumn) bool {
	if col.isActionCheckbox || (col.orderField == "" && col.orderExpr == nil) {
		return false
	}
	if !cl.sortableRestrict {
		return true
	}
	return cl.sortableBy[col.rawName] || cl.sortableBy[col.cssName]
}

// resultHeaders builds the header template dictionaries matching Django's
// templatetags/admin_list.py::result_headers.
func (cl *changeList) resultHeaders(r *http.Request) ([]map[string]any, int) {
	activeOrder := cl.orderingFieldColumns(r)
	orderDir := make(map[int]string, len(activeOrder))
	orderPrio := make(map[int]int, len(activeOrder))
	for pos, oc := range activeOrder {
		orderDir[oc.index] = oc.dir
		orderPrio[oc.index] = pos + 1
	}

	makeParam := func(dir string, idx int) string {
		if dir == "desc" {
			return "-" + strconv.Itoa(idx)
		}
		return strconv.Itoa(idx)
	}

	headers := make([]map[string]any, 0, len(cl.listDisplay))
	numSorted := 0

	for i, col := range cl.listDisplay {
		if col.isActionCheckbox {
			headers = append(headers, map[string]any{
				"is_action_checkbox": true,
				"sortable":           false,
				"sorted":             false,
				"sort_priority":      0,
				"class_attrib":       ` class="action-checkbox-column"`,
				"text":               `<input type="checkbox" id="action-toggle" aria-label="Select all objects on this page for an action">`,
			})
			continue
		}

		if !cl.isColumnSortable(col) {
			headers = append(headers, map[string]any{
				"is_action_checkbox": false,
				"sortable":           false,
				"sorted":             false,
				"sort_priority":      0,
				"class_attrib":       fmt.Sprintf(` class="column-%s"`, forms.Escape(col.cssName)),
				"text":               col.label,
			})
			continue
		}

		classes := []string{"sortable", "column-" + col.cssName}
		dir, isSorted := orderDir[i]
		prio := 0
		newDir := "asc"
		if isSorted {
			numSorted++
			prio = orderPrio[i]
			classes = append(classes, "sorted", dir+"ending")
			if dir == "asc" {
				newDir = "desc"
			}
		}

		var oPrimary, oRemove, oToggle []string
		for _, oc := range activeOrder {
			if oc.index == i {
				p := makeParam(newDir, oc.index)
				oPrimary = append([]string{p}, oPrimary...)
				oToggle = append(oToggle, p)
			} else {
				p := makeParam(oc.dir, oc.index)
				oPrimary = append(oPrimary, p)
				oToggle = append(oToggle, p)
				oRemove = append(oRemove, p)
			}
		}
		if !isSorted {
			oPrimary = append([]string{makeParam(newDir, i)}, oPrimary...)
		}

		headers = append(headers, map[string]any{
			"is_action_checkbox": false,
			"sortable":           true,
			"sorted":             isSorted,
			"ascending":          dir == "asc",
			"sort_priority":      prio,
			"url_primary":        cl.getQueryString(map[string]any{orderVar: strings.Join(oPrimary, ".")}, nil),
			"url_remove":         cl.getQueryString(map[string]any{orderVar: strings.Join(oRemove, ".")}, nil),
			"url_toggle":         cl.getQueryString(map[string]any{orderVar: strings.Join(oToggle, ".")}, nil),
			"class_attrib":       fmt.Sprintf(` class="%s"`, forms.Escape(strings.Join(classes, " "))),
			"text":               col.label,
		})
	}
	return headers, numSorted
}

// buildRows renders every row's table cells as pre-escaped HTML strings
// matching Django's items_for_result, and the hidden primary keys of the
// forms of list_editable (Django's result_hidden_fields). Row i shows the
// editable fields of rowForms[i] when there is one. It returns the error of
// a model method that a column shows.
func (cl *changeList) buildRows(ctx context.Context, rowForms []*forms.Form) ([]map[string]any, []any, []string, error) {
	loc := currentZone(ctx)
	emptyVal := cl.entry.emptyValue(cl.site)
	rows := make([]map[string]any, len(cl.objects))
	pks := make([]any, len(cl.objects))
	var hidden []string
	pkName := ""
	if pkf := cl.entry.model.PrimaryKey(); pkf != nil {
		pkName = pkf.Attr
	}

	for i, obj := range cl.objects {
		var form *forms.Form
		if i < len(rowForms) {
			form = rowForms[i]
		}
		var pkField *forms.BoundField
		if form != nil {
			pkField = form.Field(pkName)
		}
		elem := reflect.ValueOf(obj).Elem()
		pk := pkOf(elem, cl.entry)
		pks[i] = pk
		// A GetURLs without the change route leaves the row without a link,
		// as Django's items_for_result does on NoReverseMatch.
		changeURL := cl.site.reverse(cl.entry.urlName("change"), quotePK(pk))
		if changeURL != "" {
			changeURL = cl.site.addPreservedFilters(cl.entry, changeURL, cl.preservedFilters, nil, false, "")
		}
		objLabel := orm.Label(cl.entry.model, obj)
		if objLabel == "" {
			objLabel = emptyVal
		}

		cellsHTML := make([]string, 0, len(cl.listDisplay))
		firstLink := true

		for _, col := range cl.listDisplay {
			if col.isActionCheckbox {
				aria := forms.Escape("Select this object for an action - " + orm.Label(cl.entry.model, obj))
				cell := fmt.Sprintf(
					`<td class="action-checkbox"><input type="checkbox" name="%s" value="%s" class="action-select" aria-label="%s"></td>`,
					ActionCheckboxName, forms.Escape(pkText(pk)), aria,
				)
				cellsHTML = append(cellsHTML, cell)
				continue
			}

			isLink := !cl.noLinks && (cl.listDisplayLinks[col.rawName] || cl.listDisplayLinks[col.cssName])
			valHTML, extraClasses, err := renderColumnCell(col, obj, cl.entry.model, emptyVal, isLink, loc)
			if err != nil {
				return nil, nil, nil, err
			}
			classes := make([]string, 0, 1+len(extraClasses))
			classes = append(classes, "field-"+col.cssName)
			classes = append(classes, extraClasses...)
			classAttr := forms.Escape(strings.Join(classes, " "))

			if isLink {
				tag := "td"
				if firstLink {
					tag = "th"
					firstLink = false
				}
				// A popup's link carries the value the opener's field takes.
				opener := ""
				if cl.isPopup {
					opener = ` data-popup-opener="` + forms.Escape(serializableValue(cl.entry, obj, cl.toField)) + `"`
				}
				linkHTML := valHTML
				if changeURL != "" {
					linkHTML = fmt.Sprintf(`<a href="%s"%s>%s</a>`, forms.Escape(changeURL), opener, valHTML)
				}
				cellsHTML = append(cellsHTML, fmt.Sprintf(`<%s class="%s">%s</%s>`, tag, classAttr, linkHTML, tag))
			} else {
				if form != nil {
					name := formName(cl.entry.model, col.rawName)
					if bf := form.Field(name); bf != nil && (name != pkName || !bf.IsHidden()) {
						valHTML = bf.Errors().HTML() + bf.HTML()
					}
				}
				cellsHTML = append(cellsHTML, fmt.Sprintf(`<td class="%s">%s</td>`, classAttr, valHTML))
			}
		}
		if pkField != nil {
			if pkField.IsHidden() {
				hidden = append(hidden, pkField.HTML())
			} else {
				cellsHTML = append(cellsHTML, "<td>"+pkField.HTML()+"</td>")
			}
		}

		row := map[string]any{
			"pk":         pk,
			"label":      objLabel,
			"change_url": changeURL,
			"cells_html": cellsHTML,
			"colspan":    len(cellsHTML),
		}
		if form != nil {
			if errs := form.NonFieldErrors(); errs.Len() > 0 {
				row["non_field_errors"] = errs.HTML()
			}
		}
		rows[i] = row
	}
	return rows, pks, hidden, nil
}

// buildPageLinks formats cl.pageRange into template-ready pagination entries.
func (cl *changeList) buildPageLinks() []map[string]any {
	if len(cl.pageRange) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(cl.pageRange))
	for _, item := range cl.pageRange {
		switch v := item.(type) {
		case string:
			out = append(out, map[string]any{
				"is_ellipsis": true,
				"text":        v,
			})
		case int:
			if v == cl.pageNum {
				out = append(out, map[string]any{
					"is_current": true,
					"text":       strconv.Itoa(v),
					"href":       "",
				})
			} else {
				out = append(out, map[string]any{
					"is_current": false,
					"text":       strconv.Itoa(v),
					"href":       cl.getQueryString(map[string]any{pageVar: v}, nil),
				})
			}
		}
	}
	return out
}

// resetSearchURL returns the "?" link shown inside the search bar result count
// ("N results (M total)"), preserving _popup and _facets as Django does.
func (cl *changeList) resetSearchURL() string {
	var parts []string
	if cl.isPopup {
		parts = append(parts, isPopupVar+"=1")
	}
	if cl.addFacets {
		parts = append(parts, isFacetsVar)
	}
	return "?" + strings.Join(parts, "&")
}

// toFieldNamed returns the field of m that a page names through the
// _to_field parameter: the field with the attribute name name, or the
// relation whose column name is name, as Django's Options.get_field also
// finds a foreign key by its attname "parent_id".
func toFieldNamed(m *orm.Model, name string) (*orm.Field, bool) {
	if f, ok := m.FieldByAttr(name); ok {
		return f, true
	}
	if base, ok := strings.CutSuffix(name, "_id"); ok {
		if f, ok := m.FieldByAttr(base); ok && f.Rel != nil {
			return f, true
		}
	}
	return nil, false
}

// toFieldAllowed reports whether a page may reference the field called name
// of e through the _to_field parameter, Django's
// ModelAdmin.to_field_allowed.
func (s *AdminSite) toFieldAllowed(e *entry, name string) bool {
	f, ok := toFieldNamed(e.model, name)
	return ok && s.fieldReferenced(e, f)
}

// fieldReferenced reports whether a page may reference the field f of e:
// the primary key, which the URL of the change view shows anyway, the field
// of e that the through model of a many-to-many field of e refers to, and a
// field that a relation of a model registered on s, or of the model of one
// of their inlines, refers to. A generic relation refers to no field.
func (s *AdminSite) fieldReferenced(e *entry, f *orm.Field) bool {
	if f.PrimaryKey {
		return true
	}
	for _, mf := range e.model.ManyToMany() {
		if src := mf.Rel.SourceField; src != nil && src.Rel != nil && src.Rel.TargetKey().Attr == f.Attr {
			return true
		}
	}
	for _, m := range s.referringModels() {
		for _, rf := range slices.Concat(m.Relations(), m.ManyToMany()) {
			if refersTo(rf, e.model, f) {
				return true
			}
		}
	}
	return false
}

// referringModels returns the models registered on s and the models of
// their inlines.
func (s *AdminSite) referringModels() []*orm.Model {
	reg := s.db.Registry()
	var out []*orm.Model
	for _, e := range s.entries {
		out = append(out, e.model)
		for _, inline := range e.admin.Inlines {
			if inline.model == nil {
				continue
			}
			if m, ok := reg.ModelOf(reflect.Zero(inline.model).Interface()); ok {
				out = append(out, m)
			}
		}
	}
	return out
}

// refersTo reports whether the relation field rf refers to the field f of
// m, Django's remote_field.get_related_field() == field over the reverse
// relations of m and of its parents: rf targets m, the model m proxies or
// an ancestor of m, and its related field is f.
func refersTo(rf *orm.Field, m *orm.Model, f *orm.Field) bool {
	if rf.Rel == nil || rf.Rel.Target == nil {
		return false
	}
	target, concrete := rf.Rel.Target.ConcreteModel(), m.ConcreteModel()
	if target != concrete && !slices.Contains(concrete.Parents(), target) {
		return false
	}
	key := relatedField(rf)
	return key != nil && key.Attr == f.Attr
}

// relatedField returns the field of the target of the relation field f that
// the relation refers to, Django's remote_field.get_related_field(): the
// field of to_field, else the primary key, and for a many-to-many field the
// field that the foreign key of its through model to the target refers to.
func relatedField(f *orm.Field) *orm.Field {
	if f.Rel.Kind == orm.RelM2M {
		if tf := f.Rel.TargetField; tf != nil && tf.Rel != nil {
			return tf.Rel.TargetKey()
		}
	}
	return f.Rel.TargetKey()
}

// rejectToField answers 400 Bad Request and reports true when name is a
// _to_field value of e that toFieldAllowed refuses, Django's
// DisallowedModelAdminToField. Without this check a popup would show the
// values of any field.
func (s *AdminSite) rejectToField(w http.ResponseWriter, e *entry, name string) bool {
	if name == "" || s.toFieldAllowed(e, name) {
		return false
	}
	http.Error(w, "Bad Request", http.StatusBadRequest)
	return true
}

// changelist renders the model changelist view and dispatches bulk actions on POST.
func (s *AdminSite) changelist(w http.ResponseWriter, r *http.Request, e *entry) {
	if !e.hasViewOrChangePermission(s, r, nil) {
		forbidden(w)
		return
	}
	if s.rejectToField(w, e, r.URL.Query().Get(toFieldVar)) {
		return
	}

	actions := s.allowedActions(r, e)
	cl, err := s.buildChangeList(r, e, actions)
	if err != nil {
		s.handleChangeListError(w, r, err)
		return
	}

	// A changelist with list_editable posts files of its editable fields.
	_, uploaded, ok := postData(w, r)
	if !ok {
		return
	}

	// Dispatch bulk actions on POST before loading the paginated page.
	if r.Method == http.MethodPost && len(actions) > 0 && !cl.isPopup {
		if !r.PostForm.Has("_save") {
			selected := r.PostForm[ActionCheckboxName]
			selectAcross := isTruthyParam(r.PostForm.Get("select_across"))
			if r.PostForm.Has("index") {
				if len(selected) > 0 || selectAcross {
					if handled := s.responseAction(w, r, e, cl, actions); handled {
						return
					}
					http.Redirect(w, r, middleware.FullPath(r, false), http.StatusFound)
					return
				}
				_ = messages.Warning(r, "Items must be selected in order to perform actions on them. No items have been changed.")
				http.Redirect(w, r, middleware.FullPath(r, false), http.StatusFound)
				return
			}
			if r.PostForm.Has(ActionCheckboxName) {
				if len(selected) > 0 || selectAcross {
					if handled := s.responseAction(w, r, e, cl, actions); handled {
						return
					}
					http.Redirect(w, r, middleware.FullPath(r, false), http.StatusFound)
					return
				}
			}
		}
	}

	// Save the rows of list_editable, or keep the bound formset with its
	// errors for the page.
	canChange := e.hasChangePermission(s, r, nil)
	var set changelistSet
	if r.Method == http.MethodPost && len(cl.listEditable) > 0 && r.PostForm.Has("_save") {
		var handled bool
		if set, handled = s.saveListEditable(w, r, e, cl, uploaded); handled {
			return
		}
	}

	if err := cl.loadResults(r); err != nil {
		s.handleChangeListError(w, r, err)
		return
	}
	dateHierarchy, err := cl.dateHierarchy(r.Context())
	if err != nil {
		s.handleChangeListError(w, r, err)
		return
	}

	if set == nil && len(cl.listEditable) > 0 && canChange {
		if set, err = s.changelistFormSet(r, e, cl.listEditable, cl.objects, nil, nil, nil); err != nil {
			http.Error(w, "invalid list_editable: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}
	var rowForms []*forms.Form
	if set != nil {
		rowForms = set.base().Forms()
	}

	headers, numSorted := cl.resultHeaders(r)
	rows, pks, hiddenFields, err := cl.buildRows(r.Context(), rowForms)
	if err != nil {
		s.handleChangeListError(w, r, err)
		return
	}

	filterContext, err := cl.filterContext(r.Context())
	if err != nil {
		s.handleChangeListError(w, r, err)
		return
	}

	// Build hidden inputs for the search form so filters/sort survive search.
	var searchHidden []map[string]string
	for k, v := range cl.params {
		if k == searchVar {
			continue
		}
		searchHidden = append(searchHidden, map[string]string{"name": k, "value": v})
	}

	singular, plural := modelVerboseNames(e.model)
	title := "Select " + singular + " to view"
	if cl.isPopup {
		title = "Select " + singular
	} else if canChange {
		title = "Select " + singular + " to change"
	}

	paginationRequired := (!cl.showAll || !cl.canShowAll) && cl.multiPage
	showAllURL := ""
	if cl.canShowAll && !cl.showAll && cl.multiPage {
		showAllURL = cl.getQueryString(map[string]any{allVar: ""}, nil)
	}

	resultCountLabel := plural
	if cl.resultCount == 1 {
		resultCountLabel = singular
	}

	selectionNoteAll := fmt.Sprintf("All %d selected", cl.resultCount)
	if cl.resultCount == 1 {
		selectionNoteAll = "1 selected"
	}

	actionChoices := s.actionChoices(e, actions)
	showActions := cl.hasActions && cl.showAdminActions

	ctx := s.EachContext(r)
	ctx["title"] = title
	ctx["subtitle"] = ""
	ctx["is_popup"] = cl.isPopup
	ctx["app_label"] = e.app
	ctx["app_verbose_name"] = s.appVerboseName(e.app)
	ctx["app_url"] = s.appURLOrEmpty(e.app)
	ctx["slug"] = e.slug
	ctx["model"] = e.model.Name()
	ctx["verbose_name"] = singular
	ctx["verbose_name_plural"] = capFirst(plural)
	ctx["verbose_name_plural_raw"] = plural
	ctx["module_name"] = plural
	ctx["has_add_permission"] = e.hasAddPermission(s, r)
	ctx["has_change_permission"] = canChange
	ctx["has_delete_permission"] = e.hasDeletePermission(s, r, nil)
	ctx["add_url"] = s.addPreservedFilters(e, s.addURL(e), cl.preservedFilters, nil, cl.isPopup, r.URL.Query().Get(toFieldVar))

	// Filter sidebar context.
	ctx["has_filters"] = cl.hasFilters
	ctx["has_active_filters"] = cl.hasActiveFilters
	ctx["clear_all_filters_qs"] = cl.clearAllFiltersQS
	ctx["is_facets_optional"] = cl.isFacetsOptional
	ctx["add_facets"] = cl.addFacets
	ctx["remove_facet_link"] = cl.getQueryString(nil, []string{isFacetsVar})
	ctx["add_facet_link"] = cl.getQueryString(map[string]any{isFacetsVar: "True"}, nil)
	if dateHierarchy != nil {
		ctx["date_hierarchy"] = dateHierarchy
	}
	ctx["filter_specs"] = filterContext

	// Search bar context.
	ctx["has_search"] = len(cl.searchFields) > 0
	ctx["search_var"] = searchVar
	ctx["search_query"] = cl.query
	ctx["search_help_text"] = cl.searchHelpText
	ctx["show_result_count"] = cl.resultCount != cl.fullResultCount
	ctx["show_full_result_count"] = cl.showFullResultCount
	ctx["full_result_count"] = cl.fullResultCount
	ctx["reset_search_url"] = cl.resetSearchURL()
	ctx["search_hidden_params"] = searchHidden

	// Actions context.
	ctx["has_actions"] = cl.hasActions
	ctx["show_admin_actions"] = showActions
	ctx["actions_on_top"] = e.actionsOnTop()
	ctx["actions_on_bottom"] = e.admin.ActionsOnBottom
	ctx["actions_selection_counter"] = e.actionsSelectionCounter()
	ctx["action_choices"] = actionChoices
	ctx["action_checkbox_name"] = ActionCheckboxName
	ctx["selection_note"] = fmt.Sprintf("0 of %d selected", len(cl.objects))
	ctx["selection_note_all"] = selectionNoteAll
	ctx["show_select_across"] = cl.resultCount != len(cl.objects)
	// The form of the action bar, Django's action_form, adds its media to
	// the page. A changelist without actions has none.
	media := e.media(s)
	ctx["action_form"] = nil
	if len(actions) > 0 {
		actionForm := s.actionForm(e, actions)
		ctx["action_form"] = actionForm
		media = media.Add(actionForm.Media())
	}
	ctx["media"] = media
	ctx["jsi18n_url"] = s.jsi18nURL()

	// The formset of list_editable.
	ctx["has_formset"] = set != nil
	ctx["list_editable"] = cl.listEditable
	ctx["result_hidden_fields"] = hiddenFields
	if set != nil {
		fs := set.base()
		ctx["media"] = media.Add(fs.Media())
		ctx["management_form"] = templates.MarkSafe(fs.ManagementForm().String())
		ctx["formset_multipart"] = fs.IsMultipart()
		// Django tests the list of the errors of the forms, which a bound
		// formset with forms always has.
		if fs.IsBound() && len(fs.Errors()) > 0 {
			ctx["formset_errors"] = true
			ctx["error_note"] = "Please correct the errors below."
			if fs.TotalErrorCount() == 1 {
				ctx["error_note"] = "Please correct the error below."
			}
			ctx["non_form_errors"] = templates.MarkSafe(fs.NonFormErrors().HTML())
		}
	}

	// Results & pagination context.
	ctx["result_headers"] = headers
	ctx["num_sorted_fields"] = numSorted
	ctx["rows"] = rows
	ctx["result_pks"] = pks
	ctx["result_count"] = cl.resultCount
	ctx["page_count"] = len(cl.objects)
	ctx["result_count_label"] = resultCountLabel
	ctx["pagination_required"] = paginationRequired
	ctx["page_links"] = cl.buildPageLinks()
	ctx["show_all_url"] = showAllURL

	ctx["includes"] = s.includes(e, "change_list_object_tools", "search_form", "date_hierarchy", "actions", "change_list_results", "pagination")
	maps.Copy(ctx, e.extraContext(r, "changelist"))
	s.renderPage(w, r, e, e.admin.ChangeListTemplate, "change_list.html", ctx)
}

// handleChangeListError maps errDisallowedLookup to 400 Bad Request,
// errIncorrectLookup to a ?e=1 redirect (or invalid_setup.html when ?e=1 is
// already set), and other errors to 500 Internal Server Error.
func (s *AdminSite) handleChangeListError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, errDisallowedLookup) {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	if errors.Is(err, errIncorrectLookup) {
		if _, hasErr := r.URL.Query()[errorFlag]; hasErr {
			ctx := s.EachContext(r)
			ctx["title"] = "Database error"
			s.render(w, r, "admin/invalid_setup.html", ctx)
			return
		}
		http.Redirect(w, r, urls.RequestPath(r)+"?"+errorFlag+"=1", http.StatusFound)
		return
	}
	views.ServeError(w, r, s.engine, err)
}

// cloneValues returns a deep copy of url.Values.
func cloneValues(in url.Values) url.Values {
	out := make(url.Values, len(in))
	for k, vals := range in {
		out[k] = slices.Clone(vals)
	}
	return out
}

// isTruthyParam interprets HTML boolean form values ("1", "true", "on") as true.
func isTruthyParam(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}
