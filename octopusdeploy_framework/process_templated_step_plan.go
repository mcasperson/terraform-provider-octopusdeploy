package octopusdeploy_framework

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// templatedStepPlan refers to the attributes of a planned templated step, or templated child step, which decide or are
// decided by its template.
type templatedStepPlan struct {
	SpaceID             types.String
	TemplateID          types.String
	TemplateVersion     types.Int32
	Parameters          types.Map
	ExecutionProperties types.Map

	// Copied from the template, so they can be planned only when the template is known
	Type                *types.String
	GitDependencies     *types.Map
	Packages            *types.Map
	UnmanagedParameters *types.Map
	TemplateProperties  *types.Map
}

// isTemplateKnown is false when the plan can't tell which version of which template the step will use. That happens
// whenever the template changes in the same apply, because its version is known only after it has been updated.
func (p templatedStepPlan) isTemplateKnown() bool {
	return !p.SpaceID.IsUnknown() && !p.TemplateID.IsUnknown() && !p.TemplateVersion.IsUnknown()
}

// modifyTemplatedStepUpdatePlan plans the computed attributes of an existing step from the template it will use,
// because terraform rejects any difference between the planned and the applied values.
// The values of 'step' must point to the fields of 'model', which is the model the plan is written from.
func modifyTemplatedStepUpdatePlan(ctx context.Context, client *client.Client, state tfsdk.State, plan *tfsdk.Plan, model any, step templatedStepPlan) diag.Diagnostics {
	diags := diag.Diagnostics{}
	isKnown := step.isTemplateKnown()
	var template *actiontemplates.ActionTemplate
	if isKnown {
		var err error
		template, err = getActionTemplateVersion(client, step.SpaceID.ValueString(), step.TemplateID.ValueString(), step.TemplateVersion.ValueInt32())
		if errors.IsNotFound(err) {
			// The same apply can create it, for example when it upgrades a community step template to a version that is named
			diags.AddAttributeWarning(path.Root("template_version"), "The version of the step template does not exist yet",
				fmt.Sprintf("Octopus has no version %d of %s. The apply fails, unless it also creates that version.", step.TemplateVersion.ValueInt32(), step.TemplateID.ValueString()))
			isKnown = false
		} else if err != nil {
			diags.AddError("Unable to load template", err.Error())
			return diags
		}
	}

	if !isKnown {
		// Octopus answers the first version of the template for version 0, which is what an unknown version reads as.
		// Leave everything taken from the template unknown instead of planning values of an unrelated version.
		*step.Type = types.StringUnknown()
		markTemplateReferencesUnknown(step)
		*step.UnmanagedParameters = types.MapUnknown(types.StringType)
		*step.TemplateProperties = types.MapUnknown(types.StringType)

		diags.Append(plan.Set(ctx, model)...)
		return diags
	}

	diags.Append(validateTemplatedStepParameters(template, step.Parameters)...)
	diags.Append(validateTemplatedStepExecutionProperties(template, step.ExecutionProperties)...)
	if diags.HasError() {
		return diags
	}

	*step.UnmanagedParameters, diags = planUnmanagedParameters(template, step.Parameters)
	if diags.HasError() {
		return diags
	}

	*step.TemplateProperties, diags = planTemplateProperties(template, step.ExecutionProperties)
	if diags.HasError() {
		return diags
	}

	diags.Append(plan.Set(ctx, model)...)
	if diags.HasError() || plan.Raw.Equal(state.Raw) {
		return diags
	}

	// The step will be updated, and an update copies the type, packages and git dependencies of the template again.
	*step.Type = types.StringValue(template.ActionType)
	planTemplateReferences(template, step)

	diags.Append(plan.Set(ctx, model)...)
	return diags
}

// planTemplateReferences keeps the planned packages and git dependencies (carried over from the state) only when they
// are what the template holds. Otherwise they are unknown, because Octopus has the final say in what it stores.
func planTemplateReferences(template *actiontemplates.ActionTemplate, step templatedStepPlan) {
	if _, packages := mapPackageReferencesToState(copyActionTemplatePackages(template)); !packages.Equal(*step.Packages) {
		*step.Packages = types.MapUnknown(schemas.ProcessStepPackageReferenceObjectType())
	}

	if dependencies := mapGitDependenciesToState(copyActionTemplateGitDependencies(template)); !dependencies.Equal(*step.GitDependencies) {
		*step.GitDependencies = types.MapUnknown(schemas.ProcessStepGitDependencyObjectType())
	}
}

func markTemplateReferencesUnknown(step templatedStepPlan) {
	*step.Packages = types.MapUnknown(schemas.ProcessStepPackageReferenceObjectType())
	*step.GitDependencies = types.MapUnknown(schemas.ProcessStepGitDependencyObjectType())
}

func planUnmanagedParameters(template *actiontemplates.ActionTemplate, parameters types.Map) (types.Map, diag.Diagnostics) {
	if parameters.IsUnknown() {
		return types.MapUnknown(types.StringType), diag.Diagnostics{}
	}

	configured := parameters.Elements()
	unmanaged := make(map[string]attr.Value)
	for _, parameter := range template.Parameters {
		if _, exists := configured[parameter.Name]; exists {
			continue
		}

		// Not configured - add to unmanaged only if default value is not empty
		defaultValue := parameter.DefaultValue
		if defaultValue == nil {
			continue
		}

		if defaultValue.Value != "" || hasSensitiveDefault(parameter) {
			unmanaged[parameter.Name] = unmanagedParameterValue(parameter, *defaultValue)
		}
	}

	return types.MapValue(types.StringType, unmanaged)
}

func planTemplateProperties(template *actiontemplates.ActionTemplate, executionProperties types.Map) (types.Map, diag.Diagnostics) {
	if executionProperties.IsUnknown() {
		return types.MapUnknown(types.StringType), diag.Diagnostics{}
	}

	overrides := executionProperties.Elements()
	properties := make(map[string]attr.Value)
	for key, property := range template.Properties {
		if _, overridden := overrides[key]; !overridden {
			properties[key] = types.StringValue(property.Value)
		}
	}

	return types.MapValue(types.StringType, properties)
}

// validateTemplatedStepParameters rejects parameters which the template doesn't have. Such a parameter can't be written
// to the step, so terraform would report it as vanished after Octopus had already been changed.
func validateTemplatedStepParameters(template *actiontemplates.ActionTemplate, parameters types.Map) diag.Diagnostics {
	diags := diag.Diagnostics{}

	defined := make(map[string]bool, len(template.Parameters))
	names := make([]string, 0, len(template.Parameters))
	for _, parameter := range template.Parameters {
		defined[parameter.Name] = true
		names = append(names, fmt.Sprintf("%q", parameter.Name))
	}
	sort.Strings(names)

	available := "The template has no parameters."
	if len(names) > 0 {
		available = fmt.Sprintf("Parameters of the template (names are case sensitive): %s.", strings.Join(names, ", "))
	}

	for name := range parameters.Elements() {
		if !defined[name] {
			diags.AddAttributeError(
				path.Root("parameters").AtMapKey(name),
				"Unknown step template parameter",
				fmt.Sprintf("Version %d of the step template %q (%s) doesn't have a parameter named %q. %s", template.Version, template.Name, template.ID, name, available),
			)
		}
	}

	return diags
}

// validateTemplatedStepExecutionProperties rejects execution properties which the provider would overwrite or lose.
// A key naming a template parameter would be written after the parameter and as plain text, bypassing the
// encryption Octopus applies to Sensitive parameters. The template Id and Version keys are written by the provider
// after the merge, so a configured value for them would vanish from state and diff forever.
func validateTemplatedStepExecutionProperties(template *actiontemplates.ActionTemplate, executionProperties types.Map) diag.Diagnostics {
	diags := diag.Diagnostics{}
	if executionProperties.IsNull() || executionProperties.IsUnknown() {
		return diags
	}

	parameters := make(map[string]bool, len(template.Parameters))
	for _, parameter := range template.Parameters {
		parameters[parameter.Name] = true
	}

	keys := make([]string, 0, len(executionProperties.Elements()))
	for key := range executionProperties.Elements() {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		switch {
		case parameters[key]:
			diags.AddAttributeError(
				path.Root("execution_properties").AtMapKey(key),
				"Execution property names a template parameter",
				fmt.Sprintf("Version %d of the step template %q (%s) has a parameter named %q. Set it in 'parameters' instead: an 'execution_properties' entry with that key would be written as plain text after the parameter, bypassing the encryption Octopus applies to Sensitive parameters.", template.Version, template.Name, template.ID, key),
			)
		case key == "Octopus.Action.Template.Id" || key == "Octopus.Action.Template.Version":
			diags.AddAttributeError(
				path.Root("execution_properties").AtMapKey(key),
				"Reserved execution property",
				fmt.Sprintf("%q is maintained by the provider from 'template_id' and 'template_version'. Do not set it in 'execution_properties': the provider overwrites it, so the configured value would vanish from state and diff on every plan.", key),
			)
		}
	}
	return diags
}

// keepConfiguredEmptyValues adds configured empty values which Octopus didn't return. Octopus doesn't store a property
// without a value, so an empty (or null) value and a missing one mean the same.
func keepConfiguredEmptyValues(values map[string]attr.Value, configured map[string]types.String) {
	for key, value := range configured {
		if value.IsUnknown() || value.ValueString() != "" {
			continue
		}

		if current, exists := values[key]; !exists || current.Equal(types.StringValue("")) {
			values[key] = value
		}
	}
}
