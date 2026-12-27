package schemas

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The generic OpenID Connect settings are stored by Octopus almost unchecked: the issuer, the client ID, the resource
// and the display name are only validated by the model when a write names them, and the values that are accepted
// decide where the sign-in is sent and which tokens are trusted. The validators below refuse what Octopus refuses
// with a 500, what it stores but can never use, and what would inject parameters into the address of the sign-in
// page, which Octopus builds by appending the client ID and the resource without escaping them.

// genericOIDCIssuerValidator checks the issuer Octopus reads the sign-in addresses and the signing keys from. Octopus
// fetches <issuer>/.well-known/openid-configuration, adding that path to the stored text, and compares the issuer of
// a token with the one the document names, so the text itself only has to point at the document.
type genericOIDCIssuerValidator struct{}

var _ validator.String = genericOIDCIssuerValidator{}

func (genericOIDCIssuerValidator) Description(context.Context) string {
	return "must be the URL of the identity provider, such as https://sso.example.com, or an empty string"
}

func (v genericOIDCIssuerValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v genericOIDCIssuerValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}

	problem := ""
	var parsed *url.URL
	switch {
	case !isVisibleASCII.MatchString(value):
		problem = "it contains white space or a character that is not visible ASCII"
	case strings.ContainsAny(value, "?#"):
		problem = "it has a query or a fragment, and Octopus adds /.well-known/openid-configuration to the end of it"
	case strings.Contains(strings.ToLower(value), "/.well-known"):
		problem = "it contains /.well-known, which Octopus adds itself"
	default:
		parsed, problem = parseWebURL(value)
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid OpenID Connect issuer",
			fmt.Sprintf("Attribute %s %s: %s. Octopus stores the text without an error, and then nobody can sign in: Octopus reads the sign-in addresses and the signing keys from the well-known document below it.", req.Path, v.Description(ctx), problem))
		return
	}

	if strings.EqualFold(parsed.Scheme, "http") {
		resp.Diagnostics.AddAttributeWarning(req.Path, "OpenID Connect issuer may not work as expected",
			fmt.Sprintf("Attribute %s: Octopus reads the sign-in addresses and the signing keys from an http address without encryption. Whoever can change that traffic can sign in as any user.", req.Path))
	}
}

// genericOIDCClientIDValidator checks the client ID, which Octopus compares with the audience of a token character by
// character and appends to the address of the sign-in page without escaping it.
type genericOIDCClientIDValidator struct{}

var _ validator.String = genericOIDCClientIDValidator{}

func (genericOIDCClientIDValidator) Description(context.Context) string {
	return "must be the client ID of the application at the identity provider, without white space or URL characters, or an empty string"
}

func (v genericOIDCClientIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v genericOIDCClientIDValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}

	problem := ""
	switch {
	case !isVisibleASCII.MatchString(value):
		problem = "it contains white space or a character that is not visible ASCII"
	case strings.ContainsAny(value, "&#"):
		problem = "it contains & or #, and Octopus adds the client ID to the address of the sign-in page as it is: & adds parameters of its own, which can name another address to send people to after they sign in, and # drops the rest of that address"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid OpenID Connect client ID",
			fmt.Sprintf("Attribute %s %s: %s. Octopus stores the value and every sign-in then fails, or is sent somewhere it was not meant to go.", req.Path, v.Description(ctx), problem))
	}
}

// genericOIDCClientSecretValidator refuses a secret with the line break that file() reads. Octopus sends it to the
// identity provider to exchange a token, and uses it as the key of an HMAC-signed token, so a white space stops every
// sign-in.
type genericOIDCClientSecretValidator struct{}

var _ validator.String = genericOIDCClientSecretValidator{}

func (genericOIDCClientSecretValidator) Description(context.Context) string {
	return "must not contain white space, control characters or characters outside ASCII"
}

func (v genericOIDCClientSecretValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v genericOIDCClientSecretValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if value := req.ConfigValue.ValueString(); value != "" && !isVisibleASCII.MatchString(value) {
		// Without an attribute path, which makes Terraform print the line of the configuration.
		resp.Diagnostics.AddError("Invalid OpenID Connect client secret",
			fmt.Sprintf("Attribute %s %s. Octopus stores such a secret and sends it to the identity provider, so every sign-in then fails. Use trimspace() around file() to remove a line break at the end.", req.Path, v.Description(ctx)))
	}
}

// genericOIDCDisplayNameValidator checks the name shown on the login page. Octopus refuses a write with any other
// character, with a 500 rather than a message a client can act on.
type genericOIDCDisplayNameValidator struct{}

var _ validator.String = genericOIDCDisplayNameValidator{}

func (genericOIDCDisplayNameValidator) Description(context.Context) string {
	return "must contain only letters, numbers, hyphens and spaces, or be an empty string"
}

func (v genericOIDCDisplayNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v genericOIDCDisplayNameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' {
			continue
		}
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid OpenID Connect display name",
			fmt.Sprintf("Attribute %s %s, but it contains %q. Octopus refuses a write with any other character, and the login page keeps the name it holds, which is %q while no name is set.", req.Path, v.Description(ctx), string(r), "OpenID Connect"))
		return
	}
}

// genericOIDCResourceValidator checks the RFC 8707 resource parameter. Octopus only checks that it is a well-formed
// absolute URI, and then appends it to the address of the sign-in page without escaping it, so a value with an & adds
// parameters of its own and one with a # drops the rest of the page.
type genericOIDCResourceValidator struct{}

var _ validator.String = genericOIDCResourceValidator{}

func (genericOIDCResourceValidator) Description(context.Context) string {
	return "must be an http or https URL without a user name, password, & or #, or an empty string"
}

func (v genericOIDCResourceValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v genericOIDCResourceValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}

	problem := ""
	if !isVisibleASCII.MatchString(value) {
		problem = "it contains white space or a character that is not visible ASCII"
	} else if _, webProblem := parseWebURL(value); webProblem != "" {
		problem = webProblem
	} else if strings.ContainsAny(value, "&#") {
		problem = "it contains & or #, and Octopus adds it to the address of the sign-in page as it is: & adds parameters of its own and # drops the rest of that address"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid OpenID Connect resource",
			fmt.Sprintf("Attribute %s %s: %s. Octopus refuses a value that is not a well-formed absolute URI, and stores one that it accepts without escaping it.", req.Path, v.Description(ctx), problem))
	}
}

// oidcRoleClaimTypeValidator checks the name of the claim that holds the groups. Octopus looks it up exactly, so a
// claim name with white space around it never matches and users silently lose the teams that come from their groups.
type oidcRoleClaimTypeValidator struct{}

var _ validator.String = oidcRoleClaimTypeValidator{}

func (oidcRoleClaimTypeValidator) Description(context.Context) string {
	return "must be the exact name of a claim, without white space around it, or an empty string"
}

func (v oidcRoleClaimTypeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v oidcRoleClaimTypeValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}
	if !isVisibleASCII.MatchString(strings.ReplaceAll(value, " ", "_")) || strings.TrimSpace(value) != value {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid role claim type",
			fmt.Sprintf("Attribute %s %s. Octopus looks the claim up exactly, so no token ever holds a group for this name, and users lose the teams that they are in through a group when they next sign in.", req.Path, v.Description(ctx)))
	}
}

// oidcUsernameClaimTypeValidator checks the name of the claim a new user's username comes from. Octopus replaces an
// empty one with its default, so an empty string cannot be stored: the apply would end with a value that differs from
// the configuration.
type oidcUsernameClaimTypeValidator struct{}

var _ validator.String = oidcUsernameClaimTypeValidator{}

func (oidcUsernameClaimTypeValidator) Description(context.Context) string {
	return "must be the exact name of a claim, without white space around it; leave it out for the default"
}

func (v oidcUsernameClaimTypeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v oidcUsernameClaimTypeValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case value == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid username claim type",
			fmt.Sprintf("Attribute %s cannot be an empty string: Octopus replaces it with %q, so the apply ends with a value that differs from the configuration. Leave the attribute out to keep the value Octopus holds.", req.Path, "preferred_username"))
	case !isVisibleASCII.MatchString(strings.ReplaceAll(value, " ", "_")) || strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid username claim type",
			fmt.Sprintf("Attribute %s %s. Octopus looks the claim up exactly, so a new user cannot be given a username and the sign-in fails.", req.Path, v.Description(ctx)))
	}
}

// genericOIDCScopeValidator checks one scope. Octopus joins the scopes with a space and URL-encodes the result, so an
// element with a space inside becomes several scopes and one that is blank is dropped: the list that comes back differs
// from the configuration and the apply ends with an inconsistent result. Octopus refuses a character outside the set
// below with a 500.
type genericOIDCScopeValidator struct{}

var _ validator.String = genericOIDCScopeValidator{}

func (genericOIDCScopeValidator) Description(context.Context) string {
	return "must contain only letters, numbers and the characters !#$%&'()*+,-./:;<=>?@[]^`{|}~, without white space"
}

func (v genericOIDCScopeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v genericOIDCScopeValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case value == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid OpenID Connect scope",
			fmt.Sprintf("Attribute %s must not have an empty element: Octopus drops blank entries from the list when it saves it, so the settings end with fewer scopes than the configuration names.", req.Path))
	case strings.Contains(value, " "):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid OpenID Connect scope",
			fmt.Sprintf("Attribute %s must not contain white space: Octopus joins the scopes with a space, so this element becomes several scopes and the settings end with a different list than the configuration names.", req.Path))
	case !hasOIDCScopeCharacters(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid OpenID Connect scope",
			fmt.Sprintf("Attribute %s %s. Octopus refuses a write with any other character.", req.Path, v.Description(ctx)))
	}
}

// hasOIDCScopeCharacters says whether every character of a scope is one Octopus accepts, per RFC 6749 section 3.3:
// everything except the space, the double quote and the delete character, in ASCII only.
func hasOIDCScopeCharacters(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if !(r == 0x21 || (r >= 0x23 && r <= 0x5B) || (r >= 0x5D && r <= 0x7E)) {
			return false
		}
	}
	return true
}

// sameOIDCServerOrigin says whether two issuers send the client secret to the same place. The generic OpenID Connect
// provider can point at any identity provider, so only the origin is compared: a different path on the same host is
// the same server, and any other host is not.
func sameOIDCServerOrigin(a string, b string) bool {
	origin := func(value string) string {
		parsed, err := url.Parse(strings.TrimSpace(value))
		if err != nil {
			return value
		}
		scheme, host, port := strings.ToLower(parsed.Scheme), strings.ToLower(parsed.Hostname()), parsed.Port()
		if port == "" {
			port = map[string]string{"https": "443", "http": "80"}[scheme]
		}
		return scheme + "://" + host + ":" + port
	}
	return origin(a) == origin(b)
}

// reviewGenericOIDCSettings warns about settings that are valid one by one and do something else together.
func reviewGenericOIDCSettings(settings ConfigurationSettings) []ConfigurationWarning {
	var warnings []ConfigurationWarning
	warn := func(summary string, detail string) {
		warnings = append(warnings, ConfigurationWarning{Summary: summary, Detail: detail})
	}

	enabled, _ := settings.Bool("is_enabled")
	if !enabled {
		return warnings
	}

	if issuer, known := settings.String("issuer"); known && strings.TrimSpace(issuer) == "" {
		warn("Nobody can sign in with OpenID Connect",
			"is_enabled is on, but Octopus has no issuer, and it reads the sign-in addresses and the signing keys from <issuer>/.well-known/openid-configuration, so a sign-in cannot succeed. Ignore this when another resource sets it in the same apply.")
	}
	if clientID, known := settings.String("client_id"); known && strings.TrimSpace(clientID) == "" {
		warn("Nobody can sign in with OpenID Connect",
			"is_enabled is on, but Octopus has no client ID, and it compares the audience of a token with it character by character, so no sign-in can succeed. Ignore this when another resource sets it in the same apply.")
	}

	if verified, known := settings.Bool("require_email_verified_claim"); known && !verified && !settings.Named["require_email_verified_claim"] {
		warn("Octopus trusts email addresses that nobody verified",
			"require_email_verified_claim is off in Octopus, and the configuration does not mention it. A sign-in with an email address but no email_verified claim then matches the Octopus user with that email address, and names a new user after it, so somebody who can get the identity provider to issue a token with the email address of another person can sign in as them. Upgrading Octopus turns this on for a server that already used this provider. Set it to true, or to false if you want this.")
	}
	return warnings
}