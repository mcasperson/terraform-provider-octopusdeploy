package octopusdeploy_framework

import (
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// isSensitiveTemplateParameter reports whether the values of a step template parameter are secrets.
func isSensitiveTemplateParameter(parameter actiontemplates.ActionTemplateParameter) bool {
	if parameter.DisplaySettings["Octopus.ControlType"] == "Sensitive" {
		return true
	}
	return parameter.DefaultValue != nil && parameter.DefaultValue.IsSensitive
}

// isSecretParameterValue reports whether a value of the parameter has to be encrypted by Octopus. A value bound to a
// variable names a secret, but isn't one: Octopus keeps it as plain text, as it does for a value set in its portal.
func isSecretParameterValue(parameter actiontemplates.ActionTemplateParameter, value string) bool {
	return isSensitiveTemplateParameter(parameter) && !isVariableBinding(value)
}

func newTemplateParameterValue(parameter actiontemplates.ActionTemplateParameter, value string) core.PropertyValue {
	return core.NewPropertyValue(value, isSecretParameterValue(parameter, value))
}

// readConfiguredParameter answers the value of a parameter the configuration sets, and false when the state must not
// hold it, which makes the next plan write the configured value again.
func readConfiguredParameter(parameter actiontemplates.ActionTemplateParameter, stored core.PropertyValue, configured types.String) (types.String, bool) {
	if !isSecretParameterValue(parameter, configured.ValueString()) {
		// Octopus never returns a secret, so all there is to see is that it holds one instead of the configured text
		return types.StringValue(stored.Value), !stored.IsSensitive || !isSensitiveTemplateParameter(parameter)
	}

	if !stored.IsSensitive {
		// Earlier versions of the provider sent secrets as plain text. A plan that shows no change would leave them so.
		return types.StringValue(stored.Value), isVariableBinding(stored.Value)
	}

	hasSecret := stored.SensitiveValue != nil && stored.SensitiveValue.HasValue
	if configured.ValueString() == "" {
		// Octopus replaces an empty secret with the default of the template
		return configured, !hasSecret || hasSensitiveDefault(parameter)
	}

	return configured, hasSecret
}

// unmanagedParameterValue answers what the state holds for a parameter the configuration leaves out. It must never be
// a secret, because the attribute isn't sensitive.
func unmanagedParameterValue(parameter actiontemplates.ActionTemplateParameter, value core.PropertyValue) types.String {
	if value.IsSensitive || isSecretParameterValue(parameter, value.Value) {
		return types.StringValue("")
	}
	return types.StringValue(value.Value)
}

func hasSensitiveDefault(parameter actiontemplates.ActionTemplateParameter) bool {
	value := parameter.DefaultValue
	return value != nil && value.IsSensitive && value.SensitiveValue != nil && value.SensitiveValue.HasValue
}

// useTemplateSecretDefaults makes Octopus take the secrets the configuration leaves out from the template. The provider
// can't read them, and telling Octopus to keep the stored value would keep a secret that was removed from the
// configuration. Octopus only fills in defaults of the latest version, so with an older one the stored value has to stay.
func useTemplateSecretDefaults(client *client.Client, spaceID string, template *actiontemplates.ActionTemplate, properties map[string]core.PropertyValue) diag.Diagnostics {
	diags := diag.Diagnostics{}

	var defaults []string
	for _, parameter := range template.Parameters {
		value, exists := properties[parameter.Name]
		if exists && hasSensitiveDefault(parameter) && value.IsSensitive && value.SensitiveValue != nil && value.SensitiveValue.HasValue && value.SensitiveValue.NewValue == nil {
			defaults = append(defaults, parameter.Name)
		}
	}
	if len(defaults) == 0 {
		return diags
	}

	latest, err := actiontemplates.GetByID(client, spaceID, template.GetID())
	if err != nil {
		diags.AddError("Unable to load template", err.Error())
		return diags
	}

	if latest.Version != template.Version {
		diags.AddAttributeWarning(path.Root("parameters"), "Secret default of an older step template version",
			fmt.Sprintf("The step uses version %d of the step template %q, and Octopus only supplies secret defaults of the latest version (%d). These parameters keep the secret the step already has, or have none: %s. Set them in 'parameters' to be sure of their value.", template.Version, template.Name, latest.Version, strings.Join(defaults, ", ")))
		return diags
	}

	for _, name := range defaults {
		delete(properties, name)
	}
	return diags
}
