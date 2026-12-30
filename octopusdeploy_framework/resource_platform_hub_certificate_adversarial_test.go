package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// The names and slugs the endpoints refuse only once the certificate is being
// written. Every one of them is refused while planning now, so a configuration
// carrying one never reaches Octopus.

func TestAccPlatformHubCertificateRefusesInvalidNamesAtPlan(t *testing.T) {
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccPlatformHubCertificateConfig(name, "all", "", testAccPlatformHubCertificatePem, ""),
				ExpectError: regexp.MustCompile(`Reserved Platform Hub Certificate Name`),
				PlanOnly:    true,
			},
			{
				Config:      testAccPlatformHubCertificateConfig(name, "ALL", "", testAccPlatformHubCertificatePem, ""),
				ExpectError: regexp.MustCompile(`Reserved Platform Hub Certificate Name`),
				PlanOnly:    true,
			},
			{
				// The endpoint refuses a whitespace-only name with "The Name
				// field is required.", which a configuration can act on.
				Config:      testAccPlatformHubCertificateConfig(name, "   ", "", testAccPlatformHubCertificatePem, ""),
				ExpectError: regexp.MustCompile(`Blank Platform Hub Certificate Name`),
				PlanOnly:    true,
			},
			{
				// Octopus stores names in a column of 200 characters and
				// answers a bare 500 from SQL Server for anything longer.
				Config:      testAccPlatformHubCertificateConfig(name, strings.Repeat("x", 201), "", testAccPlatformHubCertificatePem, ""),
				ExpectError: regexp.MustCompile(`Platform Hub Certificate Name Too Long`),
				PlanOnly:    true,
			},
			{
				// 200 characters are what the column holds, so they plan.
				Config:             testAccPlatformHubCertificateConfig(name, strings.Repeat("x", 200), "", testAccPlatformHubCertificatePem, ""),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAccPlatformHubCertificateRefusesInvalidSlugsAtPlan(t *testing.T) {
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccPlatformHubCertificateSlugConfig(name, name, "Bad_Slug", testAccPlatformHubCertificatePem),
				ExpectError: regexp.MustCompile(`Invalid Platform Hub Certificate Slug`),
				PlanOnly:    true,
			},
			{
				Config:      testAccPlatformHubCertificateSlugConfig(name, name, "abc-", testAccPlatformHubCertificatePem),
				ExpectError: regexp.MustCompile(`Invalid Platform Hub Certificate Slug`),
				PlanOnly:    true,
			},
			{
				Config:      testAccPlatformHubCertificateSlugConfig(name, name, strings.Repeat("a", 211), testAccPlatformHubCertificatePem),
				ExpectError: regexp.MustCompile(`Platform Hub Certificate Slug Too Long`),
				PlanOnly:    true,
			},
			{
				// The modify endpoint keeps the stored slug when it is given
				// an empty one, so an apply writing one would end with an
				// inconsistent result. Leaving the attribute out is how a
				// configuration asks Octopus to derive the slug.
				Config:      testAccPlatformHubCertificateSlugConfig(name, name, "", testAccPlatformHubCertificatePem),
				ExpectError: regexp.MustCompile(`Empty Platform Hub Certificate Slug`),
				PlanOnly:    true,
			},
			{
				Config:             testAccPlatformHubCertificateSlugConfig(name, name, "signing-"+strings.ToLower(name), testAccPlatformHubCertificatePem),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// The name is stored as written: Octopus does not trim it, so a padded name
// round-trips and the schema description must not claim otherwise.
func TestAccPlatformHubCertificateKeepsPaddedName(t *testing.T) {
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	padded := "  " + name + "  "
	resourceName := "octopusdeploy_platform_hub_certificate." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubCertificateConfig(name, padded, "", testAccPlatformHubCertificatePem, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", padded),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources[resourceName]
						if !ok {
							return fmt.Errorf("not found: %s", resourceName)
						}

						certificate, err := getPlatformHubCertificate(octoClient, rs.Primary.ID)
						if err != nil {
							return err
						}

						if certificate.Name != padded {
							return fmt.Errorf("Octopus holds the name %q, want %q", certificate.Name, padded)
						}

						return nil
					},
				),
			},
		},
	})
}

// Deleting a certificate that the replace endpoint displaced used to answer a
// delete that put the replaced certificate back under the same ID, leaving the
// resource orphaned in Octopus. The delete now removes the archived copies
// first.
func TestAccPlatformHubCertificateDeleteRemovesReplacedCopies(t *testing.T) {
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_certificate." + name

	var id string
	var copyID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubCertificateConfig(name, name, "", testAccPlatformHubCertificatePem, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCapturePlatformHubCertificateID(resourceName, &id),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources[resourceName]
						if !ok {
							return fmt.Errorf("not found: %s", resourceName)
						}

						id = rs.Primary.ID

						// Replace the material through the endpoint this
						// resource does not use, which is what leaves an
						// archived copy whose ReplacedBy names the live
						// certificate.
						_, err := newclient.Post[map[string]any](octoClient.HttpSession(), platformHubCertificatePath(id)+"/replace", map[string]any{
							"CertificateData": testAccPlatformHubCertificatePkcs12,
							"Password":        testAccPlatformHubCertificatePkcs12Password,
						})
						if err != nil {
							return fmt.Errorf("replacing the certificate material: %w", err)
						}

						copies, err := platformHubCertificateCopies(octoClient, id)
						if err != nil {
							return err
						}

						if len(copies) != 1 {
							return fmt.Errorf("Octopus holds %d archived copies of %s, want 1", len(copies), id)
						}

						copyID = copies[0].ID
						if copies[0].ReplacedBy != id {
							return fmt.Errorf("the copy %s is replaced by %q, want %q", copies[0].ID, copies[0].ReplacedBy, id)
						}

						return nil
					},
				),
			},
		},
		CheckDestroy: func(s *terraform.State) error {
			for _, target := range []struct{ what, id string }{{"certificate", id}, {"copy", copyID}} {
				if target.id == "" {
					continue
				}

				_, err := getPlatformHubCertificate(octoClient, target.id)
				if err == nil {
					return fmt.Errorf("Octopus still holds the %s %s after the destroy", target.what, target.id)
				}

				apiError, ok := err.(*core.APIError)
				if !ok || apiError.StatusCode != 404 {
					return fmt.Errorf("reading the %s %s: %w", target.what, target.id, err)
				}
			}

			return nil
		},
	})
}
