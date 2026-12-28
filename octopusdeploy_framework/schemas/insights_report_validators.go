package schemas

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// insightsReportNameValidator refuses the report names Octopus rewrites as it
// stores them or refuses with a message a client cannot act on: it trims the
// surrounding white space, and it refuses a blank name, one longer than 200
// characters and the name 'all' in any case. Measured on 0.0.0-local.
type insightsReportNameValidator struct{}

func (v insightsReportNameValidator) Description(_ context.Context) string {
	return "must be a name of 1 to 200 characters that is not 'all' in any case and has no surrounding white space"
}

func (v insightsReportNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v insightsReportNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	insightsReportTextProblem(resp, req.Path, req.ConfigValue.ValueString(), insightsReportTextRules{
		blank:         "Octopus refuses an empty or blank name (a blank one with a bare 'There was a problem with your request.').",
		padded:        "Octopus trims the surrounding white space from the name as it stores it, so an apply carrying the padded name ends with 'Provider produced inconsistent result after apply'. Write the name without the surrounding white space.",
		reserved:      "Octopus refuses the name 'all' in any case.",
		tooLong:       "Octopus refuses a name longer than 200 characters.",
		allowEmpty:    false,
		rejectPadding: true,
	})
}

// insightsReportDescriptionValidator refuses the descriptions Octopus rewrites
// or cannot store: it trims the surrounding white space, validates the length
// against 10240 characters but its database column holds 1000, so anything
// longer fails with a SQL truncation error. Measured on 0.0.0-local.
type insightsReportDescriptionValidator struct{}

func (v insightsReportDescriptionValidator) Description(_ context.Context) string {
	return "must be at most 1000 characters and have no surrounding white space"
}

func (v insightsReportDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v insightsReportDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	insightsReportTextProblem(resp, req.Path, req.ConfigValue.ValueString(), insightsReportTextRules{
		blank:         "",
		padded:        "Octopus trims the surrounding white space from the description as it stores it, and a description of white space alone is stored as an empty string, so an apply carrying it ends with 'Provider produced inconsistent result after apply'. Write the description without surrounding white space.",
		tooLong:       "Octopus validates the description against 10240 characters but its database column holds 1000, so a longer description fails with a SQL truncation error and is not stored.",
		allowEmpty:    true,
		rejectPadding: true,
		maxLength:     1000,
	})
}

// insightsReportEnvironmentGroupNameValidator refuses the environment group
// names Octopus cannot store: a blank one, one longer than 200 characters and
// the name 'all' in any case. Unlike the report name, Octopus keeps the
// surrounding white space of a group name as written, so padding is allowed.
// Measured on 0.0.0-local.
type insightsReportEnvironmentGroupNameValidator struct{}

func (v insightsReportEnvironmentGroupNameValidator) Description(_ context.Context) string {
	return "must be a name of 1 to 200 characters that is not 'all' in any case and is not blank"
}

func (v insightsReportEnvironmentGroupNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v insightsReportEnvironmentGroupNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	insightsReportTextProblem(resp, req.Path, req.ConfigValue.ValueString(), insightsReportTextRules{
		blank:         "Octopus refuses an empty or blank environment group name (a blank one with a bare 'There was a problem with your request.').",
		reserved:      "Octopus refuses the environment group name 'all' in any case.",
		tooLong:       "Octopus refuses an environment group name longer than 200 characters.",
		allowEmpty:    false,
		rejectPadding: false,
	})
}

type insightsReportTextRules struct {
	blank         string
	padded        string
	reserved      string
	tooLong       string
	allowEmpty    bool
	rejectPadding bool
	maxLength     int
}

// insightsReportTextProblem applies the shared name rules, counting characters
// the way .NET does (UTF-16 code units) for the length limits.
func insightsReportTextProblem(resp *validator.StringResponse, attrPath path.Path, value string, rules insightsReportTextRules) {
	if rules.maxLength == 0 {
		rules.maxLength = 200
	}

	if value == "" {
		if rules.allowEmpty {
			return
		}
		resp.Diagnostics.AddAttributeError(attrPath, "Invalid text", rules.blank)
		return
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		// A text of white space alone: Octopus refuses it as a blank name, or
		// trims it to empty for a text that may be empty, and the trimmed
		// answer would not match the configuration either way.
		if rules.allowEmpty {
			resp.Diagnostics.AddAttributeError(attrPath, "Invalid text", rules.padded)
		} else {
			resp.Diagnostics.AddAttributeError(attrPath, "Invalid text", rules.blank)
		}
		return
	}

	if rules.rejectPadding && trimmed != value {
		resp.Diagnostics.AddAttributeError(attrPath, "Invalid text", rules.padded)
		return
	}

	if rules.reserved != "" && strings.EqualFold(value, "all") {
		resp.Diagnostics.AddAttributeError(attrPath, "Invalid text", rules.reserved)
		return
	}

	if length := len(utf16.Encode([]rune(value))); length > rules.maxLength {
		resp.Diagnostics.AddAttributeError(attrPath, "Invalid text",
			fmt.Sprintf("%s The value has %d characters.", rules.tooLong, length))
	}
}