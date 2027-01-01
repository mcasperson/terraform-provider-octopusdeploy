package octopusdeploy_framework

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDataSourceApprovalRules(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	ruleName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	ruleResourceName := fmt.Sprintf("octopusdeploy_approval_rule.%s", localName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The data source reads the rule by its exact name.
			{
				Config: testAccApprovalRuleScopedByIdConfig(localName, ruleName, "Approval rule read by the data source") +
					testAccDataSourceApprovalRulesByNameConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceApprovalRulesID(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName)),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.id", ruleResourceName, "id"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.name", ruleResourceName, "name"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.space_id", ruleResourceName, "space_id"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.description", "Approval rule read by the data source"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.scoping_strategy", "Id"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.tenant_approval_strategy", "PerRelease"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.deployment_approval_strategy", "PerRelease"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.minimum_approvers_required", "2"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.allow_self_approval", "false"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.is_disabled", "false"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.approving_team_ids.#", "1"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.id_scopes.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.id_scopes.0.project_id", "octopusdeploy_project."+localName, "id"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.id_scopes.0.environment_ids.0", "octopusdeploy_environment."+localName, "id"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.0.tag_scopes.#", "0"),
				),
			},
			// An exact name that is only a prefix of the rule's name returns
			// nothing, while the same string as a partial name returns the rule.
			{
				Config: testAccApprovalRuleScopedByIdConfig(localName, ruleName, "Approval rule read by the data source") +
					testAccDataSourceApprovalRulesByNameConfig(localName, ruleName+"-no-such-rule") +
					testAccDataSourceApprovalRulesByPartialNameConfig(localName, ruleName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceApprovalRulesID(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName)),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_name", localName), "approval_rules.#", "0"),
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_partial", localName), "approval_rules.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_partial", localName), "approval_rules.0.name", ruleResourceName, "name"),
				),
			},
			// Rules can also be read by ID.
			{
				Config: testAccApprovalRuleScopedByIdConfig(localName, ruleName, "Approval rule read by the data source") +
					testAccDataSourceApprovalRulesByIDConfig(localName) +
					testAccDataSourceApprovalRulesByPartialNameConfig(localName, ruleName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_ids", localName), "approval_rules.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_approval_rules.%s_ids", localName), "approval_rules.0.id", ruleResourceName, "id"),
				),
			},
		},
	})
}

func testAccCheckDataSourceApprovalRulesID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("cannot find approval rules data source: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("approval rules data source ID not set")
		}

		return nil
	}
}

func testAccDataSourceApprovalRulesByNameConfig(localName string, name ...string) string {
	exactName := fmt.Sprintf("octopusdeploy_approval_rule.%[1]s.name", localName)
	if len(name) > 0 {
		exactName = fmt.Sprintf("%q", name[0])
	}

	return fmt.Sprintf(`
data "octopusdeploy_approval_rules" "%[1]s_name" {
  name       = %[2]s
  depends_on = [octopusdeploy_approval_rule.%[1]s]
}
`, localName, exactName)
}

func testAccDataSourceApprovalRulesByPartialNameConfig(localName, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_approval_rules" "%[1]s_partial" {
  partial_name = "%[2]s"
  depends_on   = [octopusdeploy_approval_rule.%[1]s]
}
`, localName, partialName)
}

func testAccDataSourceApprovalRulesByIDConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_approval_rules" "%[1]s_ids" {
  ids        = [octopusdeploy_approval_rule.%[1]s.id]
  depends_on = [octopusdeploy_approval_rule.%[1]s]
}
`, localName)
}
