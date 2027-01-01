package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/environments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/runbooks"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// The adversarial tests of octopusdeploy_webhook_trigger and its
// octopusdeploy_webhook_triggers data source. They were measured on the local
// server (2027.0.13664, unlicensed):
//
//   - a secret that Octopus stores and accepts but that can never authenticate
//     a request, because the web server trims the header value and a header
//     cannot carry a control character;
//   - a trigger that selects its runbook by tags, which the client library
//     reads as an empty runbook id;
//   - a trigger of another kind in the same project collection, which the
//     client library cannot decode and which used to break the whole data
//     source read;
//   - a secret that is only known during the apply, which the plan-time check
//     cannot see.
//
// A webhook trigger is attached to a project, and the local server's license
// forbids creating one, so the fixture below reuses a project the provider's
// space already holds and creates only the runbook and the environments. A
// licensed server creates an isolated project instead.

// webhookTriggerAdvFixture is a project, a runbook in it and the environments
// the trigger tests target. space is nil when the fixture reuses the provider's
// own space rather than an isolated one.
type webhookTriggerAdvFixture struct {
	space        *TestSpace
	client       *client.Client
	spaceID      string
	projectID    string
	runbookID    string
	environments []string
}

func (f *webhookTriggerAdvFixture) providerConfig() string {
	if f.space == nil {
		return ""
	}
	return f.space.ProviderConfig()
}

// newWebhookTriggerAdvFixture returns a project the trigger tests can attach to.
// It creates one in an isolated space, because a project in the default space can
// belong to a test that runs at the same time. Without a license that allows it,
// it falls back to a project the space already holds. It skips when neither is
// possible.
func newWebhookTriggerAdvFixture(t *testing.T) *webhookTriggerAdvFixture {
	t.Helper()

	if f := createWebhookTriggerProject(t); f != nil {
		return ensureWebhookTriggerRunbookAndEnvironments(t, f)
	}
	if f := reuseWebhookTriggerProject(t); f != nil {
		return ensureWebhookTriggerRunbookAndEnvironments(t, f)
	}

	t.Skip("no project is available: the license forbids creating one and the space holds none")
	return nil
}

// reuseWebhookTriggerProject takes the first project the provider's own space
// already holds. The local server holds exactly one, inserted outside the
// license; a licensed server that already holds a project reuses it too.
func reuseWebhookTriggerProject(t *testing.T) *webhookTriggerAdvFixture {
	t.Helper()

	if octoClient == nil {
		return nil
	}
	spaceID := octoClient.GetSpaceID()
	found, err := projects.GetAll(octoClient, spaceID)
	if err != nil || len(found) == 0 {
		return nil
	}

	project := found[0]
	t.Logf("reusing project %s (%s) in %s", project.GetID(), project.GetName(), spaceID)
	return &webhookTriggerAdvFixture{client: octoClient, spaceID: spaceID, projectID: project.GetID()}
}

// createWebhookTriggerProject makes an isolated space and project, which is what
// a licensed server does. It returns nil when the license refuses the project,
// in which case the space is removed by NewTestSpace's cleanup.
func createWebhookTriggerProject(t *testing.T) *webhookTriggerAdvFixture {
	t.Helper()

	space := NewTestSpace(t)
	project, err := projects.Add(space.Client, projects.NewProject("webhook-trigger-adv", space.LifecycleID, space.ProjectGroupID))
	if err != nil {
		t.Logf("the license refused a project (%s); falling back", err)
		return nil
	}
	return &webhookTriggerAdvFixture{space: space, client: space.Client, spaceID: space.ID, projectID: project.GetID()}
}

// ensureWebhookTriggerRunbookAndEnvironments gives the fixture a runbook of its
// own and two environments, each removed when the test ends. Tenants are not
// created: the license forbids them, and tenant_ids is optional.
func ensureWebhookTriggerRunbookAndEnvironments(t *testing.T, f *webhookTriggerAdvFixture) *webhookTriggerAdvFixture {
	t.Helper()

	suffix := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	runbook, err := runbooks.Add(f.client, runbooks.NewRunbook("webhook-adv-runbook-"+suffix, f.projectID))
	require.NoError(t, err)
	f.runbookID = runbook.GetID()
	t.Cleanup(func() { _ = runbooks.DeleteByID(f.client, f.spaceID, f.runbookID) })

	for i := range 2 {
		env, err := environments.Add(f.client, environments.NewEnvironment(fmt.Sprintf("webhook-adv-env-%s-%d", suffix, i)))
		require.NoError(t, err)
		f.environments = append(f.environments, env.GetID())
		t.Cleanup(func() { _ = environments.DeleteByID(f.client, f.spaceID, env.GetID()) })
	}

	return f
}

// createWebhookTriggerScheduledSibling adds a continuous-daily scheduled trigger
// to the fixture project. The server answers its RunAfter and RunUntil as a zero
// date without a zone, which the pinned client library cannot decode, so it is
// the unparseable sibling that used to break the data source read. It is removed
// by a raw delete, because reading it back would fail the same way.
func createWebhookTriggerScheduledSibling(t *testing.T, f *webhookTriggerAdvFixture, name string) string {
	t.Helper()

	body := map[string]any{
		"Name":      name,
		"ProjectId": f.projectID,
		"Filter": map[string]any{
			"FilterType":     "ContinuousDailySchedule",
			"Interval":       "OnceEveryMinute",
			"MinuteInterval": 30,
			"DaysOfWeek":     []string{"Monday"},
			"Timezone":       "UTC",
		},
		"Action": map[string]any{
			"ActionType":     "RunRunbook",
			"RunbookId":      f.runbookID,
			"EnvironmentIds": []string{f.environments[0]},
			"TenantIds":      []any{},
			"TenantTags":     []any{},
		},
	}
	created, err := newclient.Post[struct{ Id string }](f.client.HttpSession(), "/api/"+f.spaceID+"/projecttriggers", body)
	require.NoError(t, err)
	t.Cleanup(func() { _ = triggers.DeleteById(f.client, f.spaceID, created.Id) })
	return created.Id
}

type webhookTriggerAdvConfigArgs struct {
	name        string
	description string
	auth        string // `secret = "..."` or `require_api_key = true`
	isDisabled  bool
	envIDs      []string
	extra       string
}

// webhookTriggerAdvConfig builds the configuration of the trigger under test.
func webhookTriggerAdvConfig(f *webhookTriggerAdvFixture, args webhookTriggerAdvConfigArgs) string {
	envs := "[]"
	if len(args.envIDs) > 0 {
		quoted := make([]string, len(args.envIDs))
		for i, id := range args.envIDs {
			quoted[i] = fmt.Sprintf("%q", id)
		}
		envs = "[" + strings.Join(quoted, ", ") + "]"
	}

	return fmt.Sprintf(`
resource "octopusdeploy_webhook_trigger" "test" {
  name        = %q
  description = %q
  project_id  = %q
  is_disabled = %t
  %s

  run_runbook_action = {
    runbook_id             = %q
    target_environment_ids = %s
  }
  %s
}
`, args.name, args.description, f.projectID, args.isDisabled, args.auth, f.runbookID, envs, args.extra)
}

func (f *webhookTriggerAdvFixture) triggerExists(address string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[address]
		if !ok {
			return fmt.Errorf("not found: %s", address)
		}
		trigger, err := triggers.GetById(f.client, f.spaceID, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("failed to read webhook trigger (%s): %s", rs.Primary.ID, err)
		}
		if trigger == nil {
			return fmt.Errorf("webhook trigger (%s) does not exist", rs.Primary.ID)
		}
		return nil
	}
}

func (f *webhookTriggerAdvFixture) checkDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_webhook_trigger" {
			continue
		}
		if trigger, err := triggers.GetById(f.client, f.spaceID, rs.Primary.ID); err == nil && trigger != nil {
			return fmt.Errorf("webhook trigger (%s) still exists", rs.Primary.ID)
		}
	}
	return nil
}

// The secret is checked against the header that presents it, not against what
// Octopus stores: Octopus accepts any text, but the web server trims the header
// value and a header cannot carry a control character, so a secret with either
// is stored and can never fire.
func TestWebhookSecretProblemRefusesWhatCanNeverAuthenticate(t *testing.T) {
	for name, test := range map[string]struct {
		secret string
		want   string
	}{
		"empty is left to the length check": {"", ""},
		"plain":                             {"probe-secret-1", ""},
		"unicode":                           {"sécret-🔒", ""},
		"a tab inside survives":             {"sec\tret", ""},
		"nothing but white space":           {"   ", "nothing but white space"},
		"a tab is white space too":          {"\t", "nothing but white space"},
		"trailing space":                    {"probe-secret-1 ", "begins or ends with white space"},
		"leading space":                     {" probe-secret-1", "begins or ends with white space"},
		"trailing tab":                      {"probe-secret-1\t", "begins or ends with white space"},
		"a newline inside":                  {"sec\nret", "control character"},
		"a carriage return inside":          {"sec\rret", "control character"},
		"a NUL inside":                      {"sec\x00ret", "control character"},
		"delete inside":                     {"sec\x7fret", "control character"},
	} {
		t.Run(name, func(t *testing.T) {
			problem := schemas.WebhookSecretProblem(test.secret)
			if test.want == "" {
				require.Empty(t, problem, "a secret that can authenticate was refused")
				return
			}
			require.Contains(t, problem, test.want)
			require.Contains(t, problem, "could never fire")
		})
	}
}

// The flatten check the import path relies on: a trigger of another kind, a
// trigger that does not run a runbook, and a trigger that selects its runbook by
// tags all read as something the state cannot hold, so the read stops with a
// message that names the trigger.
func TestWebhookTriggerFlattenRefusesWhatTheStateCannotHold(t *testing.T) {
	runs := func(runbook string) *actions.RunRunbookAction {
		return &actions.RunRunbookAction{Runbook: runbook, Environments: []string{"Environments-1"}}
	}

	t.Run("a webhook trigger that runs a runbook flattens", func(t *testing.T) {
		trigger := newTestProjectTrigger("ProjectTriggers-1", "webhook", runs("Runbooks-1"),
			filters.NewWebhookTriggerFilter(false, core.NewSensitiveValue("s3cr3t")))
		data := &schemas.WebhookTriggerResourceModel{}
		require.NoError(t, flattenWebhookTrigger(trigger, data))
		require.Equal(t, "ProjectTriggers-1", data.ID.ValueString())
		require.Equal(t, "Runbooks-1", data.RunRunbookAction.RunbookId.ValueString())
	})

	t.Run("a trigger of another kind is refused", func(t *testing.T) {
		trigger := newTestProjectTrigger("ProjectTriggers-2", "git",
			actions.NewCreateReleaseAction("Channels-1"), filters.NewGitTriggerFilter(nil))
		err := flattenWebhookTrigger(trigger, &schemas.WebhookTriggerResourceModel{})
		require.ErrorContains(t, err, "is not a webhook trigger")
	})

	t.Run("a webhook trigger that does not run a runbook is refused", func(t *testing.T) {
		trigger := newTestProjectTrigger("ProjectTriggers-3", "webhook",
			actions.NewCreateReleaseAction("Channels-1"), filters.NewWebhookTriggerFilter(false, core.NewSensitiveValue("s")))
		err := flattenWebhookTrigger(trigger, &schemas.WebhookTriggerResourceModel{})
		require.ErrorContains(t, err, "does not run a runbook")
	})

	t.Run("a trigger that selects its runbook by tags is refused", func(t *testing.T) {
		// The client library does not carry the tags, so such a trigger decodes
		// to a RunRunbook action with an empty runbook id.
		trigger := newTestProjectTrigger("ProjectTriggers-4", "tagged", runs(""),
			filters.NewWebhookTriggerFilter(false, core.NewSensitiveValue("s")))
		err := flattenWebhookTrigger(trigger, &schemas.WebhookTriggerResourceModel{})
		require.ErrorContains(t, err, "selects its runbook by tags")
	})
}

// The apply-time check, for a secret that was unknown while planning and so
// reached Create or Update as the empty value the plan-time check would have
// refused. Octopus answers such a write with a 400 that names neither attribute.
func TestWebhookTriggerAuthProblemRefusesAMissingSecretAtApply(t *testing.T) {
	require.Empty(t, webhookTriggerAuthProblem(&schemas.WebhookTriggerResourceModel{
		RequireApiKey: types.BoolValue(true),
	}), "require_api_key needs no secret")

	require.Contains(t, webhookTriggerAuthProblem(&schemas.WebhookTriggerResourceModel{
		RequireApiKey: types.BoolValue(false),
		Secret:        types.StringNull(),
	}), "requires either")

	require.Contains(t, webhookTriggerAuthProblem(&schemas.WebhookTriggerResourceModel{
		RequireApiKey: types.BoolValue(false),
		Secret:        types.StringValue(""),
	}), "requires either")

	require.Contains(t, webhookTriggerAuthProblem(&schemas.WebhookTriggerResourceModel{
		RequireApiKey: types.BoolValue(false),
		Secret:        types.StringValue(" padded "),
	}), "could never fire")

	require.Empty(t, webhookTriggerAuthProblem(&schemas.WebhookTriggerResourceModel{
		RequireApiKey: types.BoolValue(false),
		Secret:        types.StringValue("probe-secret-1"),
	}), "a secret that can authenticate passes")
}

// The whole lifecycle against the fixture project: create, update, rotate the
// secret, switch the authentication mode and back, and import. The secret is the
// one attribute an import cannot read, because Octopus never returns it.
func TestAccResourceWebhookTriggerAdversarialLifecycle(t *testing.T) {
	t.Parallel()
	f := newWebhookTriggerAdvFixture(t)
	address := "octopusdeploy_webhook_trigger.test"
	suffix := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	name := "adv-lifecycle-" + suffix

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             f.checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: f.providerConfig() + webhookTriggerAdvConfig(f, webhookTriggerAdvConfigArgs{
					name: name, description: "created", auth: `secret = "lifecycle-secret"`, envIDs: f.environments[:1],
				}),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(address, "id"),
					resource.TestCheckResourceAttr(address, "name", name),
					resource.TestCheckResourceAttr(address, "description", "created"),
					resource.TestCheckResourceAttr(address, "project_id", f.projectID),
					resource.TestCheckResourceAttrSet(address, "space_id"),
					resource.TestCheckResourceAttrSet(address, "webhook_id"),
					resource.TestCheckResourceAttr(address, "require_api_key", "false"),
					resource.TestCheckResourceAttr(address, "is_disabled", "false"),
					resource.TestCheckResourceAttr(address, "run_runbook_action.runbook_id", f.runbookID),
					resource.TestCheckResourceAttr(address, "run_runbook_action.target_environment_ids.#", "1"),
					f.triggerExists(address),
				),
			},
			{
				Config: f.providerConfig() + webhookTriggerAdvConfig(f, webhookTriggerAdvConfigArgs{
					name: name, description: "updated", auth: `secret = "lifecycle-secret"`, isDisabled: true, envIDs: f.environments,
				}),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "description", "updated"),
					resource.TestCheckResourceAttr(address, "is_disabled", "true"),
					resource.TestCheckResourceAttr(address, "run_runbook_action.target_environment_ids.#", "2"),
					f.triggerExists(address),
				),
			},
			{
				Config: f.providerConfig() + webhookTriggerAdvConfig(f, webhookTriggerAdvConfigArgs{
					name: name, description: "updated", auth: `secret = "rotated-secret"`, isDisabled: true, envIDs: f.environments,
				}),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "secret", "rotated-secret"),
					f.triggerExists(address),
				),
			},
			{
				Config: f.providerConfig() + webhookTriggerAdvConfig(f, webhookTriggerAdvConfigArgs{
					name: name, description: "updated", auth: `require_api_key = true`, isDisabled: true, envIDs: f.environments,
				}),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "require_api_key", "true"),
					resource.TestCheckNoResourceAttr(address, "secret"),
					f.triggerExists(address),
				),
			},
			{
				Config: f.providerConfig() + webhookTriggerAdvConfig(f, webhookTriggerAdvConfigArgs{
					name: name, description: "updated", auth: `secret = "back-to-secret"`, isDisabled: true, envIDs: f.environments,
				}),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "require_api_key", "false"),
					resource.TestCheckResourceAttr(address, "secret", "back-to-secret"),
					f.triggerExists(address),
				),
			},
			{
				ResourceName:            address,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret"},
			},
		},
	})
}

// A secret that Octopus stores and accepts but that can never authenticate a
// request is refused while planning, with the reason it can never fire. These
// pass on the fixed code and fail on the old one, which stored them.
func TestAccResourceWebhookTriggerAdversarialRefusesDeadSecrets(t *testing.T) {
	t.Parallel()
	f := newWebhookTriggerAdvFixture(t)
	suffix := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	for name, test := range map[string]struct {
		auth string
		want string
	}{
		"nothing but white space":  {auth: `secret = " "`, want: `nothing\s+but\s+white\s+space`},
		"padded with spaces":       {auth: `secret = " padded "`, want: `begins\s+or\s+ends\s+with\s+white\s+space`},
		"trailing tab":             {auth: `secret = "padded\t"`, want: `begins\s+or\s+ends\s+with\s+white\s+space`},
		"a newline inside":         {auth: `secret = "sec\nret"`, want: `control\s+character`},
		"a carriage return inside": {auth: `secret = "sec\rret"`, want: `control\s+character`},
		"a NUL inside":             {auth: `secret = "sec\u0000ret"`, want: `control\s+character`},
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: f.providerConfig() + webhookTriggerAdvConfig(f, webhookTriggerAdvConfigArgs{
						name: "adv-dead-" + suffix, auth: test.auth, envIDs: f.environments[:1],
					}),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(test.want),
				}},
			})
		})
	}
}

// The import ID is written into request paths, so an ID that changes the path or
// carries a query is refused rather than sent. A trigger of another kind in the
// same collection is refused with a message that names it.
func TestAccResourceWebhookTriggerAdversarialImportRefusals(t *testing.T) {
	t.Parallel()
	f := newWebhookTriggerAdvFixture(t)
	suffix := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	address := "octopusdeploy_webhook_trigger.test"

	// A continuous-daily scheduled trigger sits in the same collection. The
	// client library cannot decode its zero dates, so the import fails; the
	// point is that it fails instead of importing the wrong kind.
	scheduledID := createWebhookTriggerScheduledSibling(t, f, "adv-import-scheduled-"+suffix)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             f.checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: f.providerConfig() + webhookTriggerAdvConfig(f, webhookTriggerAdvConfigArgs{
					name: "adv-import-" + suffix, auth: `secret = "import-secret"`, envIDs: f.environments[:1],
				}),
			},
			{
				ResourceName:  address,
				ImportState:   true,
				ImportStateId: scheduledID,
				ExpectError:   regexp.MustCompile(`unable to load webhook trigger|is not a webhook trigger`),
			},
			{
				ResourceName:  address,
				ImportState:   true,
				ImportStateId: "../projects/" + f.projectID,
				ExpectError:   regexp.MustCompile(`non-existent|Incorrect Import Identifier|not the ID`),
			},
			{
				ResourceName:  address,
				ImportState:   true,
				ImportStateId: "ProjectTriggers-1?x=1",
				ExpectError:   regexp.MustCompile(`non-existent|Incorrect Import Identifier|not the ID`),
			},
		},
	})
}

// The data source reads the whole trigger collection of a project and decodes
// only the webhook ones, so a scheduled trigger the client library cannot decode
// no longer breaks the read. The old code decoded every item and failed the
// whole read on the scheduled trigger's zero dates.
func TestAccDataSourceWebhookTriggersAdversarialReadsPastUnparseableSiblings(t *testing.T) {
	t.Parallel()
	f := newWebhookTriggerAdvFixture(t)
	suffix := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	name := "adv-ds-" + suffix
	dataSource := "data.octopusdeploy_webhook_triggers.test"

	createWebhookTriggerScheduledSibling(t, f, "adv-ds-scheduled-"+suffix)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: f.providerConfig() +
				webhookTriggerAdvConfig(f, webhookTriggerAdvConfigArgs{
					name: name, auth: `secret = "ds-secret"`, envIDs: f.environments[:1],
				}) + fmt.Sprintf(`
data "octopusdeploy_webhook_triggers" "test" {
  project_id = %q
  name       = %q

  depends_on = [octopusdeploy_webhook_trigger.test]
}
`, f.projectID, name),
			Check: resource.ComposeTestCheckFunc(
				testAccCheckDataSourceIDSet(dataSource),
				resource.TestCheckResourceAttr(dataSource, "webhook_triggers.#", "1"),
				resource.TestCheckResourceAttr(dataSource, "webhook_triggers.0.name", name),
				resource.TestCheckResourceAttrPair(dataSource, "webhook_triggers.0.id", "octopusdeploy_webhook_trigger.test", "id"),
				resource.TestCheckResourceAttrSet(dataSource, "webhook_triggers.0.webhook_id"),
				resource.TestCheckResourceAttr(dataSource, "webhook_triggers.0.require_api_key", "false"),
				// The secret is never reported.
				testAccCheckDataSourceCarriesNoSecret(dataSource, "ds-secret"),
			),
		}},
	})
}
