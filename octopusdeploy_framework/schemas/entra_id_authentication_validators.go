package schemas

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var guidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// The hosts of Microsoft Entra ID. The first group serves the same tenants under several names.
var entraIDPublicHosts = []string{"login.microsoftonline.com", "login.microsoft.com", "login.windows.net", "sts.windows.net"}
var entraIDOtherCloudHosts = []string{"login.microsoftonline.us", "login.partner.microsoftonline.cn", "login.chinacloudapi.cn"}

// entraIDIssuerValidator checks the issuer of the Microsoft Entra ID settings. Octopus stores any text. It hides the login
// button when .NET does not see a well-formed URI, and otherwise adds /.well-known/openid-configuration to the text.
type entraIDIssuerValidator struct{}

var _ validator.String = entraIDIssuerValidator{}

func (entraIDIssuerValidator) Description(context.Context) string {
	return "must be the URL of a Microsoft Entra ID tenant, such as https://login.microsoftonline.com/<tenant ID>, or an empty string"
}

func (v entraIDIssuerValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v entraIDIssuerValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}

	parsed, problem := parseEntraIDIssuer(value)
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Microsoft Entra ID issuer",
			fmt.Sprintf("Attribute %s %s: %s. Octopus stores such a value without an error, and then nobody can sign in with Entra ID.", req.Path, v.Description(ctx), problem))
		return
	}

	warn := func(detail string) {
		resp.Diagnostics.AddAttributeWarning(req.Path, "Microsoft Entra ID issuer may not work as expected", fmt.Sprintf("Attribute %s: %s", req.Path, detail))
	}
	if strings.EqualFold(parsed.Scheme, "http") {
		warn("Octopus reads the signing keys from an http address without encryption. Whoever can change that traffic can sign in as any user.")
	}
	host := strings.ToLower(parsed.Hostname())
	if !slices.Contains(entraIDPublicHosts, host) && !slices.Contains(entraIDOtherCloudHosts, host) {
		return
	}
	switch tenant, _, _ := strings.Cut(strings.TrimPrefix(parsed.Path, "/"), "/"); strings.ToLower(tenant) {
	case "", "v2.0":
		warn("it names no tenant. Use https://" + host + "/<tenant ID>.")
	case "common", "organizations":
		warn(fmt.Sprintf("%q stands for many tenants. Octopus compares the issuer of a token with one fixed text, so it refuses every sign-in. Use the ID of your tenant.", tenant))
	case "consumers":
		warn("\"consumers\" stands for every personal Microsoft account, so anybody can sign in, and gets a user while allow_auto_user_creation is on. Use the ID of your tenant.")
	}
}

// parseEntraIDIssuer refuses what .NET does not see as a well-formed URI, and what cannot be followed by the path that
// Octopus adds.
func parseEntraIDIssuer(value string) (*url.URL, string) {
	if guidPattern.MatchString(value) {
		return nil, "it is only an ID. Use https://login.microsoftonline.com/" + value
	}
	if !isVisibleASCII.MatchString(value) {
		return nil, "it contains white space or a character that is not visible ASCII"
	}
	if strings.ContainsAny(value, "?#") {
		return nil, "it has a query or a fragment, and Octopus adds /.well-known/openid-configuration to the end of it"
	}
	if strings.Contains(strings.ToLower(value), "/.well-known") {
		return nil, "it contains /.well-known, which Octopus adds itself"
	}
	parsed, problem := parseAzureDevOpsURL(value)
	if problem != "" {
		return nil, problem
	}
	if _, path, _ := strings.Cut(value, parsed.Host); strings.ContainsAny(path, "\"<>[]^`{|}") {
		return nil, "it contains a character that must be escaped in a URL"
	}
	return parsed, ""
}

// sameEntraIDServer says whether two issuers send the client secret to the same place.
func sameEntraIDServer(a string, b string) bool {
	origin := func(value string) string {
		parsed, err := url.Parse(strings.TrimSpace(value))
		if err != nil {
			return value
		}
		scheme, host, port := strings.ToLower(parsed.Scheme), strings.ToLower(parsed.Hostname()), parsed.Port()
		if port == "" {
			port = map[string]string{"https": "443", "http": "80"}[scheme]
		}
		if scheme == "https" && port == "443" && slices.Contains(entraIDPublicHosts, host) {
			host = entraIDPublicHosts[0]
		}
		return scheme + "://" + host + ":" + port
	}
	return origin(a) == origin(b)
}

// entraIDClientIDValidator checks the client ID. Octopus adds it to the address of the sign-in page without escaping it, and
// compares it with the audience of a token character by character.
type entraIDClientIDValidator struct{}

var _ validator.String = entraIDClientIDValidator{}

var urlUnreserved = regexp.MustCompile(`\A[A-Za-z0-9._~-]*\z`)

func (entraIDClientIDValidator) Description(context.Context) string {
	return "must be the application (client) ID of the app registration, which is a GUID, or an empty string"
}

func (v entraIDClientIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v entraIDClientIDValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	switch {
	case value == "":
	case !urlUnreserved.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Microsoft Entra ID client ID",
			fmt.Sprintf("Attribute %s %s: it contains white space or a character that changes the address of the sign-in page. Octopus adds it to that address as it is.", req.Path, v.Description(ctx)))
	case !guidPattern.MatchString(value):
		resp.Diagnostics.AddAttributeWarning(req.Path, "Microsoft Entra ID client ID is not a GUID",
			fmt.Sprintf("Attribute %s %s. Octopus refuses a token that is not issued for exactly this ID.", req.Path, v.Description(ctx)))
	case value != strings.ToLower(value):
		resp.Diagnostics.AddAttributeWarning(req.Path, "Microsoft Entra ID client ID has upper case letters",
			fmt.Sprintf("Attribute %s: Octopus compares the client ID with the one in the token case-sensitively, and Entra ID writes it in lower case. Use %s.", req.Path, strings.ToLower(value)))
	}
}

// roleClaimTypeValidator checks the name of the claim that holds the groups. Octopus looks it up case-sensitively, and a user
// without groups loses the teams that come from them at the next sign-in.
type roleClaimTypeValidator struct{}

var _ validator.String = roleClaimTypeValidator{}

func (roleClaimTypeValidator) Description(context.Context) string {
	return "must be the exact name of a claim, without white space around it, or an empty string"
}

func (v roleClaimTypeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v roleClaimTypeValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}
	if !isVisibleASCII.MatchString(strings.ReplaceAll(value, " ", "_")) || strings.TrimSpace(value) != value {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid role claim type",
			fmt.Sprintf("Attribute %s %s. No claim has this name, so users would lose the teams that they are in through a group.", req.Path, v.Description(ctx)))
		return
	}
	for _, usual := range []string{"groups", "roles"} {
		if value != usual && strings.EqualFold(value, usual) {
			resp.Diagnostics.AddAttributeWarning(req.Path, "Role claim type may not match",
				fmt.Sprintf("Attribute %s: Octopus looks for the claim case-sensitively, and Entra ID calls it %q. Users lose the teams that they are in through a group when it is not found.", req.Path, usual))
		}
	}
}

// reviewEntraIDSettings warns about settings that are valid one by one and do something else together.
func reviewEntraIDSettings(settings ConfigurationSettings) []ConfigurationWarning {
	var warnings []ConfigurationWarning
	warn := func(summary string, detail string) {
		warnings = append(warnings, ConfigurationWarning{Summary: summary, Detail: detail})
	}

	enabled, known := settings.Bool("is_enabled")
	if scim, _ := settings.Bool("scim_enabled"); known && !enabled && scim {
		warn("SCIM stays on while sign-in with Microsoft Entra ID is off",
			"is_enabled only turns off the sign-in. While scim_enabled is on, Entra ID, or whoever has its API key, can still create and change users and groups. Set scim_enabled to false to stop that.")
	}
	if !enabled {
		return warnings
	}

	for _, name := range []string{"issuer", "client_id"} {
		if text, known := settings.String(name); known && strings.TrimSpace(text) == "" {
			warn("Nobody can sign in with Microsoft Entra ID",
				fmt.Sprintf("is_enabled is on, but Octopus has no %s, and does not offer the sign-in without it. Ignore this when another resource sets it in the same apply.", name))
		}
	}
	if verified, known := settings.Bool("require_email_domain_verified_claim"); known && !verified && !settings.Named["require_email_domain_verified_claim"] {
		warn("Octopus trusts email addresses that Microsoft Entra ID has not verified",
			"require_email_domain_verified_claim is off in Octopus, and the configuration does not mention it. A sign-in without an xms_edov claim is then matched to the user with the same email address, so somebody who can set the email address of an account can sign in as that user. Upgrading Octopus turns it off for a server that already used Entra ID. Set it to true, or to false if you want this.")
	}

	role, _ := settings.String("role_claim_type")
	issuer, _ := settings.String("issuer")
	if parsed, problem := parseEntraIDIssuer(issuer); problem == "" && strings.EqualFold(role, "groups") {
		reason := ""
		switch {
		case strings.HasSuffix(parsed.Path, "/"):
			reason = "the issuer ends with a slash. Remove it"
		case strings.EqualFold(parsed.Path[strings.LastIndex(parsed.Path, "/")+1:], "v2.0"):
			reason = "the issuer ends with /v2.0. Use the one without it, which ends with the tenant ID"
		case slices.Contains(entraIDOtherCloudHosts, strings.ToLower(parsed.Hostname())):
			reason = "Octopus only asks the public cloud of Microsoft. Use app roles, or let Entra ID only send the groups that are assigned to the application"
		}
		if reason != "" {
			warn("Users in many groups will lose their teams",
				"Entra ID leaves the groups out of the token of a user who is in more than about 200. Octopus then asks Microsoft Graph, and takes the tenant from the last part of the issuer. That fails, because "+reason+". The user still signs in, but without the teams that come from a group.")
		}
	}
	return warnings
}

// entraIDClientSecretValidator refuses a secret with the line break that file() reads. Octopus sends it to Entra ID like that.
type entraIDClientSecretValidator struct{}

var _ validator.String = entraIDClientSecretValidator{}

func (entraIDClientSecretValidator) Description(context.Context) string {
	return "must not contain white space, control characters or characters outside ASCII"
}

func (v entraIDClientSecretValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v entraIDClientSecretValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if value := req.ConfigValue.ValueString(); value != "" && !isVisibleASCII.MatchString(value) {
		// Without an attribute path, which makes Terraform print the line of the configuration.
		resp.Diagnostics.AddError("Invalid Microsoft Entra ID client secret",
			fmt.Sprintf("Attribute %s %s. Octopus stores such a secret, and every sign-in then fails. Use trimspace() around file() to remove a line break at the end.", req.Path, v.Description(ctx)))
	}
}
