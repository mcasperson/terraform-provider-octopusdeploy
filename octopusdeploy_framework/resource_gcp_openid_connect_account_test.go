package octopusdeploy_framework

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func TestAccGcpOpenIDConnectAccountBasic(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourcePrefix := "octopusdeploy_gcp_openid_connect_account." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccGcpOpenIDConnectAccountConfig(name, name, "octopus-deploy-audience"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGcpOpenIDConnectAccountExists(resourcePrefix),
					resource.TestCheckResourceAttr(resourcePrefix, "name", name),
					resource.TestCheckResourceAttr(resourcePrefix, "audience", "octopus-deploy-audience"),
					resource.TestCheckResourceAttr(resourcePrefix, "token_lifetime_seconds", "1800"),
					resource.TestCheckResourceAttr(resourcePrefix, "tenanted_deployment_participation", "Untenanted"),
					resource.TestCheckResourceAttr(resourcePrefix, "execution_subject_keys.#", "2"),
					resource.TestCheckResourceAttr(resourcePrefix, "execution_subject_keys.0", "project"),
					resource.TestCheckResourceAttr(resourcePrefix, "health_subject_keys.#", "1"),
					resource.TestCheckResourceAttr(resourcePrefix, "account_test_subject_keys.#", "1"),
					resource.TestCheckResourceAttr(resourcePrefix, "custom_claims.team", "site-reliability"),
					resource.TestCheckResourceAttrSet(resourcePrefix, "id"),
					resource.TestCheckResourceAttrSet(resourcePrefix, "space_id"),
					resource.TestCheckResourceAttrSet(resourcePrefix, "slug"),
				),
			},
			{
				ResourceName:      resourcePrefix,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// Octopus modifies these accounts in place, so an update leaves the identifier
// and the slug alone. Only environments is cleared when the configuration drops
// it, because an account without environments is open rather than closed; the
// tenants, the tags and the mode the configuration leaves out are kept
// (see TestAccGcpOpenIDConnectAccountUpdateKeepsUnnamedScope).
//
// The environment is kept in both configurations because Octopus refuses to
// delete an environment an account still references; only the account's
// reference to it is dropped.
func TestAccGcpOpenIDConnectAccountUpdate(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourcePrefix := "octopusdeploy_gcp_openid_connect_account." + name

	var accountID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccGcpOpenIDConnectAccountWithEnvironmentConfig(name, testAccGcpOpenIDConnectAccountReferringToEnvironmentConfig(name)),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGcpOpenIDConnectAccountExists(resourcePrefix),
					resource.TestCheckResourceAttr(resourcePrefix, "audience", "first-audience"),
					resource.TestCheckResourceAttr(resourcePrefix, "token_lifetime_seconds", "7200"),
					resource.TestCheckResourceAttr(resourcePrefix, "custom_claims.%", "1"),
					resource.TestCheckResourceAttr(resourcePrefix, "custom_claims.team", "platform"),
					resource.TestCheckResourceAttr(resourcePrefix, "execution_subject_keys.#", "1"),
					resource.TestCheckResourceAttr(resourcePrefix, "environments.#", "1"),
					testAccCheckTerraformResourceID(resourcePrefix, &accountID),
				),
			},
			{
				Config: testAccGcpOpenIDConnectAccountWithEnvironmentConfig(name, testAccGcpOpenIDConnectAccountConfig(name, name, "second-audience")),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGcpOpenIDConnectAccountExists(resourcePrefix),
					resource.TestCheckResourceAttr(resourcePrefix, "audience", "second-audience"),
					resource.TestCheckResourceAttr(resourcePrefix, "token_lifetime_seconds", "1800"),
					resource.TestCheckResourceAttr(resourcePrefix, "custom_claims.team", "site-reliability"),
					resource.TestCheckResourceAttr(resourcePrefix, "execution_subject_keys.#", "2"),
					resource.TestCheckResourceAttr(resourcePrefix, "environments.#", "0"),
					testAccCheckGcpOpenIDConnectAccountEnvironmentsCleared(&accountID),
				),
			},
		},
	})
}

// The account is space scoped and Octopus has no endpoint to move one between
// spaces, so naming another space replaces it: the account the first
// configuration created is deleted from the space it was made in and another is
// created in the space the second configuration names. Both spaces stay declared
// so that the deletion can be read back from the space that held the account.
func TestAccGcpOpenIDConnectAccountReplacementOnSpaceChange(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourcePrefix := "octopusdeploy_gcp_openid_connect_account." + name
	firstSpace := "octopusdeploy_space." + name + "_first"
	secondSpace := "octopusdeploy_space." + name + "_second"

	var accountID string
	var firstSpaceID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccGcpOpenIDConnectAccountBetweenSpacesConfig(name, name, true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGcpOpenIDConnectAccountExists(resourcePrefix),
					resource.TestCheckResourceAttrPair(resourcePrefix, "space_id", firstSpace, "id"),
					testAccCheckTerraformResourceID(resourcePrefix, &accountID),
					testAccCheckTerraformResourceID(firstSpace, &firstSpaceID),
				),
			},
			{
				Config: testAccGcpOpenIDConnectAccountBetweenSpacesConfig(name, name, false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGcpOpenIDConnectAccountExists(resourcePrefix),
					resource.TestCheckResourceAttrPair(resourcePrefix, "space_id", secondSpace, "id"),
					testAccCheckGcpOpenIDConnectAccountAbsent(&firstSpaceID, &accountID),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources[resourcePrefix]
						if !ok {
							return fmt.Errorf("not found: %s", resourcePrefix)
						}

						if rs.Primary.ID == accountID {
							return fmt.Errorf("the account in the other space should be a new one, still found %s", accountID)
						}

						return nil
					},
				),
			},
		},
	})
}

// Octopus refuses an account without an audience, a token lifetime outside the
// range it accepts and more custom claims than it counts, so those are reported
// before anything is sent. The claims it rejects with a server error rather than
// a validation message are refused here as well.
func TestAccGcpOpenIDConnectAccountValidatesConfiguration(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccGcpOpenIDConnectAccountConfig(name, name, ""),
				ExpectError: regexp.MustCompile(`(?i)must not be blank`),
			},
			{
				Config:      testAccGcpOpenIDConnectAccountConfig(name, "  ", "audience"),
				ExpectError: regexp.MustCompile(`(?i)must not be blank`),
			},
			{
				Config:      testAccGcpOpenIDConnectAccountTokenLifetimeConfig(name, 100),
				ExpectError: regexp.MustCompile(`(?i)between\s+600\s+and\s+43200`),
			},
			{
				Config:      testAccGcpOpenIDConnectAccountTokenLifetimeConfig(name, 43201),
				ExpectError: regexp.MustCompile(`(?i)between\s+600\s+and\s+43200`),
			},
			{
				Config:      testAccGcpOpenIDConnectAccountCustomClaimConfig(name, "sub"),
				ExpectError: regexp.MustCompile(`(?i)reserved\s+claim\s+name`),
			},
			{
				Config:      testAccGcpOpenIDConnectAccountCustomClaimConfig(name, "https://octopus.com/claims/team"),
				ExpectError: regexp.MustCompile(`(?i)namespace`),
			},
			{
				Config:      testAccGcpOpenIDConnectAccountManyCustomClaimsConfig(name, schemas.MaximumGcpOpenIDConnectAccountCustomClaims+1),
				ExpectError: regexp.MustCompile(`(?i)must\s+contain\s+at\s+most\s+10\s+elements`),
			},
		},
	})
}

func TestResolveGcpOpenIDConnectAccountSpaceID(t *testing.T) {
	client := newclient.NewClientS(&newclient.HttpSession{}, "Spaces-7")

	require.Equal(t, "Spaces-7", resolveGcpOpenIDConnectAccountSpaceID(client, types.StringNull()))
	require.Equal(t, "Spaces-7", resolveGcpOpenIDConnectAccountSpaceID(client, types.StringValue("")))
	require.Equal(t, "Spaces-9", resolveGcpOpenIDConnectAccountSpaceID(client, types.StringValue("Spaces-9")))
}

func TestGcpOpenIDConnectAccountPaths(t *testing.T) {
	require.Equal(t, "/api/Spaces-1/accounts", gcpOpenIDConnectAccountsPath("Spaces-1"))
	require.Equal(t, "/api/Spaces-1/accounts/Accounts-24", gcpOpenIDConnectAccountPath("Spaces-1", "Accounts-24"))
}

func TestGcpOpenIDConnectAccountTokenLifetimeSeconds(t *testing.T) {
	seconds, err := gcpOpenIDConnectAccountTokenLifetimeSeconds("7200")
	require.NoError(t, err)
	require.Equal(t, int64(7200), seconds)

	// Octopus applies its own default when nothing is stored, which is the
	// default the schema applies as well.
	seconds, err = gcpOpenIDConnectAccountTokenLifetimeSeconds("")
	require.NoError(t, err)
	require.Equal(t, schemas.DefaultGcpOpenIDConnectAccountTokenLifetimeSeconds, seconds)

	_, err = gcpOpenIDConnectAccountTokenLifetimeSeconds("an hour")
	require.Error(t, err)
}

func TestFlattenGcpOpenIDConnectAccount(t *testing.T) {
	account := &gcpOpenIDConnectAccount{
		ID:                              "Accounts-24",
		Name:                            "gcp workload identity",
		Description:                     "reaches the data lake",
		SpaceID:                         "Spaces-1",
		Slug:                            "gcp-workload-identity",
		TenantedDeploymentParticipation: "TenantedOrUntenanted",
		EnvironmentIDs:                  []string{"Environments-1"},
		TenantIDs:                       []string{"Tenants-1"},
		TenantTags:                      []string{"tagset/tag"},
		AccountType:                     schemas.GcpOpenIDConnectAccountType,
		Audience:                        "octopus-deploy",
		ExecutionSubjectKeys:            []string{"project"},
		HealthSubjectKeys:               []string{"space"},
		AccountTestSubjectKeys:          []string{},
		CustomClaims:                    map[string]string{"team": "sre"},
		TokenLifetimeSeconds:            "1800",
	}

	var model schemas.GcpOpenIDConnectAccountResourceModel
	diags := flattenGcpOpenIDConnectAccount(account, &model)
	require.False(t, diags.HasError())

	require.Equal(t, "Accounts-24", model.ID.ValueString())
	require.Equal(t, "Spaces-1", model.SpaceID.ValueString())
	require.Equal(t, "gcp workload identity", model.Name.ValueString())
	require.Equal(t, "octopus-deploy", model.Audience.ValueString())
	require.Equal(t, int64(1800), model.TokenLifetimeSeconds.ValueInt64())
	require.Equal(t, "TenantedOrUntenanted", model.TenantedDeploymentParticipation.ValueString())
	require.Len(t, model.CustomClaims.Elements(), 1)

	// An account with no custom claims reads back as the empty map the schema
	// defaults to rather than as a null the configuration never gave.
	account.CustomClaims = nil
	account.TokenLifetimeSeconds = ""
	model = schemas.GcpOpenIDConnectAccountResourceModel{}
	require.False(t, flattenGcpOpenIDConnectAccount(account, &model).HasError())
	require.False(t, model.CustomClaims.IsNull())
	require.Equal(t, schemas.DefaultGcpOpenIDConnectAccountTokenLifetimeSeconds, model.TokenLifetimeSeconds.ValueInt64())
}

func TestFlattenGcpOpenIDConnectAccountRejectsUnparsableTokenLifetime(t *testing.T) {
	account := &gcpOpenIDConnectAccount{ID: "Accounts-24", AccountType: schemas.GcpOpenIDConnectAccountType, TokenLifetimeSeconds: "not-a-number"}

	var model schemas.GcpOpenIDConnectAccountResourceModel
	require.True(t, flattenGcpOpenIDConnectAccount(account, &model).HasError())

	value, diags := flattenGcpOpenIDConnectAccountForDataSource(account)
	require.True(t, diags.HasError())
	require.True(t, value.(types.Object).IsNull())
}

func TestFlattenGcpOpenIDConnectAccountForDataSource(t *testing.T) {
	account := &gcpOpenIDConnectAccount{
		ID:                   "Accounts-24",
		Name:                 "gcp workload identity",
		SpaceID:              "Spaces-1",
		Slug:                 "gcp-workload-identity",
		AccountType:          schemas.GcpOpenIDConnectAccountType,
		Audience:             "octopus-deploy",
		ExecutionSubjectKeys: []string{"project"},
		CustomClaims:         map[string]string{"team": "sre"},
		TokenLifetimeSeconds: "3600",
	}

	value, diags := flattenGcpOpenIDConnectAccountForDataSource(account)
	require.False(t, diags.HasError())

	object, ok := value.(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("Accounts-24"), object.Attributes()["id"])
	require.Equal(t, types.StringValue("octopus-deploy"), object.Attributes()["audience"])
	require.Equal(t, types.Int64Value(3600), object.Attributes()["token_lifetime_seconds"])
	require.Len(t, object.Attributes()["custom_claims"].(types.Map).Elements(), 1)
	require.False(t, object.Attributes()["tenants"].(types.List).IsNull())
}

func TestFilterGcpOpenIDConnectAccounts(t *testing.T) {
	accounts := []*gcpOpenIDConnectAccount{
		{ID: "Accounts-1", Name: "gcp data lake"},
		{ID: "Accounts-2", Name: "GCP Data Lake Archive"},
		{ID: "Accounts-3", Name: "gcp staging"},
	}

	require.Len(t, filterGcpOpenIDConnectAccounts(accounts, nil, "", ""), 3)

	// The name filter matches the whole name exactly as Octopus stores it, which
	// is what distinguishes it from the partial name and from the endpoint's own
	// name filter, which ignores case.
	exact := filterGcpOpenIDConnectAccounts(accounts, nil, "gcp data lake", "")
	require.Len(t, exact, 1)
	require.Equal(t, "Accounts-1", exact[0].ID)

	require.Empty(t, filterGcpOpenIDConnectAccounts(accounts, nil, "GCP DATA LAKE", ""))

	partial := filterGcpOpenIDConnectAccounts(accounts, nil, "", "GCP DATA")
	require.Len(t, partial, 2)

	byID := filterGcpOpenIDConnectAccounts(accounts, []string{"Accounts-3"}, "", "")
	require.Len(t, byID, 1)
	require.Equal(t, "gcp staging", byID[0].Name)

	require.Empty(t, filterGcpOpenIDConnectAccounts(accounts, []string{"Accounts-9"}, "", ""))
	require.Empty(t, filterGcpOpenIDConnectAccounts(accounts, nil, "missing", ""))
}

func TestPageGcpOpenIDConnectAccounts(t *testing.T) {
	accounts := []*gcpOpenIDConnectAccount{
		{ID: "Accounts-1"},
		{ID: "Accounts-2"},
		{ID: "Accounts-3"},
	}

	require.Len(t, pageGcpOpenIDConnectAccounts(accounts, 0, 0), 3)
	require.Len(t, pageGcpOpenIDConnectAccounts(accounts, 1, 0), 2)
	require.Len(t, pageGcpOpenIDConnectAccounts(accounts, 0, 2), 2)
	require.Len(t, pageGcpOpenIDConnectAccounts(accounts, 2, 2), 1)
	require.Empty(t, pageGcpOpenIDConnectAccounts(accounts, 5, 2))
}

func TestExpandGcpOpenIDConnectAccount(t *testing.T) {
	model := schemas.GcpOpenIDConnectAccountResourceModel{
		Audience:             types.StringValue("octopus-deploy"),
		Description:          types.StringValue(""),
		TokenLifetimeSeconds: types.Int64Value(1800),
		CustomClaims:         types.MapValueMust(types.StringType, map[string]attr.Value{"team": types.StringValue("sre")}),
		Environments:         types.ListValueMust(types.StringType, []attr.Value{types.StringValue("Environments-1")}),
	}
	model.ID = types.StringValue("Accounts-24")
	model.Name = types.StringValue("gcp workload identity")

	request := expandGcpOpenIDConnectAccount(model)

	require.Equal(t, schemas.GcpOpenIDConnectAccountType, request.AccountType)
	require.Equal(t, "Accounts-24", request.ID)
	require.Equal(t, "octopus-deploy", request.Audience)
	// Octopus stores and reports the lifetime as a string, so it is sent as one.
	require.Equal(t, "1800", request.TokenLifetimeSeconds)
	require.Equal(t, map[string]string{"team": "sre"}, request.CustomClaims)
	require.Equal(t, []string{"Environments-1"}, request.EnvironmentIDs)

	// A plan that has no identifier yet - a creation - sends none, so the
	// identifier of another document cannot be carried into it.
	request = expandGcpOpenIDConnectAccount(schemas.GcpOpenIDConnectAccountResourceModel{
		Audience:             types.StringValue("octopus-deploy"),
		TokenLifetimeSeconds: types.Int64Value(3600),
	})
	require.Empty(t, request.ID)
}

func testAccCheckGcpOpenIDConnectAccountExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		// The account is read from the space the resource recorded rather than
		// from the space the tests run in, because the resource may be in another
		// space.
		spaceID := rs.Primary.Attributes["space_id"]
		if spaceID == "" {
			spaceID = octoClient.GetSpaceID()
		}

		account, err := getGcpOpenIDConnectAccount(octoClient, spaceID, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving GCP OpenID Connect account: %s", err)
		}

		if account.AccountType != schemas.GcpOpenIDConnectAccountType {
			return fmt.Errorf("the account '%s' is an %s", account.ID, account.AccountType)
		}

		return nil
	}
}

// testAccCheckGcpOpenIDConnectAccountAbsent confirms that an account has been
// deleted from a space, which is how a replacement is told from an update.
func testAccCheckGcpOpenIDConnectAccountAbsent(spaceID *string, accountID *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if *accountID == "" || *spaceID == "" {
			return fmt.Errorf("the space and the account to look for must both be known")
		}

		_, err := getGcpOpenIDConnectAccount(octoClient, *spaceID, *accountID)
		if err == nil {
			return fmt.Errorf("the GCP OpenID Connect account '%s' in space '%s' should have been deleted", *accountID, *spaceID)
		}

		if apiError, ok := err.(*core.APIError); !ok || apiError.StatusCode != http.StatusNotFound {
			return fmt.Errorf("error retrieving GCP OpenID Connect account: %s", err)
		}

		return nil
	}
}

func testAccCheckTerraformResourceID(name string, destination *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		*destination = rs.Primary.ID
		if *destination == "" {
			return fmt.Errorf("no ID is set")
		}

		return nil
	}
}

func testAccGcpOpenIDConnectAccountConfig(resourceID string, name string, audience string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_gcp_openid_connect_account" "%[1]s" {
  name                            = "%[2]s"
  audience                        = "%[3]s"
  description                     = "reaches Google Cloud without a key"
  token_lifetime_seconds          = 1800
  execution_subject_keys         = ["project", "space"]
  health_subject_keys       = ["space"]
  account_test_subject_keys       = ["space"]
  custom_claims                   = { team = "site-reliability" }
  tenanted_deployment_participation = "Untenanted"
}
`, resourceID, name, audience)
}

// testAccGcpOpenIDConnectAccountWithEnvironmentConfig surrounds an account
// configuration with an environment the account can be pointed at.
func testAccGcpOpenIDConnectAccountWithEnvironmentConfig(resourceID string, accountConfig string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "%[1]s_environment" {
  name = "%[1]s-environment"
}

%[2]s
`, resourceID, accountConfig)
}

func testAccGcpOpenIDConnectAccountReferringToEnvironmentConfig(resourceID string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_gcp_openid_connect_account" "%[1]s" {
  name                      = "%[1]s"
  audience                  = "first-audience"
  token_lifetime_seconds    = 7200
  execution_subject_keys   = ["project"]
  custom_claims             = { team = "platform" }
  environments              = [octopusdeploy_environment.%[1]s_environment.id]
}
`, resourceID)
}

// testAccCheckGcpOpenIDConnectAccountEnvironmentsCleared reads the account back
// from Octopus rather than from the state, so that the collection is shown to
// have been cleared on the server and not merely in the plan.
func testAccCheckGcpOpenIDConnectAccountEnvironmentsCleared(accountID *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if *accountID == "" {
			return fmt.Errorf("the account was never created")
		}

		account, err := getGcpOpenIDConnectAccount(octoClient, octoClient.GetSpaceID(), *accountID)
		if err != nil {
			return fmt.Errorf("error retrieving GCP OpenID Connect account: %s", err)
		}

		if len(account.EnvironmentIDs) != 0 {
			return fmt.Errorf("the environments of the account should have been cleared, found %v", account.EnvironmentIDs)
		}

		return nil
	}
}

// testAccGcpOpenIDConnectAccountBetweenSpacesConfig declares two spaces and
// points the account at the first or the second of them. Both spaces are declared
// in either configuration so that the account the first configuration created is
// still there to be read back, or shown to be gone, once the account has been
// replaced in the other space.
func testAccGcpOpenIDConnectAccountBetweenSpacesConfig(resourceID string, name string, inFirstSpace bool) string {
	space := "octopusdeploy_space." + resourceID + "_second"
	if inFirstSpace {
		space = "octopusdeploy_space." + resourceID + "_first"
	}

	return fmt.Sprintf(`
resource "octopusdeploy_space" "%[1]s_first" {
  name                 = "%[2]s-first-space"
  is_default           = false
  description          = "Test space for the GCP OpenID Connect account"
  space_managers_teams = ["teams-administrators"]
}

resource "octopusdeploy_space" "%[1]s_second" {
  name                 = "%[2]s-second-space"
  is_default           = false
  description          = "Another test space for the GCP OpenID Connect account"
  space_managers_teams = ["teams-administrators"]
}

resource "octopusdeploy_gcp_openid_connect_account" "%[1]s" {
  name     = "%[2]s"
  audience = "%[3]s"
  space_id = %[4]s.id
}
`, resourceID, name, "the-audience-of-a-replaced-account", space)
}

func testAccGcpOpenIDConnectAccountTokenLifetimeConfig(resourceID string, lifetime int) string {
	return fmt.Sprintf(`
resource "octopusdeploy_gcp_openid_connect_account" "%[1]s" {
  name                   = "%[1]s"
  audience               = "audience"
  token_lifetime_seconds = %[2]d
}
`, resourceID, lifetime)
}

func testAccGcpOpenIDConnectAccountCustomClaimConfig(resourceID string, claim string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_gcp_openid_connect_account" "%[1]s" {
  name          = "%[1]s"
  audience      = "audience"
  custom_claims = { "%[2]s" = "site-reliability" }
}
`, resourceID, claim)
}

func testAccGcpOpenIDConnectAccountManyCustomClaimsConfig(resourceID string, count int) string {
	claims := make([]string, 0, count)
	for index := 0; index < count; index++ {
		claims = append(claims, fmt.Sprintf("claim%d = %q", index, fmt.Sprintf("value%d", index)))
	}

	return fmt.Sprintf(`
resource "octopusdeploy_gcp_openid_connect_account" "%[1]s" {
  name          = "%[1]s"
  audience      = "audience"
  custom_claims = {
    %[2]s
  }
}
`, resourceID, strings.Join(claims, "\n    "))
}
