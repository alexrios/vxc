package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	ids := [3]string{r.FormValue("id1"), r.FormValue("id2"), r.FormValue("id3")}
	query := "DELETE FROM users WHERE id = " + ids[1] //@ diag("G202: SQL string concatenation")
	db.Exec(query)                                    //@ diag("G104: Errors unhandled"), diag("G701: SQL injection via taint analysis")
}
