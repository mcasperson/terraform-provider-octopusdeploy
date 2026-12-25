package schemas

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// webURLValidator accepts an address that a browser can open safely. Octopus takes every absolute URI, including
// javascript: ones and file paths, and shows it as a link to everyone who can see the entity.
type webURLValidator struct {
	maxLength int
}

var _ validator.String = webURLValidator{}

func (v webURLValidator) Description(context.Context) string {
	return fmt.Sprintf("must be an http or https URL of at most %d characters, without a user name or password", v.maxLength)
}

func (v webURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v webURLValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	problem := ""
	// The errors of url.Parse repeat the value, which can hold a password.
	parsed, err := url.Parse(value)
	switch {
	case value == "" || strings.TrimSpace(value) != value:
		problem = "it is empty, or starts or ends with white space"
	case err != nil:
		problem = "it is not a valid URL"
	case !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https"):
		problem = "it does not start with http:// or https://"
	case parsed.Hostname() == "":
		problem = "it has no host"
	case parsed.User != nil:
		problem = "it contains a user name or password, which everyone who can see the entity can read"
	case len(utf16.Encode([]rune(value))) > v.maxLength:
		problem = "it is too long"
	default:
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid URL", fmt.Sprintf("Attribute %s %s: %s. Leave the attribute out to have no URL.", req.Path, v.Description(ctx), problem))
}
