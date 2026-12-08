package factories

import (
	"time"

	"go.laravel.com/factory"

	"app/models"
)

var Workspace = factory.New(func(fake *factory.Faker) models.Workspace {
	name := fake.Company()
	trialEndsAt := time.Now().Add(models.Trial)

	return models.Workspace{
		Slug:          models.NewSlug(name),
		Name:          name,
		SendingStatus: models.Active,
		HomeRegion:    "eu-west-1",
		TrialEndsAt:   &trialEndsAt,
	}
})

var Membership = factory.New(func(*factory.Faker) models.Membership {
	return models.Membership{Role: models.Owner, Status: models.MembershipActive}
}).For("workspace", Workspace).For("user", User)

func WithRole(role models.Role) func(*factory.Faker, *models.Membership) {
	return func(_ *factory.Faker, membership *models.Membership) {
		membership.Role = role
	}
}

func Invited(_ *factory.Faker, membership *models.Membership) {
	membership.Status = models.MembershipInvited
}
