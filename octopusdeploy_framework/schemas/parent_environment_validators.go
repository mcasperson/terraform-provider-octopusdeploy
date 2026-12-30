package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// parentEnvironmentNameValidator refuses a name Octopus trims, refuses, or stores in another form.
// Measured on the local source build: Octopus trims the name as it stores it (DeploymentEnvironmentBase
// .ChangeName) and answers the trimmed value, so a padded name applied and then planned a change on
// every later plan; it refuses a name of more than 50 characters counted in UTF-16 code units; it
// validates the name as a path segment and refuses "/" and the braces while planning (and, on a Windows
// server, more characters the PathSegmentValidator lists as invalid file names); and it refuses a name
// of dots and white space that resolves to the current or parent directory. "all" is not reserved for
// parent environments, unlike machine proxies, and is not refused.
type parentEnvironmentNameValidator struct{}

var _ validator.String = parentEnvironmentNameValidator{}

func (parentEnvironmentNameValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, must be at most 50 characters long, and must not hold characters a file name cannot hold"
}

func (v parentEnvironmentNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v parentEnvironmentNameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	problem := ""
	switch {
	case strings.TrimSpace(value) == "":
		problem = "it is blank; Octopus trims it to nothing and answers \"The Name field is required.\""
	case strings.TrimSpace(value) != value:
		problem = "it starts or ends with white space, which Octopus trims as it stores it and answers the trimmed value"
	case len(utf16.Encode([]rune(value))) > 50:
		problem = fmt.Sprintf("it is %d characters long; Octopus counts characters in UTF-16 code units and refuses a name of more than 50", len(utf16.Encode([]rune(value))))
	case containsInvalidEnvironmentNameChar(value):
		problem = "it contains invalid characters; Octopus validates the name as a path segment and refuses the characters that are invalid in file names on any platform its server runs on, plus the braces"
	case isRelativeEnvironmentName(value):
		problem = "it resolves to the current or parent directory, which Octopus refuses"
	}
	if problem == "" {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid Parent Environment Name",
		fmt.Sprintf("Attribute %s %s: %s.", req.Path, parentEnvironmentNameValidator{}.Description(ctx), problem))
}

// containsInvalidEnvironmentNameChar reports whether value holds a character the server's
// PathSegmentValidator refuses on every platform Octopus runs on: the control characters and the
// characters Windows refuses in file names, plus the braces the validator adds.
func containsInvalidEnvironmentNameChar(value string) bool {
	return strings.ContainsFunc(value, func(r rune) bool {
		return r < 0x20 || strings.ContainsRune("<>:\"/\\|?{}*", r)
	})
}

// isRelativeEnvironmentName mirrors PathSegmentValidator.IsRelativePathSegment: a name of dots and
// white space that holds a dot resolves to the current or parent directory.
func isRelativeEnvironmentName(value string) bool {
	if !strings.Contains(value, ".") {
		return false
	}
	for _, r := range value {
		if r != '.' && !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// parentEnvironmentDescriptionValidator refuses a description Octopus trims or refuses as it stores it.
// Octopus trims the description (DeploymentEnvironmentBase.ChangeDescription) and refuses one of more
// than 10240 characters counted in UTF-16 code units, and answers the trimmed value, so a padded or
// longer description could never match the state.
type parentEnvironmentDescriptionValidator struct{}

var _ validator.String = parentEnvironmentDescriptionValidator{}

func (parentEnvironmentDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space, and must be at most 10240 characters long"
}

func (v parentEnvironmentDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v parentEnvironmentDescriptionValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	problem := ""
	switch {
	case strings.TrimSpace(value) != value:
		problem = "it starts or ends with white space, which Octopus trims as it stores it and answers the trimmed value"
	case len(utf16.Encode([]rune(value))) > 10240:
		problem = fmt.Sprintf("it is %d characters long; Octopus counts characters in UTF-16 code units and refuses a description of more than 10240", len(utf16.Encode([]rune(value))))
	}
	if problem == "" {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid Parent Environment Description",
		fmt.Sprintf("Attribute %s %s: %s.", req.Path, parentEnvironmentDescriptionValidator{}.Description(ctx), problem))
}

// parentEnvironmentSlugPattern mirrors the server's [Slug] validation attribute on create and
// DeploymentEnvironmentBase.ChangeSlug on modify: lower-case letters, numbers and dashes between them.
var parentEnvironmentSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// parentEnvironmentSlugValidator refuses a slug Octopus refuses while planning or stores with a
// database error. Measured on the local source build: a slug that does not match the pattern is
// refused with a 400 on both create and modify; the Slug column of the DeploymentEnvironment table is
// 210 characters (DeploymentEnvironmentEntityTypeConfiguration.SlugMaxLength) and a longer slug is
// refused with a database truncation 500 on both routes. A blank slug is refused by the [Slug]
// attribute's pattern check on create.
type parentEnvironmentSlugValidator struct{}

var _ validator.String = parentEnvironmentSlugValidator{}

func (parentEnvironmentSlugValidator) Description(context.Context) string {
	return "must contain only lower-case letters, numbers and dashes between them, and must be at most 210 characters long"
}

func (v parentEnvironmentSlugValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v parentEnvironmentSlugValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if value == "" {
		return // left out; Octopus derives one from the name
	}

	problem := ""
	switch {
	case !parentEnvironmentSlugPattern.MatchString(value):
		problem = fmt.Sprintf("%q does not match; Octopus only accepts lower-case letters, numbers and dashes between them, and answers \"Slugs can only contain lowercase letters, numbers, and dashes\"", value)
	case len(utf16.Encode([]rune(value))) > 210:
		problem = fmt.Sprintf("it is %d characters long; the Slug column holds 210 characters and a longer slug fails with a database truncation error instead of a refusal", len(utf16.Encode([]rune(value))))
	}
	if problem == "" {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid Parent Environment Slug",
		fmt.Sprintf("Attribute %s %s: %s.", req.Path, parentEnvironmentSlugValidator{}.Description(ctx), problem))
}
