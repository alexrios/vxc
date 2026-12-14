package main

import (
	"net/http"
	"net/smtp"
)

func handler(r *http.Request) {
	from := r.FormValue("from")
	to := []string{r.FormValue("to")}
	_ = smtp.SendMail("127.0.0.1:25", nil, from, to, []byte("Subject: Hi\r\n\r\nbody")) //@ diag("G707: SMTP command/header injection via taint analysis")
}
