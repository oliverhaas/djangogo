package main

import "github.com/oliverhaas/djangogo/conf"

// poolSize is the number of database connections the server keeps open.
// Django's five gunicorn workers keep one persistent connection each.
const poolSize = 20

// settings returns the settings of the project, the counterpart of
// ../django/benchsite/settings.py. The environment replaces them:
// DJANGOGO_SECRET_KEY, and DATABASE_URL such as
// postgres://bench:bench@db:5432/bench?sslmode=disable.
func settings() (conf.Settings, error) {
	s := conf.Defaults()
	s.SecretKey = "benchmark-only-secret-key-do-not-use-in-production"
	s.Debug = false
	s.AllowedHosts = []string{"*"}
	s.Database = conf.Database{Driver: conf.DriverSQLite, DSN: "db.sqlite3"}
	s.StaticURL = "/static/"
	s.StaticRoot = "staticfiles"
	if err := s.ApplyEnv("DJANGOGO_"); err != nil {
		return s, err
	}
	s.Database.MaxOpenConns = poolSize
	s.Database.MaxIdleConns = poolSize
	return s, nil
}
