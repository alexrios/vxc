package main

import (
	"net/http"
	"net/smtp"
)

func handler(r *http.Request, c *smtp.Client) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	_ = c.Mail(from) //@ diag("G707: SMTP command/header injection via taint analysis")
	_ = c.Rcpt(to)   //@ diag("G707: SMTP command/header injection via taint analysis")
}
