package main

import (
	"net/http"
	"text/template"
)

var tmpl = template.Must(template.New("").Parse(`{{define "greeting"}}Hello {{.}}{{end}}`))

func handler(w http.ResponseWriter, r *http.Request) {
	name := r.FormValue("name")
	tmpl.ExecuteTemplate(w, "greeting", name) //@ diag("G104: Errors unhandled"), diag("G708: Server-side template injection via taint analysis")
}
