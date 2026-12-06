# Djan-Go-Go

[![Go Reference](https://pkg.go.dev/badge/github.com/oliverhaas/djangogo.svg)](https://pkg.go.dev/github.com/oliverhaas/djangogo)
[![CI](https://github.com/oliverhaas/djangogo/actions/workflows/ci.yml/badge.svg)](https://github.com/oliverhaas/djangogo/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/oliverhaas/djangogo)](https://goreportcard.com/report/github.com/oliverhaas/djangogo)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Djan-Go-Go ports the Django developer experience to Go. You declare a model as a
Go struct with `orm` tags; at startup the framework reflects over the registered
structs to build model metadata, and that one source of metadata drives the ORM,
migrations, admin, and forms. It compiles to a single static binary with no
runtime Python and supports SQLite and PostgreSQL.

## Status

Proof-of-concept. The milestones below are implemented. The public APIs are
unstable and can change between commits.

- **M1 Spine.** Settings, the app registry, and a `manage`-style command
  dispatcher with a runserver.
- **M2 ORM core.** Struct-tag model metadata, a registry, and a lazy generic
  `Query[T]` query builder (Filter, Exclude, OrderBy, Limit, Get, All, Count,
  Create, Update, Delete).
- **M3 Migrations.** State autodetection, generated migration files, a runner,
  and a `migrations` recorder, wired to `makemigrations` and `migrate`.
- **M4 relations + PostgreSQL.** `FK[T]` foreign keys, relation resolution,
  `SelectRelated` joins, signals, transactions, and a PostgreSQL backend
  alongside SQLite.
- **M5 web layer.** A `urls` router with named-route reverse, a pongo2 template
  engine with Django-style tags, and generic `ListView`/`DetailView`.
- **M6 forms + admin.** Form fields and widgets, `ModelForm` from model
  metadata, sessions, CSRF, password hashing and auth, and a staff-gated admin
  site with add/change/delete views.
- **M7 fidelity + scaffolding.** A Django-as-oracle template fidelity harness,
  project/app scaffolding, and this documentation plus a runnable example.
- **M8 Django fidelity.** `createsuperuser`, snake_case template field access, a
  Django-style `ModelForm`, and the `auto_now`, `default=` and `choices=` tags.
- **M9 spec completion.** Django's URL dispatch, auth tables and password
  hashers, sessions, CSRF, messages, generic views and commands; Django's field
  kinds, `orm.Meta`, model validation, reverse, one-to-one and many-to-many
  relations with `PrefetchRelated`; the admin's URL layout, permissions, changelist and actions;
  email and the password reset views; and SQL fidelity tests for queries and
  migrations.

## Quickstart

Declare a model. An integer field named `ID` is auto-promoted to the primary
key; `orm` tags set column types and constraints.

```go
type Post struct {
	ID        int64
	Title     string `orm:"max_length=200"`
	Body      string `orm:"type=text"`
	Published bool
	CreatedAt time.Time
}
```

Register the model, resolve relations, freeze the registry, and open a database:

```go
reg := orm.NewRegistry()
reg.Register(&Post{})
reg.Resolve()
reg.Freeze()

sdb, _ := sqlite.Open("blog.sqlite3")
db := orm.NewDB(sdb, sqlite.New(), reg)
```

Generate and apply migrations from the CLI built on `djangogo.New`:

```console
go run . makemigrations
go run . migrate
```

Query with the generic `Query[T]` builder:

```go
posts, _ := orm.Query[Post](db).
	Filter("published", true).
	OrderBy("-created_at").
	All(ctx)

post, _ := orm.Query[Post](db).Get(ctx, "id", 1)
```

Register the model in the admin site:

```go
site, _ := admin.NewAdminSite(db)
admin.Register[Post](site, admin.ModelAdmin{
	ListDisplay: []string{"ID", "Title", "Published"},
	Ordering:    []string{"-id"},
})
router := urls.NewRouter(site.Routes()...)
```

See [`examples/blog`](examples/blog) for a full application that wires the public
list and detail pages and the admin together; run it with `go run ./examples/blog`.

`startproject` and `startapp` create a project or an app from a built-in
template, or with `--template` from a directory, a tar or zip archive or an
http(s) URL of an archive. As in Django, a directory or file name that contains
`project_name` (or `app_name`) gets the given name. The files with an extension
from `-e` (default `go`) or a name from `-n` (default `go.mod`) are rendered
with Go's `text/template` between `[[` and `]]`. The context has `project_name`
or `app_name`, `project_directory` or `app_directory`,
`camel_case_project_name` or `camel_case_app_name`, `secret_key` for a
project, `djangogo_version`, `go_version`, `template`, `extensions`, `files`,
`verbosity` and, with `-x`, `exclude`. A file name ending in `-tpl` loses that
suffix, so a template's `.go` files can be stored as `main.go-tpl` and stay
out of the build. Rendered `.go` files are formatted with gofmt. Directories
that start with a dot are skipped; with `-x`, only `.git`, `__pycache__` and
the named directories are.

```console
go run . startproject --template https://example.com/blog_template.tgz blog
```

## Package map

| Package           | Responsibility                                                              |
| ----------------- | -------------------------------------------------------------------------- |
| `conf`            | Typed application settings and boot-time validation.                       |
| `apps`            | The app registry and the `Config`/`ModelProvider` app contracts.           |
| `manage`          | The CLI command dispatcher and its shell completion.                       |
| `orm`             | Model metadata, the registry, and the generic `Query[T]` builder.          |
| `orm/backends`    | Dialect implementations: `sqlite` and `postgres`.                          |
| `migrations`      | Autodetection, generated migration files, the runner, and the recorder.    |
| `auth`            | Users, groups, permissions, password hashing, auth middleware and signals. |
| `dispatch`        | `Signal`, the receivers that code calls when an event happens.             |
| `sessions`        | Per-request sessions with signed-cookie, database and file stores.         |
| `csrf`            | CSRF token middleware.                                                      |
| `csp`             | Content Security Policy headers, their nonce, and per-view policy overrides. |
| `signing`         | Signed values, `Dumps`/`Loads` and signed cookies with Django's signatures. |
| `urls`            | Route declaration, a `ServeMux` router, named-route reverse, and IRI/URI conversion. |
| `views`           | Request/response helpers, generic `ListView`/`DetailView`, the date-based archive views and the contenttypes `shortcut` view. |
| `templates`       | A pongo2 engine with Django's tags and filters, humanize's among them.     |
| `forms`           | Form fields, widgets, file uploads, and `ModelForm` from model metadata.   |
| `validators`      | Django's validators and `ValidationError`, shared by models and forms.     |
| `timezone`        | The default time zone of the settings and the current one of a request.  |
| `admin`           | The admin site: changelist, actions, add/change/delete, history, permissions. |
| `admindocs`       | Admin pages that document the models, views and template tags of a project. |
| `scaffold`        | Project and app scaffolding used by `startproject`/`startapp`.             |
| `contenttypes`    | Content types of the installed models.                                     |
| `sites`           | The `Site` model and the current site of a request (Django's sites framework). |
| `sitemaps`        | XML sitemaps of the URLs of a site and the sitemap index views.            |
| `feedgenerator`   | RSS 2.0, RSS 0.91 and Atom 1.0 feed documents.                             |
| `syndication`     | Views that serve the RSS or Atom feed of a channel and its items.          |
| `redirects`       | Redirects of the old paths of a site, for the pages that are not found.    |
| `flatpages`       | Simple HTML pages of a site, stored in the database.                       |
| `messages`        | One-time messages for the next page, in a signed cookie or the session.    |
| `mail`            | Email messages and the SMTP, console, file, locmem and dummy backends.     |
| `tasks`           | Background tasks, their results, and the immediate and dummy backends.     |
| `files`           | File storages, uploaded files, upload handlers and `STORAGES` aliases.     |
| `middleware`      | Host validation, security headers, X-Frame-Options, gzip, error pages.     |
| `httpcache`       | Cache-Control, Vary and ETag headers, conditional GET and its decorators.  |
| `staticfiles`     | Static file finders, `collectstatic` with hashed names and a manifest, `findstatic` and debug serving. |
| `checks`          | The system check framework behind the `check` command.                     |
| `djangotest`      | Django's test client, assertions and per-test databases.                   |
| `fidelity`        | Django-as-oracle harnesses for templates, query SQL and migration SQL.     |

## Django fidelity

`fidelity/` holds Django-as-oracle differential harnesses. Django 6.0.3
writes committed golden files (see `fidelity/oracle`), and the Go tests compare
against them without Python:

- **Templates:** canonical template and context cases render with the pongo2
  engine and must match Django's DTL output byte for byte.
- **Query SQL:** canonical ORM queries run on SQLite and PostgreSQL. The tests
  compare the normalized SQL and parameters with Django's compiler and the
  results on a fixture dataset.
- **Migration SQL:** canonical operations compile on both dialects and are
  compared with Django's `sqlmigrate`. The tests also check the resulting SQLite
  schema and run every case on a live PostgreSQL server.
- **Mail headers:** the folded headers and the parsed addresses of the `mail`
  package must match those of Python's email package, which Django's messages
  use. These goldens come from Python 3.14 (see "Known limitations").

`go generate ./fidelity/...` regenerates all golden files; the mail goldens
need Python 3.14 (`uv python install 3.14`). Known differences are
skipped with a reason and listed in `fidelity/divergences.md`,
`fidelity/query_sql_divergences.md` and `fidelity/migration_sql_divergences.md`.

## Known limitations

Djan-Go-Go covers a large part of Django's developer experience, but not all of
it. The known gaps are below. The template engine's divergences from Django are
listed one by one in [`fidelity/divergences.md`](fidelity/divergences.md).

- **Model fields:** a generated field (Django's `GeneratedField`) takes
  the tag `generated=stored` or `generated=virtual` and its expression from
  `orm.Meta.Generated`; PostgreSQL has no virtual generated columns, a
  generated field cannot be the primary key, and a migration cannot change
  the expression or the persistence of a generated field (remove and re-add
  it, as in Django). No composite primary keys. `FieldFile.Delete` removes the file but does not
  save the object, where Django's `delete()` saves it. An image field sets
  its width and height fields at save, not on assignment. A `db_default`
  (`db_default=` tag or `orm.Meta.DBDefault`) applies to a field that holds
  its Go zero value. A callable default and the
  value of `on_delete=SET(callable)` come from `orm.Meta.DefaultFunc` and
  `orm.Meta.OnDeleteSet`, whose functions get a context. Use a pointer field
  (`*int64`) for a nullable column: a plain field reads NULL as its zero value.
  A declared `default=` replaces an explicit Go zero value, where Django keeps
  the explicit value. A Go field name that ends in digits snake-cases without an
  underscore (`Parent1` becomes `parent1`). Only a model that embeds
  `orm.RelCache` records the state of an object (`orm.State`, Django's
  `_state`). `Save` of an object of another model with a non-zero primary key
  runs an UPDATE first, also when the key has a default, where Django inserts
  a new instance whose key has a default without the UPDATE.
  `Create` or `orm.ForceInsert()` skips the UPDATE. A custom field type
  (`orm.CustomValue`, Django's field subclass) uses the column of the base
  field that its `type=` tag names, or the type of the tag `db_type=`. One
  `db_type=` holds for every database, where Django's `db_type` can depend
  on the connection.
- **Model options:** `orm.Meta` has `ordering`, `unique_together`, `indexes`,
  verbose names, `db_table`, per-field choices, validators and error
  messages, `limit_choices_to`, `constraints`, managers, proxy models,
  unmanaged models (`Unmanaged`, Django's `managed=False`), table comments
  (`TableComment`, Django's `db_table_comment`), `SelectOnSave`
  (Django's `select_on_save`), `RequiredDBFeatures` and
  `RequiredDBVendor` (Django's `required_db_features` and
  `required_db_vendor`, with the feature names of Django in `orm.Feature`),
  abstract base models and multi-table inheritance. A field takes a column comment with
  the tag `db_comment=`; PostgreSQL stores both comments, SQLite neither,
  and a changed comment alone does not rebuild a SQLite table. A char or
  text field takes a collation with the tag `db_collation=` (Django's
  `db_collation`); a foreign key and the column of an auto-created
  many-to-many table take the collation of the key they refer to. The tag
  `db_type=` gives a column its own type, such as `db_type=citext`, as the
  `db_type` of a Django field subclass; a foreign key takes the type of the
  key it refers to. A migration records one option of
  an unmanaged model, `Unmanaged`: where Django's `AlterModelOptions`
  carries `verbose_name`, `ordering` and the other options that change no
  table, the Go operation carries `Unmanaged` alone. Of two fields
  of the same name in a diamond of abstract bases, the one nearest to the
  model struct wins, as Go's selector rules decide, where Django resolves
  the bases depth-first. A model can embed several concrete parents. The
  first parent link is the primary key, and each further parent gets the
  one-to-one link `<parent>_ptr`; the tag `parent_link=<name>` on the
  embedded struct names a link. In a diamond, the ORM reads and writes the
  copy of a common ancestor that Go promotes, and saves its table once. The reverse one-to-one relation from a parent to its child is
  named after the Go type of the child. Deleting a child deletes the rows of
  its parents unless `orm.KeepParents()` is given. The serializers write
  the fields a child declares itself, as Django's do. An inline formset
  finds a foreign key to an ancestor of its parent model.
  A constraint cannot refer to a field across a relation. SQLite does not
  create a unique constraint with `NullsNotDistinct`, which PostgreSQL 15
  needs, nor one with `Deferrable` or `Include`, as in Django. A migration
  writes the condition and expressions of a constraint as Go code, which
  covers every expression except aggregates, window expressions and the
  time zone of `In`. A constraint cannot hold a subquery. There is no
  `RenameIndex` operation. Tablespaces (`Meta.DBTablespace`, the
  `db_tablespace` tag, `Index.DBTablespace`) work on PostgreSQL; SQLite
  ignores them, and a migration does not move an existing table or index to
  another tablespace, as in Django.
- **Database:** an application opens every alias of `Settings.Databases`,
  and a query runs on the handle it starts from. With database routers,
  `Application.DB` asks them for the database of each queryset, and
  `Application.Database` returns handles that do not, the Go form of
  `using()`. `FK.Fetch` has no instance to pass the routers as a hint, so
  without a router answer it reads on the default database, where Django
  reads on the database of the instance. Without routers, a relation between
  objects of two databases is refused when both record their database
  (`orm.RelCache`). A key set with `SetObject` is checked when the object is
  saved, where Django checks the assignment. A save, delete or
  many-to-many handler reads the alias of the database with
  `orm.Using(ctx)`, Django's `using` argument.
  `Database.TimeZone` (Django's `TIME_ZONE` of a database) makes SQLite
  store a datetime as its wall time in that zone, without an offset, and
  sets the session `TimeZone` on PostgreSQL. SQL run with `DB.Exec` or
  `SQL()` gets no conversion, as with Django's cursor. Without
  `Database.TimeZone` a PostgreSQL session keeps the zone of the server,
  where Django sets UTC. `Application.ConnectionCreated` (Django's
  `connection_created`) gives a receiver the connection of the driver,
  where Django gives the database wrapper; a pool opened with `sqlite.Open`
  or `postgres.Open` outside an application sends nothing.
- **Querying:** the SQL of a constraint or an index reads a datetime in UTC
  in the date and time transforms (`__year`, `__date`, `__hour` and the
  others), `Extract` and `Trunc`, where Django uses the current time zone.
  Without `UseTZ` a query also reads a datetime in UTC, as it is stored,
  and the serializers write it with the offset of UTC, where Django writes
  a naive datetime.
  A transform of `RegisterTransform` and a lookup of `RegisterLookup` apply
  to one field kind, where Django's registration on `CharField` also covers
  its subclasses. A lookup of a transform is registered for the name of the
  transform, where Django registers it on the transform class, which can
  have several names. A lookup builds a condition from expressions, and
  cannot write SQL of its own per database as Django's `as_sql` and
  `as_postgresql` do. There are no fetch modes.
  `Extra` (Django's `extra()`) writes its parameters as `?`, so a `%s` in
  its SQL needs no escape. A second `Extra` with `OrderBy` adds to the
  ordering of the first, where Django replaces it, as `OrderBy` does. The
  `Select` names of `Extra` after `Values` with keys are left out of the
  rows, and `Extra` after `DateTimes` or `Dates` has no counterpart.
  `Aggregate` on a queryset of `Union`, `Intersection` or `Difference`
  computes `Count("*")` only. On SQLite, the querysets that these combine
  cannot have `OrderBy`, `Limit` or `Offset`, as in Django, but the
  default ordering of their model is ignored there, where Django refuses
  it.
  `SelectRelated` needs field names: Django 6.1 deprecates `select_related()`
  without arguments. A model keeps prefetched reverse and many-to-many sets
  only when it embeds `orm.RelCache`, and the queryset of an `orm.Prefetch`
  cannot be sliced. A field that `Defer` or `Only` leaves out holds its zero
  value until `RefreshFromDB` loads it, where Django loads it when read, and
  the model must embed `orm.RelCache`. `Raw` leaves the fields missing from a
  result at their zero value.
  A manual transaction is bound to a context: `DB.Begin` stands for
  `set_autocommit(False)`, and after `DB.Commit` or `DB.Rollback` the context
  runs no queries until the next `Begin`. There is no `AUTOCOMMIT` setting.
  `Pow` returns a float.
- **Migrations:** generated migration files register through `init()`. A
  separate `migrate` process sees them only after each `migrations/<app>` package
  is blank-imported in the main package and the binary is rebuilt;
  `makemigrations` prints the import line. `makemigrations` cannot write `RunGo`
  operations: add them by hand, as with Django's `RunPython`. A new
  `auto_now_add` field fills the existing rows with the time at which the
  migration runs, where Django asks for a default. A change
  to the type of a primary key does not change the foreign keys that reference
  it, and PostgreSQL rejects it.
- **Templates:** the engine is built on pongo2. The `i18n`, `l10n` and
  `cache` tag libraries are missing, and output is English only. A time
  that a template reaches through a struct or a method that is not of a
  model shows in the default time zone, not in the current one of the
  request.
  `{% lorem %}` is pongo2's tag. A relation renders empty unless the view
  loaded it with `SelectRelated` or `PrefetchRelated`. Custom filters and
  tags come from a `templates.Library` that `templates.Register` adds to
  every engine, so `{% load %}` has no effect. A custom filter does not get
  the autoescape setting, and the arguments of a filter are not counted
  when the template compiles. Every engine of `Settings.Templates`
  and `Settings.ExtraTemplates` runs the Django template language; there is
  no Jinja2 backend. A view renders with the engine it is given, so
  `Engines.FindTemplate` takes the place of Django's search of every engine.
  `templates.FormatHTML` takes the verbs of `fmt` (`%s`, `%[2]d`) where
  `format_html` takes `{}` and keyword placeholders.
- **Forms:** no localization; `SelectDateWidget.DateFormat` and
  `InputFormat` take the place of the date formats of a locale. A
  `forms.Renderer` renders forms, fields, labels, error lists and formsets
  under Django's template names, but widgets render in Go code, so a
  renderer cannot replace a widget template (Django's widget
  `template_name`). A `<legend>` has no `for` attribute, which
  HTML does not allow on it. The widget options of `ModelChoiceField` and `ModelMultipleChoiceField` do
  not carry the model instance, and a `limit_choices_to` function runs on each
  query of the options, where Django runs it once per form.
- **File uploads:** a body of unknown length (chunked transfer encoding) is
  parsed, and its files go to temporary files; Django reads no data from
  such a body. After a parse error a later `files.ParseForm` returns the
  error again, where Django returns empty data.
- **Admin:** an
  inline cannot edit the auto-created through model of a many-to-many field.
  The `FormClass` of `FormfieldOverrides` does not apply to a relation, which
  keeps its choice field. The scripts and
  pages are in English only. A search field with `@` uses
  `icontains`, not full-text search. A template option such as
  `ChangeFormTemplate` names one template, not a list. Blocks that Django names with hyphens, such as `object-tools-items`,
  have underscores. The tag `{% get_admin_log %}` needs
  `admin.LogLibrary()` registered with `templates.Register`; the index page
  of the admin lists the recent actions without it.
- **Auth:** `PasswordResetForm.Save` needs a request or a `DomainOverride`;
  Django's form also finds the site of `SITE_ID` without a request. A
  password reset view without `SuccessURL` redirects to `done/` below its own
  path, not to a named URL.
  `LoginRequiredMiddleware` sees `LoginNotRequired` and the guards only on the
  handler of the route or through `Unwrap` methods. `RemoteUserMiddleware`
  reads the username from a request header that the caller names, not from the
  variable REMOTE_USER of the web server, so the web server must remove that
  header from the requests of clients. In templates, `perms` does not grant an
  active superuser the permissions that are missing from the database, and
  `user` has no related objects such as groups.
- **Sitemaps:** there are no i18n sitemaps (alternate languages). The views
  list the sections in the order of their names. The index shows the offset
  of a lastmod time, where Django leaves it out for a naive datetime.
- **Feeds:** an empty string stands for Django's None, so an item with an
  empty description has no description element. Every date shows the offset
  of its zone, since Go has no naive datetime. A feed without a language is
  in "en-us". A feed response has `Last-Modified` when one of its items has a
  publication or update date.
- **Redirects:** the redirects app does not register its admin. Register
  `redirects.Admin()` with the admin site from an app of the project.
- **Flat pages:** without `Options.Debug`, an error of the fallback
  middleware sends the 404 and logs the error. A POST without a CSRF token
  answers 403 also for a page that does not exist, because the CSRF
  middleware checks every unsafe request before the URL resolves. The flat
  pages app does not register its admin. Register `flatpages.Admin(db,
  trailingSlash)` with the admin site from an app of the project, and
  `flatpages.Library(db)` with `templates.Register` for the
  `{% get_flatpages %}` tag.
- **Sessions and messages:** no cache or cache_db session stores. The
  database store needs a database and the installed `sessions` app; without
  them, sessions use signed cookies. A message added after the response
  headers are written is lost, and reading `messages` in a template, also in
  `{% if messages %}`, marks them as read.
- **Mail:** headers fold and parse as in the email package of Python 3.14,
  which fixes bugs of earlier versions: Django on Python 3.12 or 3.13 writes
  some long headers with encoded words differently, and raises an
  `IndexError` for an address such as `to@`. A header of a parsed message
  that holds 8-bit bytes keeps its lines, where Python encodes it.
- **Error reports:** the technical 500 page and the error mail show the
  Go stack trace as text, without the local variables and source lines of
  each frame that Django's traceback shows. Set
  `Application.ExceptionReporter` (Django's `DEFAULT_EXCEPTION_REPORTER`) or
  call `middleware.WithExceptionReporter` in a view to render your own
  report, for example from a template; `Application.ExceptionReporterFilter`
  and `middleware.WithExceptionReporterFilter` change what it hides.
- **Tasks:** a task function has the signature `tasks.Func`: it takes its
  arguments as JSON values and reads its task context with
  `tasks.FromContext`, where Django passes the context as the first argument
  of a `takes_context` task. There are no async tasks. As in Django, only the
  immediate and dummy backends ship; a backend for workers embeds
  `tasks.BaseBackend` and finds a task function by its path with
  `tasks.Lookup`.
- **Commands:** the auto-reloader of `runserver` needs the `go` command and
  the source of the program; it rebuilds the whole program when a source
  file changes. A receiver of `Application.AutoreloadStarted` (Django's
  `autoreload_started`) can watch more files with `Reloader.WatchDir` and a
  glob such as `**/*.toml`; a change of one restarts the server without a
  build. There is no Watchman reloader: the reloader polls only the sources
  in the local modules, not the standard library or the module cache, where
  Django's polls every imported module.
  `shell` is a query shell over the models, not a Go REPL.
  `collectstatic --link` copies the embedded static files of the apps,
  which have no path to link to. With `Application.StaticStorage` (a
  staticfiles storage such as S3), `collectstatic` saves the files in that
  storage without post-processing, and `{% static %}` still builds its URLs
  from `Settings.StaticURL`. A `startproject` or `startapp`
  template is a Go `text/template` with the delimiters `[[` and `]]`, not a
  Django template, and it cannot be an lzma or xz archive or an ftp URL.
  `createsuperuser` reads answers line by line when stdin is not a terminal.

## Testing

```console
go test ./...
```

PostgreSQL integration tests are skipped unless `DJANGOGO_TEST_POSTGRES_DSN`
points at a reachable database:

```console
DJANGOGO_TEST_POSTGRES_DSN="postgres://user:pass@localhost:5432/djangogo?sslmode=disable" go test ./...
```

The `Makefile` provides `make` (fmt + vet + test), `make test-race`,
`make cover`, and `make lint`. Requires Go 1.26+.

### The `djangotest` package

`djangotest` is the counterpart of Django's `django.test`. It offers:

- a stateful test client that drives an `http.Handler` in process, with cookies,
  sessions, login, redirects, and CSRF checks;
- Django's assertions as plain functions, with Django's failure messages;
- query capture (`AssertNumQueries`, `CaptureQueries`);
- the outbox of the locmem mail backend for a test (`LocmemMail`, then
  `mail.Outbox`);
- private test databases on SQLite and PostgreSQL.

A test that drives a view:

```go
func TestHome(t *testing.T) {
	c := djangotest.NewClient(t, handler)
	resp := c.Get("/")

	djangotest.AssertContains(t, resp, "Welcome")
	djangotest.AssertTemplateUsed(t, resp, "home.html")
}
```

A test that runs on every configured database:

```go
func TestCreatePost(t *testing.T) {
	djangotest.EachDB(t, []any{&Post{}}, func(t *testing.T, db *orm.DB) {
		err := orm.Query[Post](db).Create(context.Background(), &Post{Title: "Hello"})
		djangotest.AssertEqual(t, err, nil)

		n, _ := orm.Query[Post](db).Count(context.Background())
		djangotest.AssertEqual(t, n, int64(1))
	})
}
```

`EachDB` always runs on SQLite. It also runs on PostgreSQL when
`DJANGOGO_TEST_POSTGRES_DSN` is set. Each run gets its own database or schema,
so tests can run in parallel.

Django's test methods become plain Go test functions:

| Django                               | Go                                          |
| ------------------------------------ | ------------------------------------------- |
| `self.client.get("/x/")`             | `c.Get("/x/")`                              |
| `self.assertContains(response, "x")` | `djangotest.AssertContains(t, resp, "x")`   |
| `self.assertNumQueries(2, fn)`       | `djangotest.AssertNumQueries(t, db, 2, fn)` |

[`djangotest/doc.go`](djangotest/doc.go) has the full mapping and the
differences from Django.

Features are developed test first. Where Django has a test for the behavior,
that test is ported, and its doc comment cites the source in this form:

```go
// Ported from Django: tests/<file>.py::<Class>.<test>
```

Ported tests live in external test packages, in files named
`django_<area>_test.go`.

## License

[MIT](LICENSE)

The ported tests in `django_*_test.go` files derive from Django's test suite,
which uses the BSD 3-Clause license. See [LICENSE-DJANGO](LICENSE-DJANGO).
