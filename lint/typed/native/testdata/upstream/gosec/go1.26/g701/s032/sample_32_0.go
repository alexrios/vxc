package main

import (
	"database/sql"
	"net/http"
)

type Config struct {
	Value string
}

func createConfig(val string) *Config {
	c := &Config{}
	c.Value = val
	return c
}

func handler(db *sql.DB, r *http.Request) {
	userVal := r.FormValue("value")
	cfg := createConfig(userVal)
	db.Query("SELECT * FROM data WHERE value = '" + cfg.Value + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
