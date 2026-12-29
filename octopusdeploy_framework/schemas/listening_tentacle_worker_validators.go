package schemas

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// listeningTentacleWorkerNameValidator mirrors the checks Octopus makes on a worker name. CreateWorkerCommandHandler
// trims the name it stores and Machine.ChangeName trims it on modify as well, so a padded name applies but then shows
// a permanent change in every later plan. MustBeAValidName refuses a blank, over-long or reserved name.
type listeningTentacleWorkerNameValidator struct{}

func (listeningTentacleWorkerNameValidator) Description(context.Context) string {
	return "name must be 1-200 characters, unpadded, and not \"all\""
}

func (v listeningTentacleWorkerNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (listeningTentacleWorkerNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Worker Name", "Worker name must not be blank.")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Worker Name", "Worker name must not have leading or trailing whitespace; Octopus trims it, so the worker would be stored under a different name and every later plan would show a change. Use trimspace() to remove it.")
	case len(value) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "Worker Name Too Long", "Worker name must be at most 200 characters.")
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved Worker Name", "Worker name must not be \"all\".")
	}
}

// listeningTentacleThumbprintPattern mirrors TentacleEndpointResourceValidator on the server, which requires a
// non-empty thumbprint of hexadecimal characters. It checks the value before trimming it, so a padded thumbprint
// is refused as well.
var listeningTentacleThumbprintPattern = regexp.MustCompile(`^[A-Fa-f0-9]+$`)

// listeningTentacleThumbprintValidator refuses a thumbprint Octopus would store and then fail every health check
// with. The server's message is "Thumbprints must only contain letters A to F and numbers."
type listeningTentacleThumbprintValidator struct{}

func (listeningTentacleThumbprintValidator) Description(context.Context) string {
	return "must be a non-empty hexadecimal thumbprint"
}

func (v listeningTentacleThumbprintValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (listeningTentacleThumbprintValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if listeningTentacleThumbprintPattern.MatchString(value) {
		return
	}

	detail := "Thumbprints must only contain letters A to F and numbers."
	if value != strings.TrimSpace(value) {
		detail += " Octopus checks the value before trimming it, so surrounding whitespace is refused as well."
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tentacle Thumbprint", fmt.Sprintf("%s %s", req.Path, detail))
}

// listeningTentacleURIValidator refuses the addresses Octopus cannot store. Go parses more than .NET does: an
// address with an empty host or a port above 65535 makes `new Uri()` throw inside Octopus, which answers a 500
// without a usable message. The scheme check follows the server's intent - TentacleEndpointResourceValidator
// requires an HTTPS address - although its StartsWith("https") check also lets a scheme such as `httpsfoo`
// through, an Octopus defect the provider does not reproduce.
type listeningTentacleURIValidator struct{}

func (listeningTentacleURIValidator) Description(context.Context) string {
	return "must be an https URL with a host and a port no higher than 65535"
}

func (v listeningTentacleURIValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (listeningTentacleURIValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	parsed, err := url.Parse(value)
	if err != nil {
		detail := fmt.Sprintf("%s is not a valid URL: %s.", req.Path, err)
		if parts := scpStyleAddress.FindStringSubmatch(value); parts != nil {
			detail += fmt.Sprintf(" Write an SSH address as a URL instead: ssh://%s/%s", parts[1], parts[2])
		}
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid URL", detail)
		return
	}

	switch {
	case parsed.Scheme != "https":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tentacle URI", fmt.Sprintf("%s must use the https scheme: Octopus requires an HTTPS address for the machines's URI, but the scheme is %q.", req.Path, parsed.Scheme))
	case parsed.Host == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tentacle URI", fmt.Sprintf("%s must name a host: an address without one makes Octopus fail with an internal error.", req.Path))
	default:
		if port := parsed.Port(); port != "" {
			if number, parseErr := strconv.Atoi(port); parseErr == nil && number > 65535 {
				resp.Diagnostics.AddAttributeError(req.Path, "Invalid Tentacle URI", fmt.Sprintf("%s names a port of %s: Octopus accepts ports up to 65535 and fails with an internal error above it.", req.Path, port))
			}
		}
	}
}
