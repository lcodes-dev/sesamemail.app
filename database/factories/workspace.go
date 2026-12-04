package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var Workspace = factory.New(func(fake *factory.Faker) models.Workspace {
	name := fake.Company()

	return models.Workspace{
		Slug:          models.NewSlug(name),
		Name:          name,
		Mode:          models.Byo,
		SendingStatus: models.Active,
		HomeRegion:    "eu-west-1",
	}
})

func TenantWorkspace(_ *factory.Faker, workspace *models.Workspace) {
	workspace.Mode = models.Tenant
	workspace.SendingStatus = models.Sandbox
}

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
