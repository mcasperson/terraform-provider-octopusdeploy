package schemas

import (
	"strings"
)

// reviewOktaSettings warns about settings that are valid one by one and do something else together. The Okta
// section shares its sign-in code with the generic OpenID Connect one, so the warnings match the generic ones,
// with the provider named: OktaAuthenticationProvider.ReasonsWhyConfigIsIncomplete reports the configuration
// incomplete - and IsEnabled then stays false, so the sign-in is not offered at all - while the issuer is missing
// or not an absolute URI, or the client ID is missing.
func reviewOktaSettings(settings ConfigurationSettings) []ConfigurationWarning {
	var warnings []ConfigurationWarning
	warn := func(summary string, detail string) {
		warnings = append(warnings, ConfigurationWarning{Summary: summary, Detail: detail})
	}

	enabled, _ := settings.Bool("is_enabled")
	if !enabled {
		return warnings
	}

	if issuer, known := settings.String("issuer"); known && strings.TrimSpace(issuer) == "" {
		warn("Nobody can sign in with Okta",
			"is_enabled is on, but Octopus has no issuer, and it reads the sign-in addresses and the signing keys from <issuer>/.well-known/openid-configuration, so a sign-in cannot succeed and Octopus does not offer the sign-in at all. Ignore this when another resource sets it in the same apply.")
	}
	if clientID, known := settings.String("client_id"); known && strings.TrimSpace(clientID) == "" {
		warn("Nobody can sign in with Okta",
			"is_enabled is on, but Octopus has no client ID, and it compares the audience of a token with it character by character, so no sign-in can succeed and Octopus does not offer the sign-in at all. Ignore this when another resource sets it in the same apply.")
	}

	if verified, known := settings.Bool("require_email_verified_claim"); known && !verified && !settings.Named["require_email_verified_claim"] {
		warn("Octopus trusts email addresses that nobody verified",
			"require_email_verified_claim is off in Octopus, and the configuration does not mention it. A sign-in with an email address but no email_verified claim then matches the Octopus user with that email address, and names a new user after it, so somebody who can get the identity provider to issue a token with the email address of another person can sign in as them. Upgrading Octopus turns this on for a server that already used this provider. Set it to true, or to false if you want this.")
	}
	return warnings
}