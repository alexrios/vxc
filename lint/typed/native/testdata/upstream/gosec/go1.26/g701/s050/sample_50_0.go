package main

import (
	"database/sql"
	"fmt"
	"net/http"
)

func convertToAny(s string) interface{} {
	var result interface{} = s
	return result
}

func handler(db *sql.DB, r *http.Request) {
	input := r.FormValue("value")
	anyVal := convertToAny(input)
	query := fmt.Sprintf("SELECT * FROM data WHERE value = '%v'", anyVal) //@ diag("G201: SQL string formatting")
	db.Query(query)                                                       //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
