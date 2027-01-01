package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/credentials"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/platformhubgitcredential"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func platformHubGitCredentialAddress(name string) string {
	return "octopusdeploy_platform_hub_git_credential." + name
}

func platformHubGitCredentialConfig(name string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_git_credential" "%s" {
  %s
}
`, name, strings.Join(attributes, "\n  "))
}

func platformHubGitCredentialAction(name string, action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		plancheck.ExpectResourceAction(platformHubGitCredentialAddress(name), action),
	}}
}

func platformHubGitCredentialTestName() string {
	return acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
}

func savePlatformHubGitCredentialID(name string, id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(platformHubGitCredentialAddress(name), "id", func(value string) error {
		*id = value
		return nil
	})
}

// Octopus trims the name and the description, stores at most 200 and 10240 characters, refuses a blank username, and
// discards the allow list of a disabled restriction. Each of these ended in an inconsistent result, a database error,
// a refusal at apply rather than at plan, or a configuration that could never converge.
func TestAccPlatformHubGitCredentialRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	base := []string{`username = "git_user"`, `password = "secret"`}
	attribute := func(extra ...string) []string {
		return append(append([]string{}, base...), extra...)
	}
	restrictions := func(enabled string, repositories string) string {
		return fmt.Sprintf("repository_restrictions = { enabled = %s, allowed_repositories = [%s] }", enabled, repositories)
	}
	for name, test := range map[string]struct {
		attributes []string
		message    string
	}{
		"padded name":        {attribute(fmt.Sprintf(`name = "  %s  "`, "test")), `white\s+space`},
		"blank name":         {attribute(`name = "   "`), `must not be\s+blank`},
		"long name":          {attribute(fmt.Sprintf(`name = %q`, strings.Repeat("n", 201))), `200 characters`},
		"padded description": {append(attribute(`name = "test"`), `description = "  d  "`), `white\s+space`},
		"long description":   {append(attribute(`name = "test"`), fmt.Sprintf(`description = %q`, strings.Repeat("d", 10241))), `10240 characters`},
		"blank username":     {[]string{`name = "test"`, `username = "   "`, `password = "secret"`}, `must not be\s+blank`},
		"empty password":     {[]string{`name = "test"`, `username = "git_user"`, `password = ""`}, `at least 1`},
		"enabled and empty":  {append(attribute(`name = "test"`), restrictions("true", "")), `Url allow list cannot be\s+empty`},
		"disabled and list":  {append(attribute(`name = "test"`), restrictions("false", `"https://github.com/example-org/repo.git"`)), `never\s+converge`},
		"padded repository":  {append(attribute(`name = "test"`), restrictions("true", `" https://github.com/example-org/repo.git "`)), `white\s+space`},
		"mid wildcard":       {append(attribute(`name = "test"`), restrictions("true", `"https://github*/example-org/repo.git"`)), `wildcard`},
		"blank repository":   {append(attribute(`name = "test"`), restrictions("true", `""`)), `must not be\s+blank`},
		"invalid repository": {append(attribute(`name = "test"`), restrictions("true", `"notaurl"`)), `valid Git remote\s+URL`},
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{PlanOnly: true, Config: platformHubGitCredentialConfig("test", test.attributes...), ExpectError: regexp.MustCompile(test.message)},
				},
			})
		})
	}
}

// The scp form and a trailing wildcard are the entry shapes Octopus accepts, and the credential converges through an
// update and an import.
func TestAccPlatformHubGitCredentialAcceptsTheRepositoryForms(t *testing.T) {
	t.Parallel()
	name := platformHubGitCredentialTestName()
	address := platformHubGitCredentialAddress(name)
	config := func(repositories string) string {
		return platformHubGitCredentialConfig(name,
			fmt.Sprintf("name = %q", name),
			`username = "git_user"`,
			`password = "secret"`,
			fmt.Sprintf(`repository_restrictions = { enabled = true, allowed_repositories = [%s] }`, repositories),
		)
	}
	scpAndWildcard := config(`"git@github.com:example-org/repo1.git", "https://github.com/example-org/*"`)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testPlatformHubGitCredentialCheckDestroy,
		Steps: []resource.TestStep{
			{
				Config: scpAndWildcard,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(address, "id"),
					resource.TestCheckResourceAttr(address, "repository_restrictions.allowed_repositories.#", "2"),
				),
			},
			{Config: scpAndWildcard, ConfigPlanChecks: platformHubGitCredentialAction(name, plancheck.ResourceActionNoop)},
			{
				Config:           config(`"https://github.com/example-org/repo1.git"`),
				ConfigPlanChecks: platformHubGitCredentialAction(name, plancheck.ResourceActionUpdate),
				Check:            resource.TestCheckResourceAttr(address, "repository_restrictions.allowed_repositories.#", "1"),
			},
			// The password is never answered by Octopus, so an import reads the credential without it.
			{
				ResourceName:            address,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

// Octopus stores the username exactly as it is written and never answers the password, so a padded username and a
// whitespace-only password round-trip and the configuration converges, unlike the name and the description, which
// Octopus trims.
func TestAccPlatformHubGitCredentialPaddedUsernameConverges(t *testing.T) {
	t.Parallel()
	name := platformHubGitCredentialTestName()
	address := platformHubGitCredentialAddress(name)
	config := platformHubGitCredentialConfig(name,
		fmt.Sprintf("name = %q", name),
		`username = "  padded-user  "`,
		`password = "   "`,
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testPlatformHubGitCredentialCheckDestroy,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "username", "  padded-user  "),
					resource.TestCheckResourceAttr(address, "password", "   "),
				),
			},
			{Config: config, ConfigPlanChecks: platformHubGitCredentialAction(name, plancheck.ResourceActionNoop)},
		},
	})
}

// A credential deleted in Octopus after the plan was made failed the destroy, because the delete answered a 404.
func TestAccPlatformHubGitCredentialDeletedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	name := platformHubGitCredentialTestName()
	id := ""
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: platformHubGitCredentialConfig(name,
					fmt.Sprintf("name = %q", name), `username = "git_user"`, `password = "secret"`),
				Check: savePlatformHubGitCredentialID(name, &id),
			},
			{
				Config: fmt.Sprintf("# %s is gone from the configuration\n", name),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					betweenPlanAndApply(func() error {
						return platformhubgitcredential.Delete(octoClient, id)
					}),
				}},
			},
		},
	})
}

// A rename and a restriction change made in Octopus are shown by the next plan and written back by the apply.
func TestAccPlatformHubGitCredentialChangedOutsideTerraform(t *testing.T) {
	t.Parallel()
	name := platformHubGitCredentialTestName()
	id := ""
	config := platformHubGitCredentialConfig(name,
		fmt.Sprintf("name = %q", name),
		`description = "managed"`,
		`username = "git_user"`,
		`password = "secret"`,
		`repository_restrictions = { enabled = true, allowed_repositories = ["https://github.com/example-org/repo1.git"] }`,
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testPlatformHubGitCredentialCheckDestroy,
		Steps: []resource.TestStep{
			{Config: config, Check: savePlatformHubGitCredentialID(name, &id)},
			{
				PreConfig: func() {
					credential, err := platformhubgitcredential.GetByID(octoClient, id)
					require.NoError(t, err)
					credential.Name = name + "-renamed"
					credential.RepositoryRestrictions = &credentials.RepositoryRestrictions{
						Enabled:             true,
						AllowedRepositories: []string{"https://github.com/example-org/other.git"},
					}
					// The modify endpoint refuses a credential without a password action.
					credential.Details = credentials.NewUsernamePassword("git_user", core.NewSensitiveValue("out-of-band-secret"))
					_, err = platformhubgitcredential.Update(octoClient, credential)
					require.NoError(t, err)
				},
				Config:           config,
				ConfigPlanChecks: platformHubGitCredentialAction(name, plancheck.ResourceActionUpdate),
				Check: func(*terraform.State) error {
					credential, err := platformhubgitcredential.GetByID(octoClient, id)
					if err != nil {
						return err
					}
					if credential.Name != name {
						return fmt.Errorf("Octopus kept the out-of-band name %v", credential.Name)
					}
					return nil
				},
			},
			{Config: config, ConfigPlanChecks: platformHubGitCredentialAction(name, plancheck.ResourceActionNoop)},
		},
	})
}

// The v1 endpoint refuses any SSH key credential in the same collection with a message that does not name the
// resource that manages one, and a read of a credential Octopus no longer holds must drop it from the state rather
// than fail.
func TestPlatformHubGitCredentialReadReportsWhatOctopusAnswers(t *testing.T) {
	const sshKeyRefusal = "This API does not support SSH key credentials. Use the v2 endpoint to retrieve credentials that include SSH keys."
	for name, test := range map[string]struct {
		status  int
		body    string
		gone    bool
		message string
	}{
		"ssh key credential": {
			status:  http.StatusBadRequest,
			body:    fmt.Sprintf(`{"ErrorMessage":"There was a problem with your request.","Errors":[%q],"Details":{}}`, sshKeyRefusal),
			message: "octopusdeploy_platform_hub_ssh_key_git_credential",
		},
		"deleted credential": {status: http.StatusNotFound, body: `{"ErrorMessage":"Resource is not found"}`, gone: true},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.Contains(r.URL.Path, "git-credentials") {
					w.WriteHeader(test.status)
					_, _ = w.Write([]byte(test.body))
					return
				}
				_, _ = w.Write([]byte(gitCredentialServerSetup))
			}))
			defer server.Close()

			subject := platformHubGitCredentialSubject(t, server)
			refreshed := frameworkresource.ReadResponse{State: platformHubGitCredentialState()}
			subject.Read(context.Background(), frameworkresource.ReadRequest{State: platformHubGitCredentialState()}, &refreshed)

			if test.gone {
				require.True(t, refreshed.State.Raw.IsNull())
				require.Empty(t, refreshed.Diagnostics.Errors())
				return
			}
			require.True(t, refreshed.Diagnostics.HasError())
			require.Contains(t, refreshed.Diagnostics.Errors()[0].Detail(), test.message)
		})
	}
}

// A delete of a credential Octopus no longer holds failed the destroy, because the delete answered a 404.
func TestPlatformHubGitCredentialDeleteToleratesAMissingCredential(t *testing.T) {
	for name, test := range map[string]struct {
		status   int
		tolerate bool
	}{
		"delete answers 404": {status: http.StatusNotFound, tolerate: true},
		"delete answers 200": {status: http.StatusOK, tolerate: true},
		"delete answers 500": {status: http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.Contains(r.URL.Path, "git-credentials") {
					w.WriteHeader(test.status)
					_, _ = w.Write([]byte(`{"ErrorMessage":"boom"}`))
					return
				}
				_, _ = w.Write([]byte(gitCredentialServerSetup))
			}))
			defer server.Close()

			subject := platformHubGitCredentialSubject(t, server)
			deleted := frameworkresource.DeleteResponse{State: platformHubGitCredentialState()}
			subject.Delete(context.Background(), frameworkresource.DeleteRequest{State: platformHubGitCredentialState()}, &deleted)

			if test.tolerate {
				require.Empty(t, deleted.Diagnostics.Errors())
			} else {
				require.True(t, deleted.Diagnostics.HasError())
			}
		})
	}
}

// The v1 endpoint refuses an SSH key credential in the same collection, and the read names the resource that manages
// one instead of passing Octopus's message through.
func TestAccPlatformHubGitCredentialImportRefusesSshKeyCredential(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	sshKeyLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	sshKeyName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy: resource.ComposeTestCheckFunc(
			testPlatformHubGitCredentialCheckDestroy,
			testAccPlatformHubSshKeyGitCredentialCheckDestroy,
		),
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPlatformHubGitCredentialBasic(localName, localName, "import probe") + "\n" +
					testAccPlatformHubSshKeyGitCredentialConfig(sshKeyLocalName, sshKeyName, "", "git", "", testSshKeyGitCredentialPrivateKey),
			},
			{
				ResourceName: platformHubGitCredentialAddress(localName),
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return s.RootModule().Resources["octopusdeploy_platform_hub_ssh_key_git_credential."+sshKeyLocalName].Primary.ID, nil
				},
				ExpectError: regexp.MustCompile(`octopusdeploy_platform_hub_ssh_key_git_credential`),
			},
		},
	})
}

func platformHubGitCredentialSubject(t *testing.T, server *httptest.Server) *platformHubGitCredentialResource {
	t.Helper()
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
	require.Empty(t, config.SetOctopus(context.Background()).Errors())
	return &platformHubGitCredentialResource{Config: config}
}

// platformHubGitCredentialState names GitCredentials-1, the state a refresh or a destroy starts from.
func platformHubGitCredentialState() tfsdk.State {
	schema := schemas.PlatformHubGitCredentialSchema{}.GetResourceSchema()
	objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for attribute, attributeType := range objectType.AttributeTypes {
		values[attribute] = tftypes.NewValue(attributeType, nil)
	}
	values["id"] = tftypes.NewValue(tftypes.String, "GitCredentials-1")
	values["name"] = tftypes.NewValue(tftypes.String, "credential")
	return tfsdk.State{Schema: schema, Raw: tftypes.NewValue(objectType, values)}
}
