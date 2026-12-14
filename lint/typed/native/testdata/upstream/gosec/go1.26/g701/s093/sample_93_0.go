package main

import (
	"database/sql"
	"net/http"
)

type Inner struct {
	data string
}

func NewInner(d string) *Inner {
	return &Inner{data: d}
}

type Middle struct {
	inner *Inner
}

func NewMiddle(d string) *Middle {
	return &Middle{inner: NewInner(d)}
}

type Outer struct {
	middle *Middle
}

func NewOuter(d string) *Outer {
	return &Outer{middle: NewMiddle(d)}
}

func handler(db *sql.DB, r *http.Request) {
	o := NewOuter(r.FormValue("q"))
	query := "SELECT * FROM t WHERE v = '" + o.middle.inner.data + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                                    //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
