package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// runbookSnapshotNameValidator refuses a name Octopus trims or refuses as it
// stores it. Measured against the server: a name of only white space is
// refused with "The Name field is required.", and a padded name is stored
// trimmed, so the configuration could never match the state.
type runbookSnapshotNameValidator struct{}

var _ validator.String = runbookSnapshotNameValidator{}

func (runbookSnapshotNameValidator) Description(context.Context) string {
	return "must not be blank and must not start or end with white space"
}

func (v runbookSnapshotNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (runbookSnapshotNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Runbook Snapshot Name",
			fmt.Sprintf("Attribute %s must not be blank: Octopus refuses a name that is only white space.", req.Path))
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Runbook Snapshot Name",
			fmt.Sprintf("Attribute %s starts or ends with white space, which Octopus trims as it stores it and answers the trimmed value, so the configuration could never match the state. Write the name already trimmed.", req.Path))
	}
}

// runbookSnapshotIDValidator refuses an ID Octopus cannot use. Measured
// against the server: an empty project or runbook ID is refused with
// "No project ID was specified." / "No runbook ID was specified.", and a
// padded ID names nothing.
type runbookSnapshotIDValidator struct {
	field string
}

var _ validator.String = runbookSnapshotIDValidator{}

func (v runbookSnapshotIDValidator) Description(context.Context) string {
	return "must not be blank and must not start or end with white space"
}

func (v runbookSnapshotIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v runbookSnapshotIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Runbook Snapshot ID",
			fmt.Sprintf("Attribute %s must not be blank: Octopus refuses a snapshot with no %s.", req.Path, v.field))
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Runbook Snapshot ID",
			fmt.Sprintf("Attribute %s starts or ends with white space, which names no %s. Write the ID without surrounding white space.", req.Path, v.field))
	}
}
