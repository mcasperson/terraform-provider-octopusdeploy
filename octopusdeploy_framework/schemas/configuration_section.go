package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ConfigurationFieldKind is the shape of one setting of a server configuration
// section, which decides both its Terraform attribute and its JSON.
type ConfigurationFieldKind int

const (
	// ConfigurationString is a JSON string, or null.
	ConfigurationString ConfigurationFieldKind = iota
	// ConfigurationBool is a JSON boolean, or null.
	ConfigurationBool
	// ConfigurationInt is a JSON number holding an integer, or null.
	ConfigurationInt
	// ConfigurationSecret is an Octopus SensitiveValue. Octopus never answers
	// its content, only whether it holds one.
	ConfigurationSecret
	// ConfigurationStringList is a JSON array of strings.
	ConfigurationStringList
	// ConfigurationObject is a nested JSON object with fields of its own.
	ConfigurationObject
	// ConfigurationObjectList is a JSON array of objects. Octopus gives each
	// element an Id of its own, so elements are matched to the ones it holds
	// by the field marked Key.
	ConfigurationObjectList
)

// ConfigurationField is one setting of a configuration section.
type ConfigurationField struct {
	// Name is the Terraform attribute name.
	Name string
	// JSON is the property name Octopus uses.
	JSON string
	Kind ConfigurationFieldKind
	// Description documents the attribute.
	Description string
	// OneOf lists the only values Octopus accepts for a string.
	OneOf []string
	// ReadOnly marks a value Octopus reports but ignores when it is written.
	ReadOnly bool
	// Sensitive hides a string Octopus does return, such as a licence.
	Sensitive bool
	// Required makes a string mandatory, for a section that means nothing without it.
	Required bool
	// Key marks the field that identifies an element of a ConfigurationObjectList.
	Key bool
	// NoBlankItems rejects an empty or whitespace-only element of a
	// ConfigurationStringList. Some sections drop blank entries as Octopus
	// saves them, which would leave the configuration disagreeing with the
	// settings and core rejecting the apply.
	NoBlankItems bool
	// UniqueItems rejects a repeated element of a ConfigurationStringList.
	UniqueItems bool
	// MustContain lists elements that a ConfigurationStringList has to hold when the configuration names the list.
	// Octopus refuses a write that does not request all of them.
	MustContain []string
	// Min and Max bound a ConfigurationInt. They apply when Max is set.
	Min, Max int64
	// NormalizeKey answers the same text for two spellings of a Key that Octopus treats alike, when there are any.
	NormalizeKey func(string) string
	// Validators check a ConfigurationString, a ConfigurationSecret, or each element of a ConfigurationStringList.
	Validators []validator.String
	// ReadSubField names the property of a JSON object the value is read from,
	// for an endpoint that answers {"X": {"Enabled": true}} but takes {"X": true}.
	ReadSubField string
	// RemovedIn is the first Octopus version in which a ConfigurationBool no longer does anything when it is true, because
	// the feature it turns on is gone. The plan warns about it.
	RemovedIn string
	// DisabledByToggle is a feature toggle which, while the server has it enabled, overrides a setting, so the value of
	// the setting does nothing. The plan warns about the setting holding the overridden value while the server lists the
	// toggle as enabled. A toggle the server does not list, and a server whose toggles could not be read, say nothing.
	DisabledByToggle string
	// DisabledByToggleValue names the value of a ConfigurationString that DisabledByToggle overrides. A
	// ConfigurationBool is overridden while it is true, and no other kind names a single value.
	DisabledByToggleValue string
	// RequiresToggle is a feature toggle which must be enabled on the server for a ConfigurationBool to have any
	// effect: the feature runs only while the toggle and the setting are both on. The plan warns about the setting
	// being true while the server lists the toggle as disabled. A toggle the server does not list, and a server whose
	// toggles could not be read, say nothing: Octopus stops listing a toggle once the feature is generally available,
	// and by then the feature no longer depends on the toggle.
	RequiresToggle string
	// Fields are the fields of a ConfigurationObject or of the elements of a
	// ConfigurationObjectList.
	Fields []ConfigurationField
}

// ConfigurationSection describes a server-wide settings singleton: where
// Octopus reads and writes it, and what it holds.
type ConfigurationSection struct {
	// ResourceName is the type name without the provider prefix. The data
	// source has the same name.
	ResourceName string
	// Title names the settings in messages, such as "Okta authentication".
	Title string
	// Description introduces the resource; the data source reuses it.
	Description string
	// ID is the fixed ID Octopus gives the singleton, which the resource uses
	// as its own ID and is imported by.
	ID string
	// Path is the API path the settings are read from.
	Path string
	// WritePath is where they are written, when it is not Path.
	WritePath string
	// WriteMethod is PUT unless set.
	WriteMethod string
	// WriteFieldsOnly is for an endpoint whose write body is shaped differently from what it answers, and that keeps what
	// the body leaves out. Only the fields whose value differs from the one in Octopus are sent.
	WriteFieldsOnly bool
	// FeatureToggle is a toggle that hides the endpoint while it is off. Octopus stops listing a toggle once the feature is
	// generally available, so a toggle that is not listed says nothing.
	FeatureToggle string
	// Example is a short HCL body for the documentation example.
	Example string
	Fields  []ConfigurationField
	// Ordered lists pairs of ConfigurationInt fields of which Octopus refuses the first when it is larger than the second.
	Ordered []ConfigurationOrder
	// Switched lists settings that do nothing while another one is off.
	Switched []ConfigurationSwitch
	// Exclusive lists pairs of ConfigurationBool fields of which Octopus refuses the write when both are true.
	Exclusive []ConfigurationExclusion
	// SecretAddress describes where Octopus sends a secret, when that is a setting as well.
	SecretAddress *ConfigurationSecretAddress
	// ListSecretAddresses describes secrets of list elements that Octopus sends to an address of the same element,
	// such as the Jira Service Management connection's token going to its base_url.
	ListSecretAddresses []ConfigurationListSecretAddress
	// Review answers warnings about settings that only cause a problem together.
	Review func(ConfigurationSettings) []ConfigurationWarning
}

// ConfigurationExclusion names two top-level fields by their Terraform attribute.
type ConfigurationExclusion struct {
	First, Second string
}

// ConfigurationSecretAddress names a ConfigurationSecret and the ConfigurationString with the server it is sent to.
// Both are settings by their dotted path, so a secret of a nested object works as well, as the Jira integration's
// release_note_options.password does. SameServer compares two values of the address.
type ConfigurationSecretAddress struct {
	Secret, Address string
	SameServer      func(a, b string) bool
}

// ConfigurationListSecretAddress names a ConfigurationSecret and the ConfigurationString of the same element of a
// ConfigurationObjectList that the secret is sent to, such as the Jira Service Management connection's token going
// to its base_url as the password of the Basic authentication header. Octopus matches elements by their key, keeps
// the stored secret when a write does not name one, and sends the secret to the address of the element, so moving
// an element to another server without naming its secret moves the stored secret with it. SameServer compares two
// values of the address.
type ConfigurationListSecretAddress struct {
	// List is the Terraform attribute of the ConfigurationObjectList.
	List string
	// Secret is the Terraform attribute of the secret inside each element.
	Secret string
	// Address is the Terraform attribute of the address inside each element.
	Address string
	SameServer func(a, b string) bool
}

// Field answers the field of a ConfigurationObject or of the elements of a ConfigurationObjectList with a Terraform
// attribute name.
func (f ConfigurationField) Field(name string) (ConfigurationField, bool) {
	for _, field := range f.Fields {
		if field.Name == name {
			return field, true
		}
	}
	return ConfigurationField{}, false
}

// ConfigurationSettings holds the top-level strings and booleans that are in effect after an apply, by Terraform attribute,
// as far as the plan can know them. Named says which ones the configuration names.
type ConfigurationSettings struct {
	Values map[string]any
	Named  map[string]bool
}

// Bool answers a boolean, and whether it is known.
func (s ConfigurationSettings) Bool(name string) (value bool, known bool) {
	value, known = s.Values[name].(bool)
	return value, known
}

// String answers a text, and whether it is known. One that is not set is known to be empty.
func (s ConfigurationSettings) String(name string) (value string, known bool) {
	value, known = s.Values[name].(string)
	return value, known
}

// ConfigurationWarning is what Review found.
type ConfigurationWarning struct {
	Summary, Detail string
}

// ConfigurationSwitch names two top-level fields by their Terraform attribute. Octopus ignores Setting while the
// ConfigurationBool Switch is false. Consequence says what that means. IgnoreEmpty is for a list that means the same
// with the switch on and off when it is empty.
type ConfigurationSwitch struct {
	Setting, Switch, Consequence string
	IgnoreEmpty                  bool
}

// SameKey says whether two values of a Key field name the same element.
func (f ConfigurationField) SameKey(a string, b string) bool {
	return a == b || f.NormalizeKey != nil && f.NormalizeKey(a) == f.NormalizeKey(b)
}

// ConfigurationOrder names two fields by their Terraform attribute.
type ConfigurationOrder struct {
	Lower, Upper string
}

// Field answers the top-level field with a Terraform attribute name.
func (s ConfigurationSection) Field(name string) ConfigurationField {
	for _, field := range s.Fields {
		if field.Name == name {
			return field
		}
	}
	panic(fmt.Sprintf("%s has no field %s", s.ResourceName, name))
}

// ConfigurationValuesPath is the generic endpoint through which Octopus reads
// and writes most of its server-wide settings sections.
func ConfigurationValuesPath(sectionID string) string {
	return fmt.Sprintf("/api/configuration/%s/values", sectionID)
}

func (s ConfigurationSection) GetWritePath() string {
	if s.WritePath != "" {
		return s.WritePath
	}
	return s.Path
}

func (s ConfigurationSection) GetWriteMethod() string {
	if s.WriteMethod != "" {
		return s.WriteMethod
	}
	return "PUT"
}

const configurationSectionSingletonNote = " There is one of these per Octopus Server, it belongs to no space, and it always exists, so creating this resource writes the settings and destroying it leaves them as they are. Any setting left out of the configuration keeps the value the server already holds, also when it is removed from the configuration later: the plan then warns that the setting stays in effect."

const configurationWholeSectionNote = " Octopus rewrites the whole section on every change, so the provider always sends every setting."

const configurationChangedFieldsNote = " Only the settings that differ from what Octopus holds are written."

const configurationSectionSharedNote = " Several resources can each manage some of the settings, but a plan in which two of them give one setting different values fails."

const configurationSecretNote = " Octopus never returns this value, so the provider cannot detect that it was changed outside Terraform, only that it was removed, or added where the configuration has an empty string. Leaving it out keeps the stored value, and setting it to an empty string clears it."

// Octopus discards blank entries when it saves some of its string lists, so a
// blank element never comes back and would leave the configuration in conflict
// with the settings. Reject it while planning instead.
var configurationNotBlank = regexp.MustCompile(`\S`)

const configurationNotBlankMessage = "must not be blank, as Octopus drops blank entries from this list when it saves it"

// GetResourceSchema builds the resource schema from the section's fields.
func (s ConfigurationSection) GetResourceSchema() resourceSchema.Schema {
	attributes := configurationResourceAttributes(s.Fields)
	attributes["id"] = resourceSchema.StringAttribute{
		Description: fmt.Sprintf("The ID of the settings, which is always `%s`.", s.ID),
		Computed:    true,
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.UseNonNullStateForUnknown(),
		},
	}

	writeNote := configurationWholeSectionNote
	if s.WriteFieldsOnly {
		writeNote = configurationChangedFieldsNote
	}
	return resourceSchema.Schema{
		Description: s.Description + configurationSectionSingletonNote + writeNote + configurationSectionSharedNote,
		Attributes:  attributes,
	}
}

// GetDatasourceSchema builds the data source schema, which reports every
// setting except the secrets Octopus never returns.
func (s ConfigurationSection) GetDatasourceSchema() datasourceSchema.Schema {
	attributes := configurationDataSourceAttributes(s.Fields)
	attributes["id"] = datasourceSchema.StringAttribute{
		Description: fmt.Sprintf("The ID of the settings, which is always `%s`.", s.ID),
		Computed:    true,
	}

	return datasourceSchema.Schema{
		Description: "Reads the " + s.Title + " settings of the Octopus Server. " + s.Description,
		Attributes:  attributes,
	}
}

func configurationResourceAttributes(fields []ConfigurationField) map[string]resourceSchema.Attribute {
	attributes := map[string]resourceSchema.Attribute{}
	for _, field := range fields {
		attributes[field.Name] = configurationResourceAttribute(field)
	}
	return attributes
}

func configurationResourceAttribute(field ConfigurationField) resourceSchema.Attribute {
	optional := !field.ReadOnly
	description := field.Description
	if field.ReadOnly {
		description += " Octopus sets this value itself."
	}

	switch field.Kind {
	case ConfigurationString:
		validators := append([]validator.String{}, field.Validators...)
		if len(field.OneOf) > 0 {
			validators = append(validators, stringvalidator.OneOf(field.OneOf...))
			description += " One of " + quotedList(field.OneOf) + "."
		}
		return resourceSchema.StringAttribute{
			Description:   description,
			Sensitive:     field.Sensitive,
			Optional:      optional && !field.Key && !field.Required,
			Required:      field.Key || field.Required,
			Computed:      !field.Key && !field.Required,
			Validators:    validators,
			PlanModifiers: configurationStringPlanModifiers(field),
		}
	case ConfigurationBool:
		return resourceSchema.BoolAttribute{
			Description:   description,
			Optional:      optional,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseNonNullStateForUnknown()},
		}
	case ConfigurationInt:
		var validators []validator.Int64
		if field.Max != 0 {
			validators = append(validators, int64validator.Between(field.Min, field.Max))
		}
		return resourceSchema.Int64Attribute{
			Description:   description,
			Optional:      optional,
			Computed:      true,
			Validators:    validators,
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseNonNullStateForUnknown()},
		}
	case ConfigurationSecret:
		return resourceSchema.StringAttribute{
			Description: description + configurationSecretNote,
			Optional:    true,
			Sensitive:   true,
			Validators:  field.Validators,
		}
	case ConfigurationStringList:
		// A null element is not sent, so it would be missing from the answer.
		validators := []validator.List{noNullListElementsValidator{}}
		if len(field.Validators) > 0 {
			validators = append(validators, listvalidator.ValueStringsAre(field.Validators...))
		}
		if field.NoBlankItems {
			validators = append(validators, listvalidator.ValueStringsAre(
				stringvalidator.RegexMatches(configurationNotBlank, configurationNotBlankMessage)))
		}
		if field.UniqueItems {
			validators = append(validators, listvalidator.UniqueValues())
		}
		if len(field.MustContain) > 0 {
			validators = append(validators, configurationMustContainValidator{items: field.MustContain})
		}
		return resourceSchema.ListAttribute{
			Description:   description,
			ElementType:   types.StringType,
			Optional:      optional,
			Computed:      true,
			Validators:    validators,
			PlanModifiers: []planmodifier.List{listplanmodifier.UseNonNullStateForUnknown()},
		}
	case ConfigurationObject:
		return resourceSchema.SingleNestedAttribute{
			Description:   description,
			Optional:      optional,
			Computed:      true,
			Attributes:    configurationResourceAttributes(field.Fields),
			PlanModifiers: []planmodifier.Object{objectplanmodifier.UseNonNullStateForUnknown()},
		}
	case ConfigurationObjectList:
		var validators []validator.List
		if keyField, hasKey := configurationKeyField(field.Fields); hasKey {
			validators = append(validators, configurationUniqueKey{key: keyField})
		}
		return resourceSchema.ListNestedAttribute{
			Description: description,
			Optional:    optional,
			Computed:    true,
			NestedObject: resourceSchema.NestedAttributeObject{
				Attributes: configurationResourceAttributes(field.Fields),
			},
			Validators:    validators,
			PlanModifiers: []planmodifier.List{listplanmodifier.UseNonNullStateForUnknown()},
		}
	}

	panic(fmt.Sprintf("unknown configuration field kind %d for %s", field.Kind, field.Name))
}

func configurationStringPlanModifiers(field ConfigurationField) []planmodifier.String {
	// A ReadOnly value belongs to Octopus and a write can change it, so it is planned unknown and the state takes the
	// value Octopus answered. UseStateForUnknown would carry the old state value into the plan, and the write answers
	// the planned value because core rejects an applied value that differs from it, so the state would keep the value
	// the previous refresh read until the next refresh.
	if field.Key || field.Required || field.ReadOnly {
		return nil
	}
	return []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()}
}

func configurationDataSourceAttributes(fields []ConfigurationField) map[string]datasourceSchema.Attribute {
	attributes := map[string]datasourceSchema.Attribute{}
	for _, field := range fields {
		if field.Kind == ConfigurationSecret {
			continue
		}
		attributes[field.Name] = configurationDataSourceAttribute(field)
	}
	return attributes
}

func configurationDataSourceAttribute(field ConfigurationField) datasourceSchema.Attribute {
	switch field.Kind {
	case ConfigurationString:
		return datasourceSchema.StringAttribute{Description: field.Description, Computed: true, Sensitive: field.Sensitive}
	case ConfigurationBool:
		return datasourceSchema.BoolAttribute{Description: field.Description, Computed: true}
	case ConfigurationInt:
		return datasourceSchema.Int64Attribute{Description: field.Description, Computed: true}
	case ConfigurationStringList:
		return datasourceSchema.ListAttribute{Description: field.Description, ElementType: types.StringType, Computed: true}
	case ConfigurationObject:
		return datasourceSchema.SingleNestedAttribute{
			Description: field.Description,
			Computed:    true,
			Attributes:  configurationDataSourceAttributes(field.Fields),
		}
	case ConfigurationObjectList:
		return datasourceSchema.ListNestedAttribute{
			Description: field.Description,
			Computed:    true,
			NestedObject: datasourceSchema.NestedAttributeObject{
				Attributes: configurationDataSourceAttributes(field.Fields),
			},
		}
	}

	panic(fmt.Sprintf("unknown configuration field kind %d for %s", field.Kind, field.Name))
}

func quotedList(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = "`" + value + "`"
	}
	return strings.Join(quoted, ", ")
}

// configurationKeyField answers the field that identifies the elements of a
// list of objects.
func configurationKeyField(fields []ConfigurationField) (ConfigurationField, bool) {
	for _, field := range fields {
		if field.Key {
			return field, true
		}
	}
	return ConfigurationField{}, false
}

// configurationMustContainValidator rejects a list that does not hold every
// element Octopus requires. Octopus refuses a write that does not request all
// of them, so the refusal belongs in the plan rather than at apply time.
type configurationMustContainValidator struct {
	items []string
}

var _ validator.List = configurationMustContainValidator{}

func (v configurationMustContainValidator) Description(context.Context) string {
	return "must contain " + quotedList(v.items)
}

func (v configurationMustContainValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v configurationMustContainValidator) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	var held []string
	if err := req.ConfigValue.ElementsAs(context.Background(), &held, false); err != nil {
		return
	}
	var missing []string
	for _, item := range v.items {
		found := false
		for _, element := range held {
			if element == item {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, item)
		}
	}
	if len(missing) > 0 {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid list",
			fmt.Sprintf("Attribute %s must contain %s. Octopus refuses a write that does not request all of them.", req.Path.String(), quotedList(missing)))
	}
}

// configurationUniqueKey rejects two elements of a list of objects naming the
// same key. Octopus gives every element an Id of its own and accepts the
// repeat, but the provider matches configured elements to the ones Octopus
// holds by that key, so a repeated key cannot be read back and core rejects the
// apply with 'inconsistent values for sensitive attribute'. Refuse it while
// planning instead.
type configurationUniqueKey struct {
	key ConfigurationField
}

func (v configurationUniqueKey) Description(_ context.Context) string {
	return "each element must name a unique " + v.key.Name
}

func (v configurationUniqueKey) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v configurationUniqueKey) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	var named []string
	for _, element := range req.ConfigValue.Elements() {
		object, ok := element.(types.Object)
		if !ok {
			continue
		}
		value, ok := object.Attributes()[v.key.Name].(types.String)
		if !ok || value.IsNull() || value.IsUnknown() {
			continue
		}
		for _, other := range named {
			if v.key.SameKey(other, value.ValueString()) {
				// With an attribute path, Terraform prints the line of the configuration, which can hold a secret.
				resp.Diagnostics.AddError(
					"invalid "+req.Path.String(),
					fmt.Sprintf("Each element of %s must name a unique %s, and %q is named by more than one element. Octopus gives every element an Id of its own, so the provider cannot match the settings it holds back to them.",
						req.Path.String(), v.key.Name, value.ValueString()),
				)
				return
			}
		}
		named = append(named, value.ValueString())
	}
}
