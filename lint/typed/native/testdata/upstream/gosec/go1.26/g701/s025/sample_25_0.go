package main

import (
	"database/sql"
	"net/http"
)

type QueryBuilder struct {
	table string
}

func newQueryBuilder(tableName string) *QueryBuilder {
	return &QueryBuilder{table: tableName}
}

func handler(db *sql.DB, r *http.Request) {
	userTable := r.FormValue("table")
	qb := newQueryBuilder(userTable)
	db.Query("SELECT * FROM " + qb.table) //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
