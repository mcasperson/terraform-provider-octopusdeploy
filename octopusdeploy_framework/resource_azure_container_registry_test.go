package octopusdeploy_framework

import (
	"fmt"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"regexp"
	"testing"
)

type azureFeedTestData struct {
	name         string
	uri          string
	registryPath string
	apiVersion   string
	username     string
	password     string
}

func TestAccOctopusDeployAzureFeed(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_azure_container_registry." + localName
	createData := azureFeedTestData{
		name:         acctest.RandStringFromCharSet(20, acctest.CharSetAlpha),
		uri:          "https://azure.io.test",
		registryPath: acctest.RandStringFromCharSet(10, acctest.CharSetAlpha),
		apiVersion:   acctest.RandStringFromCharSet(8, acctest.CharSetAlpha),
		username:     acctest.RandStringFromCharSet(16, acctest.CharSetAlpha),
		password:     acctest.RandStringFromCharSet(300, acctest.CharSetAlpha),
	}
	updateData := azureFeedTestData{
		name:         createData.name + "-updated",
		uri:          "https://azure.io.test.updated",
		registryPath: createData.registryPath + "-updated",
		apiVersion:   createData.apiVersion + "-updated",
		username:     createData.username + "-updated",
		password:     createData.password + "-updated",
	}
	withMinimumData := azureFeedTestData{
		name:     "Azure Registry Minimum",
		uri:      "https://test-azure.minimum",
		username: createData.username + "-updated",
		password: createData.password + "-updated",
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             func(s *terraform.State) error { return testAzureFeedCheckDestroy(s) },
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAzureFeedBasic(createData, localName),
				Check:  testAssertAzureFeedAttributes(createData, prefix),
			},
			{
				Config: testAzureFeedBasic(updateData, localName),
				Check:  testAssertAzureFeedAttributes(updateData, prefix),
			},
			{
				Config: testAzureFeedWithMinimumData(withMinimumData, localName),
				Check:  testAssertAzureFeedMinimumAttributes(withMinimumData, prefix),
			},
		},
	})
}

func testAzureFeedBasic(data azureFeedTestData, localName string) string {
	return fmt.Sprintf(`
		resource "octopusdeploy_azure_container_registry" "%s" {
			name			= "%s"
			feed_uri		= "%s"
			registry_path	= "%s"
			api_version		= "%s"
			username		= "%s"
			password		= "%s"
		}
	`,
		localName,
		data.name,
		data.uri,
		data.registryPath,
		data.apiVersion,
		data.username,
		data.password,
	)
}

func testAzureFeedWithMinimumData(data azureFeedTestData, localName string) string {
	return fmt.Sprintf(`
  resource "octopusdeploy_azure_container_registry" "%s" {
   name      = "%s"
   feed_uri  = "%s"
   username  = "%s"
   password  = "%s"
  }
 `,
		localName,
		data.name,
		data.uri,
		data.username,
		data.password,
	)
}

func testAssertAzureFeedAttributes(expected azureFeedTestData, prefix string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(prefix, "name", expected.name),
		resource.TestCheckResourceAttr(prefix, "feed_uri", expected.uri),
		resource.TestCheckResourceAttr(prefix, "registry_path", expected.registryPath),
		resource.TestCheckResourceAttr(prefix, "api_version", expected.apiVersion),
		resource.TestCheckResourceAttr(prefix, "username", expected.username),
		resource.TestCheckResourceAttr(prefix, "password", expected.password),
	)
}

func testAssertAzureFeedMinimumAttributes(expected azureFeedTestData, prefix string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(prefix, "name", expected.name),
		resource.TestCheckResourceAttr(prefix, "feed_uri", expected.uri),
		resource.TestCheckResourceAttr(prefix, "username", expected.username),
		resource.TestCheckResourceAttr(prefix, "password", expected.password),
		resource.TestCheckNoResourceAttr(prefix, "registry_path"),
		resource.TestCheckNoResourceAttr(prefix, "api_version"),
	)
}

func testAzureFeedCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_azure_container_registry" {
			continue
		}

		feed, err := feeds.GetByID(octoClient, octoClient.GetSpaceID(), rs.Primary.ID)
		if err == nil && feed != nil {
			return fmt.Errorf("azure container registry feed (%s) still exists", rs.Primary.ID)
		}
	}

	return nil
}

func TestAccOctopusDeployAzureFeedWithOIDC(t *testing.T) {
	parallelExclusive(t, "authentication")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_azure_container_registry." + localName

	usernamePasswordConfig := `
resource "octopusdeploy_azure_container_registry" "%s" {
  name          = "Azure Registry With UserPass"
  feed_uri      = "https://test-azure-userpass.azurecr.io"
  registry_path = "test-userpass-registry"
  username      = "testuser"
  password      = "testpassword"
}
`
	oidcConfig := `
resource "octopusdeploy_azure_container_registry" "%s" {
  name         = "Azure OIDC Registry"
  feed_uri     = "https://test-azure-oidc.azurecr.io"
  registry_path = "test-oidc-registry"
  oidc_authentication = {
    client_id   = "00000000-0000-0000-0000-000000000000"
    tenant_id   = "11111111-1111-1111-1111-111111111111"
    audience    = "audience"
    subject_keys = ["feed", "space"]
  }
}
`
	resource.Test(t, resource.TestCase{
		CheckDestroy:             func(s *terraform.State) error { return testAzureFeedCheckDestroy(s) },
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(usernamePasswordConfig, localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(prefix, "name", "Azure Registry With UserPass"),
					resource.TestCheckResourceAttr(prefix, "feed_uri", "https://test-azure-userpass.azurecr.io"),
					resource.TestCheckResourceAttr(prefix, "registry_path", "test-userpass-registry"),
					resource.TestCheckResourceAttr(prefix, "username", "testuser"),
					resource.TestCheckResourceAttr(prefix, "password", "testpassword"),
					resource.TestCheckNoResourceAttr(prefix, "oidc_authentication"),
				),
			},
			{
				Config: fmt.Sprintf(oidcConfig, localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(prefix, "name", "Azure OIDC Registry"),
					resource.TestCheckResourceAttr(prefix, "feed_uri", "https://test-azure-oidc.azurecr.io"),
					resource.TestCheckResourceAttr(prefix, "registry_path", "test-oidc-registry"),
					resource.TestCheckResourceAttr(prefix, "oidc_authentication.client_id", "00000000-0000-0000-0000-000000000000"),
					resource.TestCheckResourceAttr(prefix, "oidc_authentication.tenant_id", "11111111-1111-1111-1111-111111111111"),
					resource.TestCheckResourceAttr(prefix, "oidc_authentication.audience", "audience"),
					resource.TestCheckTypeSetElemAttr(prefix, "oidc_authentication.subject_keys.*", "feed"),
					resource.TestCheckTypeSetElemAttr(prefix, "oidc_authentication.subject_keys.*", "space"),
					resource.TestCheckNoResourceAttr(prefix, "username"),
					resource.TestCheckNoResourceAttr(prefix, "password"),
				),
			},
		},
	})
}

// TestAccOctopusDeployAzureFeedWithOIDCDefaultedSubjectKeys covers a read path that
// always answers a list of subject keys. An OIDC registry that left them out used to
// end with "subject_keys: was null, but now cty.ListValEmpty(cty.String)".
func TestAccOctopusDeployAzureFeedWithOIDCDefaultedSubjectKeys(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_azure_container_registry." + localName
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)

	config := fmt.Sprintf(`
resource "octopusdeploy_azure_container_registry" "%s" {
  name     = "%s"
  feed_uri = "https://%s.azurecr.io"

  oidc_authentication = {
    client_id = "00000000-0000-0000-0000-000000000000"
    tenant_id = "11111111-1111-1111-1111-111111111111"
  }
}
`, localName, name, name)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             func(s *terraform.State) error { return testAzureFeedCheckDestroy(s) },
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(prefix, "oidc_authentication.client_id", "00000000-0000-0000-0000-000000000000"),
					resource.TestCheckResourceAttr(prefix, "oidc_authentication.subject_keys.#", "0"),
				),
			},
			{
				Config:   config,
				PlanOnly: true,
			},
			{
				RefreshState: true,
				Check:        resource.TestCheckResourceAttr(prefix, "oidc_authentication.subject_keys.#", "0"),
			},
		},
	})
}

// TestAccOctopusDeployAzureFeedSwitchesAuthenticationMode covers the three modes
// Octopus supports for this feed type - a registry user, the OIDC token and no
// credentials at all - one after another on the same feed.
func TestAccOctopusDeployAzureFeedSwitchesAuthenticationMode(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_azure_container_registry." + localName
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)

	credentialConfig := fmt.Sprintf(`
resource "octopusdeploy_azure_container_registry" "%s" {
  name     = "%s"
  feed_uri = "https://%s.azurecr.io"
  username = "testuser"
  password = "testpassword"
}
`, localName, name, name)

	anonymousConfig := fmt.Sprintf(`
resource "octopusdeploy_azure_container_registry" "%s" {
  name     = "%s"
  feed_uri = "https://%s.azurecr.io"
}
`, localName, name, name)

	oidcConfig := fmt.Sprintf(`
resource "octopusdeploy_azure_container_registry" "%s" {
  name     = "%s"
  feed_uri = "https://%s.azurecr.io"

  oidc_authentication = {
    client_id    = "00000000-0000-0000-0000-000000000000"
    tenant_id    = "11111111-1111-1111-1111-111111111111"
    subject_keys = ["space", "feed"]
  }
}
`, localName, name, name)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             func(s *terraform.State) error { return testAzureFeedCheckDestroy(s) },
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: credentialConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(prefix, "username", "testuser"),
					resource.TestCheckNoResourceAttr(prefix, "oidc_authentication"),
				),
			},
			{
				Config: anonymousConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(prefix, "username"),
					resource.TestCheckNoResourceAttr(prefix, "oidc_authentication"),
				),
			},
			{
				Config: oidcConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(prefix, "oidc_authentication.client_id", "00000000-0000-0000-0000-000000000000"),
					resource.TestCheckTypeSetElemAttr(prefix, "oidc_authentication.subject_keys.*", "space"),
					resource.TestCheckTypeSetElemAttr(prefix, "oidc_authentication.subject_keys.*", "feed"),
					resource.TestCheckNoResourceAttr(prefix, "username"),
				),
			},
			{
				Config:   oidcConfig,
				PlanOnly: true,
			},
		},
	})
}

// TestAccOctopusDeployAzureFeedRejectsUsernameWithOIDC: Octopus stores OIDC details
// only for a registry that names no username, so a configuration naming both can
// never converge and is refused while planning.
func TestAccOctopusDeployAzureFeedRejectsUsernameWithOIDC(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_azure_container_registry" "%s" {
  name     = "%s"
  feed_uri = "https://%s.azurecr.io"
  username = "testuser"
  password = "testpassword"

  oidc_authentication = {
    client_id = "00000000-0000-0000-0000-000000000000"
    tenant_id = "11111111-1111-1111-1111-111111111111"
  }
}
`, localName, name, name),
				ExpectError: regexp.MustCompile(`Attribute "username" cannot be specified when "oidc_authentication" is`),
			},
		},
	})
}

// TestAccOctopusDeployAzureFeedRejectsUnpairedCredential: a username without a
// password used to surface as "Missing Resource State After Create".
func TestAccOctopusDeployAzureFeedRejectsUnpairedCredential(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_azure_container_registry" "%s" {
  name     = "%s"
  feed_uri = "https://%s.azurecr.io"
  username = "testuser"
}
`, localName, name, name),
				ExpectError: regexp.MustCompile(`password\s+is\s+required\s+when\s+username\s+is\s+set`),
			},
		},
	})
}

// TestAccOctopusDeployAzureFeedRejectsDownloadAttemptsOutOfRange: Octopus accepts 1
// to 5 download attempts and answers a configured 0 with its own default, which used
// to fail the apply as an inconsistent result.
func TestAccOctopusDeployAzureFeedRejectsDownloadAttemptsOutOfRange(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_azure_container_registry" "%s" {
  name              = "%s"
  feed_uri          = "https://%s.azurecr.io"
  download_attempts = 0
}
`, localName, name, name),
				ExpectError: regexp.MustCompile(`download_attempts value must be between 1 and 5`),
			},
		},
	})
}
