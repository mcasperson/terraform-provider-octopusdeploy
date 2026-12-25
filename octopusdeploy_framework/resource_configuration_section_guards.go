package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var _ resource.ResourceWithValidateConfig = &configurationSectionResource{}
var _ resource.ResourceWithModifyPlan = &configurationSectionResource{}

// configurationConfiguredKey is where the private state holds the names of the settings that the configuration named in
// the last apply.
const configurationConfiguredKey = "configured_settings"

type configurationPrivateState interface {
	SetKey(ctx context.Context, key string, value []byte) diag.Diagnostics
}

// ValidateConfig refuses two settings that Octopus does not accept together.
func (r *configurationSectionResource) ValidateConfig(_ context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	configured, err := configurationAttributes(req.Config.Raw)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("unable to validate %s settings", r.section.Title), err.Error())
		return
	}
	for _, order := range r.section.Ordered {
		body := map[string]any{}
		for _, name := range []string{order.Lower, order.Upper} {
			if value, ok := configured[name]; ok && value.IsKnown() && !value.IsNull() {
				if number, err := configurationJSONValue(value); err == nil {
					body[r.section.Field(name).JSON] = number
				}
			}
		}
		if err := checkConfigurationOrder(r.section, body); err != nil {
			resp.Diagnostics.AddAttributeError(path.Root(order.Lower), fmt.Sprintf("Invalid %s settings", r.section.Title), err.Error())
		}
	}
}

// ModifyPlan refuses two resources that disagree, and warns about a setting that is no longer in the configuration. It
// stays in effect in Octopus, and the plan does not show it.
func (r *configurationSectionResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	configured, err := configurationConfiguredSettings(r.section.Fields, req.Config.Raw)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("unable to plan %s settings", r.section.Title), err.Error())
		return
	}
	if r.Config != nil {
		if err := r.claimConfigurationSettings(configured); err != nil {
			resp.Diagnostics.AddError(fmt.Sprintf("conflicting %s settings", r.section.Title), err.Error())
			return
		}
	}
	r.warnAboutSwitchedOffSettings(configured, req.Plan.Raw, &resp.Diagnostics)
	if req.State.Raw.IsNull() {
		return
	}

	stored, diags := req.Private.GetKey(ctx, configurationConfiguredKey)
	resp.Diagnostics.Append(diags...)
	var before []string
	if len(stored) == 0 || json.Unmarshal(stored, &before) != nil {
		return
	}

	if removed := configurationRemovedSettings(before, configured); len(removed) > 0 {
		resp.Diagnostics.AddWarning(fmt.Sprintf("%s settings that are no longer managed stay in effect", r.section.Title),
			fmt.Sprintf("%s: removed from the configuration, but Octopus keeps the value. To change it, set the attribute to the value you want, such as [] or \"\" to clear it, and apply before you remove it. Ignore this when another resource manages the setting now. The warning ends when this resource is next updated.", strings.Join(removed, ", ")))
	}
}

// warnAboutSwitchedOffSettings says that a setting the configuration names does nothing, because the one that turns it on
// is off. When the configuration leaves that one out, nothing else in the plan shows it.
func (r *configurationSectionResource) warnAboutSwitchedOffSettings(configured map[string]tftypes.Value, plan tftypes.Value, diags *diag.Diagnostics) {
	planned, err := configurationAttributes(plan)
	if err != nil {
		return
	}

	for _, switched := range r.section.Switched {
		if _, named := configured[switched.Setting]; !named {
			continue
		}

		_, configuresSwitch := configured[switched.Switch]
		value := planned[switched.Switch]
		var on bool
		switch {
		case value.IsKnown() && !value.IsNull():
			if value.As(&on) != nil {
				continue
			}
		case configuresSwitch || r.Config == nil:
			continue
		default:
			// The resource is not created yet, so only Octopus knows. The apply reports a failed read.
			server, err := readConfigurationSection(r.Client, r.section)
			if err != nil {
				continue
			}
			held, known := server[r.section.Field(switched.Switch).JSON].(bool)
			on = held || !known
		}
		if on {
			continue
		}

		advice := "Set " + switched.Switch + " to true to use it."
		if !configuresSwitch {
			if claimed, found := r.Config.claimedConfigurationSetting(r.section, switched.Switch); found && claimed.Equal(tftypes.NewValue(tftypes.Bool, true)) {
				continue
			}
			advice = "The configuration leaves " + switched.Switch + " out, and it is off in Octopus. Set it to true. Ignore this when another resource does that in the same apply."
		}
		diags.AddAttributeWarning(path.Root(switched.Setting), fmt.Sprintf("%s has no effect", switched.Setting),
			fmt.Sprintf("%s is off: %s. %s", switched.Switch, switched.Consequence, advice))
	}
}

// rememberConfiguredSettings stores which settings the configuration names, for ModifyPlan.
func (r *configurationSectionResource) rememberConfiguredSettings(ctx context.Context, config tftypes.Value, private configurationPrivateState) diag.Diagnostics {
	var diags diag.Diagnostics
	configured, err := configurationConfiguredSettings(r.section.Fields, config)
	if err != nil {
		diags.AddError(fmt.Sprintf("unable to record %s settings", r.section.Title), err.Error())
		return diags
	}
	names := make([]string, 0, len(configured))
	for name := range configured {
		names = append(names, name)
	}
	sort.Strings(names)
	encoded, err := json.Marshal(names)
	if err != nil {
		diags.AddError(fmt.Sprintf("unable to record %s settings", r.section.Title), err.Error())
		return diags
	}
	return private.SetKey(ctx, configurationConfiguredKey, encoded)
}

// configurationConfiguredSettings answers the settings a configuration names, by dotted path. The settings of a nested
// object count one by one, and a list as a whole.
func configurationConfiguredSettings(fields []schemas.ConfigurationField, config tftypes.Value) (map[string]tftypes.Value, error) {
	attributes, err := configurationAttributes(config)
	if err != nil {
		return nil, err
	}
	settings := map[string]tftypes.Value{}
	for _, field := range fields {
		value, ok := attributes[field.Name]
		if !ok || value.IsNull() {
			continue
		}
		if field.Kind != schemas.ConfigurationObject || !value.IsKnown() {
			settings[field.Name] = value
			continue
		}
		nested, err := configurationConfiguredSettings(field.Fields, value)
		if err != nil {
			return nil, err
		}
		for name, nestedValue := range nested {
			settings[field.Name+"."+name] = nestedValue
		}
	}
	return settings, nil
}

func configurationRemovedSettings(before []string, configured map[string]tftypes.Value) []string {
	var removed []string
	for _, name := range before {
		found := false
		// An object that is not known yet is named itself, instead of its settings.
		for parent := name; !found && parent != ""; {
			_, found = configured[parent]
			cut := strings.LastIndex(parent, ".")
			if cut < 0 {
				break
			}
			parent = parent[:cut]
		}
		if !found {
			removed = append(removed, name)
		}
	}
	return removed
}

// checkConfigurationOrder refuses a write that Octopus would refuse. It matters that such a write is never sent: see
// restoreConfigurationSection.
func checkConfigurationOrder(section schemas.ConfigurationSection, body map[string]any) error {
	for _, order := range section.Ordered {
		lower, hasLower := configurationNumber(body[section.Field(order.Lower).JSON])
		upper, hasUpper := configurationNumber(body[section.Field(order.Upper).JSON])
		if hasLower && hasUpper && lower.Cmp(upper) > 0 {
			return fmt.Errorf("%s (%s) must not be larger than %s (%s). A value that the configuration leaves out is the one Octopus holds, so set both in the same resource",
				order.Lower, lower.Text('f', 0), order.Upper, upper.Text('f', 0))
		}
	}
	return nil
}

// claimConfigurationSettings refuses two resources that give one setting different values. They would otherwise undo each
// other in every apply, without an error. A value that is not known yet is claimed when it is written.
func (r *configurationSectionResource) claimConfigurationSettings(settings map[string]tftypes.Value) error {
	for name, value := range settings {
		if !value.IsFullyKnown() {
			continue
		}
		claimed, found := r.Config.configurationClaims.LoadOrStore(configurationClaimKey(r.section, name), value)
		if found && !claimed.(tftypes.Value).Equal(value) {
			return fmt.Errorf("another resource gives %s a different value. There is only one set of %s settings per Octopus Server, so let one resource manage this setting", name, r.section.Title)
		}
	}
	return nil
}

func configurationClaimKey(section schemas.ConfigurationSection, name string) string {
	return section.GetWritePath() + " " + name
}

// claimedConfigurationSetting answers the value that a resource in this run gives a setting.
func (c *Config) claimedConfigurationSetting(section schemas.ConfigurationSection, name string) (tftypes.Value, bool) {
	if c == nil {
		return tftypes.Value{}, false
	}
	claimed, found := c.configurationClaims.Load(configurationClaimKey(section, name))
	if !found {
		return tftypes.Value{}, false
	}
	return claimed.(tftypes.Value), true
}

// restoreConfigurationSection undoes what a refused write left behind. Octopus applies a write to its cached settings
// before it has checked all of it, so a refused one can take effect until the settings are written again or Octopus
// restarts, and nothing is audited. before is what Octopus held.
func (r *configurationSectionResource) restoreConfigurationSection(before map[string]any, writeError error) error {
	var apiError *core.APIError
	if r.section.WriteFieldsOnly || !errors.As(writeError, &apiError) {
		return writeError
	}

	left, err := readConfigurationSection(r.Client, r.section)
	if err == nil {
		if reflect.DeepEqual(left, before) {
			return writeError
		}
		var body map[string]any
		if body, err = expandConfigurationSection(r.section, tftypes.Value{}, before); err == nil {
			err = writeConfigurationSection(r.Client, r.section, body)
		}
	}
	if err != nil {
		return fmt.Errorf("%w\n\nOctopus can have applied some of the refused settings, and they could not be put back: %s. Check the %s settings in Octopus", writeError, err, r.section.Title)
	}
	return writeError
}
