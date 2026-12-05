package notify

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
)

type SMTP struct {
	Host     string
	Port     int // 587 for STARTTLS, 465 for TLS from the start
	Username string
	Password string
	From     string
}

type Email struct {
	To   string
	SMTP SMTP
}

func (e Email) Send(ctx context.Context, a Alert) error {
	body := a.Title() + "\r\n"
	if a.Error != "" {
		body += "\r\n" + a.Error + "\r\n"
	}
	msg := strings.Join([]string{
		"From: PingBuddy <" + e.SMTP.From + ">",
		"To: " + e.To,
		"Subject: " + a.Title(),
		"Date: " + a.At.Format("Mon, 02 Jan 2006 15:04:05 -0700"),
		"Content-Type: text/plain; charset=utf-8",
		"",
		body,
	}, "\r\n")

	addr := net.JoinHostPort(e.SMTP.Host, strconv.Itoa(e.SMTP.Port))
	var auth smtp.Auth
	if e.SMTP.Username != "" {
		auth = smtp.PlainAuth("", e.SMTP.Username, e.SMTP.Password, e.SMTP.Host)
	}
	if e.SMTP.Port != 465 {
		// SendMail upgrades to STARTTLS on its own when the server offers it.
		return smtp.SendMail(addr, auth, e.SMTP.From, []string{e.To}, []byte(msg))
	}
	return sendTLS(addr, e.SMTP.Host, auth, e.SMTP.From, e.To, []byte(msg))
}

// sendTLS is SendMail for port 465, where the connection is TLS before SMTP starts.
func sendTLS(addr, host string, auth smtp.Auth, from, to string, msg []byte) error {
	conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: host})
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if auth != nil {
		if err := c.Auth(auth); err != nil {
			return err
		}
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("send: %w", err)
	}
	return c.Quit()
}
