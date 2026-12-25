package schemas

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

const redirectHostSummary = "Invalid redirect host"

// isRedirectHost follows what Octopus accepts: a label starts with a letter or digit, and can end with an underscore.
var isRedirectHost = regexp.MustCompile(`^([a-z0-9]([a-z0-9_-]{0,61}[a-z0-9_])?\.)*[a-z0-9]([a-z0-9_-]{0,61}[a-z0-9_])?$`)

// redirectHostValidator checks a host that OAuth clients may redirect to. Octopus refuses the same values, but only
// during the apply. It leaves one check to Octopus: whether the text after "xn--" can be decoded.
type redirectHostValidator struct{}

var _ validator.String = redirectHostValidator{}

func (redirectHostValidator) Description(context.Context) string {
	return "must be a host name in lower case, without a scheme, port, path, wildcard, white space or trailing dot"
}

func (v redirectHostValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v redirectHostValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if problem := redirectHostProblem(value); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, redirectHostSummary, fmt.Sprintf("Attribute %s %s, got: %+q", req.Path, problem, value))
		return
	}

	if strings.HasSuffix(value, ".localhost") {
		resp.Diagnostics.AddAttributeWarning(req.Path, "The redirect host is never used",
			fmt.Sprintf("Octopus stores %q, but always refuses a redirect to a name that ends in .localhost. Clients on the same machine have to use localhost, 127.0.0.1 or ::1, which allow_loopback_redirect_uris controls.", value))
	}
}

func redirectHostProblem(host string) string {
	for _, character := range host {
		if character > 127 {
			return "must be written in ASCII. Write an international domain in its punycode form, such as xn--bcher-kva.example, and check a copied name for invisible characters"
		}
	}

	lower := strings.ToLower(host)
	switch {
	case strings.TrimSpace(host) == "":
		return "must not be blank"
	case isIPAddressForDotNet(host):
		return "must be a host name, because Octopus does not support IP addresses here"
	case lower == "localhost":
		return "must not be localhost, which allow_loopback_redirect_uris controls"
	case len(host) > 253 || !isRedirectHost.MatchString(lower) || hasReservedLabel(lower):
		return redirectHostValidator{}.Description(context.Background()) + ". An entry matches one host exactly, and none of its subdomains"
	case host != lower:
		return "must be written in lower case, as Octopus lower-cases this list when it saves it"
	}
	return ""
}

// hasReservedLabel finds a label with hyphens in the third and fourth place, which only punycode may have.
func hasReservedLabel(host string) bool {
	for _, label := range strings.Split(host, ".") {
		if len(label) >= 4 && label[2:4] == "--" && !strings.HasPrefix(label, "xn--") {
			return true
		}
	}
	return false
}

// isIPAddressForDotNet also recognises the old spellings of an IPv4 address that .NET and browsers do, such as 127.1,
// 2130706433 and 0x7f.1.
func isIPAddressForDotNet(host string) bool {
	if net.ParseIP(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")) != nil {
		return true
	}

	parts := strings.Split(host, ".")
	if len(parts) > 4 {
		return false
	}
	for i, part := range parts {
		bits := 8
		if i == len(parts)-1 {
			bits = 8 * (5 - len(parts))
		}
		base, digits := 10, strings.ToLower(part)
		if strings.HasPrefix(digits, "0x") {
			base, digits = 16, digits[2:]
		} else if len(digits) > 1 && digits[0] == '0' {
			base = 8
		}
		if _, err := strconv.ParseUint(digits, base, bits); err != nil {
			return false
		}
	}
	return true
}
