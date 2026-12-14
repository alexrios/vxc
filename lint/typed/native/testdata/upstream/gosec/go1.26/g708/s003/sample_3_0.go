package main

import (
	"html/template"
	"net/http"
)

var tmpl = template.Must(template.New("page").Parse(`<h1>Hello {{.}}</h1>`))

func handler(w http.ResponseWriter, r *http.Request) {
	name := r.FormValue("name")
	tmpl.Execute(w, name) //@ diag("G104: Errors unhandled")
}
