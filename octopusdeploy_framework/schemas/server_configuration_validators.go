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

// serverURIValidator refuses URIs Octopus accepts but stores in a form that is
// unusable, or dangerous, as the address of the instance. Octopus only checks
// that the value parses as a Uri, so it stores userinfo, query and fragment
// verbatim (credentials in userinfo are then answered back in every link),
// accepts javascript:, data:, file: and ftp: schemes, protocol-relative
// addresses, and port 0 - all of which it then puts in front of links it
// hands out. Surrounding white space and trailing slashes are left alone:
// Octopus trims those itself and the resource compares under the same trim.
type serverURIValidator struct{}

var _ validator.String = serverURIValidator{}

func (serverURIValidator) Description(context.Context) string {
	return "must be an absolute http or https URI with a host, no userinfo, query or fragment, and a port between 1 and 65535, or empty to clear it"
}

func (v serverURIValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (serverURIValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	trimmed := strings.TrimRight(strings.TrimSpace(req.ConfigValue.ValueString()), "/")
	if trimmed == "" {
		return
	}
	problem := ""
	if strings.ContainsFunc(trimmed, unicode.IsControl) || strings.ContainsFunc(trimmed, unicode.IsSpace) {
		problem = "it contains white space or a control character"
	} else if parsed, err := url.Parse(trimmed); err != nil || !parsed.IsAbs() || parsed.Host == "" {
		problem = "it is not an absolute URI with a host"
	} else if !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		problem = fmt.Sprintf("it uses scheme %q instead of http or https", parsed.Scheme)
	} else if parsed.User != nil {
		problem = "it contains userinfo, which Octopus stores verbatim and answers back in links"
	} else if parsed.RawQuery != "" || parsed.Fragment != "" {
		problem = "it contains a query or fragment, which Octopus stores verbatim"
	} else if port := parsed.Port(); port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			problem = fmt.Sprintf("it uses port %q, which is not between 1 and 65535", port)
		}
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Server URI",
			fmt.Sprintf("Attribute %s %s: %s.", req.Path, serverURIValidator{}.Description(context.Background()), problem))
	}
}
