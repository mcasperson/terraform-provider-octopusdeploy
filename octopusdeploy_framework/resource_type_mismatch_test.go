package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/platformhubaccounts"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const mismatchGUID = "00000000-0000-0000-0000-000000000001"

const mismatchAzureIDs = `
  application_id  = "` + mismatchGUID + `"
  tenant_id       = "` + mismatchGUID + `"
  subscription_id = "` + mismatchGUID + `"`

// frameworkAccountTypes maps each Framework account resource to the type of account it manages.
var frameworkAccountTypes = map[string]string{
	"octopusdeploy_aws_account":                                  "AmazonWebServicesAccount",
	"octopusdeploy_azure_subscription_account":                   "AzureSubscription",
	"octopusdeploy_gcp_openid_connect_account":                   "GoogleCloudOidcAccount",
	"octopusdeploy_generic_oidc_account":                         "GenericOidcAccount",
	"octopusdeploy_username_password_account":                    "UsernamePassword",
	"octopusdeploy_platform_hub_aws_account":                     "AmazonWebServicesAccount",
	"octopusdeploy_platform_hub_aws_openid_connect_account":      "AmazonWebServicesOidcAccount",
	"octopusdeploy_platform_hub_azure_oidc_account":              "AzureOidc",
	"octopusdeploy_platform_hub_azure_service_principal_account": "AzureServicePrincipal",
	"octopusdeploy_platform_hub_azure_subscription_account":      "AzureSubscription",
	"octopusdeploy_platform_hub_gcp_account":                     "GoogleCloudAccount",
	"octopusdeploy_platform_hub_gcp_openid_connect_account":      "GoogleCloudOidcAccount",
	"octopusdeploy_platform_hub_generic_oidc_account":            "GenericOidcAccount",
	"octopusdeploy_platform_hub_username_password_account":       "UsernamePassword",
}

// Every type of account shares one collection. A read that asserted the type without checking it crashed the provider.
// This needs no Octopus, and covers each resource against each type.
func TestEveryAccountResourceReportsAnotherAccountType(t *testing.T) {
	accountType := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/accounts/") {
			_, _ = fmt.Fprintf(w, `{"Id":"Accounts-1","Name":"n","SpaceId":"Spaces-1","AccountType":%q,"AccessKey":"a","SecretKey":{"HasValue":true},
				"RoleArn":"arn","SubscriptionNumber":%q,"ClientId":%q,"TenantId":%q,"Password":{"HasValue":true},"JsonKey":{"HasValue":true},
				"Username":"u","PrivateKeyFile":{"HasValue":true},"Token":{"HasValue":true}}`, accountType, mismatchGUID, mismatchGUID, mismatchGUID)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/feature-toggles") {
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = w.Write([]byte(`{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],
			"Links":{"Self":"/api","Spaces":"/api/spaces{/id}"}}`))
	}))
	defer server.Close()

	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(context.Background()).Errors())

	covered := 0
	for _, newResource := range NewOctopusDeployFrameworkProvider().Resources(context.Background()) {
		for _, accountType = range []string{"AmazonWebServicesAccount", "AmazonWebServicesOidcAccount", "AzureServicePrincipal", "AzureOidc", "AzureSubscription",
			"GoogleCloudAccount", "GoogleCloudOidcAccount", "GenericOidcAccount", "SshKeyPair", "Token", "UsernamePassword", "SomethingNew"} {
			var metadata frameworkresource.MetadataResponse
			newResource().Metadata(context.Background(), frameworkresource.MetadataRequest{ProviderTypeName: "octopusdeploy"}, &metadata)
			typeName := metadata.TypeName
			managed, isAccount := frameworkAccountTypes[typeName]
			if !isAccount {
				// a new account resource has to be added to the list
				require.False(t, strings.HasSuffix(typeName, "_account"), typeName)
				break
			}
			covered++

			_, resp := readMissingResource(t, newResource(), config, "Spaces-1")
			if accountType == managed {
				require.Empty(t, resp.Diagnostics.Errors(), typeName)
				continue
			}
			require.True(t, resp.Diagnostics.HasError(), "%s accepted a %s account", typeName, accountType)
			require.False(t, resp.State.Raw.IsNull(), "%s removed the resource from the state", typeName)
		}
	}
	require.Equal(t, len(frameworkAccountTypes)*12, covered)
}

func mismatchedImport(resourceType, id, message string) resource.TestStep {
	return resource.TestStep{
		Config:        fmt.Sprintf("resource %q \"test\" {\n  name = \"mismatch\"\n%s\n}", resourceType, mismatchArguments[resourceType]),
		ResourceName:  resourceType + ".test",
		ImportState:   true,
		ImportStateId: id,
		ExpectError:   regexp.MustCompile(strings.ReplaceAll(message, " ", `\s+`)),
	}
}

var mismatchArguments = map[string]string{
	"octopusdeploy_aws_account":                                  "access_key = \"a\"\nsecret_key = \"b\"",
	"octopusdeploy_aws_openid_connect_account":                   `role_arn = "arn"`,
	"octopusdeploy_azure_openid_connect":                         mismatchAzureIDs,
	"octopusdeploy_azure_service_principal":                      mismatchAzureIDs + "\npassword = \"a\"",
	"octopusdeploy_azure_subscription_account":                   `subscription_id = "` + mismatchGUID + `"`,
	"octopusdeploy_gcp_account":                                  `json_key = "a"`,
	"octopusdeploy_ssh_key_account":                              "username = \"u\"\nprivate_key_file = \"a\"",
	"octopusdeploy_token_account":                                `token = "a"`,
	"octopusdeploy_username_password_account":                    `username = "u"`,
	"octopusdeploy_dynamic_worker_pool":                          `worker_type = "Ubuntu2204"`,
	"octopusdeploy_platform_hub_aws_account":                     "access_key = \"a\"\nsecret_key = \"b\"",
	"octopusdeploy_platform_hub_aws_openid_connect_account":      `role_arn = "arn"`,
	"octopusdeploy_platform_hub_azure_oidc_account":              mismatchAzureIDs,
	"octopusdeploy_platform_hub_azure_service_principal_account": mismatchAzureIDs + "\npassword = \"a\"",
	"octopusdeploy_platform_hub_azure_subscription_account":      "subscription_id = \"" + mismatchGUID + "\"\ncertificate = \"" + platformHubAzureSubscriptionTestCertificate + "\"",
	"octopusdeploy_platform_hub_username_password_account":       "username = \"u\"\npassword = \"a\"",
	"octopusdeploy_platform_hub_gcp_account":                     `json_key = "a"`,
	"octopusdeploy_platform_hub_gcp_openid_connect_account":      `audience = "a"`,
	"octopusdeploy_platform_hub_generic_oidc_account":            "",
}

// Issue #283: importing the ID of an account or a worker pool of another type crashed the provider.
func TestAccImportRefusesAnotherAccountType(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	token, err := accounts.NewTokenAccount(name+"-token", core.NewSensitiveValue("secret"))
	require.NoError(t, err)
	usernamePassword, err := accounts.NewUsernamePasswordAccount(name + "-username")
	require.NoError(t, err)
	usernamePassword.SetUsername("user")
	ids := make([]string, 0, 2)
	for _, account := range []accounts.IAccount{token, usernamePassword} {
		created, err := accounts.Add(octoClient, account)
		require.NoError(t, err)
		t.Cleanup(func() { _ = accounts.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
		ids = append(ids, created.GetID())
	}

	steps := []resource.TestStep{mismatchedImport("octopusdeploy_token_account", ids[1], ids[1]+" is a UsernamePassword account")}
	for _, resourceType := range []string{"octopusdeploy_aws_account", "octopusdeploy_aws_openid_connect_account", "octopusdeploy_azure_openid_connect",
		"octopusdeploy_azure_service_principal", "octopusdeploy_azure_subscription_account", "octopusdeploy_gcp_account", "octopusdeploy_generic_oidc_account",
		"octopusdeploy_ssh_key_account", "octopusdeploy_username_password_account"} {
		steps = append(steps, mismatchedImport(resourceType, ids[0], ids[0]+" is a Token account"))
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func TestAccImportRefusesAnotherPlatformHubAccountType(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	generic, err := platformhubaccounts.NewPlatformHubGenericOidcAccount(name)
	require.NoError(t, err)
	created, err := platformhubaccounts.Add(octoClient, generic)
	require.NoError(t, err)
	t.Cleanup(func() { _ = platformhubaccounts.Delete(octoClient, created.GetID()) })

	var steps []resource.TestStep
	for resourceType := range mismatchArguments {
		if !strings.HasPrefix(resourceType, "octopusdeploy_platform_hub_") {
			continue
		}
		if frameworkAccountTypes[resourceType] == "GenericOidcAccount" {
			// The resource that manages the fixture type accepts the import, so it is
			// covered against an account of another type below.
			continue
		}
		steps = append(steps, mismatchedImport(resourceType, created.GetID(), created.GetID()+" is a GenericOidcAccount account"))
	}

	// The Generic OIDC fixture belongs to the generic OIDC resource, so that resource is
	// refused against a UsernamePassword account instead.
	usernamePassword, err := platformhubaccounts.NewPlatformHubUsernamePasswordAccount(name+"-upw", "user", core.NewSensitiveValue("password"))
	require.NoError(t, err)
	other, err := platformhubaccounts.Add(octoClient, usernamePassword)
	require.NoError(t, err)
	t.Cleanup(func() { _ = platformhubaccounts.Delete(octoClient, other.GetID()) })
	steps = append(steps, mismatchedImport("octopusdeploy_platform_hub_generic_oidc_account", other.GetID(), other.GetID()+" is a UsernamePassword account"))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// Most servers offer no dynamic workers, so the unit test in octopusdeploy covers the other direction.
func TestAccDynamicWorkerPoolImportRefusesAStaticPool(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	static := fmt.Sprintf("resource \"octopusdeploy_static_worker_pool\" \"static\" {\n  name = %q\n}\n", name)
	step := mismatchedImport("octopusdeploy_dynamic_worker_pool", "", "is a StaticWorkerPool")
	step.Config = static + step.Config
	step.ImportStateIdFunc = func(s *terraform.State) (string, error) {
		return s.RootModule().Resources["octopusdeploy_static_worker_pool.static"].Primary.ID, nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    []resource.TestStep{{Config: static}, step, {Config: static}},
	})
}

// The space_id of an SSH key account was not sent, so the account was created in the provider's space.
func TestAccSSHKeyAccountInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(description string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_ssh_key_account" "test" {
  space_id         = %q
  name             = %q
  description      = %q
  username         = "user"
  private_key_file = "a2V5"
}`, space.ID, name, description)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoAccountNamed(space, name),
		Steps: []resource.TestStep{
			{
				Config: config("first"),
				Check: func(s *terraform.State) error {
					_, err := accounts.GetByID(space.Client, space.ID, s.RootModule().Resources["octopusdeploy_ssh_key_account.test"].Primary.ID)
					return err
				},
			},
			{
				Config: config("second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("octopusdeploy_ssh_key_account.test", plancheck.ResourceActionUpdate),
				}},
			},
		},
	})
}

// A token that Octopus refused was kept in the state, so the next plan was empty and the token was never written.
func TestAccTokenAccountRefusedUpdateIsPlannedAgain(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(token, extra string) string {
		return fmt.Sprintf("resource \"octopusdeploy_token_account\" \"test\" {\n  name = %q\n  token = %q\n%s\n}", name, token, extra)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoAccountNamed(&TestSpace{Client: octoClient, ID: octoClient.GetSpaceID()}, name),
		Steps: []resource.TestStep{
			{Config: config("first", "")},
			{
				// The plan cannot know that the tenant does not exist, so only Octopus refuses this update.
				Config:      config("second", `tenants = ["Tenants-999999"]`),
				ExpectError: regexp.MustCompile(`were\s+not\s+found`),
			},
			{
				Config: config("second", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("octopusdeploy_token_account.test", plancheck.ResourceActionUpdate),
				}},
			},
		},
	})
}

// Leaving out execution_subject_keys, audience or custom_claims, or writing them empty, ended the apply in "Provider
// produced inconsistent result after apply".
func TestAccGenericOidcAccountOptionalValues(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	const resourceName = "octopusdeploy_generic_oidc_account.test"
	config := func(extra string) string {
		return fmt.Sprintf("resource \"octopusdeploy_generic_oidc_account\" \"test\" {\n  name = %q\n%s\n}", name, extra)
	}
	const empty = "audience = \"\"\nexecution_subject_keys = []\ncustom_claims = {}"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoAccountNamed(&TestSpace{Client: octoClient, ID: octoClient.GetSpaceID()}, name),
		Steps: []resource.TestStep{
			{Config: config("")},
			{ResourceName: resourceName, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"environments", "tenants", "tenant_tags"}},
			{Config: config(empty)},
			{Config: config("audience = \"a\"\nexecution_subject_keys = [\"space\"]\ncustom_claims = { k = \"v\" }"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "audience", "a"),
					resource.TestCheckResourceAttr(resourceName, "execution_subject_keys.0", "space"),
					resource.TestCheckResourceAttr(resourceName, "custom_claims.k", "v"),
				)},
			{Config: config(empty)},
			{Config: config("")},
		},
	})
}

// The client answers a nil account for a blank name, which crashed the provider.
func TestAccAccountRefusesABlankName(t *testing.T) {
	t.Parallel()
	var steps []resource.TestStep
	for _, resourceType := range []string{"octopusdeploy_username_password_account", "octopusdeploy_generic_oidc_account", "octopusdeploy_azure_subscription_account",
		"octopusdeploy_gcp_account", "octopusdeploy_token_account", "octopusdeploy_ssh_key_account", "octopusdeploy_azure_openid_connect", "octopusdeploy_azure_service_principal"} {
		steps = append(steps, resource.TestStep{
			Config:      fmt.Sprintf("resource %q \"test\" {\n  name = \" \"\n%s\n}", resourceType, mismatchArguments[resourceType]),
			ExpectError: regexp.MustCompile(`name\s+is\s+nil\s+or\s+empty|"name"\s+to\s+not\s+be\s+an\s+empty|must not be blank`),
		})
	}
	steps = append(steps, resource.TestStep{Config: "# an invalid configuration must not be the last one"})

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}
