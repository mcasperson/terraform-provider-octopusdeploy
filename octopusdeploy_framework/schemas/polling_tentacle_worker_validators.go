package schemas

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// pollingTentacleURIValidator refuses URIs Octopus cannot store usefully. Measured on the local
// server: the scheme check is a case-sensitive StartsWith("poll"), so "POLL://…" and
// "https://…" are refused, while "pollfoo://…", "poll:/…" and "poll:///…" are stored as-is
// (Octopus defects the provider does not reproduce); a port above 65535 or a non-numeric port,
// and a space in the host, fail inside `new Uri()` and answer a 500. Surrounding whitespace
// is allowed because Octopus trims the value before checking it.
type pollingTentacleURIValidator struct{}

func (pollingTentacleURIValidator) Description(context.Context) string {
	return "must be a poll:// URI with a host and a port no higher than 65535"
}

func (v pollingTentacleURIValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (pollingTentacleURIValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	// url.Parse lowercases the scheme, so the case-sensitive check must run on the raw text.
	if !strings.HasPrefix(strings.TrimSpace(req.ConfigValue.ValueString()), "poll://") {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tentacle URI", fmt.Sprintf("%s must use the poll scheme: Octopus checks the scheme case-sensitively, but the value does not start with `poll://`.", req.Path))
		return
	}

	parsed, err := url.Parse(strings.TrimSpace(req.ConfigValue.ValueString()))
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid URL", fmt.Sprintf("%s is not a valid URL: %s.", req.Path, err))
		return
	}

	switch {
	case parsed.Scheme != "poll":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tentacle URI", fmt.Sprintf("%s must use the poll scheme: Octopus checks the scheme case-sensitively, but the scheme is %q.", req.Path, parsed.Scheme))
	case parsed.Host == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tentacle URI", fmt.Sprintf("%s must name a host: an address without one is stored but can never identify a polling Tentacle.", req.Path))
	default:
		if port := parsed.Port(); port != "" {
			if number, parseErr := strconv.Atoi(port); parseErr == nil && number > 65535 {
				resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tentacle URI", fmt.Sprintf("%s names a port of %s: Octopus accepts ports up to 65535 and fails with an internal error above it.", req.Path, port))
			}
		}
	}
}
