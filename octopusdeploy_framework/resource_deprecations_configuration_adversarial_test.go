package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	frameworkResource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const deprecationsToggle = "DeprecationsConfigurationFeatureToggle"

// deprecationsOctopus behaves like the endpoint of Octopus: a write changes only the settings it names.
type deprecationsOctopus struct {
	settings map[string]bool
	hidden   bool
	// undo is how many writes another client overwrites at the same moment.
	undo   int
	writes []map[string]any
}

func (o *deprecationsOctopus) resource(t *testing.T, toggles map[string]bool, version string) *configurationSectionResource {
	settle := configurationFieldSettleTime
	configurationFieldSettleTime = time.Millisecond
	t.Cleanup(func() { configurationFieldSettleTime = settle })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/deprecationsconfiguration" {
			_, _ = w.Write([]byte(`{"Application":"Octopus Deploy","Version":"2027.1.1","Id":"Spaces-1","Items":[],"Links":{}}`))
			return
		}
		if o.hidden {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"title":"Not Found","status":404}`))
			return
		}
		if r.Method == http.MethodPost {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			o.writes = append(o.writes, body)
			if o.undo > 0 {
				o.undo--
			} else {
				for name, value := range body {
					o.settings[name] = value.(bool)
				}
			}
		}
		answer := map[string]any{}
		for name, enabled := range o.settings {
			answer[name] = map[string]any{"Enabled": enabled, "LastEnabledAt": nil}
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	octopus, err := client.NewClient(nil, address, "API-FAKE", "Spaces-1")
	require.NoError(t, err)
	return &configurationSectionResource{
		Config:  &Config{Client: octopus, FeatureToggles: toggles, OctopusVersion: version},
		section: configurationSectionByName(t, "deprecations_configuration"),
	}
}

// deprecationsValue builds a config, plan or state. A setting that is not given is null.
func deprecationsValue(r *configurationSectionResource, settings map[string]any) tftypes.Value {
	schema := r.section.GetResourceSchema()
	objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, settings[name])
	}
	return tftypes.NewValue(objectType, values)
}

func newDeprecationsOctopus() *deprecationsOctopus {
	return &deprecationsOctopus{settings: map[string]bool{"UserOnboardingLegacyMode": true, "AzureCloudServiceLegacyMode": false, "ScriptCSLegacyMode": true}}
}

func TestDeprecationsConfigurationWritesOnlyWhatDiffers(t *testing.T) {
	apply := func(r *configurationSectionResource, settings map[string]any) error {
		value := deprecationsValue(r, settings)
		_, err := r.write(context.Background(), value, value, value.Type())
		return err
	}

	t.Run("nothing differs", func(t *testing.T) {
		octopus := newDeprecationsOctopus()
		require.NoError(t, apply(octopus.resource(t, nil, ""), map[string]any{"script_cs_legacy_mode": true, "azure_cloud_service_legacy_mode": false}))
		require.Empty(t, octopus.writes)
	})
	t.Run("one differs", func(t *testing.T) {
		octopus := newDeprecationsOctopus()
		require.NoError(t, apply(octopus.resource(t, nil, ""), map[string]any{"script_cs_legacy_mode": true, "azure_cloud_service_legacy_mode": true}))
		require.Equal(t, []map[string]any{{"AzureCloudServiceLegacyMode": true}}, octopus.writes)
	})
	t.Run("another client undoes the write", func(t *testing.T) {
		octopus := newDeprecationsOctopus()
		octopus.undo = 2
		require.NoError(t, apply(octopus.resource(t, nil, ""), map[string]any{"script_cs_legacy_mode": false}))
		require.Len(t, octopus.writes, 3)
		require.False(t, octopus.settings["ScriptCSLegacyMode"])
	})
	t.Run("another client keeps undoing it", func(t *testing.T) {
		octopus := newDeprecationsOctopus()
		octopus.undo = 100
		require.ErrorContains(t, apply(octopus.resource(t, nil, ""), map[string]any{"script_cs_legacy_mode": false}), "changed back each time")
		require.Len(t, octopus.writes, configurationFieldWriteAttempts)
	})
	t.Run("Octopus does not have the setting", func(t *testing.T) {
		octopus := newDeprecationsOctopus()
		delete(octopus.settings, "UserOnboardingLegacyMode")
		require.ErrorContains(t, apply(octopus.resource(t, nil, ""), map[string]any{"user_onboarding_legacy_mode": true}), "does not have the setting user_onboarding_legacy_mode")
		require.Empty(t, octopus.writes)
	})
	t.Run("the settings are hidden", func(t *testing.T) {
		octopus := newDeprecationsOctopus()
		octopus.hidden = true
		require.ErrorContains(t, apply(octopus.resource(t, nil, ""), map[string]any{"script_cs_legacy_mode": false}), deprecationsToggle)
	})
	t.Run("Octopus no longer lists the feature toggle", func(t *testing.T) {
		octopus := newDeprecationsOctopus()
		require.NoError(t, apply(octopus.resource(t, map[string]bool{"another": true}, ""), map[string]any{"script_cs_legacy_mode": false}))
		require.False(t, octopus.settings["ScriptCSLegacyMode"])
	})
}

// Octopus answers 404 while the toggle is off. The settings were dropped from the state, and creating them again failed.
func TestDeprecationsConfigurationReadWhileHidden(t *testing.T) {
	imported := map[string]any{"id": "deprecations"}
	applied := map[string]any{"id": "deprecations", "script_cs_legacy_mode": false}
	for name, test := range map[string]struct {
		toggles          map[string]bool
		state            map[string]any
		removed          bool
		warnings, errors int
	}{
		"toggle off":              {toggles: map[string]bool{deprecationsToggle: false}, state: applied, warnings: 1},
		"toggle off, import":      {toggles: map[string]bool{deprecationsToggle: false}, state: imported, errors: 1},
		"toggle on":               {toggles: map[string]bool{deprecationsToggle: true}, state: applied, removed: true},
		"toggle no longer listed": {toggles: map[string]bool{}, state: applied, removed: true},
	} {
		t.Run(name, func(t *testing.T) {
			octopus := newDeprecationsOctopus()
			octopus.hidden = true
			r := octopus.resource(t, test.toggles, "")
			state := tfsdk.State{Schema: r.section.GetResourceSchema(), Raw: deprecationsValue(r, test.state)}
			response := frameworkResource.ReadResponse{State: state}
			r.Read(context.Background(), frameworkResource.ReadRequest{State: state}, &response)
			require.Equal(t, test.removed, response.State.Raw.IsNull())
			require.Equal(t, test.warnings, response.Diagnostics.WarningsCount())
			require.Equal(t, test.errors, response.Diagnostics.ErrorsCount())
		})
	}
}

func TestDeprecationsConfigurationDataSourceDoesNotNeedTheToggleToBeListed(t *testing.T) {
	octopus := newDeprecationsOctopus()
	r := octopus.resource(t, map[string]bool{}, "")
	source := &configurationSectionDataSource{Config: r.Config, section: r.section}
	read := func() datasource.ReadResponse {
		schema := r.section.GetDatasourceSchema()
		response := datasource.ReadResponse{State: tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(context.Background()), nil)}}
		source.Read(context.Background(), datasource.ReadRequest{}, &response)
		return response
	}
	require.Empty(t, read().Diagnostics)
	octopus.hidden = true
	response := read()
	require.True(t, response.Diagnostics.HasError())
	require.Contains(t, response.Diagnostics.Errors()[0].Detail(), deprecationsToggle)
}

func TestDeprecationsConfigurationPlanWarnings(t *testing.T) {
	all := map[string]any{"script_cs_legacy_mode": true, "azure_cloud_service_legacy_mode": true, "user_onboarding_legacy_mode": true}
	for name, test := range map[string]struct {
		version  string
		config   map[string]any
		toggles  map[string]bool
		warnings int
	}{
		"ScriptCS still exists":            {version: "2025.4.5398", config: all, warnings: 1},
		"ScriptCS is gone":                 {version: "2025.4.5399", config: all, warnings: 2},
		"Azure Cloud Service is gone too":  {version: "2026.2.4271", config: all, warnings: 3},
		"a local build":                    {version: "0.0.0-local", config: all, warnings: 3},
		"off":                              {version: "2027.1.1", config: map[string]any{"script_cs_legacy_mode": false}},
		"left out":                         {version: "2027.1.1", config: map[string]any{}},
		"not known yet":                    {version: "2027.1.1", config: map[string]any{"script_cs_legacy_mode": tftypes.UnknownValue}},
		"created while the toggle is off":  {version: "2027.1.1", config: map[string]any{}, toggles: map[string]bool{deprecationsToggle: false}, warnings: 1},
		"created, toggle no longer listed": {version: "2027.1.1", config: map[string]any{}, toggles: map[string]bool{}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newDeprecationsOctopus().resource(t, test.toggles, test.version)
			schema, value := r.section.GetResourceSchema(), deprecationsValue(r, test.config)
			request := frameworkResource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: schema, Raw: value},
				Plan:   tfsdk.Plan{Schema: schema, Raw: value},
				State:  tfsdk.State{Schema: schema, Raw: tftypes.NewValue(value.Type(), nil)},
			}
			response := frameworkResource.ModifyPlanResponse{Plan: request.Plan}
			r.ModifyPlan(context.Background(), request, &response)
			require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
			require.Equal(t, test.warnings, response.Diagnostics.WarningsCount(), "%v", response.Diagnostics)
		})
	}
}

// Every write of true sets LastEnabledAt again, and the portal counts seven days from it.
func TestAccDeprecationsConfigurationKeepsTheDateOfOtherSettings(t *testing.T) {
	parallelExclusive(t, "deprecations_configuration")
	TestAccPreCheck(t)
	section := configurationSectionByName(t, "deprecations_configuration")
	configuration := Config{Client: octoClient}
	configuration.SetFeatureToggles(context.Background())
	if !configuration.FeatureToggleEnabled(section.FeatureToggle) {
		t.Skipf("%s is not enabled on this Octopus Server", section.FeatureToggle)
	}

	read := func() (map[string]bool, string) {
		server, err := readConfigurationSection(octoClient, section)
		require.NoError(t, err)
		enabled := map[string]bool{}
		for _, field := range section.Fields {
			enabled[field.JSON], _ = server[field.JSON].(map[string]any)["Enabled"].(bool)
		}
		date, _ := server["ScriptCSLegacyMode"].(map[string]any)["LastEnabledAt"].(string)
		return enabled, date
	}
	write := func(settings map[string]any) {
		require.NoError(t, writeConfigurationSection(octoClient, section, settings))
	}

	before, _ := read()
	t.Cleanup(func() {
		settings := map[string]any{}
		for name, enabled := range before {
			settings[name] = enabled
		}
		write(settings)
	})
	write(map[string]any{"ScriptCSLegacyMode": true, "AzureCloudServiceLegacyMode": false})
	_, date := read()
	require.NotEmpty(t, date)

	config := func(azure bool) string {
		return fmt.Sprintf(`resource "octopusdeploy_deprecations_configuration" "test" {
  script_cs_legacy_mode           = true
  azure_cloud_service_legacy_mode = %t
}`, azure)
	}
	check := func(azure bool) resource.TestCheckFunc {
		return func(*terraform.State) error {
			enabled, now := read()
			if now != date {
				return fmt.Errorf("LastEnabledAt of ScriptCSLegacyMode moved from %s to %s", date, now)
			}
			if !enabled["ScriptCSLegacyMode"] || enabled["AzureCloudServiceLegacyMode"] != azure {
				return fmt.Errorf("unexpected settings %v", enabled)
			}
			return nil
		}
	}
	const address = "octopusdeploy_deprecations_configuration.test"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config(false), Check: check(false)},
			{Config: config(true), Check: check(true)},
			{
				// Drift is still corrected.
				PreConfig: func() { write(map[string]any{"AzureCloudServiceLegacyMode": false}) },
				Config:    config(true),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
				}},
				Check: check(true),
			},
			{ResourceName: address, ImportState: true, ImportStateId: "deprecations", ImportStateVerify: true},
			{Config: config(false), Check: check(false)},
		},
	})
}
