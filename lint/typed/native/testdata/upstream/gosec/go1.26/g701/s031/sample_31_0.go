package main

import (
	"database/sql"
	"fmt"
	"net/http"
)

func toInterface(s string) interface{} {
	return s
}

func handler(db *sql.DB, r *http.Request) {
	input := r.FormValue("value")
	iface := toInterface(input)
	query := fmt.Sprintf("SELECT * FROM data WHERE value = '%v'", iface) //@ diag("G201: SQL string formatting")
	db.Query(query)                                                      //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
