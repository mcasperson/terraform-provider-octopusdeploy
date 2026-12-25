package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Octopus answers 200 for a destination it cannot connect to. It builds the connection afterwards, and when that fails
// it stops streaming and only writes the reason to its server log. These validators refuse such a destination while
// planning. None of their messages repeats a value, because each of them can hold a credential.

// auditStreamURLValidator accepts an address Octopus can stream to. appendsPath says that Octopus adds the path of the
// API to the end of the address.
type auditStreamURLValidator struct {
	appendsPath bool
}

var _ validator.String = auditStreamURLValidator{}

func (auditStreamURLValidator) Description(context.Context) string {
	return "must be a valid HTTP(S) URL without a user name or password"
}

func (v auditStreamURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v auditStreamURLValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	problem := ""
	if value == "" || strings.TrimSpace(value) != value {
		problem = "it is empty, or starts or ends with white space"
	} else if _, problem = parseWebURL(value); problem == "" {
		// The token starts a fragment, which would hide the rest of the address.
		_, problem = parseWebURL(strings.ReplaceAll(value, AuditStreamOpenTelemetrySecretToken, "secret"))
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid audit stream endpoint",
			fmt.Sprintf("Attribute %s is not a valid HTTP(S) URL that Octopus can stream to: %s. The URL must not contain a user name or password, because Octopus does not send them.", req.Path, problem))
		return
	}

	address := strings.ReplaceAll(value, AuditStreamOpenTelemetrySecretToken, "secret")
	if v.appendsPath && strings.ContainsAny(address, "?#") && !strings.HasSuffix(address, "#") {
		resp.Diagnostics.AddAttributeWarning(req.Path, "The audit stream endpoint has a query or a fragment",
			fmt.Sprintf("Octopus adds the path of the API to the end of %s, so it becomes part of the query or the fragment and the events go to another path. Send a credential in a header instead, or write the whole path and end the URL with #.", req.Path))
	}
}

// auditStreamDate matches the values Octopus reads as a date and stores in another form, such as 01/01/2024 00:00:00.
var auditStreamDate = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}.*|/Date\(.*\)/)$`)

func isASCII(value string) bool {
	return strings.IndexFunc(value, func(character rune) bool { return character > 127 }) < 0
}

// auditStreamValueProblem says why Octopus cannot send a value, or nothing.
func auditStreamValueProblem(value string) string {
	switch {
	case strings.ContainsAny(value, "\r\n\x00"):
		return "it contains a line break or a NUL character, which stops the audit stream. A file usually ends with a line break: use trimspace()"
	case auditStreamDate.MatchString(value):
		return "it looks like a date, which Octopus stores in another form"
	}
	return ""
}

// auditStreamCredentialValidator accepts a credential Octopus can store and send. inHeader says that it is always sent
// in a header.
type auditStreamCredentialValidator struct {
	inHeader bool
}

var _ validator.String = auditStreamCredentialValidator{}

func (auditStreamCredentialValidator) Description(context.Context) string {
	return "must not be blank, contain a line break or look like a date"
}

func (v auditStreamCredentialValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v auditStreamCredentialValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	problem := auditStreamValueProblem(value)
	switch {
	case strings.TrimSpace(value) == "":
		problem = "it is blank. Leave the attribute out to have no credential"
	case problem == "" && v.inHeader && !isASCII(value):
		problem = "it contains a character that is not ASCII, which stops the audit stream"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid audit stream credential", fmt.Sprintf("Octopus cannot use the value of %s: %s.", req.Path, problem))
	}
}

var (
	httpToken          = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")
	grpcHeaderName     = regexp.MustCompile(`^[0-9A-Za-z_.-]+$`)
	httpContentHeaders = map[string]bool{
		"allow": true, "content-disposition": true, "content-encoding": true, "content-language": true, "content-length": true,
		"content-location": true, "content-md5": true, "content-range": true, "content-type": true, "expires": true, "last-modified": true,
	}
)

// auditStreamOpenTelemetryValidator checks the headers and the secret of an OpenTelemetry destination against each
// other, the way the connection that Octopus builds from them does.
type auditStreamOpenTelemetryValidator struct{}

var _ resource.ConfigValidator = auditStreamOpenTelemetryValidator{}

func (auditStreamOpenTelemetryValidator) Description(context.Context) string {
	return "the headers and the secret of an OpenTelemetry destination must be usable"
}

func (v auditStreamOpenTelemetryValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (auditStreamOpenTelemetryValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	root := path.Root("open_telemetry")
	var endpoint, protocol, secret types.String
	var headers types.Map
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, root.AtName("endpoint"), &endpoint)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, root.AtName("protocol"), &protocol)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, root.AtName("secret"), &secret)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, root.AtName("headers"), &headers)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(validateAuditStreamOpenTelemetry(endpoint, protocol, secret, headers)...)
}

func validateAuditStreamOpenTelemetry(endpoint, protocol, secret types.String, headers types.Map) diag.Diagnostics {
	diags := diag.Diagnostics{}
	root := path.Root("open_telemetry")

	usesSecret := strings.Contains(endpoint.ValueString(), AuditStreamOpenTelemetrySecretToken)
	complete := !endpoint.IsNull() && !endpoint.IsUnknown() && !secret.IsUnknown() && !headers.IsUnknown()

	for name, element := range headers.Elements() {
		at := root.AtName("headers").AtMapKey(name)
		if problem := auditStreamHeaderNameProblem(name, protocol); problem != "" {
			diags.AddAttributeError(at, "Invalid audit stream header", fmt.Sprintf("Octopus cannot send the header %q: %s.", name, problem))
		}

		value, ok := element.(types.String)
		if !ok || value.IsUnknown() {
			complete = false
			continue
		}
		// A null value is refused by the schema.
		usesSecret = usesSecret || strings.Contains(value.ValueString(), AuditStreamOpenTelemetrySecretToken)
		if problem := auditStreamHeaderValueProblem(name, value.ValueString(), protocol, secret); problem != "" {
			diags.AddAttributeError(at, "Invalid audit stream header", fmt.Sprintf("Octopus cannot send the value of the header %q: %s.", name, problem))
		}
	}

	switch {
	case !complete:
	case secret.ValueString() != "" && !usesSecret:
		diags.AddAttributeError(root.AtName("secret"), "The audit stream secret is not used",
			fmt.Sprintf("Octopus refuses a secret that is not used in the endpoint URL or the header values. Write %s where it belongs, or leave the secret out.", AuditStreamOpenTelemetrySecretToken))
	case secret.IsNull() && usesSecret:
		diags.AddAttributeError(root.AtName("secret"), "The audit stream has no secret",
			fmt.Sprintf("The secret is left out, but the endpoint URL or the header values have the secret substitution token %s.", AuditStreamOpenTelemetrySecretToken))
	}
	return diags
}

func auditStreamHeaderNameProblem(name string, protocol types.String) string {
	grpc := protocol.ValueString() == AuditStreamOpenTelemetryProtocolGrpc
	switch {
	case !httpToken.MatchString(name):
		return "the name is empty or contains a character that is not allowed in a header name, which stops the audit stream"
	case strings.HasPrefix(name, "$"):
		return "Octopus drops some names that start with $"
	case grpc && !grpcHeaderName.MatchString(name):
		return "a gRPC header name can only contain letters, digits, underscores, hyphens and dots"
	case grpc && strings.HasSuffix(strings.ToLower(name), "-bin"):
		return "a gRPC header name that ends in -bin needs a binary value, which stops the audit stream"
	case !grpc && !protocol.IsUnknown() && httpContentHeaders[strings.ToLower(name)]:
		return "it describes the content of the request, which Octopus sets itself, and naming it stops the audit stream"
	}
	return ""
}

func auditStreamHeaderValueProblem(name, value string, protocol, secret types.String) string {
	usesSecret := strings.Contains(value, AuditStreamOpenTelemetrySecretToken)
	if usesSecret && !secret.IsUnknown() && !secret.IsNull() {
		value = strings.ReplaceAll(value, AuditStreamOpenTelemetrySecretToken, secret.ValueString())
		usesSecret = false
	}
	if problem := auditStreamValueProblem(value); problem != "" {
		return problem
	}
	if !isASCII(value) {
		return "it contains a character that is not ASCII, which stops the audit stream"
	}

	authorization := strings.EqualFold(name, "Authorization") || strings.EqualFold(name, "Proxy-Authorization")
	if !authorization || usesSecret || protocol.IsUnknown() || protocol.ValueString() == AuditStreamOpenTelemetryProtocolGrpc {
		return ""
	}
	if scheme, _, _ := strings.Cut(strings.TrimSpace(value), " "); !httpToken.MatchString(scheme) {
		return fmt.Sprintf("it does not start with a scheme such as Bearer or Basic, which stops the audit stream. Write for example \"Bearer %s\"", AuditStreamOpenTelemetrySecretToken)
	}
	return ""
}
