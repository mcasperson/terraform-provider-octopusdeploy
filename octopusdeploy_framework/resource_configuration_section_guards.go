package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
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

// ValidateConfig refuses settings that Octopus does not accept together.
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
	for _, exclusion := range r.section.Exclusive {
		if configurationIsTrue(configured[exclusion.First]) && configurationIsTrue(configured[exclusion.Second]) {
			resp.Diagnostics.AddAttributeError(path.Root(exclusion.Second), fmt.Sprintf("Invalid %s settings", r.section.Title),
				fmt.Sprintf("%s and %s must not both be true. Octopus refuses that.", exclusion.First, exclusion.Second))
		}
	}
}

func configurationIsTrue(value tftypes.Value) bool {
	return value.Type() != nil && value.Equal(tftypes.NewValue(tftypes.Bool, true))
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
	r.warnAboutHiddenConfigurationSection(req.State.Raw, &resp.Diagnostics)
	r.warnAboutRemovedFeatures(configured, &resp.Diagnostics)
	r.warnAboutToggleDisabledSettings(configured, &resp.Diagnostics)
	r.warnAboutToggleRequiredSettings(configured, &resp.Diagnostics)
	r.warnAboutSwitchedOffSettings(configured, req.Plan.Raw, &resp.Diagnostics)
	r.warnAboutRemovedElements(req.Config.Raw, req.State.Raw, &resp.Diagnostics)
	r.reviewConfigurationSettings(configured, req.Plan.Raw, req.State.Raw, &resp.Diagnostics)
	r.warnAboutListSecretAddressMoves(req.Config.Raw, &resp.Diagnostics)

	planned, err := planConfigurationElementsByKey(r.section.Fields, req.Config.Raw, req.Plan.Raw, req.State.Raw)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("unable to plan %s settings", r.section.Title), err.Error())
		return
	}
	resp.Plan.Raw = planned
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
		setting, named := configured[switched.Setting]
		if !named {
			// An object setting counts as named when the configuration names any of its settings, which the configured
			// settings hold under the dotted path of each one.
			for name, value := range configured {
				if strings.HasPrefix(name, switched.Setting+".") {
					setting, named = value, true
					break
				}
			}
		}
		if !named || switched.IgnoreEmpty && setting.IsKnown() && configurationIsEmptyList(setting) {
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
		// Without an attribute path, which makes Terraform print the line of the configuration. That can hold a secret.
		diags.AddWarning(fmt.Sprintf("%s has no effect", switched.Setting),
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

// checkConfigurationSettingsExist refuses a setting that this version of Octopus does not have. Octopus answers every setting
// it has, with null for one that is not set, and ignores an unknown one in a write. An empty value asks for nothing.
func checkConfigurationSettingsExist(section schemas.ConfigurationSection, configured map[string]tftypes.Value, server map[string]any) error {
	var missing []string
	for _, field := range section.Fields {
		value, named := configured[field.Name]
		if _, found := server[field.JSON]; found || !named {
			continue
		}
		empty := value.Type().Is(tftypes.String) && value.Equal(tftypes.NewValue(tftypes.String, "")) ||
			value.Type().Is(tftypes.List{}) && value.IsKnown() && configurationIsEmptyList(value)
		if !empty {
			missing = append(missing, field.Name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("this version of Octopus does not have the setting %s. Remove it from the configuration, or upgrade Octopus", strings.Join(missing, ", "))
	}
	return nil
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

// checkConfigurationExclusions refuses a write in which two settings are on that Octopus does not accept together. Such a write
// must never be sent. Octopus stores the settings in its cache one by one until it finds the conflict, and a secret among them
// cannot be put back: see restoreConfigurationSection.
func checkConfigurationExclusions(section schemas.ConfigurationSection, configured map[string]tftypes.Value, body map[string]any) error {
	for _, exclusion := range section.Exclusive {
		first, _ := body[section.Field(exclusion.First).JSON].(bool)
		second, _ := body[section.Field(exclusion.Second).JSON].(bool)
		if first && second {
			return errors.New(configurationExclusionProblem(exclusion, configured))
		}
	}
	return nil
}

func configurationExclusionProblem(exclusion schemas.ConfigurationExclusion, configured map[string]tftypes.Value) string {
	problem := fmt.Sprintf("%s and %s must not both be true. Octopus refuses that.", exclusion.First, exclusion.Second)
	for _, name := range []string{exclusion.First, exclusion.Second} {
		if _, named := configured[name]; !named {
			problem += fmt.Sprintf(" The configuration leaves %s out, and it is on in Octopus. Set it to false in the same resource.", name)
		}
	}
	return problem
}

// checkConfigurationSecretAddress refuses to move a secret to another server when the configuration does not name it. Octopus
// keeps the stored one, and would send it to the new address. The secret and the address are settings by their dotted
// path, so a secret of a nested object works as well.
func (r *configurationSectionResource) checkConfigurationSecretAddress(configured map[string]tftypes.Value, server map[string]any, address string) error {
	secretAddress := r.section.SecretAddress
	if secretAddress == nil {
		return nil
	}
	if _, named := configured[secretAddress.Secret]; named {
		return nil
	}
	if _, claimed := r.Config.claimedConfigurationSetting(r.section, secretAddress.Secret); claimed {
		return nil
	}
	addressValue, _ := configurationMapValue(r.section, server, secretAddress.Address)
	before, _ := addressValue.(string)
	stored, _ := configurationMapValue(r.section, server, secretAddress.Secret)
	hasSecret, _ := configurationHasSecret(stored)
	if !hasSecret || strings.TrimSpace(before) == "" || address == "" || secretAddress.SameServer(before, address) {
		return nil
	}
	return fmt.Errorf("%s changes from %s to %s, which is another server, and the configuration does not name %s. Octopus would send the stored one to the new server. Set %s to the secret for the new server, or to \"\" to remove it",
		secretAddress.Address, before, address, secretAddress.Secret, secretAddress.Secret)
}

// configurationListSecretAddressMoves answers one message per element of a configured list whose address moves to
// another server while the configuration leaves the secret of that element out. Octopus matches the element by its
// key, keeps the stored secret for the write the provider sends when the configuration does not name the secret, and
// sends the secret to the address of the element, so the stored secret would follow the address to the new server.
func (r *configurationSectionResource) configurationListSecretAddressMoves(configured map[string]tftypes.Value, server map[string]any) []string {
	var problems []string
	for _, listSecret := range r.section.ListSecretAddresses {
		field := r.section.Field(listSecret.List)
		keyField, hasKey := configurationKeyField(field.Fields)
		secretField, hasSecretField := field.Field(listSecret.Secret)
		addressField, hasAddressField := field.Field(listSecret.Address)
		if field.Kind != schemas.ConfigurationObjectList || !hasKey || !hasSecretField || !hasAddressField || listSecret.SameServer == nil {
			continue
		}
		items, ok := configurationList(configured, listSecret.List)
		if !ok {
			// The configuration leaves the list out, so the elements Octopus holds are sent back unchanged.
			continue
		}
		storedItems, _ := server[field.JSON].([]any)
		for _, item := range items {
			attributes, err := configurationAttributes(item)
			if err != nil {
				continue
			}
			key, okKey := configurationItemKey(item, keyField)
			if !okKey {
				continue
			}
			stored := findConfigurationItem(storedItems, keyField, key)
			if stored == nil {
				continue // a new element holds nothing Octopus keeps
			}
			hasStoredSecret, reported := configurationHasSecret(stored[secretField.JSON])
			if !reported || !hasStoredSecret {
				continue // nothing is stored to move
			}
			before, _ := stored[addressField.JSON].(string)
			address, named := configurationNamedString(attributes[addressField.Name])
			if !named || address == "" || listSecret.SameServer(before, address) {
				continue // the address stays what Octopus holds, or names the same server
			}
			if _, named := configurationNamedString(attributes[secretField.Name]); named {
				continue // the configuration gives Octopus the secret for the new server, or "" to clear it
			}
			problems = append(problems, fmt.Sprintf("%s changes from %s to %s for the element %q, which is another server, and the configuration does not name %s. Octopus would send the stored one to the new server. Set %s to the secret for the new server, or to \"\" to remove it",
				listSecret.List+"."+listSecret.Address, before, address, key,
				listSecret.List+"."+listSecret.Secret, listSecret.List+"."+listSecret.Secret))
		}
	}
	return problems
}

// configurationNamedString answers a value the configuration names with a known string, and false for null and unknown.
func configurationNamedString(value tftypes.Value) (string, bool) {
	if value.Type() == nil || !value.IsKnown() || value.IsNull() {
		return "", false
	}
	var s string
	if err := value.As(&s); err != nil {
		return "", false
	}
	return s, true
}

// warnAboutListSecretAddressMoves says in the plan that an apply would be refused: an element of a list whose
// address moves to another server while the configuration leaves the secret of that element out.
func (r *configurationSectionResource) warnAboutListSecretAddressMoves(config tftypes.Value, diags *diag.Diagnostics) {
	if r.Config == nil || len(r.section.ListSecretAddresses) == 0 {
		return
	}
	configured, err := configurationConfiguredSettings(r.section.Fields, config)
	if err != nil {
		return
	}
	named := false
	for _, listSecret := range r.section.ListSecretAddresses {
		if items, ok := configurationList(configured, listSecret.List); ok && len(items) > 0 {
			named = true
		}
	}
	if !named {
		return
	}
	// Which elements hold a secret is only known from Octopus, so the section is read when an element could move.
	server, err := readConfigurationSection(r.Client, r.section)
	if err != nil {
		return
	}
	for _, problem := range r.configurationListSecretAddressMoves(configured, server) {
		// Without an attribute path, which makes Terraform print the line of the configuration. That can hold a secret.
		diags.AddWarning("The apply will be refused", problem+".")
	}
}

// configurationMapValue answers the value a setting names in a map keyed by the JSON names of the section, like what
// Octopus holds or what a write sends. The name is the dotted path of the setting, so "release_note_options.password"
// finds the password of the nested object, and false when the path names nothing.
func configurationMapValue(section schemas.ConfigurationSection, node map[string]any, name string) (any, bool) {
	fields := section.Fields
	parts := strings.Split(name, ".")
	for i, part := range parts {
		if node == nil {
			return nil, false
		}
		var field schemas.ConfigurationField
		var found bool
		for _, candidate := range fields {
			if candidate.Name == part {
				field, found = candidate, true
				break
			}
		}
		if !found {
			return nil, false
		}
		value, ok := node[field.JSON]
		if !ok {
			return nil, false
		}
		if i == len(parts)-1 {
			return value, true
		}
		if node, ok = value.(map[string]any); !ok {
			return nil, false
		}
		fields = field.Fields
	}
	return nil, false
}

// reviewConfigurationSettings warns about what the settings do together, including the ones that the configuration leaves out.
func (r *configurationSectionResource) reviewConfigurationSettings(configured map[string]tftypes.Value, plan, state tftypes.Value, diags *diag.Diagnostics) {
	if r.section.Review == nil && len(r.section.Exclusive) == 0 && r.section.SecretAddress == nil || r.Config == nil {
		return
	}
	planned, err := configurationAttributes(plan)
	if err != nil {
		return
	}

	// The state is as new as the refresh, so Octopus is only asked when there is none. The apply reports a failed read.
	var server map[string]any
	if state.IsNull() {
		if server, err = readConfigurationSection(r.Client, r.section); err != nil {
			return
		}
	}

	settings := schemas.ConfigurationSettings{Values: map[string]any{}, Named: map[string]bool{}}
	// A section with nested objects gives its Review the settings of those objects too, under the dotted path, because
	// a warning about what the settings do together can span the two, as the web portal's framing settings do.
	var fill func(fields []schemas.ConfigurationField, prefix string, plannedObject map[string]tftypes.Value, serverObject map[string]any)
	fill = func(fields []schemas.ConfigurationField, prefix string, plannedObject map[string]tftypes.Value, serverObject map[string]any) {
		for _, field := range fields {
			name := field.Name
			if prefix != "" {
				name = prefix + "." + field.Name
			}
			switch field.Kind {
			case schemas.ConfigurationString, schemas.ConfigurationBool:
				value, named := configured[name]
				settings.Named[name] = named
				if !named {
					value = plannedObject[field.Name]
					if claimed, found := r.Config.claimedConfigurationSetting(r.section, name); found {
						value, settings.Named[name] = claimed, true
					}
				}
				var effective any
				switch {
				case value.Type() != nil && value.IsKnown() && !value.IsNull():
					if effective, err = configurationJSONValue(value); err != nil {
						continue
					}
				case settings.Named[name]:
					continue
				case serverObject != nil:
					effective = serverObject[field.JSON]
				}
				if effective == nil && field.Kind == schemas.ConfigurationString {
					effective = ""
				}
				settings.Values[name] = effective
			case schemas.ConfigurationObject:
				serverChild, _ := serverObject[field.JSON].(map[string]any)
				plannedChild, _ := configurationAttributes(plannedObject[field.Name])
				fill(field.Fields, name, plannedChild, serverChild)
			}
		}
	}
	fill(r.section.Fields, "", planned, server)

	// None of these has an attribute path, which makes Terraform print the line of the configuration. That can hold a secret.
	for _, exclusion := range r.section.Exclusive {
		first, _ := settings.Bool(exclusion.First)
		second, _ := settings.Bool(exclusion.Second)
		if first && second {
			diags.AddWarning(fmt.Sprintf("Octopus will refuse these %s settings", r.section.Title),
				configurationExclusionProblem(exclusion, configured)+" Ignore this when another resource turns it off in the same apply.")
		}
	}
	if secretAddress := r.section.SecretAddress; secretAddress != nil && settings.Named[secretAddress.Address] {
		address, _ := settings.String(secretAddress.Address)
		if server == nil {
			attributes, _ := configurationAttributes(state)
			if before := attributes[secretAddress.Address]; before.Type() != nil && !before.Equal(tftypes.NewValue(tftypes.String, address)) {
				server, _ = readConfigurationSection(r.Client, r.section)
			}
		}
		if err := r.checkConfigurationSecretAddress(configured, server, address); err != nil {
			diags.AddWarning("The apply will be refused", err.Error()+".")
		}
	}
	if r.section.Review != nil {
		for _, warning := range r.section.Review(settings) {
			diags.AddWarning(warning.Summary, warning.Detail)
		}
	}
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
//
// A secret that was part of the write stays: Octopus does not return the old one, so it cannot be written again.
func (r *configurationSectionResource) restoreConfigurationSection(before map[string]any, sent map[string]any, writeError error) error {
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
	for _, field := range r.section.Fields {
		if secret, _ := sent[field.JSON].(map[string]any); field.Kind == schemas.ConfigurationSecret && secret["NewValue"] != nil {
			return fmt.Errorf("%w\n\nThe other settings were put back, but Octopus has probably replaced the stored %s with the one of this configuration. Write the one you need again", writeError, field.Name)
		}
	}
	return writeError
}

// configurationList answers the elements of a list attribute, and false when it is null or not known.
func configurationList(attributes map[string]tftypes.Value, name string) ([]tftypes.Value, bool) {
	value, ok := attributes[name]
	if !ok || !value.IsKnown() || value.IsNull() {
		return nil, false
	}
	var elements []tftypes.Value
	return elements, value.As(&elements) == nil
}

// planConfigurationElementsByKey corrects what is planned for the values that an element of a list leaves out. The plan
// modifiers take them from the state by position, so an element that is moved, or added in front of another one, showed the
// values of that other one. They come from the element with the same key, and are unknown for a new one.
func planConfigurationElementsByKey(fields []schemas.ConfigurationField, config, plan, state tftypes.Value) (tftypes.Value, error) {
	if state.IsNull() || !plan.IsKnown() || plan.IsNull() {
		return plan, nil
	}
	configured, configuredErr := configurationAttributes(config)
	planned, plannedErr := configurationAttributes(plan)
	stored, storedErr := configurationAttributes(state)
	if err := errors.Join(configuredErr, plannedErr, storedErr); err != nil {
		return plan, err
	}

	for _, field := range fields {
		keyField, hasKey := configurationKeyField(field.Fields)
		if field.Kind != schemas.ConfigurationObjectList || !hasKey {
			continue
		}
		configuredItems, hasConfigured := configurationList(configured, field.Name)
		plannedItems, hasPlanned := configurationList(planned, field.Name)
		if !hasConfigured || !hasPlanned || len(configuredItems) != len(plannedItems) {
			continue
		}
		storedItems, _ := configurationList(stored, field.Name)

		items := make([]tftypes.Value, len(plannedItems))
		for i, item := range plannedItems {
			known := tftypes.Value{}
			if key, ok := configurationItemKey(configuredItems[i], keyField); ok {
				known = findConfigurationValue(storedItems, keyField, key)
			}
			corrected, err := planOmittedConfigurationValues(configuredItems[i], item, known)
			if err != nil {
				return plan, err
			}
			items[i] = corrected
		}
		planned[field.Name] = tftypes.NewValue(planned[field.Name].Type(), items)
	}
	return tftypes.NewValue(plan.Type(), planned), nil
}

func planOmittedConfigurationValues(config, plan, state tftypes.Value) (tftypes.Value, error) {
	if !config.IsKnown() || !plan.IsKnown() || plan.IsNull() || !plan.Type().Is(tftypes.Object{}) {
		return plan, nil
	}
	configured, configuredErr := configurationAttributes(config)
	planned, plannedErr := configurationAttributes(plan)
	stored, storedErr := configurationAttributes(state)
	if err := errors.Join(configuredErr, plannedErr, storedErr); err != nil {
		return plan, err
	}
	for name, value := range planned {
		before, found := stored[name]
		switch {
		case !configured[name].IsNull():
			corrected, err := planOmittedConfigurationValues(configured[name], value, before)
			if err != nil {
				return plan, err
			}
			planned[name] = corrected
		case value.IsKnown() && value.IsNull():
			// A secret, which is not computed.
		case found:
			planned[name] = before
		default:
			planned[name] = tftypes.NewValue(value.Type(), tftypes.UnknownValue)
		}
	}
	return tftypes.NewValue(plan.Type(), planned), nil
}

// warnAboutRemovedElements says which elements of a list disappear from Octopus without the plan showing it: all that are
// not configured when the resource is created, and the secret of one whose key is changed.
func (r *configurationSectionResource) warnAboutRemovedElements(config, state tftypes.Value, diags *diag.Diagnostics) {
	configured, err := configurationAttributes(config)
	if err != nil || r.Config == nil {
		return
	}
	stored, err := configurationAttributes(state)
	if err != nil {
		return
	}

	for _, field := range r.section.Fields {
		keyField, hasKey := configurationKeyField(field.Fields)
		items, named := configurationList(configured, field.Name)
		if field.Kind != schemas.ConfigurationObjectList || !hasKey || !named {
			continue
		}
		keys, known := configurationKeys(items, keyField)
		if !known {
			continue
		}

		// The state is as new as the refresh, so Octopus is only asked when something is removed.
		creates := state.IsNull()
		if !creates {
			storedItems, _ := configurationList(stored, field.Name)
			storedKeys, _ := configurationKeys(storedItems, keyField)
			if len(configurationMissingKeys(storedKeys, keys, keyField)) == 0 {
				continue
			}
		}
		server, err := readConfigurationSection(r.Client, r.section)
		if err != nil {
			continue
		}
		held, _ := server[field.JSON].([]any)
		var heldKeys, withSecret []string
		for _, item := range held {
			object, _ := item.(map[string]any)
			key, _ := object[keyField.JSON].(string)
			heldKeys = append(heldKeys, key)
			for _, secret := range field.Fields {
				if hasSecret, reported := configurationHasSecret(object[secret.JSON]); secret.Kind == schemas.ConfigurationSecret && reported && hasSecret {
					withSecret = append(withSecret, key)
					break
				}
			}
		}

		if creates {
			if removed := configurationMissingKeys(heldKeys, keys, keyField); len(removed) > 0 {
				diags.AddWarning(fmt.Sprintf("%s in Octopus will be removed", field.Name),
					fmt.Sprintf("Octopus already holds %s that the configuration does not name, and this apply removes them together with their secrets: %s. Import the settings with the ID %q to see them in the plan.", field.Name, quotedConfigurationKeys(removed), r.section.ID))
			}
			continue
		}

		losing := configurationMissingKeys(withSecret, keys, keyField)
		if len(losing) == 0 {
			continue
		}
		for _, key := range configurationMissingKeys(keys, heldKeys, keyField) {
			attributes, err := configurationAttributes(findConfigurationValue(items, keyField, key))
			if err != nil {
				continue
			}
			for _, secret := range field.Fields {
				if secret.Kind == schemas.ConfigurationSecret && attributes[secret.Name].IsNull() {
					diags.AddWarning(fmt.Sprintf("%s is not kept", secret.Name),
						fmt.Sprintf("%q is new, so it starts without a %s. This apply removes %s together with the stored secrets. If you changed the %s of an existing element, set %s as well.", key, secret.Name, quotedConfigurationKeys(losing), keyField.Name, secret.Name))
				}
			}
		}
	}
}

// configurationKeys answers the keys of the elements of a list, and false when one of them is not known yet.
func configurationKeys(items []tftypes.Value, keyField schemas.ConfigurationField) ([]string, bool) {
	keys := make([]string, 0, len(items))
	known := true
	for _, item := range items {
		if key, ok := configurationItemKey(item, keyField); ok {
			keys = append(keys, key)
		} else {
			known = false
		}
	}
	return keys, known
}

// configurationMissingKeys answers which of keys are not among others.
func configurationMissingKeys(keys []string, others []string, keyField schemas.ConfigurationField) []string {
	var missing []string
	for _, key := range keys {
		if !slices.ContainsFunc(others, func(other string) bool { return keyField.SameKey(key, other) }) {
			missing = append(missing, key)
		}
	}
	return missing
}

func quotedConfigurationKeys(keys []string) string {
	quoted := make([]string, len(keys))
	for i, key := range keys {
		quoted[i] = fmt.Sprintf("%q", key)
	}
	return strings.Join(quoted, ", ")
}

// configurationHasSecret answers whether Octopus holds a secret, and whether it says so.
func configurationHasSecret(raw any) (hasSecret bool, reported bool) {
	object, _ := raw.(map[string]any)
	hasSecret, reported = object["HasValue"].(bool)
	return hasSecret, reported
}

// forgetChangedConfigurationSecrets answers the state without the secrets that Octopus no longer holds, and without the ""
// of a secret that it holds again. Octopus never returns a secret, but it says whether there is one, and the next plan then
// writes the configured value.
func forgetChangedConfigurationSecrets(fields []schemas.ConfigurationField, server map[string]any, state tftypes.Value) (tftypes.Value, error) {
	attributes, err := configurationAttributes(state)
	if err != nil || len(attributes) == 0 {
		return state, err
	}

	for _, field := range fields {
		value, ok := attributes[field.Name]
		if !ok || !value.IsKnown() || value.IsNull() {
			continue
		}
		switch field.Kind {
		case schemas.ConfigurationSecret:
			hasSecret, reported := configurationHasSecret(server[field.JSON])
			if reported && hasSecret == value.Equal(tftypes.NewValue(tftypes.String, "")) {
				attributes[field.Name] = tftypes.NewValue(value.Type(), nil)
			}
		case schemas.ConfigurationObject:
			object, _ := server[field.JSON].(map[string]any)
			if attributes[field.Name], err = forgetChangedConfigurationSecrets(field.Fields, object, value); err != nil {
				return state, err
			}
		case schemas.ConfigurationObjectList:
			keyField, hasKey := configurationKeyField(field.Fields)
			items, _ := configurationList(attributes, field.Name)
			held, _ := server[field.JSON].([]any)
			if !hasKey {
				continue
			}
			for i, item := range items {
				key, _ := configurationItemKey(item, keyField)
				if items[i], err = forgetChangedConfigurationSecrets(field.Fields, findConfigurationItem(held, keyField, key), item); err != nil {
					return state, err
				}
			}
			attributes[field.Name] = tftypes.NewValue(value.Type(), items)
		}
	}
	return tftypes.NewValue(state.Type(), attributes), nil
}
