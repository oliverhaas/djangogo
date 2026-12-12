# Differences from Django

Djan-Go-Go follows Django 6.0.3. This page lists the known differences.
[`fidelity/divergences.md`](../fidelity/divergences.md) lists the differences
of the template engine one by one.

## Model fields

- A nullable column needs a pointer field (`*int64`). A plain field reads NULL
  as its zero value.
- A declared `default=` replaces an explicit Go zero value. Django keeps the
  explicit value.
- A `db_default` (the `db_default=` tag or `orm.Meta.DBDefault`) applies to a
  field that holds its Go zero value.
- A callable default and the value of `on_delete=SET(callable)` come from
  `orm.Meta.DefaultFunc` and `orm.Meta.OnDeleteSet`. Their functions get a
  context.
- A generated field (Django's `GeneratedField`) takes the tag
  `generated=stored` or `generated=virtual`, and its expression comes from
  `orm.Meta.Generated`. PostgreSQL has no virtual generated columns. A
  generated field cannot be the primary key. As in Django, a migration cannot
  change the expression or the persistence of a generated field: remove the
  field and add it again.
- There are no composite primary keys.
- `Save` of an object with a non-zero primary key with a default runs an
  UPDATE first when the model does not embed `orm.RelCache`, because such an
  object does not record that it is unsaved. Django inserts it without the
  UPDATE. `Create` or `orm.ForceInsert()` skips the UPDATE.
- Only a model that embeds `orm.RelCache` records the state of its objects
  (`orm.State`, Django's `_state`).
- A Go field name that ends in digits gets no underscore in snake case:
  `Parent1` becomes `parent1`.
- A custom field type (`orm.CustomValue`, Django's field subclass) uses the
  column of the base field that its `type=` tag names, or the type of its
  `db_type=` tag. One `db_type=` holds for every database. Django's `db_type`
  can depend on the connection.
- `FieldFile.Delete` removes the file but does not save the object. Django's
  `delete()` saves it.
- An image field sets its width and height fields at save, not on assignment.

## Model options

- `orm.Meta` holds the options of Django's `Meta`. Unmanaged models use
  `Unmanaged` (Django's `managed=False`), table comments use `TableComment`,
  and `RequiredDBFeatures` takes the feature names of `orm.Feature`.
- The tag `db_comment=` sets a column comment. PostgreSQL stores table and
  column comments, SQLite neither. A changed comment alone does not rebuild a
  SQLite table.
- The tag `db_collation=` sets the collation of a char or text field. A
  foreign key and the column of an auto-created many-to-many table take the
  collation of the key they refer to.
- The tag `db_type=` gives a column its own type, such as `db_type=citext`. A
  foreign key takes the type of the key it refers to.
- For an unmanaged model, a migration records only `Unmanaged`. Django's
  `AlterModelOptions` also records `verbose_name`, `ordering` and the other
  options that change no table.
- Of two fields with the same name in a diamond of abstract bases, the field
  nearest to the model struct wins, by Go's selector rules. Django resolves
  the bases depth-first.
- A model can embed several concrete parents. The first parent link is the
  primary key. Each further parent gets the one-to-one link `<parent>_ptr`,
  and the tag `parent_link=<name>` on the embedded struct names a link.
- In a diamond of concrete parents, the ORM reads and writes the copy of the
  common ancestor that Go promotes, and saves its table once.
- The reverse one-to-one relation from a parent to its child has the name of
  the Go type of the child.
- Deleting a child deletes the rows of its parents unless `orm.KeepParents()`
  is given.
- A constraint cannot refer to a field across a relation and cannot hold a
  subquery.
- A migration writes the condition and the expressions of a constraint as Go
  code. This covers every expression except aggregates, window expressions
  and the time zone of `In`.
- As in Django, SQLite creates no unique constraint with `Deferrable` or
  `Include`. It also creates none with `NullsNotDistinct`, which needs
  PostgreSQL 15.
- Tablespaces (`Meta.DBTablespace`, the `db_tablespace` tag,
  `Index.DBTablespace`) work on PostgreSQL. SQLite ignores them. As in Django,
  a migration does not move an existing table or index to another tablespace.

## Databases

- An application opens every alias of `Settings.Databases`. A query runs on
  the handle it starts from.
- With database routers, `Application.DB` asks the routers for the database of
  each queryset. `Application.Database` returns handles that skip the routers,
  the Go form of `using()`.
- `FK.Fetch` has no instance to pass to the routers as a hint. Without an
  answer from a router, it reads from the default database. Django reads from
  the database of the instance.
- Without routers, the ORM refuses a relation between objects of two databases
  when both objects record their database (`orm.RelCache`). The ORM checks a
  key set with `SetObject` when the object is saved. Django checks the
  assignment.
- A save, delete or many-to-many handler reads the database alias with
  `orm.Using(ctx)`, Django's `using` argument.
- `Database.TimeZone` (Django's `TIME_ZONE` of a database) makes SQLite store
  a datetime as its wall time in that zone, without an offset. On PostgreSQL
  it sets the session `TimeZone`. As with Django's cursor, SQL run with
  `DB.Exec` or `SQL()` gets no conversion.
- Without `Database.TimeZone`, a PostgreSQL session keeps the time zone of the
  server. Django sets UTC.
- `Application.ConnectionCreated` (Django's `connection_created`) gives a
  receiver the connection of the driver. Django gives the database wrapper. A
  pool opened with `sqlite.Open` or `postgres.Open` outside an application
  sends nothing.
- A manual transaction is bound to a context. `DB.Begin` stands for
  `set_autocommit(False)`. After `DB.Commit` or `DB.Rollback`, the context
  runs no queries until the next `Begin`. There is no `AUTOCOMMIT` setting.

## Queries

- In the SQL of a constraint or an index, the date and time transforms
  (`__year`, `__date`, `__hour` and the others), `Extract` and `Trunc` read a
  datetime in UTC. Django uses the current time zone.
- Without `UseTZ`, a query reads a datetime in UTC, as stored, and the
  serializers write it with the offset of UTC. Django writes a naive datetime.
- A transform of `RegisterTransform` and a lookup of `RegisterLookup` apply to
  one field kind. Django's registration on `CharField` also covers its
  subclasses.
- A lookup of a transform is registered for the name of the transform. Django
  registers it on the transform class, which can have several names.
- A lookup builds its condition from expressions. It cannot write its own SQL
  per database, as Django's `as_sql` and `as_postgresql` do.
- There are no fetch modes.
- `OrderBy` adds its terms after the ordering that the queryset already has.
  Django's `order_by()` replaces it. `OrderBy()` without arguments clears the
  ordering.
- `Extra` (Django's `extra()`) writes its parameters as `?`, so a `%s` in its
  SQL needs no escape.
- After `Values` with keys, the rows leave out the `Select` names of `Extra`.
  `Extra` after `DateTimes` or `Dates` has no counterpart.
- `Aggregate` on a queryset of `Union`, `Intersection` or `Difference`
  computes `Count("*")` only.
- As in Django, the querysets that `Union`, `Intersection` and `Difference`
  combine on SQLite cannot have `OrderBy`, `Limit` or `Offset`. The default
  ordering of their model is ignored. Django refuses it.
- `SelectRelated` needs field names, because Django 6.1 deprecates
  `select_related()` without arguments.
- A model keeps prefetched reverse and many-to-many sets only when it embeds
  `orm.RelCache`.
- A field that `Defer` or `Only` leaves out holds its zero value until
  `RefreshFromDB` loads it, and the model must embed `orm.RelCache`. Django
  loads the field when code reads it.
- `Raw` leaves the fields missing from a result at their zero value.

## Migrations

- Generated migration files register through `init()`. A separate `migrate`
  process sees them only after the main package blank-imports each
  `migrations/<app>` package and the binary is rebuilt. `makemigrations`
  prints the import line.
- As with Django's `RunPython`, `makemigrations` cannot write `RunGo`
  operations. Add them by hand.
- A new `auto_now_add` field fills the existing rows with the time at which
  the migration runs. Django asks for a default.

## Templates

- The engine is built on pongo2. The `i18n`, `l10n` and `cache` tag libraries
  are missing, and the output is in English only.
- Every engine of `Settings.Templates` and `Settings.ExtraTemplates` runs the
  Django template language. There is no Jinja2 backend.
- A view renders with the engine it gets, so `Engines.FindTemplate` replaces
  Django's search of every engine.
- Custom filters and tags come from a `templates.Library` that
  `templates.Register` adds to every engine, so `{% load %}` has no effect.
- A custom filter does not get the autoescape setting. The arguments of a
  filter are not counted when the template compiles.
- A relation renders empty unless the view loaded it with `SelectRelated` or
  `PrefetchRelated`.
- A time that a template reaches through a struct or a method that is not of a
  model shows in the default time zone, not in the current time zone of the
  request.
- `templates.FormatHTML` takes the verbs of `fmt` (`%s`, `%[2]d`).
  `format_html` takes `{}` and keyword placeholders.

## Forms

- There is no localization. `SelectDateWidget.DateFormat` and `InputFormat`
  replace the date formats of a locale.
- A `forms.Renderer` renders forms, fields, labels, error lists and formsets
  under Django's template names. Widgets render in Go code, so a renderer
  cannot replace a widget template (Django's widget `template_name`).
- A `<legend>` has no `for` attribute, because HTML does not allow it there.
- The widget options of `ModelChoiceField` and `ModelMultipleChoiceField` do
  not carry the model instance.
- A `limit_choices_to` function runs on each query of the options. Django runs
  it once per form.

## File uploads

- A body of unknown length (chunked transfer encoding) is parsed, and its
  files go to temporary files. Django reads no data from such a body.
- After a parse error, a later `files.ParseForm` returns the error again.
  Django returns empty data.

## Admin

- The `FormClass` of `FormfieldOverrides` does not apply to a relation, which
  keeps its choice field.
- The scripts and pages are in English only.
- A search field with `@` uses `icontains`, not full-text search.
- A template option such as `ChangeFormTemplate` names one template, not a
  list.
- Blocks that Django names with hyphens, such as `object-tools-items`, have
  underscores.
- The tag `{% get_admin_log %}` needs `admin.LogLibrary()` registered with
  `templates.Register`. The index page of the admin lists the recent actions
  without it.

## Auth

- `PasswordResetForm.Save` needs a request or a `DomainOverride`. Django's
  form also finds the site of `SITE_ID` without a request.
- A password reset view without `SuccessURL` redirects to `done/` below its own
  path, not to a named URL.
- `LoginRequiredMiddleware` sees `LoginNotRequired` and the guards only on the
  handler of the route or through `Unwrap` methods.
- `RemoteUserMiddleware` reads the username from a request header that the
  caller names, not from the variable `REMOTE_USER` of the web server. The web
  server must remove that header from the requests of clients.
- In templates, `perms` does not grant an active superuser the permissions
  that are missing from the database, and `user` has no related objects such
  as groups.

## Sessions and messages

- There are no cache or cache_db session stores.
- The database store needs a database and the installed `sessions` app.
  Without them, sessions use signed cookies.
- A message added after the response headers are written is lost.
- Reading `messages` in a template, also in `{% if messages %}`, marks them as
  read.

## Sitemaps

- There are no i18n sitemaps (alternate languages).
- The views list the sections in the order of their names.
- The index shows the offset of a lastmod time. Django leaves it out for a
  naive datetime.

## Feeds

- An empty string stands for Django's None, so an item with an empty
  description has no description element.
- Every date shows the offset of its time zone, because Go has no naive
  datetime.
- A feed without a language is in "en-us".
- A feed response has `Last-Modified` when one of its items has a publication
  or update date.

## Redirects and flat pages

- The redirects app does not register its admin. Register `redirects.Admin()`
  with the admin site from an app of the project.
- The flat pages app does not register its admin either. Register
  `flatpages.Admin(db, trailingSlash)` with the admin site, and
  `flatpages.Library(db)` with `templates.Register` for the
  `{% get_flatpages %}` tag.
- Without `Options.Debug`, an error of the flat pages fallback middleware
  sends the 404 and logs the error.
- A POST without a CSRF token gets a 403 also for a flat page that does not
  exist, because the CSRF middleware checks every request with a method other
  than GET, HEAD, OPTIONS or TRACE before the URL resolves.

## Mail

- Headers fold and parse as in the email package of Python 3.14, which fixes
  bugs of earlier versions. Django on Python 3.12 or 3.13 writes some long
  headers with encoded words differently, and raises an `IndexError` for an
  address such as `to@`.
- A header of a parsed message that holds 8-bit bytes keeps its lines. Python
  encodes it.

## Error reports

- The technical 500 page and the error mail show the Go stack trace as text,
  without the local variables and source lines of each frame.
- To render your own report, for example from a template, set
  `Application.ExceptionReporter` (Django's `DEFAULT_EXCEPTION_REPORTER`) or
  call `middleware.WithExceptionReporter` in a view.
  `Application.ExceptionReporterFilter` and
  `middleware.WithExceptionReporterFilter` change what the report hides.

## Tasks

- A task function has the signature `tasks.Func`. It takes its arguments as
  JSON values and reads its task context with `tasks.FromContext`. Django
  passes the context as the first argument of a `takes_context` task.
- There are no async tasks.
- As in Django, only the immediate and dummy backends ship. A backend for
  workers embeds `tasks.BaseBackend` and finds a task function by its path
  with `tasks.Lookup`.

## Management commands

- The auto-reloader of `runserver` needs the `go` command and the source of
  the program. It rebuilds the whole program when a source file changes.
- A receiver of `Application.AutoreloadStarted` (Django's
  `autoreload_started`) can watch more files with `Reloader.WatchDir` and a
  glob such as `**/*.toml`. A change of one of them restarts the server
  without a build.
- There is no Watchman reloader. The reloader polls only the sources in the
  local modules, not the standard library or the module cache. Django polls
  every imported module.
- `shell` is a query shell over the models, not a Go REPL.
- `collectstatic --link` copies the embedded static files of the apps, because
  they have no path to link to.
- With `Application.StaticStorage` (a staticfiles storage such as S3),
  `collectstatic` saves the files in that storage without post-processing,
  and `{% static %}` still builds its URLs from `Settings.StaticURL`.
- A `startproject` or `startapp` template is a Go `text/template` with the
  delimiters `[[` and `]]`, not a Django template. It cannot be an lzma or xz
  archive or an ftp URL.
- `createsuperuser` reads answers line by line when stdin is not a terminal.
