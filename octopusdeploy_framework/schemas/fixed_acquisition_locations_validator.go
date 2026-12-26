package schemas

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// fixedAcquisitionLocationsValidator accepts only the package acquisition locations that Octopus answers for every feed
// of a type. It ignores what is sent, so anything else failed after the feed was written.
type fixedAcquisitionLocationsValidator struct {
	feed      string
	locations []string
}

var _ validator.List = fixedAcquisitionLocationsValidator{}

func (v fixedAcquisitionLocationsValidator) Description(context.Context) string {
	return fmt.Sprintf(`must be left out, or be ["%s"]`, strings.Join(v.locations, `", "`))
}

func (v fixedAcquisitionLocationsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v fixedAcquisitionLocationsValidator) ValidateList(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	for _, element := range req.ConfigValue.Elements() {
		if element.IsUnknown() {
			return
		}
	}
	if !slices.Equal(util.StringElements(req.ConfigValue), v.locations) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid package acquisition locations",
			fmt.Sprintf("Attribute %s %s. Octopus fixes the locations of %s and ignores what is sent.", req.Path, v.Description(ctx), v.feed))
	}
}
