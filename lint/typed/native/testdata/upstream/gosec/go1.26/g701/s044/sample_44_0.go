package main

import (
	"database/sql"
	"net/http"
)

func processSlice(items []string) string {
	result := ""
	for _, item := range items {
		result = result + item
	}
	return result
}

func handler(db *sql.DB, r *http.Request) {
	data := []string{r.FormValue("a"), "safe", r.FormValue("b")}
	processed := processSlice(data)
	db.Query("SELECT * FROM data WHERE value = '" + processed + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
