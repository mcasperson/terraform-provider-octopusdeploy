package schemas

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The Octopus ID settings are stored by Octopus almost unchecked. The issuer, the client ID and the client secret are
// written back by ModifyModel without a validation step, and the values that are accepted decide where the sign-in is
// sent and which secret Octopus presents. Octopus ID is the OpenID Connect provider behind octopus.com accounts, so the
// sign-in exchanges the client secret at the token endpoint discovered from <issuer>/.well-known/openid-configuration.
// The validators below refuse what Octopus stores but can never use, and the SecretAddress guard on the section refuses
// to move the stored secret to another issuer's server.

// octopusIDIssuerValidator checks the issuer Octopus reads the sign-in addresses and the signing keys from. Octopus
// fetches <issuer>/.well-known/openid-configuration, adding that path to the stored text, so the text only has to point
// at the document. Octopus ID always uses https://account.octopus.com, but the setting is writable, so a value that is
// not a URL is refused while planning rather than stored and left to break every sign-in.
type octopusIDIssuerValidator struct{}

var _ validator.String = octopusIDIssuerValidator{}

func (octopusIDIssuerValidator) Description(context.Context) string {
	return "must be the URL of Octopus ID, such as https://account.octopus.com, or an empty string"
}

func (v octopusIDIssuerValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v octopusIDIssuerValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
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
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Octopus ID issuer",
			fmt.Sprintf("Attribute %s %s: %s. Octopus stores the text without an error, and then nobody can sign in with Octopus ID: Octopus reads the sign-in addresses and the signing keys from the well-known document below it.", req.Path, v.Description(ctx), problem))
		return
	}

	if strings.EqualFold(parsed.Scheme, "http") {
		resp.Diagnostics.AddAttributeWarning(req.Path, "Octopus ID issuer may not work as expected",
			fmt.Sprintf("Attribute %s: Octopus reads the sign-in addresses and the signing keys from an http address without encryption. Whoever can change that traffic can sign in as any user.", req.Path))
	}
}

// octopusIDClientIDValidator checks the client ID, which Octopus compares with the audience of a token character by
// character and appends to the address of the sign-in page without escaping it.
type octopusIDClientIDValidator struct{}

var _ validator.String = octopusIDClientIDValidator{}

func (octopusIDClientIDValidator) Description(context.Context) string {
	return "must be the client ID of the Octopus ID application, without white space or URL characters, or an empty string"
}

func (v octopusIDClientIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v octopusIDClientIDValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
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
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Octopus ID client ID",
			fmt.Sprintf("Attribute %s %s: %s. Octopus stores the value and every sign-in then fails, or is sent somewhere it was not meant to go.", req.Path, v.Description(ctx), problem))
	}
}

// octopusIDClientSecretValidator refuses a secret with the line break that file() reads, or with any other white space,
// control character or character outside ASCII. Octopus sends the secret to the Octopus ID token endpoint to exchange a
// token, and converts it for Auth0 on the way, stripping every character Auth0 does not allow and padding the result,
// so a secret that holds one is silently changed before it is presented and the sign-in then fails or presents a secret
// that is not the one configured.
type octopusIDClientSecretValidator struct{}

var _ validator.String = octopusIDClientSecretValidator{}

func (octopusIDClientSecretValidator) Description(context.Context) string {
	return "must not contain white space, control characters or characters outside ASCII"
}

func (v octopusIDClientSecretValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v octopusIDClientSecretValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if value := req.ConfigValue.ValueString(); value != "" && !isVisibleASCII.MatchString(value) {
		// Without an attribute path, which makes Terraform print the line of the configuration.
		resp.Diagnostics.AddError("Invalid Octopus ID client secret",
			fmt.Sprintf("Attribute %s %s. Octopus stores such a secret and converts it for Auth0 before sending it, which strips the characters it does not allow, so the secret presented is not the one configured and the sign-in fails. Use trimspace() around file() to remove a line break at the end.", req.Path, v.Description(ctx)))
	}
}

// sameOctopusIDServer says whether two issuers send the client secret to the same place. Octopus ID patches the issuer
// it reads at run time: a host on octopus.com that does not already start with "auth." gets an "auth." prefix, so
// https://account.octopus.com and https://auth.account.octopus.com reach the same server and present the secret to the
// same token endpoint. Only the origin is compared after that patch, mirroring
// OctopusIDConfigurationStore.PatchIssuerForAuth0Migration; a different host is another server.
func sameOctopusIDServer(a string, b string) bool {
	return octopusIDIssuerOrigin(a) == octopusIDIssuerOrigin(b)
}

// octopusIDIssuerOrigin answers the scheme, host and port a value resolves to, with the Octopus ID "auth." patch
// applied to octopus.com hosts. A value that is not a URL is compared as written.
func octopusIDIssuerOrigin(value string) string {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return value
	}
	scheme, host, port := strings.ToLower(parsed.Scheme), strings.ToLower(parsed.Hostname()), parsed.Port()
	if port == "" {
		port = map[string]string{"https": "443", "http": "80"}[scheme]
	}
	if (host == "octopus.com" || strings.HasSuffix(host, ".octopus.com")) && !strings.HasPrefix(host, "auth.") {
		host = "auth." + host
	}
	return scheme + "://" + host + ":" + port
}

// reviewOctopusIDSettings warns about settings that are valid one by one and do something else together.
func reviewOctopusIDSettings(settings ConfigurationSettings) []ConfigurationWarning {
	var warnings []ConfigurationWarning
	warn := func(summary string, detail string) {
		warnings = append(warnings, ConfigurationWarning{Summary: summary, Detail: detail})
	}

	enabled, _ := settings.Bool("is_enabled")
	if !enabled {
		return warnings
	}

	if issuer, known := settings.String("issuer"); known && strings.TrimSpace(issuer) == "" {
		warn("Nobody can sign in with Octopus ID",
			"is_enabled is on, but Octopus has no issuer, and it reads the sign-in addresses and the signing keys from <issuer>/.well-known/openid-configuration, so a sign-in cannot succeed. Ignore this when another resource sets it in the same apply.")
	}
	if clientID, known := settings.String("client_id"); known && strings.TrimSpace(clientID) == "" {
		warn("Nobody can sign in with Octopus ID",
			"is_enabled is on, but Octopus has no client ID, and it compares the audience of a token with it character by character, so no sign-in can succeed. Ignore this when another resource sets it in the same apply.")
	}
	return warnings
}
