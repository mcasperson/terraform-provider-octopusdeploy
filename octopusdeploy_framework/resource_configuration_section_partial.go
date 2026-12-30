package octopusdeploy_framework

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// This file holds what is special about a section that a feature toggle can hide, or that is written field by field.

const configurationFieldWriteAttempts = 5

// configurationFieldSettleTime is how long an overlapping write of another client gets before the settings are read again.
var configurationFieldSettleTime = 500 * time.Millisecond

// writeChangedConfigurationFields sends the managed fields whose value differs from the one in Octopus. Octopus records when
// a deprecated feature was last enabled, and every write of true sets that date again, also when it was true already.
//
// Octopus does not notice that two writes overlap: both succeed, and the last one puts back what the other one changed. So
// the settings are read again, and a change that was lost is repeated. The fields that others manage are never sent.
func (r *configurationSectionResource) writeChangedConfigurationFields(ctx context.Context, managed tftypes.Value, server map[string]any) (map[string]any, error) {
	for attempt := 0; ; attempt++ {
		body, err := expandConfigurationSection(r.section, managed, server)
		if err != nil {
			return nil, err
		}
		var changed []string
		for _, field := range r.section.Fields {
			value, managed := body[field.JSON]
			if !managed {
				continue
			}
			held := server[field.JSON]
			if field.ReadSubField != "" {
				object, _ := held.(map[string]any)
				held = object[field.ReadSubField]
			}
			if held == nil {
				return nil, fmt.Errorf("this version of Octopus does not have the setting %s. Remove it from the configuration", field.Name)
			}
			if held == value {
				delete(body, field.JSON)
				continue
			}
			changed = append(changed, field.Name)
		}
		if len(changed) == 0 {
			return server, nil
		}
		if attempt == configurationFieldWriteAttempts {
			return nil, fmt.Errorf("Octopus accepted the new value of %s %d times, but it was changed back each time. Another client, such as a second Terraform run, writes these settings at the same moment", strings.Join(changed, ", "), attempt)
		}

		if err := writeConfigurationSection(r.Client, r.section, body); err != nil {
			return nil, explainHiddenConfigurationSection(r.section, err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(configurationFieldSettleTime):
		}
		if server, err = readConfigurationSection(r.Client, r.section); err != nil {
			return nil, err
		}
	}
}

func configurationSectionNotFound(err error) bool {
	var apiError *core.APIError
	return errors.As(err, &apiError) && apiError.StatusCode == http.StatusNotFound
}

// explainHiddenConfigurationSection replaces the empty 404 that Octopus answers while the feature toggle is off.
func explainHiddenConfigurationSection(section schemas.ConfigurationSection, err error) error {
	if section.FeatureToggle == "" || !configurationSectionNotFound(err) {
		return err
	}
	return fmt.Errorf("this Octopus Server does not offer the %s settings. Its feature toggle '%s' has to be enabled, or this version of Octopus does not have them", section.Title, section.FeatureToggle)
}

// configurationSectionSwitchedOff says whether Octopus lists the feature toggle of a section as disabled. The settings still
// exist then, but Octopus answers 404 for them.
func (r *configurationSectionResource) configurationSectionSwitchedOff() bool {
	if r.section.FeatureToggle == "" || r.Config == nil {
		return false
	}
	enabled, listed := r.Config.FeatureToggles[r.section.FeatureToggle]
	return listed && !enabled
}

// readHiddenConfigurationSection decides what a 404 means. While the feature toggle is off, the settings stay in the state.
// The next plan would otherwise create them again, and that fails.
func (r *configurationSectionResource) readHiddenConfigurationSection(ctx context.Context, state tftypes.Value, resp *resource.ReadResponse) {
	if !r.configurationSectionSwitchedOff() {
		resp.State.RemoveResource(ctx)
		return
	}

	summary := fmt.Sprintf("the %s settings can't be read", r.section.Title)
	reason := fmt.Sprintf("The feature toggle '%s' is disabled in Octopus, which hides the settings.", r.section.FeatureToggle)
	attributes, err := configurationAttributes(state)
	if err != nil {
		resp.Diagnostics.AddError(summary, err.Error())
		return
	}
	for name, value := range attributes {
		if name != "id" && !value.IsNull() {
			resp.Diagnostics.AddWarning(summary, reason+" The state keeps the values of the last refresh, and a change to them can't be applied until the toggle is enabled again.")
			return
		}
	}
	// An import only has the ID.
	resp.Diagnostics.AddError(summary, reason+" Enable it before the import.")
}

// warnAboutHiddenConfigurationSection says while planning that the settings can't be created. An error would also block
// terraform destroy, which makes a normal plan first.
func (r *configurationSectionResource) warnAboutHiddenConfigurationSection(state tftypes.Value, diags *diag.Diagnostics) {
	if state.IsNull() && r.configurationSectionSwitchedOff() {
		diags.AddWarning(fmt.Sprintf("the %s settings can't be applied", r.section.Title),
			fmt.Sprintf("The feature toggle '%s' is disabled in Octopus, so the apply of %s will fail.", r.section.FeatureToggle, util.GetTypeName(r.section.ResourceName)))
	}
}

// warnAboutRemovedFeatures says that a setting turns on a feature that this version of Octopus no longer has.
func (r *configurationSectionResource) warnAboutRemovedFeatures(configured map[string]tftypes.Value, diags *diag.Diagnostics) {
	if r.Config == nil {
		return
	}
	for _, field := range r.section.Fields {
		value, named := configured[field.Name]
		if field.RemovedIn == "" || !named || !value.Equal(tftypes.NewValue(tftypes.Bool, true)) || !r.Config.IsVersionSameOrGreaterThan(field.RemovedIn) {
			continue
		}
		diags.AddWarning(fmt.Sprintf("%s has no effect", field.Name),
			fmt.Sprintf("Octopus removed this feature in version %s, and this server runs %s. Octopus stores the setting, but it does not bring the feature back. Set it to false, or remove it.", field.RemovedIn, r.Config.OctopusVersion))
	}
}

// warnAboutToggleDisabledSettings says that a setting does nothing, because a feature toggle the server has enabled
// overrides it. The toggle is not a setting of the section, so nothing else in the plan shows the override.
func (r *configurationSectionResource) warnAboutToggleDisabledSettings(configured map[string]tftypes.Value, diags *diag.Diagnostics) {
	if r.Config == nil {
		return
	}
	for _, field := range r.section.Fields {
		value, named := configured[field.Name]
		if field.DisabledByToggle == "" || !named || !configurationToggleOverridesValue(field, value) {
			continue
		}
		if enabled, listed := r.Config.FeatureToggles[field.DisabledByToggle]; !listed || !enabled {
			continue
		}
		diags.AddWarning(fmt.Sprintf("%s has no effect", field.Name),
			fmt.Sprintf("The feature toggle '%s' is enabled in Octopus and overrides this setting, so its value does nothing. %s",
				field.DisabledByToggle, configurationToggleOverrideAdvice(field)))
	}
}

// configurationToggleOverridesValue says whether a configured value is the one that the field's DisabledByToggle feature
// toggle overrides. A ConfigurationBool is overridden while it is true; a ConfigurationString by the value
// DisabledByToggleValue names, so a setting that holds the value the toggle forces itself is not reported.
func configurationToggleOverridesValue(field schemas.ConfigurationField, value tftypes.Value) bool {
	if field.Kind == schemas.ConfigurationString {
		return field.DisabledByToggleValue != "" && value.Equal(tftypes.NewValue(tftypes.String, field.DisabledByToggleValue))
	}
	return value.Equal(tftypes.NewValue(tftypes.Bool, true))
}

// configurationToggleOverrideAdvice answers what to do instead of the overridden value.
func configurationToggleOverrideAdvice(field schemas.ConfigurationField) string {
	if field.Kind != schemas.ConfigurationString {
		return "Set it to false, or remove it."
	}
	var others []string
	for _, value := range field.OneOf {
		if value != field.DisabledByToggleValue {
			others = append(others, value)
		}
	}
	if len(others) == 0 {
		return "Remove it from the configuration."
	}
	quoted := make([]string, len(others))
	for index, value := range others {
		quoted[index] = "`" + value + "`"
	}
	return "Set it to " + strings.Join(quoted, ", ") + ", or remove it."
}

// warnAboutToggleRequiredSettings says that a setting does nothing, because the feature toggle the feature runs behind
// is disabled on the server: the feature needs the toggle and the setting both on. The toggle is not a setting of the
// section, so nothing else in the plan shows it.
func (r *configurationSectionResource) warnAboutToggleRequiredSettings(configured map[string]tftypes.Value, diags *diag.Diagnostics) {
	if r.Config == nil {
		return
	}
	for _, field := range r.section.Fields {
		value, named := configured[field.Name]
		if field.RequiresToggle == "" || !named || !value.Equal(tftypes.NewValue(tftypes.Bool, true)) {
			continue
		}
		if enabled, listed := r.Config.FeatureToggles[field.RequiresToggle]; !listed || enabled {
			continue
		}
		diags.AddWarning(fmt.Sprintf("%s has no effect", field.Name),
			fmt.Sprintf("The feature toggle '%s' is disabled in Octopus, and the feature runs only while its toggle and this setting are both on, so the setting does nothing. Enable the toggle, or set %s to false.", field.RequiresToggle, field.Name))
	}
}
