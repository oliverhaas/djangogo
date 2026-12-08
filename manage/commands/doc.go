// Package commands holds the built-in management commands, the counterpart
// of the commands in django/core/management/commands and of those that
// Django's contrib apps ship.
//
// The root package registers them on the command registry of an
// Application through Register. A command reaches the application through
// Host, which the root package implements, so this package does not import
// the root package.
//
// # Mapping from Django
//
//	django/core/management/commands     the commands of this package
//	  check, diffsettings, dumpdata, flush, inspectdb, loaddata,
//	  makemigrations, migrate, optimizemigration, runserver,
//	  sendtestemail, shell, showmigrations, sqlflush, sqlmigrate,
//	  sqlsequencereset, squashmigrations, startapp, startproject,
//	  testserver, version, dbshell
//	contrib/auth/management/commands    createsuperuser, changepassword
//	contrib/sessions/management/...     clearsessions
//	contrib/staticfiles/management/...  collectstatic, findstatic; runserver
//	                                    serves the static files itself
//	contrib/contenttypes/management/... remove_stale_contenttypes, registered
//	                                    when contenttypes is installed
//	TemplateCommand                     the shared code of startproject and startapp
//	pre_migrate, post_migrate signals   MigrateEvent, sent through Host.PreMigrate
//	                                    and Host.PostMigrate
//	autoreload_started signal           Reloader, sent through Host.AutoreloadStarted
package commands
