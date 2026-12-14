package main

import (
	"net/http"
	"text/template"
)

func handler(w http.ResponseWriter, r *http.Request) {
	userTmpl := r.URL.Query().Get("tmpl")
	t, _ := template.New("page").Parse(userTmpl) //@ diag("G708: Server-side template injection via taint analysis")
	t.Execute(w, nil)                            //@ diag("G104: Errors unhandled")
}
