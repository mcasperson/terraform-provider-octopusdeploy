package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// machineProxyNameValidator mirrors the checks Octopus makes on a proxy name,
// measured on the local source build (2027.1.1061). The create handler and
// Proxy.ChangeName both trim the stored name, so a padded name applies but then
// shows a permanent change in every later plan. A name over 200 characters is
// not refused with a message at all: the Name column is 200 characters and the
// insert fails with "String or binary data would be truncated" (a 500). "all"
// is a name Octopus reserves - its ProxyValidator refuses it, although that
// validator is not wired into the document store, so the server currently
// stores it - and names are unique per space ignoring case.
type machineProxyNameValidator struct{}

var _ validator.String = machineProxyNameValidator{}

func (machineProxyNameValidator) Description(context.Context) string {
	return "name must be 1-200 characters, unpadded, and not \"all\""
}

func (v machineProxyNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (machineProxyNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Proxy Name", "Proxy name must not be blank.")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Proxy Name", "Proxy name must not have leading or trailing whitespace; Octopus trims it, so the proxy would be stored under a different name and every later plan would show a change. Use trimspace() to remove it.")
	case len(value) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "Proxy Name Too Long", "Proxy name must be at most 200 characters; Octopus stores it in a 200 character column and refuses anything longer with a database error.")
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved Proxy Name", "Proxy name must not be \"all\".")
	}
}

// machineProxyHostPattern mirrors the port suffix check of
// MustBeAValidHostWithoutProtocolOrPort on the server.
var machineProxyHostPortPattern = regexp.MustCompile(`:[0-9]+`)

// machineProxyHostValidator refuses the hosts Octopus stores but that can never
// work, measured on the local source build. The create handler and
// Proxy.ChangeHost both trim the stored host, so a padded host shows a permanent
// change; a blank host is refused with "The Host field is required.". The
// server's own (unwired) ProxyValidator also refuses a host with a protocol
// prefix, a port number and a length over 200 characters - a host is a bare
// hostname, the port is the proxy's `port` attribute - and a host holding white
// space is never a valid hostname. Octopus itself stores all of these, because
// the host lives in a JSON column with no length limit and ProxyValidator is not
// registered, and every machine using such a proxy then fails to build its
// proxy address, so the provider refuses them while planning.
type machineProxyHostValidator struct{}

var _ validator.String = machineProxyHostValidator{}

func (machineProxyHostValidator) Description(context.Context) string {
	return "host must be a bare hostname of 1-200 characters, unpadded, without a protocol, port or whitespace"
}

func (v machineProxyHostValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (machineProxyHostValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Proxy Host", "Proxy host must not be blank.")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Proxy Host", "Proxy host must not have leading or trailing whitespace; Octopus trims it, so the proxy would be stored under a different host and every later plan would show a change. Use trimspace() to remove it.")
	case len(value) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "Proxy Host Too Long", "Proxy host must be at most 200 characters.")
	case strings.Contains(value, "://"):
		resp.Diagnostics.AddAttributeError(req.Path, "Proxy Host With Protocol", "Proxy host may not contain a protocol prefix (eg http://); set the host and the port separately.")
	case machineProxyHostPortPattern.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Proxy Host With Port", "Proxy host may not contain a port number; set the `port` attribute instead.")
	case strings.ContainsFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }):
		resp.Diagnostics.AddAttributeError(req.Path, "Proxy Host With Whitespace", "Proxy host must not contain whitespace or control characters.")
	}
}

// machineProxyUsernameValidator refuses a blank username. Octopus does not
// validate it, but Proxy.ChangeCredentials stores a whitespace-only username as
// null and clears the password with it, so `username = ""` silently drops the
// proxy's credentials while the state keeps the configured password and no
// machine can authenticate through the proxy.
type machineProxyUsernameValidator struct{}

var _ validator.String = machineProxyUsernameValidator{}

func (machineProxyUsernameValidator) Description(context.Context) string {
	return "username must not be blank"
}

func (v machineProxyUsernameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (machineProxyUsernameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Proxy Username", "Proxy username must not be blank; Octopus would store the proxy without credentials and clear the password with it.")
	}
}

// machineProxyPasswordValidator refuses a blank password. Octopus stores nothing
// for a blank one - Proxy.ChangeCredentials skips a whitespace value and the
// client sends {"HasValue": false} for an empty one - so `password = ""`
// creates a proxy without credentials and `password = "   "` is answered by a
// server that holds no password while the state holds the configured one, which
// every later plan tries to write again. The attribute is required, so a proxy
// managed here always has a password.
type machineProxyPasswordValidator struct{}

var _ validator.String = machineProxyPasswordValidator{}

func (machineProxyPasswordValidator) Description(context.Context) string {
	return "password must not be blank"
}

func (v machineProxyPasswordValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (machineProxyPasswordValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		// Without an attribute path, which makes Terraform print the line of the
		// configuration. That line holds the password, and password is sensitive.
		resp.Diagnostics.AddError("Blank Proxy Password",
			"Attribute password must not be blank; Octopus stores a proxy without credentials for a blank password.")
	}
}

// machineProxyPortValidator refuses a port outside 1-65535. Octopus stores port
// 0 without a word, but no machine can reach a proxy on it, and the client
// library sends `Port` with `omitempty`, so a 0 is dropped from the request and
// the server answers "The Port field is required." - a confusing failure for a
// value the schema accepts. A negative or over-long port is refused by the
// server with a range message, but only after the name check has passed.
type machineProxyPortValidator struct{}

var _ validator.Int32 = machineProxyPortValidator{}

func (machineProxyPortValidator) Description(context.Context) string {
	return "port must be between 1 and 65535"
}

func (v machineProxyPortValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (machineProxyPortValidator) ValidateInt32(_ context.Context, req validator.Int32Request, resp *validator.Int32Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueInt32()
	if value < 1 || value > 65535 {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Proxy Port", fmt.Sprintf("Proxy port must be between 1 and 65535, got %d.", value))
	}
}
