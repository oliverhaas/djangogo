package conf

import (
	"io/fs"
	"regexp"
	"time"
)

// Session engines accepted by Settings.SessionEngine.
const (
	// SessionEngineDB stores sessions in the database (Django's default,
	// django.contrib.sessions.backends.db).
	SessionEngineDB = "db"
	// SessionEngineFile stores each session in a file of SessionFilePath
	// (django.contrib.sessions.backends.file).
	SessionEngineFile = "file"
	// SessionEngineSignedCookies stores the session data in a signed cookie
	// (django.contrib.sessions.backends.signed_cookies).
	SessionEngineSignedCookies = "signed_cookies"
)

// Message storages accepted by Settings.MessageStorage.
const (
	// MessageStorageFallback keeps the messages in a signed cookie and the
	// ones that do not fit there in the session (Django's default,
	// django.contrib.messages.storage.fallback.FallbackStorage).
	MessageStorageFallback = "fallback"
	// MessageStorageCookie keeps the messages in a signed cookie and drops
	// the oldest ones that do not fit
	// (django.contrib.messages.storage.cookie.CookieStorage).
	MessageStorageCookie = "cookie"
	// MessageStorageSession keeps the messages in the session
	// (django.contrib.messages.storage.session.SessionStorage).
	MessageStorageSession = "session"
)

// Static file storages accepted by Settings.StaticFilesStorage.
const (
	// StaticFilesStorageStatic copies the static files into StaticRoot as
	// they are (Django's default,
	// django.contrib.staticfiles.storage.StaticFilesStorage).
	StaticFilesStorageStatic = "static"
	// StaticFilesStorageManifest also writes a copy of each file with the
	// hash of its content in the name and a manifest of the names, which
	// {% static %} then resolves
	// (django.contrib.staticfiles.storage.ManifestStaticFilesStorage).
	StaticFilesStorageManifest = "manifest"
)

// DefaultDatabaseAlias is the alias of the database used when none is named
// (Django's DEFAULT_DB_ALIAS).
const DefaultDatabaseAlias = "default"

// Settings is the typed configuration of a project.
type Settings struct {
	// Debug turns on the technical error pages, static file serving, the
	// localhost host defaults and the debug log of the SQL statements
	// (DEBUG, default false). Without it, the errors of requests are mailed
	// to Admins.
	Debug bool `env:"DEBUG"`
	// InternalIPs are the addresses of the developers' machines (INTERNAL_IPS):
	// the debug context processor sets debug for their requests, and the mail
	// about an error of their request says "internal IP".
	InternalIPs []string `env:"INTERNAL_IPS"`
	// SecretKey signs sessions and tokens (SECRET_KEY). It must not be empty.
	SecretKey string `env:"SECRET_KEY"`
	// SecretKeyFallbacks lists former secret keys still accepted for
	// verification (SECRET_KEY_FALLBACKS).
	SecretKeyFallbacks []string `env:"SECRET_KEY_FALLBACKS"`
	// AllowedHosts lists the host names the site serves (ALLOWED_HOSTS). A
	// leading dot matches a domain and its subdomains, "*" matches any host.
	// When it is empty and Debug is on, localhost names are allowed.
	AllowedHosts []string `env:"ALLOWED_HOSTS"`
	// InstalledApps names the installed apps (INSTALLED_APPS). It is
	// informational: the apps passed to djangogo.New are the installed apps.
	InstalledApps []string `env:"INSTALLED_APPS"`
	// SilencedSystemChecks lists the ids of system check messages to hide
	// (SILENCED_SYSTEM_CHECKS).
	SilencedSystemChecks []string `env:"SILENCED_SYSTEM_CHECKS"`

	// Host is the default address runserver binds to (default "127.0.0.1").
	// Django has no such setting; it is the default of runserver's addrport.
	Host string `env:"HOST"`
	// Port is the default port runserver binds to (default "8000").
	Port string `env:"PORT"`

	// Database is the default database. It is the same value as
	// Databases["default"]: Configure and ApplyEnv copy whichever of the two
	// is set, or was changed last, into the other. The environment sets it
	// through DATABASE_URL.
	Database Database
	// Databases maps aliases to databases (DATABASES). The alias "default"
	// names the database the framework opens.
	Databases map[string]Database
	// DatabaseRouters lists the database routers in the order they are asked
	// (DATABASE_ROUTERS). Each value implements one or more of
	// orm.ReadRouter, orm.WriteRouter, orm.RelationRouter and
	// orm.MigrateRouter.
	DatabaseRouters []any
	// AbsoluteURLOverrides maps the lowercase label of a model, such as
	// "auth.user", to the function that returns the URL of an instance
	// (ABSOLUTE_URL_OVERRIDES). The function receives a pointer to the model
	// struct and replaces the GetAbsoluteURL method of the model. See
	// orm.Registry.OverrideAbsoluteURLs.
	AbsoluteURLOverrides map[string]func(obj any) string
	// DefaultTablespace is the tablespace of the table of a model without
	// Meta.DBTablespace (DEFAULT_TABLESPACE, default "": the default
	// tablespace of the database). Only PostgreSQL has tablespaces. See
	// orm.Registry.SetDefaultTablespaces.
	DefaultTablespace string `env:"DEFAULT_TABLESPACE"`
	// DefaultIndexTablespace is the tablespace of an index that neither the
	// index nor its only field places (DEFAULT_INDEX_TABLESPACE, default "":
	// the tablespace of the table).
	DefaultIndexTablespace string `env:"DEFAULT_INDEX_TABLESPACE"`

	// Templates configures the default template engine (the first entry of
	// TEMPLATES).
	Templates Templates
	// ExtraTemplates configures more template engines, searched after the
	// default one (the other entries of TEMPLATES). Unlike Templates, an
	// entry gets no defaults: AppDirs is false, Django's default of APP_DIRS.
	// Every Name must be unique.
	ExtraTemplates []Templates

	// TimeZone is the IANA name of the default time zone (TIME_ZONE, default "UTC").
	TimeZone string `env:"TIME_ZONE"`
	// UseTZ makes datetimes timezone-aware (USE_TZ, default true).
	UseTZ bool `env:"USE_TZ"`

	// StaticURL is the URL prefix of static files (STATIC_URL, default "/static/").
	StaticURL string `env:"STATIC_URL"`
	// StaticRoot is the directory collectstatic copies static files into (STATIC_ROOT).
	StaticRoot string `env:"STATIC_ROOT"`
	// StaticFilesDirs lists extra directories searched for static files
	// before the apps' own (STATICFILES_DIRS).
	StaticFilesDirs []string `env:"STATICFILES_DIRS"`
	// StaticFilesStorage selects how collectstatic stores the static files:
	// StaticFilesStorageStatic (default) or StaticFilesStorageManifest (the
	// BACKEND of STORAGES["staticfiles"]). With the manifest storage,
	// collectstatic post-processes the files unless --no-post-process is
	// given, and the application loads the manifest of StaticRoot at startup
	// so that {% static %} writes the hashed names, except under Debug, where
	// Django's storage writes the plain ones.
	StaticFilesStorage string `env:"STATICFILES_STORAGE"`
	// MediaRoot is the directory of the files that the default file storage
	// keeps, such as uploads (MEDIA_ROOT). Empty means the current directory.
	MediaRoot string `env:"MEDIA_ROOT"`
	// MediaURL is the URL prefix of the files in MediaRoot (MEDIA_URL). A
	// value that is not empty ends with a slash.
	MediaURL string `env:"MEDIA_URL"`
	// FileUploadPermissions is the mode of a file that the file system
	// storage saves (FILE_UPLOAD_PERMISSIONS, default 0o644). The
	// environment gives it in octal, as "644" or "0o644". Zero, set on the
	// result of Defaults, leaves the mode 0o666 less the umask.
	FileUploadPermissions fs.FileMode `env:"FILE_UPLOAD_PERMISSIONS"`
	// FileUploadDirectoryPermissions is the mode of a directory that the file
	// system storage creates (FILE_UPLOAD_DIRECTORY_PERMISSIONS). The
	// environment gives it in octal. Zero leaves the mode 0o777 less the
	// umask.
	FileUploadDirectoryPermissions fs.FileMode `env:"FILE_UPLOAD_DIRECTORY_PERMISSIONS"`
	// FileUploadTempDir is the directory of the temporary files of uploads
	// (FILE_UPLOAD_TEMP_DIR). Empty means the directory of os.TempDir.
	FileUploadTempDir string `env:"FILE_UPLOAD_TEMP_DIR"`
	// FileUploadMaxMemorySize is the longest request body, in bytes, whose
	// uploaded files stay in memory; the files of a longer body go to
	// temporary files (FILE_UPLOAD_MAX_MEMORY_SIZE, default 2621440). Zero,
	// set on the result of Defaults, keeps no file in memory.
	FileUploadMaxMemorySize int64 `env:"FILE_UPLOAD_MAX_MEMORY_SIZE"`
	// DataUploadMaxMemorySize is the most bytes of form data, without the
	// uploaded files, that files.ParseForm and files.ReadBody accept
	// (DATA_UPLOAD_MAX_MEMORY_SIZE, default 2621440). Zero, set on the
	// result of Defaults, sets no limit, Django's None.
	DataUploadMaxMemorySize int64 `env:"DATA_UPLOAD_MAX_MEMORY_SIZE"`
	// DataUploadMaxNumberFields is the most form fields that
	// files.ParseForm accepts (DATA_UPLOAD_MAX_NUMBER_FIELDS, default 1000).
	// Zero, set on the result of Defaults, sets no limit.
	DataUploadMaxNumberFields int `env:"DATA_UPLOAD_MAX_NUMBER_FIELDS"`
	// DataUploadMaxNumberFiles is the most uploaded files that
	// files.ParseForm accepts (DATA_UPLOAD_MAX_NUMBER_FILES, default 100).
	// Zero, set on the result of Defaults, sets no limit.
	DataUploadMaxNumberFiles int `env:"DATA_UPLOAD_MAX_NUMBER_FILES"`
	// FixtureDirs lists extra directories searched for fixtures after the
	// apps' own (FIXTURE_DIRS).
	FixtureDirs []string `env:"FIXTURE_DIRS"`
	// MigrationModules maps an app label to the directory of its migration
	// files (MIGRATION_MODULES), in place of Application.MigrationsDir
	// joined with the label. makemigrations, squashmigrations and
	// optimizemigration write there. An empty directory disables the
	// migrations of the app: the commands ignore the migrations registered
	// for it, migrate creates its tables only with --run-syncdb, and
	// makemigrations writes a migration for it only when the app is named,
	// which fails. The migrations of an app are the ones registered under
	// its label, so another directory takes effect once its package is
	// imported.
	MigrationModules map[string]string
	// SiteID is the ID of the current site of the sites framework (SITE_ID,
	// default unset). Zero leaves it unset: the current site is then the
	// site whose domain is the host of the request.
	SiteID int64 `env:"SITE_ID"`

	// AuthUserModel names the model of the users as "app_label.ModelName"
	// (AUTH_USER_MODEL, default "auth.User"). Another value swaps auth.User
	// out: it gets no table, and the relations to the setting point at the
	// named model.
	AuthUserModel string `env:"AUTH_USER_MODEL"`
	// LoginURL is where a login-required view sends an anonymous user
	// (LOGIN_URL, default "/accounts/login/").
	LoginURL string `env:"LOGIN_URL"`
	// LoginRedirectURL is where a login without a next parameter leads
	// (LOGIN_REDIRECT_URL, default "/accounts/profile/").
	LoginRedirectURL string `env:"LOGIN_REDIRECT_URL"`
	// LogoutRedirectURL is where a logout leads; empty renders the logged-out
	// page (LOGOUT_REDIRECT_URL, default unset).
	LogoutRedirectURL string `env:"LOGOUT_REDIRECT_URL"`
	// PasswordResetTimeout is how long a password reset link stays valid
	// (PASSWORD_RESET_TIMEOUT, default three days). The environment value is
	// a number of seconds, as in Django, or a Go duration such as "1h".
	PasswordResetTimeout time.Duration `env:"PASSWORD_RESET_TIMEOUT"`

	// AppendSlash redirects a URL without a trailing slash to the one with it
	// when only that one resolves (APPEND_SLASH, default true).
	AppendSlash bool `env:"APPEND_SLASH"`
	// ForceScriptName is the path under which the site is served, such as
	// "/app" (FORCE_SCRIPT_NAME, default unset). Reversed URLs start with it,
	// a request path loses it before routing, and Django's request.path
	// (urls.RequestPath) has it.
	ForceScriptName string `env:"FORCE_SCRIPT_NAME"`
	// Ignorable404URLs lists the URLs whose 404 sends no mail to the
	// managers with Application.BrokenLinkEmails (IGNORABLE_404_URLS). A
	// pattern matches anywhere in the path with the query string.
	Ignorable404URLs []*regexp.Regexp
	// PrependWWW redirects a request for a host that does not start with
	// "www." to the same URL on the host with "www." in front (PREPEND_WWW,
	// default false).
	PrependWWW bool `env:"PREPEND_WWW"`
	// DisallowedUserAgents refuses a request whose User-Agent header one of
	// them matches with the 403 page (DISALLOWED_USER_AGENTS).
	DisallowedUserAgents []*regexp.Regexp
	// UseXForwardedHost trusts the X-Forwarded-Host header over Host
	// (USE_X_FORWARDED_HOST, default false).
	UseXForwardedHost bool `env:"USE_X_FORWARDED_HOST"`
	// UseXForwardedPort trusts the X-Forwarded-Port header (USE_X_FORWARDED_PORT,
	// default false).
	UseXForwardedPort bool `env:"USE_X_FORWARDED_PORT"`

	// SessionEngine selects the session backend: SessionEngineDB (default),
	// SessionEngineFile or SessionEngineSignedCookies (SESSION_ENGINE). The
	// database engine needs a database and the installed sessions app;
	// without them an Application keeps the sessions in signed cookies.
	SessionEngine string `env:"SESSION_ENGINE"`
	// SessionFilePath is the directory of the session files of
	// SessionEngineFile (SESSION_FILE_PATH). Empty means the temporary
	// directory of the system, as Django's None does. The directory must
	// exist.
	SessionFilePath string `env:"SESSION_FILE_PATH"`
	// SessionCookieName is the name of the session cookie (SESSION_COOKIE_NAME,
	// default "sessionid").
	SessionCookieName string `env:"SESSION_COOKIE_NAME"`
	// SessionCookieAge is the lifetime of the session cookie (SESSION_COOKIE_AGE,
	// default two weeks). The environment value is a number of seconds, as in
	// Django, or a Go duration such as "336h".
	SessionCookieAge time.Duration `env:"SESSION_COOKIE_AGE"`
	// SessionCookieSecure marks the session cookie as HTTPS only
	// (SESSION_COOKIE_SECURE, default false).
	SessionCookieSecure bool `env:"SESSION_COOKIE_SECURE"`
	// SessionCookieHTTPOnly hides the session cookie from JavaScript
	// (SESSION_COOKIE_HTTPONLY, default true).
	SessionCookieHTTPOnly bool `env:"SESSION_COOKIE_HTTPONLY"`
	// SessionCookieSameSite is the SameSite attribute of the session cookie:
	// "Lax" (default), "Strict" or "None" (SESSION_COOKIE_SAMESITE).
	SessionCookieSameSite string `env:"SESSION_COOKIE_SAMESITE"`
	// SessionCookieDomain is the Domain attribute of the session cookie; empty
	// means a host-only cookie (SESSION_COOKIE_DOMAIN).
	SessionCookieDomain string `env:"SESSION_COOKIE_DOMAIN"`
	// SessionCookiePath is the Path attribute of the session cookie
	// (SESSION_COOKIE_PATH, default "/").
	SessionCookiePath string `env:"SESSION_COOKIE_PATH"`
	// SessionSaveEveryRequest saves the session on every request, not only
	// when it was modified (SESSION_SAVE_EVERY_REQUEST, default false).
	SessionSaveEveryRequest bool `env:"SESSION_SAVE_EVERY_REQUEST"`
	// SessionExpireAtBrowserClose makes the session cookie a browser-session
	// cookie (SESSION_EXPIRE_AT_BROWSER_CLOSE, default false).
	SessionExpireAtBrowserClose bool `env:"SESSION_EXPIRE_AT_BROWSER_CLOSE"`

	// MessageStorage selects where the messages framework keeps the messages
	// between requests: MessageStorageFallback (default),
	// MessageStorageCookie or MessageStorageSession (MESSAGE_STORAGE). The
	// messages cookie takes the domain and the Secure, HttpOnly and SameSite
	// attributes of the session cookie, as in Django.
	MessageStorage string `env:"MESSAGE_STORAGE"`

	// CSRFTrustedOrigins lists the origins trusted for unsafe requests, each
	// with its scheme (CSRF_TRUSTED_ORIGINS).
	CSRFTrustedOrigins []string `env:"CSRF_TRUSTED_ORIGINS"`
	// CSRFCookieName is the name of the CSRF cookie (CSRF_COOKIE_NAME, default
	// "csrftoken").
	CSRFCookieName string `env:"CSRF_COOKIE_NAME"`
	// CSRFCookieAge is the lifetime of the CSRF cookie (CSRF_COOKIE_AGE,
	// default 52 weeks). The environment value is seconds or a Go duration.
	CSRFCookieAge time.Duration `env:"CSRF_COOKIE_AGE"`
	// CSRFCookieSecure marks the CSRF cookie as HTTPS only (CSRF_COOKIE_SECURE,
	// default false).
	CSRFCookieSecure bool `env:"CSRF_COOKIE_SECURE"`
	// CSRFCookieHTTPOnly hides the CSRF cookie from JavaScript
	// (CSRF_COOKIE_HTTPONLY, default false).
	CSRFCookieHTTPOnly bool `env:"CSRF_COOKIE_HTTPONLY"`
	// CSRFCookieSameSite is the SameSite attribute of the CSRF cookie
	// (CSRF_COOKIE_SAMESITE, default "Lax").
	CSRFCookieSameSite string `env:"CSRF_COOKIE_SAMESITE"`
	// CSRFCookieDomain is the Domain attribute of the CSRF cookie
	// (CSRF_COOKIE_DOMAIN).
	CSRFCookieDomain string `env:"CSRF_COOKIE_DOMAIN"`
	// CSRFCookiePath is the Path attribute of the CSRF cookie
	// (CSRF_COOKIE_PATH, default "/").
	CSRFCookiePath string `env:"CSRF_COOKIE_PATH"`
	// CSRFHeaderName is the request header that carries the token, as an HTTP
	// header name (default "X-CSRFToken"). Django's CSRF_HEADER_NAME holds the
	// WSGI spelling of the same header, "HTTP_X_CSRFTOKEN".
	CSRFHeaderName string `env:"CSRF_HEADER_NAME"`
	// CSRFUseSessions stores the token in the session and sets no CSRF cookie
	// (CSRF_USE_SESSIONS, default false).
	CSRFUseSessions bool `env:"CSRF_USE_SESSIONS"`

	// SecureSSLRedirect redirects HTTP requests to HTTPS (SECURE_SSL_REDIRECT,
	// default false).
	SecureSSLRedirect bool `env:"SECURE_SSL_REDIRECT"`
	// SecureSSLHost is the host the SSL redirect goes to; empty keeps the
	// requested host (SECURE_SSL_HOST).
	SecureSSLHost string `env:"SECURE_SSL_HOST"`
	// SecureRedirectExempt lists regular expressions of paths, without the
	// leading slash, that are not redirected to HTTPS (SECURE_REDIRECT_EXEMPT).
	SecureRedirectExempt []string `env:"SECURE_REDIRECT_EXEMPT"`
	// SecureHSTSSeconds is the max-age of the Strict-Transport-Security
	// header; 0 sends none (SECURE_HSTS_SECONDS, default 0).
	SecureHSTSSeconds int `env:"SECURE_HSTS_SECONDS"`
	// SecureHSTSIncludeSubdomains adds includeSubDomains to the HSTS header
	// (SECURE_HSTS_INCLUDE_SUBDOMAINS, default false).
	SecureHSTSIncludeSubdomains bool `env:"SECURE_HSTS_INCLUDE_SUBDOMAINS"`
	// SecureHSTSPreload adds preload to the HSTS header (SECURE_HSTS_PRELOAD,
	// default false).
	SecureHSTSPreload bool `env:"SECURE_HSTS_PRELOAD"`
	// SecureContentTypeNosniff sends X-Content-Type-Options: nosniff
	// (SECURE_CONTENT_TYPE_NOSNIFF, default true).
	SecureContentTypeNosniff bool `env:"SECURE_CONTENT_TYPE_NOSNIFF"`
	// SecureReferrerPolicy is the Referrer-Policy header; empty sends none
	// (SECURE_REFERRER_POLICY, default "same-origin").
	SecureReferrerPolicy string `env:"SECURE_REFERRER_POLICY"`
	// SecureCrossOriginOpenerPolicy is the Cross-Origin-Opener-Policy header;
	// empty sends none (SECURE_CROSS_ORIGIN_OPENER_POLICY, default "same-origin").
	SecureCrossOriginOpenerPolicy string `env:"SECURE_CROSS_ORIGIN_OPENER_POLICY"`
	// SecureCSP is the policy of the Content-Security-Policy header that
	// csp.Middleware adds to every response, a csp.Policy (SECURE_CSP). An
	// empty policy sends no header.
	SecureCSP map[string][]string
	// SecureCSPReportOnly is the policy of the
	// Content-Security-Policy-Report-Only header, whose violations the browser
	// only reports, a csp.Policy (SECURE_CSP_REPORT_ONLY). An empty policy
	// sends no header.
	SecureCSPReportOnly map[string][]string
	// SecureProxySSLHeader names the header and the value by which a trusted
	// proxy marks a request as HTTPS, as two elements, for example
	// {"X-Forwarded-Proto", "https"} (SECURE_PROXY_SSL_HEADER). Django's WSGI
	// spelling "HTTP_X_FORWARDED_PROTO" is accepted for the header.
	SecureProxySSLHeader []string `env:"SECURE_PROXY_SSL_HEADER"`
	// XFrameOptions is the X-Frame-Options header: "DENY" (default) or
	// "SAMEORIGIN" (X_FRAME_OPTIONS).
	XFrameOptions string `env:"X_FRAME_OPTIONS"`

	// EmailBackend selects the backend that sends mail (EMAIL_BACKEND):
	// "smtp" (default), "console", "file", "locmem", "dummy" or a name
	// passed to mail.RegisterBackend. Django's dotted path of a built-in
	// backend, such as "django.core.mail.backends.console.EmailBackend",
	// selects the same backend.
	EmailBackend string `env:"EMAIL_BACKEND"`
	// EmailHost and EmailPort are the address of the SMTP server
	// (EMAIL_HOST, default "localhost", and EMAIL_PORT, default 25).
	EmailHost string `env:"EMAIL_HOST"`
	EmailPort int    `env:"EMAIL_PORT"`
	// EmailHostUser and EmailHostPassword log in to the SMTP server when
	// both are set (EMAIL_HOST_USER and EMAIL_HOST_PASSWORD).
	EmailHostUser     string `env:"EMAIL_HOST_USER"`
	EmailHostPassword string `env:"EMAIL_HOST_PASSWORD"`
	// EmailUseTLS starts TLS with STARTTLS (EMAIL_USE_TLS); EmailUseSSL
	// connects with TLS from the start (EMAIL_USE_SSL). They exclude each
	// other.
	EmailUseTLS bool `env:"EMAIL_USE_TLS"`
	EmailUseSSL bool `env:"EMAIL_USE_SSL"`
	// EmailSSLCertfile and EmailSSLKeyfile are the PEM files of a client
	// certificate for TLS (EMAIL_SSL_CERTFILE and EMAIL_SSL_KEYFILE).
	EmailSSLCertfile string `env:"EMAIL_SSL_CERTFILE"`
	EmailSSLKeyfile  string `env:"EMAIL_SSL_KEYFILE"`
	// EmailTimeout limits each network operation of the SMTP backend; zero
	// means no limit (EMAIL_TIMEOUT). The environment value is seconds or a
	// Go duration.
	EmailTimeout time.Duration `env:"EMAIL_TIMEOUT"`
	// EmailFilePath is the directory of the file backend (EMAIL_FILE_PATH).
	EmailFilePath string `env:"EMAIL_FILE_PATH"`
	// EmailSubjectPrefix starts the subject of the mail to the admins and
	// managers (EMAIL_SUBJECT_PREFIX, default "[Django] ").
	EmailSubjectPrefix string `env:"EMAIL_SUBJECT_PREFIX"`
	// EmailUseLocaltime writes the Date header of a message in TimeZone
	// instead of UTC (EMAIL_USE_LOCALTIME, default false).
	EmailUseLocaltime bool `env:"EMAIL_USE_LOCALTIME"`
	// DefaultFromEmail is the sender of a message without one
	// (DEFAULT_FROM_EMAIL, default "webmaster@localhost").
	DefaultFromEmail string `env:"DEFAULT_FROM_EMAIL"`
	// ServerEmail is the sender of the mail to the admins and managers
	// (SERVER_EMAIL, default "root@localhost").
	ServerEmail string `env:"SERVER_EMAIL"`
	// Admins and Managers list the addresses that receive the mail to the
	// admins and to the managers (ADMINS and MANAGERS), one address each,
	// such as "Name <name@example.com>".
	Admins   []string `env:"ADMINS"`
	Managers []string `env:"MANAGERS"`
	// DefaultCharset is the charset of the text of a message
	// (DEFAULT_CHARSET, default "utf-8").
	DefaultCharset string `env:"DEFAULT_CHARSET"`

	// PasswordHashers lists password hashers in order of preference: the
	// first one hashes new passwords, all of them verify (PASSWORD_HASHERS).
	// An entry is the algorithm ("pbkdf2_sha256") or Django's class, with or
	// without its module ("django.contrib.auth.hashers.PBKDF2PasswordHasher").
	// Empty keeps the hashers of the auth package.
	PasswordHashers []string `env:"PASSWORD_HASHERS"`
	// AuthPasswordValidators lists the validators a new password must pass
	// (AUTH_PASSWORD_VALIDATORS), by Django's class with or without its
	// module. Empty keeps the validators of the auth package, the four of a
	// new Django project.
	AuthPasswordValidators []PasswordValidator

	// Tasks maps aliases to task backends (TASKS). Nil selects Django's
	// default, the "default" alias with the immediate backend; an empty,
	// non-nil map configures none. See the tasks package.
	Tasks map[string]TaskBackend

	// defaulted records that the defaults were applied, so a false or empty
	// value set afterwards is kept.
	defaulted bool
	// syncedDatabase is the default database as the last sync of Database and
	// Databases["default"] left it, which tells the next sync which of the two
	// was changed since. It is replaced, never written through.
	syncedDatabase *Database
	// overlay is the environment the settings were overlaid with, kept so that
	// settings namespaces registered later read the same source.
	overlay *envSource
	// namespaces holds the values of app settings namespaces set in code.
	namespaces map[string]any
}

// Database identifies a database backend and its connection string (an entry
// of Django's DATABASES).
type Database struct {
	// Driver is the backend: "sqlite" (default) or "postgres" (also spelled
	// "postgresql" or "pgx").
	Driver string
	// DSN is the driver-specific connection string: a SQLite file name or
	// "file:" URI, or a PostgreSQL URL or keyword string.
	DSN string
	// AtomicRequests runs the view of every request in a transaction on this
	// database (ATOMIC_REQUESTS): the transaction commits when the view
	// succeeds and rolls back when it returns an error or panics. A failed
	// commit answers with a 500. orm.NonAtomicRequests exempts a view.
	AtomicRequests bool
	// TestName names the test database that the testserver command creates
	// (TEST NAME): a database name on PostgreSQL, a file name on SQLite.
	// Empty selects Django's default: "test_" and the database name on
	// PostgreSQL, a database in memory on SQLite.
	TestName string
	// MaxOpenConns limits the open connections of the pool, the max_size of
	// Django's OPTIONS["pool"]. A request that finds every connection busy
	// waits for one. Zero keeps the default: no limit, or one connection for
	// a SQLite database in memory. A negative number means no limit.
	MaxOpenConns int
	// MaxIdleConns is the number of idle connections the pool keeps open for
	// the next requests. Zero keeps the default of database/sql, two; a
	// negative number keeps none, so every request opens a connection, as
	// Django's default CONN_MAX_AGE of 0 does.
	MaxIdleConns int
	// ConnMaxLifetime closes a connection that has been open this long, the
	// max_lifetime of Django's pool and the CONN_MAX_AGE of a persistent
	// connection. Zero means no limit.
	ConnMaxLifetime time.Duration
	// ConnMaxIdleTime closes a connection that has been idle this long, the
	// max_idle of Django's pool. Zero means no limit.
	ConnMaxIdleTime time.Duration
	// IsolationLevel is the isolation level of the transactions on a
	// PostgreSQL database, Django's OPTIONS["isolation_level"]: "read
	// uncommitted", "read committed", "repeatable read" or "serializable",
	// in any case. Empty keeps the level of the server.
	IsolationLevel string
	// AssumeRole is the role that each connection to a PostgreSQL database
	// switches to with SET ROLE, Django's OPTIONS["assume_role"].
	AssumeRole string
	// TransactionMode is the mode of the transactions on a SQLite database,
	// Django's OPTIONS["transaction_mode"]: "DEFERRED", "IMMEDIATE" or
	// "EXCLUSIVE", in any case. Empty begins them with a plain BEGIN, which
	// SQLite treats as DEFERRED.
	TransactionMode string
	// TimeZone is the IANA name of the time zone of the connections to this
	// database, Django's DATABASES TIME_ZONE, which needs UseTZ. On SQLite
	// the ORM writes a datetime as its wall time in this zone, without an
	// offset, and reads it back in this zone, for a database that other
	// programs read and write in local time. On PostgreSQL it sets the
	// TimeZone of each connection, the zone the server shows a timestamp with
	// time zone in. Empty, the default, stores a datetime in UTC.
	TimeZone string
}

// Templates configures a template engine (an entry of Django's TEMPLATES).
// Every engine runs the Django template language.
type Templates struct {
	// Name is the name of the engine (NAME). Empty is "django", the name
	// Django gives the DjangoTemplates backend.
	Name string
	// Dirs lists directories searched for templates before the apps' own (DIRS).
	Dirs []string `env:"TEMPLATES_DIRS"`
	// AppDirs makes the engine search the templates of the installed apps
	// (APP_DIRS, default true as in Django's project template).
	AppDirs bool `env:"TEMPLATES_APP_DIRS"`
	// ContextProcessors names the context processors run for every
	// request-bound render (OPTIONS["context_processors"]), by Django's
	// dotted path or its last segment: request, static, media, tz, debug,
	// auth, messages, csp and csrf, which always runs. Nil selects those of a
	// new Django project: request, auth when the auth app is installed, and
	// messages.
	ContextProcessors []string `env:"TEMPLATES_CONTEXT_PROCESSORS"`
}

// PasswordValidator names one password validator and its options (an entry of
// Django's AUTH_PASSWORD_VALIDATORS).
type PasswordValidator struct {
	// Name identifies the validator, for example "MinimumLengthValidator".
	Name string
	// Options holds the validator's options, for example {"min_length": 12}.
	Options map[string]any
}

// TaskBackend configures one task backend (an entry of Django's TASKS).
type TaskBackend struct {
	// Backend names the backend: "immediate", "dummy", a name passed to
	// tasks.RegisterBackend, or Django's dotted path of a built-in backend,
	// such as "django.tasks.backends.immediate.ImmediateBackend" (BACKEND).
	Backend string
	// Queues lists the queues the backend accepts (QUEUES). Nil means only
	// "default"; an empty, non-nil list means any queue.
	Queues []string
	// Options holds the options of the backend (OPTIONS).
	Options map[string]any
}

// Check reports a misconfiguration that makes the settings unusable: an empty
// SecretKey, as Django refuses to start without SECRET_KEY. The error is an
// *ImproperlyConfigured. Everything else is validated by the system checks.
func (s *Settings) Check() error {
	if s.SecretKey == "" {
		return &ImproperlyConfigured{Msg: "The SECRET_KEY setting must not be empty."}
	}
	return nil
}

// DefaultDatabase returns the database under the alias "default": the entry of
// Databases when there is one, else the Database field.
func (s *Settings) DefaultDatabase() Database {
	if db, ok := s.Databases[DefaultDatabaseAlias]; ok {
		return db
	}
	return s.Database
}

// Location returns the time zone named by TimeZone. An empty name is UTC.
func (s *Settings) Location() (*time.Location, error) {
	if s.TimeZone == "" {
		return time.UTC, nil
	}
	return time.LoadLocation(s.TimeZone)
}
