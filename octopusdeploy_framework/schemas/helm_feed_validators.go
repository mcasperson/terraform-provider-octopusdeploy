package schemas

import (
	"context"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// helmFeedURIValidator guards the address of a Helm feed. Octopus trims the address and appends "index.yaml" to it
// when it reads the repository, and authenticates with Basic (a username) or Token (a password) headers, so an
// address naming a YAML file, or carrying a query, a fragment or credentials, breaks the join or the headers, and
// one with another scheme can never be requested at all. The server refuses a missing, relative or unparseable
// address and one ending in a lower-case ".yaml"; none of the rest is checked.
type helmFeedURIValidator struct{}

func (v helmFeedURIValidator) Description(_ context.Context) string {
	return "the absolute address of the root of a Helm repository, without a query, a fragment or credentials"
}

func (v helmFeedURIValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v helmFeedURIValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := strings.TrimSpace(req.ConfigValue.ValueString())
	parsed, err := url.Parse(value)
	if err != nil || !parsed.IsAbs() {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address must be an absolute URL of the root of a Helm repository, for example \"https://charts.example.org/stable\".")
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
			"The feed address must name the host of the Helm repository.")
		return
	}

	if parsed.RawQuery != "" || parsed.Fragment != "" {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address cannot carry a query or a fragment: Octopus appends \"index.yaml\" to it when it reads the repository, and the result cannot be requested.")
		return
	}

	// Octopus trims trailing slashes before it appends the index file name, and refuses a lower-case ".yaml" suffix.
	// Every other spelling of a YAML file is stored and then never works, because the appended path lands under it.
	address := strings.TrimRight(parsed.Path, "/")
	if strings.HasSuffix(strings.ToLower(address), ".yaml") {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address must be the root of the Helm repository, not a YAML file: Octopus appends \"index.yaml\" to it when it reads the repository.")
		return
	}
	if strings.HasSuffix(strings.ToLower(address), ".yml") {
		resp.Diagnostics.AddAttributeWarning(req.Path,
			"The feed address names a YAML file",
			"Octopus stores this address but appends \"index.yaml\" under it when it reads the repository, so the feed can never fetch the index. Point it at the repository root.")
		return
	}

	if parsed.User != nil {
		resp.Diagnostics.AddAttributeWarning(req.Path,
			"The feed address carries credentials",
			"Octopus ignores credentials in the feed address and authenticates with the username and password of the feed, so the address should not carry any.")
	}
}
