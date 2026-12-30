package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// runbookNameValidator refuses a name Octopus trims as it stores it: a padded
// name would be answered trimmed, so the configuration could never match the
// state, and a blank name is refused by Octopus.
type runbookNameValidator struct{}

var _ validator.String = runbookNameValidator{}

func (runbookNameValidator) Description(context.Context) string {
	return "must not be blank and must not start or end with white space"
}

func (v runbookNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (runbookNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Runbook Name",
			fmt.Sprintf("Attribute %s must not be blank.", req.Path))
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Runbook Name",
			fmt.Sprintf("Attribute %s starts or ends with white space, which Octopus trims as it stores it and answers the trimmed value, so the configuration could never match the state. Write the name already trimmed.", req.Path))
	}
}

// runbookProjectIDValidator refuses a project ID that names nothing: a blank
// ID is refused by Octopus and a padded ID names no project.
type runbookProjectIDValidator struct{}

var _ validator.String = runbookProjectIDValidator{}

func (runbookProjectIDValidator) Description(context.Context) string {
	return "must not be blank and must not start or end with white space"
}

func (v runbookProjectIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (runbookProjectIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Runbook Project ID",
			fmt.Sprintf("Attribute %s must not be blank: Octopus refuses a runbook with no project ID.", req.Path))
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Runbook Project ID",
			fmt.Sprintf("Attribute %s starts or ends with white space, which names no project. Write the ID without surrounding white space.", req.Path))
	}
}
