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
	"strings"
	"sync/atomic"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/serviceaccounts"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const testOIDCIdentity = "octopusdeploy_service_account_oidc_identity.test"

func serviceAccountOIDCIdentityImportID(name string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		identity, ok := s.RootModule().Resources[name]
		if !ok {
			return "", fmt.Errorf("%s is not in the state", name)
		}
		return identity.Primary.Attributes["service_account_id"] + ":" + identity.Primary.ID, nil
	}
}

func testOIDCServiceAccount(name string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_user" "test" {
  display_name  = %[1]q
  email_address = "%[1]s@test.com"
  is_active     = true
  is_service    = true
  username      = %[1]q
}
`, name)
}

func testOIDCIdentityConfig(user string, attributes string) string {
	return testOIDCServiceAccount(user) + fmt.Sprintf(`
resource "octopusdeploy_service_account_oidc_identity" "test" {
  subject = "repo:test/test:*"
  %s
}
`, attributes)
}

func testOIDCIdentityAttributes(name, serviceAccountID, issuer, more string) string {
	return fmt.Sprintf("name = %q\nservice_account_id = %s\nissuer = %q\n%s", name, serviceAccountID, issuer, more)
}

func runOIDCIdentityTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// An identity made outside Terraform is imported with every value it holds, and the import plans no change.
func TestAccServiceAccountOIDCIdentityImportOfAnExistingIdentity(t *testing.T) {
	t.Parallel()
	configuration := Config{Client: octoClient}
	configuration.SetFeatureToggles(context.Background())
	if !configuration.FeatureToggleEnabled("oidc-claim-conditions") {
		t.Skip("oidc-claim-conditions is not enabled on this Octopus Server")
	}

	user := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var userID, identityID string
	config := testOIDCIdentityConfig(user, testOIDCIdentityAttributes("imported", "octopusdeploy_user.test.id", "https://import.example.com", `
  audience         = "an-audience"
  claim_conditions = [{ claim = "ref", values = ["refs/tags/*", "refs/heads/main"] }]`))

	importWith := func(id func() string) resource.TestStep {
		return resource.TestStep{
			Config:             config,
			ResourceName:       testOIDCIdentity,
			ImportState:        true,
			ImportStatePersist: true,
			ImportStateIdFunc:  func(*terraform.State) (string, error) { return id(), nil },
		}
	}
	refused := func(id func() string, message string) resource.TestStep {
		step := importWith(id)
		step.ImportStatePersist = false
		step.ExpectError = regexp.MustCompile(message)
		return step
	}

	runOIDCIdentityTest(t,
		resource.TestStep{
			Config: testOIDCServiceAccount(user),
			Check: func(s *terraform.State) error {
				userID = s.RootModule().Resources["octopusdeploy_user.test"].Primary.ID
				identity := serviceaccounts.NewOIDCIdentity(userID, "imported", "https://import.example.com", "repo:test/test:*")
				identity.Audience = "an-audience"
				identity.ClaimConditions = []serviceaccounts.OIDCIdentityClaimCondition{{Claim: "ref", Values: []string{"refs/tags/*", "refs/heads/main"}}}
				created, err := serviceaccounts.AddOIDCIdentity(octoClient, identity)
				if err != nil {
					return err
				}
				identityID = created.ID
				return nil
			},
		},
		refused(func() string { return identityID }, `expected\s+ServiceAccountID:IdentityID`),
		refused(func() string { return userID + ":ServiceAccountOidcIdentitys-999999" }, "Cannot import non-existent remote object"),
		refused(func() string { return "Users-1:" + identityID }, "can only be requested for service\\s+accounts"),
		// Octopus finds IDs in any case. The state must hold its spelling, or the next plan shows a change.
		importWith(func() string { return strings.ToLower(userID + ":" + identityID) }),
		resource.TestStep{
			Config: config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectEmptyPlan(),
			}},
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttrPair(testOIDCIdentity, "service_account_id", "octopusdeploy_user.test", "id"),
				resource.TestCheckResourceAttr(testOIDCIdentity, "audience", "an-audience"),
				resource.TestCheckResourceAttr(testOIDCIdentity, "claim_conditions.0.values.0", "refs/tags/*"),
			),
		},
		resource.TestStep{
			Config: strings.Replace(config, `name = "imported"`, `name = "renamed"`, 1),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(testOIDCIdentity, plancheck.ResourceActionUpdate),
			}},
		},
	)
}

// Octopus rewrites the issuer, answers no audience for an empty one, and ignores the case of an ID. Each of these ended the
// apply in "Provider produced inconsistent result after apply".
func TestAccServiceAccountOIDCIdentityKeepsConfiguredSpelling(t *testing.T) {
	t.Parallel()
	user := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	step := func(name, serviceAccountID, issuer, audience string, action plancheck.ResourceActionType) resource.TestStep {
		return resource.TestStep{
			Config: testOIDCIdentityConfig(user, testOIDCIdentityAttributes(name, serviceAccountID, issuer, audience)),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(testOIDCIdentity, action),
			}},
			Check: resource.TestCheckResourceAttr(testOIDCIdentity, "issuer", issuer),
		}
	}
	const id, lowerID = "octopusdeploy_user.test.id", "lower(octopusdeploy_user.test.id)"
	runOIDCIdentityTest(t,
		step("first", lowerID, "https://GitLab.example.com/", `audience = ""`, plancheck.ResourceActionCreate),
		step("second", lowerID, "https://gitlab.example.com:443", `audience = "x"`, plancheck.ResourceActionUpdate),
		step("second", id, "https://gitlab.example.com:443", `audience = ""`, plancheck.ResourceActionUpdate),
		step("second", id, "https://gitlab.example.com/a/", "", plancheck.ResourceActionUpdate),
	)
}

// The identity was deleted in Octopus after the plan was made, which failed the destroy.
func TestAccServiceAccountOIDCIdentityDestroyOfADeletedIdentity(t *testing.T) {
	t.Parallel()
	user := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var userID, identityID string
	runOIDCIdentityTest(t,
		resource.TestStep{
			Config: testOIDCIdentityConfig(user, testOIDCIdentityAttributes("gone", "octopusdeploy_user.test.id", "https://gone.example.com", "")),
			Check: func(s *terraform.State) error {
				identity := s.RootModule().Resources[testOIDCIdentity].Primary
				userID, identityID = identity.Attributes["service_account_id"], identity.ID
				return nil
			},
		},
		resource.TestStep{
			Config: testOIDCServiceAccount(user),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(testOIDCIdentity, plancheck.ResourceActionDestroy),
				betweenPlanAndApply(func() error {
					return serviceaccounts.DeleteOIDCIdentityByID(octoClient, userID, identityID)
				}),
			}},
		},
	)
}

// The claim conditions the configuration leaves out were changed in Octopus after the plan was made. The update must keep
// them and must not fail.
func TestAccServiceAccountOIDCIdentityConditionsChangedAfterThePlan(t *testing.T) {
	t.Parallel()
	configuration := Config{Client: octoClient}
	configuration.SetFeatureToggles(context.Background())
	if !configuration.FeatureToggleEnabled("oidc-claim-conditions") {
		t.Skip("oidc-claim-conditions is not enabled on this Octopus Server")
	}

	user := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var userID, identityID string
	config := func(name string) string {
		return testOIDCIdentityConfig(user, testOIDCIdentityAttributes(name, "octopusdeploy_user.test.id", "https://drift.example.com", ""))
	}
	runOIDCIdentityTest(t,
		resource.TestStep{
			Config: config("first"),
			Check: func(s *terraform.State) error {
				identity := s.RootModule().Resources[testOIDCIdentity].Primary
				userID, identityID = identity.Attributes["service_account_id"], identity.ID
				return nil
			},
		},
		resource.TestStep{
			Config: config("second"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				betweenPlanAndApply(func() error {
					identity, err := serviceaccounts.GetOIDCIdentityByID(octoClient, userID, identityID)
					if err != nil {
						return err
					}
					identity.ClaimConditions = []serviceaccounts.OIDCIdentityClaimCondition{{Claim: "ref", Values: []string{"main"}}}
					return serviceaccounts.UpdateOIDCIdentity(octoClient, identity)
				}),
			}},
		},
		// The next refresh finds them, and leaving them out still plans no change.
		resource.TestStep{
			Config: config("second"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectEmptyPlan(),
			}},
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(testOIDCIdentity, "name", "second"),
				resource.TestCheckResourceAttr(testOIDCIdentity, "claim_conditions.0.claim", "ref"),
			),
		},
	)
}

// Octopus created the identity and then failed to answer it. It must stay in the state, or nothing removes it and the next
// apply is refused as a duplicate.
func TestAccServiceAccountOIDCIdentityCreatedButNotRead(t *testing.T) {
	t.Parallel()
	TestAccPreCheck(t)
	target, err := url.Parse(os.Getenv("OCTOPUS_URL"))
	require.NoError(t, err)
	var failing atomic.Bool
	failing.Store(true)
	// Only the read of one identity fails. The list at .../oidcidentities/v1 must still answer, because creating the
	// service account reads its external ID from there.
	identityRead := regexp.MustCompile(`/oidcidentities/[^/]+/v1$`)
	forward := httputil.NewSingleHostReverseProxy(target)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failing.Load() && r.Method == http.MethodGet && identityRead.MatchString(r.URL.Path) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"ErrorMessage": "injected failure"}`))
			return
		}
		forward.ServeHTTP(w, r)
	}))
	defer proxy.Close()

	user := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := fmt.Sprintf("provider \"octopusdeploy\" {\naddress = %q\n}\n", proxy.URL) +
		testOIDCIdentityConfig(user, testOIDCIdentityAttributes("kept", "octopusdeploy_user.test.id", "https://kept.example.com", ""))
	runOIDCIdentityTest(t,
		// The error must come from the read of the identity, not from anything the proxy breaks before it.
		resource.TestStep{Config: config, ExpectError: regexp.MustCompile(`Error reading OIDC identity after creating it`)},
		resource.TestStep{
			PreConfig: func() { failing.Store(false) },
			Config:    config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(testOIDCIdentity, plancheck.ResourceActionReplace),
			}},
		},
	)
}

func TestServiceAccountOIDCIdentityRejectsNullClaimValue(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: `
resource "octopusdeploy_service_account_oidc_identity" "test" {
  name               = "test"
  service_account_id = "Users-1"
  issuer             = "https://token.actions.githubusercontent.com"
  subject            = "repo:test/test:*"
  claim_conditions   = [{ claim = "ref", values = [null] }]
}`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile("must not contain null\\s+elements"),
		}},
	})
}

func TestServiceAccountOIDCIdentityImportState(t *testing.T) {
	ctx := context.Background()
	schema := schemas.ServiceAccountOIDCIdentitySchema{}.GetResourceSchema()
	for id, valid := range map[string]bool{
		"Users-21:ServiceAccountOidcIdentitys-5": true,
		"":                                       false,
		"ServiceAccountOidcIdentitys-5":          false,
		"Users-21:":                              false,
		":ServiceAccountOidcIdentitys-5":         false,
		" : ":                                    false,
		"Users-21/ServiceAccountOidcIdentitys-5": false,
		"Users-21:ServiceAccountOidcIdentitys-5:x": false,
	} {
		t.Run(id, func(t *testing.T) {
			resp := &fwresource.ImportStateResponse{State: tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}}
			(&ServiceAccountOIDCIdentity{}).ImportState(ctx, fwresource.ImportStateRequest{ID: id}, resp)

			require.Equal(t, valid, !resp.Diagnostics.HasError(), resp.Diagnostics)
			if !valid {
				require.Contains(t, resp.Diagnostics[0].Detail(), "expected ServiceAccountID:IdentityID")
				return
			}
			var accountID, identityID types.String
			require.False(t, resp.State.GetAttribute(ctx, path.Root("service_account_id"), &accountID).HasError())
			require.False(t, resp.State.GetAttribute(ctx, path.Root("id"), &identityID).HasError())
			require.Equal(t, "Users-21", accountID.ValueString())
			require.Equal(t, "ServiceAccountOidcIdentitys-5", identityID.ValueString())
		})
	}
}

func TestIsSameOIDCIssuer(t *testing.T) {
	for _, test := range []struct {
		configured, answered string
		same                 bool
	}{
		{"https://gitlab.com/", "https://gitlab.com", true},
		{"HTTPS://GitLab.com:443", "https://gitlab.com", true},
		{" https://gitlab.com/p ", "https://gitlab.com/p", true},
		{"https://gitlab.com/a/../b", "https://gitlab.com/b", true},
		{"https://gitlab.com/%7Eb", "https://gitlab.com/~b", true},
		{"https://gitlab.com/a", "https://gitlab.com/a/", false},
		{"https://gitlab.com/A", "https://gitlab.com/a", false},
		{"https://gitlab.com/a%2Fb", "https://gitlab.com/a/b", false},
		{"https://gitlab.com:8443", "https://gitlab.com", false},
		{"https://gitlab.com/?a=1", "https://gitlab.com", false},
		{"https://user@gitlab.com", "https://gitlab.com", false},
		{"http://gitlab.com", "https://gitlab.com", false},
		{"", "https://gitlab.com", false},
		{"%zz", "https://gitlab.com", false},
	} {
		require.Equal(t, test.same, isSameOIDCIssuer(test.configured, test.answered), "%q and %q", test.configured, test.answered)
	}
}
