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

// ResetPassword greets by name only when it's set, which it is only once the address has been verified.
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

// VerifyEmail has no greeting by name: the name isn't checked yet, and spammers fill it with an ad for the victim
// whose address they sign up with.
type VerifyEmail struct {
	URL string
}

func (m VerifyEmail) Build() mail.Message {
	return mail.Message{
		Subject: "Confirm your email for Sesame",
		View:    "mails.verify-email",
		Data:    m,
	}
}

type ConfirmSubscription struct {
	List string
	URL  string
}

func (m ConfirmSubscription) Build() mail.Message {
	return mail.Message{
		Subject: "Confirm your subscription to " + m.List,
		View:    "mails.confirm-subscription",
		Data:    m,
	}
}

type TrialEnding struct {
	Workspace string
	EndsOn    string
	URL       string
}

func (m TrialEnding) Build() mail.Message {
	return mail.Message{
		Subject: "Your Sesame trial ends in 2 days",
		View:    "mails.trial-ending",
		Data:    m,
	}
}

type SendingPaused struct {
	Workspace string
	Note      string
	URL       string
}

func (m SendingPaused) Build() mail.Message {
	return mail.Message{
		Subject: "Sesame paused sending for " + m.Workspace,
		View:    "mails.sending-paused",
		Data:    m,
	}
}

type CampaignPaused struct {
	Workspace string
	Campaign  string
	Reason    string
	URL       string
}

func (m CampaignPaused) Build() mail.Message {
	return mail.Message{
		Subject: fmt.Sprintf("%s is paused", m.Campaign),
		View:    "mails.campaign-paused",
		Data:    m,
	}
}

type ConnectionNeedsAttention struct {
	Workspace string
	Problem   string
	URL       string
}

func (m ConnectionNeedsAttention) Build() mail.Message {
	return mail.Message{
		Subject: "Sesame needs you to check the AWS connection of " + m.Workspace,
		View:    "mails.connection-needs-attention",
		Data:    m,
	}
}

// IdentityVerificationFailed tells a workspace's managers that SES did not verify one of its domains or addresses.
type IdentityVerificationFailed struct {
	Workspace string
	Identity  string
	Reason    string
	URL       string
}

func (m IdentityVerificationFailed) Build() mail.Message {
	return mail.Message{
		Subject: m.Identity + " couldn't be verified",
		View:    "mails.identity-verification-failed",
		Data:    m,
	}
}

// ProductionAccessGranted, ProductionAccessDeclined and ProductionAccessWaiting tell the person who asked for
// production access in a region how AWS's review is going.
type ProductionAccessGranted struct {
	Workspace string
	Region    string
	Max24h    string
	MaxRate   string
	URL       string
}

func (m ProductionAccessGranted) Build() mail.Message {
	return mail.Message{
		Subject: "Production access granted in " + m.Region,
		View:    "mails.production-access-granted",
		Data:    m,
	}
}

type ProductionAccessDeclined struct {
	Workspace string
	Region    string
	CaseID    string
	URL       string
}

func (m ProductionAccessDeclined) Build() mail.Message {
	return mail.Message{
		Subject: "AWS declined production access in " + m.Region,
		View:    "mails.production-access-declined",
		Data:    m,
	}
}

type ProductionAccessWaiting struct {
	Workspace string
	Region    string
	CaseID    string
	Contact   string
	URL       string
}

func (m ProductionAccessWaiting) Build() mail.Message {
	return mail.Message{
		Subject: "Still waiting for AWS in " + m.Region,
		View:    "mails.production-access-waiting",
		Data:    m,
	}
}
