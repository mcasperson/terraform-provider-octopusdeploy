package schemas

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var _ validator.String = projectGroupNameValidator{}
var _ validator.String = projectGroupDescriptionValidator{}
var _ validator.String = projectGroupSpaceIDValidator{}

var projectGroupSpaceIDPattern = regexp.MustCompile(`(?i)^spaces-\d+$`)

// projectGroupNameValidator refuses names Octopus trims or refuses as it stores them. Octopus trims
// the name, refuses a blank-after-trim name, "all" in any case and more than 200 characters, and
// answers the trimmed value, so a padded or otherwise refused name could never match the state.
type projectGroupNameValidator struct{}

func (projectGroupNameValidator) Description(context.Context) string {
	return "must not be blank after trimming white space, must not be \"all\", must not start or end with white space, and must be at most 200 characters after trimming white space"
}

func (v projectGroupNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (projectGroupNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	trimmed := strings.TrimSpace(value)
	switch {
	case trimmed == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Project Group Name", "The name must not be blank after trimming white space")
	case strings.EqualFold(trimmed, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Project Group Name", "The name must not be \"all\"")
	case trimmed != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Project Group Name", "The name must not start or end with white space, which Octopus trims as it stores it and answers the trimmed value")
	case utf8.RuneCountInString(trimmed) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Project Group Name", "The name must be at most 200 characters after trimming white space")
	}
}

// projectGroupDescriptionValidator refuses a description Octopus trims as it stores it. Octopus
// answers the trimmed value, so a padded description could never match the state.
type projectGroupDescriptionValidator struct{}

func (projectGroupDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space"
}

func (v projectGroupDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (projectGroupDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if strings.TrimSpace(req.ConfigValue.ValueString()) != req.ConfigValue.ValueString() {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Project Group Description", "The description must not start or end with white space, which Octopus trims as it stores it and answers the trimmed value")
	}
}

// projectGroupSpaceIDValidator refuses a space ID Octopus cannot address. Octopus resolves the
// space from the request URL, so a wrong-kind, padded or empty space_id is answered with the
// provider space's real ID, which the configuration would never match.
type projectGroupSpaceIDValidator struct{}

func (projectGroupSpaceIDValidator) Description(context.Context) string {
	return "must be a space ID such as Spaces-1"
}

func (v projectGroupSpaceIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (projectGroupSpaceIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !projectGroupSpaceIDPattern.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Project Group Space ID", "The space_id must be a space ID such as Spaces-1")
	}
}
