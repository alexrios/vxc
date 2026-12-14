package main

import (
	"database/sql"
	"net/http"
)

type Config struct {
	DSN string
}

type RepoLayer struct {
	cfg Config
}

func NewRepoLayer(cfg Config) *RepoLayer {
	return &RepoLayer{cfg: cfg}
}

type ServiceLayer struct {
	repo *RepoLayer
	cfg  Config
}

func NewServiceLayer(cfg Config) *ServiceLayer {
	return &ServiceLayer{
		repo: NewRepoLayer(cfg),
		cfg:  cfg,
	}
}

type App struct {
	svc *ServiceLayer
	cfg Config
}

func NewApp(cfg Config) *App {
	return &App{
		svc: NewServiceLayer(cfg),
		cfg: cfg,
	}
}

func handler(db *sql.DB, r *http.Request) {
	cfg := Config{DSN: r.FormValue("dsn")}
	app := NewApp(cfg)
	query := "SELECT * FROM t WHERE dsn = '" + app.cfg.DSN + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                              //@ diag("G104: Errors unhandled")
}
