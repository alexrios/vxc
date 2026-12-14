package main

import (
	"database/sql"
	"net/http"
)

func sliceData(items []string) []string {
	if len(items) > 1 {
		return items[1:]
	}
	return items
}

func handler(db *sql.DB, r *http.Request) {
	inputs := []string{"safe", r.FormValue("data"), r.FormValue("data2")}
	sliced := sliceData(inputs)
	if len(sliced) > 0 {
		db.Query("SELECT * FROM data WHERE value = '" + sliced[0] + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
	}
}
