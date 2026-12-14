package main

import (
	"database/sql"
	"net/http"
	"strings"
)

func wrapWithQuotes(s string) string {
	return strings.ToLower(s)
}

func handler(db *sql.DB, r *http.Request) {
	input := r.FormValue("name")
	wrapped := wrapWithQuotes(input)
	db.Query("SELECT * FROM users WHERE name = '" + wrapped + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
