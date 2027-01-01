package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"sync/atomic"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/credentials"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/subscriptions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tagsets"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// Issue #275: each of these configurations passed "terraform validate" and then crashed the provider.
func TestAccConfigurationsThatCrashedTheProvider(t *testing.T) {
	t.Parallel()
	name := projectSettingsName()

	// The value is unknown while planning, so that the value is checked again in the apply.
	const late = `
resource "terraform_data" "late" {
  input = %q
}
`
	sshWorker := func(host, port string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_ssh_connection_worker" "test" {
  name              = %q
  account_id        = "Accounts-1"
  machine_policy_id = "MachinePolicies-1"
  worker_pool_ids   = ["WorkerPools-1"]
  host              = %s
  port              = %s
  fingerprint       = "SHA256: 12345abc"
  dotnet_platform   = "linux-x64"
}`, name, host, port)
	}
	sshTarget := func(host, port string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_ssh_connection_deployment_target" "test" {
  name         = %q
  account_id   = "Accounts-1"
  environments = ["Environments-1"]
  roles        = ["web"]
  host         = %s
  port         = %s
  fingerprint  = "SHA256: 12345abc"
}`, name, host, port)
	}
	project := func(settings, url string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_project" "test" {
  name             = %q
  lifecycle_id     = "Lifecycles-1"
  project_group_id = "ProjectGroups-1"
  %s {
    url = %s
    %s
  }
}`, name, settings, url, map[string]string{
			"git_library_persistence_settings":           `git_credential_id = "GitCredentials-1"`,
			"git_username_password_persistence_settings": "username = \"u\"\n    password = \"p\"",
			"git_github_app_persistence_settings":        `github_connection_id = "GitHubAppConnections-1"`,
		}[settings])
	}
	polling := func(resourceType, url string) string {
		scope := "environments = [\"Environments-1\"]\n  roles = [\"web\"]"
		attribute := "uri"
		switch resourceType {
		case "octopusdeploy_kubernetes_agent_worker":
			scope = `worker_pool_ids = ["WorkerPools-1"]`
		case "octopusdeploy_polling_tentacle_deployment_target":
			attribute = "tentacle_url"
		}
		return fmt.Sprintf(`
resource %q "test" {
  name       = %q
  thumbprint = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
  %s         = %q
  %s
}`, resourceType, name, attribute, url, scope)
	}

	const invalidHost = `is\s+not\s+a\s+valid\s+host\s+name\s+or\s+IP\s+address`
	refused := map[string]struct{ config, message string }{
		"script module without a script":  {fmt.Sprintf("resource \"octopusdeploy_script_module\" \"test\" {\n  name = %q\n}", name), `(?i)script[\s\S]*required`},
		"SSH worker, host with a port":    {sshWorker(`"10.0.0.5:22"`, "22"), invalidHost},
		"SSH worker, host with a space":   {sshWorker(`"my host"`, "22"), invalidHost},
		"SSH worker, late host":           {fmt.Sprintf(late, "my host") + sshWorker("terraform_data.late.output", "22"), invalidHost},
		"SSH worker, negative port":       {sshWorker(`"example.org"`, "-1"), `between\s+1\s+and\s+65535`},
		"SSH worker, port too high":       {sshWorker(`"example.org"`, "70000"), `between\s+1\s+and\s+65535`},
		"SSH target, host with a port":    {sshTarget(`"10.0.0.5:22"`, "22"), invalidHost},
		"SSH target, host with a space":   {sshTarget(`"my host"`, "22"), invalidHost},
		"SSH target, port too high":       {sshTarget(`"example.org"`, "70000"), `in\s+the\s+range\s+\(1\s+-\s+65535\)`},
		"anonymous Git, SCP address":      {project("git_anonymous_persistence_settings", `"git@github.com:org/repo.git"`), `ssh://git@github.com/org/repo.git`},
		"library Git, SCP address":        {project("git_library_persistence_settings", `"git@github.com:org/repo.git"`), `ssh://git@github.com/org/repo.git`},
		"Git with a password, bad port":   {project("git_username_password_persistence_settings", `"https://example.org:port/repo.git"`), `Invalid\s+URL`},
		"GitHub app, SCP address":         {project("git_github_app_persistence_settings", `"git@github.com:org/repo.git"`), `ssh://git@github.com/org/repo.git`},
		"anonymous Git, late SCP address": {fmt.Sprintf(late, "git@github.com:org/repo.git") + project("git_anonymous_persistence_settings", "terraform_data.late.output"), `ssh://git@github.com/org/repo.git`},
		"listening worker, bad URL": {fmt.Sprintf(`
resource "octopusdeploy_listening_tentacle_worker" "test" {
  name              = %q
  machine_policy_id = "MachinePolicies-1"
  worker_pool_ids   = ["WorkerPools-1"]
  thumbprint        = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
  uri               = "https://my host:10933/"
}`, name), `Invalid\s+URL`},
		"polling target, bad URL":          {polling("octopusdeploy_polling_tentacle_deployment_target", "poll://a:b/"), `must\s+name\s+a\s+host`},
		"Kubernetes agent target, bad URL": {polling("octopusdeploy_kubernetes_agent_deployment_target", "poll://a:b/"), `valid\s+URL`},
		"Kubernetes agent worker, bad URL": {polling("octopusdeploy_kubernetes_agent_worker", "poll://a:b/"), `valid\s+URL`},
		"Kubernetes agent target, empty role": {fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = %[1]q
}

resource "octopusdeploy_kubernetes_agent_deployment_target" "test" {
  name         = %[1]q
  environments = [octopusdeploy_environment.test.id]
  roles        = ["web", ""]
  thumbprint   = "96203ED84246201C26A2F4360D7CBC36AC1D232D"
  uri          = "poll://abcdefghij0123456789/"
}`, name), `The\s+value\s+must\s+not\s+be\s+blank`},
		"tag in a missing tag set": {`
resource "octopusdeploy_tag" "test" {
  name       = "test"
  color      = "#333333"
  tag_set_id = "TagSets-999999"
}`, `Unable\s+to\s+read\s+the\s+tag\s+set`},
	}

	for description, test := range refused {
		t.Run(description, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{Config: test.config, ExpectError: regexp.MustCompile(test.message)},
					// The test destroys the last configuration, which has to be valid
					{Config: `data "octopusdeploy_environments" "none" { ids = ["Environments-999999"] }`},
				},
			})
		})
	}
}

// SDK v2 passes an empty string in a list as nil, which crashed the provider.
// octopusdeploy_worker_pools refuses a blank element on purpose, because Octopus would answer every pool;
// datasource_worker_pools_adversarial_test.go covers that refusal.
func TestAccDataSourcesAcceptAnEmptyID(t *testing.T) {
	t.Parallel()
	config := ""
	for _, dataSource := range []string{"teams", "certificates", "channels", "accounts", "deployment_targets", "machine_policies", "user_roles"} {
		config += fmt.Sprintf("data \"octopusdeploy_%s\" \"test\" {\n  ids = [\"\"]\n}\n", dataSource)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    []resource.TestStep{{Config: config}},
	})
}

// Octopus creates each entity and then fails the request that follows. The entity must stay in the state. Otherwise nothing
// removes it from Octopus, and the next apply fails because the name is taken.
func TestAccCreatedEntityStaysInTheStateWhenTheCreateFails(t *testing.T) {
	t.Parallel()
	TestAccPreCheck(t)
	target, err := url.Parse(os.Getenv("OCTOPUS_URL"))
	require.NoError(t, err)
	forward := httputil.NewSingleHostReverseProxy(target)

	name := "gh275-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	tests := map[string]struct {
		resourceType, body, fixtures, method, path string
	}{
		"space": {"octopusdeploy_space", "is_task_queue_stopped = true\n  space_managers_team_members = [\"Users-1\"]", "",
			http.MethodGet, `^/api/spaces/Spaces-\d+$`},
		"space with a running task queue": {"octopusdeploy_space", "is_task_queue_stopped = true\n  space_managers_team_members = [\"Users-1\"]", "",
			http.MethodPut, `^/api/spaces/Spaces-\d+$`},
		"project": {"octopusdeploy_project", "lifecycle_id = data.octopusdeploy_lifecycles.test.lifecycles[0].id\n  project_group_id = octopusdeploy_project_group.test.id",
			fmt.Sprintf(`
data "octopusdeploy_lifecycles" "test" {
  partial_name = "Default Lifecycle"
  take         = 1
}

resource "octopusdeploy_project_group" "test" {
  name = %q
}`, name), http.MethodGet, `/projects/Projects-\d+$`},
		"team":           {"octopusdeploy_team", "", "", http.MethodGet, `/teams/Teams-\d+/scopeduserroles`},
		"Git credential": {"octopusdeploy_git_credential", "username = \"u\"\n  password = \"p\"", "", http.MethodGet, `/git-credentials/GitCredentials-\d+`},
		"SSH Git credential": {"octopusdeploy_ssh_key_git_credential", "private_key = <<-EOT\n" + testSshKeyGitCredentialPrivateKey + "EOT", "",
			http.MethodGet, `/git-credentials/GitCredentials-\d+`},
		"Platform Hub Git credential": {"octopusdeploy_platform_hub_git_credential", "username = \"u\"\n  password = \"p\"", "",
			http.MethodGet, `/api/platformhub/git-credentials/GitCredentials-\d+`},
		"API key": {"octopusdeploy_user_api_key", "user_id = octopusdeploy_user.owner.id\n  purpose = \"test\"",
			fmt.Sprintf("resource \"octopusdeploy_user\" \"owner\" {\n  username = %[1]q\n  display_name = %[1]q\n  is_service = true\n}", name),
			http.MethodGet, `/apikeys/`},
		"feature flag that is on by default": {"octopusdeploy_feature_flag", "project_id = octopusdeploy_project.test.id\n  default_is_enabled = true\n  environments = [{\n    environment_id = octopusdeploy_environment.test.id\n    is_enabled = true\n    phases = []\n  }]",
			projectSettingsConfig(name, "") + fmt.Sprintf("\nresource \"octopusdeploy_environment\" \"test\" {\n  name = %q\n}", name), http.MethodPut, `/feature-flags/`},
		"script module": {"octopusdeploy_script_module", "script {\n    body   = \"echo\"\n    syntax = \"Bash\"\n  }", "",
			http.MethodPut, `/variables/variableset-LibraryVariableSets-\d+$`},
		"parent environment": {"octopusdeploy_parent_environment", "space_id = \"Spaces-1\"\n  automatic_deprovisioning_rule = {\n    days  = 3\n    hours = 0\n  }", "",
			http.MethodGet, `/parentenvironments/`},
		"cloned tenant": {"octopusdeploy_tenant", `cloned_from_tenant_id = octopusdeploy_tenant.source.id`,
			fmt.Sprintf("resource \"octopusdeploy_tenant\" \"source\" {\n  name = \"%s source\"\n}", name), http.MethodPut, `/tenants/Tenants-\d+$`},
		"inactive user": {"octopusdeploy_user", fmt.Sprintf("username = %[1]q\n  display_name = %[1]q\n  password = \"Password01!%[1]s\"\n  is_active = false", name), "",
			http.MethodPut, `^/api/users/Users-\d+$`},
		"service account": {"octopusdeploy_user", fmt.Sprintf("username = %[1]q\n  display_name = %[1]q\n  is_service = true", name), "",
			http.MethodGet, `/oidcidentities`},
		"platform hub account": {"octopusdeploy_platform_hub_gcp_openid_connect_account", "audience = \"a\"", "",
			http.MethodGet, `/api/platformhub/accounts/Accounts-\d+$`},
		"platform hub generic OIDC account": {"octopusdeploy_platform_hub_generic_oidc_account", "audience = \"a\"", "",
			http.MethodGet, `/api/platformhub/accounts/Accounts-\d+$`},
	}

	for description, test := range tests {
		t.Run(description, func(t *testing.T) {
			var failing atomic.Bool
			var failed atomic.Int32
			failing.Store(true)
			path := regexp.MustCompile("(?i)" + test.path)
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if failing.Load() && r.Method == test.method && path.MatchString(r.URL.Path) {
					failed.Add(1)
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusInternalServerError)
					_, _ = w.Write([]byte(`{"ErrorMessage": "injected failure"}`))
					return
				}
				forward.ServeHTTP(w, r)
			}))
			defer proxy.Close()

			address := test.resourceType + ".test"
			nameAttribute := fmt.Sprintf("name = %q", name)
			if test.resourceType == "octopusdeploy_user" || test.resourceType == "octopusdeploy_user_api_key" {
				nameAttribute = ""
			}
			config := fmt.Sprintf("provider \"octopusdeploy\" {\n  address = %q\n}\n%s\nresource %q \"test\" {\n  %s\n  %s\n}\n",
				proxy.URL, test.fixtures, test.resourceType, nameAttribute, test.body)

			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{Config: config, ExpectError: regexp.MustCompile("injected failure")},
					{
						PreConfig: func() {
							require.NotZero(t, failed.Load(), "no request failed, so the test proves nothing")
							failing.Store(false)
						},
						Config: config,
						ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(address, plancheck.ResourceActionReplace),
						}},
					},
					{Config: config, PlanOnly: true},
				},
			})
		})
	}
}

// The provider deletes a project that it could not convert, so the project must not stay in the state either.
func TestAccProjectThatCannotBeConvertedIsRemoved(t *testing.T) {
	t.Parallel()
	name := projectSettingsName()
	runProjectSettingsTest(t,
		resource.TestStep{
			Config: projectSettingsConfig(name, `git_anonymous_persistence_settings {
				url            = "http://127.0.0.1:1/missing.git"
				default_branch = "main"
			}`),
			ExpectError: regexp.MustCompile(`Error converting project to VCS`),
		},
		resource.TestStep{
			// Octopus refuses a second project with the same name, so this also shows that the first one is gone
			Config: projectSettingsConfig(name, ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_project.test", plancheck.ResourceActionCreate),
			}},
			Check: func(s *terraform.State) error {
				_, err := projects.GetByID(octoClient, octoClient.GetSpaceID(), s.RootModule().Resources["octopusdeploy_project.test"].Primary.ID)
				return err
			},
		},
	)
}

func TestUnexpectedAnswersAreReported(t *testing.T) {
	ctx := context.Background()

	t.Run("Git credential", func(t *testing.T) {
		credential := &credentials.Resource{Name: "unknown type"}
		require.ErrorContains(t, setGitCredential(ctx, &gitCredentialResourceModel{}, credential), "does not know")
		require.ErrorContains(t, setGitCredential(ctx, &gitCredentialResourceModel{}, &credentials.Resource{Details: credentials.NewReference("x")}), "cannot manage")
		require.Error(t, setGitCredential(ctx, &gitCredentialResourceModel{}, nil))
	})

	t.Run("subscription", func(t *testing.T) {
		require.Error(t, flattenSubscription(&subscriptions.Subscription{}, &subscriptionModel{}))
	})

	t.Run("deployment freeze", func(t *testing.T) {
		require.True(t, mapToState(ctx, &deploymentFreezeModel{}, &deploymentFreezeDocument{}).HasError())
	})

	t.Run("step template", func(t *testing.T) {
		require.Nil(t, findActionTemplateByName(nil, ""))
	})

	t.Run("project template without a default", func(t *testing.T) {
		flattened := flattenTemplates([]actiontemplates.ActionTemplateParameter{{Name: "x"}})
		require.Len(t, flattened.Elements(), 1)
	})

	t.Run("script module", func(t *testing.T) {
		_, err := schemas.MapFromScriptModuleToState(&schemas.ScriptModuleResourceModel{})
		require.Error(t, err)
	})
}

// Another tag can take the old name of a tag that was renamed in Octopus.
func TestTagIsFoundByItsIDFirst(t *testing.T) {
	renamed, other := &tagsets.Tag{ID: "TagSets-1/Tags-1", Name: "new"}, &tagsets.Tag{ID: "TagSets-1/Tags-2", Name: "old"}
	data := &schemas.TagResourceModel{Name: types.StringValue("old")}
	data.ID = types.StringValue(renamed.ID)

	findByIdOrNameAndSetTag(context.Background(), data, schemas.MapFromStateToTag(data), &tagsets.TagSet{Tags: []*tagsets.Tag{other, renamed}})
	require.Equal(t, renamed.ID, data.ID.ValueString())
	require.Equal(t, "new", data.Name.ValueString())
}
