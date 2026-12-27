package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var User = factory.New(func(fake *factory.Faker) models.User {
	return models.User{
		Name:            fake.Name(),
		Email:           fake.Unique().Email(),
		EmailVerifiedAt: new(fake.Now()),
		Password:        fake.Password(),
		OnboardedAt:     new(fake.Now()),
	}
})

func Unverified(_ *factory.Faker, user *models.User) {
	user.EmailVerifiedAt = nil
}

// NotOnboarded makes a user who did not finish onboarding, as after sign-up.
func NotOnboarded(_ *factory.Faker, user *models.User) {
	user.OnboardedAt = nil
}

// Admin makes the admin, like the first account after sign-up.
func Admin(_ *factory.Faker, user *models.User) {
	user.IsAdmin = true
}

// Disabled makes a student whose account the admin disabled.
func Disabled(fake *factory.Faker, user *models.User) {
	user.DisabledAt = new(fake.Now())
}

// MustChangePassword makes a student who still has a temporary password.
func MustChangePassword(_ *factory.Faker, user *models.User) {
	user.MustChangePassword = true
}
