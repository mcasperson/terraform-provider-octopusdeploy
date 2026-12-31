package schemas

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// gitHubCanonicalInstallationIDPattern matches an installation ID in the shape
// Octopus stores it. CreateGitHubAppConnectionService parses the ID with
// long.TryParse and stores longInstallationId.ToString(), which strips leading
// zeros and refuses anything outside the range of a 64-bit integer.
var gitHubCanonicalInstallationIDPattern = regexp.MustCompile(`^(0|[1-9]\d*)$`)

// gitHubInstallationIDValidator refuses the installation IDs Octopus would
// store in another shape than the configuration writes, or refuse at apply.
type gitHubInstallationIDValidator struct{}

var _ validator.String = gitHubInstallationIDValidator{}

func (v gitHubInstallationIDValidator) Description(_ context.Context) string {
	return "value must be the numeric ID of a GitHub App installation, without leading zeros and within the range of a 64-bit integer"
}

func (v gitHubInstallationIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gitHubInstallationIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := strings.TrimSpace(req.ConfigValue.ValueString())
	if value == "" {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid GitHub App installation ID",
			fmt.Sprintf("%q is not the numeric ID of a GitHub App installation. Octopus refuses a blank installation ID.", req.ConfigValue.ValueString()))
		return
	}
	if !gitHubNumericIDPattern.MatchString(value) {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid GitHub App installation ID",
			fmt.Sprintf("%q is not the numeric ID of a GitHub App installation.", req.ConfigValue.ValueString()))
		return
	}
	if !gitHubCanonicalInstallationIDPattern.MatchString(value) {
		normalized := strings.TrimLeft(value, "0")
		if normalized == "" {
			normalized = "0"
		}
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid GitHub App installation ID",
			fmt.Sprintf("%q has leading zeros. Octopus parses the installation ID as a 64-bit integer and stores the normalized form, so %q would be stored as %q, and every plan would differ from what Octopus holds.",
				value, value, normalized))
		return
	}
	if _, err := strconv.ParseInt(value, 10, 64); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid GitHub App installation ID",
			fmt.Sprintf("%q is out of range. Octopus parses the installation ID as a 64-bit integer, whose largest value is %d.",
				value, int64(math.MaxInt64)))
	}
}

// GitHubInstallationIDValidator refuses the installation IDs Octopus stores in
// another shape than the configuration writes, or refuses at apply.
func GitHubInstallationIDValidator() validator.String {
	return gitHubInstallationIDValidator{}
}

// gitHubRepositoryIDsValidator refuses repository IDs Octopus would store in
// another shape than the configuration writes (leading zeros are normalised by
// the 64-bit parse, like installation IDs) or refuse at apply (blank,
// non-numeric, outside the 64-bit range). Surrounding whitespace is kept: the
// request trims it and the read-back keeps the configured spelling. IDs that
// are the same once trimmed are also refused, as they would be sent twice.
type gitHubRepositoryIDsValidator struct{}

var _ validator.Set = gitHubRepositoryIDsValidator{}

func (gitHubRepositoryIDsValidator) Description(context.Context) string {
	return "elements must be numeric GitHub repository IDs without leading zeros and within the range of a 64-bit integer, with no duplicates once surrounding whitespace is ignored"
}

func (v gitHubRepositoryIDsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (gitHubRepositoryIDsValidator) ValidateSet(_ context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	seen := map[string]string{}
	for _, element := range req.ConfigValue.Elements() {
		value, ok := element.(types.String)
		if !ok || value.IsNull() || value.IsUnknown() {
			continue
		}
		raw := value.ValueString()
		trimmed := strings.TrimSpace(raw)
		switch {
		case trimmed == "":
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid GitHub repository ID",
				fmt.Sprintf("Attribute %s contains %q, which is not the numeric ID of a GitHub repository.", req.Path, raw))
			return
		case !gitHubNumericIDPattern.MatchString(trimmed):
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid GitHub repository ID",
				fmt.Sprintf("Attribute %s contains %q, which is not the numeric ID of a GitHub repository.", req.Path, raw))
			return
		case !gitHubCanonicalInstallationIDPattern.MatchString(trimmed):
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid GitHub repository ID",
				fmt.Sprintf("Attribute %s contains %q, which has leading zeros. Octopus parses repository IDs as 64-bit integers and stores the normalized form, so %q would be stored as %q, and every plan would differ from what Octopus holds.", req.Path, raw, raw, strings.TrimLeft(trimmed, "0")))
			return
		case func() bool { _, err := strconv.ParseInt(trimmed, 10, 64); return err != nil }():
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid GitHub repository ID",
				fmt.Sprintf("Attribute %s contains %q, which is out of range. Octopus parses repository IDs as 64-bit integers, whose largest value is %d.", req.Path, raw, int64(math.MaxInt64)))
			return
		}
		if previous, duplicate := seen[trimmed]; duplicate {
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid GitHub repository ID",
				fmt.Sprintf("Attribute %s contains %q and %q, which are the same repository ID once surrounding whitespace is ignored.", req.Path, previous, raw))
			return
		}
		seen[trimmed] = raw
	}
}

// GitHubRepositoryIDsValidator refuses the repository IDs Octopus stores in
// another shape than the configuration writes, or refuses at apply.
func GitHubRepositoryIDsValidator() validator.Set {
	return gitHubRepositoryIDsValidator{}
}
