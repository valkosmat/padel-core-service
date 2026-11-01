package email

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"
)

type Config struct {
	Mode string
	Host string
	Port int
	User string
	Pass string
	From string
	TLS  bool
}

type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

func NewSender(cfg Config) (Sender, error) {
	if cfg.Mode == "smtp" {
		if cfg.Host == "" || cfg.From == "" {
			return nil, fmt.Errorf("SMTP_HOST and SMTP_FROM are required in smtp mode")
		}
		if cfg.Pass == "" {
			return nil, fmt.Errorf("SMTP_PASS is required in smtp mode")
		}
		return &smtpSender{cfg: cfg}, nil
	}
	return &logSender{from: cfg.From}, nil
}

type logSender struct {
	from string
}

func (s *logSender) Send(ctx context.Context, to, subject, body string) error {
	log.Printf("[email:log] to=%s subject=%q\n%s", to, subject, body)
	return nil
}

type smtpSender struct {
	cfg Config
}

func (s *smtpSender) Send(ctx context.Context, to, subject, body string) error {
	addr := net.JoinHostPort(s.cfg.Host, fmt.Sprintf("%d", s.cfg.Port))
	auth := smtp.PlainAuth("", s.cfg.User, s.cfg.Pass, s.cfg.Host)

	message := buildMessage(s.cfg.From, to, subject, body)

	dialer := &net.Dialer{Timeout: 15 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))

	client, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		return err
	}
	defer client.Close()

	if s.cfg.TLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
				return err
			}
		}
	}
	if s.cfg.User != "" {
		if ok, _ := client.Extension("AUTH"); ok {
			if err := client.Auth(auth); err != nil {
				return err
			}
		}
	}
	if err := client.Mail(s.cfg.From); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(message)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func buildMessage(from, to, subject, body string) string {
	headers := []string{
		"From: " + from,
		"To: " + to,
		"Subject: " + mime.QEncoding.Encode("utf-8", subject),
		"Date: " + time.Now().Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Transfer-Encoding: 8bit",
	}
	return strings.Join(headers, "\r\n") + "\r\n\r\n" + strings.ReplaceAll(body, "\n", "\r\n")
}
