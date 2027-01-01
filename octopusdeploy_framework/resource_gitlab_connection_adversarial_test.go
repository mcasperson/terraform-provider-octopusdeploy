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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// The tests in this file are the regressions for what an adversarial pass against
// octopusdeploy_gitlab_connection found: values Octopus normalises as it stores them (a trimmed text, a
// URL rewritten by .NET's Uri, a canonical space ID), configurations Octopus only refuses with a
// database error or a failed apply, and the data source's space filter. The tests that create a
// connection need a GitLab instance Octopus can reach, so they run against a mock of the one request
// Octopus makes - GET {base}/api/v4/personal_access_tokens/self - and skip unless the instance is on
// this machine.

const gitLabAdversarialBaseURL = "http://127.0.0.1:1/"

// gitLabAdversarialMock answers the one request Octopus makes to GitLab when it checks a connection's
// read token. The PRIVATE-TOKEN header selects the answer, so the branches of GitLabApiClient can be
// exercised, and the tokens it received show Octopus really checked the token against this instance.
func gitLabAdversarialMock(t *testing.T) (string, func() []string) {
	t.Helper()
	var mutex sync.Mutex
	var received []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get("PRIVATE-TOKEN")
		mutex.Lock()
		received = append(received, token)
		mutex.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path != "/api/v4/personal_access_tokens/self":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"404 Not Found"}`))
		case token == "revoked":
			_, _ = w.Write([]byte(`{"scopes":["read_api"],"expires_at":null,"revoked":true,"active":false}`))
		default:
			_, _ = w.Write([]byte(`{"scopes":["read_api","read_repository"],"expires_at":"2027-06-01","revoked":false,"active":true}`))
		}
	}))
	t.Cleanup(server.Close)
	return server.URL, func() []string {
		mutex.Lock()
		defer mutex.Unlock()
		return append([]string{}, received...)
	}
}

// requireGitLabIntegration skips the test when the instance does not have the toggle, because every
// GitLab connection endpoint answers 404 without it.
func requireGitLabIntegration(t *testing.T) {
	t.Helper()
	configuration := Config{Client: octoClient}
	configuration.SetFeatureToggles(context.Background())
	if !configuration.FeatureToggleEnabled(schemas.GitLabIntegrationFeatureToggle) {
		t.Skipf("%s is not enabled on this Octopus Server", schemas.GitLabIntegrationFeatureToggle)
	}
}

// gitLabConnectionRefusalConfig builds a configuration in which only the attribute the case targets is
// invalid. The spaceIDs argument is written as HCL.
func gitLabConnectionRefusalConfig(displayName, baseURL, applicationID, applicationSecret, readToken string, allSpaces bool, spaceIDs string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_gitlab_connection" "test" {
  display_name              = %q
  base_url                  = %q
  application_id            = %q
  application_secret        = %q
  read_token                = %q
  available_to_all_spaces   = %t
  available_to_space_ids    = %s
  available_to_platform_hub = false
}
`, displayName, baseURL, applicationID, applicationSecret, readToken, allSpaces, spaceIDs)
}

// Every configuration here used to reach Octopus and fail there - most with an error the caller cannot
// act on, such as a SQL Server truncation or an inconsistent result after apply. Each is refused while
// planning instead.
func TestAccGitLabConnectionRefusesWhatOctopusCannotStore(t *testing.T) {
	t.Parallel()
	TestAccPreCheck(t)
	const (
		name  = "gh-refusal"
		appID = "gh-refusal-app"
	)
	steps := []resource.TestStep{
		{Config: gitLabConnectionRefusalConfig(name, "http://user:password@127.0.0.1:1/", appID, "secret", "token", false, "[]"),
			ExpectError: regexp.MustCompile(`user\s+name\s+or\s+a\s+password`)},
		{Config: gitLabConnectionRefusalConfig(name, "http://127.0.0.1:1/api/../v4", appID, "secret", "token", false, "[]"),
			ExpectError: regexp.MustCompile(`path\s+segment`)},
		{Config: gitLabConnectionRefusalConfig(name, "http://127.0.0.1:1/api\\v4", appID, "secret", "token", false, "[]"),
			ExpectError: regexp.MustCompile(`backslash`)},
		{Config: gitLabConnectionRefusalConfig(name, "http://гитлаб.экзэмпл/", appID, "secret", "token", false, "[]"),
			ExpectError: regexp.MustCompile(`punycode`)},
		{Config: gitLabConnectionRefusalConfig(name, "http://127.0.0.1:1/"+strings.Repeat("u", 484), appID, "secret", "token", false, "[]"),
			ExpectError: regexp.MustCompile(`stores\s+at\s+most\s+500`)},
		{Config: gitLabConnectionRefusalConfig(strings.Repeat("n", 201), gitLabAdversarialBaseURL, appID, "secret", "token", false, "[]"),
			ExpectError: regexp.MustCompile(`stores\s+at\s+most\s+200`)},
		{Config: gitLabConnectionRefusalConfig("   ", gitLabAdversarialBaseURL, appID, "secret", "token", false, "[]"),
			ExpectError: regexp.MustCompile(`not\s+white\s+space`)},
		{Config: gitLabConnectionRefusalConfig(name, gitLabAdversarialBaseURL, appID, "  ", "token", false, "[]"),
			ExpectError: regexp.MustCompile(`not\s+white\s+space`)},
		{Config: gitLabConnectionRefusalConfig(name, gitLabAdversarialBaseURL, appID, "secret", " ", false, "[]"),
			ExpectError: regexp.MustCompile(`not\s+white\s+space`)},
		// Octopus refuses a scope that covers every space and also lists spaces, and one that names the
		// same space twice - comparing the IDs without regard to case, because a space ID is a tiny type
		// that rebuilds itself in its canonical form.
		{Config: gitLabConnectionRefusalConfig(name, gitLabAdversarialBaseURL, appID, "secret", "token", true, `["Spaces-1"]`),
			ExpectError: regexp.MustCompile(`all\s+spaces\s+or\s+to\s+specific\s+spaces`)},
		{Config: gitLabConnectionRefusalConfig(name, gitLabAdversarialBaseURL, appID, "secret", "token", false, `["Spaces-1", "spaces-1"]`),
			ExpectError: regexp.MustCompile(`listed\s+more\s+than\s+once`)},
		// The server refuses a page outside 0 to Int32.MaxValue; the read now refuses it while planning.
		{Config: "data \"octopusdeploy_gitlab_connections\" \"test\" {\n  skip = -1\n}\n",
			ExpectError: regexp.MustCompile(`between\s+0\s+and\s+2147483647`)},
		{Config: "data \"octopusdeploy_gitlab_connections\" \"test\" {\n  take = 2147483648\n}\n",
			ExpectError: regexp.MustCompile(`between\s+0\s+and\s+2147483647`)},
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// Octopus trims the display name and the application ID, and it rewrites a URL through .NET's Uri and a
// space ID into its canonical form. A plan holding the configured spelling used to end the apply with
// an inconsistent result or leave a permanent diff; the apply now keeps the configured spelling, and
// the next plan is empty.
func TestAccGitLabConnectionKeepsConfiguredSpellings(t *testing.T) {
	t.Parallel()
	if os.Getenv("TF_ACC_LOCAL") == "" {
		t.Skip("Octopus has to reach a server on this machine")
	}
	requireGitLabIntegration(t)
	baseURL, received := gitLabAdversarialMock(t)

	// A port written with a leading zero, which .NET's Uri answers as a number.
	parsed, err := url.Parse(baseURL)
	require.NoError(t, err)
	port, convErr := strconv.Atoi(parsed.Port())
	require.NoError(t, convErr)
	padded := fmt.Sprintf("http://127.0.0.1:%06d", port)
	require.NotEqual(t, parsed.Port(), fmt.Sprintf("%06d", port), "the port must need padding for this test to prove anything")

	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_gitlab_connection.test"
	configFor := func(displayName string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_gitlab_connection" "test" {
  display_name              = %q
  base_url                  = %q
  application_id            = "  %s-app  "
  application_secret        = "secret"
  read_token                = "token"
  available_to_all_spaces   = false
  available_to_space_ids    = ["spaces-1"]
  available_to_platform_hub = false
}
`, displayName, padded, name)
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccGitLabConnectionCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: configFor("  " + name + "  "),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "display_name", "  "+name+"  "),
					resource.TestCheckResourceAttr(resourceName, "application_id", "  "+name+"-app  "),
					resource.TestCheckResourceAttr(resourceName, "base_url", padded),
					resource.TestCheckTypeSetElemAttr(resourceName, "available_to_space_ids.*", "spaces-1"),
					resource.TestCheckTypeSetElemAttr(resourceName, "read_token_scopes.*", "read_api"),
					resource.TestCheckTypeSetElemAttr(resourceName, "read_token_scopes.*", "read_repository"),
					testAccGitLabConnectionStoredInOctopus(resourceName, name, padded),
					func(*terraform.State) error {
						tokens := received()
						if len(tokens) != 1 || tokens[0] != "token" {
							return fmt.Errorf("GitLab received the tokens %v, want exactly the configured read token", tokens)
						}
						return nil
					},
				),
			},
			{Config: configFor("  " + name + "  "), ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionNoop),
			}}},
			{
				Config: configFor(name + "-renamed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr(resourceName, "display_name", name+"-renamed"),
			},
		},
	})
}

// testAccGitLabConnectionStoredInOctopus checks the values Octopus keeps, which are the normalised form
// of what the configuration writes.
func testAccGitLabConnectionStoredInOctopus(resourceName, name, baseURL string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("%s not found in state", resourceName)
		}
		connection, err := getGitLabConnection(octoClient, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("unable to load GitLab connection %s: %w", rs.Primary.ID, err)
		}
		if connection.DisplayName != name {
			return fmt.Errorf("Octopus holds the display name %q, want the trimmed %q", connection.DisplayName, name)
		}
		if connection.ApplicationID != name+"-app" {
			return fmt.Errorf("Octopus holds the application ID %q, want the trimmed %q", connection.ApplicationID, name+"-app")
		}
		if schemas.NormalizeGitLabBaseURL(connection.BaseURL) != schemas.NormalizeGitLabBaseURL(baseURL) {
			return fmt.Errorf("Octopus holds the URL %q, which normalises to a different instance than %q", connection.BaseURL, baseURL)
		}
		if len(connection.Scope.AvailableToSpaceIDs) != 1 || connection.Scope.AvailableToSpaceIDs[0] != "Spaces-1" {
			return fmt.Errorf("Octopus holds the scope %+v, want the canonical space Spaces-1", connection.Scope)
		}
		return nil
	}
}

// Octopus makes a disabled connection available to no space, so the data source's space filter must not
// report one as usable by a space. It used to keep disabled connections.
func TestAccGitLabConnectionsDataSourceHidesDisabledConnections(t *testing.T) {
	t.Parallel()
	if os.Getenv("TF_ACC_LOCAL") == "" {
		t.Skip("Octopus has to reach a server on this machine")
	}
	requireGitLabIntegration(t)
	baseURL, _ := gitLabAdversarialMock(t)
	prefix := "gh-ds-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlpha)

	config := fmt.Sprintf(`
resource "octopusdeploy_gitlab_connection" "enabled" {
  display_name            = %[1]q
  base_url                = %[2]q
  application_id          = %[3]q
  application_secret      = "secret"
  read_token              = "token"
  available_to_all_spaces = true
}

resource "octopusdeploy_gitlab_connection" "disabled" {
  display_name            = %[4]q
  base_url                = %[2]q
  application_id          = %[3]q
  application_secret      = "secret"
  read_token              = "token"
  available_to_all_spaces = true
  is_enabled              = false
}

data "octopusdeploy_gitlab_connections" "test" {
  partial_name = %[5]q
  space_id     = "Spaces-1"
  depends_on   = [octopusdeploy_gitlab_connection.enabled, octopusdeploy_gitlab_connection.disabled]
}
`, prefix+"-enabled", baseURL, prefix+"-app", prefix+"-disabled", prefix)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccGitLabConnectionCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: config,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("data.octopusdeploy_gitlab_connections.test", "gitlab_connections.#", "1"),
				resource.TestCheckResourceAttrPair("data.octopusdeploy_gitlab_connections.test", "gitlab_connections.0.id", "octopusdeploy_gitlab_connection.enabled", "id"),
				resource.TestCheckResourceAttr("data.octopusdeploy_gitlab_connections.test", "gitlab_connections.0.is_enabled", "true"),
			),
		}},
	})
}

// Octopus creates the connection and then the read that follows fails. The identity must stay in the
// state, or the connection stays behind in Octopus - which refuses a second one with this name - and
// nothing ever removes it. This mirrors the shared crash test for the resources whose create is a
// single request; the GitLab connection needs a GitLab instance Octopus can reach, so it lives here.
func TestAccGitLabConnectionStaysInTheStateWhenTheCreateReadFails(t *testing.T) {
	t.Parallel()
	if os.Getenv("TF_ACC_LOCAL") == "" {
		t.Skip("Octopus has to reach a server on this machine")
	}
	requireGitLabIntegration(t)
	baseURL, _ := gitLabAdversarialMock(t)
	target, err := url.Parse(os.Getenv("OCTOPUS_URL"))
	require.NoError(t, err)
	forward := httputil.NewSingleHostReverseProxy(target)

	var failing atomic.Bool
	failing.Store(true)
	path := regexp.MustCompile(`^/api/gitlab/connections/GitLabConnections-\d+$`)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failing.Load() && r.Method == http.MethodGet && path.MatchString(r.URL.Path) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"ErrorMessage": "injected failure"}`))
			return
		}
		forward.ServeHTTP(w, r)
	}))
	defer proxy.Close()

	name := "gh275-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	config := fmt.Sprintf(`
provider "octopusdeploy" {
  address = %q
}

resource "octopusdeploy_gitlab_connection" "test" {
  display_name       = %q
  base_url           = %q
  application_id     = %q
  application_secret = "secret"
  read_token         = "token"
}
`, proxy.URL, name, baseURL, name+"-app")

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccGitLabConnectionCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config, ExpectError: regexp.MustCompile("injected failure")},
			{
				PreConfig: func() { failing.Store(false) },
				Config:    config,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("octopusdeploy_gitlab_connection.test", plancheck.ResourceActionReplace),
				}},
			},
			{Config: config, PlanOnly: true},
		},
	})
}

// Octopus checks the read token before it stores the connection, so a refused token must leave nothing
// behind: the next apply can use the same name. The refusal reaches the caller with the reason GitLab
// gave.
func TestAccGitLabConnectionRefusedTokenLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	if os.Getenv("TF_ACC_LOCAL") == "" {
		t.Skip("Octopus has to reach a server on this machine")
	}
	requireGitLabIntegration(t)
	baseURL, _ := gitLabAdversarialMock(t)
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	config := func(token string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_gitlab_connection" "test" {
  display_name       = %q
  base_url           = %q
  application_id     = %q
  application_secret = "secret"
  read_token         = %q
}
`, name, baseURL, name+"-app", token)
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccGitLabConnectionCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config("revoked"), ExpectError: regexp.MustCompile(`expired\s+or\s+been\s+revoked`)},
			{Config: config("token"), Check: resource.TestCheckResourceAttrSet("octopusdeploy_gitlab_connection.test", "id")},
		},
	})
}
