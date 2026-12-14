package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	params := []string{r.FormValue("p1"), r.FormValue("p2")}
	query := "SELECT * FROM users WHERE id = " + params[0] //@ diag("G202: SQL string concatenation")
	db.Query(query)                                        //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
