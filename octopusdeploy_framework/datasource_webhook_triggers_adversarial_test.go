package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// The webhook triggers data source reads the whole trigger collection of a
// project and keeps the webhook ones. Its fixtures are created straight through
// the API: the read answers whatever the API holds, and a trigger of another
// kind - the one that used to break the typed decode - can only be created
// where the server accepts it, not through this provider's resources.
type webhookTriggersFixture struct {
	space         *TestSpace
	projectID     string
	environmentID string
	runbookID     string
}

func newWebhookTriggersFixture(t *testing.T) *webhookTriggersFixture {
	t.Helper()
	space := NewTestSpace(t)
	f := &webhookTriggersFixture{space: space}
	f.projectID = f.createProject(t)
	f.environmentID = f.createEnvironment(t)
	f.runbookID = f.createRunbook(t)
	return f
}

func (f *webhookTriggersFixture) createProject(t *testing.T) string {
	t.Helper()
	created, err := newclient.Post[idDocument](f.space.Client.HttpSession(),
		"/api/"+f.space.ID+"/projects",
		map[string]any{
			"Name":           "AdvWhTrig" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha),
			"LifecycleId":    f.space.LifecycleID,
			"ProjectGroupId": f.space.ProjectGroupID,
		})
	require.NoError(t, err)
	return created.Id
}

func (f *webhookTriggersFixture) createEnvironment(t *testing.T) string {
	t.Helper()
	created, err := newclient.Post[idDocument](f.space.Client.HttpSession(),
		"/api/"+f.space.ID+"/environments",
		map[string]any{"Name": "AdvWhTrigEnv" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha)})
	require.NoError(t, err)
	return created.Id
}

func (f *webhookTriggersFixture) createRunbook(t *testing.T) string {
	t.Helper()
	created, err := newclient.Post[idDocument](f.space.Client.HttpSession(),
		"/api/"+f.space.ID+"/runbooks?runbookProcessStyle=ByDefinition",
		map[string]any{
			"Name":               "AdvWhTrigRunbook" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha),
			"ProjectId":          f.projectID,
			"RunRetentionPolicy": map[string]any{"ShouldKeep": false},
		})
	require.NoError(t, err)
	return created.Id
}

// createTagSet makes a tag set holding one tag and reports the tag's canonical
// name, which is what a trigger scoped by tags names.
func (f *webhookTriggersFixture) createTagSet(t *testing.T) string {
	t.Helper()
	tagName := "probe" + acctest.RandStringFromCharSet(6, acctest.CharSetAlpha)
	setName := "AdvWhTrigTagSet" + acctest.RandStringFromCharSet(6, acctest.CharSetAlpha)
	created, err := newclient.Post[struct {
		Id   string `json:"Id"`
		Tags []struct {
			CanonicalTagName string `json:"CanonicalTagName"`
		} `json:"Tags"`
	}](f.space.Client.HttpSession(),
		"/api/"+f.space.ID+"/tagsets",
		map[string]any{
			"Name": setName,
			"Tags": []map[string]any{{"Name": tagName}},
		})
	require.NoError(t, err)
	require.Len(t, created.Tags, 1)
	return created.Tags[0].CanonicalTagName
}

type idDocument struct {
	Id string `json:"Id"`
}

// addTrigger creates one trigger of the project and reports its id.
func (f *webhookTriggersFixture) addTrigger(t *testing.T, body map[string]any) string {
	t.Helper()
	created, err := newclient.Post[idDocument](f.space.Client.HttpSession(),
		"/api/"+f.space.ID+"/projects/"+f.projectID+"/triggers",
		body)
	require.NoError(t, err)
	return created.Id
}

// addWebhookTrigger creates a webhook trigger authenticating with a secret.
func (f *webhookTriggersFixture) addWebhookTrigger(t *testing.T, name string) string {
	t.Helper()
	return f.addTrigger(t, map[string]any{
		"Name": name,
		"Filter": map[string]any{
			"FilterType": "WebhookFilter",
			"Secret":     map[string]any{"NewValue": "adv-webhook-secret"},
		},
		"Action": map[string]any{
			"ActionType":     "RunRunbook",
			"RunbookId":      f.runbookID,
			"EnvironmentIds": []string{f.environmentID},
		},
	})
}

// addApiKeyWebhookTrigger creates a webhook trigger authenticating with an API key.
func (f *webhookTriggersFixture) addApiKeyWebhookTrigger(t *testing.T, name string) string {
	t.Helper()
	return f.addTrigger(t, map[string]any{
		"Name": name,
		"Filter": map[string]any{
			"FilterType":    "WebhookFilter",
			"RequireApiKey": true,
		},
		"Action": map[string]any{
			"ActionType":     "RunRunbook",
			"RunbookId":      f.runbookID,
			"EnvironmentIds": []string{f.environmentID},
		},
	})
}

// addDeployLatestTrigger creates a trigger of another kind whose action type the
// client library does not model: the server creates and answers
// DeployLatestReleaseToEnvironment, while go-octopusdeploy's ActionType enum
// stops at five values and refuses the whole collection when it meets one it
// does not know.
func (f *webhookTriggersFixture) addDeployLatestTrigger(t *testing.T, name string) string {
	t.Helper()
	return f.addTrigger(t, map[string]any{
		"Name": name,
		"Filter": map[string]any{
			"FilterType":  "MachineFilter",
			"EventGroups": []string{"Deployment"},
		},
		"Action": map[string]any{
			"ActionType":                         "DeployLatestReleaseToEnvironment",
			"EnvironmentId":                      f.environmentID,
			"ShouldRedeployWhenReleaseIsCurrent": true,
		},
	})
}

// addTagScopedWebhookTrigger creates a webhook trigger that runs the runbooks of
// one tag instead of naming a runbook.
func (f *webhookTriggersFixture) addTagScopedWebhookTrigger(t *testing.T, name, canonicalTag string) string {
	t.Helper()
	return f.addTrigger(t, map[string]any{
		"Name": name,
		"Filter": map[string]any{
			"FilterType":    "WebhookFilter",
			"RequireApiKey": true,
		},
		"Action": map[string]any{
			"ActionType":     "RunRunbook",
			"RunbookTags":    []string{canonicalTag},
			"EnvironmentIds": []string{f.environmentID},
		},
	})
}

const webhookTriggersDataSourceAddress = "data.octopusdeploy_webhook_triggers.test"

// webhookTriggersConfig is the HCL of the data source under test.
func (f *webhookTriggersFixture) webhookTriggersConfig(attributes ...string) string {
	return fmt.Sprintf(`
provider "octopusdeploy" {
  space_id = %q
}

data "octopusdeploy_webhook_triggers" "test" {
  project_id = %q
  %s
}
`, f.space.ID, f.projectID, strings.Join(attributes, "\n  "))
}

// checkWebhookTriggerNames asserts that the data source answered exactly the
// given triggers. The server orders the collection by name, but the check
// compares the set of names so the assertion does not depend on that order.
func checkWebhookTriggerNames(address string, names ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		dataSource, ok := s.RootModule().Resources[address]
		if !ok {
			return fmt.Errorf("data source %s is not in the state", address)
		}
		answered := answeredWebhookTriggerNames(dataSource)
		expected := append([]string{}, names...)
		sort.Strings(answered)
		sort.Strings(expected)
		if strings.Join(answered, ",") != strings.Join(expected, ",") {
			return fmt.Errorf("the data source answered %v, want %v", answered, expected)
		}
		return nil
	}
}

func answeredWebhookTriggerNames(dataSource *terraform.ResourceState) []string {
	names := []string{}
	for key, value := range dataSource.Primary.Attributes {
		if strings.HasPrefix(key, "webhook_triggers.") && strings.HasSuffix(key, ".name") {
			names = append(names, value)
		}
	}
	return names
}

// D2: the typed client decode refused a whole project's trigger collection when
// any trigger held an action type the client does not model, so one unrelated
// deploy-latest trigger failed the read of every webhook trigger - and a future
// server adding an action or filter type would do the same. The read now decodes
// the documents as they are and keeps the webhook ones by their filter.
func TestAccDataSourceWebhookTriggersReadsPastAnUnmodelledActionType(t *testing.T) {
	t.Parallel()
	f := newWebhookTriggersFixture(t)
	first := f.addWebhookTrigger(t, "AdvWhAlpha")
	second := f.addApiKeyWebhookTrigger(t, "AdvWhBeta")
	f.addDeployLatestTrigger(t, "AdvWhDeployLatest")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: f.webhookTriggersConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceIDSet(webhookTriggersDataSourceAddress),
					checkWebhookTriggerNames(webhookTriggersDataSourceAddress, "AdvWhAlpha", "AdvWhBeta"),
					resource.TestCheckResourceAttr(webhookTriggersDataSourceAddress, "webhook_triggers.#", "2"),
					resource.TestCheckResourceAttr(webhookTriggersDataSourceAddress, "webhook_triggers.1.require_api_key", "true"),
					testAccCheckDataSourceCarriesNoSecret(webhookTriggersDataSourceAddress, "adv-webhook-secret"),
					requireWebhookTriggerID(first),
					requireWebhookTriggerID(second),
				),
			},
			{
				// The same read survives a filter of a kind the client models but
				// this data source ignores.
				Config: f.webhookTriggersConfig(`partial_name = "AdvWh"`),
				Check:  checkWebhookTriggerNames(webhookTriggersDataSourceAddress, "AdvWhAlpha", "AdvWhBeta"),
			},
		},
	})
}

// requireWebhookTriggerID fails when the data source did not answer the trigger
// with the given id, which pins the trigger to its row rather than to a name.
func requireWebhookTriggerID(id string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		dataSource, ok := s.RootModule().Resources[webhookTriggersDataSourceAddress]
		if !ok {
			return fmt.Errorf("data source %s is not in the state", webhookTriggersDataSourceAddress)
		}
		for _, attribute := range []string{"webhook_triggers.0.id", "webhook_triggers.1.id"} {
			if dataSource.Primary.Attributes[attribute] == id {
				return nil
			}
		}
		return fmt.Errorf("no reported trigger has the id %s", id)
	}
}

// D1: the read builds its request path from project_id and space_id, and the
// server normalises a dot segment, a query or a fragment in that path - a
// configuration could make the read answer another project or space, or, when
// the normalised path names a document rather than a collection, answer nothing
// at all while the plan reported success. Both values are now held to the shape
// Octopus gives them, while planning.
func TestAccDataSourceWebhookTriggersRefusesPathInjection(t *testing.T) {
	t.Parallel()
	for testName, test := range map[string]struct{ attributes, expect string }{
		"project id with a dot segment":  {`project_id = "Projects-1/../../../Spaces-2/projects/Projects-3"`, `must be of the shape`},
		"project id with a query":        {`project_id = "Projects-1?take=1"`, `must be of the shape`},
		"project id with a fragment":     {`project_id = "Projects-1#Items"`, `must be of the shape`},
		"project id that is a slug":      {`project_id = "my-project"`, `must be of the shape`},
		"project id with a trailing dot": {`project_id = "Projects-1."`, `must be of the shape`},
		"space id with a dot segment":    {"project_id = \"Projects-1\"\n  space_id = \"Spaces-1/../../Spaces-2\"", `must be of the shape`},
		"space id with a query":          {"project_id = \"Projects-1\"\n  space_id = \"Spaces-1?x=1\"", `must be of the shape`},
		"space id that is not an id":     {"project_id = \"Projects-1\"\n  space_id = \"..\"", `must be of the shape`},
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf(`
data "octopusdeploy_webhook_triggers" "test" {
  %s
}
`, test.attributes),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(regexp.QuoteMeta(test.expect)),
				}},
			})
		})
	}
}

// D3: the server refuses a negative skip or take and one past Int32, and reads
// an explicit take of 0 as no items at all, while the data source used to accept
// every number, report the whole collection for a negative one, and report
// everything for take = 0.
func TestAccDataSourceWebhookTriggersRefusesInvalidPaging(t *testing.T) {
	t.Parallel()
	for testName, attribute := range map[string]string{
		"negative skip":                "skip = -1",
		"negative take":                "take = -1",
		"take past the server maximum": fmt.Sprintf("take = %d", 2147483647+1),
		"skip past the server maximum": fmt.Sprintf("skip = %d", 2147483647+1),
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf(`
data "octopusdeploy_webhook_triggers" "test" {
  project_id = "Projects-1"
  %s
}
`, attribute),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(`must\s+be\s+between`),
				}},
			})
		})
	}
}

// An explicit take of 0 asks for no items, as it does on the server; leaving
// skip and take out asks for the whole collection. The data source used to
// answer everything for take = 0.
func TestAccDataSourceWebhookTriggersPagesAsTheServerPages(t *testing.T) {
	t.Parallel()
	f := newWebhookTriggersFixture(t)
	f.addWebhookTrigger(t, "AdvWhPageA")
	f.addWebhookTrigger(t, "AdvWhPageB")
	f.addWebhookTrigger(t, "AdvWhPageC")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: f.webhookTriggersConfig(),
				Check:  checkWebhookTriggerNames(webhookTriggersDataSourceAddress, "AdvWhPageA", "AdvWhPageB", "AdvWhPageC"),
			},
			{
				Config: f.webhookTriggersConfig("take = 0"),
				Check:  resource.TestCheckResourceAttr(webhookTriggersDataSourceAddress, "webhook_triggers.#", "0"),
			},
			{
				Config: f.webhookTriggersConfig("take = 2"),
				Check:  checkWebhookTriggerNames(webhookTriggersDataSourceAddress, "AdvWhPageA", "AdvWhPageB"),
			},
			{
				Config: f.webhookTriggersConfig("skip = 2"),
				Check:  checkWebhookTriggerNames(webhookTriggersDataSourceAddress, "AdvWhPageC"),
			},
			{
				Config: f.webhookTriggersConfig("skip = 3"),
				Check:  resource.TestCheckResourceAttr(webhookTriggersDataSourceAddress, "webhook_triggers.#", "0"),
			},
			{
				Config: f.webhookTriggersConfig("skip = 0"),
				Check:  checkWebhookTriggerNames(webhookTriggersDataSourceAddress, "AdvWhPageA", "AdvWhPageB", "AdvWhPageC"),
			},
		},
	})
}

// D4: Octopus resolves a trigger id without regard to case, but the ids filter
// used to compare exactly, so a configuration spelling the id differently got
// nothing back for an id the server would have found.
func TestAccDataSourceWebhookTriggersMatchesIdsWithoutRegardToCase(t *testing.T) {
	t.Parallel()
	f := newWebhookTriggersFixture(t)
	id := f.addWebhookTrigger(t, "AdvWhCase")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: f.webhookTriggersConfig(fmt.Sprintf("ids = [%q]", strings.ToLower(id))),
				Check:  checkWebhookTriggerNames(webhookTriggersDataSourceAddress, "AdvWhCase"),
			},
			{
				Config: f.webhookTriggersConfig(fmt.Sprintf("ids = [%q, %q]", strings.ToUpper(id), "ProjectTriggers-999999")),
				Check:  checkWebhookTriggerNames(webhookTriggersDataSourceAddress, "AdvWhCase"),
			},
		},
	})
}

// D5: a webhook trigger can run the runbooks of a tag instead of naming a
// runbook, and the client library models only the runbook id, so the trigger
// used to report an empty runbook_id with nothing to say why. The read now
// reports the tags too.
func TestAccDataSourceWebhookTriggersReportsTagScopedRunbooks(t *testing.T) {
	t.Parallel()
	f := newWebhookTriggersFixture(t)
	canonicalTag := f.createTagSet(t)
	named := f.addWebhookTrigger(t, "AdvWhNamed")
	tagScoped := f.addTagScopedWebhookTrigger(t, "AdvWhTagScoped", canonicalTag)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: f.webhookTriggersConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(webhookTriggersDataSourceAddress, "webhook_triggers.#", "2"),
					requireWebhookTriggerActionField(named, "runbook_id", f.runbookID),
					requireWebhookTriggerActionField(tagScoped, "runbook_id", ""),
					requireWebhookTriggerActionTags(tagScoped, canonicalTag),
					requireWebhookTriggerActionField(named, "runbook_tags", ""),
				),
			},
		},
	})
}

// requireWebhookTriggerActionField finds the trigger with the given id among
// the reported ones and asserts one attribute of its run_runbook_action. A
// list attribute holds the empty string when it reports no elements, which is
// what distinguishes "no tags" from "not reported".
func requireWebhookTriggerActionField(id, attribute, expected string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		dataSource, ok := s.RootModule().Resources[webhookTriggersDataSourceAddress]
		if !ok {
			return fmt.Errorf("data source %s is not in the state", webhookTriggersDataSourceAddress)
		}
		for index := 0; ; index++ {
			prefix := fmt.Sprintf("webhook_triggers.%d.", index)
			triggerID, found := dataSource.Primary.Attributes[prefix+"id"]
			if !found {
				return fmt.Errorf("no reported trigger has the id %s", id)
			}
			if triggerID == id {
				key := prefix + "run_runbook_action." + attribute
				value, found := dataSource.Primary.Attributes[key]
				if !found && expected == "" {
					return nil
				}
				if value != expected {
					return fmt.Errorf("%s = %q, want %q", key, value, expected)
				}
				return nil
			}
		}
	}
}

// requireWebhookTriggerActionTags asserts the runbook_tags list of one trigger,
// compared as a set because Octopus answers tags in its own order.
func requireWebhookTriggerActionTags(id string, expected ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		dataSource, ok := s.RootModule().Resources[webhookTriggersDataSourceAddress]
		if !ok {
			return fmt.Errorf("data source %s is not in the state", webhookTriggersDataSourceAddress)
		}
		answered := map[string]bool{}
		count := 0
		for key, value := range dataSource.Primary.Attributes {
			if strings.HasPrefix(key, "webhook_triggers.") && strings.Contains(key, ".run_runbook_action.runbook_tags.") && !strings.HasSuffix(key, ".#") {
				answered[value] = true
			}
			if strings.HasPrefix(key, "webhook_triggers.") && strings.HasSuffix(key, ".run_runbook_action.runbook_tags.#") {
				count++
			}
		}
		if count == 0 {
			return fmt.Errorf("no trigger reports runbook_tags")
		}
		for _, want := range expected {
			if !answered[want] {
				return fmt.Errorf("runbook_tags does not hold %q; reported: %v", want, answered)
			}
		}
		if len(answered) != len(expected) {
			return fmt.Errorf("runbook_tags holds %v, want %v", answered, expected)
		}
		return nil
	}
}

// The read asks for the whole collection in one answer, so a project holding
// more triggers than the server's default first page reports all of them.
func TestAccDataSourceWebhookTriggersReturnsEveryTriggerPastTheDefaultPage(t *testing.T) {
	t.Parallel()
	f := newWebhookTriggersFixture(t)
	const count = 32
	names := make([]string, 0, count)
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("AdvWhBulk%02d", i)
		f.addWebhookTrigger(t, name)
		names = append(names, name)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: f.webhookTriggersConfig(),
			Check:  checkWebhookTriggerNames(webhookTriggersDataSourceAddress, names...),
		}},
	})
}
