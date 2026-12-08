# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project aims
to follow [Semantic Versioning](https://semver.org/) once it reaches a release.

## [Unreleased]

### Added

- Initial repository scaffold: module, CI, linting, CLI placeholder, and the
  build roadmap in `PLAN.md`.
- M1 Spine: typed settings (`conf`), the app registry (`apps`), and the
  `manage`-style command dispatcher with a runserver.
- M2 ORM core: struct-tag model metadata, the model registry, and the lazy
  generic `Query[T]` builder (Filter, Exclude, OrderBy, Limit, Get, All, Count,
  Create, Update, Delete).
- M3 Migrations: state autodetection, generated migration files, the runner, and
  the recorder, wired to `makemigrations` and `migrate`.
- M4 relations and PostgreSQL: `FK[T]` foreign keys, relation resolution,
  `SelectRelated` joins, ORM signals, transactions, and the PostgreSQL backend
  alongside SQLite.
- M5 web layer: the `urls` router with named-route reverse, the pongo2 template
  engine with `{% static %}`, `{% url %}`, and `{% csrf_token %}` tags, and the
  generic `ListView`/`DetailView`.
- M6 forms and admin: form fields and widgets, `ModelForm` from model metadata,
  sessions, CSRF middleware, password hashing and auth, and the staff-gated
  admin site with add/change/delete views.
- M7 fidelity and scaffolding: the Django-as-oracle template fidelity harness
  (12 cases byte-identical to Django 6.0.3), project/app scaffolding, an expanded
  README, and a runnable blog example under `examples/blog`.
- M8 Django fidelity: the `createsuperuser` command; snake_case template field
  access and the `__str__` label hook used by the admin, templates, and FK
  `<select>` options; end-to-end `{% url %}` reverse resolution; a real
  Django-style `ModelForm` (`FromModel`/`FromStruct` with field options and
  foreign keys rendered as a `<select>`); and the `auto_now`/`auto_now_add`,
  `default=`, and `choices=` model-field tags. `runserver` now mounts each app's
  `URLs()` and the admin, the scaffold generates a runnable admin/URLs/`__str__`
  project, and the blog example gains a `Comment` model with a working comment
  form.

- FK `on_delete` actions: `orm:"on_delete=cascade|set_null|restrict"` (default no
  action) parsed from the struct tag and emitted into the FK DDL on both the
  SQLite and PostgreSQL backends and through the migrations state/DDL/writer.
  `set_null` requires a nullable column, as Django enforces. Enforced on
  PostgreSQL; SQLite does not check foreign keys without the `foreign_keys` pragma.
- `makemigrations` warns on a likely field rename (a removed field and an added
  field of the same type), which the autodetector would otherwise emit as a
  drop + add that discards the column's data without notice.
- `djangotest`, the counterpart of `django.test`: you can now write Django-style
  tests in Go, with a stateful client, Django's assertions, and private test
  databases on SQLite and PostgreSQL. `NewClient` drives an `http.Handler` in
  process with cookies, sessions, login, redirects, and CSRF checks. The
  assertions (`AssertContains`, `AssertRedirects`, `AssertTemplateUsed`,
  `AssertNumQueries`, and others) fail with Django's messages. `NewDB` and
  `EachDB` give each test its own database or schema, and `EachDB` also runs on
  PostgreSQL when `DJANGOGO_TEST_POSTGRES_DSN` is set. Tests ported from
  Django's suite carry a `// Ported from Django: tests/<file>.py::<Class>.<test>`
  comment, and `LICENSE-DJANGO` holds Django's BSD 3-Clause license for them.
- ORM queries: `Filter`, `Exclude`, `OrderBy` and `Get` accept Django attribute
  names and `pk`, follow relations with `__`, and report an unknown name with
  Django's "Cannot resolve keyword" message. New: `Q` objects (OR, AND, NOT),
  `Values`, `ValuesList`, `Pluck`, `Distinct`, `Aggregate`, `Annotate` and `F`
  expressions; the `iexact`, `istartswith`, `iendswith`, `range`, `regex` and
  `iregex` lookups; `First`, `Last`, `GetOrCreate` (safe under concurrent
  creates), `UpdateOrCreate`, `BulkCreate`, `Save` and `InBulk`; raw SQL (`Raw`,
  `Exec`, `QueryRows`) that runs inside `Atomic` and counts in
  `AssertNumQueries`; `AtomicDurable`; and `ErrUniqueViolation`,
  `ErrForeignKeyViolation`, `ErrNotNullViolation` and `ErrCheckViolation` for
  `errors.Is`.
- ORM queries: Django's date and time transforms (`year`, `iso_year`, `month`,
  `day`, `week`, `week_day`, `iso_week_day`, `quarter`, `hour`, `minute`,
  `second`, `date` and `time`) work in `Filter`, `Exclude`, `OrderBy`, `Values`,
  `F` and aggregates, also across relations and chained with a lookup, for
  example `Filter("pub_date__year__gte", 2005)` or
  `Values("created_at__date")`. A datetime is read in UTC
  (`orm.TransformTimeZone`). The SQL is Django's on both databases: a year
  lookup is a `BETWEEN` on the column, and `Values` with `Annotate` groups a
  transform by its position in the SELECT list. A third-party backend gives the
  SQL through the new `orm.TransformDialect` interface.
- Migrations: `makemigrations` asks whether a field or a model was renamed and
  writes `RenameField` or `RenameModel`, so a rename keeps the column's data
  (`--noinput` answers no and warns). Each app has its own history under
  `migrations/<app>/` with dependencies across apps. `migrate <app> <name>` goes
  forward or back to a migration, `migrate <app> zero` unapplies an app, and
  each migration applies atomically. New commands `showmigrations` and
  `sqlmigrate`; new flags `makemigrations --dry-run --check --name --empty
  --noinput` and `migrate --fake --plan --noinput`; new operations `AddIndex`,
  `RemoveIndex`, `AlterUniqueTogether`, `AlterModelTable`, `RunSQL` and `RunGo`.
  A new required column on a table with rows is filled from the field default or
  from a one-off value that `makemigrations` asks for. On PostgreSQL, `AlterField`
  uses `ALTER COLUMN` instead of a table rebuild. `Application.OnPostMigrate`
  registers hooks that run after `migrate`, as Django's post_migrate.
- URLs and templates: Django URL dispatch with path converters, `re_path`,
  namespaces, `reverse` and `resolve`, `APPEND_SLASH` and 404 and 405 handlers.
  Template loading from several sources with `TemplateDoesNotExist`, the full
  `{% url %}` tag (keyword arguments and `as`), context processors, model
  contexts with relation attributes (`{{ post.author }}`, `{{ post.author_id }}`),
  `resetcycle` and named cycles, and Django's lexer, escaping, filters and float
  output.
- Auth: users, groups, permissions, content types and sessions use Django's
  tables (`auth_*`, `django_content_type`, `django_session`), so a Djan-Go-Go
  project and a Django project can share a database. Passwords use Django's hash
  formats (pbkdf2_sha256 at 1,200,000 iterations, argon2, bcrypt_sha256, scrypt)
  and are hashed again at login when the algorithm or work factor is old.
  Permissions are created for every model after `migrate`. New login, logout and
  password change views with Django's templates and safe `next` handling, the
  `LoginRequired`, `PermissionRequired`, `StaffRequired` and `UserPassesTest`
  guards, and password validators with Django's messages. Login cycles the
  session key and the CSRF token, and a password change logs out the other
  sessions of the user. Templates can use `{{ user.username }}`,
  `{% if user.is_authenticated %}` and `{% if perms.blog.add_post %}`.
- Sessions and CSRF: sessions support Django's cookie settings, expiry,
  expire-at-browser-close and save-every-request, and send `Vary: Cookie`. CSRF
  uses masked tokens, trusted origins with wildcards and `csrf.Exempt`, and
  answers a failure with Django's reason.
- Messages: a messages framework (`messages.Info(r, "...")`) with a template
  context processor, and `djangotest.AssertMessages`.
- Forms and views: forms render and validate like Django (input names, ids,
  labels, messages and HTML). A ModelForm keeps the defaults of omitted fields
  and reports an unknown field name. Generic views (`TemplateView`,
  `RedirectView`, `ListView`, `DetailView`, `FormView`, `CreateView`,
  `UpdateView`, `DeleteView`), pagination, `GetObjectOr404`, `GetListOr404`,
  Django-style 400, 403, 404 and 500 pages, and `djangotest.AssertFormError`.
- Commands: `changepassword`, `clearsessions`, `check` (with Django's deploy
  checks; checks also run before `runserver` and `migrate`), `collectstatic`,
  `findstatic`, `dbshell` and `shell` (a query shell over the models).
  `createsuperuser` validates the password, asks again after an invalid answer,
  and supports `--noinput` with `DJANGO_SUPERUSER_PASSWORD`. `help` groups the
  commands by app, and an unknown command suggests the closest one. `runserver`
  accepts `8080` and `0.0.0.0:8000`, prints Django's banner and a notice about
  unapplied migrations, logs requests and shuts down gracefully.
- Settings and the application: settings carry Django's names and defaults,
  and `DJANGOGO_*` environment variables and a `.env` file override them.
  `djangogo.New` opens PostgreSQL (`postgres`, `postgresql`, `pgx`), reads
  `DATABASE_URL`, and applies the settings to the components: sessions (the
  database store when `SessionEngine` is `db` and the `sessions` app is
  installed, else signed cookies), CSRF, auth (secret keys, login URLs,
  password hashers and validators by Django name), template directories and app
  templates, context processors by name, `APPEND_SLASH`, `DEBUG` and the
  `404.html` page. An unknown hasher, validator or context processor makes `New`
  fail with `ImproperlyConfigured`. The default middleware adds host validation,
  security headers, X-Frame-Options, gzip, the messages middleware and a
  technical 500 page in debug; `Application.Use` adds project middleware. Static
  files are served under `STATIC_URL` in debug.
- `startproject` generates a Django-style project: settings with an environment
  overlay and a new secret key, the `auth`, `contenttypes` and `sessions` apps,
  a sample app with a model, admin, views, namespaced URLs, templates, static
  files and a djangotest test, and migration packages that `main.go` already
  imports. `go run . makemigrations && go run . migrate` works without edits.
- Field kinds: models can use Django's other field kinds. Small, big and
  positive integers, float, decimal (`orm.Decimal`), date (`orm.Date`), time
  (`orm.Time`), duration (`time.Duration`), UUID (`orm.UUID`), JSON, binary,
  slug, email, URL and generic IP address get Django's column types and CHECK
  constraints on both databases. A pointer field (`*int64`, `*orm.Date`) reads
  and writes NULL as nil. Every kind takes `choices`, and `orm.GetDisplay`
  returns the label of the stored value. `AlterField` changes a field's kind and
  keeps the data on both databases.
- `orm.Meta` gives a model Django's `Meta` options: `ordering`,
  `unique_together`, `indexes`, verbose names, `db_table`, and the choices,
  validators and error messages of its fields. `makemigrations` writes
  `AddIndex` and `AlterUniqueTogether` from them, and each foreign key gets an
  index, as in Django.
- Model validation: `orm.FullClean`, `CleanFields` and `ValidateUnique` check
  null and blank, choices, the validators of each kind, custom validators, the
  model's `Clean()` method, foreign key targets, `unique` and `unique_together`,
  with Django's messages. The new `validators` package holds Django's
  validators; `forms.ValidationError` and `forms.Validator` are aliases to it.
- Relations: a foreign key adds the reverse accessor `<model>_set` (or its
  `related_name`) to its target. Read it with `orm.Related` and change it with
  `orm.RelatedSet` (Create, Add, Remove, Clear, Set). Filters follow reverse
  relations with `__` and reuse joins as Django does. `O2O[T]` declares a
  one-to-one field with the reverse accessor `orm.RelatedOne`, and
  `SelectRelated` follows it both ways. `M2M[T]` declares a many-to-many field
  with an automatic or an explicit `through` table: `orm.Many` returns its
  manager (Add, Remove, Clear, Set, Create, GetOrCreate, filters), filters
  follow it with `__`, `orm.OnM2MChanged` receives the `m2m_changed` signal,
  and migrations create, alter and drop the join tables.
- `PrefetchRelated` loads forward and reverse foreign keys, one-to-one and
  many-to-many relations, and chained `__` paths, with one batched `IN` query
  per level. `orm.Prefetch` takes a custom queryset and a `ToAttr` name, as
  Django's `Prefetch`, and `orm.PrefetchRelatedObjects` prefetches onto rows
  already loaded. The related managers read `All`, `Count`, `Exists` and
  `First` from the prefetched rows; a model keeps them when it embeds
  `orm.RelCache`.
- Templates read the relations a view loaded: one-to-one fields both ways
  (`{{ user.profile }}`), foreign keys loaded by `PrefetchRelated`, and
  prefetched sets (`{% for c in post.comment_set.all %}`,
  `{{ post.tags.count }}`). Rendering still runs no query.
- Deletes run Django's collector: `on_delete=cascade` and `set_null` also apply
  where the database does not enforce them, and `restrict` and the new
  `protect` and `do_nothing` options work as in Django: a blocked delete fails
  with `ErrRestricted` or `ErrProtected` and Django's message.
- Forms: `GenericIPAddressField` and `JSONField`. A ModelForm maps every field
  kind to Django's form field (integer ranges, decimal digits and places, dates,
  times, durations, UUIDs, JSON, choices as a `TypedChoiceField`) and saves the
  cleaned values as the model's Go types.
- Forms: `ModelMultipleChoiceField`. A ModelForm edits many-to-many fields: it
  lists the related rows, `WithQuerySet` limits them, and `Save` writes the
  selection. A caller that saves the instance itself calls `SaveM2M`.
- Admin: the add and change forms edit many-to-many fields and save them in
  the same transaction as the row. `FilterHorizontal` and `FilterVertical`
  render them with the markup of Django's `FilteredSelectMultiple`, and
  `ReadonlyFields` shows the selected rows. The `check` command reports
  Django's admin errors for `FilterHorizontal`, `FilterVertical` and
  `ListDisplay` (`admin.E013`, `E019`, `E020`, `E108` and `E109`).
- Admin: Django's URL layout (`/admin/<app>/<model>/<pk>/change/`), route
  names and templates; an index and app pages grouped by app; logout and
  password change views; per-model permissions, with a read-only form for
  users with only the view permission. The changelist paginates
  (`ListPerPage`, Show all), sorts by several columns, searches `SearchFields`
  (with `^`, `=` and `@`, and across relations) and filters with `ListFilter`,
  including `SimpleListFilter`. Bulk actions: `delete_selected` with Django's
  confirmation page, custom actions on `ModelAdmin.Actions` or
  `AdminSite.AddAction`, and selection across pages.
- Admin: `Fields` and `Fieldsets` lay out the add and change forms with
  Django's markup: several fields on one line, named fieldsets with a
  description, and the `collapse` and `wide` classes. `ReadonlyFields` shows
  model fields and `DisplayColumns` values in the form, and a foreign key as a
  link to the change page of the related object. `FormOptions` adds form
  fields, widgets and labels to the model form of the admin. `GetFields`,
  `GetFieldsets` and `GetReadonlyFields` choose them per request and object.
  The `check` command also reports Django's errors for `Fields`, `Fieldsets`,
  `ExcludeFields` and `ReadonlyFields` (`admin.E005`, `E006`, `E011`, `E012`,
  `E013`, `E015` and `E035`).
- Admin: a large related table no longer has to fit into one `<select>`. A
  foreign key or many-to-many field in `RawIDFields` is a text input for the
  primary keys with a link to the related changelist and, for a foreign key,
  the label of the selected row. A field in `AutocompleteFields` (or
  `GetAutocompleteFields`) renders Django's `AutocompleteSelect` markup, and
  the new `autocomplete/` view answers its search requests as Django's
  `AutocompleteJsonView` does. Both kinds of field load only the related rows
  they show or receive. The `check` command reports Django's errors for them
  (`admin.E002`, `E003` and `E037` to `E040`).
- Admin: the pages load Django's admin stylesheets and scripts, which the
  admin serves as static files (`admin.StaticFS`) when an app registers with
  the admin. A project's or an app's file of the same name replaces the
  admin's file. This brings Django's look, the light and dark themes, the
  navigation sidebar (`AdminSite.EnableNavSidebar`), the two filtered lists
  of `FilterHorizontal` and `FilterVertical`, the search box of
  `AutocompleteFields`, the lookup popup of `RawIDFields` and the selection
  counter of the bulk actions. The `jsi18n/` view serves the English
  catalog of the scripts. `AdminSite.Debug`, set from `Settings.Debug`, loads
  the unminified jQuery and Select2.
- Admin: the add and change forms use Django's admin widgets. A date field
  gets a calendar and a "Today" link, a time field a clock and a "Now" link,
  and a date and time field is split into a date and a time input
  (`AdminSplitDateTime`). Text, URL, integer, email and UUID fields get the
  admin's classes, and a URL field shows its current value as a link. A
  foreign key or many-to-many field gets the links that add, change, view and
  delete the related object, as far as the user's permissions allow
  (`RelatedFieldWidgetWrapper`). These links open the related admin in a
  popup, and saving or deleting there updates the field in the form that
  opened it. `FormOptions` still replaces any of these widgets.
- Admin: the add and change pages edit the rows of related models in place,
  as Django's inlines do. `ModelAdmin.Inlines` (or `GetInlines`) lists them,
  made by `admin.TabularInline` or `admin.StackedInline` from an
  `InlineModelAdmin`. An inline takes the layout options of a `ModelAdmin`
  and `FKName`, `Extra`, `MinNum`, `MaxNum`, `CanDelete`, `ShowChangeLink`,
  verbose names, `Classes`, `Media` and the permission hooks. The page adds,
  changes and deletes the rows together with the parent row, with Django's
  "Add another" links and error messages, and a user sees only the inlines
  that their permissions allow. The `check` command reports Django's inline
  errors (`admin.E201` and `admin.E202`) and runs the field checks on each
  inline.
- Admin: `ModelAdmin.GetExclude` and `InlineModelAdmin.GetExclude` choose the
  excluded fields per request, as Django's `get_exclude` does.
- Forms: `forms.FromInstance` derives a form from a model for an instance and
  validates the bound form against the model, as `NewModelForm` does, while
  the caller sets the options of the foreign key fields.
- Forms: `forms.WithClean` adds a form-level clean function to the options of
  a model form, so a formset or the admin that builds the form from the
  options runs it too. `forms.ModelFormLabels` returns the labels and help
  texts that the options set.
- Forms: `MultiValueField` cleans one value made of several fields, and
  `SplitDateTimeField` takes a date and a time in two inputs. `MultiWidget`
  renders several widgets as one; `SplitDateTimeWidget` and
  `SplitHiddenDateTimeWidget` are its date and time forms. A widget outside
  the package can implement `forms.MultiValueWidget` to lay out its own
  subwidgets. The options `InputDateFormats`, `InputTimeFormats` and
  `RequireAllFields` configure the new fields.
- Forms: `WithFormFieldCallback` builds the form fields of a model form
  through a function, as Django's `formfield_callback` does. `forms.Escape`
  escapes HTML as Django does, and `templates.QuoteJSON` quotes a string as
  Python's `json.dumps` does.
- Forms: `forms.Media` holds the stylesheets and scripts of a widget or a form,
  as Django's `Media` does: a widget declares them with a `Media` method,
  `Form.Media` adds up the media of its widgets and `Form.ExtraMedia`, and a
  template prints `{{ form.media }}`. `templates.Static` returns the URL of a
  static file.
- `templates.Localize` formats a `time.Time`, `orm.Date` or `orm.Time` as a
  template prints it, and `orm.Model.ApplyDefaults` sets the field defaults on
  a new object.
- The fidelity harness also compares query SQL (86 cases) and migration SQL (29
  operations) with Django 6.0.3 on SQLite and PostgreSQL, and
  `go generate ./fidelity/...` regenerates the golden files from Django.
- Forms: `forms.FormSet` edits several copies of a form on one page, as
  Django's formsets do: the management form, `Extra`, `MinNum`, `MaxNum`,
  `AbsoluteMax`, `ValidateMin`, `ValidateMax`, ordering (`CanOrder`,
  `OrderedForms`) and deletion (`CanDelete`, `CanDeleteExtra`,
  `DeletedForms`), the empty form for JavaScript, non-form errors from
  `FormSet.CleanWith`, and Django's error messages and HTML. `ConfigureForm`
  takes the place of `form_kwargs`, and `forms.AllValid` validates several
  formsets.
- Forms: `forms.NewModelFormSet` and `forms.NewInlineFormSet` edit the rows of
  a model on one page, as Django's `modelformset_factory` and
  `inlineformset_factory` do. Each form carries the primary key of its row in
  a hidden field, validation checks unique fields and `unique_together`
  across the forms with Django's "Please correct the duplicate data" errors,
  and `Save` adds, changes and deletes rows and reports them in `NewObjects`,
  `ChangedObjects` and `DeletedObjects`. `QuerySet`, `EditOnly`, `SaveAsNew`
  and the `SaveNew`, `SaveExisting` and `DeleteExisting` hooks take the place
  of Django's arguments and method overrides. An inline formset finds the
  foreign key to the parent, or takes its name, and keeps it in a hidden
  field.
- ORM: `QuerySet.Ordering` returns the keys and expressions a queryset is
  ordered by, and `QuerySet.TotallyOrdered` reports whether they decide the
  position of every row, Django's `ordered` and `totally_ordered`: the primary
  key, a unique field that is not null, or every field of a `unique_together`
  set or of a unique constraint without a condition. An annotation that is
  `F` of a field counts as that field.
- auth: `Hasher.SafeSummary` returns the parts of an encoded password that
  can be shown, with the salt and the hash masked (Django's `safe_summary`).
  The username field of `User` validates with Django's validator and reports a
  taken name with Django's message.
- Forms: `forms.RenderAttrs` renders HTML attributes for widgets of other
  packages.
- Forms: `forms.WithFieldClass` builds the form field of a model field with
  another constructor, Django's `Meta.field_classes`, and
  `forms.WithCleanField` adds a clean function for one field to the options
  of a model form, the counterpart of a `clean_<field>()` method. `Form.Context`
  returns the context that `Form.SetContext` set, for clean functions that
  query the database.
- auth: the user forms of `django.contrib.auth.forms`. `NewUserCreationForm`
  and `NewAdminUserCreationForm` create a user with a password typed twice,
  check the username without regard to case, validate the password with the
  password validators and save the hash; the admin form can create a user
  without a usable password. `NewUserChangeForm` edits a user and shows the
  password as `ReadOnlyPasswordHashField`, a summary of the hash with a link
  to the password page. `NewAdminPasswordChangeForm` sets or removes the
  password of a user. `UsernameField` normalizes usernames to NFKC, and
  `RenderPasswordAsHash` is Django's `render_password_as_hash` template tag.
- Admin: users and groups have an admin, Django's `UserAdmin` and
  `GroupAdmin`. The application registers them when the auth app is
  installed and an app registers models with the admin; `admin.UserAdmin(db)`
  and `admin.GroupAdmin()` return them for a site of your own or for changes.
  A new user is added with a username and a password typed twice, then edited
  on the change page, which shows the password as a summary of its hash. The
  page at `<id>/password/` (URL name `auth_user_password_change`) sets a new
  password or disables password-based authentication. Only a user who can
  change users can add them, and the changelist rejects lookups on the
  password. `auth.PrepareNewUser` readies a user that a creation form filled
  without saving it.
- Admin: `ModelAdmin.GetFormOptions` returns the form options per request and
  object, Django's `get_form`, for example to use another form on the add
  page.
- ORM: a model whose label needs the database implements
  `orm.ContextLabeler`, `Label(ctx, db) (string, error)`, in place of
  `String`. `orm.LabelContext` returns such a label, and the choice fields of
  forms and the admin use it. `auth.Permission` labels itself as Django's
  `Permission.__str__` does, "app | model | name", so the permission choices
  of the user and group admin read as in Django.
- Messages: `messages.AddSafe` and `Storage.AddSafe` add a message whose text
  is HTML, Django's message from `mark_safe`. `Message.Safe` reports it, and
  the session keeps the flag, as Django's `is_safe`.
- ORM: `DeletePlan.Tree` holds the collected objects as a tree of
  `DeleteNode`, each object with the objects that its deletion cascades to,
  Django's `NestedObjects.nested()`.
- Admin: the delete page and the `delete_selected` confirmation list the
  objects to delete as a nested list, each with the objects that cascade from
  it, followed by a summary of the count per model, as in Django. When rows
  protect the object, or the user lacks the delete permission of a model that
  the deletion reaches, the page shows "Cannot delete" with those objects or
  models.
- Admin: the admin keeps a history of the changes made through it, Django's
  `LogEntry` in the `django_admin_log` table. To use it in an existing
  project, add `admin.App{}` to the installed apps, then run `makemigrations`
  and `migrate`. A project from `startproject` installs it. The add, change,
  delete, `delete_selected` and password pages log each change with Django's
  change message ("Added.", "Changed Title.", "Changed password."). The
  history page of an object lists its entries, 100 per page, and the index
  shows the recent actions of the user. `AdminSite.GetLogEntries` filters the
  recent actions, Django's `get_log_entries`. `admin.LogActions` logs entries
  of your own, and `LogEntry.GetChangeMessage`, `GetEditedObject` and
  `GetAdminURL` read them.
- ORM: `orm.GetByPK` loads an instance of a registered model by its primary
  key when only the model metadata is known.
- Admin: the change page links the history of the object, Django's "History"
  object tool. `ModelAdmin.SaveAs` replaces "Save and add another" on the
  change page with "Save as new", which saves the form and the inlines as a
  new row and needs the add permission. `ModelAdmin.SaveAsContinue` (default
  true) opens the new row after the save; false returns to the changelist.
  `ModelAdmin.SaveOnTop` shows the save buttons above the form as well. The
  submit row is in its own template, `admin/submit_line.html`, as in Django.
- Admin: the filters, search and page of a changelist stay in place when you
  open, save or delete one of its rows, and the "Save and continue" and "Save
  and add another" redirects keep the query string of the form, as Django's
  `preserve_filters`. `ModelAdmin.PreserveFilters`, which had no effect until
  now, turns this off when set to false. The change form posts to
  `?_changelist_filters=...` with filters and has no `action` attribute
  without them.
- Admin: a project can override the admin's templates. Until now the admin
  read only its own templates, so an `admin/base_site.html` in a template
  folder of the project had no effect. A file of the same name in
  `Settings.Templates.Dirs` now replaces the admin's, and the template trees
  of the apps are searched after the admin's, as in a Django project with the
  admin first in `INSTALLED_APPS`. As in Django, the change form,
  changelist, delete, history and popup pages and their parts
  (`submit_line.html`, `change_form_object_tools.html`,
  `change_list_object_tools.html`, `search_form.html`, `actions.html`,
  `change_list_results.html`, `pagination.html`) are looked up as
  `admin/<app>/<model>/<name>`, then `admin/<app>/<name>`, then
  `admin/<name>`, so one model's pages can differ. `ModelAdmin` takes
  Django's template options `ChangeFormTemplate`, `AddFormTemplate`,
  `ChangeListTemplate`, `DeleteConfirmationTemplate`,
  `DeleteSelectedConfirmationTemplate`, `ObjectHistoryTemplate` and
  `PopupResponseTemplate`, and `UserAdmin` sets `AddFormTemplate` to
  `admin/auth/user/add_form.html`. `AdminSite` takes `IndexTemplate`,
  `AppIndexTemplate`, `LoginTemplate`, `LogoutTemplate`,
  `PasswordChangeTemplate` and `PasswordChangeDoneTemplate`. For a site
  built with `NewAdminSite`, `AdminSite.SetTemplateSources` sets the lookup
  and `admin.Templates()` returns the admin's own templates. The change form
  has Django's `field_sets`, `after_field_sets`, `inline_field_sets` and
  `after_related_objects` blocks and loads `admin/js/change_form.js`, and
  the changelist has the `filters`, `search`, `result_list` and `pagination`
  blocks. The change form, changelist and delete pages keep the `bodyclass`
  of `admin/base_site.html`. A block that Django names with hyphens has
  underscores here: `object_tools`, `object_tools_items`, `submit_row`,
  `actions_form`, `actions_submit` and `actions_counter`.
- Admin: `ModelAdmin.PrepopulatedFields` and `InlineModelAdmin.PrepopulatedFields`
  fill a field from other fields as the user types, Django's
  `prepopulated_fields`, such as `{"slug": {"title"}}`.
  `GetPrepopulatedFields` picks them per request and object. The change form
  renders Django's `admin/prepopulated_fields_js.html` with the fields of the
  form, unless the user can only view it, and those of the inline forms that
  add a row. The checks report admin.E027, admin.E028 and admin.E030.
- Admin: `ModelAdmin.ListSelectRelated` and `GetListSelectRelated` name the
  relations that the changelist query joins, Django's `list_select_related`
  as a list. A non-nil empty slice joins none. A relation that a column
  shows and the query does not join is loaded in one more query, so the
  column shows its label, not its primary key. Without the option the query
  joins the foreign keys that the columns show, as before. Django's `True`,
  which Django 6.1 deprecates, has no counterpart.
- Admin: the hooks `ModelAdmin.SaveModel`, `SaveRelated` and `DeleteModel`
  replace how the add, change and delete pages save or delete the object,
  Django's `save_model`, `save_related` and `delete_model`. A hook gets a
  `SaveContext` or `DeleteContext` whose `Save`, `SaveRelated` and `Delete`
  run the default, the counterpart of calling `super()`. The hooks run in
  the transaction of the page, and `r.Context()` carries it.
- Admin: `ModelAdmin.ListEditable` edits fields in the changelist rows,
  Django's `list_editable`. Each row shows a form with the fields, and the
  Save button saves the changed rows in one transaction through the
  `SaveModel` and `SaveRelated` hooks, with a log entry each. A row that the
  user cannot change keeps its read-only cells. Invalid rows show their
  errors in place, under an "Error:" title. `ChangelistFormSet` customizes
  the formset, for example with a check across the rows. The checks report
  admin.E121 to admin.E125.
- Forms: `ModelFormSet.Objects` sets the objects of the initial forms in
  place of the queryset.
- Admin: the change page and the inline rows show a "View on site" link for
  an object with a `GetAbsoluteURL` method, Django's `view_on_site`. The link
  goes through the new `admin:view_on_site` URL, which redirects to the URL
  of the object. `ModelAdmin.ViewOnSite` and `InlineModelAdmin.ViewOnSite`
  set to false hide the link, and `ViewOnSiteURL` returns a custom URL.
- Views: `ContentTypeShortcut` is Django's contenttypes `shortcut` view. It
  redirects to the `GetAbsoluteURL` of the object of a content type and a
  primary key.
- Admin: `ModelAdmin.RadioFields` and `InlineModelAdmin.RadioFields` show a
  foreign key or a field with choices as radio buttons in place of a select,
  Django's `radio_fields`. `Horizontal` and `Vertical` set the layout. Only a
  field that can be blank gets the empty choice, labeled "None". The checks
  report admin.E022 to admin.E024.
- Admin: `ModelAdmin.FormfieldOverrides` and
  `InlineModelAdmin.FormfieldOverrides` set the widget and the empty label of
  the form fields by model field class, Django's `formfield_overrides`, such
  as `{admin.TextField: {Widget: forms.Textarea{}}}`. An entry for a class
  also applies to the classes that derive from it, such as `SlugField` from
  `CharField`. The widget of a foreign key or a many-to-many field wins over
  the autocomplete, raw-id, radio and filter widgets.
- ORM: `QuerySet.Dates` returns the distinct dates of a date or datetime
  field, truncated to the year, the month, the ISO week or the day, Django's
  `dates()`. `QuerySet.DateTimes` returns the distinct datetimes of a datetime
  field and also truncates to the hour, the minute or the second, Django's
  `datetimes()`. The field can span relations, and a datetime is read in UTC.
- ORM: `Expr.Filter` makes an aggregate consider only the rows that match a
  condition, Django's `filter=` argument:
  `orm.Count("pk").Filter("rating__gt", 3)`. It takes the arguments of `Q`
  and compiles to `FILTER (WHERE ...)` on SQLite and PostgreSQL.
- Admin: `ModelAdmin.DateHierarchy` adds Django's `date_hierarchy` to the
  changelist. Links above the rows go from the years that have rows to the
  months of a year and the days of a month, and each link shows the rows of
  its range. The field can be on a related model, such as
  `"question__posted"`. The checks report admin.E127 and admin.E128.
- Admin: the changelist filters show facets, Django's `show_facets`: each
  filter choice shows the count of the rows that it selects, as in
  "Fiction (3)". The count applies the other filters, the date hierarchy and
  the search. `ModelAdmin.ShowFacets` defaults to `admin.ShowFacetsAllow`,
  which shows the counts after a click on "Show counts" in the filter
  sidebar. `admin.ShowFacetsAlways` always shows them, and
  `admin.ShowFacetsNever` hides the counts and the link. Each filter with
  counts runs one more query. A choice of a `SimpleListFilter` whose `Filter`
  returns no condition shows "(-)".
- Admin: `check` reports these configuration mistakes, which the changelist
  ignores or fails on: a `ListDisplayLinks` entry that is not a column of
  `ListDisplay` (admin.E111); a `ListFilter` entry that is not a field name, a
  `FieldFilter` or a `SimpleListFilter` (admin.E113), or that names no field
  (admin.E116); an `Ordering` with `"?"` and other names (admin.E032), or with
  a name that is no field of the model, also on an inline (admin.E033); two
  `Actions` with the same name (admin.E130). Run `check` after the upgrade.
- Admin: `ListDisplay` and `ReadonlyFields` show model methods, as Django
  shows a method or a property of the model, and `check` accepts them. A
  model method is exported, takes no arguments, and returns a value, or a
  value and an error. `model_year` and `ModelYear` both name the method
  `ModelYear`, as in templates. A `DisplayColumns` entry without a `Value`
  sets the `@admin.display` options of the method of its name: the
  description, the order field, the boolean icon and the empty value. An
  error of a method fails the changelist with 500 Internal Server Error,
  except `orm.ErrDoesNotExist`, which shows the empty value. A read-only
  field shows the empty value for any error.
- Admin: `ModelAdmin.ExtraContext` and `AdminSite.ExtraContext` add values to
  the template context of a page, as Django's `extra_context` argument of the
  views. The hook gets the request and the name of the view, such as
  `"changelist"`, `"change"` or `"index"`. On the add and change pages the
  values do not replace the permission flags and the buttons, and a false
  `show_save`, `show_save_and_continue`, `show_save_and_add_another` or
  `show_delete` hides that button, as Django's `submit_row` tag does.
- Admin: `FormfieldOverride.Options` and `FormfieldOverride.FormClass` give
  the model fields of a class the other arguments of Django's
  `formfield_overrides`, such as `{admin.CharField: {Options:
  []forms.FieldOption{forms.Strip(false)}}}` for `strip=False` and
  `FormClass: forms.Class(forms.NewEmailField)` for `form_class`. A
  `FormClass` on `DateTimeField` replaces the split date and time field.
- Admin: `InlineModelAdmin.FormSet` customizes the formset of an inline,
  Django's `formset` class of an inline and `get_formset_kwargs`. Add a
  check across the rows with `fs.CleanWith`, or wrap `fs.ConfigureForm` to
  change each form.
- forms: `WithFieldOptions` adds field options to the form field of a model
  field, the arguments of Django's `Field.formfield()`, and `forms.Class`
  turns a field constructor such as `forms.NewEmailField` into a
  `func(...forms.FieldOption) forms.Field`.
- Templates: `{% partialdef name %}` defines a named piece of a template and
  `{% partial name %}` renders it, as in Django 6.0. With `inline` it also
  renders in place. `Render("page.html#name", ...)` and
  `{% include "page.html#name" %}` render only that piece.
- Templates: the `{% regroup %}`, `{% querystring %}` and `{% debug %}` tags
  and the `pprint` filter. `{% debug %}` prints the context only when
  `Engine.SetDebug(true)` is set.
- Templates: `{% extends %}` takes a variable or a filter expression, as in
  Django: `{% extends layout %}` extends the template that `layout` names.
  This also works in a parent template, in an included template and in
  `RenderString`.
- Templates: `{% extends %}` and `{% include %}` take a name relative to the
  template of the tag, as in Django: in `blog/post.html`,
  `{% extends "./base.html" %}` extends `blog/base.html` and
  `{% include "../card.html" %}` includes `card.html`. A relative name that
  leaves the template directory, or that names the template itself in
  `{% extends %}`, fails with Django's message.
- Templates: a template can extend a template of the same name in a later
  source, as in Django. A project template `admin/base_site.html` that
  starts with `{% extends "admin/base_site.html" %}` extends the one the
  admin ships and overrides only some of its blocks. A template that extends
  itself, directly or through other templates, with no namesake left fails
  with a `TemplateDoesNotExist` whose `Tried` entry says "Skipped to avoid
  recursion".
- Forms: a template can loop over a form, a field and a formset, as in
  Django. `{% for field in form %}` yields the fields in order, and
  `{% for form in formset %}` the forms. `{% for radio in form.language %}`
  yields the radio buttons, checkboxes or `<option>`s of the widget, with
  Django's `tag`, `choice_label`, `id_for_label` and `data`. A template no
  longer needs `form.fields` or `formset.forms` for this. In Go,
  `BoundField.Subwidgets` returns the same parts, and a type that implements
  `templates.Iterable` defines what a loop over it yields.
- Views: `{% for obj in page_obj %}` loops over the objects of a page, as in
  Django. A template no longer needs `page_obj.object_list` for this.
  `Page.TemplateValue` returns a `TemplatePage`. The model instances, times
  and dates in a template value of a type defined as `map[string]any`, such
  as a page or a form, are now converted as in a plain map.
- Forms: `NewModelChoiceField` and `NewModelMultipleChoiceField` take the
  options `ToFieldName`, Django's `to_field_name`, and `LabelFromInstance`,
  Django's `label_from_instance`. With `ToFieldName("slug")` the widget
  submits the slug and the field selects the row by it. A model form shows
  the keys of the related rows as the initial value of such a many-to-many
  field. Both constructors panic on a field name the model does not have or
  a label function for another model.
- Auth: `auth.LoginRequiredMiddleware`, Django's `LoginRequiredMiddleware`,
  sends anonymous users to the login page unless the view opts out with
  `auth.LoginNotRequired`, Django's `login_not_required`. The login view and
  the admin login page opt out. Add it with
  `app.Use(auth.LoginRequiredMiddleware(app.HandlerFor))`. A view behind
  `LoginRequired` or another guard keeps the login URL and the redirect field
  name of its guard, and an admin view sends anonymous users to the admin
  login page. `auth.URLs` returns the login, logout and password change
  routes of `django.contrib.auth.urls` with their names.
- URLs: `Router.HandlerFor` and `Application.HandlerFor` return the view that
  serves a request, the resolve function of `auth.LoginRequiredMiddleware` and
  of `csrf.Options.Resolve`.
- ORM: the text functions `orm.Lower`, `orm.Upper`, `orm.Length`,
  `orm.Trim`, `orm.LTrim` and `orm.RTrim`, Django's functions of the same
  names, work in `Annotate`, `Filter`, `Update` and aggregates:
  `Update(ctx, "name", orm.Lower("name"))`. `orm.RegisterTransform`, Django's
  `register_lookup`, makes a function a transform of a field kind:
  after `orm.RegisterTransform(orm.KindChar, "lower", orm.Lower)` the key
  `"name__lower"` works in `Filter`, `Values`, `OrderBy` and `F`.
- ORM: `Meta.LimitChoicesTo`, Django's `limit_choices_to`, limits the rows
  that a foreign key or many-to-many field can point to:
  `LimitChoicesTo: map[string]orm.Cond{"Color": orm.Q("warm", true)}`. Model
  forms and the admin offer only the matching rows, in the select, the
  autocomplete and the list filter of the relation. The lookup link of a
  raw-id field opens the changelist filtered by them. `FullClean` rejects a
  foreign key to any other row. `Meta.LimitChoicesToFunc` calls a function
  for the condition each time it applies. `Relation.LimitChoicesTo` returns
  the condition, `orm.LabeledRowsWhere` loads the labeled rows that match a
  condition, and `Cond.Pairs` returns the keys and values of a condition
  built from them.
- ORM: `Meta.Constraints`, Django's `Meta.constraints`, declares
  `orm.CheckConstraint` and `orm.UniqueConstraint` values. `CreateTable`
  creates them: a check as a table constraint, a unique constraint on fields
  as a table constraint, and one with expressions, a condition or
  `NullsNotDistinct` as a unique index. `FullClean` checks them after the
  unique checks and reports Django's messages, or `ViolationErrorMessage` and
  `ViolationErrorCode`. `orm.WithValidateConstraints(false)` skips them,
  `orm.ValidateConstraints` and `Constraint.Validate` run them alone, and
  `Model.UniqueChecksWithConstraints` adds the fields of the unique
  constraints without a condition to the unique checks.
  `%(app_label)s` and `%(class)s` in a name are replaced.
- Forms: a model form checks the constraints of its model after the unique
  checks and skips a constraint that refers to a field outside the form. A
  model formset reports duplicate rows of a unique constraint as it does
  for `unique_together`.
- ORM: `orm.QuoteValue` renders a Go value as an SQL literal of a dialect,
  for statements that cannot bind parameters.
- Testing: `djangotest.AssertConstraintExists` and
  `djangotest.AssertConstraintNotExists` check a named constraint or index
  of a table.
- Migrations: `makemigrations` records `Meta.Constraints`. `CreateModel`
  takes `Constraints`, and the operations `AddConstraint`, `RemoveConstraint`
  and `AlterConstraint` add, drop and change a constraint. A change of only
  the violation message or code gives an `AlterConstraint`, which leaves the
  database alone; any other change drops the constraint and adds it again.
  On SQLite, adding or dropping a check constraint or a unique constraint on
  fields rebuilds the table. The migration writer writes conditions and
  expressions as the Go calls that build them, and the optimizer folds the
  constraint operations into `CreateModel` as Django's does.
  `orm.ConstraintSource` returns that Go source, and `orm.NewStateModel` and
  `orm.ConstraintSQL` render the SQL of a constraint on a model of a
  migration state.
- Migrations: the new `squashmigrations` command replaces the migrations of
  an app up to a given one, or from a given start, with one migration of
  their optimized operations, with Django's options `--no-optimize`,
  `--squashed-name`, `--no-header` and `--noinput`. The new migration lists
  the ones it replaces in `Migration.Replaces`. `migrate` applies it on a
  new database and the replaced migrations on a database that applied some
  of them, and records it once all of them are applied. The optimizer drops
  `RunSQL` and `RunGo` operations marked `Elidable`. A `RunGo` function is
  written by its name, and a function defined in a migration file is listed
  in a comment at the top of the new file: copy it over before the old files
  are deleted. `migrate --prune` deletes the tracking rows of migrations
  that no longer exist. `showmigrations` marks a squashed migration with the
  number of migrations it replaces and an applied but unrecorded one with
  `[-]`, and `-v 2` adds the time a migration was applied and, with
  `--plan`, its dependencies.
- Migrations: `makemigrations --merge` resolves conflicting migrations. It
  prints the operations of each branch, asks, and writes a merge migration
  that depends on the last migration of each branch, as Django does.
  `makemigrations --update` adds the model changes to the last migration of
  the app, optimizes it and writes it under a new name in place of the old
  file; the last migration must not be squashed, applied or a dependency of
  another one. `makemigrations` also takes Django's `-v`, `--scriptable`
  (messages and prompts go to the error output, the paths of new files to the
  output) and `--no-header`, and `--dry-run -v 3` prints the files it would
  write. The Go API adds `Loader.MergeBranches`, `NewMergeMigration`,
  `InteractiveQuestioner.AskMerge` and `Registry.Remove`.
- Commands: `startproject` and `startapp` take Django's `--template`, which
  reads a template from a directory, a `file://` path, a path with `~`, a tar
  archive (plain, gzip or bzip2), a zip archive or an http(s) URL of one.
  `-e`/`--extension` and `-n`/`--name` select the files rendered with Go's
  `text/template` between `[[` and `]]` (default: `.go` files and `go.mod`),
  and `-x`/`--exclude` names the directories to skip in place of the hidden
  ones. A `project_name` or `app_name` in a path becomes the given name, a
  `-tpl` suffix is dropped, and rendered `.go` files are formatted with gofmt.
  The new files honor the umask. `-v 2` reports the rendering, the download
  and the cleanup. `scaffold.Tree` renders such a template from Go, and
  `manage.OptionalValue` gives a flag whose value can be left out.
- Static files: `collectstatic -l`/`--link` creates a symbolic link to each
  file of `Settings.StaticFilesDirs` instead of a copy, as Django does. The
  embedded static files of the apps and the admin have no path on disk and
  are copied. A run with `--link` replaces the copies of an earlier run with
  links, and a run without it replaces the links with copies. The summary
  reads "N static files symlinked" and adds ", M copied" for the embedded
  files. In Go, `staticfiles.CollectOptions.Link` selects it and
  `CollectResult.Linked` lists the links.
- ORM: `DB.CreateTables` creates the tables of several models in an order
  that works, including two models with foreign keys to each other on
  PostgreSQL. A table that refers to a table created later gets its foreign
  keys once every table exists, as Django's schema editor does. The test
  databases of `djangotest` use it, so mutual foreign keys work in tests on
  PostgreSQL too. A dialect provides this through `orm.ForeignKeyDialect`.
- contenttypes: generic relations. A `contenttypes.GenericForeignKey` field
  points a row at an object of any model through a content type and an object
  id, and `contenttypes.GetObject` and `SetObject` read and set it. A
  `contenttypes.GenericRelation[T]` field gives the reverse side:
  `orm.GenericSet` adds, removes, sets and clears the rows, filters and
  `OrderBy` follow it (`Filter("tags__tag", "lion")`), and annotations
  aggregate over it. Its `related_query_name` tag lets the rows filter back
  on the owners (`Filter("bookmarks__url", ...)`), and `orm.Related` lists the
  owners of a row. `PrefetchRelated` loads a generic foreign key, also across
  content types, with one query per content type, and loads a generic
  relation in one query. `orm.Prefetch{QuerySets: ...}` gives a queryset per
  content type, as Django's `GenericPrefetch` does. Deleting an object deletes
  the rows of its generic relations and sends their delete signals.
  `GetOrCreate` and `UpdateOrCreate` take a generic foreign key in their
  defaults. The object id can be an integer or a text column, and the target
  can have an integer, text or UUID primary key. On PostgreSQL, a join from
  an integer primary key to a text object id casts the column, as Django does.
- Commands: `remove_stale_contenttypes` deletes the content types whose model
  no longer exists, with the rows that depend on them, as Django's command
  does. It lists them and asks first unless `--noinput` is given, and
  `--include-stale-apps` also covers apps that are no longer installed. It
  is available when the contenttypes app is installed.
- Forms: `forms.NewGenericInlineFormSet` edits the rows that point at one
  object of any model through a content type field and an object id field,
  as Django's `generic_inlineformset_factory` does. The forms leave out both
  fields, and `Save` sets them on the rows it adds. `WithInstance`,
  `SaveAsNew`, the `QuerySet` of the rows and Django's defaults (three extra
  forms, `CanDelete` and the prefix `<app>-<model>-<ct field>-<fk field>`)
  work as for an inline formset.
- Admin: `admin.GenericTabularInline[T]` and `admin.GenericStackedInline[T]`
  edit the rows of `T` that point at the edited row through a generic foreign
  key, on the add and change pages of any model, as Django's generic inlines
  of `django.contrib.contenttypes.admin` do. `CTField` and `CTFKField` of
  `InlineModelAdmin` name the two fields when they are not `content_type` and
  `object_id`. The checks report a model without a matching generic foreign
  key (`admin.E301` to `admin.E304`). The forms keep the permission guards and
  the check of protected rows of the other inlines, which Django's generic
  inlines leave out.
- ORM: the database functions `orm.Coalesce`, `orm.Concat` and `orm.Cast`, and
  conditional expressions with `orm.Case`, `orm.When` and `Default`, as
  Django's `Coalesce`, `Concat`, `Cast`, `Case` and `When`. They work in
  `Annotate`, `Filter`, `Update`, `OrderBy` through an annotation, the
  aggregates (`Sum(Case(...))`) and the expressions and conditions of
  constraints, which migrations write as Go code. `Cast` takes an
  `orm.Field` whose kind, length and digits give the SQL type; a dialect
  whose `CAST` does not convert as Django's does implements
  `orm.CastDialect`. A condition of `When` that spans a relation joins it
  with a LEFT OUTER JOIN.
- Messages: Django's cookie and fallback storages. Applications keep the
  messages in a signed `messages` cookie and the ones that do not fit into
  2048 bytes in the session, as Django's default `FallbackStorage` does. The
  new setting `MESSAGE_STORAGE` (`fallback`, `cookie` or `session`) selects
  the storage, and the cookie takes the `SESSION_COOKIE_*` attributes and is
  signed with `SECRET_KEY`, in Django's format, so a Django process with the
  same secret reads it. `messages.MiddlewareWithOptions`,
  `messages.NewCookieStorage` and `messages.NewFallbackStorage` select the
  storage outside an application; `messages.Middleware` keeps the session
  storage. `Storage.Update` now takes the response header and returns the
  messages that no storage kept.
- Sessions: the file store of Django's file backend. `SESSION_ENGINE=file`
  keeps each session in a file of the directory `SESSION_FILE_PATH` (the
  temporary directory of the system when empty), named by the session cookie
  name and the key. A session without a custom expiry expires
  `SESSION_COOKIE_AGE` after its file was last written, and `clearsessions`
  deletes the expired files. `New` fails with Django's `ImproperlyConfigured`
  text when the directory does not exist. `sessions.NewFileStore` creates the
  store outside an application.
- Commands: `runserver` restarts the server when a source file changes, as
  Django's auto-reloader does. The command starts the server in a child
  process, checks the files of the packages of the main module, of local
  replacements and of a workspace once per second, and on a change runs
  `go build` with the build settings of the running program and restarts the
  child. When the build fails, the old server keeps running and the build
  errors are printed. `--noreload` turns the reloader off. A program built
  from a list of files (`go run main.go`) or on a machine without the `go`
  command serves without the reloader, after a notice.
- Views: `FormView`, `CreateView`, `UpdateView` and `DeleteView` add a success
  message after valid data, as Django's `SuccessMessageMixin` does. Set
  `SuccessMessage`, whose `%(name)s` placeholders are filled from the cleaned
  data, or `GetSuccessMessage`, which also receives the saved or deleted
  object. The view needs `messages.Middleware`. A `DELETE` request adds no
  message, as in Django.
- ORM: the field tag options `unique_for_date=`, `unique_for_year=` and
  `unique_for_month=` name a date or datetime field, as Django's options of
  the same names do. `FullClean`, `ValidateUnique`, model forms and the admin
  reject a value that another row already has on the same day, in the same
  year or in the same month of that field. A model formset also rejects such
  a value repeated in two of its forms. `Model.DateChecks` lists the checks.
  The database holds no constraint for them, so no migration is needed.
- ORM: the rest of Django's transaction API. `orm.WithoutSavepoint()` makes a
  nested `Atomic` block run without a savepoint, as `atomic(savepoint=False)`
  does. `SetRollback` and `GetRollback` set and read the rollback flag of the
  transaction. `SavepointCreate`, `SavepointRollback` and `SavepointCommit`
  manage savepoints by hand. `OnCommit` runs a callback after the outermost
  block commits, and drops it when the block that registered it rolls back.
  `OnCommitRobust` logs the error of its callback instead of returning it.
  `MarkForRollbackOnError` marks the transaction for rollback when its
  function fails. `ErrTransactionManagement` matches the error of a query in
  a transaction marked for rollback, and of the rollback flag functions
  outside a transaction.
- ORM: `SelectRelated()` without names clears the relations of earlier
  calls, as Django's `select_related(None)` does. Before, it did nothing.
- ORM: `UpdateOrCreate` takes an `orm.CreateDefaults` among its conditions,
  Django's `create_defaults`: the values a created row takes instead of the
  defaults. The many-to-many and generic relation managers take it too.
- ORM: the reverse foreign key manager of `RelatedSet` has `GetOrCreate` and
  `UpdateOrCreate`, which set the foreign key of a created row to the owner.
- ORM: `orm.Abs`, Django's `Abs`, and `Expr.Not`, the negation of a boolean
  expression, Django's `~F()`: `Update(ctx, "is_active",
  orm.F("is_active").Not())` switches every row. The negation of an
  expression that is not boolean fails with an error.
- ORM: `Update` on a `Values` or `ValuesList` queryset, as Django's
  `values().update()`.
- ORM: `OrderBy` takes expressions besides keys, as Django's `order_by`
  does: `OrderBy(orm.Lower("name"), orm.F("rank").Desc().NullsLast())`. An
  `Expr` orders ascending, and `Expr.Asc` and `Expr.Desc` return an
  `orm.OrderExpr`, whose `NullsFirst` and `NullsLast` place the rows whose
  value is NULL. `Meta.OrderingExprs` gives a model a default ordering with
  expressions. An aggregate in `OrderBy` that `Annotate` does not name fails
  with an error, as do `Reverse` and `Last` on a sliced queryset.
- Admin: `ModelAdmin.OrderingExprs` orders the changelist and the options of
  relation fields by expressions, and `DisplayColumn.OrderExpr` sorts a column
  by an expression, Django's `ordering` and `admin_order_field` with
  expressions. The changelist adds `-pk` to its ordering only when the
  ordering does not decide the position of every row, as Django's
  `_get_deterministic_ordering` does, and the ordering check reports an `F`
  expression that names a missing field (`admin.E033`).
- ORM: the aggregates `orm.StdDev`, `orm.Variance`, `orm.AnyValue` and
  `orm.StringAgg`, and the functions `orm.Greatest` and `orm.Least`, as
  Django's classes of the same names. `Default` sets the value of an
  aggregate over no rows, Django's `default=`: `orm.Sum("pages").Default(0)`.
  `Expr.OrderBy` orders the values that `StringAgg` joins. `Avg` of a decimal
  field returns an `orm.Decimal` and of a duration field a `time.Duration`.
  The SQLite backend registers the statistics aggregates and `ANY_VALUE`, and
  `Greatest` and `Least` are `MAX` and `MIN` there. What Django refuses fails
  with Django's message: `Default` on `Count`, `Distinct` or `OrderBy` on an
  aggregate that does not take it, `"*"` outside a plain `Count`, `Distinct`
  on a `StringAgg` on SQLite, arithmetic of a float and a decimal, and an
  annotation name with whitespace, quotes, semicolons, hashes or SQL comments.
- ORM: `Aggregate` over an annotated, sliced or distinct queryset takes
  expressions of aggregates, such as `orm.Sum("pages").Add(orm.Avg("rating"))`,
  and leaves the annotations that the aggregates do not use out of its
  subquery, as Django's `get_aggregation` does. Over a queryset that matches
  no row by construction, such as `Filter("pk__in", []int{})`, `Aggregate`
  returns 0 for `Count`, the `Default` of an aggregate and nil for the others
  without a query. `Annotate` after `Filter` across a multi-valued relation
  reuses the join of the filter, as in Django. `Values` grouped by an
  expression annotation, such as `orm.F("pages").Mod(10)`, groups by the
  expression, and `OrderBy` takes an annotation followed by a transform, such
  as `"sum_pages__mod100"`.
- ORM: `QuerySet.None`, Django's `none()`, returns a queryset that matches no
  row and runs no statement: `All` returns no rows, `Count` 0, `Exists`
  false, `Update` and `Delete` change nothing, and `Aggregate` returns the
  value of each aggregate over no rows. The values querysets have it too.
  `Ordered` reports Django's `qs.ordered`. A queryset with an aggregate
  annotation drops the default ordering of the model, as Django does for any
  `GROUP BY`. Model formsets and inline formsets of the admin use `None` for a
  parent without a primary key and an inline without the view or change
  permission.
- ORM: arithmetic of dates, datetimes, times of day and durations, typed as
  in Django: a date or a datetime plus or minus a duration is a datetime, a
  time of day plus or minus a duration is a time of day, and the difference
  of two dates, two datetimes or two times of day is a duration, such as
  `Annotate("duration", orm.F("end").Sub(orm.F("start")))` or
  `Filter("end__lt", orm.F("start").Add(orm.F("estimated_time")))`. A
  duration multiplies and divides by a number. A filter on such an
  annotation binds its value as the database stores the type, such as
  `Filter("duration__gte", 5*24*time.Hour)`. The SQLite backend registers
  Django's `django_format_dtdelta`, `django_timestamp_diff` and
  `django_time_diff` functions for this, and refuses `*` and `/` of a
  duration and a value that is not a number, as Django does. On SQLite a
  time of day plus a duration wraps around midnight as on PostgreSQL, where
  Django returns NULL.
- ORM: `orm.ExpressionWrapper`, Django's `ExpressionWrapper`, gives an
  expression a type without a cast, such as a date NULL:
  `orm.ExpressionWrapper(orm.Value(nil), orm.Field{Kind: orm.KindDate})`. A
  migration writes it in the expressions of a constraint.
- ORM: `Annotate` with a name that an earlier `Annotate` used replaces that
  annotation in its place, and the new expression reads the earlier value by
  the name, as in Django:
  `Annotate("later", orm.F("start").Add(time.Hour)).Annotate("later",
  orm.F("later").Add(time.Minute))`.
- ORM: `QuerySet.Defer` and `QuerySet.Only`, Django's `defer()` and `only()`,
  also across `SelectRelated`, such as `Only("name", "author__name")`. A
  deferred field holds its zero value and is not loaded when read. The model
  must embed `orm.RelCache`, where `orm.DeferredFields(obj)` reads them from.
  `Save` writes the loaded fields and the deferred fields that are not zero.
- ORM: `QuerySet.RefreshFromDB(ctx, &obj, keys...)`, Django's
  `refresh_from_db()` with the queryset as `from_queryset`, such as
  `orm.Query[Article](db).SelectForUpdate().RefreshFromDB(ctx, &a)`.
- ORM: `orm.Subquery`, `orm.Exists` and `orm.OuterRef`, Django's
  `Subquery`, `Exists` and `OuterRef`. A subquery is an annotation, a term
  of `OrderBy`, an operand of arithmetic, the value of a lookup or of
  `Update`, and the value of an `in` lookup:
  `Annotate("newest", orm.Subquery(orm.Query[Comment](db).Filter("post",
  orm.OuterRef("pk")).OrderBy("-created").Values("email").Limit(1)))`.
  `OuterRef(orm.OuterRef("pk"))` reads the query two levels out. A query
  that holds an `OuterRef` fails when it runs on its own. `Exists` of a
  query that matches no row, such as one of `None`, is false without a
  statement. `Aggregate` over an annotation that holds a subquery runs over
  a derived table, as in Django. A constraint that holds a subquery fails
  with "uses a subquery". `orm.AnyQuerySet` is the type of the queryset that
  `Subquery` and `Exists` take.
- ORM: `Filter`, `Exclude`, `Get` and `orm.Q` take a boolean expression as
  a condition, such as `Filter(orm.Exists(...))`,
  `Exclude(orm.Exists(...).Not())` or
  `orm.Q(orm.Exists(...)).Or(orm.Q("draft", true))`. Any other expression
  fails with "cannot filter against a non-conditional expression".
- ORM: `ValuesQuerySet.Values` selects other keys of a `Values` queryset.
  After an aggregate the rows stay grouped by the keys of the earlier
  `Values`, as in Django:
  `Values("publisher").Annotate("n", orm.Count("pk")).Values("n")`.
- Forms: option groups, Django's nested choices. A `forms.Choice` with
  options in its new `Group` field is a group named by `Label`:
  `forms.Choice{Label: "Audio", Group: []forms.Choice{{Value: "cd", Label:
  "CD"}}}`. A `Select` and a `SelectMultiple` render it as an `<optgroup>`,
  a `RadioSelect` and a `CheckboxSelectMultiple` as a `<div>` under the name
  of the group, with ids such as `id_media_1_0`. A choice field accepts the
  options of a group but not its name. A model field whose choices use
  `orm.ChoiceGroup` gets a form field with the same groups, also as radio
  buttons of `ModelAdmin.RadioFields`. `Form.Choices` returns the options of
  a choice field.
- Admin: a popup add opened from the form of another model reports the
  option group of the new object, Django 6.1's `"optgroup"` in the popup
  response. The form of the `_source_model`'s admin needs a choice field
  named after the plural name of the added model, whose groups hold a
  choice labeled as the new object.
- Admin: a foreign key or many-to-many field of the form can offer only some
  rows of the related model, such as the cars of the logged-in user. The new
  `ModelAdmin.FormfieldQuerySet` and `InlineModelAdmin.FormfieldQuerySet`
  return a queryset per request and field, Django's `queryset` argument of
  `formfield_for_foreignkey` and `formfield_for_manytomany`. The rows come in
  the ordering of the queryset, and a submitted row outside it is an invalid
  choice, also in a raw-id or autocomplete field. The new
  `orm.LabeledQuerySetRows` returns the labeled rows of a queryset.
- Mail: the new `mail` package sends email, as Django's `django.core.mail`.
  `mail.Message` builds the MIME message of Django's `EmailMessage` and
  `EmailMultiAlternatives` with alternatives, attachments, attached messages,
  inline `mail.Part`s, extra headers, Cc, Bcc and Reply-To.
  `mail.SendMail`, `mail.SendMassMail`, `mail.MailAdmins` and
  `mail.MailManagers` are Django's helpers. The backends are "smtp" (STARTTLS,
  TLS, login, client certificates), "console", "file", "locmem" and "dummy";
  `mail.RegisterBackend` adds one. Headers fold and parse as in the email
  package of Python 3.14, which fixes folding bugs of the Python 3.12 and 3.13
  that Django 6.0 supports.
- Settings: the email settings of Django, `EmailBackend` (EMAIL_BACKEND,
  default "smtp", also Django's dotted path of a built-in backend),
  `EmailHost`, `EmailPort`, `EmailHostUser`, `EmailHostPassword`,
  `EmailUseTLS`, `EmailUseSSL`, `EmailSSLCertfile`, `EmailSSLKeyfile`,
  `EmailTimeout`, `EmailFilePath`, `EmailSubjectPrefix`, `EmailUseLocaltime`,
  `DefaultFromEmail`, `ServerEmail`, `Admins`, `Managers` and
  `DefaultCharset`. `djangogo.New` applies them to the `mail` package and
  fails for an unknown backend.
- Commands: `sendtestemail` sends a test email to the given addresses, and
  with `--managers` or `--admins` to the managers or admins.
- Testing: `djangotest.LocmemMail` sends the mail of a test to the outbox of
  the locmem backend, as Django's test runner does; `mail.Outbox` returns the
  messages.
- Auth: users who forgot their password can reset it, with Django's password
  reset views. `auth.PasswordResetView` mails a reset link to the active
  users with the entered address and a usable password,
  `auth.PasswordResetConfirmView` checks the link and sets the new password,
  and `auth.PasswordResetDoneView` and `auth.PasswordResetCompleteView` show
  the pages in between. `auth.URLs` holds them at Django's paths and names
  (`password_reset`, `password_reset_done`, `password_reset_confirm` and
  `password_reset_complete`), with Django's templates. The forms are
  `auth.PasswordResetForm`, `auth.SetPasswordForm` and
  `auth.PasswordChangeForm`. `auth.PasswordResetTokenGenerator` makes and
  checks the tokens in Django's format, so a link that Django sent checks out
  with the same secret key and time zone. `auth.IntToBase36`,
  `auth.Base36ToInt`, `auth.URLSafeBase64Encode` and
  `auth.URLSafeBase64Decode` are Django's encoding helpers.
- Settings: `PasswordResetTimeout` (PASSWORD_RESET_TIMEOUT, default three
  days) sets how long a password reset link is valid.
- Admin: the new `AdminSite.PasswordReset` serves the password reset pages
  under the admin prefix in the admin style, and the login page links to them
  with "Forgotten your login credentials?", as Django's login page does when
  the URL name `admin_password_reset` exists.
- Middleware: `AllowedHosts` logs a rejected host at the error level with
  Django's message, as Django's `django.security.DisallowedHost` logger does.
- ORM: `SaveRaw` writes an object exactly as given, like Django's
  `save_base(raw=True)`: no defaults, no `auto_now` stamps, an update of the
  row with the object's key or an insert when that row is missing. `IsRaw`
  tells a `PreSave` or `PostSave` handler that the save is raw, like the `raw`
  argument of Django's save signals.
- ORM: `QueryModel` and `RelatedMany` return a `ModelQuerySet` for a model
  known only at run time, with `Filter`, `Exclude`, `OrderBy`, `Only`, `All`
  and `Count`.
- ORM: `Flush` empties tables and restarts their auto primary keys,
  `ResetSequences` moves the PostgreSQL key sequences past the largest key,
  and `CheckForeignKeys` reports a broken reference inside a transaction
  before the commit, with Django's message on SQLite.
- Serializers: the new `serializers` package ports Django's
  `django.core.serializers` with the `json` and `jsonl` formats. `Serialize`
  writes model instances as Django writes them, byte for byte, and
  `Deserialize` returns objects to save with `DeserializedObject.Save`, with
  Django's error messages. Natural keys come from the `NaturalKeyer` and
  `NaturalKeyGetter` interfaces, and `Register` adds a format.
  `ContextNaturalKeyer` is for a natural key that needs a query.
- Management: the `loaddata`, `dumpdata` and `flush` commands port Django's,
  with the same options and messages. `loaddata` finds fixtures in the
  `Fixtures()` file system of each app (the new `apps.FixturesProvider`), in
  `FixtureDirs` (`FIXTURE_DIRS`) and at a given path. It reads `.gz`, `.zip`
  and `.bz2` files and stdin, and loads all fixtures in one transaction.
  `dumpdata` writes `.gz` files. For `.bz2`, `.lzma`, `.xz` and `.zip` it
  writes an uncompressed file with Django's warning. `flush` empties all tables
  and then runs the post-migrate hooks.
- Contenttypes and auth: `ContentType`, `Permission`, `User` and `Group` have
  Django's natural keys, so `dumpdata --natural-foreign --natural-primary`
  writes them as Django does. `NaturalKey` returns `[]any`.
- Serializers: the `xml` format ports Django's XML serializer, so `loaddata`
  and `dumpdata` read and write `.xml` fixtures as Django does. A document
  with a DTD fails with `DTDForbiddenError`, and a text value with a control
  character fails with Django's message. A format's `Deserialize` gets the
  `Options`, whose `DB` field holds the database. `orm.Field.InternalType`
  returns the name that Django's `get_internal_type()` returns, and
  `orm.Kind.FieldClassName` returns the Django field class name.
- Testing: `djangotest.AssertXMLEqual` and `AssertXMLNotEqual` compare XML
  as Django's `assertXMLEqual` and `assertXMLNotEqual` do.
- ORM: the database functions `orm.NullIf`, `orm.Collate` and `orm.Now` port
  Django's `NullIf`, `Collate` and `Now`. `Collate` refuses a collation name
  with other characters than letters, digits, `_` and `-` with Django's
  message. A queryset passed as an argument of a function, of `Case` or of
  the arithmetic methods of `Expr` is its `Subquery`, as Django resolves a
  `QuerySet`.
- ORM: the database functions `orm.JSONArray` and `orm.JSONObject` port
  Django's `JSONArray` and `JSONObject` and give a `json.RawMessage`. The
  arguments of `JSONObject` alternate a key and a value, in the order of
  Django's keyword arguments.
- ORM: the math database functions `orm.ACos`, `ASin`, `ATan`, `ATan2`,
  `Ceil`, `Cos`, `Cot`, `Degrees`, `Exp`, `Floor`, `Ln`, `Log`, `Mod`, `Pi`,
  `Power`, `Radians`, `Random`, `Round`, `Sign`, `Sin`, `Sqrt` and `Tan` port
  Django's functions of the same names. As in Django, the value is a
  `Decimal` for a decimal argument and a `float64` otherwise, and `Ceil`,
  `Floor`, `Round` and `Sign` keep the type of their argument. `Round` takes
  the precision as its second argument; SQLite refuses a negative precision
  with Django's message. The SQLite backend registers the `COT` and `RAND`
  functions that SQLite lacks, as Django does.
- ORM: the text database functions `orm.Chr`, `Left`, `LPad`, `MD5`, `Ord`,
  `Repeat`, `Replace`, `Reverse`, `Right`, `RPad`, `SHA1`, `SHA224`,
  `SHA256`, `SHA384`, `SHA512`, `StrIndex` and `Substr` port Django's
  functions of the same names. Go has no default arguments, so `LPad` and
  `RPad` take the fill and `Replace` the replacement; Django's defaults are
  `orm.Value(" ")` and `orm.Value("")`. A literal length, number or position
  out of range fails the query with Django's message. On PostgreSQL, `SHA1`
  needs the `pgcrypto` extension, as in Django, while `SHA224` to `SHA512`
  use the built-in functions and need no extension. The SQLite backend
  registers the `LPAD`, `RPAD`, `REPEAT`, `REVERSE`, `MD5` and `SHA1` to
  `SHA512` functions that SQLite lacks, as Django does.
- ORM: `Filter` and `Exclude` apply a transform that follows an annotation
  name, such as `"first_initial__ord"` after
  `Annotate("first_initial", orm.Left("name", 1))`, as Django does; such a
  key used to fail with an unsupported lookup error. The value of an
  annotation of a function has the kind of Django's `output_field`, so a
  transform registered for `orm.KindChar` follows `Left`, and one
  registered for `orm.KindInt` follows `Ord`. The unsupported lookup error
  of an annotation names that field class, as in Django.
- Testing: on PostgreSQL, a `djangotest` database searches the `public`
  schema after its own, so the functions of an extension installed in
  `public`, such as `pgcrypto`, work in tests.
- ORM: the date functions `orm.Extract`, `ExtractYear`, `ExtractIsoYear`,
  `ExtractMonth`, `ExtractDay`, `ExtractWeek`, `ExtractWeekDay`,
  `ExtractIsoWeekDay`, `ExtractQuarter`, `ExtractHour`, `ExtractMinute`,
  `ExtractSecond`, `orm.Trunc`, `TruncYear`, `TruncQuarter`, `TruncMonth`,
  `TruncWeek`, `TruncDay`, `TruncHour`, `TruncMinute`, `TruncSecond`,
  `TruncDate` and `TruncTime` port Django's functions of the same names.
  `Expr.Output` sets the kind of a Trunc function, Django's `output_field`,
  and `Expr.In` sets the time zone of a datetime, Django's `tzinfo`. A wrong
  argument, such as a time component of a date or a component of a duration
  that Django cannot extract, fails the query with Django's message. On
  SQLite, Extract of a duration fails, as in Django. A truncated datetime is
  an instant; Django gives it in the zone of `tzinfo`. A dialect that
  implements `orm.TruncDialect` supports Trunc.
- ORM: window expressions. `orm.Window` computes an aggregate or a window
  function over a window of rows, with `Expr.PartitionBy`, `Expr.OrderBy`
  and `Expr.Frame`. The frames are `orm.RowRange` and `orm.ValueRange`, and
  `WindowFrame.Exclusion` leaves rows out. The window functions are
  `RowNumber`, `Rank`, `DenseRank`, `CumeDist`, `PercentRank`, `Ntile`,
  `FirstValue`, `LastValue`, `NthValue`, `Lag` and `Lead`; `Expr.Default`
  sets the default of Lag and Lead. An Update that assigns a window, an
  OuterRef to a window annotation and a wrong frame bound fail with
  Django's messages. Aggregate over a window annotation runs over a
  subquery, as in Django. Django refuses a `ValueRange` offset other than
  zero on PostgreSQL; the ORM allows it there. Filter and Exclude against
  a window annotation select the rows in a subquery and filter them outside
  of it, as Django emulates QUALIFY; Count, Aggregate, Update and Delete
  work on such a queryset. A disjunction of a window filter and a plain
  filter fails on a query with aggregates, with Django's message.
- ORM: key and index transforms and the lookups of a JSON field. A filter,
  an annotation, an ordering or a window reads a key with `value__key` or
  an index with `value__0`, in any depth. `orm.KeyTransform`,
  `orm.KeyTextTransform` and `orm.KT` build them as expressions. The
  lookups `has_key`, `has_keys` and `has_any_keys` test for keys, and
  `contains` and `contained_by` compare documents on PostgreSQL; on SQLite
  they fail with Django's message, as in Django. A nil value of an exact
  lookup matches JSON null, and `value__key__isnull` tests for the key.
  Text lookups such as `value__key__icontains` compare the text of the
  value. A check constraint with a key transform validates in Go and
  writes its Go source to a migration.
- ORM: a primary key that the application sets, as Django's
  `IntegerField(primary_key=True)`. A field tagged `pk` with an explicit
  type, such as `orm:"pk;type=int"`, keeps its integer column without
  autoincrement. A field named `ID` without the `pk` tag stays an
  autoincrement key.
- ORM: foreign keys, one-to-one fields and many-to-many fields can point at
  a model whose primary key is a string, a UUID or an integer that the
  application sets. The column takes the type of the target's primary key,
  as in Django. `orm.FK[T]` and `orm.O2O[T]` have `Key()` and `SetKey()`
  for a key of any type, and `SetObject()` takes a key of any type; `PK()`
  returns 0 for a key that is not an integer.
- Admin: models whose primary key is a string, a UUID or an integer that the
  application sets. The admin URLs carry the key escaped by `admin.Quote`,
  Django's `quote`, so a key with "/", "_" or "?" reaches the change,
  history and delete pages; `admin.Unquote` undoes it. Links to the change
  page of a related object, raw ID widgets and log entries work with these
  keys too. `orm.Model.ParsePK` converts a key from a URL or a form to the
  type of the model's key, and `forms.ModelForm.Adding` reports whether
  saving the form creates a row.
- ORM: custom managers, as Django's `models.Manager`. `orm.NewManager` makes
  a named manager from a function that starts its queryset, Django's
  `get_queryset`, and `Meta.Managers` lists the managers of a model.
  `Meta.DefaultManager` and `Meta.BaseManager` name the default and the base
  manager, Django's `default_manager_name` and `base_manager_name`.
  `orm.DefaultQuery`, `orm.BaseQuery`, `orm.DefaultQueryModel` and
  `orm.BaseQueryModel` start a queryset from them, and `Model.Managers`,
  `Model.Manager`, `Model.DefaultManager` and `Model.BaseManager` return
  them. `orm.Query` still reads every row. The related managers of reverse
  foreign keys, many-to-many fields and generic relations, and their
  prefetch, read the rows of the default manager of the related model;
  `WithManager` picks another manager, Django's `manager=` argument.
  `FK.Fetch`, `O2O.Fetch`, `RelatedOne` and the prefetch of a forward
  relation read the rows of the base manager. `RemoveWith` and `ClearWith`
  with `orm.Bulk(false)` save or delete each row, as Django's `bulk=False`.
  As in Django, the choices of model forms, model formsets, the generic list
  and detail views, `dumpdata` and the label helpers of `orm` read the rows
  of the default manager; `dumpdata --all`, the validation of a foreign key,
  generic foreign keys and `orm.GetByPK` read those of the base manager.
  Unique checks compare against every row, not only those of the default
  manager as in Django, so a hidden row fails validation instead of the
  insert.
- Admin: `ModelAdmin.GetQueryset`, Django's `get_queryset`, returns the
  queryset that the changelist, the change, delete and history pages and the
  autocomplete of relations to the model start from, for example one with
  `Defer`, `Only` or `SelectRelated`; `GetQuerysetFilter` filters its rows
  further. Without it, and in inlines, the admin reads the rows of the
  default manager; the label of a readonly relation reads the base manager.
  As in Django, the changelist orders the rows by its own ordering, then by
  the `OrderBy` terms of the queryset. `QuerySet.ExplicitOrdering` returns
  these terms without the default ordering of the model, Django's
  `query.order_by`.
- ORM: proxy models, Django's `Meta.proxy`. A struct that embeds the struct
  of a registered model and declares a `Meta` method that sets `Proxy` reads
  and writes the rows of that model, with methods, managers, an ordering,
  verbose names and signal handlers of its own:
  `type MyPerson struct{ Person }` and
  `func (MyPerson) Meta() orm.Meta { return orm.Meta{Proxy: true} }`.
  Register the embedded model first. As in Django, a proxy model takes the
  managers of the embedded model whose names it does not declare, and its
  ordering when it sets none. `orm.ManagerQuery` starts a queryset from the
  manager of a given name, Django's `Model.<name>`, also from a manager
  that a proxy model takes from the embedded model, whose `Query` method
  returns rows of that model. A relation to a proxy model is a relation to
  the table of its concrete model, and a proxy model has the reverse
  relations of its concrete model. `Model.Proxy`, `Model.ProxyFor` and
  `Model.ConcreteModel` are Django's `proxy`, `proxy_for_model` and
  `concrete_model`. `CreateTables`, the migrations and the model checks skip
  proxy models. A proxy model that embeds an abstract base with fields is
  an error, as in Django. As in Django, a proxy model gets the content type of its concrete model from
  `contenttypes.GetForModel`, `GetForInstance` and `GetForModels`, and a
  content type of its own with the option
  `contenttypes.ForConcreteModel(false)`. The tag `for_concrete_model=false`
  of a `GenericForeignKey` or a `GenericRelation` and
  `GenericInlineFormSet.ForConcreteModel` give the rows of a proxy instance
  the content type of the proxy model. The admin log and the "view on
  site" link use the content type of the proxy model, as Django's
  `get_content_type_for_model` does. `auth.SyncPermissions` gives a proxy
  model the default permissions and the ones its own type declares, on its
  own content type; as in Django, the `Permissions` and `DefaultPermissions`
  methods that Go promotes from the embedded model do not count. The admin
  registers proxy models, and an inline formset or admin inline finds a
  foreign key to a proxy model, or from a proxy parent to its concrete
  model, as Django's `_get_foreign_key` does. The serializers write a proxy
  instance with the label of the proxy model and the fields of its concrete
  model, and loading such an object writes the table of the concrete model.
  `dumpdata` skips proxy models, as their rows are the rows of the concrete
  model, and warns "<label> is a proxy model and won't be serialized." when
  the model the proxy stands for is not dumped as well. `loaddata` resets
  the sequence of the concrete table after it loads rows of a proxy model.
- Abstract base models, Django's `Meta.abstract`. A struct whose own `Meta`
  method sets `orm.Meta.Abstract` is no model of its own, and a model struct
  that embeds it gets its fields. A model without a `Meta` method gets the
  `Meta` of its base through Go's method promotion; a model with one gets
  only the options of the fields of the base (`Choices`, `Validators` and
  the others). A field of the model replaces the field of the same name of
  a base, and a field tagged `orm:"-"` or a method of the same name removes
  it. "%(class)s", "%(model_name)s" and "%(app_label)s" in `related_name`,
  and "%(class)s" and "%(app_label)s" in `related_query_name`, become the
  lowercase name and app label of the model. Registering an abstract base
  is an error, and so is a model struct that embeds a plain struct, which
  names the fix.
- Multi-table inheritance. A model struct that embeds a registered model,
  itself or through an abstract base, is a child of that model: it gets the
  fields of the parent, which stay in the table of the parent, and the
  one-to-one parent link `<parent>_ptr` as its primary key, Django's
  automatic `OneToOneField` with `parent_link=True`. `Model.ParentLink`,
  `Model.Parents`, `Model.LocalFields` and `Field.InheritedFrom` describe
  it. Filters, ordering, `Values` and `SelectRelated` read the fields of
  the parents through joins, and a child gets the ordering of its parent
  when it declares none. A parent gets the reverse one-to-one relation of
  its child, named after the Go type of the child: filters use it, such as
  `Filter("supplier__isnull", false)` on `Place`, `RelatedOne` reads the
  child, and `SelectRelated`, `Only` and `Defer` reach the child in the same
  query. A child reads the reverse relations of its parents with
  `RelatedOne`, `Related`, `RelatedSet` and `Many`, uses the `orm.RelCache`
  of its parent when it declares none, and takes the related objects that
  its parent has loaded, as Django's descriptors read them from an ancestor.
  The parent of a child can be a proxy model, as Django's child of a proxy.
  `Create` and `Save` write the table of each ancestor first, as Django's
  `_save_parents` does, `ValidateUnique` checks the fields of a parent
  against the table of the parent with its verbose name in the message, and
  an inherited many-to-many relation uses the key of the parent.
  `ValidateConstraints` and `FullClean` check the constraints of the parents
  too, as Django's `Model.get_constraints` lists them. A field
  that clashes with a field of the parent, or with the parent link, is an
  error with Django's message. `BulkCreate` of a child is an error, as in
  Django. `Delete` of a child deletes the rows of its parents too, and the
  new option `orm.KeepParents()` of `QuerySet.Delete` keeps them, as
  Django's `keep_parents=True` does. Deleting a parent deletes its children
  through the parent links. `QuerySet.Update` on the fields of a parent
  writes one `UPDATE` per table, as Django's related updates do. The
  serializers and `dumpdata` write the fields and many-to-many relations
  that a child declares itself, and with `NaturalPrimaryKeys` its parent
  link, as Django's serializers do, and loading a child writes its own
  table only. A model formset of a child renders its parent link as a hidden
  field, and an inline formset finds a foreign key to an ancestor of the
  parent model, as Django's `_get_foreign_key` does. The admin adds and
  edits a child with its inlines, and its delete page lists the parent and
  child rows of an object. A child inherits the generic foreign keys and
  generic relations of its parent. An inherited generic relation selects
  the rows of the content type of the child and has no reverse query
  name, as Django's copy with `mti_inherited`. A model has one concrete
  parent at most, and there is no explicit `parent_link=True` field.
- Deleting a row can now give the foreign keys that refer to it their default
  or a fixed value instead of NULL: `on_delete=set_default` and
  `on_delete=set(<primary key>)` (`set()` for NULL) work as Django's
  `SET_DEFAULT` and `SET(value)`. A foreign key takes a `default=` tag with a
  primary key of its target. A default that a function computes, Django's
  `default=callable`, comes from the new `Meta.DefaultFunc`, and a computed
  value of `on_delete=set` from `Meta.OnDeleteSet`. Both take an
  `orm.ValueFunc`, which gets the context of the save or the delete, so a
  query in it runs in the same transaction; an error stops the save or the
  delete. The delete calls the function only when rows refer to the deleted
  ones, as Django's collector does. The registration refuses
  `on_delete=set_default` without a default and `on_delete=set` without a
  value, and `checks` reports `fields.E321`. `orm.Model.ApplyDefaults` and
  the new `orm.Field.DefaultValue` take a context and return an error.
- A foreign key, one-to-one or many-to-many field can now go without a
  FOREIGN KEY constraint in the database, so its column can hold a key that
  has no row: the tag `db_constraint=false` works as Django's
  `db_constraint=False`. On a many-to-many field both columns of the
  auto-created join table go without it. `CreateTables` and the migrations
  create, add and alter the field with or without the constraint; run
  `makemigrations` and `migrate` to change an existing field. The delete
  still applies `on_delete` to the rows that refer to a deleted row. The
  registration refuses `db_constraint=false` together with `through=`, as
  Django does. `ManyManager.Count` and `Exists` join the target table for
  such a many-to-many field, so a join row whose target is missing does not
  count. The new fields are `orm.Relation.NoDBConstraint` and
  `migrations.FieldState.RelNoDBConstraint`.
- A foreign key or one-to-one field can now refer to a unique field of its
  target other than the primary key: the tag `to_field=<field>` works as
  Django's `to_field=`. The column holds the value of that field and has its
  type, and the FOREIGN KEY constraint of `CreateTables` references it.
  `FK.Key` and `O2O.Key` return that value; set it with `SetKey`, or with
  `SetObject` and a saved row. Filters, `SelectRelated`, `PrefetchRelated`,
  the reverse managers, `on_delete`, `Update`, the validation of the field
  and a primary key that is such a one-to-one field use that field, and a
  filter `<field>__in` with a queryset of the target selects it. A
  `to_field` can name a foreign key with its own `to_field`. `checks` reports
  `fields.E311` for a target field that is not unique. The registration
  refuses a `to_field` that names no field of the target or a field that the
  target inherits from a parent model. The through model of a many-to-many
  field can have foreign keys with `to_field`: the managers, filters and
  `PrefetchRelated` use those fields, and `AddPKs`, `RemovePKs`, `SetPKs`
  and the `m2m_changed` signal take their values, as Django's `add()` does.
  `ManyValues` and `SetManyPKs` keep primary keys. The serializers,
  `dumpdata` and `loaddata` write and read the value of the `to_field`, and
  with natural foreign keys they look up the target by it. The `ModelForm`
  field of such a foreign key lists, submits and cleans the values of the
  `to_field`, as Django's `to_field_name`. An inline formset over such a
  foreign key selects, checks and saves the rows by the value of the
  `to_field` of the parent. A bound inline formset gives a new parent the
  default of that field, as Django does. `makemigrations` writes the
  `to_field` of a foreign key, and `migrate` creates its FOREIGN KEY
  constraint on the target column. A renamed target field gives one
  `RenameField`, which repoints the `to_field`. A new type of the target
  field gives one `AlterField` of that field, which also changes the columns
  of the foreign keys that refer to it. In the admin, the select, raw-id and
  autocomplete widgets of such a foreign key list and submit the values of
  the `to_field`, the raw-id lookup and the related links pass it as
  `_to_field`, and the read-only field shows the row it refers to. The add,
  change and delete pages of the target load the object by the `_to_field`
  value and give a popup's opener that value. A raw-id field of a relation to
  a UUID field has the class `vUUIDField`. The new API is
  `orm.Relation.ToField`, `orm.Relation.TargetKey`, `orm.Relation.ParseKey`,
  `orm.Field.ParseKey`, `orm.LabeledKeyRows`, `orm.Model.IsUniqueTarget` and
  `migrations.FieldState.RelToField`. `orm.LabeledQuerySetRows` takes the
  key field of the rows.
- `RelatedManager.Set` of a reverse foreign key takes the options
  `orm.SetClear()` and `orm.Bulk(false)`, as Django's `set(clear=True)` and
  `set(bulk=False)`.
- Swappable models, as Django's `Meta.swappable`: `orm.Meta.Swappable` names
  a setting, and `orm.Registry.Swap` gives the setting the label of the model
  that replaces this one. A swapped model has no table, no content type, no
  permissions, no reverse relations, no join tables and no admin pages, and a
  query or a write of it fails with Django's message "Manager isn't
  available; ... has been swapped for ...". `Registry.Models` leaves it out,
  as Django's `apps.get_models` does. A proxy of a swapped model is an error.
  The checks report `fields.E301` for a relation to a swapped model, and
  `models.E001` and `models.E002` for a setting value that is not a model
  label or names no installed model. The checks of relations now also cover
  many-to-many fields. The new API is `orm.Registry.SwapValue`,
  `orm.Registry.SwappedModels`, `orm.Registry.GetModel` with the errors
  `orm.ErrInvalidLabel` and `orm.ErrModelNotFound`, `orm.Model.Swappable`,
  `orm.Model.Swapped` and `djangotest.Swap`.
- `orm.AnyFK` is a foreign key whose target the tag `to=` names: a model
  label, or a setting of `Registry.Swap` such as `AUTH_USER_MODEL`, as
  Django's `ForeignKey(settings.AUTH_USER_MODEL)`. A setting without a value
  refers to the model whose `Meta.Swappable` names it. It lets a package refer
  to a model whose Go type it cannot import. `Object` and `Fetch` return a
  pointer to the target struct as `any`. `auth.User` is swappable by the
  setting `AUTH_USER_MODEL`, and the user of `admin.LogEntry` follows it.
- The setting `AUTH_USER_MODEL` (`conf.Settings.AuthUserModel`, default
  `"auth.User"`) names the user model, and `auth.GetUserModel` returns it. A
  custom user model embeds `auth.AbstractBaseUser`, with
  `auth.PermissionsMixin` for groups and permissions, or `auth.AbstractUser`
  for all the fields of `auth.User`. Methods `UsernameField`, `EmailField` and
  `RequiredFields` of the model stand for Django's `USERNAME_FIELD`,
  `EMAIL_FIELD` and `REQUIRED_FIELDS`. `auth.BaseUser` is the interface of a
  user of any model, and `auth.GetUsername` reads its username. The check
  `CheckUserModel` of `auth.App` reports `auth.E002`, `auth.E003` and
  `auth.W004`.
- Users of a custom user model log in: `auth.Authenticate`, the model
  backends, `auth.Login`, the session and the auth middleware work with the
  model that `AUTH_USER_MODEL` names, with any primary key type such as a
  UUID. The session stores the primary key as text. `auth.RequestUser`
  returns the user of a request, `auth.AnonymousUser` when nobody is logged
  in. `auth.IsActive`, `auth.IsStaff` and `auth.IsSuperuser` read the flag
  from a method or a field of the model, with Django's defaults for a model
  without it: a user model without `is_active` has active users only.
- Users of a custom user model have permissions. With
  `auth.PermissionsMixin` the model backend reads their groups and
  permissions, and an active superuser holds every permission. A user model
  that implements `auth.UserPermissionChecker` answers `auth.HasPerm` and
  `auth.HasModulePerms` itself, like a Django model that overrides
  `has_perm`. The guards, the template variables `user` and `perms` and the
  admin site work with any user model; `user` holds the fields of the model
  except the password.
- `orm.ModelQuerySet` gains `Get`, `Update`, `Create` and `Save`, and
  `orm.Model` gains `PKOf`, for code that knows a model only at run time.
- A custom user model gets the user creation and change forms.
  `auth.NewBaseUserCreationForm[T]` builds Django's `BaseUserCreationForm`
  for the user model `T` with the options of the new
  `auth.BaseUserCreationFormOptions`; its `Save` sets the password and saves
  the many-to-many fields. `auth.UserCreationFormOptions` and
  `auth.AdminUserCreationFormOptions` work in a model form of any user model
  and check the case of the username against that model. The field of the
  `USERNAME_FIELD` of the model gets the autofocus attribute.
  `auth.UserChangeFormOptions` and `auth.PrepareNewUser` take an
  `auth.BaseUser`, and `auth.NewUserChangeForm` edits a user of any model. A
  new user of a model that embeds `auth.AbstractUser` is active and joins
  now unless the form sets these fields, as an `auth.User`.
- `forms.ForModel` adds model form options that depend on the model of the
  form, as a method of a Django form that reads `self._meta.model`.
  `orm.Model.UniqueErrorMessage` returns the error of a repeated unique
  value, Django's `Model.unique_error_message`.
- `createsuperuser` creates a superuser of a custom user model. It asks for
  the `USERNAME_FIELD` and the `REQUIRED_FIELDS` of the model, has a flag for
  each, such as `--date_of_birth`, and reads `DJANGO_SUPERUSER_<FIELD>` with
  `--noinput`. A foreign key takes the value of the field that it refers to,
  and the row must exist. A many-to-many field takes keys separated by
  commas, or a repeated flag. A required many-to-many field with a `through`
  model is a command error, as in Django. `auth.CreateModelSuperuser`
  creates the superuser of any user model, Django's `create_superuser` of
  the user manager, and a model that implements `auth.SuperuserMaker` sets
  its own fields on the new superuser. `orm.Field.ToPython` converts a value
  to the Go value of a field, Django's `Field.to_python`, and
  `orm.Field.ValidateRelated` checks that the row of a foreign key exists.
- Auth signals `auth.UserLoggedIn`, `auth.UserLoggedOut` and
  `auth.UserLoginFailed`, Django's `user_logged_in`, `user_logged_out` and
  `user_login_failed`, sent on login, logout and a failed authentication.
  A failed login reports the credentials with the password hidden, and the
  request when the caller used `auth.AuthenticateRequest`. To keep
  last_login unchanged on login, disconnect the receiver under
  `auth.UpdateLastLoginUID`. The signals are of type `dispatch.Signal`,
  Django's `Signal`.
- The `check` command reports model permissions with a name or codename too
  long for the permission table, and declared codenames that repeat a builtin
  or another declared one (`auth.E005` to `auth.E008`, `auth.E011`,
  `auth.E012`).
- Login through the web server: `auth.RemoteUserMiddleware` and
  `auth.PersistentRemoteUserMiddleware` log in the user that a request header
  names, through `auth.RemoteUserBackend` or
  `auth.AllowAllUsersRemoteUserBackend`, Django's remote user middleware and
  backends. The web server must remove that header from client requests.
- `auth.AuthenticationForm`, Django's login form, checks a username and a
  password with the configured backends; its `ConfirmLoginAllowed` decides
  which users can log in. `LoginView` uses it, puts it in the context as
  "form", and takes another one through `LoginView.AuthenticationForm`.
- `forms.Fail` lets a clean function report a failure that is not a
  validation error, such as a database error: the form is not valid, shows
  no message, and `Form.Err` returns the failure.
- `admin.NewAdminAuthenticationForm` is the admin login form, Django's
  `AdminAuthenticationForm`. `AdminSite.LoginForm` logs in to a site with
  another form, such as one with its own checks or media.
- `User.EmailUser` and `AbstractUser.EmailUser` send a message to the email
  address of the user, Django's `email_user`.
- `auth.UsersWithPerm` returns the users who hold a permission, directly, by
  a group or as superusers, Django's `UserManager.with_perm`. A backend
  answers it by implementing `UsersWithPermFinder`; `ModelBackend` does.
  `orm.ModelQuerySet.None` returns a queryset that matches no row.
- A model runs code around each `Create` and `Save` of an object through
  `orm.BeforeSaver` and `orm.AfterSaver`, the counterpart of overriding
  Django's `Model.save`. `QuerySet.Update`, the bulk writes and loaddata do
  not run them.
- A password validator that implements `auth.PasswordChangedValidator`
  learns of each new password, Django's `password_changed`. Saving a user
  after `SetPassword`, `ChangePassword` and the password forms call it; the
  hash upgrade at login and `CreateUser` do not, as in Django.
  `auth.PasswordChanged` calls the validators.
- The four password validators of `auth` take an `ErrorMessage` that
  replaces the message for a refused password, Django's
  `get_error_message`. It can name the values of the error params, such as
  `%(min_length)d`.
- `auth.WithPermissionDeniedMessageFunc` gives a guard a 403 message that
  depends on the request, Django's `get_permission_denied_message`.
- `auth.PasswordChangeView.PasswordChangeForm` replaces the form of the
  password change page, Django's `form_class`. In the admin it is
  `AdminSite.PasswordChangeForm` (Django's `password_change_form`), and the
  default is `admin.NewAdminPasswordChangeForm`, which marks the labels of
  required fields with the class "required".
- The new `files` package stores files, Django's `django.core.files.storage`.
  `files.FileSystemStorage` keeps them in a directory, with Django's free
  names for taken ones, the `max_length` truncation, a lock while it writes,
  the upload modes and the checks against path traversal.
  `files.InMemoryStorage` keeps them in memory, for tests. `files.Get` and
  `files.Default` return the storages of `files.Config.Storages` by alias.
  A storage that changes one step of saving, such as `AvailableName`, calls
  the package functions `files.Save` and `files.AvailableName` with itself.
  The settings `MediaRoot`, `MediaURL`, `FileUploadPermissions` and
  `FileUploadDirectoryPermissions` (`MEDIA_ROOT`, `MEDIA_URL`,
  `FILE_UPLOAD_PERMISSIONS` and `FILE_UPLOAD_DIRECTORY_PERMISSIONS`, the
  modes in octal) configure it, and the check `urls.E006` reports a
  `MEDIA_URL` without a trailing slash.
- Forms take file uploads: `forms.FileField` with the widgets
  `forms.FileInput` and `forms.ClearableFileInput`, as in Django. The field
  cleans to a `*files.UploadedFile`, keeps its initial value when nothing
  was uploaded, and gives false when the clear checkbox is checked.
  `BindFiles` binds the uploaded files beside the data on `Form`,
  `ModelForm` and the formsets; `files.NewUploadedFiles` reads them from a
  parsed multipart request and cleans their names as Django does. The
  generic views of `views` bind the uploaded files of the request, and
  `IsMultipart` reports true for a form with a file field.
- Forms take image uploads: `forms.ImageField` accepts only files whose
  name has an image extension and whose header reads as a GIF, JPEG, PNG,
  BMP, TIFF or WebP image, as Django's field does with Pillow. The cleaned
  file carries the format and size in `Image`, and its `ContentType` comes
  from the format. The widget gets `accept="image/*"` unless its attributes
  set `accept`. `validators.ValidateImageFileExtension` and
  `files.ReadImage` are available on their own. The module now depends on
  `golang.org/x/image` for the BMP, TIFF and WebP formats.
- Forms offer the files of a directory as choices: `forms.FilePathField`
  with the options `Match`, `Recursive`, `AllowFiles` and `AllowFolders`,
  as Django's field. `NewFilePathField` returns the error of reading a
  directory, also for a subdirectory in recursive mode, which Django skips.
- Models store files: a field of type `orm.FieldFile` (or `*orm.FieldFile`)
  is Django's `FileField`, a `VARCHAR(100)` column that holds the name of
  the file. Assign `orm.FileContent` or `orm.FileUpload`, and `Create` and
  `Save` store the content first, under a name that the `upload_to=` tag (a
  strftime pattern) or a function in `orm.Meta.UploadTo` and the storage
  derive. The `storage=` tag names a storage alias, and `orm.Meta.Storage`
  sets a storage directly. A loaded `FieldFile` gives `URL`, `Path`, `Size`,
  `Open` and `Delete`; `Model.File` returns the bound file of an object.
  Model forms get a `forms.FileField` and store its cleaned value as
  `Field.SaveFormData` does, the admin change list links the file to its
  URL, and the serializers write the name. The checks `fields.E201` and
  `fields.E202` report a file field that is a primary key and an absolute
  `upload_to`.
- Models store images: an `orm.FieldFile` field with the tag `type=image`
  is Django's `ImageField`. The tags `width_field=` and `height_field=`
  name integer fields of the model, and `Create` and `Save` set them from
  new content, or from the stored file when they hold no value, and clear
  them when the field names no file. Content that is no image sets them
  to zero or nil. `FieldFile.Width` and `FieldFile.Height` read the size of
  the image once. After assigning the name of another stored file, call
  `Field.UpdateDimensionFields`, which Django's descriptor runs on each
  assignment. Model forms get a `forms.ImageField`, and the serializers
  write the name.
- Models store paths of files in a directory: a string field with the tag
  `type=filepath` is Django's `FilePathField`, a `VARCHAR(100)` column. The
  tags `path=`, `match=`, `recursive`, `allow_folders` and
  `allow_files=false` set the options of its form field, and a function in
  `orm.Meta.Path` gives the directory in place of `path=`. Model forms get
  a `forms.FilePathField` of the directory; a directory that cannot be read
  makes the form fail. The check `fields.E140` reports a field that offers
  neither files nor folders.
- Uploads can live in a temporary file: `files.NewTemporaryUploadedFile`
  copies the content to a file in `files.Config.FileUploadTempDir`
  (`FILE_UPLOAD_TEMP_DIR`), as Django's `TemporaryUploadedFile` does.
  `files.FileSystemStorage` moves such a file into place instead of copying
  it, `files.InMemoryStorage` removes it after the copy, and
  `UploadedFile.Close` removes it otherwise. `files.MoveSafe` moves a file
  and copies it when the rename fails across file systems (Django's
  `file_move_safe`). A name whose last element is empty, "." or ".." gives
  an error that matches `files.ErrSuspiciousFileOperation`.
- The test client posts files: `Client.Post` encodes a `djangotest.Multipart`
  of form values and uploaded files as `multipart/form-data` with Django's
  boundary (`djangotest.Boundary`, `djangotest.MultipartContentType`), or
  with the boundary of a multipart `ContentType` option.
  `djangotest.EncodeMultipart` is Django's `encode_multipart`.
- `files.ParseForm` returns the form values and the uploaded files of a
  request, Django's `request.POST` and `request.FILES`. A large file that
  net/http keeps in a temporary file of its own is an upload with a
  `TemporaryFilePath`, which `files.FileSystemStorage` moves into place
  instead of copying it.
- Admin: file and image fields get `admin.AdminFileWidget`, Django's
  `AdminFileWidget`. It shows the current file as a link, the "Clear"
  checkbox of a field that is not required and the file input in a
  `<p class="file-upload">`. `forms.ClearableFileInput.Context` returns what
  a `ClearableFileInput` shows (Django's `get_context`), for a widget that
  renders it in its own markup.
- Uploaded files can be served during development:
  `urls.Static(s.MediaURL, staticfiles.Serve(s.MediaRoot), s.Debug)` is
  Django's `static()` helper and returns no route unless Debug is on.
  `staticfiles.Serve` is Django's `serve` view with a `document_root`; it
  reads the file path from the `path` capture of its route.
- The system checks report a `MediaURL` that is the `StaticURL` or, with
  Debug on, starts with it, and a `MediaRoot` that is the `StaticRoot`
  (`settings.E001`), the rules of Django's staticfiles `check_settings`.
  Before, uploaded files under such a `MediaURL` were hidden behind the static
  files that runserver serves.
- Templates written for Django's humanize app render: the `ordinal`,
  `intword`, `apnumber`, `naturalday` and `naturaltime` filters join
  `intcomma`, and `{% load humanize %}` needs no setup. The text is English.
  `intcomma` reads a string as Python's `Decimal()` does, so `"1.5e6"` gives
  `1,500,000` and full-width digits give ASCII ones, and it writes a whole
  float with `.0`, as Django does.
- The sites framework: install `sites.App{}` and set `SiteID`. `migrate`
  creates the `example.com` site, `sites.GetCurrentSite(r)` returns the
  current site, and `sites.CurrentSiteMiddleware` is Django's.
  `sites.NewCurrentSiteManager` limits a model to the rows of the current
  site, and `check` reports its errors `sites.E001` and `sites.E002`. The
  password reset email, the login and logout pages and the contenttypes
  shortcut view use the domain and the name of the current site.
- XML sitemaps: `sitemaps.Index` and `sitemaps.View` serve Django's sitemap
  index and sitemap pages from `sitemaps.Sitemap[T]` and
  `sitemaps.GenericSitemap[T]` sections, with paging and `Last-Modified`.
- RSS and Atom feeds: the `feedgenerator` package writes Django's RSS 2.0,
  RSS 0.91 and Atom 1.0 documents, with enclosures, categories and
  `xml-stylesheet` stylesheets.
- Feed views: `syndication.Feed[O, T]` serves the feed of a channel and its
  items, with title and description templates and `Last-Modified`.
- Redirects of old paths: `redirects.FallbackMiddleware` answers a page that
  is not found with the `redirects.Redirect` of its path on the current site.
- `views.Redirector.ToURL` redirects to a URL without resolving a URL name.
- Flat pages: `flatpages.View` serves the `flatpages.FlatPage` of a URL on
  the current site, and `flatpages.FallbackMiddleware` serves it for a page
  that is not found.
- Custom template filters and tags: a `templates.Library` holds them, and
  `templates.Register` makes them available in every template.
- Simple, block and inclusion template tags: `Library.SimpleTag`,
  `Library.SimpleBlockTag` and `Library.InclusionTag` turn a function into
  a tag with positional and name=value arguments, as Django's `simple_tag`,
  `simple_block_tag` and `inclusion_tag` do. A custom tag compiles its body
  with `TagParser.ParseBlock` and renders it with `TagContext.Render`.
- A template showed a time in its own location, usually UTC. With
  `Settings.UseTZ` it now shows the time in the current time zone: the one
  that `timezone.Activate` sets on the context of the request, or else
  `Settings.TimeZone`. The `timezone` package ports
  `django.utils.timezone`. The tags `{% localtime %}`, `{% timezone %}` and
  `{% get_current_timezone %}`, the filters `localtime`, `utc` and
  `timezone`, and `templates.TimeZoneProcessor` port Django's `tz` library.
- Queries read a datetime in UTC. With `Settings.UseTZ` the date and time
  lookups, `Extract`, `Trunc`, `Dates`, `DateTimes` and the `unique_for_date`
  checks now read it in the current time zone of the context. A date filter
  with a datetime and an `auto_now` date use `Settings.TimeZone`. A time
  argument of `orm.Raw` outside UTC matched no row on SQLite; it is now
  converted like a field value.
- A form read a date and time without an offset in UTC. With
  `Settings.UseTZ`, `DateTimeField` and `SplitDateTimeField` now read it in
  the current time zone of the context of the form (`Form.SetContext`), show
  a time in that zone, and reject a clock time that a change to daylight
  saving time skips or repeats.
- The admin showed and filtered a datetime in UTC. With `Settings.UseTZ`
  the changelist, the change form, read-only fields, the date hierarchy and
  the date filter now use the current time zone of the request.
- The serializers wrote every datetime in UTC, and a fixture or a query
  read a datetime without an offset in UTC. The serializers now keep the
  offset of a datetime, such as `+07:00`. With `Settings.UseTZ` a datetime
  without an offset now reads in `Settings.TimeZone`, as Django makes a
  naive datetime aware in the default time zone.
- Flat pages in the admin: `flatpages.Admin` and `flatpages.NewForm` reject
  a URL without its slashes or with the URL of another page of the same
  site. `flatpages.Sitemap` lists the public pages of a site, and the
  `{% get_flatpages %}` tag of `flatpages.Library` lists the pages of the
  current site in a template.
- Multiple databases: a `--database` option that named another database
  still ran the command on the default database. The application now opens
  every alias of `Settings.Databases` (`Application.Database`), and
  `migrate`, `showmigrations`, `sqlmigrate`, `createsuperuser`,
  `changepassword`, `flush`, `loaddata`, `dumpdata` and
  `remove_stale_contenttypes` use the database of `--database`. An atomic
  block on one database no longer holds the queries of another, and
  `orm.WithAlias` names the alias of a handle.
- Database routers: `Settings.DatabaseRouters` takes routers with the
  `AllowMigrate` method of `orm.MigrateRouter`, Django's `allow_migrate`.
  `migrate` and `sqlmigrate` skip the operations of a model that the routers
  keep off a database, `RunSQL` and `RunGo` take `Hints` for the routers,
  and the content types, permissions and default site are created only on a
  database that holds their tables. `loaddata`, `dumpdata`, `flush` and
  `remove_stale_contenttypes` skip the models that the routers keep off
  their database, and `makemigrations` checks the migration history of
  every database the routers use.
- Database routers: the `DBForRead` and `DBForWrite` methods of a router
  had no effect on queries. With `Settings.DatabaseRouters`,
  `Application.DB` now reads from the database that `DBForRead` names and
  writes to the one that `DBForWrite` names. `orm.DB.Routing` makes such a
  handle, `Application.Database` and `orm.DB.Using` return handles that do
  not route, and `QuerySet.DB` is Django's `QuerySet.db`. A router that
  names an unknown alias fails the query with
  `orm.ConnectionDoesNotExistError`.
- `Application.ExecuteContext`: a command such as `loaddata`, run from code
  inside a transaction, started a transaction of its own, so a rollback of
  the caller kept the loaded fixtures, and on SQLite the command waited for
  the lock of the caller. `ExecuteContext(ctx, args)` runs the command in
  the transaction of `ctx`, as Django's `call_command` runs in the atomic
  block around it.
- `QuerySet.Earliest` and `Latest` with `Meta.GetLatestBy`, Django's
  `earliest()`, `latest()` and `get_latest_by`. A proxy or a child model
  takes the `GetLatestBy` of its parent.
- `orm.GetNextBy` and `orm.GetPreviousBy`, Django's `get_next_by_FOO()` and
  `get_previous_by_FOO()` for a date or datetime field.
- `First` and `Last` on `Values` and `ValuesList` querysets. On an unordered
  queryset that groups for an aggregate they return an error, as Django's
  `first()` and `last()` raise one.
- `QuerySet.Alias`, Django's `alias()`: a named expression that `Filter`,
  `Exclude`, `OrderBy`, `Update`, `Dates`, `DateTimes` and later
  annotations read, but that the rows do not select. `Values` and
  `Aggregate` refuse an alias, as Django does.
- `Dates`, `DateTimes`, `Values` and `ValuesList` read an annotation
  followed by transforms, such as `"pubdate_alias__year"`.
- Annotation names with control characters are refused, as Django's
  `check_alias` refuses them.
- `orm.FilteredRelation`, Django's `FilteredRelation`: `Annotate` and
  `Alias` give a name to a relation whose join holds a condition in its ON
  clause, such as the books of an author with a given title. `Filter`,
  `Exclude`, `OrderBy`, `Values` and expressions follow the relation by
  that name. `SelectRelated` loads the related object of the name into
  `orm.RelCache`, where `orm.PrefetchedOne` reads it, and `Defer` defers
  its fields. `Only` and `PrefetchRelated` refuse the name, as Django does.
- `Union`, `UnionAll`, `Intersection` and `Difference` on `QuerySet`,
  `Values` and `ValuesList` querysets, Django's `union()`,
  `intersection()` and `difference()`: the rows of several querysets, of
  one model or of several, combined with UNION, INTERSECT or EXCEPT.
  `OrderBy`, `Limit`, `Offset`, `Values`, `ValuesList`, `Count`,
  `Exists`, `Get` and `First` work on the result, and it can be a
  subquery. `Filter`, `Annotate` and the other builders that would change
  the combined querysets return an error, as in Django.
- The `in` lookup takes an expression, such as `OuterRef("pk")`, as the
  single value of its list.
- `Distinct` takes field names on PostgreSQL, Django's `distinct(*fields)`:
  the queryset keeps one row for each value of the fields (SELECT DISTINCT
  ON), and its `OrderBy` decides which row. A field can span relations and
  end in transforms, or name an annotation. `Get` and a subquery keep the
  ordering that decides the row. `Aggregate`, `Delete` and an aggregate
  annotation return an error with field names, as in Django. On SQLite,
  `Distinct` with field names returns an error.
- Fields can have a database default, Django's `db_default`: a literal in
  the `db_default=` tag, or an expression without field references in
  `orm.Meta.DBDefault`, such as `Now()` or `Pi().Add(4.5)`. `CreateTables`
  writes it into the column. A new object whose field holds its zero value
  and has no `default=` leaves the column to the database, and `Create`,
  `Save` and `BulkCreate` read the value back into the field.
  `FullClean`, `ValidateUnique` and the constraints check the database
  default in place of the zero value. `makemigrations` records it as
  `FieldState.DBDefault`. Adding a NOT NULL field with a database default
  asks for no one-off default: the existing rows get the database default,
  also when the field has a `default=`. `AlterField` sets or drops the
  column default and fills the NULL rows with it when a field becomes
  NOT NULL. `checks` reports `fields.E012` for a database default that
  reads a field, such as `F("name")`, and for an aggregate.
- Lookup expressions, Django's lookup classes as expressions: `Exact`,
  `IExact`, `GreaterThan`, `GreaterThanOrEqual`, `LessThan`,
  `LessThanOrEqual`, `In`, `Contains`, `IContains`, `StartsWith`,
  `IStartsWith`, `EndsWith`, `IEndsWith`, `Range`, `IsNull`, `Regex`,
  `IRegex`, `HasKey`, `HasKeys`, `HasAnyKeys` and `ContainedBy`. Each takes
  a field name or an expression on the left and a value or an expression on
  the right, such as `orm.GreaterThan(orm.F("year"), 1900)`. A lookup
  expression is a condition of `Filter`, `Exclude`, `Q`, `When` and
  `FilteredRelation`, and a boolean value of `Annotate`, `OrderBy`, the
  functions and a database default. A `Cond` is a boolean value too:
  `Annotate("recent", orm.Q("year__gte", 2000))`. A migration writes both
  as Go code.
- `ExpressionWrapper` of a `Value` with `orm.KindJSON` binds the value as
  its JSON text, Django's `Value(v, output_field=JSONField())`.
- `SelectForUpdate` takes the lock options of Django's `select_for_update`:
  `orm.NoWait()` fails at once on a locked row, `orm.SkipLocked()` leaves
  locked rows out, `orm.NoKey()` takes `FOR NO KEY UPDATE`, and
  `orm.LockOf("self", "author")` locks only the rows of the named tables,
  the query's own, those of `SelectRelated` relations and those of parent
  links. A name that the query does not follow returns a field error that
  lists the choices. In the value of an `in` lookup, a subquery with
  `SelectForUpdate` keeps its ordering, which sets the lock order.
- Queries can call an SQL function that has no constructor, and use SQL
  text as an expression. `orm.Func("COALESCE", "motto", orm.Value("No
  Tag"))` is Django's `Func`. `.Output(kind)` sets the kind of the value,
  and `.SetReturning()` marks a function that returns a set of rows, such
  as `jsonb_path_query`, so that `Count` counts those rows. `orm.RawSQL("num
  > ?", 3)` is Django's `RawSQL`, with `?` parameters, in `Annotate`,
  `Filter`, `OrderBy`, the functions and a database default. A column of a
  multi-table parent in the SQL joins that parent's table. A text value is
  bound without a type, so PostgreSQL reads it as the type the function
  takes. An integer of unknown type, such as the value of `RawSQL("1")`, is
  read as an `int64` on PostgreSQL too.
- `orm.ExpressionWrapper` takes a condition, as Django's does:
  `orm.ExpressionWrapper(orm.Q("age__lt", 40), orm.Field{Kind:
  orm.KindBool})` is true where the condition holds, in `Annotate` and
  `Filter`. Grouped by its value, it gives one group per value of the
  condition, not one per value of the column.
- A `CheckConstraint` takes a condition with `RawSQL`, such as
  `orm.Q(orm.RawSQL("price < ?", 1000).Output(orm.KindBool))`, also inside
  an `ExpressionWrapper`. The database enforces it. `FullClean` does not
  check it, as in Django, and the model checks warn about it
  (`models.W045`). `CheckConstraint.ContainsRawSQL` reports such a
  condition.
- `Cond.Xor` combines conditions by exclusive or, as Django's `Q(a=1) ^
  Q(b=2)`: `orm.Q("a", 1).Xor(orm.Q("b", 2))` holds where an odd number of
  them hold, in `Filter`, `Exclude` and check constraints. Neither backend has
  a logical XOR, so it is written as Django writes it for such a database.
- `QuerySet.And`, `Or` and `Xor` combine two querysets of a model, as
  Django's `qs1 & qs2`, `qs1 | qs2` and `qs1 ^ qs2`. `Or` and `Xor` reuse each
  join of the left queryset to a multi-valued relation once, so that one
  related row can meet the conditions of both sides; `And` joins the relation
  again for the right side, as a further `Filter` call does. The result has
  the ordering of the right queryset, or of the left one when the right has
  none. A `None` side gives the other side under `Or` and `Xor`, and no rows
  under `And`. Under `Or` and `Xor` a sliced side takes part through a
  `pk__in` subquery. A sliced side under `And`, querysets of different models
  or databases, `Distinct` on one side only, different `Distinct` fields and a
  side of `Union`, `Intersection` or `Difference` are errors.
- Custom lookups: `orm.RegisterLookup(orm.KindInt, "div3", fn)` adds a
  lookup, as Django's `register_lookup` of a `Lookup` class, so that
  `Filter("age__div3", 1)` works. `fn` gets the field, or the value of the
  transforms before the lookup, and the value of the filter as expressions,
  and returns the condition, such as `orm.Exact(orm.Mod(lhs, 3), rhs)`. The
  lookup applies to fields, annotations and transform results of that kind,
  and takes the place of a built-in lookup or a transform of the same name.
  Relations keep their own lookups. A value binds as a value of the field, a
  queryset becomes a subquery, and `nil` becomes `isnull` for `exact` and
  `iexact` and is an error for any other lookup. The returned function
  removes the lookup again.
- `orm.RegisterBilateralTransform` adds a transform that applies to the value
  of the lookup too, as a Django transform with `bilateral = True`: after
  `orm.RegisterBilateralTransform(orm.KindChar, "upper", orm.Upper)`,
  `Filter("name__upper", "doe")` matches "Doe". It applies to each value of an
  `in` or `range` lookup. A queryset value is an error, as in Django.
- Lookups and transforms registered for `KindChar` did not apply to a
  `Subquery` annotation that selects a `CharField`, such as
  `orm.Subquery(qs.Values("name"))`, and errors called the annotation a
  `TextField`. The annotation now has the kind of the field it selects.
- `Expr.Slice`, `SliceFrom` and `Index` take characters of a text value, as
  Django's `F("name")[2:7]`, `F("name")[8:]` and `F("name")[0]` do:
  `orm.F("name").Slice(2, 7)` is `Substr("name", 3, 5)`. They apply to any
  text expression, `OuterRef` included, in `Annotate`, `Filter` and
  `Update`. A negative index, a stop below the start and a value that is not
  text are errors.
- `orm.CountDeleted(&counts)` makes `Delete` report the number of deleted
  rows of each model, keyed by the label of the model, such as
  `"app.Model"`, as the dictionary that Django's `delete()` returns.
- `orm.IntegerFieldRange(d, f)` returns the range of the column in which a
  dialect stores an integer field, Django's
  `connection.ops.integer_field_range`, through the optional
  `IntegerRangeDialect` interface.
- `MinValueValidator` and `MaxValueValidator` take a function without
  arguments as the limit, such as `time.Now`, and call it on each
  validation, as Django's callable `limit_value`.
- `forms.ModelFormOwnFields(m, opts...)` returns the fields whose form field
  the model form options build themselves: the fields of `WithFormField`
  and `WithQuerySet`.

- `orm.Index` takes Django's index options: `Expressions` indexes
  functions of columns, such as `orm.Lower("headline")`; `Condition` makes
  a partial index; `Include` adds the columns of a covering index, which
  PostgreSQL writes in `INCLUDE` and SQLite leaves out; and `OpClasses`
  sets the PostgreSQL operator class of each field, such as
  `varchar_pattern_ops`. An index with one of them needs a `Name`, and the
  options are checked with Django's messages. `"%(app_label)s"` and
  `"%(class)s"` in the name of an index are replaced by the app label and
  the model name, so an abstract base can name its indexes. Migrations
  write, compare and apply the new options.
- `orm.IndexSQL(d, m, idx)` returns the `CREATE INDEX` statement of an
  index, Django's `Index.create_sql`, and `orm.CondSource` the Go source of
  a condition. `Features.CoveringIndexes` and `Features.IndexOpClasses`
  report whether a dialect writes included columns and operator classes.
- `check` reports an index name that starts with an underscore or a digit
  (`models.E033`) or is longer than 30 characters (`models.E034`). With
  `--database` naming a SQLite database, it warns about an index with
  `Include` columns, which SQLite leaves out (`models.W040`).
- With `--database` naming a SQLite database, `check` warns about a
  `UniqueConstraint` with `NullsNotDistinct`, which SQLite does not create
  (`models.W047`).
- A key of `Meta.Ordering` that names no field, related field or lookup,
  such as `"parent__missing"` or a many-to-many field, failed only when a
  query ran. `check` now reports it (`models.E015`), and
  `Model.InvalidOrdering` returns such keys.
- A field name longer than 63 characters gave a column that PostgreSQL
  truncates without notice. With `--database` naming a PostgreSQL database,
  `check` now reports such a derived column of a model (`models.E018`) and
  of the through model of a many-to-many field (`models.E019`); a
  `column=` tag silences it. `Field.HasDBColumn` reports whether a
  `column=` tag set the column.
- A field of a child model whose name is the query name of a reverse
  relation of a parent, such as a field `child` on the model `Child`
  whose parent link gives the parent the relation `child`, made lookups on
  the child ambiguous without a warning. `check` now reports it
  (`models.E006`).
- `check` reports a field named `id` that is not the primary key
  (`models.E004`), and two many-to-many fields of a model with one target,
  one `through=` model and the same `through_fields=` (`models.E003`).
- Models over tables that the database owns, such as views or tables of
  another application: `orm.Meta.Unmanaged`, Django's `managed=False`,
  keeps migrations, the test databases and `flush` away from the table of
  the model. Migrations record the model for the relations of other
  models, but create, change and drop no table for it. The join table of
  a many-to-many field between two unmanaged models is left alone too.
  When a model changes between managed and unmanaged, `makemigrations`
  writes the new operation `migrations.AlterModelOptions`, which changes
  no table.
- `check` reports two managed models on one table (`models.E028`) and a
  many-to-many join table whose name is the table of a model or of
  another join table (`fields.E340`). With `DatabaseRouters` set, both
  are warnings (`models.W035`, `fields.W344`).
- Models and fields can carry database comments, Django's
  `db_table_comment` and `db_comment`: `Meta.TableComment` and the field
  tag `db_comment=`. On PostgreSQL, the table creation and the migrations
  store them with `COMMENT ON`. `makemigrations` writes a changed table
  comment as the new operation `migrations.AlterModelTableComment` and a
  changed column comment as `AlterField`. SQLite has no comments, so
  `check` warns about them there (`models.W046`, `fields.W163`), and a
  changed comment alone does not rebuild a SQLite table.
- `djangotest.AssertTableComment`, `AssertTableCommentNotExists` and
  `AssertColumnComment` check the comments of a table and its columns.
- Two relations to the same model with the same default reverse accessor,
  such as two foreign keys to `Country`, used to register without a
  complaint, and the shared reverse name then resolved to neither relation.
  `check` now reports a reverse accessor or reverse query name that clashes
  with a field of the target model (`fields.E302`, `fields.E303`) or with
  the reverse accessor of another relation (`fields.E304`, `fields.E305`).
  Add or change `related_name` on one of the relations to fix it.
- `check` reports a `related_name` that is not an identifier and does not
  end with `+` (`fields.E306`), and a reverse query name that ends with an
  underscore or contains `__` (`fields.E308`, `fields.E309`): a filter
  cannot reach the relation through such a name. It also warns about a
  `related_name` on a symmetrical many-to-many field to the model itself,
  which has no reverse accessor (`fields.W345`).
- `check` reports more field mistakes, as Django does: `max_length` on an
  integer field, which has no effect (`fields.W122`); `blank` on an IP
  address field that is not nullable, whose blank values the database
  stores as NULL (`fields.E150`); a date, time or datetime default within
  ten seconds of now, which was likely meant to be the current time and
  belongs in `Meta.DefaultFunc` (`fields.W161`); a named group of choices
  that holds another group (`fields.E005`); and an auto field that is not
  the primary key (`fields.E100`).
- A char or text field takes a database collation with the tag
  `db_collation=`, as Django's `db_collation` does. Migrations create the
  column with it and alter it when it changes, and the columns of foreign
  keys and auto-created many-to-many tables follow the collation of the key
  they refer to. Run `makemigrations` after adding the tag.
- A model takes fields whose values the database computes, Django's
  `GeneratedField`. Tag the field `generated=stored` or `generated=virtual`
  (Django's `db_persist`) and give its expression in `orm.Meta.Generated`,
  such as `orm.F("a").Add(orm.F("b"))`. Create, BulkCreate and Save read
  the computed value back into the field; Save reads it only when a field
  that the expression reads changes. Update and FullClean skip the field,
  and constraint validation computes it from the expression, also for a
  `UniqueConstraint` whose `Fields` name the field. The admin shows the
  empty value for the field of an object that is not saved yet. PostgreSQL
  supports only `generated=stored`. A default, a database default or
  `editable=true` on such a field is refused with Django's message. The
  `check` command reports a `generated=virtual` field on a PostgreSQL
  database (fields.E221) and the problems of its column options in one
  error (fields.E223) and one warning (fields.W224). Run `makemigrations`
  after adding such a field: migrations create, add and remove generated
  columns, remove a generated field before the fields it reads, and add it
  after them. An AlterField that changes the expression or the persistence
  of a generated field fails with Django's message; remove the field and
  add it again instead.
- ORM: `QuerySet.BulkUpdate(ctx, objs, fields, opts...)` writes the named
  fields of many objects with one UPDATE per batch, Django's
  `bulk_update()`, and returns the number of rows it matched. `BatchSize`
  caps the objects of one statement, and several statements run in one
  transaction. Like `Update`, it fires no save signal and stamps no
  `auto_now` field. An object without a primary key, a primary key field, a
  field that is not concrete and a relation field that holds an unsaved
  object are errors with Django's messages.
- `check` reports an index name or a constraint name that several models
  use (`models.E030`, `models.E032`), as Django does. Two models of one
  database cannot hold indexes or constraints of the same name. A model that
  uses one name twice is still refused when it registers, now with the text
  of Django's `models.E029` for an index.
- ORM: an expression of an index or a unique constraint can be descending,
  with `orm.OrderBy`, Django's `OrderBy`:
  `Expressions: []orm.Expr{orm.OrderBy(orm.Lower("name").Desc())}` creates
  the index on `(LOWER("name")) DESC`, and `NullsFirst` and `NullsLast` add
  `NULLS FIRST` and `NULLS LAST`. A `Collate` around an index expression now
  comes after its parentheses, as in Django, so `orm.Collate("title", "C")`
  indexes the column `"title" COLLATE "C"`. An `OrderBy` or a `Collate` that
  is not the outermost expression, or that occurs twice, fails with Django's
  message. `UniqueConstraint.Validate` ignores the order, and the migration
  writer writes `orm.OrderBy(...)`. `QuerySet.OrderBy`, `Meta.OrderingExprs`
  and the admin ordering take an `OrderBy` too; elsewhere, such as in
  `Annotate`, it fails with an error. A function takes an `OrderExpr`
  argument as its `OrderBy`, such as `orm.Collate(orm.F("name").Desc(), "C")`.
  `djangotest.AssertIndexOrder` and `djangotest.IndexColumns` read the order
  and the columns of an index, Django's `assertIndexOrder` and
  `get_constraints`.
- ORM: a unique constraint can be deferred, cover extra columns and use
  operator classes, as Django's `UniqueConstraint` options `deferrable`,
  `include` and `opclasses`. `orm.UniqueConstraint` has the fields
  `Deferrable` (`orm.DeferrableDeferred` or `orm.DeferrableImmediate`),
  `Include` and `OpClasses`. On PostgreSQL a deferrable constraint is
  created as `UNIQUE (...) DEFERRABLE INITIALLY DEFERRED` or
  `INITIALLY IMMEDIATE`, so `SET CONSTRAINTS` controls when it is checked,
  `Include` adds `INCLUDE (...)` to the unique index and `OpClasses` names
  the operator class of each column. SQLite supports neither deferrable nor
  covering unique constraints: such a constraint is not created there, as in
  Django, and the system checks report `models.W038` and `models.W039`. An
  `Include` entry that names a missing, many-to-many or inherited field
  fails the checks with `models.E012`, `models.E013` or `models.E016`. Option
  combinations that Django refuses, such as `Deferrable` with a condition,
  fail with Django's message when the model registers. The migration writer
  writes the three options.
- ORM: `QuerySet.Contains(ctx, obj)` reports whether the queryset holds a
  saved instance, Django's `QuerySet.contains()`. It runs one EXISTS query,
  none for an instance of another concrete model, and reads the loaded rows
  of a relation that `PrefetchRelated` filled. A proxy and its concrete
  model hold the same rows. An unsaved instance or a value that is not a
  model instance fails with Django's message.
- ORM: `Explain(ctx, format, options)` on a `QuerySet`, `ValuesQuerySet` and
  `ValuesListQuerySet` returns the query plan of the database, Django's
  `QuerySet.explain()`. PostgreSQL takes the formats JSON, TEXT, XML and
  YAML and the options of its `EXPLAIN`, such as `{"analyze": true}`;
  SQLite runs `EXPLAIN QUERY PLAN` and takes neither. An unknown format or
  option, or an option name that is not a word, fails with Django's message.
- ORM: `Iterator(ctx, chunkSize)` on a `QuerySet`, `ValuesQuerySet` and
  `ValuesListQuerySet` returns the rows one at a time as an `iter.Seq2`,
  Django's `QuerySet.iterator()`. On PostgreSQL the rows come from a
  server-side cursor, `chunkSize` rows at a time (2000 when it is zero), so a
  large result is never held in memory as a whole, and the loop body can run
  queries of its own, also in the same transaction. SQLite has no
  server-side cursors: there every row is read before the first one is
  returned. With `PrefetchRelated` the related objects are loaded for each
  chunk, and `chunkSize` must be given.
- A filter value can be an iterator, an `iter.Seq` such as
  `slices.Values(ids)`, as Django takes a generator:
  `Filter("pk__in", seq)`. The values are read once, when the filter is
  built.
- ORM: `Get(ctx, args...)` on a `ValuesQuerySet` and a `ValuesListQuerySet`
  returns the one matching row as a map or a list, Django's `get()` after
  `values()` and `values_list()`. No row and more than one row fail as
  `QuerySet.Get` does.
- Models: the `orm` tag of an embedded parent model names an explicit parent
  link, Django's `OneToOneField(..., parent_link=True)`. An embedded `Place`
  with the tag `orm:"parent_link=parent"` names the link field `parent` with
  the column `parent_id`, in place of `place_ptr`. `related_name=` and
  `related_query_name=` in the same tag name the reverse accessor on the
  parent.
- ORM: `QuerySet.Raw(query, args...)` runs a raw query for the model of the
  queryset and keeps its `PrefetchRelated` lookups, Django's `raw()` after
  `prefetch_related()`.
- Prefetch: the queryset of a `Prefetch` on a foreign key or one-to-one field
  can load a multi-table child of the target model, such as
  `Prefetch{Lookup: "author", QuerySet: orm.Query[AuthorWithAge](db)}` on
  books. `PrefetchRelated` of the parent link of a child, such as `"author"`
  on `AuthorWithAge`, runs no query: the child already holds its parent.
- Prefetch: the queryset of a `Prefetch` on a reverse foreign key or a
  many-to-many relation can be sliced, and the slice applies to the rows of
  each parent, as in Django:
  `Prefetch{Lookup: "authors", QuerySet: authors.Offset(1).Limit(2), ToAttr: "authors_sliced"}`.
  Before, `PrefetchRelated` failed with "does not support sliced querysets".
  The query numbers the rows of each parent with `ROW_NUMBER()` in the
  ordering of the queryset. A sliced queryset on any other relation fails
  with Django's "cannot filter a query once a slice has been taken".
- Migrations: `AlterField` can change the primary key on PostgreSQL, as in
  Django. Before, it failed with "changing the primary key of a model is
  not supported on PostgreSQL". A field can become the primary key or stop
  being it, and an integer key can become an auto key or the reverse. The
  next insert after the change to an auto key gets the largest existing key
  plus one.
- `orm.SplitIdentifier` and `orm.StripQuotes`, Django's `split_identifier`
  and `strip_quotes`, split a qualified table name such as
  `"schema"."table"` and remove the quotes of a quoted one.
- On PostgreSQL, a `varchar` or `text` column with `db_index`, `unique`, a
  primary key or a foreign key now also gets an index with the
  `varchar_pattern_ops` or `text_pattern_ops` operator class, named
  `<table>_<column>_<hash>_like`, as in Django. `startswith` lookups on
  such a column can use it. `CreateTable` and migrations create it, and
  migrations drop, rename and recreate it with the column. A table created
  before the upgrade gets it when a migration changes the index,
  uniqueness, type or name of the column. A column with a nondeterministic
  collation gets none. `orm.PatternOps`, `orm.LikeIndexName` and
  `orm.DeterministicCollation` expose the rules.
- `djangotest.AssertIn`, Django's `assertIn` on a list, and
  `djangotest.ConstraintsForColumn` and `djangotest.ConstraintOpclasses`,
  Django's `get_constraints_for_column` and `get_constraint_opclasses`.
- `djangotest.TableColumns` returns the sorted column names of a table.
- `djangotest.Constraints` returns the constraints and the indexes of a
  table by name as `djangotest.ConstraintInfo` values, Django's
  `get_constraints`. On SQLite it names the constraints without a name as
  Django does.
- `ValuesQuerySet.ValuesList`, `ValuesListQuerySet.Values` and
  `ValuesListQuerySet.ValuesList`, Django's `values_list()` after `values()`
  and the reverse.
- `orm.Features.GroupBySelectedPKs`, Django's
  `allows_group_by_selected_pks`, set on PostgreSQL.
- `orm.ForceInsert`, `orm.AllParents` and `orm.ForceUpdate` save options,
  Django's `save(force_insert=...)` and `save(force_update=True)`.
  `ForceInsert(Parent{})` also inserts the rows of the named ancestors under
  multi-table inheritance without an UPDATE first. Combining an insert with
  `ForceUpdate` or `UpdateFields` is an error, as in Django.
- `orm.Meta.SelectOnSave`, Django's `select_on_save`: `Save` checks with a
  SELECT that the row exists before the UPDATE, for tables whose UPDATE does
  not report the rows it matched.
- `orm.ErrNotUpdated`, Django's `NotUpdated`: the error of `Save` with
  `ForceUpdate` or `UpdateFields` that matches no row wraps it.
- `orm.Assign(key, expr)`, a save option that writes an expression to a
  field, as Django saves an expression assigned to a model attribute, such as
  `Save(ctx, &article, orm.Assign("pub_date", orm.Now()))`. The INSERT or
  UPDATE returns the stored value into the struct. An insert refuses `F()`,
  as in Django. `QuerySet.Create` takes save options too, for `Assign` and
  `ForceInsert`.
- `orm.InBulkBy(ctx, qs, field, values)`, Django's `in_bulk(field_name=...)`:
  maps the rows of a queryset by a unique field other than the primary key,
  such as a slug. The field must be unique on its own: a unique field, the
  only field of an unconditional unique constraint, or the only field of
  `Distinct(fields...)`.
- `orm.UpdateConflicts(uniqueFields, updateFields...)`, Django's
  `bulk_create(update_conflicts=True, unique_fields=..., update_fields=...)`:
  `BulkCreate` updates the existing row when an object conflicts with it on
  the unique fields (an upsert, `ON CONFLICT ... DO UPDATE`), and writes back
  the primary keys of the inserted and the updated rows. The option checks
  match Django's: a primary key or a many-to-many field in the update fields
  is an error, and so is combining it with `IgnoreConflicts`.
- `orm.AssignTo(obj, key, expr)`, a bulk option that writes an expression to
  a field of one object, as Django's `bulk_create` and `bulk_update` write an
  expression assigned to a model attribute, such as
  `BulkUpdate(ctx, objs, []string{"views"}, orm.AssignTo(objs[0], "views", orm.F("views").Add(1)))`.
  `BulkCreate` returns the stored value into the struct and refuses `F()`.
- `Meta.OrderWithRespectTo` with the field type `orm.OrderWrt`, Django's
  `order_with_respect_to`: the rows that share the value of a field, usually
  a foreign key, keep an order of their own in the `_order` column. A save
  that inserts a row puts it last, `BulkCreate` numbers the objects whose
  order is zero, and the queries of the model order by `_order`.
  `orm.GetOrder` and `orm.SetOrder` read and set the order of the rows of an
  owner (Django's `get_<model>_order` and `set_<model>_order`), and
  `orm.GetNextInOrder` and `orm.GetPreviousInOrder` return the neighbors of
  a row. The checks report a Meta that sets an ordering as well
  (`models.E021`). `makemigrations` writes the new
  `migrations.AlterOrderWithRespectTo` operation when a model sets, changes
  or unsets the option: setting it adds the `_order` column with 0 for the
  existing rows, and unsetting it drops the column. `CreateModel` records the
  option, and the optimizer folds the operation into `CreateModel` as Django
  does. The option can also name a `contenttypes.GenericForeignKey`, so the
  rows that refer to the same object keep their order.
- `orm.SavedFields(ctx)` returns, inside a `PreSave` or `PostSave` handler,
  the fields that the save is restricted to, Django's `update_fields`
  argument of `pre_save` and `post_save`.
- A UUID field takes an integer from 0 to 2**128-1, of a Go integer type or
  a `*big.Int`, in filters and in `Field.ToPython`, as Django's
  `uuid.UUID(int=...)`.
- An `orm.FK` or `orm.AnyFK` with the tag `pk` is the primary key of its
  model, as Django's `ForeignKey(primary_key=True)`. `Resolve` refuses
  relation primary keys that refer to each other in a cycle.
- The model check `fields.W342` warns about a foreign key with `unique` or
  `pk`, which is a one-to-one field.
- The form field option `forms.ShowHiddenInitial(true)` renders a hidden
  input `initial-<name>` with the initial value after the widget, and
  `ChangedData` compares the submitted data with that input, as Django's
  `show_hidden_initial=True`. Model forms set it for a field whose default
  is `Meta.DefaultFunc` or `orm.DefaultUUID4`, as Django does for a callable
  default: an extra formset form whose default changes between requests no
  longer counts as changed.
- `ModelMultipleChoiceField.ToGo` returns the selected rows of a list of
  keys with one query, Django's `to_python`.
- The model form option `forms.WithChoicesFieldClass` builds the form field
  of a model field with choices with another constructor, such as
  `forms.NewTypedMultipleChoiceField`, Django's
  `Field.formfield(choices_form_class=)`.
- Forms: `SelectDateWidget` renders a date as three selects for the month,
  the day and the year. `DateFormat` sets their order and `InputFormat` the
  format of the submitted date, in place of a locale. `ComboField` cleans a
  value with each of its fields in turn. `ColorInput`, `SearchInput` and
  `TelInput` render the input types color, search and tel.
- ORM: the tag `max_length=none` gives a string field no length limit, a
  `VARCHAR` column, Django's `CharField()` on PostgreSQL and SQLite. The
  check `fields.E120` no longer applies.
- ORM: `Model.GetFields` and `Model.GetField`, Django's `_meta.get_fields()`
  and `get_field()`, list the fields, reverse relations and private fields of
  a model, with `IncludeParents` and `IncludeHidden`. `MetaField.Flags`
  returns Django's field attribute flags, such as `Concrete` and `ManyToOne`.
- ORM: `Enum` ports `TextChoices` and `IntegerChoices`: names and labels for
  the constants of a named type, and `Choices` for `Meta.Choices`.
  `WithEmpty` adds the `__empty__` choice.
- `signing` ports `django.core.signing`: `Signer`, `TimestampSigner`, `Dumps`
  and `Loads`, and signed cookies. A value that Django signs with the same key
  passes `Unsign`.
- ORM: a model field can have a custom value type, Django's field subclass: a
  type with `Scan` and `Value` and a `type=` tag that names its base field,
  such as `type=char;max_length=10`. `PreSave` is Django's `pre_save`, and
  `type=auto` makes a custom auto primary key. See `orm.CustomValue`.
- Forms: a model form edits a field of a custom value type as its base field.
  `forms.FormFielder` on the type replaces the form field, or leaves the
  field out of the form, as Django's `formfield` of a field subclass.
- ORM: the tag `db_type=` gives a column its own type, such as
  `db_type=citext`, as Django's `db_type` of a field subclass. A foreign key
  takes the type, and migrations create, alter and write it.
- Forms: the JSON form field of a model field whose Go type is not
  `json.RawMessage` or an interface decodes into that type.
  `orm.Field.GoType` returns the Go type of a field.
- The setting `AbsoluteURLOverrides` (ABSOLUTE_URL_OVERRIDES) gives a model
  a URL, or replaces its `GetAbsoluteURL`, by its lowercase label, such as
  `auth.user`. Redirects, the edit views, the admin "View on site" link,
  sitemaps, feeds and `{{ obj.get_absolute_url }}` use it. `orm.AbsoluteURL`
  returns the URL of an instance.
- ORM: `Meta.DefaultRelatedName` (Django's `default_related_name`) names the
  reverse relations of a model's relations that have no `related_name` tag.
- The `tasks` package runs background tasks (Django 6.0's `django.tasks`):
  `tasks.New` makes a task of a top-level function, `Enqueue` queues it and
  returns its `Result`, and the setting `Tasks` (TASKS) configures backends
  by alias. The immediate backend, the default, runs a task in `Enqueue`;
  the dummy backend keeps the results for tests. Task signals and logging,
  `Using`, `GetResult` and `RegisterBackend` for backends of your own are
  included.
- `migrate --run-syncdb` creates the tables of apps without migrations, as
  Django's does. `DB.TableNames` lists the tables of a database.
  `DB.CreateTables` creates only the tables of the models it is given; the
  tables they refer to must exist.
- `migrate --check` and `migrate --fake-initial` work as in Django.
  `Migration.NotInitial` is Django's `initial = False`.
- The `optimizemigration` command optimizes the operations of a migration.
  Given an app name, the migration commands suggest its label.
- The `sqlflush`, `sqlsequencereset` and `diffsettings` commands, with
  `DB.SQLFlush`, `DB.SequenceResetSQL`, `Settings.Values` and
  `Settings.Namespace`. `flush` skips the tables that do not exist.
- The database introspection API: `DB.TableList`, `DB.TableDescription`,
  `DB.FieldType`, `DB.Relations`, `DB.PrimaryKeyColumns`, `DB.Sequences`,
  `DB.SequenceList` and `DB.Constraints`.
- The `inspectdb` command prints Go models with orm tags for the tables of a
  database, with `--include-views`, `--include-partitions` and `--package`.
- The `httpcache` package: the Cache-Control, Vary and ETag helpers of
  `django.utils.cache`, HTTP dates and ETags, the `Condition`, `ETag`,
  `LastModified`, `NeverCache`, `CacheControl`, `VaryOnHeaders` and
  `VaryOnCookie` decorators, and the `ConditionalGet` middleware.
- `middleware.IsSameDomain`, Django's `is_same_domain`. The CSRF checks use it.
- `views.FileResponse` and `views.FileResponder` serve a file with
  Content-Length, Content-Type and Content-Disposition from the file, as
  Django's `FileResponse`. `views.ContentDispositionHeader` builds that header.
- `admin.Unregister`, `admin.IsRegistered` and `admin.GetModelAdmin`, Django's
  `AdminSite.unregister`, `is_registered` and `get_model_admin`.
- `ModelAdmin.GetURLs` adds, changes or removes the routes of the pages of a
  model, Django's `get_urls`. `ModelAdmin.PostURLContinue`,
  `ResponsePostSaveAdd` and `ResponsePostSaveChange` change where the add and
  change pages go after a save, Django's `post_url_continue`,
  `response_post_save_add` and `response_post_save_change`.
- The add page of the admin takes initial values from the query string, as in
  Django. `ModelAdmin.GetChangeformInitialData` replaces them, Django's
  `get_changeform_initial_data`.
- `middleware.FullPath` and `middleware.BuildAbsoluteURI`, Django's
  `HttpRequest.get_full_path` and `build_absolute_uri`.
- `Application.PreMigrate` and `Application.PostMigrate`, Django's pre_migrate
  and post_migrate signals, which `migrate` and `flush` send with a
  `MigrateEvent`.
- `migrate -v`/`--verbosity`, as in Django.
- `views.WithJSONIndent`, the indent of Django's JsonResponse
  `json_dumps_params`.
- `Migration.NonAtomic` runs a migration outside a transaction, Django's
  `atomic = False`, for statements such as `CREATE INDEX CONCURRENTLY`.
  `RunGo.Atomic` runs its functions in a transaction of their own inside such a
  migration. `sqlmigrate` prints no `BEGIN`/`COMMIT` for a non-atomic
  migration, and the writer keeps both fields.
- The `csp` package, Django's Content Security Policy support: `csp.Policy`
  and the CSP keyword constants, `csp.BuildPolicy`, the nonce of a request
  (`csp.GetNonce`, `csp.LazyNonce`), `csp.Middleware`, and the decorators
  `csp.Override` and `csp.ReportOnlyOverride`. The settings `SecureCSP` and
  `SecureCSPReportOnly` (SECURE_CSP and SECURE_CSP_REPORT_ONLY) set the
  policies of the two headers. The middleware is part of the default stack
  and adds no header while both policies are empty. The debug 500 page sends
  no CSP header, as in Django.
- The context processors `csp` (`csp_nonce`), `media` (`MEDIA_URL`) and `tz`
  (`TIME_ZONE`) in `Templates.ContextProcessors`.
- The view decorators of Django's CSRF and clickjacking protection:
  `csrf.RequiresToken` (`requires_csrf_token`) and `csrf.EnsureCookie`
  (`ensure_csrf_cookie`), and `middleware.XFrameOptionsDeny`,
  `middleware.XFrameOptionsSameOrigin` and `middleware.XFrameOptionsExempt`.
  `csrf.Middleware` around one handler is `csrf_protect`: under another CSRF
  middleware it checks only a request that the outer one did not accept.
- Django's CSRF failure page. A request that the CSRF middleware rejects gets
  the `403_csrf.html` of the project, or Django's built-in page without one,
  with the help for a missing Referer header or CSRF cookie and, with
  `Debug`, the reason. Before, the response was a plain-text 403.
  `views.CSRFFailurePage` renders the page, and `Application.CSRFFailureView`
  replaces it (`CSRF_FAILURE_VIEW`).
- Django's `BrokenLinkEmailsMiddleware`: `middleware.BrokenLinkEmails` mails
  the managers about a 404 response to a request that came from a link.
  `Application.BrokenLinkEmails` returns it with the settings `Debug`,
  `AppendSlash` and the new `Ignorable404URLs` (`IGNORABLE_404_URLS`); add it
  with `Use`.
- The settings `PrependWWW` (`PREPEND_WWW`) and `DisallowedUserAgents`
  (`DISALLOWED_USER_AGENTS`) of Django's `CommonMiddleware`, which
  `middleware.Common` in the default middleware stack applies. A request for
  a host without `www.` is redirected to the host with it, with the slash of
  `APPEND_SLASH` in the same redirect. A request with a disallowed user agent
  gets the 403 page. `urls.Router.RedirectStatus` sets the status of the
  slash redirect, and `urls.Router.PathWithSlash` returns its target.
- `views.SetCookie` and `views.DeleteCookie`, Django's
  `HttpResponse.set_cookie` and `delete_cookie`. Expires and Max-Age are set
  together, and an invalid cookie is an error instead of being dropped.
- `urls.ProcessView` and `urls.ProcessException`, Django's `process_view`
  and `process_exception` middleware hooks. A view hook runs after a
  `urls.Router` resolves the request; an exception hook gets the error a view
  gives to `views.ServeError`. Either can answer the request.
- `orm.DeleteOrigin`, the `origin` argument of Django's `pre_delete` and
  `post_delete` signals: in a delete handler it returns the `*QuerySet`
  whose `Delete` ran, or the object of the new `orm.WithOrigin` option. The
  admin, `views.DeleteView`, model formsets and `remove_stale_contenttypes`
  give the deleted object as the origin, as Django's `Model.delete` does.
- `views.NewPaginator` logs a warning for a queryset without ordering,
  Django's `UnorderedObjectListWarning`, because its pages can repeat or
  skip rows. Order the queryset to remove it. An `ObjectList` with an
  `Ordered` method reports its order the same way.
- Content negotiation on the `Accept` header: `middleware.Accepts`,
  `middleware.PreferredType`, `middleware.AcceptedType` and
  `middleware.AcceptedTypes`, Django's `request.accepts`,
  `get_preferred_type`, `accepted_type` and `accepted_types`, with
  `middleware.MediaType` for each entry.
- `middleware.ParseHeaderParameters`, Django's `parse_header_parameters`. It
  reads the loose header values that `mime.ParseMediaType` rejects.
- `DATA_UPLOAD_MAX_MEMORY_SIZE`, `DATA_UPLOAD_MAX_NUMBER_FIELDS` and
  `DATA_UPLOAD_MAX_NUMBER_FILES` (defaults 2621440, 1000 and 100).
  `files.ParseForm` refuses a form over them with `files.ErrRequestDataTooBig`,
  `ErrTooManyFieldsSent` or `ErrTooManyFilesSent`, which views answer with
  400. New `files.ReadBody` is Django's `request.body` with the size limit.
- `files.ReadBody` returns a url-encoded body after `files.ParseForm` read
  it, as Django keeps `request.body`. After a multipart parse it gives
  `files.ErrRawPostData`. A failed read of the body wraps
  `files.ErrUnreadablePost`. A url-encoded form with a charset other than
  UTF-8 gives `files.ErrNonUTF8Form`, which views answer with 400.
- With `Debug`, an unknown URL got Go's plain "404 page not found" and a
  view's `views.ErrNotFound` got the project's 404.html. Both now get
  Django's technical 404 page: the request, the view that raised it ("Raised
  by") and the URL patterns that were tried. New `views.TechnicalNotFoundPage`,
  `views.TechnicalNotFoundHandler`, `views.Configure` with `views.Config`
  (Debug, IsSecure) and `urls.ResolverMatch.FuncPath`. A `urls.Router` with
  `Debug` records `ResolverMatch.Tried` for each request.
- With `Debug`, a view that returned a 400 or 500 error got the project's
  400.html or 500.html. It now gets Django's technical 500 page with the
  error, written by the new `middleware.TechnicalErrorPage`. The technical
  500 page names the view ("Raised during", the new `RecoverOptions.ViewName`,
  which `New` sets), and a client that prefers `text/plain` gets it as plain
  text.
- The CSRF middleware logged nothing when it rejected a request. It now logs
  a warning "Forbidden (reason): path" with the status, as Django does.
- A 404 for an unknown URL, or a 4xx or 5xx response that a view wrote
  itself, left no log record. Each such response is now logged once with
  the default slog logger: "Not Found: /path" as a warning, "Internal Server
  Error: /path" as an error. `middleware.LogResponses`, the outermost
  middleware of the default stack, does this.
- ATOMIC_REQUESTS: with `conf.Database.AtomicRequests`, each view runs in a
  transaction. A returned error or a panic rolls it back; a failed commit
  gives a 500. `orm.NonAtomicRequests` exempts a view. Also new:
  `orm.DB.InAtomicBlock`, `urls.WrapViews`, `views.TrackErrors`.
  `DATABASE_URL` keeps the other options of the database in code.
- `Application.RequestStarted` and `Application.RequestFinished`, Django's
  request_started and request_finished signals. An error of a
  request_started receiver gives a 500; one of a request_finished receiver
  is logged.
- FORCE_SCRIPT_NAME (`conf.Settings.ForceScriptName`): reversed URLs,
  redirects and response logs start with it; routing strips it from the
  request path. New `urls.SetScriptPrefix`, `urls.ScriptPrefix`,
  `urls.WithScriptName`, `urls.ScriptName` and `urls.RequestPath`
  (Django's `request.path`).
- The contrib apps honor the script name in redirects, `site_url`, flat
  page URLs and redirect lookups. A relative `StaticURL` or `MediaURL`
  starts with the script prefix.
- `urls.AppendSlash(r)` reports whether the router that served `r` appends
  slashes.
- Without `Debug`, the application mails request errors to `Admins`:
  panics, 500 responses, rejected hosts and suspicious operations, with
  the plain text technical 500 report. New `middleware.AdminEmailHandler`
  (Django's AdminEmailHandler, a `slog.Handler`) and
  `middleware.LogHandler`, which sends the log records of each request to
  a handler.
- INTERNAL_IPS (`conf.Settings.InternalIPs`): the mail subject says
  "internal IP" for these peers, and the debug context processor sets
  `debug` for them.
- `middleware.SensitivePostParameters` and `middleware.MarkSensitivePost`
  (Django's sensitive_post_parameters): without `Debug`, the mailed error
  report and the technical 500 page hide the marked POST values, or all of
  them. The auth login, password change and password reset confirm views
  and the admin's login, add user and change password pages hide all POST
  values.
- System checks of the contenttypes app: contenttypes.E004 for a generic
  relation whose related model has no generic foreign key on the same two
  fields, contenttypes.E005 for a model name longer than 100 characters,
  and fields.E001 for a generic foreign key or generic relation whose name
  ends with an underscore. New `orm.GenericRelation.HasGenericKey` and the
  `orm.GenericKey` interface.
- `urls.Router.ReverseView` builds the URL of a route from its handler
  value, Django's `reverse(view)`. `urls.WithURLconf` lets a middleware
  serve a request with another router (Django's `request.urlconf`), and
  `urls.URLconf(r)` returns the router that serves a request.
  `urls.Router.IsCallback` reports whether a router serves a view, and
  `ResolverMatch.String` formats a match as Django's repr.
- `djangotest.RequestFactory` builds requests without serving them, with the
  host, headers, cookies and body encoding of a client (Django's
  `RequestFactory`). New client options: `djangotest.WithJSONEncoder` sets
  the encoder of JSON request bodies, and `djangotest.RaiseRequestException(false)`
  turns a panic of the handler into a 500 response whose `Response.Panic` and
  `Response.PanicStack` hold the panic (Django's `exc_info`).
  `Client.ForceLogin` takes the name of the backend to log in through.
  `Response.ContextKeys` lists the keys of every rendered context, and
  `Response.Charset` returns the charset of the response; `Response.JSON`
  decodes a body in that charset. A string body is sent in the charset of
  its Content-Type, for example koi8-r or utf-16.
  `djangotest.ResolverMatch` returns the route of the router that served the
  view, also one that a middleware chose with `urls.WithURLconf`, without a
  resolver argument.
- `admindocs` package, the port of django.contrib.admindocs. Install
  `&admindocs.App{}` or mount `admindocs.URLs(opts)` to give admin staff
  pages that document template tags and filters, models, views and template
  search paths. Models and views document themselves with a `Doc() string`
  method, model methods with `MethodDocs()`, and the docs support the reST
  roles `:model:`, `:view:`, `:template:`, `:tag:` and `:filter:`.
  `admindocs.XViewMiddleware` answers HEAD requests from staff or internal
  IPs with the X-View header.
- `urls.Router.Views` lists the routes of a router with the prefixes and
  namespaces of their includes.
- `templates.Engine.LookupAll` lists the file of a template name in each
  source of an engine.
- `auth.HasRequestUser` reports whether the authentication middleware ran
  for a request.
- `admin.AdminSite.Engine` and `admin.AdminSite.DB` return the template
  engine and the database of a site.
- Management commands can declare required options (`manage.Requirer`),
  mutually exclusive options (`manage.ExclusiveGrouper`) and subcommands
  (`manage.Subcommander`), with argparse's error messages. A command that
  implements `manage.MigrationChecker` prints the notice about unapplied
  migrations before it runs, as Django's `requires_migrations_checks` does.
- `conf.Override` changes the active settings for a test and returns the
  function that restores them, Django's `override_settings`.
  `conf.SettingChanged` is sent for every changed setting as the override
  starts and ends.
- `middleware.ExceptionReporterFilter`, Django's
  `SafeExceptionReporterFilter`, decides which values the technical 500
  report hides. Set `RecoverOptions.Filter` to change the hidden names or the
  substitute. `CleanseSetting` and `SafeSettings` cleanse setting values.
- The technical 500 page and the admin error mails show the project
  settings, with secrets cleansed, as Django's report does.
  `RecoverOptions.Settings` supplies them; the application sets it.
- `orm.RelationRouter` and `ConnectionRouter.AllowRelation`, Django's
  `allow_relation`. A router in `Settings.DatabaseRouters` can now forbid a
  relation: the related managers (`Create`, `Add`, `AddSave`, `Set` of a
  reverse foreign key, and `Add`, `AddWith`, `Set`, `Create` of a
  many-to-many) return Django's "the current database router prevents this
  relation" error instead of linking the objects.
- `admin.ModelAdmin.Check`, the admin's own system checks, Django's override
  of `ModelAdmin.check`. `AdminSite.Check` reports its messages after those of
  the built-in checks.
- `files.ScanLines`, a `bufio.SplitFunc` that splits a file into lines with
  their endings, as iterating over Django's `File` does: `\n`, `\r\n` and a
  lone `\r` each end a line.
- Object permissions, Django's `has_perm(perm, obj)` and
  `get_*_permissions(obj)`: `auth.HasObjectPerm`, `HasObjectPerms`,
  `GetUserObjectPermissions`, `GetGroupObjectPermissions` and
  `GetAllObjectPermissions` ask the backends that implement
  `UserObjectPermissionsBackend`, `GroupObjectPermissionsBackend`,
  `AllObjectPermissionsBackend` or `ObjectPermissionChecker`. The model
  backends grant nothing on single objects, as Django's do. An active
  superuser holds every permission.
- `auth.ErrNoBackends`, Django's `ImproperlyConfigured` for an empty
  `AUTHENTICATION_BACKENDS`.
- `admin.ModelAdmin.GetPaginator`, Django's `paginator` option and
  `get_paginator`: it builds the paginator of the changelist rows, for example
  with `views.WithOrphans`.
- `ModelAdmin.ListDisplay` accepts the name of a reverse one-to-one relation,
  as Django's `list_display` does. The column shows the label of the related
  object, or the empty value, sorts by the relation and loads it with
  `select_related`. The model embeds `orm.RelCache`.
- Django's date-based generic views: `views.ArchiveIndexView`,
  `YearArchiveView`, `MonthArchiveView`, `WeekArchiveView`, `DayArchiveView`,
  `TodayArchiveView` and `DateDetailView`. They read the year, month, week and
  day from the path or the query string with Django's strptime formats (`%Y`,
  `%b`, `%m`, `%d`, `%U`, `%W`, `%V` and others) and answer with Django's 404
  texts.
- `djangotest.AssertTemplateUsedIn` and `AssertTemplateNotUsedIn` check the
  templates that an engine renders while a function runs.
  `templates.(*Engine).Record` reports those renders.
- `djangotest.AssertFormSetError`, `AssertFieldOutput`, `AssertErrorContains`
  and `AssertWarnsMessage`, Django's `assertFormSetError`,
  `assertFieldOutput`, `assertRaisesMessage` and `assertWarnsMessage`.
- `djangotest.CaptureOnCommitCallbacks` with the `Execute` option, Django's
  `captureOnCommitCallbacks`, and `orm.(*DB).PendingOnCommit`, the callbacks
  that wait for the transaction of a context.
- Hashed static files with a manifest, Django's `ManifestStaticFilesStorage`.
  Set `STATICFILES_STORAGE=manifest` (`conf.Settings.StaticFilesStorage`):
  `collectstatic` then writes hashed copies and `staticfiles.json` unless
  `--no-post-process` is given, and `{% static %}` writes the hashed names
  when DEBUG is off. CSS `url()` and `@import`, source map comments and,
  with `staticfiles.JSModulePatterns`, JavaScript module imports point to the
  hashed names. `staticfiles.Manifest` and `NewManifest` do the same outside
  the command, and `Application.StaticManifest` holds the loaded manifest.
- `staticfiles.CollectOptions.FileMode`, `DirMode` and `ErrOut`, and
  `CollectResult.PostProcessed` with ", N post-processed" in the summary.
- `templates.SetStaticURLFunc`, `StaticURL` and `StaticURLFunc` let
  `{% static %}` resolve names through a storage.
- Form media can hold scripts and stylesheets with tag attributes, such as
  `integrity`: `forms.NewScript`, `NewMediaAsset` and `NewMediaAssets`, as
  Django's `Script` and `MediaAsset`.
- `forms.RegexField.Regex` and `SetRegex`, `forms.ErrorList.WithErrorClass`,
  and JSON encoding of `ErrorList` and `ErrorDict`.
- `validators.URLValidatorMaxLength` accepts URLs longer than 2048
  characters.
- `migrations.RenameIndex` renames an index, and `makemigrations` generates
  it when only the name of an index changes.
- `migrations.RunSQL.Args` and `ReverseArgs` pass parameters to the
  statements, as the `(sql, params)` pairs of Django's `RunSQL`.
- `makemigrations` asks before it adds a unique field with a generated
  default such as `default=uuid4`, because every existing row gets the same
  value. A questioner opts in with `migrations.UniqueCallableDefaultAsker`.
- Shell completion for the management commands: Django's
  `django_bash_completion` script works with a djangogo binary. With
  `DJANGO_AUTO_COMPLETE` set, `Application.Run` prints the command names, the
  options of a command, and the app labels for `dumpdata`, `sqlmigrate` and
  `sqlsequencereset`. A command offers values for its arguments with
  `manage.ArgumentCompleter`.
- Admin hooks for Django's `ModelAdmin` and `AdminSite` overrides:
  `ModelAdmin.GetSearchResults` (`get_search_results`, also used by the
  autocomplete view), `ModelAdmin.GetSortableBy`,
  `ModelAdmin.ActionForm` with `admin.NewActionForm` (the form is in the
  changelist context as `action_form`), `ModelAdmin.ChangePasswordForm`,
  `AdminSite.GetURLs`, `AdminSite.AppList`,
  `AdminSite.SerializeAutocompleteResult`, `AdminSite.GetAction` and
  `AdminSite.Actions`.
- `ModelAdmin.ReadonlyFields` can name a reverse one-to-one relation, shown
  as a link to the related row, and `ListDisplay` can name a generic
  foreign key.
- The admin add, change and password pages read `form_url` from the route
  arguments, which an include passes with `urls.IncludeOptions.Kwargs`.
- `forms.Form.SkipValidation` makes a bound form valid without validating
  it.
- `templates.URLizeAssumeHTTPS`, Django's `URLIZE_ASSUME_HTTPS`: `urlize`
  links a bare domain with `https://`.
- `{% get_static_prefix %}` and `{% get_media_prefix %}`, with
  `templates.MediaBase`, which the application sets from
  `Settings.MediaURL`.
- `Settings.FileUploadTempDir` (`FILE_UPLOAD_TEMP_DIR`) sets the directory
  of the temporary upload files. The check `files.E001` reports a value that
  is not a directory.
- The `add` filter adds a duration to a date or a time.
- A `DurationField` reads PostgreSQL's interval text, such as
  `1 day -0:00:01`. The date and time model fields read the basic ISO forms
  `YYYYMMDD` and `HHMMSS` and a time with a UTC offset, as Django's parsers
  do.
- `csrf.Options.UseXForwardedPort`: the Referer check of an HTTPS request
  with `CookieDomain` reads the port from the X-Forwarded-Port header. The
  application sets it from `Settings.UseXForwardedPort`, as Django does
  under `USE_X_FORWARDED_PORT`.
- `AdminSite.String` returns `AdminSite(name='admin')`, as Django's repr of
  a site does.
- The admin checks `admin.E114`, a `FieldFilter` in `ListFilter` without a
  field, and `admin.E115`, a `FieldFilter` with an unknown kind.
- Color styles for the management commands: every command takes
  `--no-color` and `--force-color`, and `manage.Base.Style`,
  `Base.WriteOut` and `Base.WriteErr` style the output with the palette of
  `DJANGO_COLORS` when it goes to a terminal. `manage.ColorStyle`,
  `MakeStyle`, `NoStyle`, `Colorize` and `ParseColorSetting` are Django's
  `color_style`, `make_style`, `no_style`, `colorize` and
  `parse_color_setting`.
- `runserver` colors the request log by status, as Django's
  `ServerFormatter` does (`middleware.RequestLogOptions.Style`).
- `check` runs Django's URL checks `urls.W001`, `W002`, `W003`, `W005`,
  `W010` and `2_0.W001` on the routes of the application
  (`checks.Context.URLs`, `urls.Router.Check` and `CheckNamespaces`).
- Forms render their error lists with your own markup:
  `Form.ErrorRenderer` and `FormSet.ErrorRenderer` replace the default
  `<ul>`, as Django's `error_class` does (`forms.ErrorRenderer`,
  `ErrorRendererFunc`, `ErrorList.CSSClass` and `FieldID`).
- A formset renders through a template: `FormSet.TemplateName` and
  `TemplateNameDiv`, `TemplateNameP`, `TemplateNameTable` and
  `TemplateNameUL` name the templates, and `FormSet.Renderer` (a
  `templates.Engine`, for example) renders them, as Django's formset
  `template_name` options do.
- `Meta.DefaultFunc` accepts a many-to-many field. Its form field shows the
  default as the initial selection.
- `templates.Engine.SetAutoescape(false)` turns autoescaping off for every
  template of the engine, Django's `autoescape` engine option.
- Templates accept the number literals `5.2e3`, `.4` and `+3`, and negative
  numbers as filter arguments, as Django's template parser does.
- `contenttypes.GetObjectForThisType` and `GetAllObjectsForThisType` read
  the objects of a content type's model, Django's
  `get_object_for_this_type` and `get_all_objects_for_this_type`.
- An admin list filter renders with your own template: set `Template` on a
  `FieldFilter` or `SimpleListFilter`, Django's `ListFilter.template`.
- Database sessions can live in your own model with extra columns: embed
  `sessions.BaseRecord` in a model and pass it to `sessions.NewModelDBStore`
  with a function that fills the extra columns, Django's
  `AbstractBaseSession`, `get_model_class` and `create_model_instance`.
- `orm.DB.AddExecuteWrapper` wraps every statement of a database: a wrapper
  sees the SQL and the parameters and can change, run or block the
  statement, Django's `connection.execute_wrapper`. `DB.ExecMany` runs a
  statement once per parameter set, Django's `executemany`.
- `orm.TruncateName`, `orm.NamesDigest` and `orm.MaxNameLength`, Django's
  `truncate_name` and `names_digest`. The migrations naming helpers use them.
- On PostgreSQL, `BulkCreate` sends the rows of plain values as one array per
  column, `INSERT ... SELECT * FROM UNNEST(...)`, with one parameter per
  column however many rows it inserts. Columns of JSON, binary, interval,
  inet or custom `db_type`, expressions and database defaults still use a
  `VALUES` list.
- `orm.DB.ConstraintChecksDisabled` turns the foreign key checks of SQLite
  off around a function, Django's `constraint_checks_disabled`. `DB.Tx` and
  `DB.Conn` give code that works on the connection the transaction or
  connection of the context.
- `orm.LabelPreparer` lets a model prepare the labels of many rows with one
  query, and `contenttypes.GetForIDs` reads many content types at once.
- The migration writer writes an operation type of your own package as a
  struct literal of its exported fields, with the import of its package.
- `Application.Autodetector` replaces the autodetector of `makemigrations`
  and `migrate` (`migrations.ChangeDetector`), Django's `Command.autodetector`.
- `migrate` keeps the content type of a renamed model: it puts a
  `contenttypes.RenameContentType` after every `RenameModel` of the plan, so
  the id and the permissions of the content type stay, as Django's
  `inject_rename_contenttypes_operations` does.
- A custom value type reports itself as deprecated or removed with
  `checks.DeprecatedField` or `checks.RemovedField`: `check` then reports
  its fields as `fields.WXXX` or `fields.EXXX`, Django's
  `system_check_deprecated_details` and `system_check_removed_details`.
- The "yaml" serializer format, Django's PyYAML serializer:
  `dumpdata --format yaml` and `.yaml` fixtures, with PyYAML's quoting and
  scalar resolution, anchors and merge keys. djangogo now requires
  `go.yaml.in/yaml/v3`.
- `Application.ServerLog` and `middleware.RequestLogOptions.Logger` send the
  request log of runserver to an `slog.Logger`, at Django's levels: error
  for a 5xx response, warning for a 4xx response, info otherwise.
- runserver logs "You're accessing the development server over HTTPS, but
  it only supports HTTP." when a browser opens `https://` on its port.
- `templates.Truncator`, Django's `django.utils.text.Truncator`: `Chars`,
  `Words`, `CharsHTML` and `WordsHTML`, with an end text that can hold
  `%(truncated_text)s`.
- `templates.TemplateDebug` returns Django's `template_debug` of a template
  error: the template name, the message, the source lines around the error
  and the failing tag with its byte offsets. `Engine.ExceptionInfo` is
  Django's `Template.get_exception_info`; for a partial it reads the source
  of the template that defines it.
- `forms.Form.AddPrefixFunc` replaces how a form prefixes its field names,
  Django's overridden `add_prefix`. Model formsets find the submitted
  primary key with it.
- `forms.FormSet.ShouldDeleteForm` decides which forms a formset deletes,
  Django's `_should_delete_form`.
- The choice widgets take a `CreateOption` hook, Django's `create_option`.
  `BoundWidget.Instance` and `Choice.Instance` give it the model instance of
  a model choice. `forms.ChoiceIterator` replaces the choice iterator of a
  model choice field, and `forms.SetQuerySet` sets the queryset of a field
  created without one.
- `forms.NewStylesheet`, `MediaAsset.RenderWithAttrs` and
  `Media.RenderWithAttrs` (for example for a CSP nonce), and values with an
  `HTML()` method as media assets. These come from Django's main branch,
  after 6.0.3.
- Multi-table inheritance from several concrete parents. A model struct that
  embeds two or more registered models is a child of each. The first parent
  link is the primary key, and each further parent gets a one-to-one
  `<parent>_ptr` link. In a diamond, a common ancestor's fields come once
  and its table is saved once. `Model.ParentLinks` lists the links in the
  order of Django's `Options.parents`. Checks report `models.E005` when
  fields of two parents clash, and `models.E006` when a parent link clashes
  with an inherited field.
- The technical 500 page and its plain-text report show the template
  source around an error raised in a template, as Django's `template_info`
  does. `templates.DebugInfo` carries the file path in `Origin`.
- The `testserver` command runs the development server on a new test
  database loaded with the given fixtures, as Django's does. Name the test
  database with `conf.Database.TestName`, Django's `TEST NAME`.
- `orm.DB.Reconnect` moves a handle to another `*sql.DB`. The copies that
  `Routing` makes, and the apps that keep the handle, move with it.
- `orm.Registry.RegisterThrough` binds a Go struct type to the auto-created
  through model of a many-to-many field, Django's `Model.field.through`.
  `Query` then reads, creates and deletes the rows of the join table, and an
  admin inline edits them. Such an inline needs the permissions of the
  target model, as in Django. `djangotest.Through` adds the binding to a
  test registry.
- Under concurrent requests, a PostgreSQL project kept only two idle
  connections and opened a new one for most requests. `conf.Database` now
  sets the connection pool: `MaxOpenConns` (Django's pool `max_size`),
  `MaxIdleConns`, `ConnMaxLifetime` (`max_lifetime` and `CONN_MAX_AGE`) and
  `ConnMaxIdleTime` (`max_idle`). Set `MaxIdleConns` to the number of
  connections the server keeps busy. Settings left at zero keep the
  defaults of `database/sql`.
- `examples/benchmark` holds one blog in Django and in djangogo, with the
  same models, views, templates, admin and data, and `bench.py`, which
  measures the image size, the startup time, the memory, the throughput
  and the latencies of seven endpoints of each. The README lists the
  results of one run.
- A model for one kind of database, such as one with a table comment or a
  deferrable unique constraint that SQLite cannot create, can now say so:
  `orm.Meta.RequiredDBFeatures` and `orm.Meta.RequiredDBVendor` are
  Django's `required_db_features` and `required_db_vendor`. A database
  without the features, or of another backend, gets no table of the model
  and no join table of its many-to-many fields from `migrate`, migrations
  and `DB.CreateTables`, and the system checks no longer warn about the
  options that need these features. `orm.Feature` names the features by
  their names in Django, `Features.Supports` answers for a database, and
  `Model.CanMigrate` is Django's `Options.can_migrate`.
- The system check report has colors in a terminal and with
  `--force-color`, as in Django: errors in red, warnings in yellow, and the
  `SystemCheckError:` line in red. This holds for `check`, for `runserver`
  and for the checks that run before any other command.
- A template can list the recent admin actions with Django's
  `{% get_admin_log 10 as admin_log for_user user %}`: register
  `admin.LogLibrary()` with `templates.Register`. `AdminSite.EachContext`
  now holds `log_entries`, the entries that the tag reads.
- `Settings.MigrationModules`, Django's `MIGRATION_MODULES`, maps an app
  label to the directory that the migration commands write its migrations
  to. An empty directory disables the migrations of the app: its registered
  migrations are ignored, `migrate --run-syncdb` creates its tables, and
  `makemigrations` skips it. A custom `Questioner` can decline the initial
  migration of an app through `migrations.InitialAsker`.
- `staticfiles.Serve(root, staticfiles.ShowIndexes(engine))` answers a
  request for a directory with a page that lists its files (Django's
  `show_indexes`), from the engine's `static/directory_index.html` if it
  has one.
- With `Settings.Debug`, every SQL statement, and the BEGIN, COMMIT and
  ROLLBACK of a transaction, is logged at the level Debug, as Django's
  `django.db.backends` logger does: "(0.001) SELECT ...; args=[1];
  alias=default". `orm.DB.SetQueriesLogged` and `SetQueryLogger` control
  it. The schema editor logs its statements too.
- `templates.DebugProcessor` adds `sql_queries`, the statements of the
  request so far, each with `sql` and `time` (Django's `sql_queries`).
- Database options, Django's `OPTIONS`: `conf.Database.IsolationLevel` and
  `AssumeRole` on PostgreSQL, `TransactionMode` on SQLite. An invalid value
  fails `djangogo.New` with Django's message. `orm.WithIsolationLevel`,
  `postgres.AssumeRole` and `sqlite.TransactionMode` set them without an
  Application.
- `views.TemplateResponse`, Django's lazily rendered `TemplateResponse` and
  `SimpleTemplateResponse`, with post-render callbacks. The hooks of
  `views.ProcessTemplateResponse` (`process_template_response`) can change
  its templates and context before it renders. The generic views answer
  with one.
- `orm.State`, Django's `_state`: an object of a model that embeds
  `orm.RelCache` records the database it came from or was saved to, and
  whether it is saved. Relations across databases are now refused as in
  Django: related managers reject an object of another database ("instance
  isn't saved", "instance is on database ..."), and `Save` rejects a key set
  to an object that the routers do not allow. Routers read the database of
  the instance hint, and `Save` of a new object whose key has a default
  inserts without trying an UPDATE first.
- Form renderers, Django's `FORM_RENDERER`, `renderer` and `template_name`:
  forms, bound fields, labels, error lists and formsets render through a
  `forms.Renderer` under Django's template names, so a project can replace
  their markup with its own templates. `Form.TemplateName` (and
  `TemplateNameDiv` and the other layouts, `TemplateNameLabel`), the field
  option `forms.TemplateName`, `BoundField.RenderTemplate` and
  `Form.RenderContext` (Django's `get_context()`) select the templates;
  `forms.TemplateRenderer` renders Django's built-in templates in Go code
  and the others with its engine, and a renderer that embeds it overrides
  single templates. The application makes a `TemplateRenderer` over its
  template engine the default (`forms.Configure`).
- `orm.RefreshFromDB`, Django's `refresh_from_db()` without
  `from_queryset`: it reads the row on the database that the routers choose
  with the hint `instance`, and without a router answer on the database of
  the object.
- Several template engines, Django's list of `TEMPLATES` entries:
  `conf.Settings.ExtraTemplates` adds engines after the default one, for
  example an engine for emails over directories of its own, and
  `conf.Templates.Name` names an engine (empty is "django"). Each engine has
  its own directories, app templates and context processors; a name used
  twice stops the application with `ImproperlyConfigured`.
  `Application.TemplateEngines` and `apps.Context.Engines` hold the engines
  as `templates.Engines`: `Get` picks one by name, Django's `using`
  argument; `FindTemplate` searches every engine, as Django's `get_template`
  and `select_template` do without `using`; `Default` is
  `Engine.get_default()`. The `TemplateDoesNotExist` of a search over several
  engines has a `Chain` with the error of each engine.
- Tablespaces on PostgreSQL, Django's `db_tablespace`: `orm.Meta.DBTablespace`
  puts a table, the index of its primary key and its unique columns in a
  tablespace; the `db_tablespace=<name>` tag does it for the index of a
  field, and on a many-to-many field for the indexes of its join table;
  `orm.Index.DBTablespace` for a `Meta` index. `conf.Settings.DefaultTablespace`
  and `DefaultIndexTablespace` (`DEFAULT_TABLESPACE`,
  `DEFAULT_INDEX_TABLESPACE`) set the defaults through
  `Registry.SetDefaultTablespaces`. Migrations record the options and create
  tables and indexes in their tablespaces. SQLite ignores tablespaces
  (`Features.Tablespaces`).
- `QuerySet.Extra`, Django's `extra()`, on querysets, `Values` and
  `ValuesList`: `orm.Extra` adds `Select` columns of SQL with their
  `SelectParams`, `Where` conditions with their `Params`, `Tables` to join
  with a comma, and an `OrderBy` that can name a `Select` column or a
  `table.column`. The `Select` columns come back in
  `Annotated.Annotations` and in the rows of `Values`, the rows can be
  ordered and grouped by them, and they work with `Or`, `Union`, `Defer`
  and `SelectRelated`. Names are checked as Django's
  `check_alias` does. An `Extra` after a slice, `Union`,
  `Intersection` or `Difference` is an error, as in Django.
- A database can hold its datetimes in a time zone other than UTC, for
  data that other programs wrote in local time, Django's `TIME_ZONE` of
  `DATABASES`: `conf.Database.TimeZone` names the zone. On SQLite
  (`sqlite.Dialect.TimeZone`) a datetime is written as its wall time in the
  zone without an offset, read back in the zone, and the date and time
  transforms, `Extract` and `Trunc` read it there. On PostgreSQL
  (`postgres.TimeZone`) the zone is the `TimeZone` of each session. A zone
  without `UseTZ` or an unknown zone is an `ImproperlyConfigured` error of
  `New`. A literal `time.Time` in an expression is bound as a datetime of
  the connection, Django's `Value` of a datetime.
- Code can set up each new database connection, such as with a SQLite
  `PRAGMA` or a PostgreSQL `SET`, Django's `connection_created`:
  `Application.ConnectionCreated` sends a `djangogo.ConnectionEvent` with
  the alias, the driver connection and `Exec`. A receiver error fails the
  query that needed the connection. `sqlite.OnConnect` and
  `postgres.OnConnect` are the hook for pools outside an application.
- `urls.URIToIRI` turns a percent-encoded URI into readable text, Django's
  `uri_to_iri`: it decodes the escapes of letters, `-._~` and UTF-8 text,
  and keeps `%20`, `%2F`, other reserved escapes and broken UTF-8 escaped.
  `urls.IRIToURI` is Django's `iri_to_uri`.
- `runserver` can restart the server when a file other than a Go source
  changes, such as a config file, Django's `watch_dir`: a receiver of
  `Application.AutoreloadStarted` calls `WatchDir` with a directory and a
  glob such as `**/*.toml`. Such a change restarts the server without a
  build.

- A project can render its own technical 500 page and error mail, as with
  Django's `DEFAULT_EXCEPTION_REPORTER`: set `Application.ExceptionReporter`,
  or call `middleware.WithExceptionReporter` for one request.
  `Application.ExceptionReporterFilter`, `WithExceptionReporterFilter` and
  `ExceptionReporterFilter.IsActive` change what the report hides. The
  report shows the user of the request (USER).

- `collectstatic` can save the static files in a remote storage such as
  S3, as Django's staticfiles storage can: set `Application.StaticStorage`
  or `staticfiles.CollectOptions.Storage` to a `files.Storage`. `--link`
  then fails with Django's "Can't symlink to a remote destination."

- A view can pass a compiled template to `{% include %}` and
  `{% extends %}`, as in Django: `Engine.GetTemplate` and
  `Engine.FromString` return a `templates.Template`, which also renders
  itself. `Library.InclusionTagTemplate` adds an inclusion tag that renders
  a `Template`.

- A lookup or transform can be registered for one field, for the value of
  one transform, or for relations, as in Django, where it could only be
  registered for a field kind. `Field.RegisterLookup` and
  `Field.RegisterTransform` register on one field, a foreign key included
  (`"date__year"` on a foreign key to a datetime), `RegisterTransformLookup`
  on a transform, and `RegisterRelationLookup` on every foreign key and
  one-to-one field.
- A model form and the user creation and password forms can prepare their
  instance without saving it, Django's `save(commit=False)`, where `Save`
  always wrote to the database. `SaveCommit(ctx, false)` on
  `forms.ModelForm`, `auth.BaseUserCreationForm`, `auth.SetPasswordForm`,
  `auth.PasswordChangeForm` and `auth.AdminPasswordChangeForm` validates the
  form and sets the fields and the password, and the caller saves the
  instance (and then calls `SaveM2M`).
- An upload kept up to 32 MiB of files in memory, whatever the setting, a
  part with `Content-Transfer-Encoding: base64` was not decoded, and the
  headers of a part were not limited to 1 KiB. `files.ParseForm` now
  parses multipart bodies with upload handlers, as Django's
  `MultiPartParser` does. `FILE_UPLOAD_MAX_MEMORY_SIZE` (default 2.5 MiB)
  keeps a short body in memory, `files.Config.FileUploadHandlers` and
  `files.WithUploadHandlers` set the handlers (`MemoryFileUploadHandler`,
  `TemporaryFileUploadHandler` or your own), a handler can return
  `StopUpload`, `ErrSkipFile` or `ErrStopFutureHandlers`, and the temporary
  files of a request are removed after the response.
- A signal handler could not tell which database a save, a delete or a
  change of a many-to-many relation wrote to. `orm.Using(ctx)` returns the
  alias in these handlers, Django's `using` argument, and
  `M2MChangedEvent.Using` holds it too.
- A choice label could not hold HTML: `Select`, `RadioSelect` and
  `CheckboxSelectMultiple` escaped every label. `forms.Choice.SafeLabel`
  marks a label as HTML that the widgets and the `choice_label` of a
  template write without escaping, Django's `mark_safe()` label.
- `ValuesList` took only keys, so an expression had to be annotated first,
  and there was no flat iterator. `ValuesList` now takes keys and
  expressions and names an expression as Django does, such as `id__count1`.
  `ValuesListQuerySet.FlatIterator` yields one value a row, Django's
  `values_list(flat=True).iterator()`. **BREAKING**: a call that spreads a
  `[]string` into `ValuesList` must convert it to `[]any`.
- A read-only field that only the form declares, such as one of
  `forms.WithFormField`, showed its pretty name and no help text on the
  change and view-only pages. It now shows the label and the help text of the
  form field, as the editable form does.
- A changelist could not filter `__in` values that hold a comma.
  `admin.FieldFilter.ListSeparator` sets the separator of the `<field>__in`
  parameter, Django's `FieldListFilter.list_separator`.
- A changelist could only show the rows that its filters, search and
  ordering selected. `ModelAdmin.GetChangelistQueryset` now receives that
  queryset and returns the rows that the changelist pages through, Django's
  `ChangeList.get_queryset` of a `get_changelist` subclass.
- There was no transaction that the caller ends. `DB.Begin` binds a context to
  a transaction, `DB.Commit` and `DB.Rollback` end it, and `DB.GetAutocommit`
  reports whether a context runs outside one: Django's `set_autocommit(False)`,
  `commit()`, `rollback()` and `get_autocommit()`. Atomic blocks in it use
  savepoints, and `OnCommit` callbacks wait for `Commit`.
- `{% url %}` reversed against the routes of the engine even when a
  middleware gave the request other routes with `urls.WithURLconf`. It now
  reverses with the router that serves the request, Django's `request.urlconf`.
- There was no file lock for code outside the storages. `files.Lock` takes a
  shared or exclusive `flock` lock, also without waiting, and `files.Unlock`
  releases it, Django's `django.core.files.locks`.
- A stored file could not be written in place. `FieldFile.Create` opens it for
  writing on a storage that implements `files.Creator`, as
  `FileSystemStorage` and `InMemoryStorage` do, Django's
  `FieldFile.open("wb")`.
- Small pieces of markup, such as a column of an admin list, had to be
  escaped by hand. `templates.FormatHTML` formats its args like
  `fmt.Sprintf` and escapes each one unless it is safe (`template.HTML`, an
  `HTMLer`, `MarkSafe`), and `templates.FormatHTMLJoin` joins a list of
  them, Django's `format_html` and `format_html_join`. Like Django,
  `FormatHTML` without args is an error: it panics.
- Code that knows a model only at run time, as an `*orm.Model`, had no
  model forms or formsets. `forms.NewDynamicModelForm`,
  `forms.NewDynamicModelFormSet`, `forms.NewDynamicInlineFormSet` and
  `forms.NewDynamicGenericInlineFormSet` build them; a row is a pointer to an
  instance of the model, held as `any`. `orm.AsModelQuerySet` and
  `orm.AsQuerySet[T]` convert between `*orm.QuerySet[T]` and
  `*orm.ModelQuerySet`, which gains `DB`, `SelectRelated`,
  `PrefetchRelated`, `Ordering`, `ExplicitOrdering`, `Ordered`,
  `TotallyOrdered`, `Reverse`, `Limit`, `Offset`, `Distinct`, `Annotate`,
  `Values`, `ValuesList`, `Delete`, `Aggregate`, `Dates` and `DateTimes`,
  and save options on `Create`. `ModelQuerySet.Get` now keeps a limit, an
  offset and the ordering of `Distinct` with fields, as `QuerySet.Get`
  does.

### Changed

- **BREAKING**: a package with many models needed gigabytes of memory to
  compile: the test binaries of `contrib/admin` and `orm` needed more than
  8 GB, and the CI runners ran out of memory. `admin.Register`, the inline
  constructors, the model forms and formsets and the methods of
  `orm.QuerySet[T]` compiled their code again for each model. They now pass
  the Go type to untyped code that is compiled once: a model used with
  `orm.Query` adds about 5 MB of compile memory instead of 10 MB. What
  changes for the caller:
  `forms.ChangedObject` takes the pointer type (`ChangedObject[*Author]`
  in place of `ChangedObject[Author]`); `forms.ModelForm[T]` embeds
  `*forms.DynamicModelForm` and `forms.ModelFormSet[T]` embeds
  `*forms.DynamicModelFormSet`, while their own fields and methods keep
  their types; and `ModelAdmin.GetChangelistQueryset` receives an
  `*orm.ModelQuerySet`, which `orm.AsQuerySet[T]` turns into an
  `*orm.QuerySet[T]`.
- **BREAKING**: the built-in management commands moved from the root
  package to `manage/commands`, which cuts the root package from 102
  files to 34. `djangogo.MigrateEvent`, `djangogo.Reloader` and
  `djangogo.InspectDBCommand` are now `commands.MigrateEvent`,
  `commands.Reloader` and `commands.InspectDBCommand`. Change the type of
  the receivers of `Application.PreMigrate`, `Application.PostMigrate` and
  `Application.AutoreloadStarted` accordingly. The commands and their
  behavior do not change.
- **BREAKING**: the apps of Django's `django.contrib` moved under
  `contrib/`: `admin`, `admindocs`, `auth`, `contenttypes`, `flatpages`,
  `messages`, `redirects`, `sessions`, `sitemaps`, `sites`, `staticfiles`
  and `syndication`. Change the imports, for example
  `github.com/oliverhaas/djangogo/auth` to
  `github.com/oliverhaas/djangogo/contrib/auth`. The package names stay the
  same.
- With database routers, the related managers (`RelatedSet`, `Many`,
  `GenericSet`) now ask the routers for each queryset and each write, as
  Django does. Before, a manager asked once, for a write of the owner's
  model, and ran everything on that database, so a router that sends reads
  of the related model elsewhere was ignored. Reads now ask for the related
  model with the hint `instance`, the owner. `Create`, `Add`, `Remove`,
  `Clear` and `Set` of a reverse foreign key or generic relation ask for a
  write of the related model; `Add`, `Remove`, `Clear` and `Set` of a
  many-to-many relation ask for a write of the through model, and its
  `Create`, `GetOrCreate` and `UpdateOrCreate` for a write of the owner's
  model. `Save` and a `Delete` with `WithOrigin` now pass the hint
  `instance`, the object, so that without a router answer they write to
  the database of the object, as Django's `Model.save()` and
  `Model.delete()`. `AddSave` of a related manager now saves the objects in
  one transaction, as Django's `add(bulk=False)`.
- **BREAKING**: the `Renderer` of a formset is now also the renderer of its
  forms, its management form and its error lists, as in Django. A
  `*templates.Engine` set there cannot render Django's built-in form
  templates; set `forms.TemplateRenderer{Engine: engine}` instead.

- **BREAKING**: the `manage.Registry.SystemChecks` hook takes the color style
  of the run as a second argument, `func(c manage.Command, style
  manage.Style) error`, and `checks.Summarize` takes a `checks.Styler` as its
  last argument, so that the system check report has colors. Add the
  argument to a hook that you set yourself, and pass `nil` to `Summarize`
  for a report without colors. `manage.Style` is a `checks.Styler`.
- `djangotest.AssertQuerySetEqual` fails when it compares a queryset without
  an order (no `OrderBy`, no default ordering) in order with more than one
  value, as Django's `assertQuerySetEqual` does: the database does not fix
  the order of such rows. Add `OrderBy`, or pass `djangotest.Unordered()`.
- The verbose names of auto-created through models use the lowercase model
  names, as Django's do: "author-book relationship(s)", not
  "Author-Book relationship(s)".

- `Model.Parents` lists the ancestors in the order of Django's
  `Options.all_parents`: the parents first, then the ancestors of each. For
  a model with one parent the result does not change.

- **BREAKING**: `Application.OnPostMigrate` is removed. Connect a receiver to
  `Application.PostMigrate` instead. It runs once for every installed app with
  models; check `MigrateEvent.AppConfig` to act for one app only.
- **BREAKING**: `orm.Registry.RegisterApp` rejects a second model of an app
  whose name differs from the first only in case, or that is a model of
  another Go type with the same name, with Django's error "Conflicting
  'southponies' models in application 'apps': ...". Such models shared a
  default table and a `GetModel` label before. Rename one of them.
- `orm.Registry.Resolve` reports a broken generic foreign key with Django's
  messages (contenttypes.E001 to E003, and E004 for a content type field
  that is not a foreign key to `ContentType`), all of them at once. It
  refuses a generic relation to a swapped-out model with Django's
  fields.E301 message, and names an unregistered related model as
  fields.E300 does.
- The `next` parameter that the login guards of `auth` add to the login URL
  uses the host that `AllowedHosts` validated, and escapes the path as Django
  does.
- **BREAKING**: `admin.Register` panics with an `*admin.AlreadyRegistered` for
  a model that the site has already, instead of replacing its `ModelAdmin`, as
  Django's `AdminSite.register` does. Call `admin.Unregister` first to replace
  it. An abstract model panics with Django's message.
- The never-cache headers of the admin and the auth views keep the
  Cache-Control directives already on the response, and the CSRF and session
  middleware join `Cookie` into an existing Vary header, as in Django.
- The registration error for a `to_field` that the target model inherits
  from its parent has Django's text: "'app.Model.field' refers to field
  'key' which is not local to model 'app.Target'.".
- **BREAKING**: `orm.LookupDialect.LookupSQL` takes the Django field class
  name of the column as its second argument, Django's `internal_type` of
  `lookup_cast`. A custom dialect adds the parameter.
- **BREAKING**: a keyword lookup no longer accepts the column name of a
  field, such as `Filter("firstname", "John")` for a field with
  `column=firstname`. It fails with Django's "Cannot resolve keyword" error,
  as in Django. Use the field name, such as `first_name`. `Raw` still maps
  the columns of its result to fields by column name.
- **BREAKING**: on PostgreSQL, a query of rows or values with
  `SelectForUpdate` outside `Atomic` returns an error matched by
  `orm.ErrTransactionManagement`, as in Django. Before, it ran in autocommit
  and its lock ended with the statement. Run such queries inside
  `db.Atomic`.
- `Distinct` on a queryset with `Limit` or `Offset` returns an error, as in
  Django. Call `Distinct` before slicing.
- **BREAKING**: `auth.PasswordChangeView` has no `Validators` field. The
  configured password validators check the new password, as in Django; set
  `PasswordChangeView.PasswordChangeForm` to a form with more checks
  instead. The view puts its `auth.PasswordChangeForm` in the context as
  "form", and the default templates and the admin's render the fields of the
  form, as Django's template does. Templates that read "errors",
  "field_errors" or "password_help_texts" still work.
- **BREAKING**: `AdminSite.LoginConfirmAllowed` is removed. Set
  `AdminSite.LoginForm` to a form whose `ConfirmLoginAllowed` checks the
  user instead.
- **BREAKING**: `SetKey` and `SetPK` of `orm.FK[T]`, `orm.O2O[T]` and
  `orm.AnyFK` keep the loaded object when they set the key the relation
  already holds, as Django keeps the cached instance when the same value is
  assigned to the `_id` attribute. A nil key or a different key still clears
  it. Code that sets the same key to force `Fetch` to query again calls
  `SetKey(nil)` first.

- **BREAKING**: `auth.LogoutRequest` returns the error of a receiver of
  `auth.UserLoggedOut`, and the user stays logged in. `LogoutView` answers
  500 then.
- `djangotest.Client.Login` and `ForceLogin` with `WithDB` now store the
  time of the login in last_login, and `Client.Logout` sends
  `auth.UserLoggedOut`, as Django's test client does.
- **BREAKING**: the login functions take a user of any user model and a
  database. `auth.Backend.Authenticate` and `GetUser` return `auth.BaseUser`,
  and `GetUser` takes the primary key as `any`; assert the user to
  `*auth.User` where the code needs its fields. `auth.Login`,
  `auth.LoginRequest`, `auth.UpdateLastLogin` and
  `auth.UpdateSessionAuthHash` take the `*orm.DB` and an `auth.BaseUser`, and
  `auth.Login` returns an error. `auth.Authenticate`, `auth.CurrentUser` and
  `auth.UserFromSession` return `auth.BaseUser`, `auth.WithUser` and
  `djangotest.Client.ForceLogin` take it, and so does the function of
  `admin.Site.LoginConfirmAllowed`. `auth.GetUser` returns an error for a
  user of another model than `auth.User`. Sessions written by an earlier
  version keep working.
- **BREAKING**: the permission functions take a user of any user model.
  `auth.HasPerm`, `auth.HasPerms`, `auth.HasModulePerms`,
  `auth.GetUserPermissions`, `auth.GetGroupPermissions`,
  `auth.GetAllPermissions`, the methods of `auth.UserPermissionsBackend`,
  `auth.GroupPermissionsBackend`, `auth.PermissionChecker` and
  `auth.ModulePermissionChecker`, and the function of `auth.UserPassesTest`
  take an `auth.BaseUser`. Change the methods of a custom backend from
  `*auth.User` to `auth.BaseUser`: a backend that keeps the old signature no
  longer implements the interface and is not asked. `admin.LogActions` takes
  the primary key of the user as `any`.
- **BREAKING**: password reset tokens, the password validators and
  `auth.ChangePassword` work with a user of any user model. A token signs
  the primary key and the email field that the model names.
  `PasswordResetTokenGenerator.MakeToken` and `CheckToken` take the
  `*orm.DB` and an `auth.BaseUser`, and `MakeToken` returns an error for a
  user without a primary key; the database can be nil for an `*auth.User`.
  `PasswordValidator.Validate`, `auth.ValidatePassword` and
  `auth.ChangePassword` take an `auth.BaseUser`. Change the `Validate`
  method of a custom validator from `*auth.User` to `auth.BaseUser`: a
  validator that keeps the old signature no longer implements the
  interface. `UserAttributeSimilarityValidator` compares with any text field
  or method of the user, by its snake_case name, and names it by its verbose
  name. Tokens made by an earlier version keep working.
- **BREAKING**: users of a custom user model reset and change their
  password. `PasswordResetForm` finds the users by the email field of the
  user model, `PasswordResetConfirmView` loads the user by a primary key of
  any type, such as a UUID, and `PasswordChangeView` serves a logged-in user
  of any model. `SetPasswordForm.User` and `AdminPasswordChangeForm.User`
  are `auth.BaseUser` values: `NewSetPasswordForm`, `NewPasswordChangeForm`
  and `NewAdminPasswordChangeForm` take one, and the `Save` methods of these
  forms return one; assert it to `*auth.User` where the code needs its
  fields. `auth.PasswordResetUsers` returns `[]auth.BaseUser`, and
  `auth.SetPasswordFromForm` takes an `auth.BaseUser`.
- **BREAKING**: a call of `auth.NewUserChangeForm` with an untyped `nil`
  user no longer compiles, because the function takes a user of any model.
  Name the model, as in `auth.NewUserChangeForm[auth.User](db, nil)`.
  `auth.UserCreationForm` is now an alias of
  `auth.BaseUserCreationForm[auth.User]`.
- **BREAKING**: the user forms and the admin accepted an email address that
  is not valid. The email field of `auth.User` and `auth.AbstractUser` is
  now an email field, as Django's `EmailField`: forms render it with
  `type="email"` and reject an address that is not valid. In a project that
  keeps the migrations of the auth app, `makemigrations` writes an
  `AlterField` for it; the column stays `VARCHAR(254)`. `auth.EmailFieldErrors`
  and `auth.EmailMaxLength` are removed; clean a value with the field of the
  model, `orm.Field.Clean`.
- **BREAKING**: `admin.LogEntry.User` is an `orm.AnyFK`, so its `Object` and
  `Fetch` return `any`; assert the result to `*auth.User`. The column and the
  migrations stay the same.
- **BREAKING**: migrations generated by an earlier version must be generated
  again. The `Operation` interface changed, `Migration.Dependencies` is now
  `[]migrations.Key`, and `Application.MigrationsApp`, `migrations.Diff`,
  `MakeMigrations`, `EnsureTable`, `AppliedSet` and `ErrNoChanges` are removed
  (use `Recorder.EnsureSchema` and `Recorder.AppliedMigrations`). The tracking
  table is now `django_migrations` with an `applied` column; an existing
  `djangogo_migrations` table is renamed automatically.
- **BREAKING**: the auth models match Django's tables and columns, so the auth
  migrations must be generated again. `User.PasswordHash` is now
  `User.Password`, `HasPerm` and `PermissionRequired` take
  `"app_label.codename"`, `auth.Iterations` is replaced by
  `PBKDF2Iterations`, and the fields of `sessions.Record` are now `SessionKey`,
  `SessionData` and `ExpireDate`.
- **BREAKING**: `User.Groups`, `User.UserPermissions` and `Group.Permissions`
  are many-to-many fields, as in Django, and the models `UserGroup`,
  `UserPermission` and `GroupPermission` are removed. The tables keep their
  names (`auth_user_groups`, `auth_user_user_permissions`,
  `auth_group_permissions`), so only the auth migrations must be generated
  again. Read and change the relations with `orm.Many`, or with
  `User.AddGroups`, `User.AddPermissions` and `Group.AddPermissions`.
  `User.LastLogin` is now a `*time.Time` that is nil for a user who never
  logged in.
- **BREAKING**: the `auth.Hasher` interface has a `SafeSummary` method. A
  custom hasher must implement it.
- **BREAKING**: the default CSRF middleware keeps the secret in the
  `csrftoken` cookie instead of the session, and `csrf.SessionKey` is now
  `_csrftoken`.
- **BREAKING**: form input names are the attribute names (`name="title"`), not
  the Go field names (`name="Title"`). Update templates and clients that post
  the old names. The old `forms.Field` API (`FieldKind`, `Errors()`,
  `Fields()`, `AddError(string, string)`, `BoundValue` and the widget `Render`
  methods) is replaced by Django's form, field and widget API.
- **BREAKING**: `ListView` and `DetailView` use Django's field names:
  `TemplateName`, `ContextObjectName`, `Queryset` or `GetQueryset`, `PKURLKwarg`
  and `ExtraContext` or `GetContextData`. A list is in `object_list` and
  `<model>_list`.
- **BREAKING**: `QuerySet.Update` no longer sets `auto_now` fields, as Django's
  `update()`. Use `Save` to set them.
- **BREAKING**: `startapp <name>` creates `<name>/` instead of `<name>app/`, and
  `scaffold.Project` takes `scaffold.Options`.
- **BREAKING**: the admin moved to Django's URLs: `/admin/<model>/` is now
  `/admin/<app>/<model>/`, and so on for add, change and delete. The route
  names `admin-index`, `admin-login`, `admin-changelist`, `admin-add`,
  `admin-change` and `admin-delete` are now `admin:index`, `admin:login` and
  `admin:<app>_<model>_changelist`, `_add`, `_change` and `_delete`. Update
  links and `{% url %}` tags. The embedded templates moved to Django's paths
  (`admin/change_list.html`, `admin/change_form.html`, `registration/...`), so
  an override must use the new name.
- **BREAKING**: a staff user who is not a superuser now needs the model's
  permissions (`<app>.view_<model>`, `add_`, `change_`, `delete_`) to see or
  change it in the admin, as in Django. Grant them to keep the old access. A
  missing object redirects to the admin index with a warning instead of a 404.
- **BREAKING**: a ModelForm runs the model's validation, as Django's does:
  `Clean()`, `Meta.Validators`, `Meta.ErrorMessages` and the unique and
  `unique_together` checks now show as form errors. A nullable text field
  cleans empty input to NULL instead of `""`.
- **BREAKING**: a ModelForm of a model with a many-to-many field now includes
  that field, as Django's does. The form requires a value unless the model
  field has `blank`. Leave the field out with `WithExclude` or `WithFields`.
- The options of a foreign key or many-to-many field follow the related
  model's `Meta.Ordering` in a ModelForm, and the ordering of the related
  model's admin in the admin, as in Django. Before, they were in primary key
  order.
- **BREAKING**: SQLite now enforces foreign keys: the backend turns on the
  `foreign_keys` pragma, so an insert or update with a missing target fails as
  on PostgreSQL. Add `_pragma=foreign_keys(0)` to the DSN to turn it off.
- **BREAKING**: the helper `orm.Prefetch[Child](ctx, db, fkColumn, pks)` is
  removed. Use `Query[T](db).PrefetchRelated(...)` or
  `orm.PrefetchRelatedObjects`. `orm.Prefetch` is now Django's `Prefetch`
  option.
- **BREAKING**: `migrations.Autodetector.PreserveModelOptions` is removed.
  `makemigrations` reads indexes and `unique_together` from `orm.Meta`.
- Templates print a `time.Duration` like Python's `timedelta` (`1:30:00`), a
  date with `DATE_FORMAT` and a time with `TIME_FORMAT`; the `date`, `time` and
  `timesince` filters accept `orm.Date` and `orm.Time`.
- `{% csrf_token %}` renders nothing when the request has no token, and escapes
  the token as Django does.
- Admin: `ReadonlyFields` were left out of the change form. They now show as
  values in the form. Dates and times in the changelist show as Django shows
  them (`Jan. 1, 2000`), not in Go's format. A form with errors puts "Error: "
  in the page title, also on the login and password change pages, and the
  error note counts the fields with errors as Django does. Templates that
  override `admin/change_form.html` and read `form_html`, `error_count`,
  `has_errors` or `readonly_fields` must use `adminform` and `errors`.
- Admin: the templates follow Django's `admin/base.html`. Templates that
  override admin pages can use the blocks `extrastyle`, `extrahead`,
  `coltype`, `nav_sidebar`, `nav_global`, `welcome_msg`, `pretitle`,
  `sidebar` and `extrabody`. The app list of the index hides its table head
  visually, and a link in a popup changelist carries `data-popup-opener`.
- `{% now %}` printed the time in the server's local time zone. It now prints
  it in the current time zone, `Settings.TimeZone` (UTC by default) unless
  the request activates another one, as Django does.
- A command error prints as `CommandError: ...` without a stack trace. Exit
  code 1 is a command error and 2 a usage error. The hints of `migrate` and
  `makemigrations` name the program that runs. `startproject` and `startapp`
  print nothing at the default verbosity (`-v 2` lists the files), and
  `djangogo version` prints the bare version.
- **BREAKING**: `admin.DeletedObjects.Items` is now `[]admin.DeletedObject`,
  an HTML item with its cascaded children, and `Protected` holds HTML items.
  A `GetDeletedObjects` hook must build these values. Templates that override
  `admin/delete_confirmation.html` or
  `admin/delete_selected_confirmation.html` read `deleted_objects_html` or
  `deletable_objects_html`, `perms_lacking_html`, `protected_html` and
  `model_count`, as in Django.
- **BREAKING**: a `ModelAdmin` without `ListDisplay` shows one column with the
  label of each object, Django's default `("__str__",)`, instead of a column
  per field. Set `ListDisplay` to keep the columns.
- Admin: the success message after an add, a change or a delete links the
  object, as in Django. The delete page posts to its own URL, and its cancel
  link goes back in the browser history.
- djangotest: `NewDB` and `NewPostgresDB` create the tables in one
  transaction, which sets up a PostgreSQL test database faster.
- djangotest: `NewPostgresDB` empties the schema of a passed test and reuses
  it for the next test with the same tables, unless the test changed a table.
  Its schemas are named `dtp_<tag>_<n>`.
- Admin: when a `ModelAdmin` or an inline sets `ExcludeFields` or
  `GetExclude`, a `forms.WithExclude` in its `FormOptions` no longer applies.
  The admin's list replaces it, as `ModelAdmin.exclude` replaces the
  `Meta.exclude` of a custom form in Django. Without `ExcludeFields` and
  `GetExclude`, the exclusions of `FormOptions` apply as before. Add the
  names to `ExcludeFields` to keep both. The new `forms.ReplaceExclude`
  option replaces the exclusions of the options before it.
- Templates print a list or a map as Python prints it (`['a', 'b']`,
  `{'k': 1}`), not in Go syntax (`[a b]`, `map[k:1]`). This also holds for
  `stringformat:"s"`, and `stringformat:"r"` gives Python's repr. `make_list`
  splits a value into its characters, also a number. `forloop.parentloop` is
  an empty map outside a nested loop, as in Django. Update templates and
  tests that expect Go's format.
- A template fails to compile with Django's message when a tag or a
  variable comes before `{% extends %}`, when it has two `{% extends %}`
  tags or when two `{% block %}` tags have the same name. Before, such a
  template rendered. Move the tags below `{% extends %}`. A syntax error in
  a child template is now reported before a missing parent.
- `makemigrations` prints the warning about a migration history it cannot
  read from the database to the error output, where Django's warning goes.
  Scripts that read the warning from the standard output must read the
  error output.
- A write that fails inside `Atomic` marks the transaction for rollback on
  both databases. Before, SQLite committed the other writes of the block,
  and PostgreSQL failed every later statement with "current transaction is
  aborted". Code that handles the error of a write and keeps using the
  transaction must wrap the write in its own `Atomic` block. Until the
  innermost enclosing block with a savepoint ends, queries fail with an
  error matched by `ErrTransactionManagement`, and that block then rolls
  back. The writes are `Save`, `Create`, `Update`, `Delete`, `BulkCreate`
  and the add, remove, clear and set methods of the related managers.
- Sessions: a request whose handler does not use the session no longer reads
  it from the store, which saves a database query on such requests with the
  database store. The middleware reads the session when a handler first uses
  it, as Django does. When the store fails, the handler sees an empty
  session and the response becomes a 500; before, the handler did not run.
  A session cookie of an unknown or expired session is deleted only when the
  handler uses the session.
- ORM: `Update` of a many-to-many field or a reverse relation fails with
  "cannot update model field <ManyToManyField: tags> (only concrete fields
  are permitted)", as in Django, instead of "cannot resolve keyword". An
  `Update` on a queryset ordered by an aggregate annotation fails with a
  `FieldError`, as in Django; before, it ignored the order.
- ORM: the "unsupported lookup" error of a key that goes on after a relation
  names the field class Django names: `ForeignKey` for a many-to-many
  relation in either direction, `ManyToOneRel` for a reverse foreign key and
  `OneToOneRel` for a reverse one-to-one relation. Before, it named
  `ManyToManyField` and `OneToOneField`, or `ForeignKey` for a reverse
  foreign key.
- **BREAKING**: `QuerySet.OrderBy` takes `...any`, so that it accepts
  expressions. Code that passes a `[]string` with `...` must convert it to
  `[]any` first.
- Foreign key constraints are `DEFERRABLE INITIALLY DEFERRED`, as in Django,
  so a transaction can insert rows that refer to each other in any order.
  Inside `Atomic`, the commit reports a broken reference with an error that
  matches `ErrForeignKeyViolation`; before, the `INSERT` or `UPDATE` reported
  it. Tables created before the upgrade keep their constraints until a
  migration recreates them.
- On SQLite, an exact lookup on a JSON field missed the rows that Django
  wrote, because the ORM wrote JSON in Go's compact format and SQLite
  compares the text. The ORM now writes JSON values that are not a
  `json.RawMessage` in the format of Python's `json.dumps`, as Django's
  JSONField does: with `", "` and `": "` separators and ASCII escapes.
  Rows written before the upgrade keep their format.
- The admin changelist, readonly fields and raw ID widgets wrote a quote
  character in a value as `&#39;` or `&#34;`; they now write `&#x27;` and
  `&quot;`, as Django's `escape` and the admin templates do.
- The admin changelist sorted by a column (`?o=`) ordered rows with equal
  values by the primary key. It now orders them by the ordering of the
  admin first, as Django does.
- **BREAKING**: `orm.Field.Index` and `orm.PrivateField.Index` are index
  sequences for `reflect.Value.FieldByIndex`, so that a field can come from
  an embedded struct. Code that reads a field with `Field(f.Index)` must
  call `FieldByIndex(f.Index)`.
- **BREAKING**: `contenttypes.GetForModels` takes the models as a slice,
  followed by options: `GetForModels(ctx, db, []*orm.Model{a, b})`. Calls
  that pass the models as separate arguments no longer compile.
- `Delete` selected the primary keys of every cascaded row before it
  deleted it. Rows of a model without delete handlers, generic relations
  and incoming foreign keys other than `on_delete=do_nothing`, such as the
  rows of a many-to-many through table, are now deleted with one `DELETE`
  on their foreign keys, as Django's fast deletes do, which saves a query
  per such model. The foreign keys of one model share a statement.
- `PreDelete` handlers of the rows of one model ran in the order the
  database returned the rows, and models ran in a depth-first order. They
  now run in the order of the primary keys, `PostDelete` handlers in the
  reverse order, and the models in the order of Django's collector.

- `migrations.Index` is now an alias of `orm.Index`. Code that builds it
  with field names compiles unchanged.
- A field in `Meta.Indexes` or `Meta.UniqueTogether` that a model lacks
  failed registration with "index names unknown field" or
  "unique_together names unknown field". It now fails with Django's
  message, such as "'indexes' refers to the nonexistent field 'x'.", and an
  index without fields fails with "At least one field or expression is
  required to define an index.". A many-to-many field and a field of a
  parent model get Django's messages too.
- A model whose constraint refers to a field it lacks, to a many-to-many
  field, to a field of a parent model or to a field over a relation, such
  as `orm.Q("parent__age__lt", 2)`, now fails registration with Django's
  message, such as "'constraints' refers to the joined field
  'parent__age__lt'.". Before, a check constraint with such a field
  registered and failed when the migration ran, and a unique constraint
  failed with "unique constraint names unknown field". The error lists the
  bad fields of all constraints of the model.
- Registering a model with two `pk` fields fails with Django's message,
  "the model cannot have more than one field with 'primary_key=True'",
  instead of "has multiple primary keys".
- Registering two models with the same table no longer fails with "table
  is already used by model". An unmanaged model can share the table of
  another model, as in Django, and `check` reports two managed models on
  one table instead.
- Registering a model with two integer fields tagged `pk` and no `type=`,
  Django's two AutoFields, fails with Django's message "Model
  app.Model can't have more than one auto-generated field." instead of the
  message about two primary keys.
- `Registry.Resolve` refuses a broken intermediate model of a many-to-many
  field with Django's messages (`fields.E331`, `fields.E333` to
  `fields.E339`), and names every problem of the field at once: a `through=`
  model that is not registered, foreign keys that are ambiguous or missing,
  and `through_fields=` names that are unknown or not foreign keys to the
  expected models, with the foreign keys to choose from as a hint. A
  `through_fields=` tag that leaves out a name, such as
  `through_fields=,invitee`, gets Django's message for it, and
  `through_fields=` without `through=` fails at registration with "Cannot
  specify through_fields without a through model" instead of being ignored.
- `Meta.Validators` for a many-to-many field fails at registration with
  Django's message "ManyToManyField does not support validators." instead
  of "names unknown field".
- A date, time or datetime field with `auto_now` or `auto_now_add` and a
  default (a `default=` tag or `Meta.DefaultFunc`) fails at registration
  with Django's message "The options auto_now, auto_now_add, and default
  are mutually exclusive." Before, the default was accepted and the
  automatic value replaced it. `auto_now` with `auto_now_add` gets the same
  message. A `decimal_places=` tag greater than `max_digits=` fails with
  Django's message "'max_digits' must be greater or equal to
  'decimal_places'."
- An annotation or an aggregate whose arithmetic combines types that
  Django's table of combinations does not hold, such as text and a date, a
  boolean and a number, or a duration and an integer, now fails with
  Django's message, such as "Cannot infer type of '+' expression involving
  these types: CharField, DateField. You must set output_field." Wrap the
  expression in `ExpressionWrapper` to set its type. A float combined with a
  decimal now fails only where the query reads the value, as in Django, and
  no longer in `Update` and `Filter`.
- The SQL of a query nested more than six subqueries deep names the aliases
  after `Z0` as Django does: `AA0`, `AB0` and so on, where they were `ZA0`,
  `ZB0`. Only code that compares the SQL text sees the change.
- `Filter` with a map, such as `Filter(map[string]any{"note": "n1"})`, now
  fails with Django's message "cannot parse keyword query as dict", in place
  of the message about alternating keys and values.
- On SQLite, a `RemoveField` of a plain column runs `ALTER TABLE ... DROP
  COLUMN` and no longer copies the whole table, as in Django. A primary key,
  a unique, indexed or foreign key column, and a model with indexes,
  constraints, `UniqueTogether` or generated fields still remake the table.
- On PostgreSQL, the `GROUP BY` of an aggregate query lists the primary key
  of each grouped table without its other columns, as in Django. The tables
  of unmanaged models, which are often views, keep their columns.
- **BREAKING**: `Save` with `orm.UpdateFields()` and no names no longer
  saves every field. It skips the save, without a query and without
  `PreSave` and `PostSave` handlers, as Django's `save(update_fields=[])`
  does. Leave out `UpdateFields` to save every field.
- `views.StatusCode` maps a `*urls.Resolver404` to 404, and
  `views.NotFoundHandler` returns one for the path.
- `views.Handler` no longer returns an `http.HandlerFunc`.
- `views.ServeError` logs a 403 and a 400 as warnings, and a suspicious
  operation (`views.ErrSuspiciousOperation`, the `DATA_UPLOAD_*` errors) as an
  error with its message, as Django does.
- The CSRF middleware reads the form token with `files.ParseForm`. A form
  over the `DATA_UPLOAD_*` limits gets 400 before the view, and the view can
  still read the body with `files.ReadBody`. `files.ParseForm` no longer
  parses a multipart body of a GET or DELETE request.
- Log messages of responses (403, 405, 410, 412, 500) escape the request
  values as Django does: "café" is logged as `caf\xe9`, not `café`. The
  500 log of the password reset views escapes the path too.
- **BREAKING**: `djangotest.Query` replaces the query string of the path
  instead of adding to it, as Django's `query_params` does. A test that
  passes a query in the path and in `Query` now sends only the `Query`
  values.
- `djangotest.Client.Logout` sends `auth.UserLoggedOut` also when nobody is
  logged in, with a nil user, as Django does.
- An admin changelist with a misconfigured list filter now fails with a
  `*conf.ImproperlyConfigured` error and a 500 response, with Django's
  messages. Before, the filter was shown or skipped without an error. This
  affects a `SimpleListFilter` without `Title` or `ParameterName`, and an
  `admin.EmptyFilter` on a field that allows neither NULL nor the empty
  string. Other errors of the changelist now go to `views.ServeError`, which
  logs them and shows the debug page under DEBUG.
- The admin's user tools link to "Documentation" for active staff when the
  admindocs pages are mounted.
- `urls.ResolverMatch.FuncPath` names the view that `AdminSite.AdminView` and
  the admin's own views wrap, such as `admin.(*AdminSite).index`, instead of
  the wrapper.
- Changelist headers follow Django's `label_for_field`. A path such as
  `site__domain` is headed "Site  domain" instead of the verbose name of the
  last field. A `DisplayColumn` description starts with a capital letter. A
  column that names the column of a foreign key, such as `site_id`, is
  headed "Site id", shows the raw key, and does not sort.
- The error of `views.Render`, `RenderFirst` and `RenderToString` for a
  missing template lists the places the engine searched, so the technical
  500 page shows them as Django's template-loader postmortem does.
- `middleware.TechnicalErrorPage` with a nil `Err` renders Django's report
  without an exception: "No exception message supplied", no traceback, and no
  rows for the error type and value. The page and the plain text report no
  longer show a stack trace for it.
- `orm.Query` on the struct of an abstract base model returns Django's
  "Manager isn't available; X is abstract" error instead of "no model
  registered".
- `orm.(*QuerySet).RefreshFromDB` accepts the name of a generic foreign key.
  It drops the cached object and loads no column for it, as Django's
  `refresh_from_db(fields=[...])` does. Before, it failed with a field error.
- The view decorators of `httpcache`, `views` and `middleware` return a
  handler with `Unwrap() http.Handler`, as `functools.wraps` keeps the view of
  a Django decorator. `urls.ResolverMatch.FuncPath` now names the decorated
  view instead of the wrapper, and `csrf.Exempt` and `LoginNotRequired` marks
  under a decorator are found.
- An empty, non-nil `auth.Config.Backends` makes authentication and the
  permission checks (`Authenticate`, the remote user login, `HasPerm`,
  `HasModulePerms`, the `Get*Permissions` functions, `LoginRequest` and
  `UsersWithPerm`) fail with `auth.ErrNoBackends`. Before, they found no user
  and no permission. A nil `Backends` still means `ModelBackend`.
- `ModelAdmin.SearchFields` entries and `orm.ResolveLookupPath` accept a
  lookup that `orm.RegisterLookup` registered, such as `"group__name__cc"`, as
  Django's search fields do. Before, the admin searched with
  `"group__name__cc__icontains"` and failed.
- `djangotest.AssertTemplateUsed` and `AssertTemplateNotUsed` stop the test
  on a response that no `Client` fetched, as Django raises. Before, they
  checked an empty list of templates, so `AssertTemplateNotUsed` passed.
- `collectstatic` gives the copies the mode of `FILE_UPLOAD_PERMISSIONS`
  (default 0o644) and new directories that of
  `FILE_UPLOAD_DIRECTORY_PERMISSIONS`, as Django's `FileSystemStorage` does.
  Post-processing failures go to stderr.
- `{% static %}` fails the render when the storage cannot resolve the name,
  for example a name that a strict manifest lacks, as Django raises
  `ValueError`.
- Form widgets no longer escape a `forms.SafeHTML` attribute value or
  `Textarea` value a second time.
- The "invalid" message of `forms.DecimalField` for NaN and infinity gets the
  value as its `value` parameter.
- On SQLite, `Sum`, `Avg`, `StdDev` and `Variance` of a date, time or
  datetime fail with Django's error instead of returning a meaningless
  number: SQLite stores these values as text.
- The SQLite trunc functions report an unknown kind with Django's text,
  "Unsupported lookup type: '<kind>'".
- Generated migration files put `encoding/json`, `math` and `time` in their
  own import group and sort their dependencies.
- `migrations.Recorder.HasTable` caches a found tracking table, so a
  `Recorder` is not safe for concurrent use.
- `{% lorem %}` writes Django's text and takes Django's arguments.
- An unknown template tag fails with Django's message, "Invalid block tag
  on line N: 'x'. Did you forget to register or load this tag?".
- `urlize` quotes the links it makes as Django's `smart_urlquote` does: it
  lowercases the scheme and encodes the query string again. It does not
  link a URL longer than 2048 characters.
- A `{% for %}` loop whose items have the wrong number of values to unpack
  fails with Django's message.
- `{% querystring %}` keeps every value of a repeated parameter and drops
  the `None` items of a list.
- `{% ifchanged %}` keeps a separate state in each `{% include %}`.
- The `djangotest.Client` drops the body of a response to a HEAD request
  and of a 1xx, 204 or 304 response, as Django's test client does.
- `pluralize` treats an `orm.Decimal` as a number, `floatformat` returns a
  value with more than 200 digits unchanged, and `wordwrap` runs in linear
  time.
- `sqlsequencereset` for an app without models prints "No sequences
  found." to stderr, as Django does for an app with an empty models module.
- The help and usage of every command list `--no-color` and
  `--force-color`. A command leaves them out of its help with
  `SuppressedBaseArguments`.
- `forms.InitialFromStruct` leaves out the fields that are not editable, as
  Django's `model_to_dict` does. A parent link stays in.
- The form of a new model instance shows the default of a file field.
- `GetDisplay` of a null value returns the label of a `ChoiceOf(nil, label)`
  choice, as Django's `get_FOO_display` does.
- A `unique_for_date` check of a field that a multi-table child inherits
  queries the parent table.
- `{{ }}` rejects a variable name that starts with an underscore or that
  holds `+` or `-`, with Django's error messages. Templates that used such
  names fail to compile and need the name changed.
- The error for an unknown tag inside a block tag names the end tags that
  the parser expects, as Django's does.
- `admin.Register` panics for a `DisplayColumn` with both `Boolean` and
  `EmptyValue`, as Django's `@admin.display` raises a `ValueError`.
- **BREAKING**: `sessions.Record` embeds `sessions.BaseRecord`. Field access
  is unchanged, but a composite literal that names the fields must be
  written as `sessions.Record{BaseRecord: sessions.BaseRecord{...}}`.
- `migrations.WithSchemaEditor` inside an `Atomic` block of the same
  database joins its transaction in a savepoint. On SQLite it returns
  `ErrForeignKeyChecksEnabled` there unless `ConstraintChecksDisabled`
  turned the checks off before the block.
- The permission options of the user and group forms and admin pages read
  all their content types with one query.
- `migrations.FieldState.RelThroughFields` records the `through_fields` of a
  many-to-many field for the optimizer and the migration writer.
- Migration files group the imports of other modules after the standard
  library imports.
- Without `DEBUG`, the template engine now reads each template file once and
  keeps its source, as Django's cached loader does. Restart the server to see
  edited templates, or run with `DEBUG`.
- The `truncatechars`, `truncatewords`, `truncatechars_html` and
  `truncatewords_html` filters follow Django's `Truncator`: combining
  characters do not count, a text that fits exactly stays whole, and the
  HTML filters read markup like Python's `HTMLParser`.
- The `date` and `naturalday` filters return an error for a time specifier
  such as `H` on a date, where they printed the time of midnight.
- Save, model validation and `Model.PKOf` treat the zero value of a primary
  key as a key when the key is no auto field, relation or pointer and has no
  default, as Django treats only `None` as unset. An integer primary key of
  0 (`orm:"pk;type=int"`) now saves and loads. Saving an object with an
  empty string key now updates the row with that key or inserts it.

### Fixed

- The label of a model that a custom tag stored with
  `templates.TagContext.Set`, such as a flat page of `{% get_flatpages %}`
  in `{{ page }}`, printed without HTML escaping. It is now escaped, as in
  Django: `Set` converts the value as the values of the context are.
- `makemigrations` and `migrate` described an index on a descending field
  without its `-`, as `on field(s) published, created_at`. They now print
  `published, -created_at`, as Django does.
- With `Only`, a multi-table child that `SelectRelated` reaches from its
  parent returned the fields it inherits from that parent as deferred. It
  now loads the fields that the query loads of the parent, as Django does.
- A handler of `orm.OnM2MChanged` on a many-to-many field of a parent model
  did not hear the children that inherit the field by multi-table
  inheritance. It hears them now, as Django's receivers of the shared
  through model do.
- With database routers, the admin add, change, delete and list-editable
  views saved a model that the routers write to another database outside
  the view's transaction, so a failed save left partial changes. The views
  now run their transaction on the database the routers choose for writes
  of the model, as Django's `router.db_for_write` does.
- A template string literal with `\'` failed to parse. It now works as in
  Django.
- Saving an admin change page failed with "This field is required." on the
  rows of an inline that the user can only view. The admin now skips the
  validation of those rows, as Django does.
- The admin search kept the words after an unclosed quote together as one
  term, and split a word at a letter such as `à` or `Å`, whose UTF-8 bytes
  include 0xA0 or 0x85. It now splits the search text as Django's
  `smart_split` does.
- A negative duration of more than a day, such as -25h03m05s, was written
  as `-1 01:03:05` by form fields and serializers, which reads back as
  -22h56m55s. It is now written as `-2 22:56:55`, as Django writes it.
- The IPv6 validators accepted an address longer than 39 characters, such
  as an IPv4-mapped address with all its zeros written out. They now reject
  it, as Django does.
- `urlize` made a mailto link of words that Django's `EmailValidator`
  rejects, and did not link a URL whose host starts with a non-ASCII letter,
  such as `http://öäü.com/`.
- `striptags` ended a tag at a `>` inside a quoted attribute value and left
  the rest of the tag in the output. It now removes the whole tag.
- The `date` filter with `r` formatted a date without a time as midnight
  UTC. It now uses midnight in the default time zone, as Django does.
- The admin rejected a changelist filter through the parent link of a
  multi-table child as a disallowed lookup. It is now allowed.
- The admin delete confirmation did not list the rows of generic relations
  that the delete removes. `orm.CollectDelete` now follows generic
  relations.
- A migration with an infinite or NaN float default was written as invalid
  Go, and a NaN default made `makemigrations` detect a change on every run.
- `CreateModel` of a model whose primary key is a relation could come before
  the model it refers to in a generated migration.
- Adding a field with `default=uuid4` to a table with rows failed with "no SQL
  literal". The existing rows now get one generated UUID, as in Django.
- `orm.Many(...).Add`, `Set` and `Create` on an explicit through model fill a
  non-null text field of the through model without a default with `""`, and a
  binary one with empty bytes, as Django's `Field.get_default` does. Before,
  the insert failed with a NOT NULL error.
- The admin catch-all view redirected a path without its trailing slash
  even when the router had `AppendSlash` off. It now answers 404, as Django
  does with `APPEND_SLASH = False`.
- The 404 page of a path with invalid UTF-8, such as `/%E2%99%E2%99%A5/`,
  showed the broken bytes. It now shows them percent-encoded, as Django
  does: `/%25E2%2599%E2%99%A5/`.
- With Debug, the technical 500 page of a multipart request showed no POST
  data when the view had not parsed the form, and had no FILES section. It
  now shows the form values and a FILES section with the name and content
  type of each file. A JSON body gives no POST data.
- With Debug, the Request URL on the technical 500 page ignored
  SECURE_PROXY_SSL_HEADER and USE_X_FORWARDED_HOST. It now has the scheme
  and the host that Django shows behind a proxy. New
  `RecoverOptions.IsSecure` and `UseXForwardedHost`.
- Behind a proxy, `request.is_secure` and `request.scheme` in templates
  ignored SECURE_PROXY_SSL_HEADER, and `get_host` showed the Host header in
  place of the validated X-Forwarded-Host. They now follow both, and
  `get_full_path` escapes the path as Django does. New
  `middleware.RequestIsSecure`.
- Templates: a `{{ }}` tag with a no-break space or other Unicode white space
  next to its delimiters no longer fails to parse.
- ORM: on PostgreSQL, `contains` and the other text lookups on an IP address
  field matched the subnet mask: `submitted_from__contains="32"` matched
  every IPv4 address. They read the address through `HOST()`, as in Django.
- `orm.Label` of an unsaved instance showed its auto primary key as 0. It
  shows "None", as Django's "Default object (None)".
- ORM: on PostgreSQL, filtering a bool field with `1` or `"1"` failed with an
  encoding error. Bool and float lookup values convert as in Django's
  `get_prep_value`.
- ORM: `Field.Clean` accepted a non-numeric string for a decimal field and
  left date, time and duration strings unparsed. It parses them as Django's
  `to_python`.
- ORM: decimal `ToPython` kept every digit of a float. It rounds to
  `max_digits`.
- ORM: a named string type with choices rejected its own constants in
  validation.
- ORM: `orm.ManyValues` failed for an unsaved owner. It returns no keys.
- Validation messages showed a `[]byte` value as a list of numbers instead
  of `b'...'`.
- ORM: saving a multi-table child loaded with `Defer` or `Only` ran a
  `SELECT` for each table without a loaded field. The save now updates the
  tables of the loaded fields only, as Django does.
- ORM: `Annotate` on a `Values` queryset refused the name of a model field
  that the `Values` call did not select, such as `Values("pk")` and then
  `Annotate("num", ...)`. It now refuses only the keys of `Values`, as
  Django does.
- Auth: with a custom user model, the login page labeled the username field
  "Username", cut it at 150 characters and said "username" in the invalid
  login error. It now uses the verbose name and the maximum length of the
  username field of the user model. The admin login page does the same, and
  marks the labels of its fields with the CSS class "required".
- Admin: with `auth.AllowAllUsersModelBackend`, an inactive staff user who
  tried to log in to the admin got the error of a wrong password. The error
  now says that the account is inactive.
- Admin: auth views rendered with the registration templates of the admin
  showed an empty site name in the page title and header, because only the
  admin views set it. The templates now fall back to "Django site admin" and
  "Django administration", as Django's do.
- Auth: `orm.FullClean` and the model forms of `User` and of models that
  embed `AbstractUser` kept the username and the email as given. They now
  normalize both, as Django's `clean` does: the username to NFKC and the
  domain of the email to lowercase.
- Auth: `CreateModelSuperuser` with `is_staff` or `is_superuser` set to false
  created a user that was no superuser. It now fails with "superuser must
  have is_staff=True" or "superuser must have is_superuser=True".
- Serializers: a foreign key to a model with a UUID primary key was written
  to JSON as a list of 16 numbers, which `loaddata` refused. It is now
  written as the text of the UUID, as Django does.
- Forms: on a `ModelForm` with an instance, and so on the admin change form,
  the select of a foreign key to a model with a string or UUID primary key
  showed no option as selected. Saving the form unchanged then failed as
  required or cleared the relation. The select now shows the related row as
  selected.
- ORM: on SQLite, datetimes saved with different UTC offsets sorted and
  compared by their text, not by their instant, so `OrderBy` and lookups such
  as `__gt` could return the wrong rows. A datetime field read back in the
  local time zone of the process on PostgreSQL and in its saved offset on
  SQLite. The ORM now writes and reads datetimes in UTC on both backends, as
  Django does with `USE_TZ`. Rows written before the upgrade with another
  offset keep their stored text until they are saved again.
- Admin: a disabled field of the change form, such as a field that
  `FormOptions` disables, was saved empty when the form was submitted. The
  change view now gives the form the stored values as initial data, so a
  disabled field keeps its value.
- auth: a user row with a NULL `last_login`, which Django writes for a user who
  never logged in, failed to load. It now loads with a nil `LastLogin`.
- Admin: a duplicate value of a unique field on the add or change page gave a
  500 error; the field now shows the error. The admin form runs the model
  validation as Django's `ModelForm` does, so an inline's clean also sees the
  posted values of the parent row.
- `is_active` is now enforced across authentication, mirroring Django's
  `ModelBackend`: an inactive user is rejected at admin login, holds no
  permissions (even a superuser), and is treated as anonymous when resolved from
  the session, rather than staying authenticated until the session expires.
- CSRF protection now verifies the request origin on unsafe methods before the
  token, like Django: an `Origin` header must match the host, falling back to a
  strict `Referer` check over HTTPS.
- ModelForm foreign-key `<select>` now offers Django's empty `---------` option,
  so a nullable relation can be cleared and an unset relation is no longer
  silently saved as the first related row.
- `auto_now`/`auto_now_add` fields are excluded from the ModelForm (non-editable
  in Django) instead of rendered as editable, soon-overwritten inputs.
- The process-global `{% url %}` resolver is now race-free (guarded behind
  `SetURLResolver`/`URLResolverFunc`) rather than a plainly-mutated package var.
- The admin no longer runs a full-table foreign-key option query for fields
  excluded from the form.
- A change in the admin did not update `auto_now` fields and did not send
  `pre_save` and `post_save`. The change view now saves through `Save`, as
  Django's `save_model`.
- `ModelForm.Save` of an existing object did not store a newly uploaded
  file, did not update `auto_now` fields and did not send `pre_save` and
  `post_save`. It now saves the object through the ORM's `Save`, as Django's
  `ModelForm.save` calls `Model.save`.
- Case-insensitive lookups such as `icontains` were case-sensitive on
  PostgreSQL. They now ignore case on both databases. A `%` or `_` in the value
  of `contains`, `startswith` or `endswith` matched any character; LIKE
  wildcards are now escaped.
- A template that made pongo2 panic now returns an error.
- `templates.MarkSafe("")` in a map or a slice was true in `{% if %}`. It is
  now false, as an empty string is.
- A savepoint that was rolled back was not released. It is now released.
- On PostgreSQL, a larger `max_length` rewrote the whole table: `AlterField`
  now adds `USING` only when the base type changes. `RemoveField` no longer
  drops dependent objects with `CASCADE`, and `RemoveIndex` uses
  `DROP INDEX IF EXISTS`, as Django does.
- On PostgreSQL, a form showed a date and time in the server's local time
  zone, so saving the form unchanged could move the value. A `DateTimeField`
  now shows its value in UTC, the time zone in which it reads the input.
- `ModelForm.WithInstance(nil)` left the form without an instance. It now
  edits a new instance, as Django's `instance=None` does.
- A model form failed with "cannot assign" when a form field cleaned to a
  value other than a string for a text model field, such as a list. The
  field now stores the string form of the value, as Django's `CharField`
  does. `forms.PopulateStruct` also keeps a related instance on the relation,
  so a parent that is saved after the form was cleaned saves with its key.
- A `ModelChoiceField` over a model whose primary key is a one-to-one field
  used the printed relation as the value of its options. It now uses the
  primary key of the related row.
- Admin: confirming the delete page of an object that protected rows block
  answered 500 Internal Server Error. The page now shows "Cannot delete" with
  the protected objects, also after a POST. A user without the delete
  permission of a model that the deletion cascades to gets 403 Forbidden on
  the POST, and protected objects of such a model count toward the missing
  permissions, as in Django.
- Admin: an object whose label is empty or only whitespace showed as an empty
  link in the changelist, the breadcrumbs, the delete page and the messages.
  It now shows "-", as in Django. The breadcrumbs cut a long label after 18
  words.
- Admin: the changelist escaped a `DisplayColumns` value of type
  `template.HTML`, so a column built with HTML showed its tags as text. It
  now shows the HTML, as Django shows a `SafeString`. A column whose value is
  a date or a time no longer wraps, as in Django.
- ORM: a filter that compared a text field with an integer, such as
  `Filter("title", 9)`, failed on PostgreSQL with "unable to encode". The
  integer is now sent as its text, as Django's `CharField.get_prep_value`
  does.
- ORM: a filter on an annotation whose name holds `__`, such as the default
  name `links__sum` in `Filter("links__sum__isnull", true)`, failed with
  "unsupported lookup". It now finds the annotation, as Django does.
- ORM: `BulkCreate` stored a foreign key that held a parent saved after the
  child was built as NULL, and accepted a parent that was never saved. It now
  takes the primary key of the saved parent and rejects an unsaved one with
  Django's "bulk_create() prohibited to prevent data loss" error.
- ORM: an annotation of `orm.Value` that held an `orm.Decimal`, `orm.Date`,
  `orm.Time` or `orm.UUID` read back as a string. It now reads back as its Go
  type. An `orm.Value` that held a `netip.Addr` failed on SQLite with
  "unsupported type netip.Addr"; it is now sent as its text.
- contenttypes: two processes that created the content type of a model at the
  same moment could leave two rows for it, because the `django_content_type`
  table had no unique constraint on (`app_label`, `model`). The table now has
  Django's constraint. Run `makemigrations` and `migrate` after the upgrade.
- Validators: `EmailValidator` rejected an address with a dotless ı or a
  dotted İ in the part before the @, such as "mıke@example.org", which Django
  accepts: Python's case-insensitive match lets `[A-Z]` match these letters.
  Such addresses now validate, in forms and in model fields.
- Templates: `{% url 'name' as var %}` failed the render when no URL resolver
  was configured, for example on an `AdminSite` outside an application. It
  now sets the variable to an empty string, as for any name that does not
  reverse.
- Forms: a `ModelChoiceField` or `ModelMultipleChoiceField` kept the rows of
  its first query for the life of the form, so a second render of the same
  form did not show a row created in between, and validation loaded every row
  of the queryset. Each render now queries the options, and validation
  queries only the submitted keys, as in Django. A submitted key with spaces
  around an integer, such as " 5 ", now selects its row as in Django.
  `WithContext` no longer queries the database.
- Admin: the change, delete, history and password pages opened rows that
  `GetQuerysetFilter` hides from the changelist. They now treat such a row
  as missing, as Django does for rows outside `get_queryset`.
- Auth: `SyncPermissions` named the default permissions of a model with
  `Meta.VerboseName` after its type name, such as "Can add named report"
  for `NamedReport`. The names now use the verbose name, as Django's
  `verbose_name_raw`. `SyncPermissions` creates missing permissions only,
  so permissions that exist keep their old names.
- Ordering by `pk` on a model whose primary key is a one-to-one field
  ordered by the `Meta.Ordering` of the related model. It now orders by the
  key column, as Django's `find_ordering_name` does for `pk`.
- `RelatedManager.Remove` of a reverse foreign key skipped an object whose
  foreign key held another owner without an error. It now returns an error
  that matches `orm.ErrDoesNotExist`, "<object> is not related to <owner>.",
  and changes no row, as Django's `remove()`.
- Admin: with a custom user model, the page that sets the password of a
  user answered 404. It now sets the password of a user of any user model
  and redirects to the change page of that user.
- Generic form views answered an empty or truncated multipart body with 400
  Bad Request. They now see no values and no files, as Django's
  `MultiPartParser` does.
- `files.FileSystemStorage` failed with Go's "not a directory" error when a
  file had the name of the directory of a new file. The error now has
  Django's message, "<directory> exists and is not a directory.", and still
  matches `syscall.ENOTDIR`.
- Admin: the add and change pages, their inlines and the changelist of
  `ListEditable` dropped uploaded files, so a required file field failed
  with "This field is required." The change form is now sent as
  `multipart/form-data` when the form or an inline has a file input (the
  `has_file_field` context variable), and the admin binds the uploaded files
  of all these forms, as Django passes `request.FILES`.
- On PostgreSQL, `lt` and `gte` with a float on an integer field truncated
  the float, so `Filter("year__lt", 1942.5)` left out 1942. The float now
  rounds up, as in Django.
- On PostgreSQL, `Cast` of a boolean to `KindInt` or `KindSmallInt` failed
  with "cannot cast type boolean to bigint". It now casts through
  `integer`.
- On SQLite, a filter of decimal arithmetic against a decimal, such as an
  annotation `orm.F("price").Add(1)` filtered on `orm.MustDecimal("31")`,
  matched no row. The arithmetic is now cast to `NUMERIC`, as Django does.
- An annotation of a many-to-many field after a second `Filter` on that
  relation, such as `F("friends__name")` after `Filter("friends__age", 29)`,
  read the join of the first `Filter`. It now reads the join of the most
  recent one, as in Django.
- A date field lost the date 0001-01-01, Django's `date.min`: a save wrote
  NULL on SQLite and failed on PostgreSQL with "invalid input syntax for
  type date", and `Filter("when__year", 1)` panicked. `ParseDate`, the scan
  of a date and `Dates` now keep that date.
- A text value for an integer field or an integer transform, such as
  `Filter("when__day", "31")`, matched no row on SQLite. The value is now
  converted to an integer, as Django's `IntegerField.get_prep_value` does,
  and text that holds no integer fails with "Field 'x' expected a number
  but got 'abc'".
- A filter on an integer field with a value outside the range of its column
  failed: on PostgreSQL with "unable to encode -32769 into binary format for
  int2" for a small integer field, and on SQLite with "unsigned value
  exceeds int64 range" for a `uint64` above the int64 range. `exact`, `gt`,
  `gte`, `lt` and `lte` with such a value now match no row or every row
  without a query, as Django's `IntegerFieldOverflow` lookups do.
- A slice, map, struct or complex number as the value of an integer field
  in `Filter` or `Update` failed in the driver with "unsupported type". It
  now fails with "Field 'x' expected a number but got []int{}".
- `Field.Clean` of an integer field returned text such as `"2"` unchanged
  and let text that holds no integer, such as `"a"`, pass. It now converts
  the text to an integer first, and such text fails with "“a” value must be
  an integer.", as in Django.
- An integer field with a stricter `MinValueValidator` or
  `MaxValueValidator` in `Meta.Validators` reported two errors for a value
  beyond both limits, one of them for the range of the field. It now
  reports only the stricter limit, as Django does.
- The admin change form and inline forms listed every row of the related
  model in a foreign key or many-to-many field whose rows
  `forms.WithQuerySet` in `FormOptions` restricts, and replaced the options
  of a relation field that `forms.WithFormField` declares. They now keep
  the rows of the queryset and the options of the declared field, as
  Django's admin keeps the querysets and the fields of a form class.
- `forms.FromInstance` ignored `forms.WithQuerySet`: the field showed only
  the empty option until `SetChoices` filled it. The field now reads its
  rows from the queryset.
- A field whose attribute name is the attname of another field of the
  model or of a parent, such as `FkID` next to the foreign key `Fk`,
  registered when a `column=` tag kept the columns apart, and lookups such
  as `fk_id` then found either field. Without the tag, registration failed
  with "duplicate column". Registration now refuses both with Django's
  message (`models.E006`).
- `check` did not report a many-to-many field to a model that is not
  registered, such as an abstract model. It now reports it as for a foreign
  key (`fields.E300`).
- `check` did not report a choice value in a named group that does not fit
  `max_length` (`fields.E009`). It now reads the values of the groups.
- A migration that changed the type of a primary key left the key column of
  an auto-created many-to-many table with the old type. On PostgreSQL the
  join table now gets the new type; on SQLite it is rebuilt with it.
- On SQLite a filter that compared an `ExpressionWrapper` with a
  `KindDecimal` output, such as `ExpressionWrapper(Value(1), Field{Kind:
  KindDecimal})`, with a decimal matched no row. The wrapper is now cast to
  NUMERIC, as in Django.
- An `ExpressionWrapper` of a `Value` with a `KindJSON` output as the result
  of a `Case` in `Update` failed on PostgreSQL with "column is of type jsonb
  but expression is of type text". The value is now cast to jsonb. A
  wrapper of `Value(nil)` is now JSON null, as Django's `Value(None,
  JSONField())`, and no longer SQL NULL, so a key lookup with it matches a
  key that holds null.
- `Update` with a value that reads a field of a parent model now fails with
  Django's message, "Joined field references are not permitted in this
  query".
- On PostgreSQL a distinct query ordered by an expression with a value,
  such as `OrderBy(orm.Coalesce("first_name", orm.Value(""))).Distinct()`,
  failed with "for SELECT DISTINCT, ORDER BY expressions must appear in
  select list". The ordering now refers to the selected expression by its
  position.
- `validators.PyRepr` and the error messages that quote a name with it, such
  as those of indexes and database functions, wrote a string with a single
  quote as `'o\'ption'` and kept tabs and newlines unescaped. A string is now
  written as Python's `repr()` writes it: `"o'ption"`, `'optio\tn'`.
- Prefetching a foreign key or a one-to-one relation sorted its query by the
  default ordering of the related model, or by the ordering of a `Prefetch`
  queryset, although each instance gets one object. The query now has no
  ORDER BY, as in Django, unless the queryset is sliced, has DISTINCT ON
  fields or locks its rows.
- `OrderBy`, `Values` and `F` failed with "cannot resolve keyword" on a
  transform after a foreign key, such as `"date__month"` where `date` is a
  foreign key to a model with a datetime primary key. The transform now
  applies to the foreign key column, read with the type of the target key,
  as in Django.
- A condition across a many-to-many or reverse foreign key relation under two
  negations, such as `Exclude(orm.Not(orm.Q("tags__name", "t1")))`, joined
  the relation and returned a row once per matching related row. Any
  negation on the branch now turns the condition into an EXISTS subquery, as
  Django does, so each row comes back once.
- A negative `Limit` returned every row and a negative `Offset` was ignored.
  Both now fail with "negative indexing is not supported" when the query
  runs, as Django refuses a negative index.
- `Update` with an unsaved instance as the value of a foreign key failed
  with the message of a related filter. It now fails with Django's
  "Unsaved model instance <...> cannot be used in an ORM query."
- A filter on a relation with an instance of a proxy of the related model,
  or of a model that inherits from it or that it inherits from, failed with
  "cannot query". The instance now matches by its primary key, as in Django.
  An instance of an unrelated model fails with Django's message
  `Cannot query "<object>": Must be "<Model>" instance.`
- A filter on a relation with a QuerySet of an unrelated model, such as
  `Filter("objecta__in", orm.Query[ObjectB](db))`, compared the primary keys
  of the two models. It now fails with Django's message `Cannot use QuerySet
  for "ObjectB": Use a QuerySet for "ObjectA".` A `Values` or `ValuesList`
  queryset is not checked.
- A Filter or Exclude across the through model on the QuerySet of a
  many-to-many manager, such as
  `orm.Related[Company](db, alex, "employers").Filter("employment__title", "Engineer")`,
  read the through rows of every owner, so it returned companies where
  another person had that title. The first Filter or Exclude after the
  manager now reuses the join of the manager to the through table, as
  Django's related managers do, and reads only the rows of the owner.
- `OrderBy` on a foreign key to the model itself, such as `OrderBy("parent")`,
  sorted by the key column, not by the default ordering of the parent. It now
  sorts by the `Meta.Ordering` of the related model, as Django does. A
  default ordering that loops through relations, such as a model ordered by
  `y` whose related model is ordered by `x` back to it, no longer stops the
  loop silently: the query fails with Django's FieldError "Infinite loop
  caused by ordering."
- A sliced subquery with `Distinct` and an `OrderBy` on a column it does not
  select, such as `Filter("id__in", cats.Distinct().OrderBy("name").Limit(2))`,
  failed with "sub-select returns 2 columns". The subquery now selects its
  column from a derived table, as Django does.
- `SelectRelated` of a multi-table child from its parent, such as
  `SelectRelated("childobjecta")` on `ObjectA`, joined the table of the
  parent a second time to read the inherited fields. It now reads them from
  the parent row that the query already selects, as Django does.
- The error for a value that is not a number in a filter on an integer field
  or a foreign key, such as `Filter("author", "abc")`, now has Django's text
  `Field 'id' expected a number but got 'abc'.` and names the key field of
  the related model for a foreign key.
- `PrefetchRelated` of a reverse relation that a multi-table child inherits
  from its parent, such as `PrefetchRelated("addresses")` on `AuthorWithAge`,
  failed with "Cannot find 'addresses'". `PrefetchRelated` of the reverse
  parent link, such as `"authorwithage"` on `Author`, failed with "has no
  authorwithage". Both now prefetch, as in Django.
- A multi-table child loaded with `SelectRelated` from its parent, such as
  `Query[Author](db).SelectRelated("authorwithage").PrefetchRelated("first_book")`,
  ran a query for each foreign key or many-to-many relation that the query
  prefetched on the parent. The child now reads the objects that the parent
  holds, as Django does. `Add`, `Remove`, `Set` and `Clear` on the
  many-to-many manager of the child also clear the prefetched list of the
  parent, so the next read sees the change.
- The `PrefetchRelated` lookups of a default manager, such as a manager whose
  queryset prefetches `"qualifications"`, ran once per object when a reverse
  foreign key or many-to-many prefetch used that manager. They now run once
  for all objects, after the related rows, as in Django.
- `CheckConstraint.Validate` of a multi-table child that has no row yet read
  its parent link as 0, so a condition such as
  `Q("product_ptr_id__isnull", false)` held. The parent link of such a child
  is now NULL, as in Django.
- A filter through a `GenericRelation` whose related model is a multi-table
  child, such as `Filter("tags__value", 1)` where the tags are a child of
  `TaggedItem`, failed with "no such column: ...object_id". The query now
  joins the parent table that holds the object ID and the content type, then
  the child, as Django does. The same holds for the related query name of
  such a relation.
- A row that the reverse foreign key manager of `RelatedSet` loaded ran a
  query when code read its foreign key back to the owner, and returned a
  copy of the owner. The row now holds the owner itself, so
  `child.Parent.Fetch` runs no query, as Django's known related objects do.
  A row of `And`, `Or` or `Xor` of such querysets holds the owner of the
  manager of either side.
- A migration that added a non-null blank binary field to a table with rows
  failed with "cannot add the non-nullable field". The existing rows now get
  the empty byte string, as Django's effective default gives them.
- On PostgreSQL, a migration that changed the data of a foreign key column
  and then altered the column, dropped its foreign key, created an index on
  it or made a column not null failed with "pending trigger events". The
  schema editor now runs the deferred checks of the affected constraints
  first, as Django's `SET CONSTRAINTS ... IMMEDIATE` statements do.
- A table name that was already quoted, such as `"table_author"` or
  `"schema"."table"` in `Meta.Table`, got a second pair of quotes, so the
  database created a table whose name contained the quotes. Such a name is
  now used as is, as Django's `quote_name` does. Index and constraint names,
  also those of `orm.CreateIndexName`, leave out its quotes and namespace.
- On SQLite, an `AlterModelTable` that changed only the case of the table
  name failed with "there is already another table or index with this
  name". It now does nothing, as in Django, because SQLite ignores the case
  of table names.
- On PostgreSQL, a migration that removed `db_index` from a field left the
  index of the column in place when its name differed from the derived one,
  for example an index created by hand. The schema editor now drops every
  plain single-column index of the column except those of `Meta.Indexes`,
  as Django does.
- An `AlterField` that added or removed the through model of a many-to-many
  field dropped or created the join table, so its rows were lost. It now
  fails with Django's "they are not compatible types" error, as does an
  `AlterField` that turns a many-to-many field into another field. Make such
  a change with a `RunSQL` whose `StateOperations` hold the `AlterField`.
- On PostgreSQL, an `AlterField` that removed `Unique` from a field, or
  turned a positive integer field into another integer field, also dropped
  a unique or check constraint of `Meta.Constraints` on the same column. It
  now leaves the constraints of `Meta.Constraints` in place, as Django does.
- An aggregate query whose filter mixed a condition on an aggregate with one
  on a multi-valued relation, such as
  `Q("authors__in", qs).Or(Q("authors__count__gt", 2))`, returned wrong rows,
  because the `GROUP BY` left out the columns that the `HAVING` clause reads.
  It now groups by them, as Django does.
- `Annotate` with a bare aggregate and a named annotation of its default
  name, such as `Annotate(orm.Avg("age"), "age__avg", orm.Avg("age"))`,
  silently kept one of the two. It now fails with Django's error "the named
  annotation 'age__avg' conflicts with the default name for another
  annotation".
- Creating a child model under multi-table inheritance whose parent's
  primary key has a default, such as a UUID key with `default=uuid4`, ran an
  UPDATE of the parent table before the INSERT. It now inserts directly, as
  Django does.
- `Add` and `Remove` on a many-to-many relation whose through model has a
  foreign key with `to_field` to a nullable field, such as a `*string` key,
  failed with a foreign key error or removed nothing.
- A many-to-many manager of an unsaved object whose `to_field` key is set
  inserted through rows for an object without a row. It now fails with
  Django's error "'Car' instance needs to have a primary key value before a
  many-to-many relationship can be used". An object whose `to_field` key is
  nil gets Django's error `"<Car: None>" needs to have a value for field
  "make"`, and adding such an object gets Django's "Cannot add" error that
  names the object and the field.
- Queries on a many-to-many relation whose through model is a child under
  multi-table inheritance, with a foreign key that it inherits from its
  parent, failed with a "no such column" error. The manager, filters across
  the relation and `PrefetchRelated` now join the table of the parent.
- Reading a child model under multi-table inheritance whose parent has a
  UUID primary key failed with "cannot scan orm.UUID into UUID".
- On SQLite, a pattern lookup on a UUID field with an expression as its
  value, such as `Filter("field__contains", orm.F("value"))`, missed rows
  when the value had hyphens. It now strips them.
- A choice field of a named integer or string type with a `String` method,
  such as an enumeration, rendered the `String` text as the option value and
  selected no option for the stored value.
- A model registered as an instance of a generic struct, such as
  `&GenericModel[int]{}`, kept the type arguments in its name, label and
  table (`app_genericmodel[int]`). The model is now named after the struct, as
  Django names a `typing.Generic` model after its class. Run
  `makemigrations` for an app that has such a model.
- A request with a malformed CSRF cookie to a view wrapped in
  `csrf.Middleware` got two CSRF cookies with different secrets, one from
  the middleware of the default stack and one from the inner middleware. The
  inner middleware now uses the state of the outer one and checks only a
  request that the outer one did not accept, as Django's
  `csrf_processing_done` does.
- The `APPEND_SLASH` redirect of a URL whose query string holds non-ASCII
  characters had the raw bytes in its `Location` header. The query string is
  now percent-encoded, as in Django.
- `orm.Field.Clean` of a boolean or float field passed text through
  unchecked, so `Clean("fõo", nil)` gave no error. The text is now converted
  as Django's `to_python` does, and text that is no boolean or float gives
  Django's `invalid` (or `invalid_nullable`) message.
- The auth views (login, logout, password change, password reset and its
  confirm page), the admin login and `request.POST` of the request context
  processor ignored a multipart form body, so a multipart login failed. They
  now read the form with `files.ParseForm`, so a form over the
  `DATA_UPLOAD_*` limits also gets 400.
- The admin delete view did not hold its form to the `DATA_UPLOAD_*` limits
  without the CSRF middleware. The add, change and delete views now answer
  a form that `files.ParseForm` refuses with 400 before anything else, and
  read the last `_to_field` value, as Django does.
- A multipart body without a boundary or with a broken Content-Type gave a
  500 response. It now gives a 400 response, logged as "Bad request (Unable
  to parse request body): path". The error wraps the new
  `files.ErrMultiPartParser`.
- The admin filter of a foreign key with `to_field` used the primary key of
  the related model in its choices. It now uses the referenced field, as
  Django does: `?department__code__exact=DEV`. Before, a changelist link
  with that lookup got a 400 response.
- The admin showed the password hash of a custom user model as plain text
  in the changelist. It now shows the summary of the hash for every model
  that implements `auth.BaseUser`, as it did for `auth.User`.
- The admin showed a JSON field in a changelist in Go's notation, such as
  `map[a:b]`. It now shows the JSON text, such as `{"a": "b"}`, and an empty
  list or object as the empty value.
- Changelist columns of a `DisplayColumn` showed `true` and `false` for a
  bool and Go's notation for a slice. They now show `True` and `False`, and
  the items of a slice separated by commas, as Django does; an empty slice
  or map shows the empty value.
- A foreign key or one-to-one key could not refer to a row whose text
  primary key is `""`: the save failed with the unsaved related object
  error, and the key `""` read from the database was unset. The key `""`
  of an object of `SetObject` or of a loaded row now stays a key, as in
  Django. `SetKey("")` still unsets the relation.
- `json_script` ignored the `MarshalJSON` method of a map or slice type and
  wrote its elements instead, so a `json.RawMessage` came out as a list of
  numbers. It now writes what `MarshalJSON` returns, still with `<`, `>` and
  `&` escaped, as Django's `json_script` writes the JSON of a custom
  encoder.

### Security

- The admin answers 400 Bad Request when the `_to_field` parameter of a
  changelist, add, change or delete page names a field other than the primary
  key that no relation of a registered model or of an inline refers to, as
  Django's `DisallowedModelAdminToField` does. The autocomplete view answers
  403 Forbidden for such a field. A field that only a generic relation refers
  to is never allowed.
- A value printed in a template through its `String` method was not
  HTML-escaped. Model instances, the post titles of the example and any other
  type with a `String` method are now escaped. Mark trusted HTML with
  `templates.HTMLer` or `html/template.HTML`.
