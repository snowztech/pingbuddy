package notify

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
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
	return e.SMTP.Send(e.To, a.Title(), body, a.At)
}

// Send mails a plain text message, for alerts and password reset codes.
func (s SMTP) Send(to, subject, body string, at time.Time) error {
	msg := strings.Join([]string{
		"From: PingBuddy <" + s.From + ">",
		"To: " + to,
		"Subject: " + subject,
		"Date: " + at.Format("Mon, 02 Jan 2006 15:04:05 -0700"),
		"Content-Type: text/plain; charset=utf-8",
		"",
		body,
	}, "\r\n")

	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	var auth smtp.Auth
	if s.Username != "" {
		auth = smtp.PlainAuth("", s.Username, s.Password, s.Host)
	}
	if s.Port != 465 {
		// SendMail upgrades to STARTTLS on its own when the server offers it.
		return smtp.SendMail(addr, auth, s.From, []string{to}, []byte(msg))
	}
	return sendTLS(addr, s.Host, auth, s.From, to, []byte(msg))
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
