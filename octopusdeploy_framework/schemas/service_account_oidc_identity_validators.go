package schemas

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// oidcIssuerValidator refuses issuers Octopus refuses, or stores in a form that can never
// be used for discovery. Octopus requires an absolute HTTPS URI, drops the default port,
// resolves dot segments and decodes needless escapes, and stores userinfo, query and
// fragment verbatim - so those forms only fail, or worse, send credentials to a host.
type oidcIssuerValidator struct{}

var _ validator.String = oidcIssuerValidator{}

func (oidcIssuerValidator) Description(context.Context) string {
	return "must be an absolute HTTPS URI with a host and no userinfo, query or fragment"
}

func (v oidcIssuerValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (oidcIssuerValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	problem := ""
	if strings.TrimSpace(value) != value {
		problem = "it starts or ends with white space"
	} else if strings.ContainsFunc(value, unicode.IsControl) {
		problem = "it contains a control character"
	} else {
		parsed, err := url.Parse(value)
		switch {
		case err != nil || !parsed.IsAbs() || parsed.Host == "":
			problem = "it is not an absolute URI with a host"
		case !strings.EqualFold(parsed.Scheme, "https"):
			problem = "it does not use HTTPS"
		case parsed.User != nil:
			problem = "it contains userinfo, which Octopus stores verbatim"
		case parsed.RawQuery != "" || parsed.Fragment != "":
			problem = "it contains a query or fragment, which Octopus stores verbatim and discovery never uses"
		default:
			if port := parsed.Port(); port != "" {
				if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
					problem = fmt.Sprintf("it uses port %q, which is not between 1 and 65535", port)
				}
			}
		}
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid OIDC Issuer",
			fmt.Sprintf("Attribute %s %s: %s.", req.Path, oidcIssuerValidator{}.Description(context.Background()), problem))
	}
}

// oidcSubjectValidator refuses subjects that never match, or that match every token.
// Octopus stores the subject verbatim and matches it as a pattern, so surrounding white
// space never matches and a pattern of only `*` matches every subject.
type oidcSubjectValidator struct{}

var _ validator.String = oidcSubjectValidator{}

func (oidcSubjectValidator) Description(context.Context) string {
	return "must not be blank, have surrounding white space, contain a control character, or be made only of * characters"
}

func (v oidcSubjectValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (oidcSubjectValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	problem := ""
	switch {
	case strings.TrimSpace(value) == "":
		problem = "it is blank"
	case strings.TrimSpace(value) != value:
		problem = "it starts or ends with white space, which Octopus stores verbatim and never matches"
	case strings.ContainsFunc(value, unicode.IsControl):
		problem = "it contains a control character"
	case strings.Trim(value, "*") == "":
		problem = "it is made only of `*` characters and matches every subject"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid OIDC Subject",
			fmt.Sprintf("Attribute %s %s: %s.", req.Path, oidcSubjectValidator{}.Description(context.Background()), problem))
	}
}

// oidcAudienceValidator refuses audiences Octopus stores verbatim but that never match:
// a blank one and one with surrounding white space. An empty audience means no audience.
type oidcAudienceValidator struct{}

var _ validator.String = oidcAudienceValidator{}

func (oidcAudienceValidator) Description(context.Context) string {
	return "must not be blank or have surrounding white space"
}

func (v oidcAudienceValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (oidcAudienceValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	problem := ""
	switch {
	case value != "" && strings.TrimSpace(value) == "":
		problem = "it is blank"
	case strings.TrimSpace(value) != value:
		problem = "it starts or ends with white space, which Octopus stores verbatim and never matches"
	case strings.ContainsFunc(value, unicode.IsControl):
		problem = "it contains a control character"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid OIDC Audience",
			fmt.Sprintf("Attribute %s %s: %s.", req.Path, oidcAudienceValidator{}.Description(context.Background()), problem))
	}
}

// oidcClaimValidator refuses claim names that never match, or that Octopus reserves.
// Claim names are looked up exactly, so surrounding white space never matches, and the
// reserved names are refused ignoring case.
type oidcClaimValidator struct{}

var _ validator.String = oidcClaimValidator{}

func (oidcClaimValidator) Description(context.Context) string {
	return "must not be blank, have surrounding white space, contain a control character, or be a reserved claim"
}

func (v oidcClaimValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (oidcClaimValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	problem := ""
	switch {
	case strings.TrimSpace(value) == "":
		problem = "it is blank"
	case strings.TrimSpace(value) != value:
		problem = "it starts or ends with white space, which never matches a claim name"
	case strings.ContainsFunc(value, unicode.IsControl):
		problem = "it contains a control character"
	default:
		for _, reserved := range claimConditionReservedClaims {
			if strings.EqualFold(value, reserved) {
				problem = fmt.Sprintf("it is the reserved claim %q", reserved)
				break
			}
		}
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Claim Condition Claim",
			fmt.Sprintf("Attribute %s %s: %s.", req.Path, oidcClaimValidator{}.Description(context.Background()), problem))
	}
}

// oidcClaimValuesValidator refuses values that never match: surrounding white space and
// control characters, which Octopus stores verbatim.
type oidcClaimValuesValidator struct{}

var _ validator.List = oidcClaimValuesValidator{}

func (oidcClaimValuesValidator) Description(context.Context) string {
	return "elements must not have surrounding white space or contain a control character"
}

func (v oidcClaimValuesValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (oidcClaimValuesValidator) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	for i, element := range req.ConfigValue.Elements() {
		value, ok := element.(types.String)
		if !ok || value.IsNull() || value.IsUnknown() {
			continue
		}
		text := value.ValueString()
		switch {
		case strings.TrimSpace(text) != text:
			resp.Diagnostics.AddAttributeError(req.Path.AtListIndex(i), "Invalid Claim Condition Value",
				fmt.Sprintf("Attribute %s starts or ends with white space, which Octopus stores verbatim and never matches.", req.Path.AtListIndex(i)))
			return
		case strings.ContainsFunc(text, unicode.IsControl):
			resp.Diagnostics.AddAttributeError(req.Path.AtListIndex(i), "Invalid Claim Condition Value",
				fmt.Sprintf("Attribute %s contains a control character.", req.Path.AtListIndex(i)))
			return
		}
	}
}

// oidcClaimConditionsValidator refuses repeated claim names and repeated values. Octopus
// refuses a repeated claim and a repeated value can never match twice, so either makes
// the conditions unusable.
type oidcClaimConditionsValidator struct{}

var _ validator.List = oidcClaimConditionsValidator{}

func (oidcClaimConditionsValidator) Description(context.Context) string {
	return "claim names must be unique ignoring case, and values must be unique within a condition"
}

func (v oidcClaimConditionsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (oidcClaimConditionsValidator) ValidateList(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	var conditions []OIDCClaimConditionModel
	if diags := req.ConfigValue.ElementsAs(ctx, &conditions, false); diags.HasError() {
		return
	}
	seenClaims := make(map[string]int)
	for i, condition := range conditions {
		if condition.Claim.IsUnknown() {
			continue
		}
		key := strings.ToLower(condition.Claim.ValueString())
		if first, ok := seenClaims[key]; ok {
			resp.Diagnostics.AddAttributeError(req.Path.AtListIndex(i), "Duplicate Claim Condition",
				fmt.Sprintf("Attribute %s repeats the claim %q already used at index %d. Octopus refuses a repeated claim.", req.Path, condition.Claim.ValueString(), first))
			return
		}
		seenClaims[key] = i
		if condition.Values.IsNull() || condition.Values.IsUnknown() {
			continue
		}
		var values []string
		if diags := condition.Values.ElementsAs(ctx, &values, false); diags.HasError() {
			continue
		}
		seenValues := make(map[string]bool)
		for _, value := range values {
			if seenValues[value] {
				resp.Diagnostics.AddAttributeError(req.Path.AtListIndex(i), "Duplicate Claim Condition Value",
					fmt.Sprintf("Attribute %s repeats the value %q. Remove the duplicate.", req.Path, value))
				return
			}
			seenValues[value] = true
		}
	}
}
