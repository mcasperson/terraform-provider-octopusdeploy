package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// configurationSectionResource manages one server-wide settings singleton
// described by a schemas.ConfigurationSection. Every section works the same
// way, so one implementation serves them all:
//
//   - Octopus deserialises a write into the section's full type, so anything
//     missing from the body is reset. A write therefore reads the section,
//     applies the planned values to it, and sends the whole of it back.
//   - Secrets are SensitiveValues. Octopus keeps the stored secret for
//     {"HasValue": true} without a NewValue, clears it for {"HasValue": false},
//     and never answers its content, so the state keeps what was configured.
//   - A setting the configuration leaves out is planned as the state holds it,
//     which can be out of date. It is not written, so that a change made
//     elsewhere, or by another resource for the same section, survives.
//   - Elements of a list of objects (integration connections) carry an Id
//     Octopus assigns. Configured elements are matched to stored ones by their
//     key field, so that each keeps its Id and secrets.
type configurationSectionResource struct {
	*Config
	section schemas.ConfigurationSection
}

var _ resource.ResourceWithImportState = &configurationSectionResource{}

func newConfigurationSectionResource(section schemas.ConfigurationSection) func() resource.Resource {
	return func() resource.Resource {
		return &configurationSectionResource{section: section}
	}
}

func (r *configurationSectionResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(r.section.ResourceName)
}

func (r *configurationSectionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = r.section.GetResourceSchema()
}

func (r *configurationSectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *configurationSectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != r.section.ID {
		resp.Diagnostics.AddError(
			fmt.Sprintf("unexpected ID for %s settings", r.section.Title),
			fmt.Sprintf("There is only one set of %s settings per Octopus Server. Import them with the ID %q.", r.section.Title, r.section.ID),
		)
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *configurationSectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, r.section.Title)

	state, err := r.write(ctx, req.Config.Raw, req.Plan.Raw, resp.State.Schema.Type().TerraformType(ctx))
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("unable to write %s settings", r.section.Title), err.Error())
		return
	}
	resp.State.Raw = state
	resp.Diagnostics.Append(r.rememberConfiguredSettings(ctx, req.Config.Raw, resp.Private)...)
}

func (r *configurationSectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	server, err := readConfigurationSection(r.Client, r.section)
	if err != nil {
		if configurationSectionNotFound(err) {
			r.readHiddenConfigurationSection(ctx, req.State.Raw, resp)
			return
		}
		resp.Diagnostics.AddError(fmt.Sprintf("unable to read %s settings", r.section.Title), err.Error())
		return
	}

	prior, err := forgetChangedConfigurationSecrets(r.section.Fields, server, req.State.Raw)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("unable to read %s settings", r.section.Title), err.Error())
		return
	}
	state, err := flattenConfigurationSection(r.section, resp.State.Schema.Type().TerraformType(ctx), server, prior)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("unable to read %s settings", r.section.Title), err.Error())
		return
	}
	resp.State.Raw = state
}

func (r *configurationSectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, r.section.Title)

	state, err := r.write(ctx, req.Config.Raw, req.Plan.Raw, resp.State.Schema.Type().TerraformType(ctx))
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("unable to write %s settings", r.section.Title), err.Error())
		return
	}
	resp.State.Raw = state
	resp.Diagnostics.Append(r.rememberConfiguredSettings(ctx, req.Config.Raw, resp.Private)...)
}

// Delete leaves the settings as they are: Octopus has no way to remove them,
// and there is no single set of defaults worth restoring.
func (r *configurationSectionResource) Delete(ctx context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	util.Delete(ctx, r.section.Title)
}

func (r *configurationSectionResource) write(ctx context.Context, config tftypes.Value, plan tftypes.Value, stateType tftypes.Type) (tftypes.Value, error) {
	// Two resources for one section would otherwise read the same settings and
	// each write back the old value of what the other one changes.
	lock := "configuration-section " + r.section.GetWritePath()
	internal.KeyedMutex.Lock(lock)
	defer internal.KeyedMutex.Unlock(lock)

	server, err := readConfigurationSection(r.Client, r.section)
	if err != nil {
		return tftypes.Value{}, explainHiddenConfigurationSection(r.section, err)
	}

	managed, err := configurationManagedValues(config, plan)
	if err != nil {
		return tftypes.Value{}, err
	}

	settings, err := configurationConfiguredSettings(r.section.Fields, config)
	if err != nil {
		return tftypes.Value{}, err
	}
	if err := r.claimConfigurationSettings(settings); err != nil {
		return tftypes.Value{}, err
	}

	var written map[string]any
	if r.section.WriteFieldsOnly {
		written, err = r.writeChangedConfigurationFields(ctx, managed, server)
	} else {
		written, err = r.writeWholeConfigurationSection(settings, managed, server)
	}
	if err != nil {
		return tftypes.Value{}, err
	}

	state, err := flattenConfigurationSection(r.section, stateType, written, plan)
	if err != nil {
		return tftypes.Value{}, err
	}
	return configurationPlannedValues(config, plan, state)
}

// writeWholeConfigurationSection sends everything the section holds, with the managed values applied.
func (r *configurationSectionResource) writeWholeConfigurationSection(configured map[string]tftypes.Value, managed tftypes.Value, server map[string]any) (map[string]any, error) {
	body, err := expandConfigurationSection(r.section, managed, server)
	if err != nil {
		return nil, err
	}
	if err := checkConfigurationSettingsExist(r.section, configured, server); err != nil {
		return nil, err
	}
	if err := checkConfigurationOrder(r.section, body); err != nil {
		return nil, err
	}
	if err := checkConfigurationExclusions(r.section, configured, body); err != nil {
		return nil, err
	}
	if secretAddress := r.section.SecretAddress; secretAddress != nil {
		planned, _ := configurationMapValue(r.section, body, secretAddress.Address)
		address, _ := planned.(string)
		if err := r.checkConfigurationSecretAddress(configured, server, address); err != nil {
			return nil, err
		}
	}
	if problems := r.configurationListSecretAddressMoves(configured, server); len(problems) > 0 {
		return nil, errors.New(problems[0])
	}
	if err := writeConfigurationSection(r.Client, r.section, body); err != nil {
		return nil, r.restoreConfigurationSection(server, body, err)
	}
	return readConfigurationSection(r.Client, r.section)
}

// configurationManagedValues answers the plan with every value the
// configuration leaves out as unknown, which the expand does not write.
func configurationManagedValues(config tftypes.Value, plan tftypes.Value) (tftypes.Value, error) {
	return replaceOmittedConfigurationValues(config, plan, plan, func(planned tftypes.Value, _ tftypes.Value) tftypes.Value {
		return tftypes.NewValue(planned.Type(), tftypes.UnknownValue)
	})
}

// configurationPlannedValues answers the state with every value the
// configuration leaves out as it was planned, because core rejects any other.
// The next refresh reads what Octopus holds.
func configurationPlannedValues(config tftypes.Value, plan tftypes.Value, state tftypes.Value) (tftypes.Value, error) {
	return replaceOmittedConfigurationValues(config, plan, state, func(planned tftypes.Value, current tftypes.Value) tftypes.Value {
		if planned.IsFullyKnown() {
			return planned
		}
		return current
	})
}

// replaceOmittedConfigurationValues walks value together with the
// configuration and the plan, and replaces what the configuration leaves out.
func replaceOmittedConfigurationValues(config, plan, value tftypes.Value, replace func(planned, current tftypes.Value) tftypes.Value) (tftypes.Value, error) {
	if config.IsNull() {
		return replace(plan, value), nil
	}
	for _, v := range []tftypes.Value{config, plan, value} {
		if !v.IsKnown() || v.IsNull() {
			return value, nil
		}
	}

	switch value.Type().(type) {
	case tftypes.Object:
		var configured, planned, current map[string]tftypes.Value
		if err := errors.Join(config.As(&configured), plan.As(&planned), value.As(&current)); err != nil {
			return tftypes.Value{}, err
		}
		result := map[string]tftypes.Value{}
		for name := range current {
			replaced, err := replaceOmittedConfigurationValues(configured[name], planned[name], current[name], replace)
			if err != nil {
				return tftypes.Value{}, err
			}
			result[name] = replaced
		}
		return tftypes.NewValue(value.Type(), result), nil

	case tftypes.List:
		var configured, planned, current []tftypes.Value
		if err := errors.Join(config.As(&configured), plan.As(&planned), value.As(&current)); err != nil {
			return tftypes.Value{}, err
		}
		if len(configured) != len(current) || len(planned) != len(current) {
			return value, nil
		}
		result := make([]tftypes.Value, len(current))
		for i := range current {
			replaced, err := replaceOmittedConfigurationValues(configured[i], planned[i], current[i], replace)
			if err != nil {
				return tftypes.Value{}, err
			}
			result[i] = replaced
		}
		return tftypes.NewValue(value.Type(), result), nil
	}

	return value, nil
}

// configurationSectionDataSource reads a settings singleton.
type configurationSectionDataSource struct {
	*Config
	section schemas.ConfigurationSection
}

func newConfigurationSectionDataSource(section schemas.ConfigurationSection) func() datasource.DataSource {
	return func() datasource.DataSource {
		return &configurationSectionDataSource{section: section}
	}
}

func (d *configurationSectionDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(d.section.ResourceName)
}

func (d *configurationSectionDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = d.section.GetDatasourceSchema()
}

func (d *configurationSectionDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *configurationSectionDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	server, err := readConfigurationSection(d.Client, d.section)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("unable to read %s settings", d.section.Title), explainHiddenConfigurationSection(d.section, err).Error())
		return
	}

	state, err := flattenConfigurationSection(d.section, resp.State.Schema.Type().TerraformType(ctx), server, tftypes.Value{})
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("unable to read %s settings", d.section.Title), err.Error())
		return
	}
	resp.State.Raw = state
}

func readConfigurationSection(client newclient.Client, section schemas.ConfigurationSection) (map[string]any, error) {
	server, err := newclient.Get[map[string]any](client.HttpSession(), section.Path)
	if err != nil {
		return nil, err
	}
	if server == nil || *server == nil {
		return map[string]any{}, nil
	}
	return *server, nil
}

func writeConfigurationSection(client newclient.Client, section schemas.ConfigurationSection, body map[string]any) error {
	var err error
	if section.GetWriteMethod() == http.MethodPost {
		_, err = newclient.Post[any](client.HttpSession(), section.GetWritePath(), body)
	} else {
		_, err = newclient.Put[any](client.HttpSession(), section.GetWritePath(), body)
	}
	return err
}

// expandConfigurationSection builds the write body: the settings Octopus holds
// with every known planned value applied.
func expandConfigurationSection(section schemas.ConfigurationSection, plan tftypes.Value, server map[string]any) (map[string]any, error) {
	base := server
	if section.WriteFieldsOnly {
		base = map[string]any{}
	}
	body, err := expandConfigurationObject(section.Fields, plan, base, server)
	if err != nil {
		return nil, err
	}
	delete(body, "Links")
	return body, nil
}

// expandConfigurationObject applies the planned values of fields to a copy of
// base. stored is what Octopus holds for the same object, which supplies the
// state of its secrets.
func expandConfigurationObject(fields []schemas.ConfigurationField, plan tftypes.Value, base map[string]any, stored map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for key, value := range base {
		out[key] = value
	}

	planned, err := configurationAttributes(plan)
	if err != nil {
		return nil, err
	}

	for _, field := range fields {
		if field.ReadOnly {
			continue
		}

		value, ok := planned[field.Name]
		known := ok && value.IsKnown() && !value.IsNull()

		switch field.Kind {
		case schemas.ConfigurationSecret:
			if known {
				var secret string
				if err := value.As(&secret); err != nil {
					return nil, err
				}
				if secret == "" {
					out[field.JSON] = map[string]any{"HasValue": false, "NewValue": nil}
				} else {
					out[field.JSON] = map[string]any{"HasValue": true, "NewValue": secret}
				}
				continue
			}
			held, _ := stored[field.JSON].(map[string]any)
			hasValue, _ := held["HasValue"].(bool)
			out[field.JSON] = map[string]any{"HasValue": hasValue, "NewValue": nil}

		case schemas.ConfigurationObject:
			storedObject, _ := stored[field.JSON].(map[string]any)
			baseObject, _ := base[field.JSON].(map[string]any)
			if !known {
				value = tftypes.Value{}
			}
			object, err := expandConfigurationObject(field.Fields, value, baseObject, storedObject)
			if err != nil {
				return nil, err
			}
			out[field.JSON] = object

		case schemas.ConfigurationObjectList:
			storedItems, _ := stored[field.JSON].([]any)
			items, err := expandConfigurationObjectList(field, value, known, storedItems)
			if err != nil {
				return nil, err
			}
			out[field.JSON] = items

		default:
			if !known {
				continue
			}
			converted, err := configurationJSONValue(value)
			if err != nil {
				return nil, err
			}
			// An empty string means "not set", which Octopus records as null.
			if converted == "" {
				converted = nil
			}
			out[field.JSON] = converted
		}
	}

	return out, nil
}

// expandConfigurationObjectList builds a list of objects. Each planned element
// starts from the stored element with the same key, which keeps the Id Octopus
// assigned to it and its secrets. When nothing is planned, the stored elements
// are sent back as they are.
func expandConfigurationObjectList(field schemas.ConfigurationField, plan tftypes.Value, known bool, stored []any) ([]any, error) {
	result := []any{}

	if !known {
		for _, item := range stored {
			storedItem, _ := item.(map[string]any)
			object, err := expandConfigurationObject(field.Fields, tftypes.Value{}, storedItem, storedItem)
			if err != nil {
				return nil, err
			}
			result = append(result, object)
		}
		return result, nil
	}

	var planned []tftypes.Value
	if err := plan.As(&planned); err != nil {
		return nil, err
	}

	keyField, hasKey := configurationKeyField(field.Fields)
	for _, item := range planned {
		var match map[string]any
		if hasKey {
			if key, ok := configurationItemKey(item, keyField); ok {
				match = findConfigurationItem(stored, keyField, key)
			}
		}
		object, err := expandConfigurationObject(field.Fields, item, match, match)
		if err != nil {
			return nil, err
		}
		result = append(result, object)
	}
	return result, nil
}

func configurationKeyField(fields []schemas.ConfigurationField) (schemas.ConfigurationField, bool) {
	for _, field := range fields {
		if field.Key {
			return field, true
		}
	}
	return schemas.ConfigurationField{}, false
}

func configurationItemKey(item tftypes.Value, keyField schemas.ConfigurationField) (string, bool) {
	attributes, err := configurationAttributes(item)
	if err != nil {
		return "", false
	}
	value, ok := attributes[keyField.Name]
	if !ok || !value.IsKnown() || value.IsNull() {
		return "", false
	}
	var key string
	if err := value.As(&key); err != nil {
		return "", false
	}
	return key, true
}

// findConfigurationItem answers the item Octopus holds under a key. The exact spelling goes first.
func findConfigurationItem(items []any, keyField schemas.ConfigurationField, key string) map[string]any {
	var similar map[string]any
	for _, item := range items {
		object, ok := item.(map[string]any)
		if !ok {
			continue
		}
		value, ok := object[keyField.JSON].(string)
		if ok && value == key {
			return object
		}
		if ok && similar == nil && keyField.SameKey(value, key) {
			similar = object
		}
	}
	return similar
}

// findConfigurationValue does the same in a list of the configuration, the plan or the state.
func findConfigurationValue(items []tftypes.Value, keyField schemas.ConfigurationField, key string) tftypes.Value {
	var similar tftypes.Value
	for _, item := range items {
		value, ok := configurationItemKey(item, keyField)
		if ok && value == key {
			return item
		}
		if ok && similar.Type() == nil && keyField.SameKey(value, key) {
			similar = item
		}
	}
	return similar
}

// configurationAttributes answers the attributes of a known object value, and
// none for a null, unknown or absent one.
func configurationAttributes(value tftypes.Value) (map[string]tftypes.Value, error) {
	if value.Type() == nil || !value.IsKnown() || value.IsNull() {
		return map[string]tftypes.Value{}, nil
	}
	attributes := map[string]tftypes.Value{}
	if err := value.As(&attributes); err != nil {
		return nil, err
	}
	return attributes, nil
}

// configurationJSONValue converts a known primitive or list of strings to JSON.
func configurationJSONValue(value tftypes.Value) (any, error) {
	switch {
	case value.Type().Is(tftypes.String):
		var s string
		err := value.As(&s)
		return s, err
	case value.Type().Is(tftypes.Bool):
		var b bool
		err := value.As(&b)
		return b, err
	case value.Type().Is(tftypes.Number):
		var f big.Float
		if err := value.As(&f); err != nil {
			return nil, err
		}
		i, _ := f.Int64()
		return i, nil
	case value.Type().Is(tftypes.List{ElementType: tftypes.String}):
		var elements []tftypes.Value
		if err := value.As(&elements); err != nil {
			return nil, err
		}
		strings := []string{}
		for _, element := range elements {
			if !element.IsKnown() || element.IsNull() {
				continue
			}
			var s string
			if err := element.As(&s); err != nil {
				return nil, err
			}
			strings = append(strings, s)
		}
		return strings, nil
	}
	return nil, fmt.Errorf("unsupported configuration value type %s", value.Type())
}

// flattenConfigurationSection builds the state of a section from what Octopus
// holds. prior is the plan or state the values are reconciled with: it supplies
// secrets, and decides between null and empty when Octopus treats them alike.
func flattenConfigurationSection(section schemas.ConfigurationSection, stateType tftypes.Type, server map[string]any, prior tftypes.Value) (tftypes.Value, error) {
	objectType, ok := stateType.(tftypes.Object)
	if !ok {
		return tftypes.Value{}, fmt.Errorf("unexpected state type %s", stateType)
	}
	values, err := flattenConfigurationAttributes(section.Fields, objectType, server, prior)
	if err != nil {
		return tftypes.Value{}, err
	}
	values["id"] = tftypes.NewValue(tftypes.String, section.ID)
	return tftypes.NewValue(objectType, values), nil
}

func flattenConfigurationObject(fields []schemas.ConfigurationField, objectType tftypes.Object, server map[string]any, prior tftypes.Value) (tftypes.Value, error) {
	values, err := flattenConfigurationAttributes(fields, objectType, server, prior)
	if err != nil {
		return tftypes.Value{}, err
	}
	return tftypes.NewValue(objectType, values), nil
}

func flattenConfigurationAttributes(fields []schemas.ConfigurationField, objectType tftypes.Object, server map[string]any, prior tftypes.Value) (map[string]tftypes.Value, error) {
	priorAttributes, err := configurationAttributes(prior)
	if err != nil {
		return nil, err
	}

	values := map[string]tftypes.Value{}
	for _, field := range fields {
		attributeType, ok := objectType.AttributeTypes[field.Name]
		if !ok {
			continue
		}

		raw := server[field.JSON]
		if field.ReadSubField != "" {
			object, _ := raw.(map[string]any)
			raw = object[field.ReadSubField]
		}

		value, err := flattenConfigurationValue(field, attributeType, raw, priorAttributes[field.Name])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", field.Name, err)
		}
		values[field.Name] = value
	}

	for name, attributeType := range objectType.AttributeTypes {
		if _, ok := values[name]; !ok {
			values[name] = tftypes.NewValue(attributeType, nil)
		}
	}
	return values, nil
}

func flattenConfigurationValue(field schemas.ConfigurationField, attributeType tftypes.Type, raw any, prior tftypes.Value) (tftypes.Value, error) {
	priorKnown := prior.Type() != nil && prior.IsKnown()

	switch field.Kind {
	case schemas.ConfigurationSecret:
		if priorKnown {
			return prior, nil
		}
		return tftypes.NewValue(attributeType, nil), nil

	case schemas.ConfigurationString:
		// Octopus answers some cleared strings as null and others as "". A
		// configured "" is kept when Octopus answers null, so the plan holds.
		s, _ := raw.(string)
		if raw == nil && !field.ReadOnly && priorKnown && prior.Equal(tftypes.NewValue(tftypes.String, "")) {
			return prior, nil
		}
		if raw == nil {
			return tftypes.NewValue(attributeType, nil), nil
		}
		if _, ok := raw.(string); !ok {
			return tftypes.NewValue(attributeType, configurationText(raw)), nil
		}
		// Keep the spelling of the author when Octopus rewrote a key into one that means the same.
		if field.NormalizeKey != nil && priorKnown && !prior.IsNull() {
			var spelling string
			if err := prior.As(&spelling); err == nil && field.SameKey(spelling, s) {
				return prior, nil
			}
		}
		return tftypes.NewValue(attributeType, s), nil

	case schemas.ConfigurationBool:
		b, ok := raw.(bool)
		if !ok {
			return tftypes.NewValue(attributeType, nil), nil
		}
		return tftypes.NewValue(attributeType, b), nil

	case schemas.ConfigurationInt:
		number, ok := configurationNumber(raw)
		if !ok {
			return tftypes.NewValue(attributeType, nil), nil
		}
		return tftypes.NewValue(attributeType, number), nil

	case schemas.ConfigurationStringList:
		// A configured empty list is kept when Octopus answers null.
		items, _ := raw.([]any)
		if raw == nil && priorKnown && !prior.IsNull() && configurationIsEmptyList(prior) {
			return prior, nil
		}
		if raw == nil {
			return tftypes.NewValue(attributeType, nil), nil
		}
		elements := []tftypes.Value{}
		for _, item := range items {
			elements = append(elements, tftypes.NewValue(tftypes.String, configurationText(item)))
		}
		return tftypes.NewValue(attributeType, elements), nil

	case schemas.ConfigurationObject:
		object, ok := raw.(map[string]any)
		if !ok {
			return tftypes.NewValue(attributeType, nil), nil
		}
		return flattenConfigurationObject(field.Fields, attributeType.(tftypes.Object), object, prior)

	case schemas.ConfigurationObjectList:
		items, _ := raw.([]any)
		if raw == nil && priorKnown && !prior.IsNull() && configurationIsEmptyList(prior) {
			return prior, nil
		}
		if raw == nil {
			return tftypes.NewValue(attributeType, nil), nil
		}
		listType := attributeType.(tftypes.List)
		elementType := listType.ElementType.(tftypes.Object)

		var priorItems []tftypes.Value
		if priorKnown && !prior.IsNull() {
			if err := prior.As(&priorItems); err != nil {
				return tftypes.Value{}, err
			}
		}

		keyField, hasKey := configurationKeyField(field.Fields)
		elements := []tftypes.Value{}
		for index, item := range items {
			object, _ := item.(map[string]any)
			priorItem := tftypes.Value{}
			if hasKey {
				key, _ := object[keyField.JSON].(string)
				priorItem = findConfigurationValue(priorItems, keyField, key)
			} else if index < len(priorItems) {
				priorItem = priorItems[index]
			}
			element, err := flattenConfigurationObject(field.Fields, elementType, object, priorItem)
			if err != nil {
				return tftypes.Value{}, err
			}
			elements = append(elements, element)
		}
		return tftypes.NewValue(attributeType, elements), nil
	}

	return tftypes.Value{}, fmt.Errorf("unsupported configuration field kind %d", field.Kind)
}

// configurationText answers the text of a value Octopus answered where a string was expected. Octopus stores some of
// its strings as numbers, and answers a whole number as one, which fmt would render in exponent form.
func configurationText(raw any) string {
	if number, ok := configurationNumber(raw); ok {
		if text := number.Text('f', -1); !strings.Contains(text, ".") {
			return text
		}
	}
	return fmt.Sprint(raw)
}

func configurationNumber(raw any) (*big.Float, bool) {
	switch value := raw.(type) {
	case float64:
		return new(big.Float).SetFloat64(value), true
	case json.Number:
		f, _, err := big.ParseFloat(value.String(), 10, 64, big.ToNearestEven)
		return f, err == nil
	case int64:
		return new(big.Float).SetInt64(value), true
	case int:
		return new(big.Float).SetInt64(int64(value)), true
	}
	return nil, false
}

func configurationIsEmptyList(value tftypes.Value) bool {
	if value.IsNull() {
		return true
	}
	var elements []tftypes.Value
	if err := value.As(&elements); err != nil {
		return false
	}
	return len(elements) == 0
}
