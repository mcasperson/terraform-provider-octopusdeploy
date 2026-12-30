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

// The ServiceNow integration stores its connections without checking them. Measured on the local server
// (2027.0.13669): a base_url of "not-a-url", one holding credentials, and padded names and addresses all
// round-trip verbatim, as do duplicate connection names, an empty name, a connection with no credentials
// at all, and secrets holding white space. What the stored values decide is where Octopus sends the
// OAuth client secret and the user password, and which requests it can make at all: a stored address it
// cannot parse fails every deployment that uses the connection.

// servicenowConnectionBaseUrlValidator checks the address Octopus sends the connection's OAuth client
// secret and user password to and makes every request to ServiceNow for the connection from it.
type servicenowConnectionBaseUrlValidator struct{}

var _ validator.String = servicenowConnectionBaseUrlValidator{}

func (servicenowConnectionBaseUrlValidator) Description(context.Context) string {
	return "must be an http or https URL without a user name, password, query or fragment, or an empty string"
}

func (v servicenowConnectionBaseUrlValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v servicenowConnectionBaseUrlValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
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
		problem = "it contains white space or a character that is not visible ASCII. Octopus stores the text, and then every request it makes to ServiceNow for the connection fails with an invalid URI"
	case strings.ContainsAny(value, "?#"):
		problem = "it has a query or a fragment, and Octopus builds the address of its requests from the stored text, so the path of a request becomes part of the query or the fragment is dropped"
	default:
		parsed, problem = parseServicenowBaseURL(value)
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid ServiceNow connection base URL",
			fmt.Sprintf("Attribute %s %s: %s. Octopus stores the address without an error, and every deployment that uses the connection then fails.", req.Path, v.Description(ctx), problem))
		return
	}

	if strings.EqualFold(parsed.Scheme, "http") {
		resp.Diagnostics.AddAttributeWarning(req.Path, "ServiceNow connection base URL may not work as expected",
			fmt.Sprintf("Attribute %s: Octopus sends the connection's OAuth client secret and user password to this address over an unencrypted connection. Whoever can watch that traffic can read them.", req.Path))
	}
}

// parseServicenowBaseURL says what is wrong with a ServiceNow address that has to be an absolute http or https URL.
func parseServicenowBaseURL(value string) (*url.URL, string) {
	parsed, err := url.Parse(value)
	switch {
	case err != nil:
		return nil, "it is not a valid URL"
	case !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https"):
		return nil, "it does not start with http:// or https://"
	case parsed.Hostname() == "":
		return nil, "it has no host"
	case parsed.User != nil:
		return nil, "it contains a user name or password, and Octopus authenticates with the OAuth client credentials and the user name and password of the connection instead, so the credentials in the address store in plain text and are never used"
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

// servicenowConnectionNameValidator checks the name that identifies a connection. Octopus stores any
// text, including an empty or padded one, and the provider matches stored connections by this name.
type servicenowConnectionNameValidator struct{}

var _ validator.String = servicenowConnectionNameValidator{}

func (servicenowConnectionNameValidator) Description(context.Context) string {
	return "must not be blank, padded or hold control characters"
}

func (v servicenowConnectionNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v servicenowConnectionNameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	problem := ""
	switch {
	case strings.TrimSpace(value) == "":
		problem = "it is blank, and Octopus stores it and the provider cannot match the connection back by it"
	case strings.TrimSpace(value) != value:
		problem = "it is padded with white space, and Octopus stores it as written, so the name the provider matches by differs from the one written"
	case strings.ContainsFunc(value, unicode.IsControl):
		problem = "it contains a control character, and Octopus stores it as written"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid ServiceNow connection name",
			fmt.Sprintf("Attribute %s %s: %s.", req.Path, v.Description(ctx), problem))
	}
}

// servicenowOAuthClientIdValidator checks the OAuth client id Octopus sends to base_url. Octopus stores
// any text, so a padded or blank one stores and then the token request fails.
type servicenowOAuthClientIdValidator struct{}

var _ validator.String = servicenowOAuthClientIdValidator{}

func (servicenowOAuthClientIdValidator) Description(context.Context) string {
	return "must not contain white space, control characters or characters outside ASCII"
}

func (v servicenowOAuthClientIdValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v servicenowOAuthClientIdValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || req.ConfigValue.ValueString() == "" {
		return
	}
	if !isVisibleASCII.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid ServiceNow OAuth client id",
			fmt.Sprintf("Attribute %s %s. Octopus stores the text and sends it to base_url, and ServiceNow refuses it.", req.Path, v.Description(ctx)))
	}
}

// servicenowUsernameValidator checks the user name Octopus authenticates to ServiceNow with. Octopus
// stores any text, so a blank or padded one stores and then ServiceNow refuses every request.
type servicenowUsernameValidator struct{}

var _ validator.String = servicenowUsernameValidator{}

func (servicenowUsernameValidator) Description(context.Context) string {
	return "must not be blank or padded, and must not hold control characters"
}

func (v servicenowUsernameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v servicenowUsernameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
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
		problem = "it is only white space, and Octopus stores it and sends it to base_url, so ServiceNow refuses every request the connection makes"
	case strings.TrimSpace(value) != value:
		problem = "it is padded with white space, and Octopus stores it as written, so ServiceNow refuses every request the connection makes"
	case strings.ContainsFunc(value, unicode.IsControl):
		problem = "it contains a control character, and Octopus stores it and sends it to base_url"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid ServiceNow connection user name",
			fmt.Sprintf("Attribute %s %s: %s.", req.Path, v.Description(ctx), problem))
	}
}

// servicenowSecretValidator refuses a secret that can never be accepted, such as one that file() read
// with its line break. Octopus stores any text and sends it to base_url, so a secret that is wrong
// stores and then fails every deployment that uses the connection.
type servicenowSecretValidator struct {
	name string
}

var _ validator.String = servicenowSecretValidator{}

func (v servicenowSecretValidator) Description(context.Context) string {
	return "must not contain white space, control characters or characters outside ASCII"
}

func (v servicenowSecretValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v servicenowSecretValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if strings.IndexFunc(req.ConfigValue.ValueString(), func(r rune) bool { return r <= ' ' || r > '~' }) >= 0 {
		// Without an attribute path, which makes Terraform print the line of the configuration. That can hold the secret.
		resp.Diagnostics.AddError("Invalid ServiceNow connection "+v.name,
			fmt.Sprintf("Attribute connections.%s %s. Octopus stores the secret and sends it to base_url, and ServiceNow then refuses it. Use trimspace() around file() to remove a line break at the end.", v.name, v.Description(ctx)))
	}
}
