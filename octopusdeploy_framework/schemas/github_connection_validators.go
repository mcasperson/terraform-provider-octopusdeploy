package schemas

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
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
