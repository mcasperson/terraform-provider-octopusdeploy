package schemas

import (
	"context"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// gitHubFeedURIValidator guards the address of a GitHub feed. Octopus trims the address and appends "repos/..." to
// it when it reads packages, and authenticates with Basic (a username) or Token (a password) headers, so an address
// with a query, a fragment or credentials breaks the join or the headers, and one with another scheme can never be
// requested at all. None of that is checked by the server: only an unparseable or relative address is refused.
type gitHubFeedURIValidator struct{}

func (v gitHubFeedURIValidator) Description(_ context.Context) string {
	return "the absolute address of the GitHub API, without a query, a fragment or credentials"
}

func (v gitHubFeedURIValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gitHubFeedURIValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := strings.TrimSpace(req.ConfigValue.ValueString())
	parsed, err := url.Parse(value)
	if err != nil || !parsed.IsAbs() {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address must be an absolute URL of the GitHub API, for example \"https://api.github.com\" or \"https://ghe.example.com/api/v3\".")
		return
	}

	if !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		resp.Diagnostics.AddAttributeWarning(req.Path,
			"The feed address uses a scheme Octopus cannot request",
			"Octopus requests the feed address over HTTP or HTTPS only; a feed with this address can never download a package.")
		return
	}

	if parsed.Host == "" {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address must name the host of the GitHub API.")
		return
	}

	if parsed.RawQuery != "" || parsed.Fragment != "" {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address cannot carry a query or a fragment: Octopus appends \"repos/...\" to it when it reads packages, and the result cannot be requested.")
		return
	}

	if parsed.User != nil {
		resp.Diagnostics.AddAttributeWarning(req.Path,
			"The feed address carries credentials",
			"Octopus ignores credentials in the feed address and authenticates with the username and password of the feed, so the address should not carry any.")
	}
}
