package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	var table, filter string

	authLevel := r.Header.Get("Auth-Level")
	switch authLevel {
	case "admin":
		table = "admin_users"
		filter = r.FormValue("admin_filter")
	case "user":
		table = "users"
		filter = r.FormValue("user_filter")
	default:
		table = "public_users"
		filter = r.FormValue("public_filter")
	}

	var orderBy string
	if r.URL.Query().Get("sort") == "name" {
		orderBy = "name ASC"
	} else {
		orderBy = "created_at DESC"
	}

	query := "SELECT * FROM " + table + " WHERE " + filter + " ORDER BY " + orderBy //@ diag("G202: SQL string concatenation")
	db.Query(query)                                                                 //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
