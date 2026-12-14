package main

import (
	"database/sql"
	"net/http"
	"strings"
)

func handler(db *sql.DB, r *http.Request) {
	id1 := r.FormValue("id1")
	id2 := r.FormValue("id2")
	query := buildQuery("users", id1, id2)
	db.Query(query) //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}

func buildQuery(table string, ids ...string) string {
	return "SELECT * FROM " + table + " WHERE id IN ('" + strings.Join(ids, "','") + "')"
}
