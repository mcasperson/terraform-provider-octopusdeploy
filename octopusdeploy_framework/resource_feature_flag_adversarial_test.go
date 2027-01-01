package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tagsets"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// The adversarial tests of octopusdeploy_feature_flag. Octopus answers a
// feature flag write with its own capitalisation of every identifier, defaults
// a trigger attribute the request omits, and enables a phase whose trigger has
// already fired when it saves the flag - each of which used to end an apply
// with an inconsistent result or leave the next plan holding a change that
// cannot be made. The unit tests below drive the guards that now refuse or
// restate those shapes directly; the acceptance tests drive the ones that can
// only be seen through a running Octopus.

// featureFlagAdversarialStringValidators reads the validators of a top-level
// string attribute of the resource schema, so the tests cover the ones the
// resource actually applies.
func featureFlagAdversarialStringValidators(t *testing.T, attribute string) []validator.String {
	t.Helper()
	attributeSchema, ok := schemas.FeatureFlagSchema{}.GetResourceSchema().Attributes[attribute].(resourceSchema.StringAttribute)
	require.True(t, ok, "%s is a string attribute", attribute)
	return attributeSchema.Validators
}

func featureFlagAdversarialStringAccepted(validators []validator.String, value types.String) bool {
	response := &validator.StringResponse{}
	for _, v := range validators {
		v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("attribute"), ConfigValue: value}, response)
	}
	return !response.Diagnostics.HasError()
}

// featureFlagAdversarialTriggerAttribute reads one attribute of a phase
// trigger from the resource schema.
func featureFlagAdversarialTriggerAttribute(t *testing.T, attribute string) resourceSchema.Attribute {
	t.Helper()
	schema := schemas.FeatureFlagSchema{}.GetResourceSchema()
	environments, ok := schema.Attributes["environments"].(resourceSchema.ListNestedAttribute)
	require.True(t, ok, "environments is a list of nested objects")
	phases, ok := environments.NestedObject.Attributes["phases"].(resourceSchema.ListNestedAttribute)
	require.True(t, ok, "phases is a list of nested objects")
	triggers, ok := phases.NestedObject.Attributes["triggers"].(resourceSchema.ListNestedAttribute)
	require.True(t, ok, "triggers is a list of nested objects")
	attributeSchema, ok := triggers.NestedObject.Attributes[attribute]
	require.True(t, ok, "%s is an attribute of a trigger", attribute)
	return attributeSchema
}

func featureFlagAdversarialInt64(value int64) *int64 {
	return &value
}

// Octopus keeps at most 200 characters of the flag name and refuses a name
// that holds nothing but white space, and at most 1000 characters of the
// description. Both used to fail at apply time with a server message; they are
// now refused while planning.
func TestFeatureFlagNameAndDescriptionLimits(t *testing.T) {
	name := featureFlagAdversarialStringValidators(t, "name")

	for _, value := range []string{
		"a",
		strings.Repeat("a", 200),
		"a name with a é and an emoji 🌏",
	} {
		require.True(t, featureFlagAdversarialStringAccepted(name, types.StringValue(value)), "%q should be accepted", value)
	}

	for _, value := range []string{
		"",
		strings.Repeat("a", 201),
		"   ",
		"\t\n ",
	} {
		require.False(t, featureFlagAdversarialStringAccepted(name, types.StringValue(value)), "%q should be refused", value)
	}

	description := featureFlagAdversarialStringValidators(t, "description")
	require.True(t, featureFlagAdversarialStringAccepted(description, types.StringValue("")))
	require.True(t, featureFlagAdversarialStringAccepted(description, types.StringValue(strings.Repeat("a", 1000))))
	require.False(t, featureFlagAdversarialStringAccepted(description, types.StringValue(strings.Repeat("a", 1001))))
}

// The enable_at attribute holds a wall-clock date and time. The shape regex
// lets through a date that does not exist - February 30th, a thirteenth month,
// a twenty-fifth hour, a year zero - every one of which fails the .NET DateTime
// parse the endpoint runs. The provider now refuses them while planning.
func TestFeatureFlagEnableAtIsARealDateAndTime(t *testing.T) {
	enableAt, ok := featureFlagAdversarialTriggerAttribute(t, "enable_at").(resourceSchema.StringAttribute)
	require.True(t, ok)

	for _, value := range []string{
		"2027-06-01T09:30:00",
		"2027-06-01T09:30:00.123",
		"2027-06-01T09:30:00.1",
		"1999-12-31T23:59:59",
		"0001-01-01T00:00:00",
	} {
		response := &validator.StringResponse{}
		for _, v := range enableAt.Validators {
			v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("enable_at"), ConfigValue: types.StringValue(value)}, response)
		}
		require.False(t, response.Diagnostics.HasError(), "%q should be accepted", value)
	}

	for _, value := range []string{
		"2027-02-30T00:00:00",
		"2027-13-01T00:00:00",
		"2027-06-01T25:00:00",
		"0000-01-01T00:00:00",
		"2027-06-01T09:30:00Z",
		"2027-06-01T09:30",
		"not a date",
		"",
	} {
		response := &validator.StringResponse{}
		for _, v := range enableAt.Validators {
			v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("enable_at"), ConfigValue: types.StringValue(value)}, response)
		}
		require.True(t, response.Diagnostics.HasError(), "%q should be refused", value)
	}

	// A value the configuration leaves out, or that is not yet known, is not refused.
	response := &validator.StringResponse{}
	for _, v := range enableAt.Validators {
		v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("enable_at"), ConfigValue: types.StringNull()}, response)
	}
	require.False(t, response.Diagnostics.HasError())
}

// A relative trigger's delay is an int32 to Octopus and the span it adds has to
// fit in a .NET date. The attribute bounds answer the first; the create refuses
// the second.
func TestFeatureFlagTriggerValueBounds(t *testing.T) {
	value, ok := featureFlagAdversarialTriggerAttribute(t, "value").(resourceSchema.Int64Attribute)
	require.True(t, ok)

	for _, candidate := range []int64{0, 1, 2147483647} {
		response := &validator.Int64Response{}
		for _, v := range value.Validators {
			v.ValidateInt64(context.Background(), validator.Int64Request{Path: path.Root("value"), ConfigValue: types.Int64Value(candidate)}, response)
		}
		require.False(t, response.Diagnostics.HasError(), "%d should be accepted", candidate)
	}

	for _, candidate := range []int64{-1, -2147483648, 2147483648, 9223372036854775807} {
		response := &validator.Int64Response{}
		for _, v := range value.Validators {
			v.ValidateInt64(context.Background(), validator.Int64Request{Path: path.Root("value"), ConfigValue: types.Int64Value(candidate)}, response)
		}
		require.True(t, response.Diagnostics.HasError(), "%d should be refused", candidate)
	}
}

// The two trigger types read disjoint sets of attributes, and Octopus answers a
// request with either an explicit refusal or its own default for an attribute
// the request omits - a relative trigger without a unit comes back with Hours,
// and an absolute trigger without a date is read as the year 1, which activates
// the phase at once. Every shape below is now refused before it is sent.
func TestValidateFeatureFlagTrigger(t *testing.T) {
	for name, test := range map[string]struct {
		trigger        featureFlagTriggerRequest
		phaseIsEnabled bool
		wantErr        string
	}{
		"a relative trigger with a delay": {
			trigger: featureFlagTriggerRequest{Type: "relative-to-previous-phase", Unit: "Days", Value: featureFlagAdversarialInt64(7)},
		},
		"a relative trigger without a unit": {
			trigger: featureFlagTriggerRequest{Type: "relative-to-previous-phase", Value: featureFlagAdversarialInt64(7)},
			wantErr: "must set unit to Hours or Days",
		},
		"a relative trigger without a value": {
			trigger: featureFlagTriggerRequest{Type: "relative-to-previous-phase", Unit: "Hours"},
			wantErr: "must set value",
		},
		"a relative trigger with a zero delay": {
			trigger: featureFlagTriggerRequest{Type: "relative-to-previous-phase", Unit: "Hours", Value: featureFlagAdversarialInt64(0)},
			wantErr: "delay greater than zero",
		},
		"a relative trigger with a negative delay": {
			trigger: featureFlagTriggerRequest{Type: "relative-to-previous-phase", Unit: "Hours", Value: featureFlagAdversarialInt64(-3)},
			wantErr: "delay greater than zero",
		},
		"a relative trigger carrying enable_at": {
			trigger: featureFlagTriggerRequest{Type: "relative-to-previous-phase", Unit: "Hours", Value: featureFlagAdversarialInt64(1), EnableAt: "2027-06-01T09:30:00"},
			wantErr: "must not populate enable_at",
		},
		"a relative trigger carrying a timezone": {
			trigger: featureFlagTriggerRequest{Type: "relative-to-previous-phase", Unit: "Hours", Value: featureFlagAdversarialInt64(1), Timezone: "UTC"},
			wantErr: "must not populate timezone",
		},
		"a relative trigger past the year 9999": {
			trigger: featureFlagTriggerRequest{Type: "relative-to-previous-phase", Unit: "Days", Value: featureFlagAdversarialInt64(5000000)},
			wantErr: "year 9999",
		},
		"an absolute trigger in the future": {
			trigger: featureFlagTriggerRequest{Type: "absolute-date", EnableAt: "2999-06-01T09:30:00", Timezone: "UTC"},
		},
		"an absolute trigger on an enabled phase": {
			trigger:        featureFlagTriggerRequest{Type: "absolute-date", EnableAt: "2000-06-01T09:30:00", Timezone: "UTC"},
			phaseIsEnabled: true,
		},
		"an absolute trigger without a date": {
			trigger: featureFlagTriggerRequest{Type: "absolute-date", Timezone: "UTC"},
			wantErr: "must set enable_at",
		},
		"an absolute trigger without a timezone": {
			trigger: featureFlagTriggerRequest{Type: "absolute-date", EnableAt: "2999-06-01T09:30:00"},
			wantErr: "requires a timezone",
		},
		"an absolute trigger carrying a unit": {
			trigger: featureFlagTriggerRequest{Type: "absolute-date", EnableAt: "2999-06-01T09:30:00", Timezone: "UTC", Unit: "Days"},
			wantErr: "must not populate unit",
		},
		"an absolute trigger carrying a value": {
			trigger: featureFlagTriggerRequest{Type: "absolute-date", EnableAt: "2999-06-01T09:30:00", Timezone: "UTC", Value: featureFlagAdversarialInt64(1)},
			wantErr: "must not populate value",
		},
		"an absolute trigger in the past on a disabled phase": {
			trigger: featureFlagTriggerRequest{Type: "absolute-date", EnableAt: "2000-06-01T09:30:00", Timezone: "UTC"},
			wantErr: "which has passed",
		},
		"an absolute trigger in a zone Go cannot resolve makes no claim": {
			// Octopus knows Windows zone identifiers the Go time package does
			// not, so the past-date check cannot run and the write proceeds.
			trigger: featureFlagTriggerRequest{Type: "absolute-date", EnableAt: "2000-06-01T09:30:00", Timezone: "AUS Eastern Standard Time"},
		},
		"an unsupported trigger type": {
			trigger: featureFlagTriggerRequest{Type: "cron"},
			wantErr: "is not a supported trigger type",
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := validateFeatureFlagTrigger(test.trigger, test.phaseIsEnabled)
			if test.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, test.wantErr)
		})
	}
}

// A phase holds at most one trigger, and the enabled phases of an environment
// have to come before its disabled ones. Both used to fail at apply time with a
// server message.
func TestValidateFeatureFlagEnvironmentsTriggerRules(t *testing.T) {
	rules := []featureFlagRuleRequest{{
		Name: "half of the tenants",
		Conditions: []featureFlagConditionRequest{{
			Type:       "percentage-by-tenant",
			Percentage: featureFlagAdversarialInt64(50),
		}},
	}}

	err := validateFeatureFlagEnvironments([]featureFlagEnvironmentRequest{
		{
			DeploymentEnvironmentID: "Environments-1",
			Phases: []featureFlagPhaseRequest{
				{Name: "Beta cohort", Rules: rules},
				{
					Name:  "Everyone else",
					Rules: rules,
					Triggers: []featureFlagTriggerRequest{
						{Type: "relative-to-previous-phase", Unit: "Days", Value: featureFlagAdversarialInt64(7)},
						{Type: "absolute-date", EnableAt: "2999-01-01T00:00:00", Timezone: "UTC"},
					},
				},
			},
		},
	})
	require.ErrorContains(t, err, "has 2 triggers; a phase can have at most one")

	err = validateFeatureFlagEnvironments([]featureFlagEnvironmentRequest{
		{
			DeploymentEnvironmentID: "Environments-1",
			Phases: []featureFlagPhaseRequest{
				{Name: "Beta cohort", IsEnabled: true, Rules: rules},
				{Name: "Paused", IsEnabled: false, Rules: rules},
				{Name: "Everyone else", IsEnabled: true, Rules: rules},
			},
		},
	})
	require.ErrorContains(t, err, "the phase 'Everyone else' cannot be enabled while the earlier phase 'Paused' is disabled")

	// A disabled phase after the enabled ones is fine, and so is a trigger that
	// carries the delay it needs.
	err = validateFeatureFlagEnvironments([]featureFlagEnvironmentRequest{
		{
			DeploymentEnvironmentID: "Environments-1",
			Phases: []featureFlagPhaseRequest{
				{Name: "Beta cohort", IsEnabled: true, Rules: rules},
				{
					Name:     "Everyone else",
					Rules:    rules,
					Triggers: []featureFlagTriggerRequest{{Type: "relative-to-previous-phase", Unit: "Days", Value: featureFlagAdversarialInt64(7)}},
				},
				{Name: "Paused", IsEnabled: false, Rules: rules},
			},
		},
	})
	require.NoError(t, err)
}

// Octopus answers an environment identifier in its own capitalisation, and a
// configuration that spells one in another case still names the same
// environment. The reordering that lines configuration and response up
// positionally has to match on the value, not on the spelling.
func TestOrderFeatureFlagEnvironmentsIgnoresCase(t *testing.T) {
	found := []featureFlagEnvironment{
		{DeploymentEnvironmentID: "Environments-1"},
		{DeploymentEnvironmentID: "Environments-2"},
		{DeploymentEnvironmentID: "Environments-3"},
	}

	ordered := orderFeatureFlagEnvironments(found, []string{"environments-3", "ENVIRONMENTS-1"})
	require.Equal(t, []string{"Environments-3", "Environments-1", "Environments-2"}, featureFlagEnvironmentIDs(ordered))
}

// The collections Octopus keeps in tables of its own are restated with the
// spellings the configuration used, but only where the configuration holds the
// same members ignoring case. Anything else - a different membership, a repeated
// spelling, a set the configuration leaves out - keeps the server's answer.
func TestKeepSetCasing(t *testing.T) {
	set := func(values ...string) types.Set {
		elements := make([]attr.Value, len(values))
		for index, value := range values {
			elements[index] = types.StringValue(value)
		}
		return types.SetValueMust(types.StringType, elements)
	}

	target := []string{"Tenants-3"}
	keepSetCasing(&target, set("tenants-3"))
	require.Equal(t, []string{"tenants-3"}, target)

	// A different membership names different entities.
	target = []string{"Tenants-3"}
	keepSetCasing(&target, set("Tenants-9"))
	require.Equal(t, []string{"Tenants-3"}, target)

	// A different length names a different set.
	target = []string{"Tenants-3"}
	keepSetCasing(&target, set("tenants-3", "tenants-4"))
	require.Equal(t, []string{"Tenants-3"}, target)

	// Two spellings of the same member cannot be told apart from one answer.
	target = []string{"Tenants-3", "Tenants-4"}
	keepSetCasing(&target, set("tenants-3", "TENANTS-3"))
	require.Equal(t, []string{"Tenants-3", "Tenants-4"}, target)

	// A set the configuration leaves out keeps the answer.
	target = []string{"Tenants-3"}
	keepSetCasing(&target, types.SetNull(types.StringType))
	require.Equal(t, []string{"Tenants-3"}, target)
	keepSetCasing(&target, types.SetUnknown(types.StringType))
	require.Equal(t, []string{"Tenants-3"}, target)

	// An empty answer with an empty configuration stays empty.
	empty := []string{}
	keepSetCasing(&empty, types.SetNull(types.StringType))
	require.Empty(t, empty)
}

// Octopus answers every identifier in its own capitalisation - a project
// addressed as "projects-1" comes back as "Projects-1" - and the plan holds what
// the author wrote, so storing the answer would end every apply with an
// inconsistent result. The configured spelling is kept where it names the same
// entity, and left alone where it differs beyond its case.
func TestKeepConfiguredIDCasing(t *testing.T) {
	configured := func(tenantIDs []string, tags []string) *schemas.FeatureFlagResourceModel {
		condition := types.ObjectValueMust(schemas.FeatureFlagResourceConditionObjectType(), map[string]attr.Value{
			"type":       types.StringValue("tenant-is-one-of"),
			"tenant_ids": types.SetValueMust(types.StringType, featureFlagAdversarialStringValues(tenantIDs...)),
			"tags":       types.SetNull(types.StringType),
			"key":        types.StringNull(),
			"values":     types.SetNull(types.StringType),
			"version":    types.StringNull(),
			"percentage": types.Int64Null(),
		})
		rule := types.ObjectValueMust(schemas.FeatureFlagResourceRuleObjectType(), map[string]attr.Value{
			"name": types.StringValue("named tenants"),
			"conditions": types.ListValueMust(types.ObjectType{AttrTypes: schemas.FeatureFlagResourceConditionObjectType()},
				[]attr.Value{condition}),
		})
		phase := types.ObjectValueMust(schemas.FeatureFlagResourcePhaseObjectType(), map[string]attr.Value{
			"id":         types.StringNull(),
			"name":       types.StringValue("Beta cohort"),
			"is_enabled": types.BoolValue(true),
			"enabled_at": types.StringNull(),
			"due_at":     types.StringNull(),
			"rules": types.ListValueMust(types.ObjectType{AttrTypes: schemas.FeatureFlagResourceRuleObjectType()},
				[]attr.Value{rule}),
			"triggers": types.ListNull(types.ObjectType{AttrTypes: schemas.FeatureFlagTriggerObjectType()}),
		})
		environment := types.ObjectValueMust(schemas.FeatureFlagResourceEnvironmentObjectType(), map[string]attr.Value{
			"environment_id": types.StringValue("environments-2"),
			"is_enabled":     types.BoolValue(true),
			"phases": types.ListValueMust(types.ObjectType{AttrTypes: schemas.FeatureFlagResourcePhaseObjectType()},
				[]attr.Value{phase}),
		})

		var tagSet types.Set
		if tags == nil {
			tagSet = types.SetNull(types.StringType)
		} else {
			tagSet = types.SetValueMust(types.StringType, featureFlagAdversarialStringValues(tags...))
		}

		return &schemas.FeatureFlagResourceModel{
			ProjectID: types.StringValue("projects-1"),
			SpaceID:   types.StringValue("spaces-1"),
			Environments: types.ListValueMust(types.ObjectType{AttrTypes: schemas.FeatureFlagResourceEnvironmentObjectType()},
				[]attr.Value{environment}),
			Tags: tagSet,
		}
	}

	flag := func() *featureFlag {
		return &featureFlag{
			ProjectID: "Projects-1",
			SpaceID:   "Spaces-1",
			Environments: []featureFlagEnvironment{
				{
					DeploymentEnvironmentID: "Environments-2",
					Phases: []featureFlagPhase{
						{
							Rules: []featureFlagRule{
								{
									Conditions: []featureFlagCondition{
										{Type: "tenant-is-one-of", TenantIDs: []string{"Tenants-3", "Tenants-4"}},
									},
								},
							},
						},
					},
				},
			},
			Tags: []string{"Feature Flags/Beta"},
		}
	}

	t.Run("the configuration spells the same identifiers in another case", func(t *testing.T) {
		var diags diag.Diagnostics
		model := flag()
		keepConfiguredIDCasing(context.Background(), model, configured([]string{"tenants-3", "TENANTS-4"}, []string{"feature flags/beta"}), &diags)
		require.False(t, diags.HasError())

		require.Equal(t, "projects-1", model.ProjectID)
		require.Equal(t, "spaces-1", model.SpaceID)
		require.Equal(t, "environments-2", model.Environments[0].DeploymentEnvironmentID)
		require.Equal(t, []string{"tenants-3", "TENANTS-4"}, model.Environments[0].Phases[0].Rules[0].Conditions[0].TenantIDs)
		require.Equal(t, []string{"feature flags/beta"}, model.Tags)
	})

	t.Run("an identifier that differs beyond its case names another entity", func(t *testing.T) {
		var diags diag.Diagnostics
		model := flag()
		model.ProjectID = "Projects-999"
		model.SpaceID = "Spaces-999"
		model.Environments[0].DeploymentEnvironmentID = "Environments-999"
		model.Environments[0].Phases[0].Rules[0].Conditions[0].TenantIDs = []string{"Tenants-3", "Tenants-9"}
		model.Tags = []string{"Feature Flags/Other"}

		keepConfiguredIDCasing(context.Background(), model, configured([]string{"tenants-3", "tenants-4"}, []string{"feature flags/beta"}), &diags)
		require.False(t, diags.HasError())

		require.Equal(t, "Projects-999", model.ProjectID)
		require.Equal(t, "Spaces-999", model.SpaceID)
		require.Equal(t, "Environments-999", model.Environments[0].DeploymentEnvironmentID)
		require.Equal(t, []string{"Tenants-3", "Tenants-9"}, model.Environments[0].Phases[0].Rules[0].Conditions[0].TenantIDs)
		require.Equal(t, []string{"Feature Flags/Other"}, model.Tags)
	})

	t.Run("a configuration that leaves the identifiers out keeps the answer", func(t *testing.T) {
		var diags diag.Diagnostics
		model := flag()
		model.ProjectID = "Projects-1"
		model.SpaceID = "Spaces-1"
		model.Environments[0].DeploymentEnvironmentID = "Environments-2"
		model.Tags = []string{"Feature Flags/Beta"}

		keepConfiguredIDCasing(context.Background(), model, &schemas.FeatureFlagResourceModel{
			ProjectID:    types.StringNull(),
			SpaceID:      types.StringNull(),
			Environments: types.ListNull(types.ObjectType{AttrTypes: schemas.FeatureFlagResourceEnvironmentObjectType()}),
			Tags:         types.SetNull(types.StringType),
		}, &diags)
		require.False(t, diags.HasError())

		require.Equal(t, "Projects-1", model.ProjectID)
		require.Equal(t, "Spaces-1", model.SpaceID)
		require.Equal(t, "Environments-2", model.Environments[0].DeploymentEnvironmentID)
		require.Equal(t, []string{"Tenants-3", "Tenants-4"}, model.Environments[0].Phases[0].Rules[0].Conditions[0].TenantIDs)
		require.Equal(t, []string{"Feature Flags/Beta"}, model.Tags)
	})
}

func featureFlagAdversarialStringValues(values ...string) []attr.Value {
	elements := make([]attr.Value, len(values))
	for index, value := range values {
		elements[index] = types.StringValue(value)
	}
	return elements
}

// wallClockInstant reads an unzoned date and time in the zone it is written in,
// and makes no claim about a value it cannot read: a date that does not exist,
// or a Windows zone identifier the Go time package does not know.
func TestWallClockInstant(t *testing.T) {
	instant, ok := wallClockInstant("2027-06-01T09:30:00", "UTC")
	require.True(t, ok)
	require.True(t, instant.Equal(time.Date(2027, 6, 1, 9, 30, 0, 0, time.UTC)))

	instant, ok = wallClockInstant("2027-06-01T09:30:00.123", "UTC")
	require.True(t, ok)
	require.Equal(t, 123000000, instant.Nanosecond())

	for _, value := range [][2]string{
		{"2027-02-30T00:00:00", "UTC"},
		{"2027-06-01T09:30:00", "AUS Eastern Standard Time"},
		{"not a date", "UTC"},
	} {
		_, ok := wallClockInstant(value[0], value[1])
		require.False(t, ok, "%q in %q should not be readable", value[0], value[1])
	}
}

// A relative trigger's delay is added to the previous phase's activation time
// and has to fit in a .NET DateTimeOffset, whose last year is 9999. The bound is
// measured from now, so a delay near it is refused even where Octopus would have
// accepted it.
func TestMaxTriggerDelay(t *testing.T) {
	days, ok := maxTriggerDelay("Days")
	require.True(t, ok)
	require.Greater(t, days, int64(2000000))

	hours, ok := maxTriggerDelay("Hours")
	require.True(t, ok)
	require.Greater(t, hours, days)

	for _, unit := range []string{"", "Weeks", "Hours ", "days"} {
		limit, ok := maxTriggerDelay(unit)
		require.False(t, ok, "%q should not be a unit", unit)
		require.Zero(t, limit)
	}
}

// An import identifier is used to build a request path, so a part carrying a
// separator or a dot segment is refused rather than turned into an address the
// caller did not name. Octopus accepts an identifier in any case and answers its
// own, so the case of a well-formed part is not checked.
func TestFeatureFlagImportRefusesMalformedIDs(t *testing.T) {
	r := &featureFlagResource{}

	for _, id := range []string{
		"",
		"banana",
		"Projects-1",
		"FeatureToggles-1",
		"Projects-1:",
		":FeatureToggles-1",
		"Projects-abc:FeatureToggles-1",
		"Projects-1:FeatureToggles-abc",
		"Projects-1:FeatureToggles-1:extra",
		"Projects 1:FeatureToggles-1",
		"Projects-1:FeatureToggles- 1",
		"Projects-1:FeatureToggles-1 ",
		"../../etc:FeatureToggles-1",
		"Projects-1:../../etc",
	} {
		t.Run(fmt.Sprintf("%q", id), func(t *testing.T) {
			resp := &frameworkresource.ImportStateResponse{}
			r.ImportState(context.Background(), frameworkresource.ImportStateRequest{ID: id}, resp)
			require.True(t, resp.Diagnostics.HasError(), "import of %q was not refused", id)
		})
	}

	for _, id := range []string{
		"Projects-123:FeatureToggles-1",
		"projects-123:featuretoggles-1",
		"PROJECTS-123:FEATURETOGGLES-1",
	} {
		t.Run(fmt.Sprintf("%q", id), func(t *testing.T) {
			schema := schemas.FeatureFlagSchema{}.GetResourceSchema()
			nullRaw := tftypes.NewValue(schema.Type().TerraformType(context.Background()), nil)
			resp := &frameworkresource.ImportStateResponse{State: tfsdk.State{Schema: schema, Raw: nullRaw}}
			r.ImportState(context.Background(), frameworkresource.ImportStateRequest{ID: id}, resp)
			require.False(t, resp.Diagnostics.HasError(), "import of %q was refused", id)

			// The state holds the spelling the import identifier used; Octopus
			// resolves the identifier to its own capitalisation on the read.
			var projectID types.String
			require.False(t, resp.State.GetAttribute(context.Background(), path.Root("project_id"), &projectID).HasError())
			want, _, _ := strings.Cut(id, ":")
			require.Equal(t, want, projectID.ValueString())
		})
	}
}

// The identifiers Octopus resolves case-insensitively used to come back in its
// own capitalisation and end every apply with an inconsistent result, or leave
// the next plan holding a change that cannot be made. The state now keeps the
// spelling the configuration wrote.
func TestAccFeatureFlagIdentifiersKeepTheConfigurationCasing(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()
	flagPrefix := "octopusdeploy_feature_flag." + resourceID

	// octopusdeploy_tag_set does not know the scope of feature flags
	tagSet := tagsets.NewTagSet(resourceID)
	tagSet.Scopes = []tagsets.TagSetScope{"Feature Flag"}
	tagSet.Tags = []*tagsets.Tag{tagsets.NewTag("cohort", "#333333")}
	tagSet, err := tagsets.Add(octoClient, tagSet)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, tagsets.DeleteByID(octoClient, tagSet.SpaceID, tagSet.ID)) })

	config := testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id  = lower(octopusdeploy_project.%[1]s.id)
  name        = "%[1]s flag"
  slug        = "%[1]s-flag"
  description = "identifiers written in another case"

  environments = [
    {
      environment_id = lower(octopusdeploy_environment.%[1]s_beta.id)
      is_enabled     = true

      phases = [
        {
          name       = "Beta cohort"
          is_enabled = true

          rules = [
            {
              name = "named tenants"

              conditions = [
                {
                  type       = "tenant-is-one-of"
                  tenant_ids = [lower(octopusdeploy_tenant.%[1]s.id)]
                }
              ]
            }
          ]
        }
      ]
    }
  ]

  tags = [upper("%[2]s/cohort")]
}
`, resourceID, resourceID)

	// The state has to hold the lower-case and upper-case spellings the
	// configuration wrote, not the ones Octopus answers.
	checks := func(s *terraform.State) error {
		flag, ok := s.RootModule().Resources[flagPrefix]
		if !ok {
			return fmt.Errorf("not found: %s", flagPrefix)
		}

		project, ok := s.RootModule().Resources["octopusdeploy_project."+resourceID]
		if !ok {
			return fmt.Errorf("not found: project")
		}
		environment, ok := s.RootModule().Resources["octopusdeploy_environment."+resourceID+"_beta"]
		if !ok {
			return fmt.Errorf("not found: environment")
		}
		tenant, ok := s.RootModule().Resources["octopusdeploy_tenant."+resourceID]
		if !ok {
			return fmt.Errorf("not found: tenant")
		}

		if got, want := flag.Primary.Attributes["project_id"], strings.ToLower(project.Primary.Attributes["id"]); got != want {
			return fmt.Errorf("project_id is %q, want the configuration's spelling %q", got, want)
		}
		if got, want := flag.Primary.Attributes["environments.0.environment_id"], strings.ToLower(environment.Primary.Attributes["id"]); got != want {
			return fmt.Errorf("environment_id is %q, want the configuration's spelling %q", got, want)
		}

		if flag.Primary.Attributes["environments.0.phases.0.rules.0.conditions.0.tenant_ids.#"] != "1" {
			return fmt.Errorf("tenant_ids holds %s elements, want 1", flag.Primary.Attributes["environments.0.phases.0.rules.0.conditions.0.tenant_ids.#"])
		}
		if got, want := flag.Primary.Attributes["environments.0.phases.0.rules.0.conditions.0.tenant_ids.0"], strings.ToLower(tenant.Primary.Attributes["id"]); got != want {
			return fmt.Errorf("tenant_ids[0] is %q, want the configuration's spelling %q", got, want)
		}

		if flag.Primary.Attributes["tags.#"] != "1" {
			return fmt.Errorf("tags holds %s elements, want 1", flag.Primary.Attributes["tags.#"])
		}
		if got, want := flag.Primary.Attributes["tags.0"], strings.ToUpper(resourceID+"/cohort"); got != want {
			return fmt.Errorf("tags[0] is %q, want the configuration's spelling %q", got, want)
		}

		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  resource.ComposeTestCheckFunc(testAccFeatureFlagExists(flagPrefix), checks),
			},
			{
				// The applied flag plans empty: the capitalisation Octopus
				// answered did not leak into the plan.
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(flagPrefix, plancheck.ResourceActionNoop),
					},
				},
			},
		},
	})
}

const featureFlagAdversarialRule = `{
          name = "half of the tenants"

          conditions = [
            {
              type       = "percentage-by-tenant"
              percentage = 50
            }
          ]
        }`

func testAccFeatureFlagAdversarialConfig(resourceID string, phases string) string {
	return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s flag"
  slug       = "%[1]s-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        %[2]s
      ]
    }
  ]
}
`, resourceID, phases)
}

// The trigger shapes Octopus either refuses or answers with a default of its
// own are now refused before they are sent, with a message naming the phase and
// the attribute at fault.
func TestAccFeatureFlagRejectsTriggersOctopusWouldAnswerDifferently(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()

	steps := []struct {
		name    string
		phases  string
		pattern string
	}{
		{
			"a relative trigger without a unit",
			`{
          name       = "Beta cohort"
          is_enabled = true
          rules      = [%[1]s]
        },
        {
          name       = "Everyone else"
          is_enabled = true
          rules      = [%[1]s]

          triggers = [
            {
              type  = "relative-to-previous-phase"
              value = 7
            }
          ]
        }`,
			`(?s)must\s+set\s+unit\s+to\s+Hours\s+or\s+Days`,
		},
		{
			"an absolute trigger without a date",
			`{
          name       = "Beta cohort"
          is_enabled = true
          rules      = [%[1]s]
        },
        {
          name       = "Everyone else"
          is_enabled = true
          rules      = [%[1]s]

          triggers = [
            {
              type     = "absolute-date"
              timezone = "UTC"
            }
          ]
        }`,
			`(?s)must\s+set\s+enable_at`,
		},
		{
			"an absolute trigger that has passed on a disabled phase",
			`{
          name       = "Beta cohort"
          is_enabled = true
          rules      = [%[1]s]
        },
        {
          name       = "Everyone else"
          is_enabled = false
          rules      = [%[1]s]

          triggers = [
            {
              type      = "absolute-date"
              enable_at = "2000-06-01T09:30:00"
              timezone  = "UTC"
            }
          ]
        }`,
			`(?s)which\s+has\s+passed`,
		},
		{
			"a relative trigger carrying a date",
			`{
          name       = "Beta cohort"
          is_enabled = true
          rules      = [%[1]s]
        },
        {
          name       = "Everyone else"
          is_enabled = true
          rules      = [%[1]s]

          triggers = [
            {
              type      = "relative-to-previous-phase"
              unit      = "Days"
              value     = 7
              enable_at = "2027-06-01T09:30:00"
            }
          ]
        }`,
			`(?s)must\s+not\s+populate\s+enable_at`,
		},
		{
			"a phase with two triggers",
			`{
          name       = "Beta cohort"
          is_enabled = true
          rules      = [%[1]s]
        },
        {
          name       = "Everyone else"
          is_enabled = true
          rules      = [%[1]s]

          triggers = [
            {
              type  = "relative-to-previous-phase"
              unit  = "Days"
              value = 7
            },
            {
              type      = "absolute-date"
              enable_at = "2999-01-01T00:00:00"
              timezone  = "UTC"
            }
          ]
        }`,
			`(?s)at\s+most\s+one`,
		},
		{
			"an enabled phase after a disabled one",
			`{
          name       = "Beta cohort"
          is_enabled = false
          rules      = [%[1]s]
        },
        {
          name       = "Everyone else"
          is_enabled = true
          rules      = [%[1]s]
        }`,
			`(?s)cannot\s+be\s+enabled\s+while\s+the\s+earlier\s+phase`,
		},
	}

	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			config := fmt.Sprintf(testAccFeatureFlagAdversarialConfig(resourceID, step.phases), featureFlagAdversarialRule)
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{
						Config:      config,
						ExpectError: regexp.MustCompile(step.pattern),
					},
				},
			})
		})
	}
}

// The shapes a schema validator can see are refused while planning, so no apply
// happens and nothing is left behind.
func TestAccFeatureFlagRefusesWhatThePlanCanRefuse(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()

	buildConfig := func(name string, phases string) string {
		return testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[2]s"
  slug       = "%[1]s-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true

      phases = [
        %[3]s
      ]
    }
  ]
}
`, resourceID, name, phases)
	}

	onePhase := fmt.Sprintf(`{
          name       = "Beta cohort"
          is_enabled = true
          rules      = [%s]
        }`, featureFlagAdversarialRule)

	absoluteTrigger := func(enableAt string) string {
		return fmt.Sprintf(`{
          name       = "Everyone else"
          is_enabled = true
          rules      = [%s]

          triggers = [
            {
              type      = "absolute-date"
              enable_at = "%s"
              timezone  = "UTC"
            }
          ]
        }`, featureFlagAdversarialRule, enableAt)
	}

	relativeTrigger := func(value string) string {
		return fmt.Sprintf(`{
          name       = "Everyone else"
          is_enabled = true
          rules      = [%s]

          triggers = [
            {
              type  = "relative-to-previous-phase"
              unit  = "Days"
              value = %s
            }
          ]
        }`, featureFlagAdversarialRule, value)
	}

	for name, step := range map[string]struct {
		config  string
		pattern string
	}{
		"a date that does not exist": {
			config:  buildConfig(resourceID+" flag", onePhase+",\n        "+absoluteTrigger("2027-02-30T00:00:00")),
			pattern: `(?s)is\s+not\s+a\s+real\s+one`,
		},
		"a delay past an int32": {
			config:  buildConfig(resourceID+" flag", onePhase+",\n        "+relativeTrigger("2147483648")),
			pattern: `(?s)value\s+must\s+be\s+at\s+most\s+2147483647`,
		},
		"a name of 201 characters": {
			config:  buildConfig(strings.Repeat("a", 201), onePhase),
			pattern: `(?s)string\s+length\s+must\s+be\s+between\s+1\s+and\s+200`,
		},
		"a name of nothing but white space": {
			config:  buildConfig("   ", onePhase),
			pattern: `(?s)must\s+hold\s+something\s+other\s+than\s+white\s+space`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{
						Config:      step.config,
						PlanOnly:    true,
						ExpectError: regexp.MustCompile(step.pattern),
					},
				},
			})
		})
	}
}

// An environment with no phases is on for everyone while it is enabled - Octopus
// evaluates such an environment as enabled with nothing to match - so the phases
// are what narrows a flag down to a cohort. The shape has to converge: Octopus
// stores the environment without phases and the flag plans empty afterwards.
func TestAccFeatureFlagEnvironmentWithNoPhasesConverges(t *testing.T) {
	t.Parallel()
	resourceID := testAccFeatureFlagResourceID()
	flagPrefix := "octopusdeploy_feature_flag." + resourceID

	config := testAccFeatureFlagFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_feature_flag" "%[1]s" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s flag"
  slug       = "%[1]s-flag"

  environments = [
    {
      environment_id = octopusdeploy_environment.%[1]s_beta.id
      is_enabled     = true
    }
  ]
}
`, resourceID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccFeatureFlagExists(flagPrefix),
					resource.TestCheckResourceAttr(flagPrefix, "environments.#", "1"),
					resource.TestCheckResourceAttr(flagPrefix, "environments.0.phases.#", "0"),
				),
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(flagPrefix, plancheck.ResourceActionNoop),
					},
				},
			},
		},
	})
}
