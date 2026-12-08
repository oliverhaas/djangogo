package admindocs

import (
	"cmp"
	"embed"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/flosch/pongo2/v6"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

//go:embed templates
var templateFS embed.FS

// templateLabel is the label of the template source of the pages.
const templateLabel = "admindocs"

// DefaultPrefix is where App mounts the pages when its Prefix is empty, the
// path that Django's documentation includes django.contrib.admindocs.urls
// under.
const DefaultPrefix = "admin/doc/"

// Templates returns the templates of the pages, "admin_doc/...".
func Templates() fs.FS {
	sub, err := fs.Sub(templateFS, "templates")
	if err != nil {
		// fs.Sub fails only for an invalid directory name, and the name is a
		// constant.
		panic(err)
	}
	return sub
}

// Documented is implemented by a model or a view that has documentation:
// Doc returns the doc string, as the docstring of a Django model class or
// view. The first paragraph is the summary; the doc string is
// reStructuredText with the roles :model:, :view:, :template:, :tag: and
// :filter:.
type Documented interface {
	Doc() string
}

// MethodDocumented is implemented by a model that documents its methods:
// MethodDocs maps method names to their doc strings, as the docstrings of
// the methods of a Django model.
type MethodDocumented interface {
	MethodDocs() map[string]string
}

// Library documents the tags and the filters of a template library, which
// the tag and filter pages list after the built-in ones.
type Library struct {
	// Name is the name of the library in {% load %}.
	Name string
	// Tags maps the names of the tags to their doc strings.
	Tags map[string]string
	// Filters maps the names of the filters to their doc strings.
	Filters map[string]string
}

// Options configures URLs.
type Options struct {
	// Site is the admin site. The pages use its login, its permission check,
	// its template engine and its context.
	Site *admin.AdminSite
	// Libraries document template libraries besides the built-in tags and
	// filters.
	Libraries []Library
}

// URLs returns the URL patterns of the pages, Django's
// django.contrib.admindocs.urls, to mount under a prefix:
//
//	urls.Include("admin/doc/", "", admindocs.URLs(opts)...)
func URLs(opts Options) []urls.Route {
	d := &docs{site: func() *admin.AdminSite { return opts.Site }, libraries: opts.Libraries}
	return d.routes()
}

// App is the app config of admindocs, Django's "django.contrib.admindocs".
// Install a pointer, &admindocs.App{}: the application then hands it the
// admin site, and the app mounts the pages under Prefix.
type App struct {
	// Prefix is where the pages are mounted, DefaultPrefix when empty.
	Prefix string
	// Libraries document template libraries besides the built-in tags and
	// filters.
	Libraries []Library

	mu   sync.RWMutex
	site *admin.AdminSite
}

// Name returns the app label "admindocs".
func (*App) Name() string { return "admindocs" }

// VerboseName returns "Administrative Documentation".
func (*App) VerboseName() string { return "Administrative Documentation" }

// Templates returns the templates of the pages.
func (*App) Templates() fs.FS { return Templates() }

// RegisterAdmin keeps the admin site for the pages. It registers no model.
func (a *App) RegisterAdmin(site *admin.AdminSite) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.site = site
}

// URLs returns the pages mounted under Prefix.
func (a *App) URLs() []urls.Route {
	// The application collects the routes before it builds the admin site,
	// so the pages read the site when they serve a request.
	d := &docs{site: a.adminSite, libraries: a.Libraries}
	return urls.Include(cmp.Or(a.Prefix, DefaultPrefix), "", d.routes()...)
}

// adminSite returns the site that RegisterAdmin got.
func (a *App) adminSite() *admin.AdminSite {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.site
}

// docs serves the pages.
type docs struct {
	site      func() *admin.AdminSite
	libraries []Library
	// mu guards the check that the engine of the site has the templates.
	mu sync.Mutex
}

// routes returns the URL patterns of Django's admindocs.urls.
func (d *docs) routes() []urls.Route {
	return []urls.Route{
		urls.Path("", d.view("BaseAdminDocsView", "admin_doc/index.html", nil), "django-admindocs-docroot"),
		urls.Path("bookmarklets/", d.view("BookmarkletsView", "admin_doc/bookmarklets.html", nil), "django-admindocs-bookmarklets"),
		urls.Path("tags/", d.view("TemplateTagIndexView", "admin_doc/template_tag_index.html", d.tagIndex), "django-admindocs-tags"),
		urls.Path("filters/", d.view("TemplateFilterIndexView", "admin_doc/template_filter_index.html", d.filterIndex), "django-admindocs-filters"),
		urls.Path("views/", d.view("ViewIndexView", "admin_doc/view_index.html", viewIndex), "django-admindocs-views-index"),
		// Go: Django's route is "views/<view>/". The path of a Go view has
		// slashes, the import path of its package.
		urls.Path("views/<path:view>/", d.view("ViewDetailView", "admin_doc/view_detail.html", viewDetail), "django-admindocs-views-detail"),
		urls.Path("models/", d.view("ModelIndexView", "admin_doc/model_index.html", modelIndex), "django-admindocs-models-index"),
		urls.RePath(`^models/(?P<app_label>[^.]+)\.(?P<model_name>[^/]+)/$`, d.view("ModelDetailView", "admin_doc/model_detail.html", modelDetail), "django-admindocs-models-detail"),
		urls.Path("templates/<path:template>/", d.view("TemplateDetailView", "admin_doc/template_detail.html", templateDetail), "django-admindocs-templates"),
	}
}

// contextFunc returns the context of a page, besides the context of the
// admin site.
type contextFunc func(r *http.Request, site *admin.AdminSite) (map[string]any, error)

// view returns the view of a page. class is the name of Django's view class.
func (d *docs) view(class, template string, context contextFunc) http.Handler {
	return &docsView{d: d, class: class, template: template, context: context}
}

// pkgPath is the import path of this package.
var pkgPath = reflect.TypeFor[docsView]().PkgPath()

// docsView is the view of a page. Its FuncPath and its Doc name and
// document it as Django's view class of the page.
type docsView struct {
	d        *docs
	class    string
	template string
	context  contextFunc
}

// FuncPath returns the path of the view: the import path of the package and
// the name of Django's view class, such as ".../admindocs.ModelIndexView".
func (v *docsView) FuncPath() string { return pkgPath + "." + v.class }

// Doc returns the doc string of Django's view class.
func (v *docsView) Doc() string {
	if v.class == "BaseAdminDocsView" {
		return "Base view for admindocs views."
	}
	return ""
}

// ServeHTTP serves the page to the staff of the admin site, Django's
// staff_member_required, and sends the others to the login page of the site.
//
// Go: the gate is AdminSite.AdminView, which adds the never-cache headers
// of the admin's pages.
func (v *docsView) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	site := v.d.site()
	if site == nil {
		views.ServeError(w, r, nil, errNoSite)
		return
	}
	site.AdminView(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v.serve(w, r, site)
	})).ServeHTTP(w, r)
}

// errNoSite is the error of a page without an admin site.
var errNoSite = errors.New("admindocs: no admin site; install the admin or set Options.Site")

// serve renders the page with the context of the site.
func (v *docsView) serve(w http.ResponseWriter, r *http.Request, site *admin.AdminSite) {
	engine := v.d.engine(site)
	data := site.EachContext(r)
	if v.context != nil {
		extra, err := v.context(r, site)
		if err != nil {
			views.ServeError(w, r, engine, err)
			return
		}
		maps.Copy(data, extra)
	}
	// The current app makes {% url 'admin:...' %} reverse to this site.
	req := r.WithContext(templates.WithCurrentApp(r.Context(), cmp.Or(site.Name, "admin")))
	out, err := engine.RenderRequest(req, v.template, data)
	if err != nil {
		views.ServeError(w, r, engine, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, out)
}

// engine returns the template engine of site, with the templates of the
// pages added when the site does not have them yet.
func (d *docs) engine(site *admin.AdminSite) *templates.Engine {
	e := site.Engine()
	d.mu.Lock()
	defer d.mu.Unlock()
	if !slices.Contains(e.Sources(), templateLabel) {
		e.AddSource(templates.FSSource(templateLabel, Templates()))
	}
	return e
}

// docroot returns the URL of the documentation root, the link base of the
// reST roles.
func docroot(r *http.Request) string {
	if rt := urls.URLconf(r); rt != nil {
		if u, err := rt.Reverse("django-admindocs-docroot"); err == nil {
			return u
		}
	}
	if u, err := templates.URLResolverFunc()("django-admindocs-docroot"); err == nil {
		return u
	}
	return "/"
}

// rst renders text as reST, marked safe, or "" for empty text.
func rst(text, context, thing, base string) any {
	if text == "" {
		return ""
	}
	return templates.MarkSafe(ParseRST(text, context, thing, base))
}

// docEntry returns the entry of a tag or a filter for the index pages.
func docEntry(name, doc, library, kind, base string) map[string]any {
	title, body, metadata := ParseDocstring(doc)
	thing := kind + ":" + name
	meta := make(map[string]any, len(metadata))
	for k, v := range metadata {
		meta[k] = rst(v, kind, thing, base)
	}
	return map[string]any{
		"name":    name,
		"title":   rst(title, kind, thing, base),
		"body":    rst(body, kind, thing, base),
		"meta":    meta,
		"library": library,
	}
}

// tagIndex returns the context of the tag index: the built-in tags, then
// the tags of the libraries.
func (d *docs) tagIndex(r *http.Request, _ *admin.AdminSite) (map[string]any, error) {
	base := docroot(r)
	tags := []any{}
	for _, name := range slices.Sorted(maps.Keys(builtinTags)) {
		tags = append(tags, docEntry(name, builtinTags[name], "", "tag", base))
	}
	for _, lib := range d.sortedLibraries() {
		for _, name := range slices.Sorted(maps.Keys(lib.Tags)) {
			tags = append(tags, docEntry(name, lib.Tags[name], lib.Name, "tag", base))
		}
	}
	return map[string]any{"tags": tags}, nil
}

// filterIndex returns the context of the filter index: the built-in filters
// that the template engine has, then the filters of the libraries.
func (d *docs) filterIndex(r *http.Request, _ *admin.AdminSite) (map[string]any, error) {
	base := docroot(r)
	filters := []any{}
	for _, name := range slices.Sorted(maps.Keys(builtinFilters)) {
		if pongo2.FilterExists(name) {
			filters = append(filters, docEntry(name, builtinFilters[name], "", "filter", base))
		}
	}
	for _, lib := range d.sortedLibraries() {
		for _, name := range slices.Sorted(maps.Keys(lib.Filters)) {
			filters = append(filters, docEntry(name, lib.Filters[name], lib.Name, "filter", base))
		}
	}
	return map[string]any{"filters": filters}, nil
}

// sortedLibraries returns the libraries sorted by name, as Django sorts the
// libraries of the engine.
func (d *docs) sortedLibraries() []Library {
	libs := slices.Clone(d.libraries)
	slices.SortStableFunc(libs, func(a, b Library) int { return strings.Compare(a.Name, b.Name) })
	return libs
}

// handlerDoc returns the doc string of a view: the Doc of the handler or of
// a handler that it wraps, following the Unwrap() http.Handler methods.
func handlerDoc(h http.Handler) string {
	for h != nil {
		if d, ok := h.(Documented); ok {
			return d.Doc()
		}
		u, ok := h.(interface{ Unwrap() http.Handler })
		if !ok {
			break
		}
		h = u.Unwrap()
	}
	return ""
}

// funcPath returns the path of the view h, as urls.ResolverMatch.FuncPath
// gives it, Django's get_view_name.
func funcPath(h http.Handler) string {
	return (&urls.ResolverMatch{Handler: h}).FuncPath()
}

// requestViews returns the routes of the router that serves r, nil outside a
// Router.
func requestViews(r *http.Request) []urls.ViewInfo {
	return urls.URLconf(r).Views()
}

// viewIndex returns the context of the view index, every route of the
// URLconf of the request.
func viewIndex(r *http.Request, _ *admin.AdminSite) (map[string]any, error) {
	views := requestViews(r)
	out := make([]any, 0, len(views))
	for _, v := range views {
		names := slices.Clone(v.Namespaces)
		if v.Name != "" {
			names = append(names, v.Name)
		}
		out = append(out, map[string]any{
			"full_name": funcPath(v.Handler),
			"url":       SimplifyRegex(v.Pattern),
			"url_name":  strings.Join(names, ":"),
			"namespace": strings.Join(v.Namespaces, ":"),
			"name":      v.Name,
		})
	}
	return map[string]any{"views": out}, nil
}

// viewDetail returns the context of the page of a view of the URLconf. A
// name that is not the path of a view of the URLconf is a 404.
func viewDetail(r *http.Request, _ *admin.AdminSite) (map[string]any, error) {
	name, _ := urls.StringParam(r, "view")
	var handler http.Handler
	for _, v := range requestViews(r) {
		if funcPath(v.Handler) == name {
			handler = v.Handler
			break
		}
	}
	if handler == nil {
		return nil, views.NotFound("")
	}
	base := docroot(r)
	thing := "view:" + name
	title, body, metadata := ParseDocstring(handlerDoc(handler))
	meta := make(map[string]any, len(metadata))
	for k, v := range metadata {
		meta[k] = rst(v, "model", thing, base)
	}
	summary := ""
	if title != "" {
		summary = ParseRST(title, "view", thing, base)
	}
	return map[string]any{
		"name":    name,
		"summary": templates.MarkSafe(StripPTags(summary)),
		"body":    rst(body, "view", thing, base),
		"meta":    meta,
	}, nil
}

// modelName returns the lower case name of a model, Django's
// Options.model_name.
func modelName(m *orm.Model) string { return strings.ToLower(m.Name()) }

// hasViewPermission reports whether the user of r has the view or the
// change permission of m, Django's user_has_model_view_permission.
func hasViewPermission(r *http.Request, db *orm.DB, m *orm.Model) bool {
	u, err := auth.RequestUser(r)
	if err != nil {
		return false
	}
	for _, action := range []string{"view", "change"} {
		if ok, err := auth.HasPerm(r.Context(), db, u, m.App()+"."+action+"_"+modelName(m)); err == nil && ok {
			return true
		}
	}
	return false
}

// appConfig returns the label, the verbose name and the name of an app, the
// attributes of Django's AppConfig that the model index shows. Without the
// apps of the site, the label is the name and the title-cased label the
// verbose name, as Django's defaults.
func appConfig(site *admin.AdminSite, label string) map[string]any {
	if site.Apps != nil {
		if c, err := site.Apps.ByLabel(label); err == nil {
			return map[string]any{"label": label, "verbose_name": apps.VerboseName(c), "name": c.Name()}
		}
	}
	return map[string]any{"label": label, "verbose_name": titleCase(label), "name": label}
}

// titleCase returns s with the first letter of each word in upper case.
func titleCase(s string) string {
	var b strings.Builder
	start := true
	for _, r := range s {
		if start {
			b.WriteRune(unicode.ToUpper(r))
		} else {
			b.WriteRune(unicode.ToLower(r))
		}
		start = !unicode.IsLetter(r)
	}
	return b.String()
}

// documentedModels returns the models that the pages document: the
// registered models without the auto-created through models, as Django's
// apps.get_models.
func documentedModels(db *orm.DB) []*orm.Model {
	var out []*orm.Model
	for _, m := range db.Registry().Models() {
		if !m.AutoCreated() {
			out = append(out, m)
		}
	}
	return out
}

// modelIndex returns the context of the model index: the models the user
// can view or change.
func modelIndex(r *http.Request, site *admin.AdminSite) (map[string]any, error) {
	db := site.DB()
	out := []any{}
	for _, m := range documentedModels(db) {
		if !hasViewPermission(r, db, m) {
			continue
		}
		out = append(out, map[string]any{
			"app_label":   m.App(),
			"model_name":  modelName(m),
			"object_name": m.Name(),
			"app_config":  appConfig(site, m.App()),
		})
	}
	return map[string]any{"models": out}, nil
}

// pyRepr quotes s as Python's repr of a str does for text without
// backslashes or control characters.
func pyRepr(s string) string {
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `\'`) + "'"
}

// modelDetail returns the context of the page of a model: its doc string,
// its fields, its relations and its methods.
func modelDetail(r *http.Request, site *admin.AdminSite) (map[string]any, error) {
	appLabel, _ := urls.StringParam(r, "app_label")
	name, _ := urls.StringParam(r, "model_name")
	db := site.DB()
	var appModels []*orm.Model
	for _, m := range documentedModels(db) {
		if m.App() == appLabel {
			appModels = append(appModels, m)
		}
	}
	appFound := len(appModels) > 0
	if !appFound && site.Apps != nil {
		_, err := site.Apps.ByLabel(appLabel)
		appFound = err == nil
	}
	if !appFound {
		return nil, views.NotFound("App " + pyRepr(appLabel) + " not found")
	}
	idx := slices.IndexFunc(appModels, func(m *orm.Model) bool { return strings.EqualFold(m.Name(), name) })
	if idx < 0 {
		return nil, views.NotFound("Model " + pyRepr(name) + " not found in app " + pyRepr(appLabel))
	}
	model := appModels[idx]
	if !hasViewPermission(r, db, model) {
		return nil, views.PermissionDenied("")
	}

	base := docroot(r)
	instance := reflect.New(model.GoType()).Interface()
	var doc string
	if d, ok := instance.(Documented); ok {
		doc = d.Doc()
	}
	thing := "model:" + name
	title, body, _ := ParseDocstring(doc)
	summary := ""
	if title != "" {
		summary = ParseRST(title, "model", thing, base)
	}

	fields := []any{}
	for _, f := range model.Fields() {
		entry := map[string]any{"name": f.Attr, "help_text": f.HelpText}
		if f.Rel != nil && (f.Rel.Kind == orm.RelFK || f.Rel.Kind == orm.RelO2O) {
			// A foreign key reads as the related object.
			target := f.Rel.Target
			entry["data_type"] = target.Name()
			entry["verbose"] = rst("the related `"+target.App()+"."+target.Name()+"` object", "model", "model:"+target.Name(), base)
		} else {
			entry["data_type"] = ReadableFieldDataType(f)
			entry["verbose"] = fieldVerboseName(f)
		}
		fields = append(fields, entry)
	}
	ownName := modelName(model)
	for _, f := range model.ManyToMany() {
		target := f.Rel.Target
		fields = append(fields, relatedFields(f.Attr, target, ownName, base)...)
	}

	var docs map[string]string
	if md, ok := instance.(MethodDocumented); ok {
		docs = md.MethodDocs()
	}
	methods := []any{}
	pt := reflect.PointerTo(model.GoType())
	for i := range pt.NumMethod() {
		method := pt.Method(i)
		if excludedMethod(model.GoType(), method.Name) {
			continue
		}
		verbose := rst(Trim(docs[method.Name]), "model", "model:"+ownName, base)
		// A method without arguments reads as a field, as a Django property
		// does.
		if method.Type.NumIn() == 1 {
			fields = append(fields, map[string]any{
				"name":      method.Name,
				"data_type": GetReturnDataType(method.Name),
				"verbose":   verbose,
			})
			continue
		}
		methods = append(methods, map[string]any{
			"name":      method.Name,
			"arguments": methodArguments(method.Type),
			"verbose":   verbose,
		})
	}

	for _, rel := range model.ReverseRelations() {
		fields = append(fields, relatedFields(rel.Name, rel.Source, ownName, base)...)
	}
	for _, m := range db.Registry().Models() {
		for _, f := range m.ManyToMany() {
			if f.Rel.Target != model || strings.HasSuffix(f.Rel.RelatedName, "+") {
				continue
			}
			accessor := cmp.Or(f.Rel.RelatedName, modelName(m)+"_set")
			fields = append(fields, relatedFields(accessor, m, ownName, base)...)
		}
	}

	return map[string]any{
		"name":        model.Label(),
		"summary":     templates.MarkSafe(StripPTags(summary)),
		"description": rst(body, "model", thing, base),
		"fields":      fields,
		"methods":     methods,
	}, nil
}

// relatedFields returns the "<accessor>.all" and "<accessor>.count" entries
// of a relation to many objects of related.
func relatedFields(accessor string, related *orm.Model, ownName, base string) []any {
	verbose := "related `" + related.App() + "." + related.Name() + "` objects"
	return []any{
		map[string]any{
			"name":      accessor + ".all",
			"data_type": "List",
			"verbose":   rst("all "+verbose, "model", "model:"+ownName, base),
		},
		map[string]any{
			"name":      accessor + ".count",
			"data_type": "Integer",
			"verbose":   rst("number of "+verbose, "model", "model:"+ownName, base),
		},
	}
}

// fieldVerboseName returns the verbose name of f, Django's
// Field.verbose_name: the tag, else the attribute name with spaces, and "ID"
// for the automatic primary key.
func fieldVerboseName(f *orm.Field) string {
	if f.VerboseName != "" {
		return f.VerboseName
	}
	if f.PrimaryKey && f.Attr == "id" {
		return "ID"
	}
	return strings.ReplaceAll(f.Attr, "_", " ")
}

// hookMethods are the methods that the packages of the framework call on a
// model. They are not documented, as Django leaves out the dunder methods
// and the Meta class.
var hookMethods = []string{"Doc", "MethodDocs", "Meta", "String"}

// excludedMethod reports whether the method name of the model type t is
// left out of the documentation: a hook method, a method of an embedded
// type, and the names that Django's MODEL_METHODS_EXCLUDE leaves out
// ("_", "add_", "delete", "save", "set_"), matched as Go names: Add and Set
// followed by a word, Delete and Save.
func excludedMethod(t reflect.Type, name string) bool {
	if slices.Contains(hookMethods, name) || promoted(t, name) {
		return true
	}
	if strings.HasPrefix(name, "Delete") || strings.HasPrefix(name, "Save") {
		return true
	}
	for _, prefix := range []string{"Add", "Set"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			if rest == "" {
				return true
			}
			if r, _ := utf8.DecodeRuneInString(rest); unicode.IsUpper(r) {
				return true
			}
		}
	}
	return false
}

// promoted reports whether the method name of the struct type t comes from
// an embedded field. Django documents the methods of the class itself.
func promoted(t reflect.Type, name string) bool {
	if t.Kind() != reflect.Struct {
		return false
	}
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.Anonymous {
			continue
		}
		ft := f.Type
		if ft.Kind() != reflect.Pointer {
			ft = reflect.PointerTo(ft)
		}
		if _, ok := ft.MethodByName(name); ok {
			return true
		}
	}
	return false
}

// methodArguments returns the types of the arguments of a method, without
// the receiver, joined with ", ".
//
// Go: Django lists the names of the arguments and their defaults. Go keeps
// no parameter names at run time, so the types stand for them, and a
// variadic argument reads "...T".
func methodArguments(ft reflect.Type) string {
	args := make([]string, 0, ft.NumIn()-1)
	for i := 1; i < ft.NumIn(); i++ {
		in := ft.In(i)
		if ft.IsVariadic() && i == ft.NumIn()-1 {
			args = append(args, "..."+in.Elem().String())
			continue
		}
		args = append(args, in.String())
	}
	return strings.Join(args, ", ")
}

// templateDetail returns the context of the page of a template: the file of
// the name in each source of the engine of the site. A name that leaves the
// sources is a 400.
//
// Go: Django lists the directories of the default engine. The sources of
// the site's engine stand for them: the template directories of the
// settings, the admin's templates and the template trees of the apps.
func templateDetail(r *http.Request, site *admin.AdminSite) (map[string]any, error) {
	name, _ := urls.StringParam(r, "template")
	found, ok := site.Engine().LookupAll(name)
	if !ok {
		return nil, views.SuspiciousOperation("The joined path (" + name + ") is located outside of the base path component")
	}
	out := make([]any, 0, len(found))
	for i, t := range found {
		out = append(out, map[string]any{
			"file":     t.Origin,
			"exists":   t.Exists,
			"contents": t.Contents,
			"order":    i,
		})
	}
	return map[string]any{"name": name, "templates": out}, nil
}
