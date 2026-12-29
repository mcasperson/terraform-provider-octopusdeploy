package schemas

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// tagNameValidator refuses names Octopus trims or refuses as it stores them. Measured on
// 2027.0.13664: a padded name is stored trimmed (so state could never match the
// configuration), and a blank or "/" name is refused. Other characters a tag set name
// refuses (comma, backslash, &, ?, ") are accepted in tag names, so they are not refused.
type tagNameValidator struct{}

var _ validator.String = tagNameValidator{}

func (tagNameValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, and must not contain /"
}

func (v tagNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (tagNameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	problem := ""
	switch {
	case strings.TrimSpace(value) == "":
		problem = "it is blank, which Octopus refuses"
	case strings.TrimSpace(value) != value:
		problem = "it starts or ends with white space, which Octopus trims as it stores it and answers the trimmed value"
	case strings.Contains(value, "/"):
		problem = "it contains /, which Octopus refuses in a tag name"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tag Name", fmt.Sprintf("Attribute %s %s: %s.", req.Path, tagNameValidator{}.Description(ctx), problem))
	}
}

var tagColorPattern = regexp.MustCompile(`^#([A-Fa-f0-9]{6}|[A-Fa-f0-9]{3})$`)

// tagColorValidator refuses colours Octopus refuses. TagValidator requires #RGB or #RRGGBB.
type tagColorValidator struct{}

var _ validator.String = tagColorValidator{}

func (tagColorValidator) Description(context.Context) string {
	return "must be a hex colour code such as #112233 or #abc"
}

func (v tagColorValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (tagColorValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !tagColorPattern.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tag Color", fmt.Sprintf("Attribute %s %s; got %q.", req.Path, tagColorValidator{}.Description(ctx), req.ConfigValue.ValueString()))
	}
}

// tagDescriptionValidator refuses a description Octopus trims as it stores it. Octopus
// does not cap a tag description's length (10241 characters were stored), so none is imposed.
type tagDescriptionValidator struct{}

var _ validator.String = tagDescriptionValidator{}

func (tagDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space"
}

func (v tagDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (tagDescriptionValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if strings.TrimSpace(req.ConfigValue.ValueString()) != req.ConfigValue.ValueString() {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tag Description", fmt.Sprintf("Attribute %s %s: it starts or ends with white space, which Octopus trims as it stores it and answers the trimmed value.", req.Path, tagDescriptionValidator{}.Description(ctx)))
	}
}

var tagSetIDPattern = regexp.MustCompile(`^TagSets-[0-9]+$`)

type tagSetIDValidator struct{}

var _ validator.String = tagSetIDValidator{}

func (tagSetIDValidator) Description(context.Context) string {
	return "must be the ID of a tag set, such as TagSets-1"
}

func (v tagSetIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (tagSetIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !tagSetIDPattern.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tag Set ID", fmt.Sprintf("Attribute %s must be the ID of a tag set, such as TagSets-1; got %q.", req.Path, req.ConfigValue.ValueString()))
	}
}

// tagSortOrderValidator refuses values that do not fit the int Octopus stores. Negative
// values are accepted by Octopus, so only the int32 range is enforced.
type tagSortOrderValidator struct{}

var _ validator.Int64 = tagSortOrderValidator{}

func (tagSortOrderValidator) Description(context.Context) string {
	return "must fit in a 32-bit integer"
}

func (v tagSortOrderValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (tagSortOrderValidator) ValidateInt64(_ context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.ValueInt64() < math.MinInt32 || req.ConfigValue.ValueInt64() > math.MaxInt32 {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tag Sort Order", fmt.Sprintf("Attribute %s must fit in a 32-bit integer; got %d.", req.Path, req.ConfigValue.ValueInt64()))
	}
}
