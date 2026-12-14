package main

import (
	"database/sql"
	"net/http"
	"strings"
)

func processStep1(s string) string {
	return strings.TrimSpace(s)
}

func processStep2(s string) string {
	return strings.ToLower(processStep1(s))
}

func processStep3(s string) string {
	return strings.ToUpper(processStep2(s))
}

func handler(db *sql.DB, r *http.Request) {
	input := r.FormValue("data")
	result := processStep3(input)
	db.Query("SELECT * FROM data WHERE value = '" + result + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
