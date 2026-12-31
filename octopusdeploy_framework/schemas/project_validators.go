package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// projectNameValidator refuses a name Octopus cannot store as written: a blank
// name is refused on create, and a padded name is trimmed as it is stored, so
// the state would never match the configuration.
type projectNameValidator struct{}

var _ validator.String = projectNameValidator{}

func (projectNameValidator) Description(context.Context) string {
	return "must not be blank or padded, and must be at most 200 characters long"
}

func (v projectNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (projectNameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Project Name", fmt.Sprintf("Attribute %s must not be blank.", req.Path))
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Project Name", fmt.Sprintf("Attribute %s is padded with white space, which Octopus trims as it stores it.", req.Path))
	case len(utf16.Encode([]rune(value))) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Project Name", fmt.Sprintf("Attribute %s is %d characters long; Octopus refuses a name of more than 200.", req.Path, len(utf16.Encode([]rune(value)))))
	}
}

func projectIDPattern(prefix string) *regexp.Regexp {
	return regexp.MustCompile(`^` + regexp.QuoteMeta(prefix) + `-[0-9]+$`)
}

// projectStringIDValidator refuses an ID Octopus would answer in another form:
// padded, wrong-kind or non-canonical IDs are accepted by the deserializer in
// some cases and canonicalised, so the state would never match.
type projectStringIDValidator struct {
	pattern *regexp.Regexp
	example string
}

var _ validator.String = projectStringIDValidator{}

func newProjectIDValidator(prefix string) projectStringIDValidator {
	return projectStringIDValidator{pattern: projectIDPattern(prefix), example: prefix + "-1"}
}

func (v projectStringIDValidator) Description(context.Context) string {
	return fmt.Sprintf("must be an ID such as %s, with no white space", v.example)
}

func (v projectStringIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v projectStringIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !v.pattern.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Project ID",
			fmt.Sprintf("Attribute %s must be an ID such as %s, with no white space. Got %q.", req.Path, v.example, req.ConfigValue.ValueString()))
	}
}

// projectSetIDValidator refuses blank, padded or wrong-kind set members.
type projectSetIDValidator struct {
	pattern *regexp.Regexp
	example string
}

var _ validator.Set = projectSetIDValidator{}

func newProjectSetIDValidator(prefix string) projectSetIDValidator {
	return projectSetIDValidator{pattern: projectIDPattern(prefix), example: prefix + "-1"}
}

func (v projectSetIDValidator) Description(context.Context) string {
	return fmt.Sprintf("elements must be IDs such as %s, with no white space", v.example)
}

func (v projectSetIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v projectSetIDValidator) ValidateSet(_ context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	for _, element := range req.ConfigValue.Elements() {
		value, ok := element.(types.String)
		if !ok || value.IsNull() || value.IsUnknown() {
			continue
		}
		if !v.pattern.MatchString(value.ValueString()) {
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid Project ID",
				fmt.Sprintf("Attribute %s contains %q, which is not an ID such as %s.", req.Path, value.ValueString(), v.example))
			return
		}
	}
}

// projectTagSetValidator refuses blank or padded project tags; Octopus answers
// tags in canonical TagSetName/TagName form, so padding never matches.
type projectTagSetValidator struct{}

var _ validator.Set = projectTagSetValidator{}

func (projectTagSetValidator) Description(context.Context) string {
	return "elements must not be blank or padded"
}

func (v projectTagSetValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (projectTagSetValidator) ValidateSet(_ context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	for _, element := range req.ConfigValue.Elements() {
		value, ok := element.(types.String)
		if !ok || value.IsNull() || value.IsUnknown() {
			continue
		}
		if strings.TrimSpace(value.ValueString()) == "" || strings.TrimSpace(value.ValueString()) != value.ValueString() {
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid Project Tag",
				fmt.Sprintf("Attribute %s contains %q, which is blank or padded.", req.Path, value.ValueString()))
			return
		}
	}
}
