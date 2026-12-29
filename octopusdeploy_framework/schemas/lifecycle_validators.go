package schemas

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// lifecycleNameValidator refuses the lifecycle names Octopus cannot store, or stores under the reserved name.
// Octopus keeps the surrounding white space of a lifecycle name as written, so padding is allowed; but a name that
// is "all" once trimmed derives the reserved slug "all", and Octopus's own rule refusing the name "all" is not on
// the API path, so Octopus accepts every one of these. Measured on 0.0.0-local.
type lifecycleNameValidator struct{}

var _ validator.String = lifecycleNameValidator{}

func (lifecycleNameValidator) Description(context.Context) string {
	return "must not be blank, and must not be \"all\" in any case, or longer than 200 characters"
}

func (v lifecycleNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v lifecycleNameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	lifecycleTextProblem(resp, req.Path, req.ConfigValue.ValueString(), v.Description(ctx), lifecycleTextRules{
		blank:     "Octopus refuses an empty or blank lifecycle name with 'The Name field is required.'",
		reserved:  "Octopus derives the reserved slug \"all\" from a lifecycle named \"all\" in any case, with surrounding white space included; Octopus's own rule refusing the name is not on the API path, so it stores the name. Name the lifecycle something else.",
		tooLong:   "Octopus refuses a lifecycle name longer than 200 characters with a SQL truncation error (500) and stores nothing.",
		maxLength: 200,
	})
}

// lifecyclePhaseNameValidator refuses the phase names Octopus rewrites or refuses with a message about the wrong
// problem. Octopus trims the phase name as it stores it, so a phase named with white space alone is stored with an
// empty name and the divergence is invisible; it checks a phase name against the reserved name "all" before the
// trim, so a padded "all" passes that check and is stored as "all"; and it refuses both of those, plus a name
// longer than 200 characters, with 'One or more phases have a blank name.' whichever the cause. Measured on
// 0.0.0-local.
type lifecyclePhaseNameValidator struct{}

var _ validator.String = lifecyclePhaseNameValidator{}

func (lifecyclePhaseNameValidator) Description(context.Context) string {
	return "must not be blank, and must not be \"all\" in any case, or longer than 200 characters"
}

func (v lifecyclePhaseNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v lifecyclePhaseNameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	lifecycleTextProblem(resp, req.Path, req.ConfigValue.ValueString(), v.Description(ctx), lifecycleTextRules{
		blank:     "Octopus trims the phase name as it stores it, so a phase named with white space alone is stored with an empty name and the plan never shows it. Name the phase.",
		reserved:  "Octopus checks a phase name against the reserved name \"all\" before trimming it, so a padded \"all\" is stored as \"all\"; Octopus refuses the others with 'One or more phases have a blank name.' whichever the cause. Name the phase something else.",
		tooLong:   "Octopus refuses a phase name longer than 200 characters with 'One or more phases have a blank name.', whichever the cause.",
		maxLength: 200,
	})
}

// lifecycleDescriptionValidator refuses the descriptions Octopus cannot store. Octopus trims the description and
// refuses one longer than 10240 characters; the provider keeps the configured spelling of a description it stores,
// so padding is allowed. Measured on 0.0.0-local.
type lifecycleDescriptionValidator struct{}

var _ validator.String = lifecycleDescriptionValidator{}

func (lifecycleDescriptionValidator) Description(context.Context) string {
	return "must be at most 10240 characters long"
}

func (v lifecycleDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v lifecycleDescriptionValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	lifecycleTextProblem(resp, req.Path, req.ConfigValue.ValueString(), v.Description(ctx), lifecycleTextRules{
		allowEmpty: true,
		tooLong:    "Octopus refuses a description longer than 10240 characters.",
		maxLength:  10240,
	})
}

type lifecycleTextRules struct {
	blank      string
	reserved   string
	tooLong    string
	allowEmpty bool
	maxLength  int
}

// lifecycleTextProblem applies the shared text rules, counting characters the way .NET does (UTF-16 code units)
// for the length limit and comparing the reserved name against the trimmed value, because Octopus trims what it
// stores and checks "all" before that trim.
func lifecycleTextProblem(resp *validator.StringResponse, attrPath path.Path, value string, description string, rules lifecycleTextRules) {
	problem := ""
	switch {
	case rules.allowEmpty:
		if len(utf16.Encode([]rune(value))) > rules.maxLength {
			problem = fmt.Sprintf("%s The value has %d characters.", rules.tooLong, len(utf16.Encode([]rune(value))))
		}
	case value == "" || strings.TrimSpace(value) == "":
		problem = rules.blank
	case rules.reserved != "" && strings.EqualFold(strings.TrimSpace(value), "all"):
		problem = rules.reserved
	case len(utf16.Encode([]rune(value))) > rules.maxLength:
		problem = fmt.Sprintf("%s The value has %d characters.", rules.tooLong, len(utf16.Encode([]rune(value))))
	}
	if problem == "" {
		return
	}
	resp.Diagnostics.AddAttributeError(attrPath, "Invalid text",
		fmt.Sprintf("Attribute %s %s: %s.", attrPath, description, problem))
}
