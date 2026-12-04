// Package actions holds the steps that several handlers, jobs or commands share.
package actions

import (
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// Invalid fails like a form would, with message on field.
func Invalid(field, message string) error {
	return &web.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}}
}
