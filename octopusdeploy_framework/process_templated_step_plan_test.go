package octopusdeploy_framework

import (
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deployments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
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

func anyDetailContains(details map[string]bool, want string) bool {
	for detail := range details {
		if strings.Contains(detail, want) {
			return true
		}
	}
	return false
}

func TestValidateTemplatedStepExecutionProperties(t *testing.T) {
	template := templatedStepPlanTestTemplate()
	template.ID = "ActionTemplates-1"
	template.Version = 2

	// A key naming a parameter would bypass parameter encryption, and the template keys are overwritten by the provider.
	diags := validateTemplatedStepExecutionProperties(template, stringMap(map[string]attr.Value{
		"Plain":                           types.StringValue("x"),
		"Octopus.Action.Template.Id":      types.StringValue("ActionTemplates-99"),
		"Octopus.Action.Template.Version": types.StringValue("9"),
	}))
	assert.Len(t, diags, 3)
	details := make(map[string]bool, len(diags))
	for _, d := range diags {
		details[d.Detail()] = true
	}
	for _, want := range []string{`"Plain"`, "Octopus.Action.Template.Id", "Octopus.Action.Template.Version"} {
		assert.True(t, anyDetailContains(details, want), "no diagnostic mentions %s", want)
	}

	// Overriding a template property and setting an unrelated property are allowed.
	assert.Empty(t, validateTemplatedStepExecutionProperties(template, stringMap(map[string]attr.Value{
		"One":   types.StringValue("override"),
		"Other": types.StringValue("x"),
	})))
	assert.Empty(t, validateTemplatedStepExecutionProperties(template, types.MapUnknown(types.StringType)))
	assert.Empty(t, validateTemplatedStepExecutionProperties(template, types.MapNull(types.StringType)))
}

func TestFindNewStepByName(t *testing.T) {
	old := deployments.NewDeploymentStep("dup")
	old.Resource = *resources.NewResource()
	old.ID = "old-id"
	created := deployments.NewDeploymentStep("dup")
	created.ID = "new-id"
	other := deployments.NewDeploymentStep("other")
	other.ID = "other-id"

	// A pre-existing step with the same name must not be claimed as the created one.
	found, exists := findNewStepByName([]*deployments.DeploymentStep{old, created, other}, "dup", map[string]bool{"old-id": true})
	assert.True(t, exists)
	assert.Equal(t, "new-id", found.GetID())

	_, exists = findNewStepByName([]*deployments.DeploymentStep{old}, "dup", map[string]bool{"old-id": true})
	assert.False(t, exists)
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
