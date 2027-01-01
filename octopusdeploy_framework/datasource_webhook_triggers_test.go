package octopusdeploy_framework

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func TestFlattenWebhookTriggerForDataSourceReportsTheInvocationIDAndAction(t *testing.T) {
	trigger := webhookTriggerDocument{
		Id:        "ProjectTriggers-1",
		Name:      "webhook",
		SpaceId:   "Spaces-1",
		ProjectId: "Projects-1",
		Filter: webhookTriggerFilterDoc{
			FilterType: webhookFilterType,
			WebhookId:  "297a512a-efb4-45f2-be87-e74a24398381",
		},
		Action: webhookTriggerActionDoc{
			ActionType:     runRunbookActionType,
			RunbookId:      "Runbooks-4",
			EnvironmentIds: []string{"Environments-2"},
			TenantIds:      []string{"Tenants-3"},
		},
	}

	attributes := flattenWebhookTriggerForDataSource(trigger).Attributes()

	requireTriggerString(t, attributes, "webhook_id", "297a512a-efb4-45f2-be87-e74a24398381")
	requireTriggerBool(t, attributes, "require_api_key", false)
	requireTriggerStrings(t, attributes, "tenant_ids", []string{"Tenants-3"})

	actionAttributes := requireTriggerObject(t, attributes, "run_runbook_action")
	requireTriggerString(t, actionAttributes, "runbook_id", "Runbooks-4")
	requireTriggerStrings(t, actionAttributes, "target_environment_ids", []string{"Environments-2"})
	requireTriggerEmptyList(t, actionAttributes, "runbook_tags")
}

// A webhook trigger can select the runbook it runs by tags instead of by ID,
// and Octopus keeps the two mutually exclusive. The client library models only
// the ID, so the document read carries the tags too.
func TestFlattenWebhookTriggerForDataSourceReportsRunbookTags(t *testing.T) {
	trigger := webhookTriggerDocument{
		Id:   "ProjectTriggers-3",
		Name: "tag scoped webhook",
		Filter: webhookTriggerFilterDoc{
			FilterType: webhookFilterType,
			WebhookId:  "297a512a-efb4-45f2-be87-e74a24398382",
		},
		Action: webhookTriggerActionDoc{
			ActionType:     runRunbookActionType,
			RunbookTags:    []string{"tagset/tag"},
			EnvironmentIds: []string{"Environments-2"},
		},
	}

	attributes := flattenWebhookTriggerForDataSource(trigger).Attributes()

	actionAttributes := requireTriggerObject(t, attributes, "run_runbook_action")
	requireTriggerString(t, actionAttributes, "runbook_id", "")
	requireTriggerStrings(t, actionAttributes, "runbook_tags", []string{"tagset/tag"})
}

// The secret is the one thing a webhook trigger read cannot report: Octopus
// answers a stored secret as a SensitiveValue whose new value is null and whose
// hint is empty, and require_api_key already tells an author which of the two
// authentication modes a trigger uses. The wire document the read decodes holds
// no secret field at all, so the mapping cannot reach for one by accident.
func TestFlattenWebhookTriggerForDataSourceCarriesNoSecret(t *testing.T) {
	trigger := webhookTriggerDocument{
		Id:   "ProjectTriggers-2",
		Name: "api key webhook",
		Filter: webhookTriggerFilterDoc{
			FilterType:    webhookFilterType,
			WebhookId:     "297a512a-efb4-45f2-be87-e74a24398383",
			RequireApiKey: true,
		},
		Action: webhookTriggerActionDoc{
			ActionType: runRunbookActionType,
			RunbookId:  "Runbooks-4",
		},
	}

	attributes := flattenWebhookTriggerForDataSource(trigger).Attributes()

	requireTriggerBool(t, attributes, "require_api_key", true)
	require.NotContains(t, attributes, "secret")

	_, secretExposed := attributes["secret"]
	require.False(t, secretExposed)
}

func TestAccDataSourceWebhookTriggers(t *testing.T) {
	t.Parallel()
	resourceID := testAccTriggerResourceID()
	dataSource := fmt.Sprintf("data.octopusdeploy_webhook_triggers.%s_all", resourceID)
	firstTrigger := "octopusdeploy_webhook_trigger." + resourceID + "_first"
	secondTrigger := "octopusdeploy_webhook_trigger." + resourceID + "_second"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccWebhookTriggerFixtures(resourceID) + testAccDataSourceWebhookTriggersConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceIDSet(dataSource),
					resource.TestCheckResourceAttr(dataSource, "webhook_triggers.#", "2"),
					resource.TestCheckResourceAttrPair(dataSource, "webhook_triggers.0.id", firstTrigger, "id"),
					resource.TestCheckResourceAttr(dataSource, "webhook_triggers.0.description", "authenticated by secret"),
					resource.TestCheckResourceAttr(dataSource, "webhook_triggers.0.require_api_key", "false"),
					resource.TestCheckResourceAttrSet(dataSource, "webhook_triggers.0.webhook_id"),
					resource.TestCheckResourceAttrPair(dataSource, "webhook_triggers.0.run_runbook_action.runbook_id", "octopusdeploy_runbook."+resourceID, "id"),
					resource.TestCheckResourceAttrPair(dataSource, "webhook_triggers.0.run_runbook_action.target_environment_ids.0", "octopusdeploy_environment."+resourceID, "id"),
					resource.TestCheckResourceAttr(dataSource, "webhook_triggers.0.tenant_ids.#", "0"),

					resource.TestCheckResourceAttrPair(dataSource, "webhook_triggers.1.id", secondTrigger, "id"),
					resource.TestCheckResourceAttr(dataSource, "webhook_triggers.1.require_api_key", "true"),
					resource.TestCheckResourceAttr(dataSource, "webhook_triggers.1.is_disabled", "true"),

					// The webhook ids of the two triggers differ, and neither is the
					// trigger id, which is what the URL Octopus publishes is built
					// from.
					testAccDataSourceWebhookIDsDiffer(resourceID),

					// Nothing the fixtures secret-worthy ends up in the read.
					testAccCheckDataSourceCarriesNoSecret(dataSource, "webhook-secret-value"),
				),
			},
			// The two triggers can be narrowed by name, which is how an author
			// finds the one that authenticates with a secret.
			{
				Config: testAccWebhookTriggerFixtures(resourceID) + testAccDataSourceWebhookTriggersByNameConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("data.octopusdeploy_webhook_triggers.%[1]s_name", resourceID), "webhook_triggers.#", "1"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_webhook_triggers.%[1]s_name", resourceID), "webhook_triggers.0.id", secondTrigger, "id"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.octopusdeploy_webhook_triggers.%[1]s_name", resourceID), "webhook_triggers.0.webhook_id", secondTrigger, "webhook_id"),
				),
			},
		},
	})
}

// testAccDataSourceWebhookIDsDiffer checks that the data source reports the
// server generated webhook identifier rather than echoing the trigger id.
func testAccDataSourceWebhookIDsDiffer(resourceID string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		data, ok := s.RootModule().Resources[fmt.Sprintf("data.octopusdeploy_webhook_triggers.%s_all", resourceID)]
		if !ok {
			return fmt.Errorf("not found: data.octopusdeploy_webhook_triggers.%s_all", resourceID)
		}

		first := data.Primary.Attributes["webhook_triggers.0.webhook_id"]
		second := data.Primary.Attributes["webhook_triggers.1.webhook_id"]
		if first == "" || second == "" {
			return fmt.Errorf("webhook ids not reported: %q, %q", first, second)
		}
		if first == second {
			return fmt.Errorf("both triggers report webhook id %s", first)
		}
		if first == data.Primary.Attributes["webhook_triggers.0.id"] {
			return fmt.Errorf("the webhook id is the trigger id, so the read did not report the invocation identifier")
		}

		return nil
	}
}

// testAccCheckDataSourceCarriesNoSecret fails if any attribute of a data source
// holds one of the values the fixtures configured as a secret. The secret
// attribute is absent from the schema, so this catches a mapping that reaches for
// it by accident.
func testAccCheckDataSourceCarriesNoSecret(name string, secrets ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		for attribute, value := range rs.Primary.Attributes {
			for _, secret := range secrets {
				if strings.Contains(value, secret) {
					return fmt.Errorf("%s holds %s, which is a secret value", attribute, secret)
				}
			}
		}

		return nil
	}
}

// testAccWebhookTriggerFixtures creates a project holding two webhook triggers
// that run one runbook: one authenticated by a secret and one by an API key.
func testAccWebhookTriggerFixtures(resourceID string) string {
	return testAccTriggerProjectFixtures(resourceID) + fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s" {
  name = "%[1]s-env"
}

resource "octopusdeploy_runbook" "%[1]s" {
  name       = "%[1]s-runbook"
  project_id = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_webhook_trigger" "%[1]s_first" {
  name        = "%[1]s first"
  description = "authenticated by secret"
  project_id  = octopusdeploy_project.%[1]s.id
  secret      = "webhook-secret-value"

  run_runbook_action = {
    runbook_id             = octopusdeploy_runbook.%[1]s.id
    target_environment_ids = [octopusdeploy_environment.%[1]s.id]
  }
}

resource "octopusdeploy_webhook_trigger" "%[1]s_second" {
  name            = "%[1]s second"
  project_id      = octopusdeploy_project.%[1]s.id
  require_api_key = true
  is_disabled     = true

  run_runbook_action = {
    runbook_id             = octopusdeploy_runbook.%[1]s.id
    target_environment_ids = [octopusdeploy_environment.%[1]s.id]
  }
}
`, resourceID)
}

func testAccDataSourceWebhookTriggersConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_webhook_triggers" "%[1]s_all" {
  project_id = octopusdeploy_project.%[1]s.id

  depends_on = [
    octopusdeploy_webhook_trigger.%[1]s_first,
    octopusdeploy_webhook_trigger.%[1]s_second,
  ]
}
`, resourceID)
}

func testAccDataSourceWebhookTriggersByNameConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_webhook_triggers" "%[1]s_name" {
  project_id = octopusdeploy_project.%[1]s.id
  name       = "%[1]s second"

  depends_on = [
    octopusdeploy_webhook_trigger.%[1]s_first,
    octopusdeploy_webhook_trigger.%[1]s_second,
  ]
}
`, resourceID)
}
