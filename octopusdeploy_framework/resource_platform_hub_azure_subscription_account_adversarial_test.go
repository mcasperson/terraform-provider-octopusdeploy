package octopusdeploy_framework

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
	"software.sslmate.com/src/go-pkcs12"
)

const platformHubAzureSubscriptionAccountAddress = "octopusdeploy_platform_hub_azure_subscription_account.test"

// platformHubAzureSubscriptionAccountHCL describes an account. The attributes are HCL lines; the
// subscription id and the certificate default to valid values and are replaced when an attribute
// names one.
func platformHubAzureSubscriptionAccountHCL(name string, attributes ...string) string {
	values := map[string]string{
		"subscription_id": platformHubAzureSubscriptionTestSubscriptionID,
		"certificate":     platformHubAzureSubscriptionTestCertificate,
	}
	lines := []string{fmt.Sprintf("name = %q", name)}
	for _, attribute := range attributes {
		key, value, found := strings.Cut(attribute, "=")
		if found {
			if _, ok := values[strings.TrimSpace(key)]; ok {
				// The replacement values are written quoted, like any other HCL value.
				values[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"`)
				continue
			}
		}
		lines = append(lines, attribute)
	}
	// The subscription id and the certificate are written with plain quoting rather than %q: the
	// certificate a test supplies may carry a line break it wants HCL to read as an escape, and
	// re-escaping it here would turn that into a literal backslash.
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_azure_subscription_account" "test" {
  %s
  subscription_id = "%s"
  certificate     = "%s"
}
`, strings.Join(lines, "\n  "), values["subscription_id"], values["certificate"])
}

// platformHubAzureSubscriptionCertificateFixture builds a throwaway PFX archive so the certificate
// validators are checked against real archives: a passwordless one that holds a private key, one
// protected with a password, and one that holds no private key.
func platformHubAzureSubscriptionCertificateFixture(t *testing.T, password string, withKey bool) string {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "terraform-provider-octopusdeploy adversarial test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	certificate, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	var archive []byte
	if withKey {
		archive, err = pkcs12.Encode(rand.Reader, key, certificate, nil, password)
	} else {
		archive, err = pkcs12.EncodeTrustStore(rand.Reader, []*x509.Certificate{certificate}, password)
	}
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(archive)
}

// platformHubAzureSubscriptionWithLineBreaks wraps a base64 certificate with a line break, which
// Octopus ignores when it decodes the archive.
func platformHubAzureSubscriptionWithLineBreaks(certificate string) string {
	if len(certificate) <= 40 {
		return certificate
	}
	return certificate[:40] + "\n" + certificate[40:]
}

func savePlatformHubAzureSubscriptionAccountID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(platformHubAzureSubscriptionAccountAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// Octopus trims the name, the description, the subscription id, the environment and the two
// endpoints as it stores them and answers the trimmed value; it refuses a blank name, a name over
// 200 characters, "all" in any case, a description over 10240 characters, ids that are not GUIDs,
// slugs that are not lower-case letters, numbers and dashes, and a date-like text everywhere. It
// cannot load a management certificate that is blank, not base64, not a PFX, password-protected or
// missing its private key, and it refuses a named isolated environment whose endpoints are blank.
// Every one of those ended the apply with an error that named neither the attribute nor the reason,
// left a change on every later plan, or crashed the create. The plan now refuses them.
func TestAccPlatformHubAzureSubscriptionAccountRefusesWhatOctopusTrimsRefusesOrRewrites(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	keyless := platformHubAzureSubscriptionCertificateFixture(t, "", false)
	passwordProtected := platformHubAzureSubscriptionCertificateFixture(t, "octopus-test", true)

	steps := []resource.TestStep{
		// the name
		{Config: platformHubAzureSubscriptionAccountHCL(" " + name + " "), ExpectError: regexp.MustCompile(`Padded\s+Azure\s+Subscription\s+Account\s+Name`)},
		{Config: platformHubAzureSubscriptionAccountHCL("   "), ExpectError: regexp.MustCompile(`Blank\s+Azure\s+Subscription\s+Account\s+Name`)},
		{Config: platformHubAzureSubscriptionAccountHCL("all"), ExpectError: regexp.MustCompile(`Reserved\s+Azure\s+Subscription\s+Account\s+Name`)},
		{Config: platformHubAzureSubscriptionAccountHCL("ALL"), ExpectError: regexp.MustCompile(`Reserved\s+Azure\s+Subscription\s+Account\s+Name`)},
		{Config: platformHubAzureSubscriptionAccountHCL(strings.Repeat("a", 201)), ExpectError: regexp.MustCompile(`Azure\s+Subscription\s+Account\s+Name\s+Too\s+Long`)},
		{Config: platformHubAzureSubscriptionAccountHCL("2024-01-01T00:00:00"), ExpectError: regexp.MustCompile(`Azure\s+Subscription\s+Account\s+Name\s+Looks\s+Like\s+a\s+Date`)},
		// the description
		{Config: platformHubAzureSubscriptionAccountHCL(name, `description = " padded "`), ExpectError: regexp.MustCompile(`Padded\s+Azure\s+Subscription\s+Account\s+Description`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, fmt.Sprintf(`description = "%s"`, strings.Repeat("a", 10241))), ExpectError: regexp.MustCompile(`Azure\s+Subscription\s+Account\s+Description\s+Too\s+Long`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `description = "2024-01-01T00:00:00"`), ExpectError: regexp.MustCompile(`Azure\s+Subscription\s+Account\s+Description\s+Looks\s+Like\s+a\s+Date`)},
		// the subscription id
		{Config: platformHubAzureSubscriptionAccountHCL(name, `subscription_id = "not-a-guid"`), ExpectError: regexp.MustCompile(`Invalid\s+Azure\s+Subscription\s+Account\s+Subscription\s+ID`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `subscription_id = "   "`), ExpectError: regexp.MustCompile(`Blank\s+Azure\s+Subscription\s+Account\s+Subscription\s+ID`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `subscription_id = " 00000000-0000-0000-0000-000000000001 "`), ExpectError: regexp.MustCompile(`Padded\s+Azure\s+Subscription\s+Account\s+Subscription\s+ID`)},
		// the slug
		{Config: platformHubAzureSubscriptionAccountHCL(name, `slug = "My-Account"`), ExpectError: regexp.MustCompile(`Invalid\s+Azure\s+Subscription\s+Account\s+Slug`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `slug = "my_account"`), ExpectError: regexp.MustCompile(`Invalid\s+Azure\s+Subscription\s+Account\s+Slug`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `slug = "-account"`), ExpectError: regexp.MustCompile(`Invalid\s+Azure\s+Subscription\s+Account\s+Slug`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `slug = "account-"`), ExpectError: regexp.MustCompile(`Invalid\s+Azure\s+Subscription\s+Account\s+Slug`)},
		// the isolated Azure environment and its endpoints
		{Config: platformHubAzureSubscriptionAccountHCL(name, `azure_environment = " AzureCloud "`), ExpectError: regexp.MustCompile(`Padded\s+Azure\s+Subscription\s+Account\s+Azure\s+Environment`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `azure_environment = "2024-01-01T00:00:00"`), ExpectError: regexp.MustCompile(`Azure\s+Subscription\s+Account\s+Azure\s+Environment\s+Looks\s+Like\s+a\s+Date`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `azure_environment = "AzureChinaCloud"`), ExpectError: regexp.MustCompile(`Isolated\s+Environment\s+Has\s+No\s+Service\s+Management\s+Endpoint`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `management_endpoint = " https://management.azure.com/ "`), ExpectError: regexp.MustCompile(`Padded\s+Azure\s+Subscription\s+Account\s+Service\s+Management\s+Endpoint`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `management_endpoint = "2024-01-01T00:00:00"`), ExpectError: regexp.MustCompile(`Azure\s+Subscription\s+Account\s+Service\s+Management\s+Endpoint\s+Looks\s+Like\s+a\s+Date`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `storage_endpoint_suffix = " core.chinacloudapi.cn "`), ExpectError: regexp.MustCompile(`Padded\s+Azure\s+Subscription\s+Account\s+Storage\s+Endpoint\s+Suffix`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `storage_endpoint_suffix = "2024-01-01T00:00:00"`), ExpectError: regexp.MustCompile(`Azure\s+Subscription\s+Account\s+Storage\s+Endpoint\s+Suffix\s+Looks\s+Like\s+a\s+Date`)},
		// the management certificate
		{Config: platformHubAzureSubscriptionAccountHCL(name, `certificate = "   "`), ExpectError: regexp.MustCompile(`Blank\s+Azure\s+Subscription\s+Account\s+Certificate`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `certificate = "not-a-certificate!!"`), ExpectError: regexp.MustCompile(`Certificate\s+Is\s+Not\s+Base64`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, `certificate = "bm90IGEgcGZ4"`), ExpectError: regexp.MustCompile(`Is\s+Not\s+a\s+Passwordless\s+PFX`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, fmt.Sprintf(`certificate = %q`, passwordProtected)), ExpectError: regexp.MustCompile(`Is\s+Not\s+a\s+Passwordless\s+PFX`)},
		{Config: platformHubAzureSubscriptionAccountHCL(name, fmt.Sprintf(`certificate = %q`, keyless)), ExpectError: regexp.MustCompile(`Has\s+No\s+Private\s+Key`)},
		// An invalid configuration must not be the last one: the final destroy uses the last configuration.
		{Config: "# every refused value above is refused while planning, so nothing was created"},
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// The account was deleted in Octopus after the plan was made, and destroying it then failed with a
// 404. An account that is already gone is a successful delete.
func TestAccPlatformHubAzureSubscriptionAccountDeletedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: platformHubAzureSubscriptionAccountHCL(name, `description = "one"`),
				Check:  savePlatformHubAzureSubscriptionAccountID(&id),
			},
			{
				Config: "# the account is no longer managed",
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureSubscriptionAccountAddress, plancheck.ResourceActionDestroy),
					betweenPlanAndApply(func() error {
						return deletePlatformHubAccount(octoClient, id)
					}),
				}},
			},
		},
	})
}

// The environment and the two endpoints round-trip through a create and an update unchanged, and
// the plan is empty afterwards. Removing them from the configuration plans the empty-string default,
// which clears what Octopus holds, and the plan is empty again once the account matches.
func TestAccPlatformHubAzureSubscriptionAccountRoundTrips(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""
	full := func(description string) string {
		return platformHubAzureSubscriptionAccountHCL(name,
			`description = `+fmt.Sprintf("%q", description),
			`azure_environment = "AzureChinaCloud"`,
			`management_endpoint = "https://management.core.chinacloudapi.cn/"`,
			`storage_endpoint_suffix = "core.chinacloudapi.cn"`)
	}
	minimal := func() string {
		return platformHubAzureSubscriptionAccountHCL(name, `description = "minimal"`)
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: full("one"),
				Check: resource.ComposeTestCheckFunc(
					savePlatformHubAzureSubscriptionAccountID(&id),
					resource.TestCheckResourceAttr(platformHubAzureSubscriptionAccountAddress, "azure_environment", "AzureChinaCloud"),
					resource.TestCheckResourceAttr(platformHubAzureSubscriptionAccountAddress, "management_endpoint", "https://management.core.chinacloudapi.cn/"),
					resource.TestCheckResourceAttr(platformHubAzureSubscriptionAccountAddress, "storage_endpoint_suffix", "core.chinacloudapi.cn"),
					func(*terraform.State) error {
						document := platformHubAccountDocument(t, id, nil)
						if document["SubscriptionNumber"] != platformHubAzureSubscriptionTestSubscriptionID {
							return fmt.Errorf("Octopus holds %v for the subscription id", document["SubscriptionNumber"])
						}
						if document["CertificateThumbprint"] != platformHubAzureSubscriptionTestCertificateThumbprint {
							return fmt.Errorf("Octopus holds %v for the thumbprint", document["CertificateThumbprint"])
						}
						// Octopus answers the certificate as {"HasValue": true, "NewValue": null}
						// whatever is stored, so the state cannot show it.
						certificate, ok := document["CertificateBytes"].(map[string]any)
						if !ok || certificate["HasValue"] != true || certificate["NewValue"] != nil {
							return fmt.Errorf("Octopus holds %v for the certificate", document["CertificateBytes"])
						}
						return nil
					}),
			},
			{
				Config: full("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureSubscriptionAccountAddress, plancheck.ResourceActionUpdate),
				}},
			},
			{
				Config: full("two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureSubscriptionAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
			{
				// The environment and the endpoints leave the configuration; what Octopus
				// holds must be cleared, not kept by the state.
				Config: minimal(),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureSubscriptionAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: func(*terraform.State) error {
					document := platformHubAccountDocument(t, id, nil)
					for _, field := range []string{"AzureEnvironment", "ServiceManagementEndpointBaseUri", "ServiceManagementEndpointSuffix"} {
						if value, ok := document[field].(string); ok && value != "" {
							return fmt.Errorf("Octopus still holds %q for %s after it left the configuration", value, field)
						}
					}
					return nil
				},
			},
			{
				Config: minimal(),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureSubscriptionAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}

// Octopus computes the thumbprint from the certificate and never returns the certificate, so the
// thumbprint is the only observable of a certificate change. A different certificate changes it,
// and the same certificate written with a line break inside its base64 answers the same thumbprint,
// because Octopus ignores white space when it decodes the archive.
func TestAccPlatformHubAzureSubscriptionAccountCertificateThumbprint(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	withBreaks := platformHubAzureSubscriptionWithLineBreaks(platformHubAzureSubscriptionSecondTestCertificate)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPlatformHubAzureSubscriptionAccountCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: platformHubAzureSubscriptionAccountHCL(name, `description = "first"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(platformHubAzureSubscriptionAccountAddress, "certificate_thumbprint", platformHubAzureSubscriptionTestCertificateThumbprint),
				),
			},
			{
				// A different certificate is sent; Octopus recomputes the thumbprint.
				Config: platformHubAzureSubscriptionAccountHCL(name, `description = "first"`, fmt.Sprintf(`certificate = %q`, platformHubAzureSubscriptionSecondTestCertificate)),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureSubscriptionAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr(platformHubAzureSubscriptionAccountAddress, "certificate_thumbprint", platformHubAzureSubscriptionSecondTestCertificateThumbprint),
			},
			{
				// The same certificate with a line break inside its base64: Octopus ignores the
				// white space and answers the same thumbprint.
				Config: platformHubAzureSubscriptionAccountHCL(name, `description = "first"`, fmt.Sprintf(`certificate = %q`, withBreaks)),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureSubscriptionAccountAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr(platformHubAzureSubscriptionAccountAddress, "certificate_thumbprint", platformHubAzureSubscriptionSecondTestCertificateThumbprint),
			},
			{
				// The configuration now matches the state, so the plan is empty.
				Config: platformHubAzureSubscriptionAccountHCL(name, `description = "first"`, fmt.Sprintf(`certificate = %q`, withBreaks)),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(platformHubAzureSubscriptionAccountAddress, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}
