# Djan-Go-Go

[![Go Reference](https://pkg.go.dev/badge/github.com/oliverhaas/djangogo.svg)](https://pkg.go.dev/github.com/oliverhaas/djangogo)
[![CI](https://github.com/oliverhaas/djangogo/actions/workflows/ci.yml/badge.svg)](https://github.com/oliverhaas/djangogo/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/oliverhaas/djangogo)](https://goreportcard.com/report/github.com/oliverhaas/djangogo)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Djan-Go-Go is a port of Django 6.0.3 to Go. A model is a Go struct with `orm`
tags. The same model metadata drives the ORM, the migrations, the forms and
the admin. A project compiles to one static binary without Python and runs on
SQLite or PostgreSQL.

Djan-Go-Go is a proof of concept. Its API is unstable and changes between
commits. [Differences from Django](docs/differences-from-django.md) lists what
works differently.

## Quickstart

Declare a model. An integer field named `ID` becomes the primary key, and
`orm` tags set column types and constraints:

```go
type Post struct {
	ID        int64
	Title     string `orm:"max_length=200"`
	Body      string `orm:"type=text"`
	Published bool
	CreatedAt time.Time
}
```

Register the model and open a database:

```go
reg := orm.NewRegistry()
reg.Register(&Post{})
reg.Resolve()
reg.Freeze()

sdb, _ := sqlite.Open("blog.sqlite3")
db := orm.NewDB(sdb, sqlite.New(), reg)
```

Make and apply the migrations with the command line of `djangogo.New`:

```console
go run . makemigrations
go run . migrate
```

Query:

```go
posts, _ := orm.Query[Post](db).
	Filter("published", true).
	OrderBy("-created_at").
	All(ctx)

post, _ := orm.Query[Post](db).Get(ctx, "id", 1)
```

Add the model to the admin:

```go
site, _ := admin.NewAdminSite(db)
admin.Register[Post](site, admin.ModelAdmin{
	ListDisplay: []string{"ID", "Title", "Published"},
	Ordering:    []string{"-id"},
})
router := urls.NewRouter(site.Routes()...)
```

[`examples/blog`](examples/blog) is a complete application with public pages
and the admin: `go run ./examples/blog`.

`startproject` and `startapp` create a project or an app from the built-in
template, or from your own with `--template`. A template is a Go
`text/template` with the delimiters `[[` and `]]`; the
[`scaffold`](https://pkg.go.dev/github.com/oliverhaas/djangogo/scaffold)
package documents the details.

## Packages

The framework packages are at the top level. The apps of `django.contrib` are
under `contrib/`.

| Package | Content |
| --- | --- |
| `conf` | Typed settings and their validation at startup. |
| `apps` | The app registry and the `Config`/`ModelProvider` app contracts. |
| `manage` | The command dispatcher and its shell completion. |
| `manage/commands` | The built-in commands: `migrate`, `runserver`, `createsuperuser`, `collectstatic` and the others. |
| `orm` | Model metadata, the registry and the generic `Query[T]` builder. |
| `orm/backends` | The `sqlite` and `postgres` dialects. |
| `migrations` | Autodetection, migration files, the runner and the recorder. |
| `serializers` | Model instances to and from JSON, JSON Lines, XML and YAML, for `dumpdata` and `loaddata`. |
| `dispatch` | Signals. |
| `csrf` | The CSRF middleware. |
| `csp` | Content Security Policy headers, nonces and per-view policies. |
| `signing` | Signed values and signed cookies with Django's signatures. |
| `urls` | Routes, the router, reverse of named routes and IRI/URI conversion. |
| `views` | Response helpers, the generic views and the date-based archive views. |
| `templates` | A pongo2 engine with Django's tags and filters. |
| `forms` | Form fields, widgets, file uploads, `ModelForm` and formsets. |
| `validators` | Django's validators and `ValidationError`. |
| `timezone` | The default time zone and the current time zone of a request. |
| `scaffold` | The templates of `startproject` and `startapp`. |
| `feedgenerator` | RSS 2.0, RSS 0.91 and Atom 1.0 feeds. |
| `mail` | Email messages and the SMTP, console, file, locmem and dummy backends. |
| `tasks` | Background tasks with the immediate and dummy backends. |
| `files` | File storages, uploaded files and upload handlers. |
| `middleware` | Host validation, security headers, X-Frame-Options, gzip and error pages. |
| `httpcache` | Cache-Control, Vary and ETag headers and conditional GET. |
| `checks` | The system checks of the `check` command. |
| `djangotest` | The test client, Django's assertions and test databases. |
| `fidelity` | Tests that compare the output with Django's. |
| `contrib/admin` | The admin site. |
| `contrib/admindocs` | Admin pages that document the models, views and template tags. |
| `contrib/auth` | Users, groups, permissions, password hashing and the login views. |
| `contrib/contenttypes` | Content types of the installed models. |
| `contrib/flatpages` | HTML pages stored in the database. |
| `contrib/messages` | One-time messages in a signed cookie or the session. |
| `contrib/redirects` | Redirects of old paths. |
| `contrib/sessions` | Sessions in signed cookies, the database or files. |
| `contrib/sitemaps` | XML sitemaps and sitemap indexes. |
| `contrib/sites` | The `Site` model and the current site of a request. |
| `contrib/staticfiles` | Static file finders, `collectstatic`, `findstatic` and debug serving. |
| `contrib/syndication` | RSS and Atom feed views. |

## Django fidelity

The tests in `fidelity/` compare the output of Djan-Go-Go with golden files
that Django 6.0.3 writes: rendered templates, query SQL, migration SQL and
mail headers. The tests run without Python. `go generate ./fidelity/...`
writes the golden files again. The
[`fidelity`](https://pkg.go.dev/github.com/oliverhaas/djangogo/fidelity)
package documents the cases and the known divergences.

## Testing

```console
go test ./...
```

The PostgreSQL tests run when `DJANGOGO_TEST_POSTGRES_DSN` points to a
database:

```console
DJANGOGO_TEST_POSTGRES_DSN="postgres://user:pass@localhost:5432/djangogo?sslmode=disable" go test ./...
```

Djan-Go-Go needs Go 1.26 or later. The `Makefile` has the targets `test`,
`cover`, `vet` and `lint`.

`djangotest` is the Go form of `django.test`: a test client with cookies,
sessions, login and CSRF checks, Django's assertions, query capture, the mail
outbox and a private database per test. `EachDB` runs a test on SQLite, and
also on PostgreSQL when the DSN is set:

```go
func TestCreatePost(t *testing.T) {
	djangotest.EachDB(t, []any{&Post{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		djangotest.AssertEqual(t, orm.Query[Post](db).Create(ctx, &Post{Title: "Hello"}), nil)

		n, _ := orm.Query[Post](db).Count(ctx)
		djangotest.AssertEqual(t, n, int64(1))
	})
}
```

[`djangotest/doc.go`](djangotest/doc.go) maps Django's test API to the Go
functions.

A test ported from Django is in a file named `django_<area>_test.go`, and its
doc comment names the source: `// Ported from Django: tests/<file>.py::<Class>.<test>`.
The Django test suites that need a package of their own are in `tests/`.

## License

[MIT](LICENSE). The ported tests derive from Django's test suite, which has
the BSD 3-Clause license: see [LICENSE-DJANGO](LICENSE-DJANGO).
