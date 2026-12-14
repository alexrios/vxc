package main

import (
	"net/http"
	"net/mail"
	"net/smtp"
)

func handler(r *http.Request) {
	parsed, err := mail.ParseAddress(r.FormValue("from"))
	if err != nil {
		return
	}
	_ = smtp.SendMail("127.0.0.1:25", nil, parsed.Address, []string{"recipient@example.com"}, []byte("Subject: Hi\r\n\r\nbody"))
}
