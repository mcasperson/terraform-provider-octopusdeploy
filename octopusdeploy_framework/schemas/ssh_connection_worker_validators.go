package schemas

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// sshConnectionWorkerPoolIDsValidator refuses blank or padded pool IDs. Octopus
// answers a blank one with a 500 about an empty tiny type, and a padded one
// with a not-found error, instead of storing anything.
type sshConnectionWorkerPoolIDsValidator struct{}

var _ validator.Set = sshConnectionWorkerPoolIDsValidator{}

func (sshConnectionWorkerPoolIDsValidator) Description(context.Context) string {
	return "must not contain blank or padded worker pool IDs"
}

func (v sshConnectionWorkerPoolIDsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (sshConnectionWorkerPoolIDsValidator) ValidateSet(_ context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	for _, element := range req.ConfigValue.Elements() {
		id, ok := element.(types.String)
		if !ok || id.IsNull() || id.IsUnknown() {
			continue
		}
		switch value := id.ValueString(); {
		case strings.TrimSpace(value) == "":
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid Worker Pool ID", "Worker pool IDs must not be blank.")
		case strings.TrimSpace(value) != value:
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid Worker Pool ID", "Worker pool IDs must not have leading or trailing whitespace.")
		}
	}
}

// sshConnectionWorkerFingerprintValidator mirrors SshEndpointMapper, which trims
// the fingerprint before storing it and refuses an empty one, and
// SshEndpointValidator, which caps it at 50 characters. A padded or
// whitespace-only fingerprint therefore applies but is stored differently
// (whitespace-only becomes empty), so it is refused while planning.
type sshConnectionWorkerFingerprintValidator struct{}

var _ validator.String = sshConnectionWorkerFingerprintValidator{}

func (sshConnectionWorkerFingerprintValidator) Description(context.Context) string {
	return "must be a non-blank fingerprint of at most 50 characters, without surrounding whitespace"
}

func (v sshConnectionWorkerFingerprintValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (sshConnectionWorkerFingerprintValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Fingerprint", "Fingerprint must not be blank; Octopus trims it and would store an empty fingerprint.")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Fingerprint", "Fingerprint must not have leading or trailing whitespace; Octopus trims it, so the worker would be stored with a different fingerprint.")
	case len(value) > 50:
		resp.Diagnostics.AddAttributeError(req.Path, "Fingerprint Too Long", "Fingerprint must be at most 50 characters.")
	}
}
