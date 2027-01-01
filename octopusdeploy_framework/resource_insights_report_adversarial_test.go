package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// refusalPattern turns a plain phrase from an expected diagnostic into a regexp that still matches once Terraform has
// wrapped the diagnostic across lines. Terraform breaks the message at spaces, inserting a newline and indentation,
// so every space between the phrase's words becomes a run of whitespace.
func refusalPattern(phrase string) *regexp.Regexp {
	words := strings.Fields(phrase)
	escaped := make([]string, len(words))
	for index, word := range words {
		escaped[index] = regexp.QuoteMeta(word)
	}
	return regexp.MustCompile(strings.Join(escaped, `\s+`))
}

// Each of these configurations was stored with different values than the ones written, ending the apply with
// 'Provider produced inconsistent result after apply', or was refused by Octopus with a message a client cannot act
// on. All of them were measured against a running instance before the provider grew the plan-time refusals.
func TestAccInsightsReportRefusesWhatOctopusRewritesOrRefuses(t *testing.T) {
	t.Parallel()
	refusal := func(body string, expected string) resource.TestStep {
		return resource.TestStep{
			Config: fmt.Sprintf(`
resource "octopusdeploy_insights_report" "test" {
  %s
}
`, body),
			PlanOnly:    true,
			ExpectError: refusalPattern(expected),
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// Octopus trims the name as it stores it.
			refusal("name = \"  padded name  \"\ntime_zone = \"UTC\"", `trims the surrounding white space`),
			refusal("name = \"\"\ntime_zone = \"UTC\"", `empty or blank name`),
			refusal("name = \"   \"\ntime_zone = \"UTC\"", `empty or blank name`),
			// Octopus refuses the reserved name with a message about validation, not about the name.
			refusal("name = \"all\"\ntime_zone = \"UTC\"", `refuses the name 'all'`),
			refusal("name = \"ALL\"\ntime_zone = \"UTC\"", `refuses the name 'all'`),
			refusal(fmt.Sprintf("name = \"%s\"\ntime_zone = \"UTC\"", strings.Repeat("a", 201)), `longer than 200 characters`),
			// Octopus trims the description, and its database column holds 1000 characters whatever it validates.
			refusal("name = \"test\"\ndescription = \" padded \"\ntime_zone = \"UTC\"", `trims the surrounding white space from the description`),
			refusal(fmt.Sprintf("name = \"test\"\ndescription = \"%s\"\ntime_zone = \"UTC\"", strings.Repeat("d", 1001)), `database column holds 1000`),
			// Environment group names: unlike the report name, Octopus keeps their white space, but refuses these.
			refusal("name = \"test\"\nenvironment_groups = [{ name = \"all\", environment_ids = [\"Environments-1\"] }]", `refuses the environment group name 'all'`),
			refusal("name = \"test\"\nenvironment_groups = [{ name = \"  \", environment_ids = [\"Environments-1\"] }]", `empty or blank environment group name`),
			refusal(fmt.Sprintf("name = \"test\"\nenvironment_groups = [{ name = \"%s\", environment_ids = [\"Environments-1\"] }]", strings.Repeat("g", 201)), `longer than 200 characters`),
			// Octopus normalises the time zone it stores: 'utc' becomes 'UTC' and an IANA name becomes its Windows
			// equivalent, so neither ever matches the configuration.
			refusal("name = \"test\"\ntime_zone = \"utc\"", `is not a time zone ID reported by`),
			refusal("name = \"test\"\ntime_zone = \"Australia/Sydney\"", `is not a time zone ID reported by`),
			// Octopus discards the tenant lists when all_tenants is on, without a word.
			refusal("name = \"test\"\ntenant_mode = \"Tenanted\"\nall_tenants = true\ntenant_ids = [\"Tenants-1\"]", `discards tenant_ids when all_tenants is on`),
			refusal("name = \"test\"\ntenant_mode = \"Tenanted\"\nall_tenants = true\ntenant_tags = [\"set/azure\"]", `discards tenant_tags when all_tenants is on`),
			// Octopus refuses tenants on an untenanted report with a 500.
			refusal("name = \"test\"\ntenant_ids = [\"Tenants-1\"]", `refuses tenants on an untenanted report`),
			refusal("name = \"test\"\ntenant_tags = [\"set/azure\"]", `refuses tenant tags on an untenanted report`),
			// Octopus collapses a repeated environment within a group, and refuses one repeated across groups.
			refusal("name = \"test\"\nenvironment_groups = [{ name = \"Prod\", environment_ids = [\"Environments-1\", \"environments-1\"] }]", `repeated in the group`),
			refusal("name = \"test\"\nenvironment_groups = [{ name = \"Dev\", environment_ids = [\"Environments-1\"] }, { name = \"Prod\", environment_ids = [\"environments-1\"] }]", `appears in both the group`),
			refusal("name = \"test\"\nenvironment_groups = [{ name = \"Prod\", environment_ids = [\"Environments-1\"] }, { name = \"prod\", environment_ids = [\"Environments-2\"] }]", `more than once`),
		},
	})
}

// Octopus normalises every identifier and every canonical tenant tag to its own capitalisation, so a configuration
// that writes another spelling - upper(octopusdeploy_environment.x.id), for instance - ended every apply with an
// inconsistent result and left a permanent difference in the plan. The provider restates the configured spelling.
func TestAccInsightsReportKeepsTheConfiguredCasing(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	reportPrefix := "octopusdeploy_insights_report." + name
	id := ""

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_tag_set" "%[1]s" {
  name   = "%[1]s"
  scopes = ["Tenant"]
  type   = "MultiSelect"
}

resource "octopusdeploy_tag" "%[1]s" {
  name       = "azure"
  color      = "#333333"
  tag_set_id = octopusdeploy_tag_set.%[1]s.id
}

resource "octopusdeploy_insights_report" "%[1]s" {
  name        = "%[1]s"
  tenant_mode = "Tenanted"
  tenant_tags = [upper(octopusdeploy_tag.%[1]s.canonical_tag_name)]

  environment_groups = [
    {
      name            = "Production"
      environment_ids = [upper(octopusdeploy_environment.%[1]s.id)]
    }
  ]
}
`, name),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith(reportPrefix, "id", func(value string) error { id = value; return nil }),
					// The state holds the configured spelling, not the one Octopus answers.
					resource.TestCheckResourceAttrWith(reportPrefix, "environment_groups.0.environment_ids.0", func(value string) error {
						if !strings.HasPrefix(value, "ENVIRONMENTS-") {
							return fmt.Errorf("the state holds %q, want the configured upper-case spelling", value)
						}
						return nil
					}),
					resource.TestCheckResourceAttrWith(reportPrefix, "tenant_tags.0", func(value string) error {
						if value != strings.ToUpper(value) {
							return fmt.Errorf("the state holds %q, want the configured upper-case spelling", value)
						}
						return nil
					}),
					// Octopus itself holds the canonical spelling.
					func(*terraform.State) error {
						document := octopusDocument(t, "insights/reports/"+id, nil)
						groups, _ := document["EnvironmentGroups"].([]any)
						require.Len(t, groups, 1)
						environments, _ := groups[0].(map[string]any)["Environments"].([]any)
						require.Len(t, environments, 1)
						stored, _ := environments[0].(string)
						if !strings.HasPrefix(stored, "Environments-") {
							return fmt.Errorf("Octopus stores %q, want its canonical spelling", stored)
						}
						return nil
					},
				),
			},
		},
	})
}

// all_tenants makes Octopus discard the tenant lists it holds. An update that switches the flag on and leaves the
// lists out of the configuration planned the lists it already held, and the apply ended with an inconsistent result;
// the plan now empties them, and the report converges.
func TestAccInsightsReportAllTenantsConverges(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	reportPrefix := "octopusdeploy_insights_report." + name
	id := ""

	tenanted := fmt.Sprintf(`
resource "octopusdeploy_tenant" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_insights_report" "%[1]s" {
  name        = "%[1]s"
  tenant_mode = "Tenanted"
  tenant_ids  = [octopusdeploy_tenant.%[1]s.id]
}
`, name)

	allTenants := fmt.Sprintf(`
resource "octopusdeploy_tenant" "%[1]s" {
  name = "%[1]s"
}

resource "octopusdeploy_insights_report" "%[1]s" {
  name        = "%[1]s"
  tenant_mode = "Tenanted"
  all_tenants = true
}
`, name)

	tenantListsEmptied := func(*terraform.State) error {
		document := octopusDocument(t, "insights/reports/"+id, nil)
		tenantIDs, _ := document["TenantIds"].([]any)
		if len(tenantIDs) != 0 {
			return fmt.Errorf("Octopus still holds tenant ids: %v", tenantIDs)
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: tenanted,
				Check:  resource.TestCheckResourceAttrWith(reportPrefix, "id", func(value string) error { id = value; return nil }),
			},
			{
				Config: allTenants,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(reportPrefix, plancheck.ResourceActionUpdate)},
				},
				Check: tenantListsEmptied,
			},
			{
				Config:           allTenants,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(reportPrefix, plancheck.ResourceActionNoop)}},
				Check:            tenantListsEmptied,
			},
		},
	})
}

// Octopus cannot move a report between spaces, so a PUT naming another space is refused. The plan used to carry the
// space change as an update that always failed; it now replaces the report.
func TestAccInsightsReportSpaceChangeReplaces(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	other := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	reportPrefix := "octopusdeploy_insights_report." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: space.ProviderConfig() + fmt.Sprintf(`
resource "octopusdeploy_insights_report" "%[1]s" {
  name      = "%[1]s"
  time_zone = "UTC"
}
`, name),
				Check: resource.TestCheckResourceAttr(reportPrefix, "space_id", space.ID),
			},
			{
				Config: space.ProviderConfig() + fmt.Sprintf(`
resource "octopusdeploy_insights_report" "%[1]s" {
  name      = "%[1]s"
  space_id  = "%[2]s"
  time_zone = "UTC"
}
`, name, other.ID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(reportPrefix, plancheck.ResourceActionReplace)},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(reportPrefix, "space_id", other.ID),
				),
			},
			{
				Config: space.ProviderConfig() + fmt.Sprintf(`
resource "octopusdeploy_insights_report" "%[1]s" {
  name      = "%[1]s"
  space_id  = "%[2]s"
  time_zone = "UTC"
}
`, name, other.ID),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(reportPrefix, plancheck.ResourceActionNoop)}},
			},
		},
	})
}

func TestKeepInsightsReportIDCasing(t *testing.T) {
	report := &insightsReport{
		SpaceID:    "Spaces-1",
		ProjectIDs: []string{"Projects-1", "projects-2"},
		TenantTags: []string{"set/azure"},
		EnvironmentGroups: []insightsReportEnvironmentGroup{
			{Name: "Production", Environments: []string{"Environments-5"}},
		},
	}
	configured := schemas.InsightsReportResourceModel{
		SpaceID:    types.StringValue("spaces-1"),
		ProjectIDs: util.FlattenStringList([]string{"projects-1", "PROJECTS-2"}),
		TenantTags: util.FlattenStringList([]string{"SET/AZURE"}),
		EnvironmentGroups: insightsReportGroups(
			insightsReportEnvironmentGroup{Name: "production", Environments: []string{"environments-5"}},
		),
	}

	diags := diag.Diagnostics{}
	keepInsightsReportIDCasing(context.Background(), report, &configured, &diags)
	require.False(t, diags.HasError())

	require.Equal(t, "spaces-1", report.SpaceID)
	require.Equal(t, []string{"projects-1", "PROJECTS-2"}, report.ProjectIDs)
	require.Equal(t, []string{"SET/AZURE"}, report.TenantTags)
	require.Equal(t, []string{"environments-5"}, report.EnvironmentGroups[0].Environments)

	// A list whose members differ beyond their case keeps the server's answer, because the configuration and the
	// server then disagree about which entity is meant.
	other := &insightsReport{ProjectIDs: []string{"Projects-1"}}
	otherConfigured := schemas.InsightsReportResourceModel{
		ProjectIDs: util.FlattenStringList([]string{"Projects-2"}),
	}
	keepInsightsReportIDCasing(context.Background(), other, &otherConfigured, &diag.Diagnostics{})
	require.Equal(t, []string{"Projects-1"}, other.ProjectIDs)

	// A list the configuration left out keeps the server's answer.
	omitted := &insightsReport{ProjectIDs: []string{"Projects-1"}}
	keepInsightsReportIDCasing(context.Background(), omitted, &schemas.InsightsReportResourceModel{}, &diag.Diagnostics{})
	require.Equal(t, []string{"Projects-1"}, omitted.ProjectIDs)
}

func TestKeepUnmanagedInsightsReportListsClearsTheTenantListsForAllTenants(t *testing.T) {
	plan := schemas.InsightsReportResourceModel{
		TenantMode: types.StringValue("Tenanted"),
		AllTenants: types.BoolValue(true),
		TenantIDs:  types.ListUnknown(types.StringType),
		TenantTags: types.ListUnknown(types.StringType),
	}
	prior := schemas.InsightsReportResourceModel{
		TenantMode: types.StringValue("Tenanted"),
		TenantIDs:  util.FlattenStringList([]string{"Tenants-1"}),
		TenantTags: util.FlattenStringList([]string{"set/azure"}),
	}

	keepUnmanagedInsightsReportLists(&plan, prior)

	require.Empty(t, util.ExpandStringList(plan.TenantIDs))
	require.Empty(t, util.ExpandStringList(plan.TenantTags))
}

func TestValidateInsightsReportPlan(t *testing.T) {
	// The time zone check needs a server; these plans leave it out so the validation is offline.
	client := newclient.NewClientS(&newclient.HttpSession{}, "Spaces-1")

	validate := func(plan, config schemas.InsightsReportResourceModel) diag.Diagnostics {
		diags := diag.Diagnostics{}
		validateInsightsReportPlan(context.Background(), client, &plan, &config, &diags)
		return diags
	}

	untenanted := schemas.InsightsReportResourceModel{TenantMode: types.StringValue("Untenanted")}
	withTenants := schemas.InsightsReportResourceModel{
		TenantMode: types.StringValue("Untenanted"),
		TenantIDs:  util.FlattenStringList([]string{"Tenants-1"}),
		TenantTags: util.FlattenStringList([]string{"set/azure"}),
	}
	diags := validate(untenanted, withTenants)
	require.Len(t, diags, 2)

	allTenants := schemas.InsightsReportResourceModel{TenantMode: types.StringValue("Tenanted"), AllTenants: types.BoolValue(true)}
	diags = validate(allTenants, withTenants)
	require.Len(t, diags, 2)

	duplicateWithinGroup := schemas.InsightsReportResourceModel{}
	grouped := schemas.InsightsReportResourceModel{
		EnvironmentGroups: insightsReportGroups(
			insightsReportEnvironmentGroup{Name: "Prod", Environments: []string{"Environments-1", "environments-1"}},
		),
	}
	diags = validate(duplicateWithinGroup, grouped)
	require.Len(t, diags, 1)
	require.Contains(t, diags[0].Detail(), "repeated in the group")

	acrossGroups := schemas.InsightsReportResourceModel{
		EnvironmentGroups: insightsReportGroups(
			insightsReportEnvironmentGroup{Name: "Dev", Environments: []string{"Environments-1"}},
			insightsReportEnvironmentGroup{Name: "Prod", Environments: []string{"ENVIRONMENTS-1"}},
		),
	}
	diags = validate(schemas.InsightsReportResourceModel{}, acrossGroups)
	require.Len(t, diags, 1)
	require.Contains(t, diags[0].Detail(), "Environments can not be added to multiple groups")

	duplicateGroupName := schemas.InsightsReportResourceModel{
		EnvironmentGroups: insightsReportGroups(
			insightsReportEnvironmentGroup{Name: "Prod", Environments: []string{"Environments-1"}},
			insightsReportEnvironmentGroup{Name: "prod", Environments: []string{"Environments-2"}},
		),
	}
	diags = validate(schemas.InsightsReportResourceModel{}, duplicateGroupName)
	require.Len(t, diags, 1)
	require.Contains(t, diags[0].Detail(), "more than once")

	// A sound configuration raises nothing.
	sound := schemas.InsightsReportResourceModel{
		TenantMode: types.StringValue("Tenanted"),
		TenantIDs:  util.FlattenStringList([]string{"Tenants-1"}),
		EnvironmentGroups: insightsReportGroups(
			insightsReportEnvironmentGroup{Name: "Prod", Environments: []string{"Environments-1", "Environments-2"}},
		),
	}
	require.Empty(t, validate(sound, sound))
}
