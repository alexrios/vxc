package main

import (
	"database/sql"
	"net/http"
)

type Config struct {
	Value string
}

func newConfig(v string) (*Config, error) {
	return &Config{Value: v}, nil
}

func handler(db *sql.DB, r *http.Request) {
	cfg, _ := newConfig(r.FormValue("input"))
	db.Query(cfg.Value) //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
