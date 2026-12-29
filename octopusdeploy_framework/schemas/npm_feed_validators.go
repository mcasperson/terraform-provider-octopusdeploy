package schemas

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// npmFeedURIValidator guards the address of an npm feed. Octopus appends the path of each package to the address
// when it downloads one, and appends /-/v1/search when it looks up versions, so an address carrying a query
// swallows that path and one with a fragment loses the search address. An address with another scheme is stored
// and then refused at runtime, and one that is not absolute can never be requested at all. The server refuses a
// missing address; none of the rest is checked.
type npmFeedURIValidator struct{}

func (v npmFeedURIValidator) Description(_ context.Context) string {
	return "the absolute address of the root of an npm registry, without a query, a fragment or credentials"
}

func (v npmFeedURIValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v npmFeedURIValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := strings.TrimSpace(req.ConfigValue.ValueString())
	parsed, err := url.Parse(value)
	if err != nil || !parsed.IsAbs() {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address must be an absolute URL of the root of an npm registry, for example \"https://registry.example.com/npm\". Octopus refuses one that is not.")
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
			"The feed address must name the host of the npm registry.")
		return
	}

	if parsed.RawQuery != "" || parsed.Fragment != "" {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address cannot carry a query or a fragment: Octopus appends the path of a package to it when it downloads one, and appends /-/v1/search when it looks up versions, and the result cannot be requested.")
		return
	}

	if parsed.User != nil {
		resp.Diagnostics.AddAttributeWarning(req.Path,
			"The feed address carries credentials",
			"Octopus authenticates with the username and password of the feed, not with credentials in the address, so the address should not carry any.")
	}
}

// npmFeedSecretDateValidator refuses a credential Octopus reads as a date and stores in another form, so the
// stored credential is not the one configured and the apply ends with an inconsistent result. Its error has no
// path, because Terraform would then print that line of the configuration, and it does not repeat the value,
// because both credentials are sensitive.
type npmFeedSecretDateValidator struct{}

var _ validator.String = npmFeedSecretDateValidator{}

func (npmFeedSecretDateValidator) Description(ctx context.Context) string {
	return octopusDateValidator{}.Description(ctx)
}

func (v npmFeedSecretDateValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v npmFeedSecretDateValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if internal.OctopusDate.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddError("The credential looks like a date",
			fmt.Sprintf("Attribute %s %s. Octopus reads such a text as a date while it reads the request and stores it in another form, for example 01/01/2024 00:00:00, so the stored credential is not the one configured.", req.Path, v.Description(ctx)))
	}
}
