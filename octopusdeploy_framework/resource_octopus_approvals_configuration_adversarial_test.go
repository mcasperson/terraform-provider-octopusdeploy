package octopusdeploy_framework

import (
	"context"
	"testing"

	frameworkResource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

// octopusApprovalsToggle is the feature toggle the approvals feature runs behind: Octopus enables approvals only while
// the toggle and the is_enabled setting are both on, and the server stops listing the toggle once the feature is
// generally available.
const octopusApprovalsToggle = "octopus-approvals"

func octopusApprovalsConfigurationValue(r *configurationSectionResource, settings map[string]any) tftypes.Value {
	schema := r.section.GetResourceSchema()
	objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, settings[name])
	}
	return tftypes.NewValue(objectType, values)
}

// The setting is the master switch for approvals, and the feature runs behind a feature toggle: a plan that names true
// while the server lists the toggle as disabled expects approvals that the server does not gate on, and nothing else in
// the plan shows it. A plan that names false expects approvals off, which releases the tasks that wait for them, so the
// plan says it whatever the toggle does.
func TestOctopusApprovalsConfigurationToggleWarning(t *testing.T) {
	for name, test := range map[string]struct {
		setting   any
		toggles   map[string]bool
		warnings  int
		detailHas string
	}{
		"true, toggle disabled":    {setting: true, toggles: map[string]bool{octopusApprovalsToggle: false}, warnings: 1, detailHas: octopusApprovalsToggle},
		"true, toggle enabled":     {setting: true, toggles: map[string]bool{octopusApprovalsToggle: true}},
		"true, toggle not listed":  {setting: true, toggles: map[string]bool{}},
		"true, toggles unreadable": {setting: true},
		"true, another toggle off": {setting: true, toggles: map[string]bool{"some-other-toggle": false}},
		"false, toggle disabled":   {setting: false, toggles: map[string]bool{octopusApprovalsToggle: false}, warnings: 1, detailHas: "octopusdeploy_approval_rule"},
		"false, toggle enabled":    {setting: false, toggles: map[string]bool{octopusApprovalsToggle: true}, warnings: 1, detailHas: "octopusdeploy_approval_rule"},
		"left out":                 {setting: nil, toggles: map[string]bool{octopusApprovalsToggle: false}},
		"not known yet":            {setting: tftypes.UnknownValue, toggles: map[string]bool{octopusApprovalsToggle: false}},
	} {
		t.Run(name, func(t *testing.T) {
			r := &configurationSectionResource{
				Config:  &Config{FeatureToggles: test.toggles, OctopusVersion: "2027.1.1"},
				section: configurationSectionByName(t, "octopus_approvals_configuration"),
			}
			schema := r.section.GetResourceSchema()
			// The state holds approvals on, so the review of the effective settings stays quiet unless the
			// configuration itself names false.
			state := octopusApprovalsConfigurationValue(r, map[string]any{"id": "octopus-approvals", "is_enabled": true})
			configured := octopusApprovalsConfigurationValue(r, map[string]any{"id": "octopus-approvals", "is_enabled": test.setting})
			request := frameworkResource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: schema, Raw: configured},
				Plan:   tfsdk.Plan{Schema: schema, Raw: configured},
				State:  tfsdk.State{Schema: schema, Raw: state},
			}
			response := frameworkResource.ModifyPlanResponse{Plan: request.Plan}
			r.ModifyPlan(context.Background(), request, &response)
			require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
			require.Equal(t, test.warnings, response.Diagnostics.WarningsCount(), "%v", response.Diagnostics)
			if test.warnings > 0 {
				require.Contains(t, response.Diagnostics.Warnings()[0].Detail(), test.detailHas)
			}
		})
	}
}

// The settings are one per server, and the import ID is the section ID, in its own case. The accepted ID is covered by
// the import step of TestAccOctopusApprovalsConfiguration: a bare resource struct has no schema for the passthrough.
func TestOctopusApprovalsConfigurationImport(t *testing.T) {
	r := &configurationSectionResource{section: configurationSectionByName(t, "octopus_approvals_configuration")}
	for id, valid := range map[string]bool{"": false, "Octopus-Approvals": false, "Spaces-1": false, "octopus_approvals_configuration": false} {
		t.Run(id, func(t *testing.T) {
			// The framework gives the response an empty state built from the schema; a refused import never writes to it.
			schema := r.section.GetResourceSchema()
			empty := map[string]tftypes.Value{}
			objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
			for name, attributeType := range objectType.AttributeTypes {
				empty[name] = tftypes.NewValue(attributeType, nil)
			}
			response := frameworkResource.ImportStateResponse{
				State: tfsdk.State{Schema: schema, Raw: tftypes.NewValue(objectType, empty)},
			}
			r.ImportState(context.Background(), frameworkResource.ImportStateRequest{ID: id}, &response)
			require.Equal(t, valid, !response.Diagnostics.HasError(), "%q", id)
		})
	}
}
