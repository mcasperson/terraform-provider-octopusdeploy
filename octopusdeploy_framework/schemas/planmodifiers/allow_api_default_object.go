// Package planmodifiers contains custom plan modifiers for the Terraform provider.
package planmodifiers

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// AllowApiDefaultObject returns a plan modifier for an optional+computed object that the API
// always answers with a value. apiDefault is the value the API stores when the object is left
// out of the configuration. When the object is removed from configuration - or never set - the
// modifier plans apiDefault rather than unknown, so the plan holds the value the API will answer
// and the resource converges. Planning unknown here instead marks the object as "known after
// apply" on every plan, so a configuration that leaves the object out never reaches an empty
// plan and every apply shows a change that does nothing.
func AllowApiDefaultObject(apiDefault types.Object) planmodifier.Object {
	return allowApiDefaultObjectModifier{apiDefault: apiDefault}
}

type allowApiDefaultObjectModifier struct {
	apiDefault types.Object
}

func (m allowApiDefaultObjectModifier) Description(_ context.Context) string {
	return "When an optional+computed object is removed from configuration, plans the value the API stores by default so the resource converges."
}

func (m allowApiDefaultObjectModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m allowApiDefaultObjectModifier) PlanModifyObject(ctx context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse) {
	// On a create (state is null) leave the plan as Terraform computed it, which is unknown for an
	// optional+computed object, so the create sends no value and the API applies its own default.
	if req.StateValue.IsNull() {
		return
	}

	// If the config value is null (the object was removed or never set), plan the value the API
	// stores by default. Once the API has answered, the state holds that value, so this plan
	// matches the state and the resource converges.
	if req.ConfigValue.IsNull() {
		resp.PlanValue = m.apiDefault
		return
	}

	// For all other cases, if plan is unknown (not set), use the config value
	// This handles the case where the field is present in config
	if req.PlanValue.IsUnknown() {
		resp.PlanValue = req.ConfigValue
	}
}
