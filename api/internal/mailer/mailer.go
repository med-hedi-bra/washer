// Package mailer sends plain text emails over SMTP.
package mailer

import (
	"net"
	"net/smtp"
)

type Mailer struct {
	Addr     string // host:port of the SMTP server
	User     string // empty = no authentication (Mailpit in dev)
	Password string
	From     string
}

func (m Mailer) Send(to, subject, body string) error {
	var auth smtp.Auth
	if m.User != "" {
		host, _, err := net.SplitHostPort(m.Addr)
		if err != nil {
			return err
		}
		auth = smtp.PlainAuth("", m.User, m.Password, host)
	}
	msg := "From: " + m.From + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" + body + "\r\n"
	return smtp.SendMail(m.Addr, auth, m.From, []string{to}, []byte(msg))
}
