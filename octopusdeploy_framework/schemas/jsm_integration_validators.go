package schemas

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The Jira Service Management integration stores its connections without checking them. Measured on a source-built
// server: every base_url round-trips verbatim, including "not a uri", a padded address, one with credentials, a query
// or a fragment, and a username and a token holding white space and control characters store as written. What the
// stored values decide is where Octopus sends the Basic authentication of the connection and which requests it can
// make at all: JsmHttpClientFactory hands the address to new Uri and sends "username:token" to it, so a stored
// address it cannot parse fails the connectivity check and every deployment that uses the connection.

// jsmConnectionBaseUrlValidator checks the address Octopus sends the connection's credentials to and makes every
// request to Jira Service Management for the connection from it.
type jsmConnectionBaseUrlValidator struct{}

var _ validator.String = jsmConnectionBaseUrlValidator{}

func (jsmConnectionBaseUrlValidator) Description(context.Context) string {
	return "must be an http or https URL without a user name, password, query or fragment, or an empty string"
}

func (v jsmConnectionBaseUrlValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v jsmConnectionBaseUrlValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}

	problem := ""
	var parsed *url.URL
	switch {
	case !isVisibleASCII.MatchString(value):
		problem = "it contains white space or a character that is not visible ASCII. Octopus stores the text, and then every request it makes to Jira Service Management for the connection fails with an invalid URI"
	case strings.ContainsAny(value, "?#"):
		problem = "it has a query or a fragment, and Octopus builds the address of its requests from the stored text, so the path of a request becomes part of the query or the fragment is dropped"
	default:
		parsed, problem = parseJsmBaseURL(value)
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Jira Service Management connection base URL",
			fmt.Sprintf("Attribute %s %s: %s. Octopus stores the address without an error, and the connectivity check and every deployment that uses the connection then fails.", req.Path, v.Description(ctx), problem))
		return
	}

	if strings.EqualFold(parsed.Scheme, "http") {
		resp.Diagnostics.AddAttributeWarning(req.Path, "Jira Service Management connection base URL may not work as expected",
			fmt.Sprintf("Attribute %s: Octopus sends the connection's user name and token to this address as Basic authentication, over an unencrypted connection. Whoever can watch that traffic can read them.", req.Path))
	}
}

// parseJsmBaseURL says what is wrong with a Jira Service Management address that has to be an absolute http or https URL.
func parseJsmBaseURL(value string) (*url.URL, string) {
	parsed, err := url.Parse(value)
	switch {
	case err != nil:
		return nil, "it is not a valid URL"
	case !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https"):
		return nil, "it does not start with http:// or https://"
	case parsed.Hostname() == "":
		return nil, "it has no host"
	case parsed.User != nil:
		return nil, "it contains a user name or password, and Octopus authenticates with the username and the token of the connection instead, so the credentials in the address store in plain text and are never used"
	}
	// Go's parser holds a port number .NET refuses, and Octopus hands the text to new Uri.
	if port := parsed.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return nil, "it has a port number outside 1 to 65535, which .NET refuses"
		}
	}
	return parsed, ""
}

// jsmConnectionUsernameValidator checks the user name Octopus authenticates to Jira Service Management with. Octopus
// stores any text and only reports an empty user name when a connectivity check runs, so a blank one stores and then
// Jira Service Management refuses every request the connection makes.
type jsmConnectionUsernameValidator struct{}

var _ validator.String = jsmConnectionUsernameValidator{}

func (jsmConnectionUsernameValidator) Description(context.Context) string {
	return "must be the email address to authenticate with against Jira Service Management, without blank values or control characters"
}

func (v jsmConnectionUsernameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v jsmConnectionUsernameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}

	problem := ""
	switch {
	case strings.TrimSpace(value) == "":
		problem = "it is only white space, and Octopus stores it and sends it as the user name of the Basic authentication header, so Jira Service Management refuses every request the connection makes"
	case strings.ContainsFunc(value, unicode.IsControl):
		problem = "it contains a control character, and Octopus stores it and sends it as part of the Basic authentication header"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Jira Service Management connection user name",
			fmt.Sprintf("Attribute %s %s: %s.", req.Path, v.Description(ctx), problem))
	}
}

// jsmConnectionTokenValidator refuses a token that can never be accepted, such as one that file() read with its line
// break. Octopus stores any text and sends it as the password of the Basic authentication header, so a token that is
// wrong stores and then fails every deployment that uses the connection with an error that does not name the token.
type jsmConnectionTokenValidator struct{}

var _ validator.String = jsmConnectionTokenValidator{}

func (jsmConnectionTokenValidator) Description(context.Context) string {
	return "must not contain white space, control characters or characters outside ASCII"
}

func (v jsmConnectionTokenValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v jsmConnectionTokenValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if strings.IndexFunc(req.ConfigValue.ValueString(), func(r rune) bool { return r <= ' ' || r > '~' }) >= 0 {
		// Without an attribute path, which makes Terraform print the line of the configuration. That can hold the token.
		resp.Diagnostics.AddError("Invalid Jira Service Management connection token",
			fmt.Sprintf("Attribute connections.token %s. Octopus stores the token and sends it as the password of the Basic authentication header to base_url, and Jira Service Management then refuses it. Use trimspace() around file() to remove a line break at the end.", v.Description(ctx)))
	}
}