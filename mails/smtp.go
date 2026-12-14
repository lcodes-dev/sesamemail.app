package mails

import (
	"context"
	"crypto/tls"
	"net"
	"net/smtp"

	"go.laravel.com/config"
	"go.laravel.com/mail"
)

// SMTP sends Sesame's own mail through any SMTP server, selected with MAIL_MAILER=smtp.
type SMTP struct {
	// Scheme is smtps for TLS from the start; smtp upgrades with STARTTLS when the server offers it.
	Scheme   string
	Host     string
	Port     string
	Username string
	Password string
}

func SMTPFrom(env *config.Env) SMTP {
	return SMTP{
		Scheme:   env.String("MAIL_SCHEME", "smtp"),
		Host:     env.String("MAIL_HOST", "127.0.0.1"),
		Port:     env.String("MAIL_PORT", "587"),
		Username: env.String("MAIL_USERNAME", ""),
		Password: env.String("MAIL_PASSWORD", ""),
	}
}

func (s *SMTP) Send(ctx context.Context, email *mail.Email) error {
	message, err := email.MIME(ctx)
	if err != nil {
		return err
	}
	client, err := s.dial(ctx)
	if err != nil {
		return err
	}
	defer client.Close()

	if s.Scheme != "smtps" {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: s.Host}); err != nil {
				return err
			}
		}
	}
	if s.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
			return err
		}
	}
	if err := client.Mail(email.From.Email); err != nil {
		return err
	}
	for _, recipients := range [][]mail.Address{email.To, email.CC, email.BCC} {
		for _, recipient := range recipients {
			if err := client.Rcpt(recipient.Email); err != nil {
				return err
			}
		}
	}
	data, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := data.Write(message); err != nil {
		return err
	}
	if err := data.Close(); err != nil {
		return err
	}

	return client.Quit()
}

func (s *SMTP) dial(ctx context.Context) (*smtp.Client, error) {
	address := net.JoinHostPort(s.Host, s.Port)
	var conn net.Conn
	var err error
	if s.Scheme == "smtps" {
		conn, err = (&tls.Dialer{Config: &tls.Config{ServerName: s.Host}}).DialContext(ctx, "tcp", address)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			conn.Close()
			return nil, err
		}
	}

	return smtp.NewClient(conn, s.Host)
}
