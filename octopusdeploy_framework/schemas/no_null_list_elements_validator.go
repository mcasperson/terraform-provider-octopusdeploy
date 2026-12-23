package schemas

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var _ validator.List = noNullListElementsValidator{}

// noNullListElementsValidator refuses a list holding a null element. Octopus
// answers it as an empty string, so such a list could never be applied.
type noNullListElementsValidator struct{}

func (noNullListElementsValidator) Description(context.Context) string {
	return "elements must not be null"
}

func (v noNullListElementsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (noNullListElementsValidator) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	for i, element := range req.ConfigValue.Elements() {
		if element.IsNull() {
			resp.Diagnostics.AddAttributeError(
				req.Path.AtListIndex(i),
				"Null List Element",
				fmt.Sprintf("Attribute %s must not contain null elements. Use compact() or a for expression to remove them.", req.Path),
			)
			return
		}
	}
}
