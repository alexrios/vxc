package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	filters := []string{r.FormValue("filter")}
	query := "SELECT * FROM users WHERE status = '" + filters[0] + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                                    //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
