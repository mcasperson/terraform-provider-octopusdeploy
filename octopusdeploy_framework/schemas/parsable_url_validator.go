package schemas

import (
	"context"
	"fmt"
	"net/url"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// parsableURLValidator refuses a value that Go can't parse as a URL. The client holds these addresses as a parsed URL,
// so there is nothing to send to Octopus, and an address it can't parse used to crash the provider. Octopus checks the
// rest.
type parsableURLValidator struct{}

var _ validator.String = parsableURLValidator{}

// The short form Git uses for SSH, such as git@github.com:org/repo.git.
var scpStyleAddress = regexp.MustCompile(`^([^\s/@:]+@[^\s/:]+):([^\s:]+)$`)

func (v parsableURLValidator) Description(context.Context) string {
	return "must be a valid URL"
}

func (v parsableURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v parsableURLValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	_, err := url.Parse(req.ConfigValue.ValueString())
	if err == nil {
		return
	}

	detail := fmt.Sprintf("%s is not a valid URL: %s.", req.Path, err)
	if parts := scpStyleAddress.FindStringSubmatch(req.ConfigValue.ValueString()); parts != nil {
		detail += fmt.Sprintf(" Write an SSH address as a URL instead: ssh://%s/%s", parts[1], parts[2])
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid URL", detail)
}
