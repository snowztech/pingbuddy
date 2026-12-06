package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Mail is how PingBuddy sends email: through Resend's API when there is a key,
// through SMTP otherwise.
type Mail struct {
	From         string
	ResendAPIKey string
	SMTPHost     string
	SMTPPort     int // 587 for STARTTLS, 465 for TLS from the start
	SMTPUsername string
	SMTPPassword string
}

// Ready reports whether email is set up at all.
func (m Mail) Ready() bool { return m.ResendAPIKey != "" || m.SMTPHost != "" }

type Email struct {
	To   string
	Mail Mail
}

func (e Email) Send(ctx context.Context, a Alert) error {
	body := a.Title() + "\r\n"
	if a.Name != "" {
		body += a.URL + "\r\n"
	}
	if d := a.Detail(); d != "" {
		body += "\r\n" + d + "\r\n"
	}
	return e.Mail.Send(ctx, e.To, a.Title(), body, a.At)
}

// resendURL is a variable so tests can point it at a fake.
var resendURL = "https://api.resend.com/emails"

// Send mails a plain text message, for alerts and password reset codes.
func (m Mail) Send(ctx context.Context, to, subject, body string, at time.Time) error {
	if m.ResendAPIKey != "" {
		return m.sendResend(ctx, to, subject, body)
	}
	return m.sendSMTP(to, subject, body, at)
}

func (m Mail) sendResend(ctx context.Context, to, subject, body string) error {
	payload, err := json.Marshal(map[string]any{
		"from": "PingBuddy <" + m.From + ">", "to": []string{to}, "subject": subject, "text": body,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, resendURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.ResendAPIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		e := &ResendError{Status: resp.StatusCode}
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if json.Unmarshal(msg, e) != nil || e.Message == "" {
			e.Message = strings.TrimSpace(string(msg))
		}
		return e
	}
	return nil
}

// ResendError is Resend refusing an email, with its reason, like an
// unverified domain or a wrong API key.
type ResendError struct {
	Status  int    `json:"-"`
	Message string `json:"message"`
}

func (e *ResendError) Error() string {
	return fmt.Sprintf("resend answered %d: %s", e.Status, e.Message)
}

func (m Mail) sendSMTP(to, subject, body string, at time.Time) error {
	msg := strings.Join([]string{
		"From: PingBuddy <" + m.From + ">",
		"To: " + to,
		"Subject: " + subject,
		"Date: " + at.Format("Mon, 02 Jan 2006 15:04:05 -0700"),
		"Content-Type: text/plain; charset=utf-8",
		"",
		body,
	}, "\r\n")

	addr := net.JoinHostPort(m.SMTPHost, strconv.Itoa(m.SMTPPort))
	var auth smtp.Auth
	if m.SMTPUsername != "" {
		auth = smtp.PlainAuth("", m.SMTPUsername, m.SMTPPassword, m.SMTPHost)
	}
	if m.SMTPPort != 465 {
		// SendMail upgrades to STARTTLS on its own when the server offers it.
		return smtp.SendMail(addr, auth, m.From, []string{to}, []byte(msg))
	}
	return sendTLS(addr, m.SMTPHost, auth, m.From, to, []byte(msg))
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
