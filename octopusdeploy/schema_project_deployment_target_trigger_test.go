package octopusdeploy

import (
	"strings"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
)

func TestDeploymentTargetTriggerNameValidator(t *testing.T) {
	for _, test := range []struct {
		value string
		valid bool
	}{
		{"probe", true},
		{" padded ", true},
		{"", false},
		{"   ", false},
		{strings.Repeat("x", 200), true},
		{strings.Repeat("x", 201), false},
		{" " + strings.Repeat("x", 200) + " ", false},
	} {
		if got := validateDeploymentTargetTriggerName(test.value, cty.Path{}).HasError(); got == test.valid {
			t.Errorf("%q: expected valid=%v", test.value, test.valid)
		}
	}
}

func TestDeploymentTargetTriggerIDValidators(t *testing.T) {
	for _, test := range []struct {
		validate func(interface{}, cty.Path) diag.Diagnostics
		value    string
		valid    bool
	}{
		{validateDeploymentTargetTriggerID(deploymentTargetTriggerSpaceIDPattern, "space_id"), "Spaces-1", true},
		{validateDeploymentTargetTriggerID(deploymentTargetTriggerSpaceIDPattern, "space_id"), "spaces-1", true},
		{validateDeploymentTargetTriggerID(deploymentTargetTriggerSpaceIDPattern, "space_id"), "Projects-1", false},
		{validateDeploymentTargetTriggerID(deploymentTargetTriggerSpaceIDPattern, "space_id"), " Spaces-1", false},
		{validateDeploymentTargetTriggerID(deploymentTargetTriggerProjectIDPattern, "project_id"), "projects-42", true},
		{validateDeploymentTargetTriggerID(deploymentTargetTriggerProjectIDPattern, "project_id"), "Environments-1", false},
		{validateDeploymentTargetTriggerID(deploymentTargetTriggerEnvironmentIDPattern, "environment_id"), "Environments-21", true},
		{validateDeploymentTargetTriggerID(deploymentTargetTriggerEnvironmentIDPattern, "environment_id"), "Environments-abc", false},
		{validateDeploymentTargetTriggerID(deploymentTargetTriggerEnvironmentIDPattern, "environment_id"), " Environments-21 ", false},
	} {
		if got := test.validate(test.value, cty.Path{}).HasError(); got == test.valid {
			t.Errorf("%q: expected valid=%v", test.value, test.valid)
		}
	}
}
