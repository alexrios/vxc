package main

import (
	"database/sql"
	"net/http"
	"strings"
)

func handler(db *sql.DB, r *http.Request) {
	conditions := []string{}
	if name := r.FormValue("name"); name != "" {
		conditions = append(conditions, "name='"+name+"'")
	}
	if email := r.FormValue("email"); email != "" {
		conditions = append(conditions, "email='"+email+"'")
	}
	query := "SELECT * FROM users WHERE " + strings.Join(conditions, " AND ") //@ diag("G202: SQL string concatenation")
	db.Query(query)                                                           //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
