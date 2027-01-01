package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// approvalRuleAddress and approvalRuleConfig describe a rule next to two teams, two environments and a project. The
// attributes are HCL.
func approvalRuleAddress(name string) string { return "octopusdeploy_approval_rule." + name }

func approvalRuleConfig(name string, attributes ...string) string {
	return testAccApprovalRuleTwoEnvironmentFixtures(name) + fmt.Sprintf(`
resource "octopusdeploy_approval_rule" "%s" {
  %s
}
`, name, strings.Join(attributes, "\n  "))
}

func approvalRuleTeam(name string) string {
	return fmt.Sprintf(`approving_team_ids = [octopusdeploy_team.%s_a.id]`, name)
}

func approvalRuleScope(name string) string {
	return fmt.Sprintf(`id_scopes = [{ project_id = octopusdeploy_project.%[1]s.id, environment_ids = [octopusdeploy_environment.%[1]s_first.id] }]`, name)
}

func approvalRuleTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func approvalRuleAction(name string, action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(approvalRuleAddress(name), action)}}
}

func approvalRuleTestName() string {
	return acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
}

// saveApprovalRuleID stores the ID for changes made outside Terraform.
func saveApprovalRuleID(name string, id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(approvalRuleAddress(name), "id", func(value string) error {
		*id = value
		return nil
	})
}

// An approver removed from the configuration planned nothing and kept approving, and one added in Octopus was not shown.
func TestAccApprovalRuleApproversOutsideTheConfigurationAreRemoved(t *testing.T) {
	t.Parallel()
	name, id := approvalRuleTestName(), ""
	config := approvalRuleConfig(name, fmt.Sprintf(`name = %q`, name), approvalRuleTeam(name), approvalRuleScope(name))
	noUsers := func(*terraform.State) error {
		if users := octopusDocument(t, "approvalrules/"+id, nil)["ApprovingUserIds"].([]any); len(users) > 0 {
			return fmt.Errorf("these users can still approve: %v", users)
		}
		return nil
	}
	approvalRuleTest(t,
		resource.TestStep{
			Config: approvalRuleConfig(name, fmt.Sprintf(`name = %q`, name), approvalRuleTeam(name), approvalRuleScope(name), `approving_user_ids = ["Users-1"]`),
			Check:  saveApprovalRuleID(name, &id),
		},
		resource.TestStep{Config: config, ConfigPlanChecks: approvalRuleAction(name, plancheck.ResourceActionUpdate), Check: noUsers},
		resource.TestStep{
			PreConfig: func() {
				octopusDocument(t, "approvalrules/"+id, func(rule map[string]any) { rule["ApprovingUserIds"] = []string{"Users-1"} })
			},
			Config:           config,
			ConfigPlanChecks: approvalRuleAction(name, plancheck.ResourceActionUpdate),
			Check:            noUsers,
		},
	)
}

// Octopus trims the texts and answers its own spelling of an ID. Each of these ended in an inconsistent result.
func TestAccApprovalRuleKeepsTheConfiguredSpelling(t *testing.T) {
	t.Parallel()
	name := approvalRuleTestName()
	config := func(description string) string {
		return approvalRuleConfig(name,
			fmt.Sprintf(`name = "  %s  "`, name),
			fmt.Sprintf(`description = "  %s\n"`, description),
			`space_id = "spaces-1"`,
			`approving_user_ids = ["users-1", "Users-1"]`,
			fmt.Sprintf(`approving_team_ids = [lower(octopusdeploy_team.%s_a.id)]`, name),
			fmt.Sprintf(`id_scopes = [{
    project_id      = lower(octopusdeploy_project.%[1]s.id)
    environment_ids = [lower(octopusdeploy_environment.%[1]s_first.id), octopusdeploy_environment.%[1]s_first.id]
  }]`, name),
		)
	}
	approvalRuleTest(t,
		resource.TestStep{Config: config("one"), Check: resource.TestCheckResourceAttr(approvalRuleAddress(name), "name", "  "+name+"  ")},
		resource.TestStep{Config: config("one"), ConfigPlanChecks: approvalRuleAction(name, plancheck.ResourceActionNoop)},
		resource.TestStep{Config: config("two"), ConfigPlanChecks: approvalRuleAction(name, plancheck.ResourceActionUpdate)},
	)
}

// The scoping strategy follows from the scopes, so the plan knows it. A rule that loses its scopes keeps the one it has.
func TestAccApprovalRulePlansTheScopingStrategy(t *testing.T) {
	t.Parallel()
	name := approvalRuleTestName()
	strategy := func(value string) resource.TestCheckFunc {
		return resource.TestCheckResourceAttr(approvalRuleAddress(name), "scoping_strategy", value)
	}
	common := []string{fmt.Sprintf(`name = %q`, name), approvalRuleTeam(name), `is_disabled = true`}
	config := func(attributes ...string) string {
		return testAccApprovalRuleTagFixtures(name) + approvalRuleConfig(name, append(attributes, common...)...)
	}
	tags := fmt.Sprintf(`tag_scopes = [{ project_tags = [octopusdeploy_tag.%[1]s_project.id], environment_tags = [octopusdeploy_tag.%[1]s_environment.id] }]`, name)
	approvalRuleTest(t,
		resource.TestStep{Config: config(approvalRuleScope(name)), Check: strategy("Id")},
		resource.TestStep{Config: config(), Check: resource.ComposeTestCheckFunc(strategy("Id"), resource.TestCheckResourceAttr(approvalRuleAddress(name), "id_scopes.#", "0"))},
		resource.TestStep{Config: config(), ConfigPlanChecks: approvalRuleAction(name, plancheck.ResourceActionNoop)},
		resource.TestStep{Config: config(tags), Check: strategy("Tag")},
		resource.TestStep{Config: config(approvalRuleScope(name)), Check: strategy("Id")},
	)
}

// Octopus can hold the same scope twice. A Terraform set cannot, so neither an import nor a refresh worked.
func TestAccApprovalRuleWithRepeatedScopes(t *testing.T) {
	t.Parallel()
	name, id := approvalRuleTestName(), ""
	config := approvalRuleConfig(name, fmt.Sprintf(`name = %q`, name), approvalRuleTeam(name), approvalRuleScope(name))
	approvalRuleTest(t,
		resource.TestStep{Config: config, Check: saveApprovalRuleID(name, &id)},
		resource.TestStep{
			PreConfig: func() {
				octopusDocument(t, "approvalrules/"+id, func(rule map[string]any) {
					scope := rule["IdScopes"].([]any)[0].(map[string]any)
					rule["IdScopes"] = []any{
						map[string]any{"ProjectId": scope["ProjectId"], "EnvironmentIds": scope["EnvironmentIds"]},
						map[string]any{"ProjectId": scope["ProjectId"], "EnvironmentIds": scope["EnvironmentIds"]},
					}
				})
			},
			Config:           config,
			ConfigPlanChecks: approvalRuleAction(name, plancheck.ResourceActionNoop),
		},
		resource.TestStep{ResourceName: approvalRuleAddress(name), ImportState: true, ImportStateVerify: true},
	)
}

// Moving a rule planned an update, which Octopus refuses. A rule of another space could not be imported.
func TestAccApprovalRuleInAnotherSpace(t *testing.T) {
	t.Parallel()
	name, space := approvalRuleTestName(), NewTestSpace(t)
	config := func(attributes ...string) string {
		return approvalRuleConfig(name, append(attributes, fmt.Sprintf(`name = %q`, name), `is_disabled = true`, `approving_user_ids = ["Users-1"]`)...)
	}
	address := approvalRuleAddress(name)
	approvalRuleTest(t,
		resource.TestStep{Config: config(), Check: resource.TestCheckResourceAttr(address, "space_id", "Spaces-1")},
		resource.TestStep{
			Config:           config(fmt.Sprintf(`space_id = %q`, space.ID)),
			ConfigPlanChecks: approvalRuleAction(name, plancheck.ResourceActionReplace),
			Check:            resource.TestCheckResourceAttr(address, "space_id", space.ID),
		},
		resource.TestStep{
			ResourceName: address, ImportState: true, ImportStateVerify: true,
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				return space.ID + ":" + s.RootModule().Resources[address].Primary.ID, nil
			},
		},
		// The ID was put in the path as it is, so this read another kind of document
		resource.TestStep{ResourceName: address, ImportState: true, ImportStateId: "../spaces/Spaces-1", ExpectError: regexp.MustCompile(`Cannot import non-existent`)},
	)
}

// A rule deleted after the plan was made failed the destroy.
func TestAccApprovalRuleDeletedOutsideTerraform(t *testing.T) {
	t.Parallel()
	name, id := approvalRuleTestName(), ""
	config := approvalRuleConfig(name, fmt.Sprintf(`name = %q`, name), approvalRuleTeam(name), approvalRuleScope(name))
	approvalRuleTest(t,
		resource.TestStep{Config: config, Check: saveApprovalRuleID(name, &id)},
		resource.TestStep{
			Config: testAccApprovalRuleTwoEnvironmentFixtures(name),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return deleteApprovalRule(octoClient, "Spaces-1", id)
			})}},
		},
	)
}

// Octopus lets most of the concurrent deletes of approval rules deadlock. The retries ran out when 50 rules were
// destroyed with -parallelism=40, so the provider sends one delete at a time.
func TestApprovalRulesAreDeletedOneByOne(t *testing.T) {
	var running, overlapping, deleted atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodDelete {
			if running.Add(1) > 1 {
				overlapping.Add(1)
			}
			time.Sleep(5 * time.Millisecond)
			running.Add(-1)
			deleted.Add(1)
		}
		_, _ = w.Write([]byte(approvalRuleServerSetup))
	}))
	defer server.Close()
	subject := approvalRuleSubject(t, server)

	var group sync.WaitGroup
	for range 20 {
		group.Add(1)
		go func() {
			defer group.Done()
			state := approvalRuleState("rule")
			subject.Delete(context.Background(), frameworkresource.DeleteRequest{State: state}, &frameworkresource.DeleteResponse{State: state})
		}()
	}
	group.Wait()
	require.Equal(t, int32(20), deleted.Load())
	require.Zero(t, overlapping.Load())
}

// approvalRuleServerSetup answers what the provider asks before it uses a resource.
const approvalRuleServerSetup = `{"Version":"2099.1.1","Id":"Spaces-1","Items":[{"Id":"Spaces-1","IsDefault":true}],"Links":{"Self":"/api","Spaces":"/api/spaces{/id}"}}`

func approvalRuleSubject(t *testing.T, server *httptest.Server) *approvalRuleResource {
	t.Helper()
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
	require.Empty(t, config.SetOctopus(context.Background()).Errors())
	return &approvalRuleResource{Config: config}
}

// approvalRuleState names ApprovalRules-1 in Spaces-2. An import has no name yet.
func approvalRuleState(name any) tfsdk.State {
	schema := schemas.ApprovalRuleSchema{}.GetResourceSchema()
	objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for attribute, attributeType := range objectType.AttributeTypes {
		values[attribute] = tftypes.NewValue(attributeType, nil)
	}
	values["id"] = tftypes.NewValue(tftypes.String, "ApprovalRules-1")
	values["space_id"] = tftypes.NewValue(tftypes.String, "Spaces-2")
	values["name"] = tftypes.NewValue(tftypes.String, name)
	return tfsdk.State{Schema: schema, Raw: tftypes.NewValue(objectType, values)}
}

func TestAccApprovalRuleRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	scope, team := `id_scopes = [{ project_id = "Projects-1", environment_ids = ["Environments-1"] }]`, `approving_team_ids = ["Teams-1"]`
	for name, test := range map[string]struct{ attributes, message string }{
		"null approver":      {scope + "\napproving_team_ids = [\"Teams-1\", null]", `Null Set Element`},
		"blank approver":     {scope + "\napproving_user_ids = [\"\"]", `at least 1`},
		"no approver":        {scope, `At least one approver`},
		"blank space":        {scope + "\n" + team + "\nspace_id = \"\"", `at least 1`},
		"no scope":           {team, `must have at least one scope`},
		"blank project":      {team + "\nid_scopes = [{ project_id = \"\", environment_ids = [\"Environments-1\"] }]", `at least 1`},
		"no environment":     {team + "\nid_scopes = [{ project_id = \"Projects-1\", environment_ids = [] }]", `at least 1`},
		"null environment":   {team + "\nid_scopes = [{ project_id = \"Projects-1\", environment_ids = [null] }]", `Null Set Element`},
		"tag name":           {team + "\ntag_scopes = [{ project_tags = [\"Region/APAC\"], environment_tags = [\"TagSets-1/Tags-1\"] }]", `must be the ID of\s+a\s+tag`},
		"null tag":           {team + "\ntag_scopes = [{ project_tags = [null], environment_tags = [\"TagSets-1/Tags-1\"] }]", `Null Set Element`},
		"strategy and scope": {scope + "\n" + team + "\nscoping_strategy = \"Tag\"", `requires at least\s+one\s+tag scope`},
	} {
		t.Run(name, func(t *testing.T) {
			approvalRuleTest(t, resource.TestStep{
				PlanOnly:    true,
				Config:      "resource \"octopusdeploy_approval_rule\" \"test\" {\nname = \"test\"\n" + test.attributes + "\n}\n",
				ExpectError: regexp.MustCompile(test.message),
			})
		})
	}
}

// Octopus answers 404 for a rule it still holds while approvals are disabled, and for a rule with version 2 scopes. The
// resource then left the state, and the next apply failed because the name of the rule was taken.
func TestApprovalRuleHiddenByOctopus(t *testing.T) {
	const rule, rules, space = "/api/Spaces-2/approvalrules/ApprovalRules-1", "/api/Spaces-2/approvalrules", "/api/spaces/Spaces-2"
	const document, list = `{"Id":"ApprovalRules-1","Name":"rule"}`, `{"Items":[]}`
	for name, test := range map[string]struct {
		answers map[string]string
		message string // empty when the rule is gone
		deleted bool
	}{
		"approvals disabled": {answers: map[string]string{space: `{"Id":"Spaces-2"}`}, message: "disabled"},
		"version 2 scopes":   {answers: map[string]string{rules: list, rule + "/v2": document}, message: "version 2", deleted: true},
		"rule deleted":       {answers: map[string]string{rules: list}},
		"space deleted":      {answers: map[string]string{}},
	} {
		t.Run(name, func(t *testing.T) {
			configured := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				answer, found := test.answers[r.URL.Path]
				if r.Method == http.MethodDelete && test.deleted {
					answer, found = "{}", true
				}
				w.Header().Set("Content-Type", "application/json")
				if !configured {
					answer, found = approvalRuleServerSetup, true
				}
				if !found {
					w.WriteHeader(http.StatusNotFound)
					answer = `{"ErrorMessage":"Resource is not found"}`
				}
				_, _ = w.Write([]byte(answer))
			}))
			defer server.Close()

			subject := approvalRuleSubject(t, server)
			configured = true
			ctx := context.Background()

			refreshed := frameworkresource.ReadResponse{State: approvalRuleState("rule")}
			subject.Read(ctx, frameworkresource.ReadRequest{State: approvalRuleState("rule")}, &refreshed)
			require.Empty(t, refreshed.Diagnostics.Errors())

			imported := frameworkresource.ReadResponse{State: approvalRuleState(nil)}
			subject.Read(ctx, frameworkresource.ReadRequest{State: approvalRuleState(nil)}, &imported)

			deleted := frameworkresource.DeleteResponse{State: approvalRuleState("rule")}
			subject.Delete(ctx, frameworkresource.DeleteRequest{State: approvalRuleState("rule")}, &deleted)

			if test.message == "" {
				require.True(t, refreshed.State.Raw.IsNull())
				require.True(t, imported.State.Raw.IsNull())
				require.Empty(t, deleted.Diagnostics)
				return
			}
			var kept types.String
			refreshed.State.GetAttribute(ctx, path.Root("name"), &kept)
			require.Equal(t, "rule", kept.ValueString())
			require.Contains(t, refreshed.Diagnostics.Warnings()[0].Detail(), test.message)
			require.Contains(t, imported.Diagnostics.Errors()[0].Detail(), test.message)
			require.Equal(t, test.deleted, !deleted.Diagnostics.HasError())
		})
	}
}

func TestApprovalRulePathEscapesTheID(t *testing.T) {
	require.Equal(t, "/api/Spaces-1/approvalrules/..%2Fprojects%2FProjects-1", approvalRulePath("Spaces-1", "../projects/Projects-1"))
	require.Equal(t, "/api/Spaces-1/approvalrules/%3Fskip=0", approvalRulePath("Spaces-1", "?skip=0"))
}

func TestFlattenApprovalRuleReportsARealChange(t *testing.T) {
	model := schemas.ApprovalRuleResourceModel{
		Name:             types.StringValue(" rule "),
		ApprovingUserIDs: util.BuildStringSetOrEmpty([]string{"users-1"}),
		IdScopes:         testApprovalRuleIdScopes("projects-1", "environments-1"),
	}
	var diags diag.Diagnostics
	flattenApprovalRule(&approvalRule{
		Name:             "renamed",
		ApprovingUserIDs: []string{"Users-1", "Users-2"},
		IdScopes:         []approvalRuleIdScope{{ProjectID: "Projects-1", EnvironmentIDs: []string{"Environments-1", "Environments-2"}}},
	}, &model, &diags)
	require.False(t, diags.HasError())
	require.Equal(t, "renamed", model.Name.ValueString())
	require.Len(t, model.ApprovingUserIDs.Elements(), 2)
	require.False(t, model.IdScopes.Equal(testApprovalRuleIdScopes("projects-1", "environments-1")))
}
