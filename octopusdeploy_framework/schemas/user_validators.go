package schemas

import (
	"context"
	"net/mail"
	"regexp"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// Octopus validates users in its command handlers, not at plan time, and trims several
// fields before storing them, so a padded or reserved value only failed (or diffed
// forever) at apply. These validators mirror the server rules measured on 2027.0.13664
// and decompiled from Octopus.Core (User.ChangeUsername/ChangeDisplayName,
// PasswordValidator.IsPasswordStrongEnough).

type userUsernameValidator struct{}

var _ validator.String = userUsernameValidator{}

func (userUsernameValidator) Description(context.Context) string {
	return "must not be blank, have surrounding white space, or be the reserved name \"all\" or \"Guest\" (case-insensitive)"
}

func (userUsernameValidator) MarkdownDescription(ctx context.Context) string {
	return userUsernameValidator{}.Description(ctx)
}

func (userUsernameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid username", "A username must be supplied.")
	case value != strings.TrimSpace(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid username", "Octopus trims the username, so surrounding white space would never match the stored value.")
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid username", "The username cannot be All.")
	case strings.EqualFold(value, "Guest"):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid username", "\"Guest\" is a reserved username.")
	}
}

type userDisplayNameValidator struct{}

var _ validator.String = userDisplayNameValidator{}

func (userDisplayNameValidator) Description(context.Context) string {
	return "must not be blank, have surrounding white space, or be \"all\" (case-insensitive)"
}

func (userDisplayNameValidator) MarkdownDescription(ctx context.Context) string {
	return userDisplayNameValidator{}.Description(ctx)
}

func (userDisplayNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid display name", "Please enter a display name.")
	case value != strings.TrimSpace(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid display name", "Octopus trims the display name, so surrounding white space would never match the stored value.")
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid display name", "The display name cannot be All.")
	}
}

type userEmailValidator struct{}

var _ validator.String = userEmailValidator{}

func (userEmailValidator) Description(context.Context) string {
	return "must be a single email address without surrounding white space"
}

func (userEmailValidator) MarkdownDescription(ctx context.Context) string {
	return userEmailValidator{}.Description(ctx)
}

func (userEmailValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case value != strings.TrimSpace(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid email address", "Octopus trims the email address, so surrounding white space would never match the stored value.")
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid email address", "An email address must not be blank.")
	default:
		addr, err := mail.ParseAddress(value)
		if err != nil || addr.Address != value {
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid email address", "The email address must be a single address, such as user@example.com.")
		}
	}
}

type userPasswordValidator struct{}

var _ validator.String = userPasswordValidator{}

func (userPasswordValidator) Description(context.Context) string {
	return "must be at least 7 characters and score at least 4 of: 8, 12 or 16 characters, a digit, white space, a lower-case letter, an upper-case letter, or a special character (!@#$%^&*?_~\\-();.+:)"
}

func (userPasswordValidator) MarkdownDescription(ctx context.Context) string {
	return userPasswordValidator{}.Description(ctx)
}

func (userPasswordValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !userPasswordStrongEnough(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(req.Path, "Password too weak", "The password was too weak. Please try including a mix of numbers, uppercase and lowercase letters, and special characters.")
	}
}

// Mirrors Octopus.Core PasswordValidator.IsPasswordStrongEnough.
func userPasswordStrongEnough(password string) bool {
	if len(password) < 7 {
		return false
	}
	score := 0
	for _, length := range []int{8, 12, 16} {
		if len(password) >= length {
			score++
		}
	}
	if regexp.MustCompile(`\d`).MatchString(password) {
		score++
	}
	if strings.IndexFunc(password, unicode.IsSpace) >= 0 {
		score++
	}
	if regexp.MustCompile(`[a-z]`).MatchString(password) {
		score++
	}
	if regexp.MustCompile(`[A-Z]`).MatchString(password) {
		score++
	}
	if regexp.MustCompile(`[!@#\$%\^&\*?_~\-\(\)\;\.\+\:]`).MatchString(password) {
		score++
	}
	return score >= 4
}
