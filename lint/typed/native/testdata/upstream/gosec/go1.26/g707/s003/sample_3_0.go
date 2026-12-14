package main

import (
	"net/http"
	"net/mail"
	"net/smtp"
)

func handler(r *http.Request) {
	addresses, err := mail.ParseAddressList(r.FormValue("to"))
	if err != nil {
		return
	}

	recipients := make([]string, 0, len(addresses))
	for _, addr := range addresses {
		recipients = append(recipients, addr.Address)
	}

	_ = smtp.SendMail("127.0.0.1:25", nil, "sender@example.com", recipients, []byte("Subject: Hi\r\n\r\nbody"))
}
