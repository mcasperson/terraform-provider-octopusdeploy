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

// environmentNameValidator refuses a name Octopus trims or refuses as it stores it. Octopus trims the
// name, validates it as a path segment and refuses more than 50 characters counted in UTF-16 code
// units, and answers the trimmed value, so a padded or longer name could never match the state.
type environmentNameValidator struct{}

var _ validator.String = environmentNameValidator{}

func (environmentNameValidator) Description(context.Context) string {
	return "must not start or end with white space, and must be at most 50 characters long"
}

func (v environmentNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (environmentNameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	problem := ""
	switch {
	case strings.TrimSpace(value) != value:
		problem = "it starts or ends with white space, which Octopus trims as it stores it and answers the trimmed value"
	case len(utf16.Encode([]rune(value))) > 50:
		problem = fmt.Sprintf("it is %d characters long; Octopus counts characters in UTF-16 code units and refuses a name of more than 50", len(utf16.Encode([]rune(value))))
	}
	if problem == "" {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid Environment Name",
		fmt.Sprintf("Attribute %s %s: %s.", req.Path, environmentNameValidator{}.Description(ctx), problem))
}

// environmentDescriptionValidator refuses a description Octopus trims or refuses as it stores it. Octopus
// trims the description, refuses more than 10240 characters counted in UTF-16 code units, and answers
// the trimmed value, so a padded or longer description could never match the state.
type environmentDescriptionValidator struct{}

var _ validator.String = environmentDescriptionValidator{}

func (environmentDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space, and must be at most 10240 characters long"
}

func (v environmentDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (environmentDescriptionValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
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
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid Environment Description",
		fmt.Sprintf("Attribute %s %s: %s.", req.Path, environmentDescriptionValidator{}.Description(ctx), problem))
}

// environmentTagIDPattern matches a tag addressed by the IDs of its tag set and tag, such as
// TagSets-1/Tags-1. Octopus accepts that form but answers the canonical name.
var environmentTagIDPattern = regexp.MustCompile(`(?i)^tagsets-\d+/tags-\d+$`)

// environmentTagsValidator refuses the tags Octopus cannot store, or stores but answers in another
// form, so that the configuration could never match the state.
type environmentTagsValidator struct{}

var _ validator.Set = environmentTagsValidator{}

func (environmentTagsValidator) Description(context.Context) string {
	return "elements must be canonical tag names such as \"Region/APAC\", not blank and not tag IDs"
}

func (v environmentTagsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (environmentTagsValidator) ValidateSet(ctx context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	for _, element := range req.ConfigValue.Elements() {
		tag, ok := element.(types.String)
		if !ok || tag.IsNull() || tag.IsUnknown() {
			continue
		}

		value := tag.ValueString()
		switch {
		case strings.TrimSpace(value) == "":
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid Environment Tag",
				fmt.Sprintf("Attribute %s contains a blank tag. Octopus cannot store one: it answers a server error with no message. Remove the blank tag.", req.Path))
			return
		case environmentTagIDPattern.MatchString(value):
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid Environment Tag",
				fmt.Sprintf("Attribute %s contains %q, which addresses a tag by its IDs. Octopus accepts that form but answers the canonical name TagSetName/TagName, so the configuration would never match. Write the tag as TagSetName/TagName instead.", req.Path, value))
			return
		}
	}
}
