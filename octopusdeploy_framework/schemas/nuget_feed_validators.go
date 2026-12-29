package schemas

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// nugetFeedURIValidator guards the address of a NuGet feed. Octopus detects an HTTP address by its http:// or
// https:// prefix without trimming it, and appends the v2 or v3 paths it uses for discovery to it, so an address
// carrying a query or a fragment swallows those paths, and one with surrounding white space hides the prefix. Any
// other address is treated as a local or SMB path: Octopus stores it only when the server allows feeds with such
// paths, which is off by default, and never accepts credentials with it. The server refuses a missing address and
// one it cannot parse; none of the rest is checked.
type nugetFeedURIValidator struct{}

var _ validator.String = nugetFeedURIValidator{}

func (v nugetFeedURIValidator) Description(_ context.Context) string {
	return "the absolute address of the feed over HTTP, or a local or SMB path the server allows"
}

func (v nugetFeedURIValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v nugetFeedURIValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if strings.TrimSpace(value) == "" {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address must not be empty: Octopus refuses an address that is missing or blank.")
		return
	}

	if value != strings.TrimSpace(value) {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address has surrounding white space: Octopus detects an HTTP address by its http:// or https:// prefix without trimming it, so a padded address is treated as a local or SMB path - refused unless the server allows feeds with those paths, and stored with the white space even when it is. Remove the white space.")
		return
	}

	if !strings.HasPrefix(strings.ToLower(value), "http://") && !strings.HasPrefix(strings.ToLower(value), "https://") {
		if !looksLikeLocalOrSmbPath(value) {
			resp.Diagnostics.AddAttributeError(req.Path,
				"Invalid URL",
				"The feed address must be an absolute URL of the feed, for example \"https://api.nuget.org/v3/index.json\", or a local or SMB path such as \"/srv/nuget\" or \"\\\\server\\share\\nuget\". Octopus refuses one that is not.")
			return
		}
		resp.Diagnostics.AddAttributeWarning(req.Path,
			"The feed address is a local or SMB path",
			"Octopus requests an address that does not start with http:// or https:// as a local or SMB path: the feed is refused unless the server allows feeds with those paths, which is off by default, and Octopus never accepts credentials with such a feed.")
		return
	}

	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address must be an absolute URL of the feed and name the host, for example \"https://api.nuget.org/v3/index.json\". Octopus refuses one that is not.")
		return
	}

	if parsed.RawQuery != "" || parsed.Fragment != "" {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address cannot carry a query or a fragment: Octopus appends the v2 or v3 paths it uses for discovery to the address when it reads the feed, and the result cannot be requested.")
		return
	}

	if parsed.User != nil {
		resp.Diagnostics.AddAttributeWarning(req.Path,
			"The feed address carries credentials",
			"Octopus authenticates with the username and password of the feed, not with credentials in the address, so the address should not carry any.")
	}
}

// looksLikeLocalOrSmbPath reports whether value is one of the shapes .NET parses as an absolute file URI: a
// rooted path, a UNC path, a drive path, or anything with a scheme. The server refuses the rest, "not a uri" and
// "example.org/nuget" among them, as it cannot parse them.
func looksLikeLocalOrSmbPath(value string) bool {
	switch {
	case strings.HasPrefix(value, "/"), strings.HasPrefix(value, "\\\\"):
		return true
	case len(value) >= 3 && isASCIILetter(value[0]) && value[1] == ':' && (value[2] == '/' || value[2] == '\\'):
		return true
	}

	colon := strings.IndexByte(value, ':')
	if colon <= 0 || colon > 32 {
		return false
	}
	scheme := value[:colon]
	if !isASCIILetter(scheme[0]) {
		return false
	}
	for i := 1; i < len(scheme); i++ {
		if c := scheme[i]; !isASCIILetter(c) && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

// nugetFeedSecretDateValidator refuses a credential Octopus reads as a date and stores in another form, so the
// stored credential is not the one configured and the apply ends with an inconsistent result. Its error has no
// path, because Terraform would then print that line of the configuration, and it does not repeat the value,
// because both credentials are sensitive.
type nugetFeedSecretDateValidator struct{}

var _ validator.String = nugetFeedSecretDateValidator{}

func (nugetFeedSecretDateValidator) Description(ctx context.Context) string {
	return octopusDateValidator{}.Description(ctx)
}

func (v nugetFeedSecretDateValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v nugetFeedSecretDateValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if internal.OctopusDate.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddError("The credential looks like a date",
			fmt.Sprintf("Attribute %s %s. Octopus reads such a text as a date while it reads the request and stores it in another form, for example 01/01/2024 00:00:00, so the stored credential is not the one configured.", req.Path, v.Description(ctx)))
	}
}