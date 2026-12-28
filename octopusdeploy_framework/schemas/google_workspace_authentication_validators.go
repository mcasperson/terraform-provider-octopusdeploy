package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The Google Workspace settings share their whole runtime with the generic OpenID Connect provider - the same discovery
// of <issuer>/.well-known/openid-configuration, the same sign-in address with the client ID appended without escaping,
// and the same token exchange that sends the stored client secret to the token endpoint the issuer's document names -
// so the generic OpenID Connect validators check the issuer, the client ID and the client secret. The hosted domain is
// Google's own: Octopus appends it to the sign-in address unescaped as the hd parameter, and requires the token's hd
// claim to equal it exactly.

// googleWorkspaceHostedDomainValidator checks the Google Workspace domain Octopus trusts. Octopus adds it to the
// address of the sign-in page without escaping it as the `hd` parameter, so an `&` adds parameters of its own to the
// sign-in request and a `#` drops the rest of that address. It also compares the `hd` claim of the token with the
// stored text case-sensitively, and Google reports the domain of a user in lower case, so a value with an upper-case
// letter never matches and no sign-in succeeds.
type googleWorkspaceHostedDomainValidator struct{}

var _ validator.String = googleWorkspaceHostedDomainValidator{}

func (googleWorkspaceHostedDomainValidator) Description(context.Context) string {
	return "must be a domain name in lower case, such as example.com, or an empty string"
}

func (v googleWorkspaceHostedDomainValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v googleWorkspaceHostedDomainValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}

	if value != strings.ToLower(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Google Workspace hosted domain",
			fmt.Sprintf("Attribute %s %s: it has an upper-case letter. Google reports the domain of a user in the token in lower case, and Octopus compares the two case-sensitively, so no sign-in would ever succeed. Use %s.",
				req.Path, v.Description(ctx), strings.ToLower(value)))
		return
	}

	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.' {
			continue
		}
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Google Workspace hosted domain",
			fmt.Sprintf("Attribute %s %s: it contains %q, which is not part of a domain name. Octopus adds it to the address of the sign-in page as it is: & adds parameters of its own, which can name another address to send people to after they sign in, # drops the rest of that address, and white space or any other character breaks the sign-in. Use trimspace() around the value if it comes from a file.",
				req.Path, v.Description(ctx), string(r)))
		return
	}
}

// reviewGoogleWorkspaceSettings warns about settings that are valid one by one and do something else together.
func reviewGoogleWorkspaceSettings(settings ConfigurationSettings) []ConfigurationWarning {
	var warnings []ConfigurationWarning
	warn := func(summary string, detail string) {
		warnings = append(warnings, ConfigurationWarning{Summary: summary, Detail: detail})
	}

	enabled, _ := settings.Bool("is_enabled")
	if !enabled {
		return warnings
	}

	// Octopus only offers the sign-in when all three are set: GoogleAppsAuthenticationProvider.ReasonsWhyConfigIsIncomplete
	// names each one that is missing, and IsEnabled is false while any of them is.
	for _, name := range []string{"issuer", "client_id", "hosted_domain"} {
		if text, known := settings.String(name); known && strings.TrimSpace(text) == "" {
			warn("Nobody can sign in with Google Workspace",
				fmt.Sprintf("is_enabled is on, but Octopus has no %s, and does not offer the sign-in without it. Ignore this when another resource sets it in the same apply.", name))
		}
	}

	if verified, known := settings.Bool("require_email_verified_claim"); known && !verified && !settings.Named["require_email_verified_claim"] {
		warn("Octopus trusts email addresses that nobody verified",
			"require_email_verified_claim is off in Octopus, and the configuration does not mention it. A sign-in with an email address but no email_verified claim then matches the Octopus user with that email address, and names a new user after it, so somebody who can get the identity provider to issue a token with the email address of another person can sign in as them. Upgrading Octopus turns this on for a server that already used this provider. Set it to true, or to false if you want this.")
	}
	return warnings
}
