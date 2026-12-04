package factories

import (
	"strings"

	"go.laravel.com/factory"

	"app/models"
)

// User makes a verified user whose password is "password".
var User = factory.New(func(fake *factory.Faker) models.User {
	return models.User{
		Name:            fake.Name(),
		Email:           strings.ToLower(fake.Unique().Email()),
		EmailVerifiedAt: new(fake.Now()),
		Password:        fake.Password(),
	}
})

func Unverified(_ *factory.Faker, user *models.User) {
	user.EmailVerifiedAt = nil
}

func Platform(role models.PlatformRole) func(*factory.Faker, *models.User) {
	return func(_ *factory.Faker, user *models.User) {
		user.PlatformRole = &role
	}
}
