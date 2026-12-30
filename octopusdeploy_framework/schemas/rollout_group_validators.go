package schemas

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The name refusals of a rollout group, measured against the server: Octopus
// trims the name as it stores it, refuses a name of nothing but white space
// (stored empty), refuses names containing `/`, `{` or `}`, and refuses a
// name made only of dots. A padded name would be stored trimmed, so the
// configuration could never match the state; all of these are refused here
// instead of at apply.
func rolloutGroupNameProblem(name string) string {
	if strings.TrimSpace(name) == "" {
		return "the name is empty or nothing but white space; Octopus trims the name when it stores it, so such a name would be stored empty"
	}
	if name != strings.TrimSpace(name) {
		return "the name starts or ends with white space, which Octopus trims as it stores it and answers the trimmed value"
	}
	if strings.ContainsAny(name, "/{}") {
		return "the name contains `/`, `{` or `}`, which Octopus refuses"
	}
	if strings.Trim(name, ".") == "" {
		return "the name is made only of dots, which Octopus refuses"
	}
	return ""
}

var _ validator.String = rolloutGroupNameValidator{}

type rolloutGroupNameValidator struct{}

func (rolloutGroupNameValidator) Description(context.Context) string {
	return "the name must not be empty or white space only, must not start or end with white space, and must not contain `/`, `{` or `}` or be made only of dots"
}

func (v rolloutGroupNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (rolloutGroupNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if problem := rolloutGroupNameProblem(req.ConfigValue.ValueString()); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Rollout Group Name", problem)
	}
}

// rolloutGroupIDProblem refuses an identifier that is blank or padded. The
// server resolves identifiers ignoring case and answers the canonical
// spelling, so the case is kept as configured; white space around it is not
// resolved the same way and would fail every request.
func rolloutGroupIDProblem(value string) string {
	if strings.TrimSpace(value) == "" {
		return "the identifier is empty or nothing but white space"
	}
	if value != strings.TrimSpace(value) {
		return "the identifier starts or ends with white space"
	}
	return ""
}

var _ validator.String = rolloutGroupProjectIDValidator{}

type rolloutGroupProjectIDValidator struct{}

func (rolloutGroupProjectIDValidator) Description(context.Context) string {
	return "the project_id must not be empty, white space only, or padded with white space"
}

func (v rolloutGroupProjectIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (rolloutGroupProjectIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if problem := rolloutGroupIDProblem(req.ConfigValue.ValueString()); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Rollout Group Project ID", problem)
	}
}

var _ validator.String = rolloutGroupSpaceIDValidator{}

type rolloutGroupSpaceIDValidator struct{}

func (rolloutGroupSpaceIDValidator) Description(context.Context) string {
	return "the space_id must not be empty, white space only, or padded with white space"
}

func (v rolloutGroupSpaceIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (rolloutGroupSpaceIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if problem := rolloutGroupIDProblem(req.ConfigValue.ValueString()); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Rollout Group Space ID", problem)
	}
}
