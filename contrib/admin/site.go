package admin

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/messages"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/httpcache"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
)

// Default values for AdminSite metadata and URLs.
const (
	defaultPrefix     = "/admin"
	defaultLoginURL   = "/admin/login/"
	defaultSiteName   = "admin"
	defaultSiteTitle  = "Django site admin"
	defaultSiteHeader = "Django administration"
	defaultIndexTitle = "Site administration"
	defaultSiteURL    = "/"
	emptyValueDisplay = "-"
)

// templateFS holds the admin's embedded pongo2 templates under templates/admin
// and templates/registration.
//
//go:embed templates/admin/*.html templates/admin/includes/*.html templates/admin/edit_inline/*.html templates/admin/auth/user/*.html templates/registration/*.html templates/registration/*.txt
var templateFS embed.FS

// entryKey uniquely identifies a registered model within an AdminSite by app
// label and lowercased model name.
type entryKey struct {
	app  string
	slug string
}

// entry is one model registered with the admin: its app label, URL slug, ORM
// model descriptor, ModelAdmin customization, and type-erased operations.
type entry struct {
	app   string // app_label (may be "" when registered without an app).
	slug  string // URL segment: lowercase model name.
	model *orm.Model
	admin ModelAdmin
	ops   modelOps
}

// urlName returns the unqualified route name for action ("changelist", "add",
// "change", "delete", "history"), e.g. "admin_views_article_changelist" or
// "article_changelist" when e has no app label.
func (e *entry) urlName(action string) string {
	if e.app == "" {
		return e.slug + "_" + action
	}
	return e.app + "_" + e.slug + "_" + action
}

// routePrefix returns the path prefix of e's views relative to the admin mount
// point: "<app>/<model>/" for models with an app label, or "<model>/" when
// registered without one.
func (e *entry) routePrefix() string {
	if e.app == "" {
		return e.slug + "/"
	}
	return e.app + "/" + e.slug + "/"
}

// AdminSite is the registry and HTTP surface for the admin. It owns a template
// engine built from the package's embedded templates and the set of registered
// model entries. Mount its routes with Routes.
//
// The name mirrors Django's AdminSite and is part of this package's public API
// (NewAdminSite returns it); the revive stutter warning is suppressed for it.
//
//nolint:revive // AdminSite is the intended public name, matching Django.
type AdminSite struct {
	db      *orm.DB
	engine  *templates.Engine
	entries []*entry
	byKey   map[entryKey]*entry

	// Name is the instance URL namespace (Django's AdminSite.name, default
	// "admin"). The application namespace is always "admin".
	Name string
	// Prefix is the URL prefix the admin is mounted under (default "/admin").
	Prefix string
	// LoginURL is where non-staff requests are redirected (default
	// "<Prefix>/login/").
	LoginURL string
	// SiteTitle is appended to every page's <title> (default "Django site admin").
	SiteTitle string
	// SiteHeader is rendered in the header branding block (default
	// "Django administration").
	SiteHeader string
	// IndexTitle is the heading of the main admin index (default
	// "Site administration").
	IndexTitle string
	// SiteURL is the target of the "View site" link (default "/").
	SiteURL string
	// EmptyValueDisplay is the placeholder rendered for empty field values
	// across the site (Django's AdminSite.empty_value_display, default "-").
	EmptyValueDisplay string
	// Apps supplies app verbose names when set. When nil, app labels are
	// title-cased as Django does by default.
	Apps *apps.Registry
	// FinalCatchAllView mounts a catch-all pattern at the end of the admin URLs
	// that redirects unauthenticated requests to login and handles trailing
	// slashes before 404ing (Django's AdminSite.final_catch_all_view, default
	// true).
	FinalCatchAllView bool
	// EnableNavSidebar shows the list of the apps and models beside the
	// content of every page but the index (Django's
	// AdminSite.enable_nav_sidebar, default true).
	EnableNavSidebar bool
	// IndexTemplate is the template of the index (Django's index_template,
	// default "admin/index.html").
	IndexTemplate string
	// AppIndexTemplate is the template of the index of an app (Django's
	// app_index_template). Empty, it is the first that exists of
	// "admin/<app>/app_index.html" and "admin/app_index.html".
	AppIndexTemplate string
	// LoginTemplate is the template of the login page (Django's
	// login_template, default "admin/login.html").
	LoginTemplate string
	// LogoutTemplate is the template of the page after the logout (Django's
	// logout_template, default "registration/logged_out.html").
	LogoutTemplate string
	// PasswordChangeTemplate is the template of the password change page
	// (Django's password_change_template, default
	// "registration/password_change_form.html").
	PasswordChangeTemplate string
	// PasswordChangeDoneTemplate is the template of the page after a password
	// change (Django's password_change_done_template, default
	// "registration/password_change_done.html").
	PasswordChangeDoneTemplate string
	// Debug loads the unminified versions of the vendored scripts (jQuery,
	// Select2, XRegExp), as Django does under settings.DEBUG. The application
	// sets it from its Debug setting.
	Debug bool
	// HasPermissionFunc overrides AdminSite.HasPermission when non-nil.
	HasPermissionFunc func(r *http.Request) bool
	// LoginForm returns the unbound login form for a request (Django's
	// login_form). Nil is NewAdminAuthenticationForm.
	LoginForm func(r *http.Request, db *orm.DB) *auth.AuthenticationForm
	// PasswordChangeForm returns the unbound password change form for the
	// user of a request (Django's password_change_form). Nil is
	// NewAdminPasswordChangeForm.
	PasswordChangeForm func(user auth.BaseUser) *auth.PasswordChangeForm
	// GetLogEntries narrows the log entries that the "Recent actions" of the
	// index show, Django's AdminSite.get_log_entries. It receives the default
	// entries and returns the ones to show. Nil shows all of them.
	GetLogEntries func(r *http.Request, entries *orm.QuerySet[LogEntry]) *orm.QuerySet[LogEntry]
	// AppList changes the list of apps and models that GetAppList returns,
	// as an override of Django's AdminSite.get_app_list does. It receives
	// the sorted list and returns the one to show. Nil keeps the sorted
	// list.
	AppList func(r *http.Request, appList []map[string]any) []map[string]any
	// ExtraContext returns values to add to the template context of a page
	// of the site, Django's extra_context argument of the views of
	// AdminSite. view is "index", "app_index", "login", "logout",
	// "password_change", "password_change_done", "password_reset",
	// "password_reset_done", "password_reset_confirm" or
	// "password_reset_complete". The values replace those of the page.
	// ModelAdmin.ExtraContext covers the pages of a model.
	ExtraContext func(r *http.Request, view string) map[string]any
	// GetURLs returns the routes of the site, Django's AdminSite.get_urls.
	// defaults holds the default routes relative to Prefix: the pages of the
	// site, the routes of every registered model and the catch-all view.
	// The result takes their place, so a page can be added in front of
	// them. Wrap the handler of a new page with AdminView. The routes are
	// mounted under Prefix in the namespace Name.
	GetURLs func(defaults []urls.Route) []urls.Route
	// SerializeAutocompleteResult changes what the autocomplete view answers
	// for one object, as an override of Django's
	// AutocompleteJsonView.serialize_result does. obj is a pointer to the
	// object, and result holds the defaults: "id", the value of the field
	// the relation refers to, as text, and "text", the label of the object.
	// The returned map takes the place of result. Nil keeps the defaults.
	SerializeAutocompleteResult func(obj any, result map[string]any) map[string]any
	// PasswordReset mounts the password reset pages of the auth package
	// under Prefix, styled as the admin: "password_reset/" named
	// "admin_password_reset", "password_reset/done/" named
	// "password_reset_done", "reset/<uidb64>/<token>/" named
	// "password_reset_confirm" and "reset/done/" named
	// "password_reset_complete". The names are outside the admin namespace,
	// as the URLs that Django's documentation adds for the admin, and the
	// login page links to the first one. An app sets it in RegisterAdmin.
	// The pages send email with the mail package.
	PasswordReset bool

	actions []Action
	// globalActions keeps every action AddAction registered, disabled or
	// not, so that GetAction finds the disabled ones as Django's
	// _global_actions does.
	globalActions []Action
	revMu         sync.RWMutex
	revRouter     *urls.Router
}

// NewAdminSite returns an admin site bound to db with Django's default titles,
// namespace ("admin"), prefix ("/admin"), and catch-all view enabled.
func NewAdminSite(db *orm.DB) (*AdminSite, error) {
	site := &AdminSite{
		db:                db,
		byKey:             make(map[entryKey]*entry),
		Name:              defaultSiteName,
		Prefix:            defaultPrefix,
		LoginURL:          defaultLoginURL,
		SiteTitle:         defaultSiteTitle,
		SiteHeader:        defaultSiteHeader,
		IndexTitle:        defaultIndexTitle,
		SiteURL:           defaultSiteURL,
		EmptyValueDisplay: emptyValueDisplay,
		FinalCatchAllView: true,
		EnableNavSidebar:  true,
		actions:           []Action{defaultDeleteSelectedAction()},
		globalActions:     []Action{defaultDeleteSelectedAction()},
	}
	site.SetTemplateSources(templates.FSSource("admin", Templates()))
	return site, nil
}

// Templates returns the admin's own templates: "admin/..." and the
// "registration/..." pages of the admin's login and password change.
func Templates() fs.FS {
	sub, err := fs.Sub(templateFS, "templates")
	if err != nil {
		// fs.Sub fails only for an invalid directory name, and the name is a
		// constant.
		panic(err)
	}
	return sub
}

// SetTemplateSources sets where the site looks its templates up, in order,
// in place of the admin's own templates alone. Include
// templates.FSSource("admin", admin.Templates()): a source before it
// overrides the admin's templates of the same names, as the template
// directories of a Django project do, and a source after it adds templates,
// such as the custom templates of a ModelAdmin. Call it before the site
// serves requests.
func (s *AdminSite) SetTemplateSources(sources ...templates.Source) {
	engine := templates.New(sources...)
	engine.SetModels(s.db.Registry())
	engine.AddContextProcessor(
		csrf.ContextProcessor,
		auth.ContextProcessor,
		messages.ContextProcessor,
		templates.RequestProcessor,
	)
	engine.SetResolver(s.resolveURL)
	s.engine = engine
}

// AddAction registers a site-wide bulk action available on every registered
// ModelAdmin unless disabled (Django's AdminSite.add_action). If an action
// with the same Name is already registered, it is replaced in place.
func (s *AdminSite) AddAction(a Action) {
	s.actions = putAction(s.actions, a)
	s.globalActions = putAction(s.globalActions, a)
}

// putAction replaces the action of a's name in list, or appends a when list
// has none of that name.
func putAction(list []Action, a Action) []Action {
	for i, existing := range list {
		if existing.Name == a.Name {
			list[i] = a
			return list
		}
	}
	return append(list, a)
}

// DisableAction removes a site-wide bulk action by name (Django's
// AdminSite.disable_action), for example site.DisableAction("delete_selected").
func (s *AdminSite) DisableAction(name string) {
	for i, existing := range s.actions {
		if existing.Name == name {
			s.actions = append(s.actions[:i], s.actions[i+1:]...)
			return
		}
	}
}

// GetAction returns the site-wide action of a name, enabled or disabled
// (Django's AdminSite.get_action). The bool is false when no action of that
// name was ever registered.
func (s *AdminSite) GetAction(name string) (Action, bool) {
	for _, a := range s.globalActions {
		if a.Name == name {
			return a, true
		}
	}
	return Action{}, false
}

// Actions returns the enabled site-wide actions in registration order
// (Django's AdminSite.actions).
func (s *AdminSite) Actions() []Action {
	return append([]Action(nil), s.actions...)
}

// entryByModel returns the registered entry for ORM model m, or nil if m is
// not registered on s.
func (s *AdminSite) entryByModel(m *orm.Model) *entry {
	if m == nil {
		return nil
	}
	return s.byKey[entryKey{app: m.App(), slug: strings.ToLower(m.Name())}]
}

// emptyValue returns the site-wide empty-value display string, defaulting to "-".
func (s *AdminSite) emptyValue() string {
	if s.EmptyValueDisplay != "" {
		return s.EmptyValueDisplay
	}
	return emptyValueDisplay
}

// Register adds model T (which must already be registered in db's ORM registry)
// to site with the given ModelAdmin, Django's AdminSite.register. It panics
// when T has no registered model or is an abstract base, with an
// *AlreadyRegistered when site has T already, and when an inline was not made
// by TabularInline or StackedInline with T as the parent, or by a generic
// inline function, and for a DisplayColumn with both Boolean and
// EmptyValue, since those are boot-time programmer errors. Call
// Unregister first to register T again. A model that orm.Registry.Swap
// swapped out is left out, as Django's AdminSite.register ignores it.
func Register[T any](site *AdminSite, ma ModelAdmin) {
	register(site, reflect.TypeFor[T](), ma)
}

// register registers the model of Go type t with ma; see Register.
func register(site *AdminSite, t reflect.Type, ma ModelAdmin) {
	m, ok := site.db.Registry().ModelOf(reflect.New(t).Interface())
	if !ok {
		if isAbstractModel(t) {
			panic(fmt.Sprintf("The model %s is abstract, so it cannot be registered with admin.", t.Name()))
		}
		panic(fmt.Sprintf("admin: Register: no ORM model registered for %v", t))
	}
	checkDisplayColumns(ma.DisplayColumns)
	for _, inline := range ma.Inlines {
		if inline.resolve == nil {
			panic("admin: Register: an Inline must be made by TabularInline, StackedInline or their generic counterparts")
		}
		if inline.parent != nil && inline.parent != t {
			panic(fmt.Sprintf("admin: Register: an inline of %v cannot edit %v", inline.parent, t))
		}
		checkDisplayColumns(inline.cfg.DisplayColumns)
	}
	if m.Swapped() != "" {
		return
	}
	slug := strings.ToLower(m.Name())
	key := entryKey{app: m.App(), slug: slug}
	if _, exists := site.byKey[key]; exists {
		panic(&AlreadyRegistered{Msg: fmt.Sprintf("The model %s is already registered in app '%s'.", m.Name(), m.App())})
	}
	e := &entry{
		app:   m.App(),
		slug:  slug,
		model: m,
		admin: ma,
		ops:   buildOps(site.db, m),
	}
	site.entries = append(site.entries, e)
	site.byKey[key] = e
	site.invalidateReverseRouter()
}

// checkDisplayColumns panics for a column with both Boolean and EmptyValue,
// as Django's @admin.display raises a ValueError for boolean and empty_value
// together: a boolean column has no empty value to show.
func checkDisplayColumns(cols map[string]DisplayColumn) {
	for name, col := range cols {
		if col.Boolean && col.EmptyValue != "" {
			panic(fmt.Sprintf("admin: Register: the Boolean and EmptyValue of the DisplayColumn %q are mutually exclusive", name))
		}
	}
}

// HasPermission reports whether the request's user has access to the admin
// site (Django's AdminSite.has_permission). By default the user must be
// authenticated, active, and staff.
func (s *AdminSite) HasPermission(r *http.Request) bool {
	if s.HasPermissionFunc != nil {
		return s.HasPermissionFunc(r)
	}
	u, err := auth.RequestUser(r)
	return err == nil && u.IsAuthenticated() && auth.IsActive(u) && auth.IsStaff(u)
}

// AdminView wraps h with the admin site's permission gate and never-cache
// headers (Django's AdminSite.admin_view).
func (s *AdminSite) AdminView(h http.Handler) http.Handler {
	v := s.adminView(h.ServeHTTP, false).(adminViewHandler)
	v.view = h
	return v
}

// adminView wraps fn with HasPermission gating and optional never-cache
// headers. Requests that fail HasPermission are redirected to login (or to
// admin:index when hitting the logout URL, matching Django).
func (s *AdminSite) adminView(fn http.HandlerFunc, cacheable bool) http.Handler {
	return adminViewHandler{site: s, view: fn, HandlerFunc: func(w http.ResponseWriter, r *http.Request) {
		if !cacheable {
			httpcache.AddNeverCacheHeaders(w.Header())
		}
		if !s.HasPermission(r) {
			if urls.RequestPath(r) == s.logoutURL() {
				http.Redirect(w, r, s.indexURL(), http.StatusFound)
				return
			}
			auth.RedirectToLogin(w, middleware.FullPath(r, false), s.loginURL())
			return
		}
		fn(w, r)
	}}
}

// adminViewHandler is the handler of an admin view.
type adminViewHandler struct {
	http.HandlerFunc
	site *AdminSite
	// view is the wrapped view, for Unwrap.
	view http.Handler
}

// LoginRedirect sends anonymous users of auth.LoginRequiredMiddleware to the
// admin login page, the login_url that Django's AdminSite.get_urls sets on
// its views.
func (h adminViewHandler) LoginRedirect() []auth.GuardOption {
	return []auth.GuardOption{auth.WithLoginURL(h.site.loginURL())}
}

// Routes returns the admin's URL routes mounted under Prefix with application
// namespace "admin" and instance namespace Name. The route names follow
// Django's convention: "admin:index", "admin:login", "admin:logout",
// "admin:password_change", "admin:password_change_done", "admin:app_list", and
// per-model "admin:<app>_<model>_{changelist,add,change,delete,history}".
//
// With PasswordReset set, the routes also hold the password reset pages.
func (s *AdminSite) Routes() []urls.Route {
	routes := s.buildRoutes()
	rt := urls.NewRouter(routes...)
	s.revMu.Lock()
	s.revRouter = rt
	s.revMu.Unlock()
	return routes
}

// buildRoutes assembles the namespaced route slice for the current site state.
func (s *AdminSite) buildRoutes() []urls.Route {
	inner := []urls.Route{
		urls.Path("", s.adminView(s.index, false), "index"),
		urls.Path("login/", auth.LoginNotRequired(http.HandlerFunc(s.login)), "login"),
		urls.Path("logout/", s.adminView(s.logout, false), "logout"),
		urls.Path("password_change/", s.adminView(s.passwordChange, true), "password_change"),
		urls.Path("password_change/done/", s.adminView(s.passwordChangeDone, true), "password_change_done"),
		urls.Path("autocomplete/", s.adminView(s.autocompleteView, false), "autocomplete"),
		urls.Path("jsi18n/", s.adminView(s.jsi18nView, true), "jsi18n"),
		urls.Path("r/<path:content_type_id>/<path:object_id>/", s.adminView(s.viewOnSite, false), "view_on_site"),
	}

	var validApps []string
	seenApp := make(map[string]bool)
	for _, e := range s.entries {
		if e.admin.hooks != nil && e.admin.hooks.routes != nil {
			inner = append(inner, e.admin.hooks.routes(s, e)...)
		}
		modelRoutes := []urls.Route{
			urls.Path("", s.adminView(s.makeChangelistHandler(e), false), e.urlName("changelist")),
			urls.Path("add/", s.adminView(s.makeAddHandler(e), false), e.urlName("add")),
			urls.Path("<path:object_id>/history/", s.adminView(s.makeHistoryHandler(e), false), e.urlName("history")),
			urls.Path("<path:object_id>/delete/", s.adminView(s.makeDeleteHandler(e), false), e.urlName("delete")),
			urls.Path("<path:object_id>/change/", s.adminView(s.makeChangeHandler(e), false), e.urlName("change")),
			urls.Path("<path:object_id>/", s.adminView(s.makeOldChangeRedirect(e), false), ""),
		}
		if e.admin.GetURLs != nil {
			modelRoutes = e.admin.GetURLs(s, modelRoutes)
		}
		// The routes of the model come through a plain include, as Django's
		// AdminSite.get_urls includes ModelAdmin.urls.
		inner = append(inner, urls.Include(e.routePrefix(), "", modelRoutes...)...)
		if e.app != "" && !seenApp[e.app] {
			seenApp[e.app] = true
			validApps = append(validApps, regexp.QuoteMeta(e.app))
		}
	}

	if len(validApps) > 0 {
		regex := "^(?P<app_label>" + strings.Join(validApps, "|") + ")/$"
		inner = append(inner, urls.RePath(regex, s.adminView(s.appIndex, false), "app_list"))
	}

	if s.FinalCatchAllView {
		inner = append(inner, urls.RePath("^(?P<url>.*)$", urls.NoAppendSlash(s.adminView(s.catchAllView, false)), ""))
	}
	if s.GetURLs != nil {
		inner = s.GetURLs(inner)
	}

	routes := urls.IncludeApp(s.prefix(), defaultSiteName, s.siteName(), inner...)
	if s.PasswordReset {
		// The reset pages come first: the catch-all view of the admin
		// matches their paths too.
		routes = append(s.passwordResetRoutes(), routes...)
	}
	return routes
}

// invalidateReverseRouter clears the cached reverse router after a model
// registration so the next reverse rebuilds it.
func (s *AdminSite) invalidateReverseRouter() {
	s.revMu.Lock()
	s.revRouter = nil
	s.revMu.Unlock()
}

// reverseRouter returns the cached internal router for this site, building it
// lazily when Routes has not been called yet.
func (s *AdminSite) reverseRouter() *urls.Router {
	s.revMu.RLock()
	rt := s.revRouter
	s.revMu.RUnlock()
	if rt != nil {
		return rt
	}
	rt = urls.NewRouter(s.buildRoutes()...)
	s.revMu.Lock()
	s.revRouter = rt
	s.revMu.Unlock()
	return rt
}

// resolveURL resolves named URLs for the admin's template engine, preferring
// this site's own route table so isolated sites do not depend on or collide
// through the process-global URL resolver, and falling back to the global
// resolver for non-admin routes.
func (s *AdminSite) resolveURL(name string, args ...any) (string, error) {
	if u, err := s.reverseRouter().Reverse(name, args...); err == nil {
		return u, nil
	}
	if global := templates.URLResolverFunc(); global != nil {
		return global(name, args...)
	}
	return s.reverseRouter().Reverse(name, args...)
}

// reverse reverses an admin-namespaced route name for this site instance.
func (s *AdminSite) reverse(name string, args ...any) string {
	allArgs := make([]any, 0, len(args)+1)
	allArgs = append(allArgs, args...)
	allArgs = append(allArgs, urls.CurrentApp(s.siteName()))
	u, err := s.reverseRouter().Reverse(defaultSiteName+":"+name, allArgs...)
	if err != nil {
		return ""
	}
	return u
}

// EachContext returns the template context dictionary added to every page of
// the admin site (Django's AdminSite.each_context).
func (s *AdminSite) EachContext(r *http.Request) map[string]any {
	u, _ := auth.RequestUser(r)
	ctx := map[string]any{
		"site_title":               s.siteTitle(),
		"site_header":              s.siteHeader(),
		"site_url":                 s.siteURL(r),
		"has_permission":           s.HasPermission(r),
		"available_apps":           s.GetAppList(r),
		"is_popup":                 false,
		"is_nav_sidebar_enabled":   s.EnableNavSidebar,
		"prefix":                   s.prefix(),
		"user_has_usable_password": u.IsAuthenticated() && u.HasUsablePassword(),
	}
	if s.logEnabled() {
		// The entries are read only by a template that uses them, such as
		// with {% get_admin_log %} of LogLibrary.
		ctx["log_entries"] = s.LogEntries(r)
	}
	return ctx
}

// GetAppList returns the sorted list of apps and models visible to the user of
// r (Django's AdminSite.get_app_list). Pass an appLabel to restrict the list to
// one app.
func (s *AdminSite) GetAppList(r *http.Request, appLabel ...string) []map[string]any {
	filterApp := ""
	if len(appLabel) > 0 {
		filterApp = appLabel[0]
	}
	appDict := make(map[string]map[string]any)
	for _, e := range s.entries {
		if filterApp != "" && e.app != filterApp {
			continue
		}
		hasModule := e.hasModulePermission(s, r)
		if !hasModule {
			continue
		}
		perms := e.modelPerms(s, r)
		if !perms["add"] && !perms["change"] && !perms["delete"] && !perms["view"] {
			continue
		}
		_, plural := modelVerboseNames(e.model)
		modelDict := map[string]any{
			"model":       e.model,
			"name":        capFirst(plural),
			"object_name": e.model.Name(),
			"model_name":  e.slug,
			"perms":       perms,
			"admin_url":   "",
			"add_url":     "",
		}
		if perms["change"] || perms["view"] {
			modelDict["view_only"] = !perms["change"]
			modelDict["admin_url"] = s.changelistURL(e)
		}
		if perms["add"] {
			modelDict["add_url"] = s.addURL(e)
		}

		appEntry, ok := appDict[e.app]
		if !ok {
			appURL := ""
			if e.app != "" {
				appURL = s.appIndexURL(e.app)
			}
			appEntry = map[string]any{
				"name":             s.appVerboseName(e.app),
				"app_label":        e.app,
				"app_url":          appURL,
				"has_module_perms": hasModule,
				"models":           []map[string]any{modelDict},
			}
			appDict[e.app] = appEntry
		} else {
			appEntry["models"] = append(appEntry["models"].([]map[string]any), modelDict)
		}
	}

	appList := make([]map[string]any, 0, len(appDict))
	for _, appEntry := range appDict {
		models := appEntry["models"].([]map[string]any)
		sort.Slice(models, func(i, j int) bool {
			return models[i]["name"].(string) < models[j]["name"].(string)
		})
		appEntry["models"] = models
		appList = append(appList, appEntry)
	}
	sort.Slice(appList, func(i, j int) bool {
		return strings.ToLower(appList[i]["name"].(string)) < strings.ToLower(appList[j]["name"].(string))
	})
	if s.AppList != nil {
		appList = s.AppList(r, appList)
	}
	return appList
}

// appVerboseName returns the human-readable name for appLabel.
func (s *AdminSite) appVerboseName(appLabel string) string {
	if s.Apps != nil && appLabel != "" {
		if cfg, err := s.Apps.ByLabel(appLabel); err == nil {
			return apps.VerboseName(cfg)
		}
	}
	if appLabel == "" {
		return "Default"
	}
	return titleCase(appLabel)
}

// prefix returns the normalized mount prefix without a trailing slash.
func (s *AdminSite) prefix() string {
	p := strings.TrimRight(s.Prefix, "/")
	if p == "" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		return "/" + p
	}
	return p
}

// siteName returns the instance namespace, defaulting to "admin".
func (s *AdminSite) siteName() string {
	if s.Name != "" {
		return s.Name
	}
	return defaultSiteName
}

// String returns "AdminSite(name='<Name>')", as Django's AdminSite.__repr__
// does. A Go site has no subclasses, so the class name is always AdminSite.
func (s *AdminSite) String() string {
	return fmt.Sprintf("AdminSite(name='%s')", s.siteName())
}

// siteTitle returns SiteTitle or the Django default.
func (s *AdminSite) siteTitle() string {
	if s.SiteTitle != "" {
		return s.SiteTitle
	}
	return defaultSiteTitle
}

// siteHeader returns SiteHeader or the Django default.
func (s *AdminSite) siteHeader() string {
	if s.SiteHeader != "" {
		return s.SiteHeader
	}
	return defaultSiteHeader
}

// indexTitle returns IndexTitle or the Django default.
func (s *AdminSite) indexTitle() string {
	if s.IndexTitle != "" {
		return s.IndexTitle
	}
	return defaultIndexTitle
}

// siteURL returns the URL of the "View site" link for r: SiteURL, or the
// script name of r (urls.ScriptName) in place of "/". An empty SiteURL
// hides the link.
func (s *AdminSite) siteURL(r *http.Request) string {
	if name := urls.ScriptName(r); s.SiteURL == "/" && name != "" {
		return name
	}
	return s.SiteURL
}

// indexURL returns the URL of the admin index.
func (s *AdminSite) indexURL() string {
	if u := s.reverse("index"); u != "" {
		return u
	}
	return s.prefix() + "/"
}

// loginURL returns the login URL, honoring an explicit custom LoginURL while
// adapting to a customized Prefix when LoginURL was left at its default.
func (s *AdminSite) loginURL() string {
	if s.LoginURL != "" && (s.LoginURL != defaultLoginURL || s.prefix() == defaultPrefix) {
		return s.LoginURL
	}
	if u := s.reverse("login"); u != "" {
		return u
	}
	return s.prefix() + "/login/"
}

// logoutURL returns the URL of the admin logout view.
func (s *AdminSite) logoutURL() string {
	if u := s.reverse("logout"); u != "" {
		return u
	}
	return s.prefix() + "/logout/"
}

// passwordChangeDoneURL returns the URL of the password-change-done view.
func (s *AdminSite) passwordChangeDoneURL() string {
	if u := s.reverse("password_change_done"); u != "" {
		return u
	}
	return s.prefix() + "/password_change/done/"
}

// appIndexURL returns the URL of the app index for appLabel.
func (s *AdminSite) appIndexURL(appLabel string) string {
	if u := s.reverse("app_list", urls.Kwargs{"app_label": appLabel}); u != "" {
		return u
	}
	return s.prefix() + "/" + appLabel + "/"
}

// changelistURL returns the URL of e's changelist.
func (s *AdminSite) changelistURL(e *entry) string {
	if u := s.reverse(e.urlName("changelist")); u != "" {
		return u
	}
	return s.prefix() + "/" + e.routePrefix()
}

// addURL returns the URL of e's add view.
func (s *AdminSite) addURL(e *entry) string {
	if u := s.reverse(e.urlName("add")); u != "" {
		return u
	}
	return s.prefix() + "/" + e.routePrefix() + "add/"
}

// changeURL returns the URL of e's change view for pk, quoted as by
// Quote.
func (s *AdminSite) changeURL(e *entry, pk any) string {
	if u := s.reverse(e.urlName("change"), quotePK(pk)); u != "" {
		return u
	}
	return fmt.Sprintf("%s/%s%s/change/", s.prefix(), e.routePrefix(), quotePK(pk))
}

// historyURL returns the URL of e's history view for pk, quoted as by
// Quote.
func (s *AdminSite) historyURL(e *entry, pk any) string {
	if u := s.reverse(e.urlName("history"), quotePK(pk)); u != "" {
		return u
	}
	return fmt.Sprintf("%s/%s%s/history/", s.prefix(), e.routePrefix(), quotePK(pk))
}

// deleteURL returns the URL of e's delete view for pk, quoted as by
// Quote.
func (s *AdminSite) deleteURL(e *entry, pk any) string {
	if u := s.reverse(e.urlName("delete"), quotePK(pk)); u != "" {
		return u
	}
	return fmt.Sprintf("%s/%s%s/delete/", s.prefix(), e.routePrefix(), quotePK(pk))
}
