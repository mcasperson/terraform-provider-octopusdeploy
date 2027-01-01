package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

// PlanOnly refusals use dummy IDs: schema validators and ValidateConfig run
// before any API call, so they pass on the unlicensed instance where project
// creation is refused.
func TestAccProjectPlanRefusals(t *testing.T) {
	t.Parallel()
	base := func(extra string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_project" "test" {
  name             = "AdvProbe"
  lifecycle_id     = "Lifecycles-1"
  project_group_id = "ProjectGroups-1"
  %s
}
`, extra)
	}
	cases := []struct {
		name, config, message string
	}{
		{"blank name", strings.Replace(base(""), `"AdvProbe"`, `"   "`, 1), "must not be blank"},
		{"padded name", strings.Replace(base(""), `"AdvProbe"`, `" AdvProbe"`, 1), "is padded"},
		{"long name", strings.Replace(base(""), `"AdvProbe"`, `"`+strings.Repeat("x", 201)+`"`, 1), "is 201 characters long"},
		{"wrong-kind lifecycle", strings.Replace(base(""), `"Lifecycles-1"`, `"Projects-1"`, 1), "must be an ID such as Lifecycles-1"},
		{"padded lifecycle", strings.Replace(base(""), `"Lifecycles-1"`, `" Lifecycles-1"`, 1), "must be an ID such as Lifecycles-1"},
		{"lowercase lifecycle", strings.Replace(base(""), `"Lifecycles-1"`, `"lifecycles-1"`, 1), "must be an ID such as Lifecycles-1"},
		{"wrong-kind project group", strings.Replace(base(""), `"ProjectGroups-1"`, `"Spaces-1"`, 1), "must be an ID such as ProjectGroups-1"},
		{"wrong-kind space", base(`space_id = "Projects-1"`), "must be an ID such as Spaces-1"},
		{"lowercase tenanted mode", base(`tenanted_deployment_participation = "untenanted"`), "must be one of"},
		{"bad guided failure mode", base(`default_guided_failure_mode = "Bogus"`), "must be one of"},
		{"bad skip machine behavior", base("connectivity_policy {\n    skip_machine_behavior = \"Bogus\"\n  }"), "must be one of"},
		{"bad runbook id", base(`provisioning_runbook_id = "Projects-1"`), "must be an ID such as Runbooks-1"},
		{"blank included set", base(`included_library_variable_sets = [""]`), "which is not an ID such"},
		{"padded project tag", base(`project_tags = [" Region/APAC"]`), "is blank or padded"},
		{"two connectivity policies", base("connectivity_policy {}\n  connectivity_policy {}"), "Only one connectivity_policy block"},
		{"two git blocks", base("git_anonymous_persistence_settings {\n    url = \"https://example.invalid/repo\"\n  }\n  git_library_persistence_settings {\n    git_credential_id = \"GitCredentials-1\"\n    url = \"https://example.invalid/repo\"\n  }"), "Only one git persistence settings block"},
		{"duplicate template names", base("template {\n    name = \"Param\"\n  }\n  template {\n    name = \"param\"\n  }"), "Template parameter names must be unique"},
	}
	steps := make([]resource.TestStep, 0, len(cases))
	for _, c := range cases {
		steps = append(steps, resource.TestStep{
			Config:      c.config,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(regexp.QuoteMeta(c.message)),
		})
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps:                    steps,
	})
}

func TestExpandAutoDeployReleaseOverridesKeepsReleaseID(t *testing.T) {
	overrides := expandAutoDeployReleaseOverrides([]autoDeployReleaseOverrideModel{
		{EnvironmentID: types.StringValue("Environments-1"), ReleaseID: types.StringValue("Releases-1"), TenantID: types.StringValue("Tenants-1")},
		{EnvironmentID: types.StringValue("Environments-2"), ReleaseID: types.StringNull(), TenantID: types.StringNull()},
	})
	require.Len(t, overrides, 2)
	require.Equal(t, "Releases-1", overrides[0].ReleaseID)
	require.Equal(t, "Tenants-1", overrides[0].TenantID)
	require.Equal(t, "", overrides[1].ReleaseID)
}
