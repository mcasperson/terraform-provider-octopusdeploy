package schemas

import (
	"context"
	"net"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// ociRegistryFeedURIValidator guards the address of an OCI registry feed.
//
// Measured against 2027.1.1061. The server only checks that the address is an
// absolute URI (`FeedUriAttribute`) and, in
// `OciRegistryFeedDetails.ChangeFeedUri`, that it starts with "oci://" after
// trimming (case-insensitively) and stores the rest verbatim. Everything below
// that is accepted and then either ignored or broken when
// `OciRegistryPackageFeed.FeedUri` builds the request URL:
//
//   - a missing host is stored and then throws `UriFormatException: Invalid URI:
//     The hostname could not be parsed.` on every request,
//   - a query and a fragment are dropped,
//   - credentials in the userinfo are dropped, after being stored in the clear,
//   - a path that does not begin with "v2" ends up *after* the inserted "/v2",
//     which is not where a registry served under a proxy prefix answers,
//   - the scheme of the address is ignored: the request goes to https:// unless
//     the host is the literal "localhost".
type ociRegistryFeedURIValidator struct{}

var _ validator.String = ociRegistryFeedURIValidator{}

func (ociRegistryFeedURIValidator) Description(context.Context) string {
	return "the oci:// address of the registry, naming a host and without a path that does not start with v2, a query, a fragment or credentials"
}

func (v ociRegistryFeedURIValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v ociRegistryFeedURIValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := strings.TrimSpace(req.ConfigValue.ValueString())
	parsed, err := url.Parse(value)
	if err != nil || !parsed.IsAbs() {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid URL",
			"The feed address must be an absolute URL of an OCI registry, for example \"oci://registry.example.org\".")
		return
	}

	// OciRegistryFeedDetails.ChangeFeedUri compares the prefix case-insensitively and refuses anything else.
	if !strings.EqualFold(parsed.Scheme, "oci") {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid URL",
			"The feed address must start with \"oci://\"; Octopus refuses one with another scheme with \"Feed URI must start with oci://\".")
		return
	}

	if parsed.Hostname() == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid URL",
			"The feed address must name the host of the OCI registry. Octopus stores one without a host and then fails every request to it with \"Invalid URI: The hostname could not be parsed.\"")
		return
	}

	if parsed.User != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid URL",
			"The feed address must not carry credentials. Octopus stores them in the clear, where the API and the portal show them to anyone who can read the feed, and then drops them when it builds the request URL, so they do nothing. Set username and password instead.")
		return
	}

	if parsed.RawQuery != "" || parsed.Fragment != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid URL",
			"The feed address cannot carry a query or a fragment: Octopus drops both when it builds the request URL, so the address would name a different registry endpoint than the one written here.")
		return
	}

	// OciRegistryPackageFeed.FeedUri inserts "/v2" in front of the path, not behind it.
	if path := strings.Trim(parsed.Path, "/"); path != "" && !strings.HasPrefix(strings.ToLower(path), "v2") {
		resp.Diagnostics.AddAttributeWarning(req.Path, "The feed address has a path Octopus puts in the wrong place",
			"Octopus requests <host>/v2/"+path+" for this address. A registry served under a proxy prefix answers at <host>/"+path+"/v2, so the feed can never reach it. Point the address at the host, or at a path that already starts with v2.")
	}

	// IsPlainHttp compares the host with the literal "localhost", so a loopback address is requested over HTTPS.
	if host := parsed.Hostname(); host != "localhost" && net.ParseIP(host) != nil && net.ParseIP(host).IsLoopback() {
		resp.Diagnostics.AddAttributeWarning(req.Path, "The feed address cannot reach a registry over plain HTTP",
			"Octopus requests this address over HTTPS, because it uses plain HTTP only for the host \"localhost\". A registry listening without TLS on a loopback address refuses the connection. Write the host as \"localhost\".")
	}
}
