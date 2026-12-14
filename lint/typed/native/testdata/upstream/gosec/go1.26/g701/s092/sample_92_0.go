package main

import (
	"database/sql"
	"net/http"
)

type ChildA struct {
	val string
}

func NewChildA(v string) *ChildA {
	return &ChildA{val: v}
}

type ChildB struct {
	val string
}

func NewChildB(v string) *ChildB {
	return &ChildB{val: v}
}

type ChildC struct {
	val string
}

func NewChildC(v string) *ChildC {
	return &ChildC{val: v}
}

type Parent struct {
	a *ChildA
	b *ChildB
	c *ChildC
}

func NewParent(input string) *Parent {
	return &Parent{
		a: NewChildA(input),
		b: NewChildB(input),
		c: NewChildC(input),
	}
}

func handler(db *sql.DB, r *http.Request) {
	p := NewParent(r.FormValue("name"))
	query := "SELECT * FROM t WHERE a = '" + p.a.val + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                        //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
