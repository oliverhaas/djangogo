// Package admindocs is the counterpart of django.contrib.admindocs: pages in
// the admin that document the template tags and filters, the models and the
// views of a project, and the search path of a template. Only the staff of
// the admin site see them; others go to the login page of the site.
//
// Install the app with a pointer. It takes the admin site from the
// application and mounts the pages under "admin/doc/":
//
//	app, err := djangogo.New(settings, auth.App{}, contenttypes.App{}, admin.App{}, &admindocs.App{})
//
// Without the application, mount URLs with the site:
//
//	routes = append(routes, urls.Include("admin/doc/", "", admindocs.URLs(admindocs.Options{Site: site})...)...)
//
// The admin's base template links to the pages when they are mounted.
//
// # Doc strings
//
// Go has no docstrings at run time. A model or a view documents itself with
// a method:
//
//	func (Person) Doc() string { return "Stores a person, related to :model:`shop.Company`." }
//
// Doc (the interface Documented) gives the doc string of a model struct and
// of a view handler; for a view the handlers it wraps are asked too,
// through their Unwrap() http.Handler methods. MethodDocs (the interface
// MethodDocumented) gives the doc strings of the methods of a model. The
// first paragraph of a doc string is its summary; a last paragraph of
// "Name: value" lines is metadata. The text is reStructuredText with the
// roles :model:, :view:, :template:, :tag: and :filter:, of which ParseRST
// renders a subset. The built-in tags and filters have Django's doc
// strings; Options.Libraries and App.Libraries document other template
// libraries.
//
// The model pages list the fields with their types, the relations to many
// objects as "<accessor>.all" and "<accessor>.count", the methods without
// arguments as fields and the other methods with the types of their
// arguments. A custom value type describes its fields with a Description
// method (the interface Describer).
//
// XViewMiddleware answers HEAD requests of the staff with the view of the
// page in the X-View header, for the bookmarklet of the documentation.
//
// # Mapping from Django
//
//	"django.contrib.admindocs" in INSTALLED_APPS   &admindocs.App{}
//	django.contrib.admindocs.urls                  admindocs.URLs(opts)
//	middleware.XViewMiddleware                     admindocs.XViewMiddleware(internalIPs...)
//	utils.trim_docstring / parse_docstring         admindocs.Trim / admindocs.ParseDocstring
//	utils.parse_rst                                admindocs.ParseRST
//	views.simplify_regex                           admindocs.SimplifyRegex
//	utils.replace_named_groups                     admindocs.ReplaceNamedGroups
//	utils.replace_unnamed_groups                   admindocs.ReplaceUnnamedGroups
//	utils.remove_non_capturing_groups              admindocs.RemoveNonCapturingGroups
//	utils.replace_metacharacters                   admindocs.ReplaceMetacharacters
//	utils.strip_p_tags                             admindocs.StripPTags
//	views.get_return_data_type                     admindocs.GetReturnDataType
//	views.get_readable_field_data_type             admindocs.ReadableFieldDataType
//	a model or view docstring                      a Doc() string method
//	Field.description                              a Description() string method
//
// Django needs docutils for the pages and shows a page that asks for it
// without it. The reST subset is built in, so that page does not exist.
package admindocs
