package lib

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

const smtpTimeout = 15 * time.Second

// sendOTPEmail sends a plain-text OTP email with the preferences SMTP settings.
// It uses STARTTLS when the server offers it and authenticates when a username is set.
func sendOTPEmail(prefs Preferences, to, body string) error {
	from, err := mail.ParseAddress(prefs.SMTPFrom)
	if err != nil {
		return fmt.Errorf("invalid from address: %w", err)
	}
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("invalid to address: %w", err)
	}
	port := 25
	if parsed, err := strconv.Atoi(prefs.SMTPPort); err == nil && parsed > 0 {
		port = parsed
	}
	host := prefs.SMTPHost
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), smtpTimeout)
	if err != nil {
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(smtpTimeout))
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	defer client.Close()

	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("SMTP send failed: %w", err)
		}
	}
	if prefs.SMTPUsername != "" {
		if err := client.Auth(smtp.PlainAuth("", prefs.SMTPUsername, prefs.SMTPPassword, host)); err != nil {
			return fmt.Errorf("SMTP send failed: %w", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	if err := client.Rcpt(rcpt.Address); err != nil {
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	message := buildOTPMessage(from.String(), rcpt.String(), body)
	if _, err := writer.Write([]byte(message)); err != nil {
		_ = writer.Close()
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("SMTP send failed: %w", err)
	}
	return client.Quit()
}

func buildOTPMessage(from, to, body string) string {
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: Your OTP Code\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(strings.ReplaceAll(body, "\n", "\r\n"))
	return b.String()
}
