package schemas

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var _ validator.Map = noNullMapValuesValidator{}

// noNullMapValuesValidator refuses a map holding a null value. Such a map cannot be
// read into a map[string]string, and Octopus stores no nulls for it to round-trip.
type noNullMapValuesValidator struct{}

func (noNullMapValuesValidator) Description(context.Context) string {
	return "map values must not be null"
}

func (v noNullMapValuesValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (noNullMapValuesValidator) ValidateMap(_ context.Context, req validator.MapRequest, resp *validator.MapResponse) {
	for key, value := range req.ConfigValue.Elements() {
		if value.IsNull() {
			resp.Diagnostics.AddAttributeError(
				req.Path.AtMapKey(key),
				"Null Map Value",
				fmt.Sprintf("The value of %q is null. Leave the key out of the map, or give it a value.", key),
			)
		}
	}
}
