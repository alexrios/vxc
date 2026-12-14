package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	userID := r.FormValue("id")
	execute := func() {
		query := "DELETE FROM users WHERE id = " + userID //@ diag("G202: SQL string concatenation")
		db.Exec(query)                                    //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
	}
	execute()
}
