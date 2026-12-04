package factories

import (
	"go.laravel.com/crypt"
	"go.laravel.com/factory"

	"app/models"
)

var AwsConnection = factory.New(func(*factory.Faker) models.AwsConnection {
	return models.AwsConnection{
		CredentialMode: models.AssumeRole,
		RoleARN:        new("arn:aws:iam::123456789012:role/SesameAccess"),
		ExternalID:     new(crypt.NewEncrypted(models.NewExternalID())),
		Status:         models.ConnectionPending,
	}
}).For("workspace", Workspace)
