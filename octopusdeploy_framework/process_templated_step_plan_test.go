package octopusdeploy_framework

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
)

func stringMap(values map[string]attr.Value) types.Map {
	return types.MapValueMust(types.StringType, values)
}

func templatedStepPlanTestTemplate() *actiontemplates.ActionTemplate {
	plain := core.NewPropertyValue("plain", false)
	empty := core.NewPropertyValue("", false)
	sensitive := core.PropertyValue{IsSensitive: true, SensitiveValue: &core.SensitiveValue{HasValue: true}}
	emptySensitive := core.PropertyValue{IsSensitive: true, SensitiveValue: &core.SensitiveValue{}}

	return &actiontemplates.ActionTemplate{
		Name: "Template",
		Parameters: []actiontemplates.ActionTemplateParameter{
			{Name: "Plain", DefaultValue: &plain},
			{Name: "Empty", DefaultValue: &empty},
			{Name: "None"},
			{Name: "Sensitive", DefaultValue: &sensitive},
			{Name: "EmptySensitive", DefaultValue: &emptySensitive},
			{Name: "NilSensitive", DefaultValue: &core.PropertyValue{IsSensitive: true}},
		},
		Properties: map[string]core.PropertyValue{"One": plain, "Two": plain},
	}
}

func TestPlanUnmanagedParameters(t *testing.T) {
	template := templatedStepPlanTestTemplate()

	actual, diags := planUnmanagedParameters(template, types.MapNull(types.StringType))
	assert.False(t, diags.HasError())
	assert.Equal(t, stringMap(map[string]attr.Value{"Plain": types.StringValue("plain"), "Sensitive": types.StringValue("")}), actual)

	// A parameter is configured even when its value isn't known yet
	actual, diags = planUnmanagedParameters(template, stringMap(map[string]attr.Value{"Plain": types.StringUnknown(), "Sensitive": types.StringValue("")}))
	assert.False(t, diags.HasError())
	assert.Equal(t, stringMap(map[string]attr.Value{}), actual)

	actual, diags = planUnmanagedParameters(template, types.MapUnknown(types.StringType))
	assert.False(t, diags.HasError())
	assert.True(t, actual.IsUnknown())
}

func TestPlanTemplateProperties(t *testing.T) {
	template := templatedStepPlanTestTemplate()

	actual, diags := planTemplateProperties(template, stringMap(map[string]attr.Value{"One": types.StringValue(""), "Other": types.StringValue("x")}))
	assert.False(t, diags.HasError())
	assert.Equal(t, stringMap(map[string]attr.Value{"Two": types.StringValue("plain")}), actual)

	actual, diags = planTemplateProperties(template, types.MapUnknown(types.StringType))
	assert.False(t, diags.HasError())
	assert.True(t, actual.IsUnknown())
}

func TestValidateTemplatedStepParameters(t *testing.T) {
	template := templatedStepPlanTestTemplate()

	assert.Empty(t, validateTemplatedStepParameters(template, types.MapUnknown(types.StringType)))
	assert.Empty(t, validateTemplatedStepParameters(template, types.MapNull(types.StringType)))
	assert.Empty(t, validateTemplatedStepParameters(template, stringMap(map[string]attr.Value{"Plain": types.StringNull()})))

	diags := validateTemplatedStepParameters(template, stringMap(map[string]attr.Value{"plain": types.StringValue("x"), "Plain": types.StringValue("x")}))
	assert.Len(t, diags, 1)
	assert.Contains(t, diags[0].Detail(), `"plain"`)
}

func TestKeepConfiguredEmptyValues(t *testing.T) {
	values := map[string]attr.Value{"Stored": types.StringValue("drift"), "StoredEmpty": types.StringValue("")}
	keepConfiguredEmptyValues(values, map[string]types.String{
		"Stored":      types.StringValue(""), // Changed in Octopus, so it must stay visible as drift
		"StoredEmpty": types.StringNull(),
		"Empty":       types.StringValue(""),
		"Null":        types.StringNull(),
		"Removed":     types.StringValue("x"), // Removed in Octopus, so it must stay visible as drift
		"Unknown":     types.StringUnknown(),
	})

	assert.Equal(t, map[string]attr.Value{
		"Stored":      types.StringValue("drift"),
		"StoredEmpty": types.StringNull(),
		"Empty":       types.StringValue(""),
		"Null":        types.StringNull(),
	}, values)
}
