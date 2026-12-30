package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var environmentID = regexp.MustCompile(`^(?i:environments)-\d+$`)

// environmentIDsValidator refuses blank, malformed and repeated environment IDs. Octopus stores an
// unknown or repeated ID without complaint, so the freeze would silently not block that environment.
type environmentIDsValidator struct{}

func NewEnvironmentIDsValidator() environmentIDsValidator { return environmentIDsValidator{} }

func (v environmentIDsValidator) Description(_ context.Context) string {
	return "validates that environment_ids holds at least one well-formed, distinct Environments-N ID"
}

func (v environmentIDsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v environmentIDsValidator) ValidateList(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	var ids []types.String
	resp.Diagnostics.Append(req.ConfigValue.ElementsAs(ctx, &ids, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if len(ids) == 0 {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid environment_ids", "environment_ids must contain at least one environment ID.")
		return
	}
	seen := map[string]bool{}
	for i, id := range ids {
		if id.IsUnknown() {
			continue
		}
		if strings.TrimSpace(id.ValueString()) == "" {
			resp.Diagnostics.AddAttributeError(req.Path.AtListIndex(i), "Invalid environment_ids", "environment_ids must not contain a blank ID.")
			return
		}
		if !environmentID.MatchString(id.ValueString()) {
			resp.Diagnostics.AddAttributeError(req.Path.AtListIndex(i), "Invalid environment_ids", fmt.Sprintf("%q is not an environment ID such as Environments-1.", id.ValueString()))
			return
		}
		if seen[strings.ToLower(id.ValueString())] {
			resp.Diagnostics.AddAttributeError(req.Path.AtListIndex(i), "Invalid environment_ids", fmt.Sprintf("%q repeats another environment ID; Octopus would store the duplicate, so the configuration would never match the state.", id.ValueString()))
			return
		}
		seen[strings.ToLower(id.ValueString())] = true
	}
}

var _ validator.List = environmentIDsValidator{}
