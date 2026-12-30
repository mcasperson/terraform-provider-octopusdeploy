package schemas

import (
	"context"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// pyPiFeedURIValidator guards the address of a PyPI feed. Octopus trims the address and requests the
// simple index under it, so an address carrying a query or a fragment swallows that request, and one
// that is not absolute can never be requested at all. The server refuses a missing or no-host address;
// none of the rest is checked. A non-http(s) scheme and credentials in the address are warned about,
// as with the other feeds.
type pyPiFeedURIValidator struct{}

func (v pyPiFeedURIValidator) Description(_ context.Context) string {
	return "the absolute address of the root of a PyPI index, without a query, a fragment or credentials"
}

func (v pyPiFeedURIValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v pyPiFeedURIValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := strings.TrimSpace(req.ConfigValue.ValueString())
	parsed, err := url.Parse(value)
	if err != nil || !parsed.IsAbs() {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address must be an absolute URL of the root of a PyPI index, for example \"https://pypi.example.org/simple\". Octopus refuses one that is not.")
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
			"The feed address must name the host of the PyPI index.")
		return
	}

	if parsed.RawQuery != "" || parsed.Fragment != "" {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address cannot carry a query or a fragment: Octopus requests the simple index under the address, and the result cannot be requested.")
		return
	}

	if parsed.User != nil {
		resp.Diagnostics.AddAttributeWarning(req.Path,
			"The feed address carries credentials",
			"Octopus authenticates with the username and password of the feed, not with credentials in the address, so the address should not carry any.")
	}
}
