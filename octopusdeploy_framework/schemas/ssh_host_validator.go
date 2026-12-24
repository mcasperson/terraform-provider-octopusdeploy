package schemas

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

type sshHostValidator struct{}

var _ validator.String = sshHostValidator{}

func (v sshHostValidator) Description(context.Context) string {
	return "must be a valid host name or IP address"
}

func (v sshHostValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v sshHostValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if err := internal.ValidateSSHHost(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid host", err.Error())
	}
}
