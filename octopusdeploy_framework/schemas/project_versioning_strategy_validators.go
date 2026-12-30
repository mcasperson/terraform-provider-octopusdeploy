package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// versioningStrategyNonBlankValidator refuses a value that is empty or only white space. Such a
// value is sent to Octopus unchanged and only fails (or stores nothing) at apply, so it is
// refused while planning instead.
type versioningStrategyNonBlankValidator struct{}

var _ validator.String = versioningStrategyNonBlankValidator{}

func (versioningStrategyNonBlankValidator) Description(context.Context) string {
	return "must contain at least one character that is not white space"
}

func (v versioningStrategyNonBlankValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (versioningStrategyNonBlankValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value",
			fmt.Sprintf("Attribute %s must contain at least one character that is not white space.", req.Path))
	}
}

// versioningStrategyIDValidator refuses a blank or padded ID. Octopus looks IDs up exactly as
// written, so a padded ID never matches and only fails at apply.
type versioningStrategyIDValidator struct{}

var _ validator.String = versioningStrategyIDValidator{}

func (versioningStrategyIDValidator) Description(context.Context) string {
	return "must be an ID without leading or trailing white space"
}

func (v versioningStrategyIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (versioningStrategyIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if value == "" || strings.TrimSpace(value) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value",
			fmt.Sprintf("Attribute %s must contain at least one character that is not white space.", req.Path))
	} else if value != strings.TrimSpace(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value",
			fmt.Sprintf("Attribute %s must not have leading or trailing white space: Octopus looks the ID up exactly as written, so a padded ID never matches.", req.Path))
	}
}
