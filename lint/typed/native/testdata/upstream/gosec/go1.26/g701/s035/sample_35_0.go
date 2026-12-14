package main

import (
	"database/sql"
	"net/http"
)

func lookupValue(m map[string]string, key string) string {
	return m[key]
}

func handler(db *sql.DB, r *http.Request) {
	userKey := r.FormValue("key")
	data := map[string]string{"user": userKey, "admin": "admin_value"}
	value := lookupValue(data, "user")
	db.Query("SELECT * FROM users WHERE id = '" + value + "'") //@ diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
