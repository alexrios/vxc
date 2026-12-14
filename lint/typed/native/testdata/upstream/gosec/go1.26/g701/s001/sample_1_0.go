package main

import (
	"database/sql"
	"fmt"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	id := r.FormValue("id")
	query := fmt.Sprintf("DELETE FROM users WHERE id = %s", id) //@ diag("G201: SQL string formatting")
	db.Exec(query)                                              //@ diag("G104: Errors unhandled"), diag("G701: SQL injection via taint analysis")
}
