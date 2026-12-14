package main

import (
	"database/sql"
	"fmt"
	"net/http"
)

func formatMultiple(template string, args ...interface{}) string {
	return fmt.Sprintf(template, args...)
}

func handler(db *sql.DB, r *http.Request) {
	userVal := r.FormValue("value")
	formatted := formatMultiple("data=%s", userVal)
	db.Query("SELECT * FROM logs WHERE entry = '" + formatted + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
