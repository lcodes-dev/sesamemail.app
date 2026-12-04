package mails

import (
	"fmt"

	"go.laravel.com/mail"
)

type Invitation struct {
	Workspace string
	Inviter   string
	URL       string
}

func (m Invitation) Build() mail.Message {
	return mail.Message{
		Subject: fmt.Sprintf("%s invited you to %s on Sesame", m.Inviter, m.Workspace),
		View:    "mails.invitation",
		Data:    m,
	}
}

type ResetPassword struct {
	Name string
	URL  string
}

func (m ResetPassword) Build() mail.Message {
	return mail.Message{
		Subject: "Reset your Sesame password",
		View:    "mails.reset-password",
		Data:    m,
	}
}
