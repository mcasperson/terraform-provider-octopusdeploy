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

// tagSetNameValidator refuses names Octopus trims, refuses, or reserves. Octopus trims the name,
// refuses more than 200 characters (UTF-16 code units), refuses /, \, comma, &, ? and " anywhere
// in it, and reserves the system tag set names, so such a name could never match the state.
type tagSetNameValidator struct{}

var _ validator.String = tagSetNameValidator{}

func (tagSetNameValidator) Description(context.Context) string {
	return "must not start or end with white space, must be at most 200 characters long, must not contain / \\ , & ? or \", and must not be a reserved system name"
}

func (v tagSetNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (tagSetNameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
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
	case len(utf16.Encode([]rune(value))) > 200:
		problem = fmt.Sprintf("it is %d characters long; Octopus refuses a name of more than 200", len(utf16.Encode([]rune(value))))
	case strings.ContainsAny(value, `/\,&?"`):
		problem = "it contains a character Octopus refuses in a tag set name (/, \\, comma, &, ? or \")"
	case strings.EqualFold(value, "Default Target Tags") || strings.EqualFold(value, "[System] Target Tags"):
		problem = "it is a name reserved for system use"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tag Set Name", fmt.Sprintf("Attribute %s %s: %s.", req.Path, tagSetNameValidator{}.Description(ctx), problem))
	}
}

// tagSetDescriptionValidator refuses a description Octopus trims or refuses as it stores it.
type tagSetDescriptionValidator struct{}

var _ validator.String = tagSetDescriptionValidator{}

func (tagSetDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space, and must be at most 10240 characters long"
}

func (v tagSetDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (tagSetDescriptionValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tag Set Description", fmt.Sprintf("Attribute %s %s: it starts or ends with white space, which Octopus trims as it stores it and answers the trimmed value.", req.Path, tagSetDescriptionValidator{}.Description(ctx)))
	case len(utf16.Encode([]rune(value))) > 10240:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tag Set Description", fmt.Sprintf("Attribute %s %s: it is %d characters long; Octopus refuses a description of more than 10240.", req.Path, tagSetDescriptionValidator{}.Description(ctx), len(utf16.Encode([]rune(value)))))
	}
}

var tagSetSpaceIDPattern = regexp.MustCompile(`^Spaces-[0-9]+$`)

// tagSetSpaceIDValidator refuses space IDs Octopus would normalise. Octopus answers the canonical
// "Spaces-N" spelling, so a lower-case or path-shaped value could never match the state.
type tagSetSpaceIDValidator struct{}

var _ validator.String = tagSetSpaceIDValidator{}

func (tagSetSpaceIDValidator) Description(context.Context) string {
	return "must be the ID of a space, such as Spaces-1"
}

func (v tagSetSpaceIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (tagSetSpaceIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !tagSetSpaceIDPattern.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Space ID", fmt.Sprintf("Attribute %s must be the ID of a space, such as Spaces-1; got %q.", req.Path, req.ConfigValue.ValueString()))
	}
}

// tagSetScopesValidator refuses an empty scope list and repeated scopes. Octopus deduplicates
// scopes (case-insensitively) and defaults an omitted list to Tenant, so a duplicate or an empty
// list could never match the state; an empty list sent on update is dropped by the client and
// Octopus defaults it back to Tenant.
type tagSetScopesValidator struct{}

var _ validator.List = tagSetScopesValidator{}

func (tagSetScopesValidator) Description(context.Context) string {
	return "must name at least one scope, without repeating a scope"
}

func (v tagSetScopesValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (tagSetScopesValidator) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || len(req.ConfigValue.Elements()) == 0 {
		if !req.ConfigValue.IsNull() && !req.ConfigValue.IsUnknown() && len(req.ConfigValue.Elements()) == 0 {
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tag Set Scopes", fmt.Sprintf("Attribute %s must name at least one scope; Octopus defaults an empty scope list to Tenant.", req.Path))
		}
		return
	}
	seen := map[string]bool{}
	for _, element := range req.ConfigValue.Elements() {
		s, ok := element.(types.String)
		if !ok || s.IsNull() || s.IsUnknown() {
			continue
		}
		key := strings.ToLower(s.ValueString())
		if seen[key] {
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tag Set Scopes", fmt.Sprintf("Attribute %s repeats the scope %q; Octopus deduplicates scopes, so the configuration would never match the state.", req.Path, s.ValueString()))
			return
		}
		seen[key] = true
	}
}
