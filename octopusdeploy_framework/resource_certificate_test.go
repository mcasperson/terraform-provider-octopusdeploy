package octopusdeploy_framework

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAccCertificateTenantOrderIsNotSignificant covers the tenants collection,
// which Octopus answers in an order of its own (lowest id first) however it was
// written; the attribute is a set so that the author's order cannot disagree with it.
func TestAccCertificateTenantOrderIsNotSignificant(t *testing.T) {
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_certificate." + resourceID

	certificateData := generateTestCertificateData(t, "order-"+acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)+".example.com")
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	checkBothTenants := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(prefix, "tenants.#", "2"),
		resource.TestCheckTypeSetElemAttrPair(prefix, "tenants.*", "octopusdeploy_tenant."+resourceID+"_first", "id"),
		resource.TestCheckTypeSetElemAttrPair(prefix, "tenants.*", "octopusdeploy_tenant."+resourceID+"_second", "id"),
	)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccCertificateCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccCertificateTenantOrderConfig(resourceID, name, certificateData, "second", "first"),
				Check:  checkBothTenants,
			},
			{
				// The same two tenants, written the other way round.
				Config: testAccCertificateTenantOrderConfig(resourceID, name, certificateData, "first", "second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionNoop),
					},
				},
				Check: checkBothTenants,
			},
			{
				// Dropping one of the tenants is a real change.
				Config: testAccCertificateSingleTenantConfig(resourceID, name, certificateData),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckTypeSetElemAttrPair(prefix, "tenants.*", "octopusdeploy_tenant."+resourceID+"_second", "id"),
			},
			{
				// Nothing is left to settle.
				Config: testAccCertificateSingleTenantConfig(resourceID, name, certificateData),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionNoop),
					},
				},
			},
		},
	})
}

// TestAccCertificateImportAndPEMReplacement covers the two paths that only exist
// for certificates: an import, which cannot read the certificate data Octopus
// holds, and a change of that data, which goes to Octopus's replace endpoint.
// The replace endpoint, unlike the create endpoint, accepts base64 only, so PEM
// text has to be encoded on the way there, and the certificate is replaced under
// the same id.
func TestAccCertificateImportAndPEMReplacement(t *testing.T) {
	resourceID := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_certificate." + resourceID

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	originalCommonName := "original-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	replacementCommonName := "replacement-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	originalData := generateTestCertificatePEM(t, originalCommonName)
	replacementData := generateTestCertificatePEM(t, replacementCommonName)

	var originalID string

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccCertificateSurvivesDestroy(originalCommonName),
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccCertificatePEMConfig(resourceID, name, originalData),
				Check: resource.ComposeTestCheckFunc(
					testCertificateExists(prefix),
					// Octopus reads the identity of the certificate out of the PEM text.
					resource.TestCheckResourceAttr(prefix, "certificate_data_format", "Pem"),
					resource.TestCheckResourceAttr(prefix, "has_private_key", "true"),
					resource.TestCheckResourceAttr(prefix, "subject_common_name", originalCommonName),
					func(s *terraform.State) error {
						originalID = s.RootModule().Resources[prefix].Primary.ID
						return nil
					},
				),
			},
			{
				// An import cannot read the certificate data, so the first apply
				// afterwards writes it back; that write goes through the replace
				// endpoint. ImportStateVerify compares everything else, including
				// the name, which the read has to carry.
				ResourceName:            prefix,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"certificate_data", "password"},
			},
			{
				Config: testAccCertificatePEMConfig(resourceID, name, replacementData),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testCertificateExists(prefix),
					resource.TestCheckResourceAttr(prefix, "subject_common_name", replacementCommonName),
					func(s *terraform.State) error {
						if id := s.RootModule().Resources[prefix].Primary.ID; id != originalID {
							return fmt.Errorf("expected the certificate to be replaced in place (%s), but got %s", originalID, id)
						}

						certificate, err := octoClient.Certificates.GetByID(originalID)
						if err != nil {
							return err
						}
						if certificate.SubjectCommonName != replacementCommonName {
							return fmt.Errorf("expected server certificate common name %s, but got %s", replacementCommonName, certificate.SubjectCommonName)
						}

						return nil
					},
				),
			},
		},
	})
}

func testAccCertificateTenantOrderConfig(resourceID string, name string, certificateData string, first string, second string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_tenant" "%s_first" {
  name = "%s-first-tenant"
}

resource "octopusdeploy_tenant" "%s_second" {
  name = "%s-second-tenant"
}

resource "octopusdeploy_certificate" "%s" {
  name             = "%s certificate"
  certificate_data = "%s"
  tenants          = [octopusdeploy_tenant.%s_%s.id, octopusdeploy_tenant.%s_%s.id]
}
`, resourceID, resourceID, resourceID, resourceID, resourceID, name, certificateData, resourceID, second, resourceID, first)
}

func testAccCertificateSingleTenantConfig(resourceID string, name string, certificateData string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_tenant" "%s_first" {
  name = "%s-first-tenant"
}

resource "octopusdeploy_tenant" "%s_second" {
  name = "%s-second-tenant"
}

resource "octopusdeploy_certificate" "%s" {
  name             = "%s certificate"
  certificate_data = "%s"
  tenants          = [octopusdeploy_tenant.%s_second.id]
}
`, resourceID, resourceID, resourceID, resourceID, resourceID, name, certificateData, resourceID)
}

func testAccCertificatePEMConfig(resourceID string, name string, certificateData string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_certificate" "%s" {
  name             = "%s certificate"
  certificate_data = <<EOT
%s
EOT
}
`, resourceID, name, certificateData)
}

// generateTestCertificatePEM returns a self-signed certificate and its private key
// as the PEM text an author would paste into the configuration.
func generateTestCertificatePEM(t *testing.T, commonName string) string {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	certificatePEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyBytes, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyBytes})

	return string(certificatePEM) + string(keyPEM)
}

func TestAccOctopusDeployCertificateBasic(t *testing.T) {
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_certificate." + localName

	certificateData := "MIIDiDCCAnACCQDXHofnqz05ITANBgkqhkiG9w0BAQsFADCBhTELMAkGA1UEBhMCVVMxETAPBgNVBAgMCE9rbGFob21hMQ8wDQYDVQQHDAZOb3JtYW4xEzARBgNVBAoMCk1vb25zd2l0Y2gxGTAXBgNVBAMMEGRlbW8ub2N0b3B1cy5jb20xIjAgBgkqhkiG9w0BCQEWE2plZmZAbW9vbnN3aXRjaC5jb20wHhcNMTkwNjE0MjExMzI1WhcNMjAwNjEzMjExMzI1WjCBhTELMAkGA1UEBhMCVVMxETAPBgNVBAgMCE9rbGFob21hMQ8wDQYDVQQHDAZOb3JtYW4xEzARBgNVBAoMCk1vb25zd2l0Y2gxGTAXBgNVBAMMEGRlbW8ub2N0b3B1cy5jb20xIjAgBgkqhkiG9w0BCQEWE2plZmZAbW9vbnN3aXRjaC5jb20wggEiMA0GCSqGSIb3DQEBAQUAA4IBDwAwggEKAoIBAQDSTiD0OHyFDMH9O+d/h3AiqcuvpvUgRkKjf+whZ6mVlQnGkvPddRTUY48xCEaQ4QD1MAVJcGaJ2PU4NxwhrQgHqWW8TQkAZESL4wfzSwIKO2NX/I2tWqyv7a0uA/WdtlWQye+2oPV5rCnS0kM75X+gjEwOTpFh/ryS6KhMPFDb0zeNGREdg6564FdxWSvN4ppUZMqhvMpfzM7rsDWqEzYsMaQ4CNJDFdWkG89D4j5qk4b4Qb4m+l7QINdmYIXf4qO/0LE1WcfIkCpAS65tjc/hefIHmYtj/E/ijoNJbWKZDK3WLZg3zq99Ipqv/9DFvSiMQFBhZT0jO2B5d5zBUuIHAgMBAAEwDQYJKoZIhvcNAQELBQADggEBAKsa4gaW7GhByu8aq56h99DaIl1LauI5WMVH8Q9Qpapho2VLRIpfwGeI5eENFoXwuKrnJp1ncsCqGnMQnugQHS+SrruS3Yyl0Uog4Zak9GbbK6qn+olx7GNJbsckmD371lqQOaKITLqYzK6kTc7/v8Cv0BwHFCBda1OCrmeVBSaarucPxZhGxzLAielzHHdlkZFQT/oO2VR3thhURIqtni7jVQ2MoeZF1ccvmAfVbzr/QnlNe/jrcmyPYymuF2JyrezzIjlKuiDhalKqwqkCHpOOgzV4y6BFuS+0w3DS8pa07nUudZ6E0kZzvhjjiyAx/sBdX6ZDdUjP9TDJMM4f5YA="
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	password := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccCertificateCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testCertificateExists(prefix),
					resource.TestCheckResourceAttr(prefix, "certificate_data", certificateData),
					resource.TestCheckResourceAttr(prefix, "name", name),
					resource.TestCheckResourceAttr(prefix, "password", password),
				),
				Config: testCertificateBasic(localName, name, certificateData, password),
			},
		},
	})
}

func TestAccOctopusDeployCertificateReplace(t *testing.T) {
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_certificate." + localName

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	password := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	originalCommonName := "original-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	replacementCommonName := "replacement-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	originalCertificateData := generateTestCertificateData(t, originalCommonName)
	replacementCertificateData := generateTestCertificateData(t, replacementCommonName)

	var originalID string

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccCertificateSurvivesDestroy(originalCommonName),
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Check: resource.ComposeTestCheckFunc(
					testCertificateExists(prefix),
					resource.TestCheckResourceAttr(prefix, "certificate_data", originalCertificateData),
					resource.TestCheckResourceAttr(prefix, "subject_common_name", originalCommonName),
					func(s *terraform.State) error {
						originalID = s.RootModule().Resources[prefix].Primary.ID
						return nil
					},
				),
				Config: testCertificateReplace(localName, name, originalCertificateData, password),
			},
			{
				Check: resource.ComposeTestCheckFunc(
					testCertificateExists(prefix),
					resource.TestCheckResourceAttr(prefix, "certificate_data", replacementCertificateData),
					resource.TestCheckResourceAttr(prefix, "subject_common_name", replacementCommonName),
					func(s *terraform.State) error {
						if id := s.RootModule().Resources[prefix].Primary.ID; id != originalID {
							return fmt.Errorf("expected certificate to be replaced in place (%s), but got %s", originalID, id)
						}

						certificate, err := octoClient.Certificates.GetByID(originalID)
						if err != nil {
							return err
						}
						if certificate.SubjectCommonName != replacementCommonName {
							return fmt.Errorf("expected server certificate common name %s, but got %s", replacementCommonName, certificate.SubjectCommonName)
						}

						return nil
					},
				),
				Config: testCertificateReplace(localName, name, replacementCertificateData, password),
			},
		},
	})
}

// generateTestCertificateData returns a base64 encoded, DER formatted, self-signed certificate
func generateTestCertificateData(t *testing.T, commonName string) string {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	return base64.StdEncoding.EncodeToString(der)
}

func testCertificateBasic(localName string, name string, certificateData string, password string) string {
	return fmt.Sprintf(`
locals {
  environments = [
    {
      key        = "alpha"
      name       = "TFA1"
      sort_order = 1
    },
    {
      key        = "development"
      name       = "TFB1"
      sort_order = 2
    },
    {
      key        = "test"
      name       = "TFC1"
      sort_order = 3
    },
    {
      key        = "prod"
      name       = "TFD1"
      sort_order = 4
    }
  ]
  certificate_scopes = ["alpha", "development"]
}

resource "octopusdeploy_environment" "environment" {
  count      = length(local.environments)
  name       = local.environments[count.index].name
  sort_order = local.environments[count.index].sort_order

  lifecycle {
    prevent_destroy       = false
    create_before_destroy = true
  }
}

resource "octopusdeploy_certificate" "%s" {
  certificate_data = "%s"
  name             = "%s"
  password         = "%s"
  environments     = [
    for scope in local.certificate_scopes : 
    octopusdeploy_environment.environment[
      index(local.environments[*].key, scope)
    ].id
  ]
}
`, localName, certificateData, name, password)
}

// testCertificateReplace has no environment scoping: Octopus keeps the replaced certificate as an
// archived copy that Terraform doesn't manage, and its scoping would block deleting the environments.
func testCertificateReplace(localName string, name string, certificateData string, password string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_certificate" "%s" {
  certificate_data = "%s"
  name             = "%s"
  password         = "%s"
}
`, localName, certificateData, name, password)
}

func testCertificateExists(prefix string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		certificateID := s.RootModule().Resources[prefix].Primary.ID
		if _, err := octoClient.Certificates.GetByID(certificateID); err != nil {
			return err
		}

		return nil
	}
}

func testAccCertificateCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_certificate" {
			continue
		}

		certificate, err := octoClient.Certificates.GetByID(rs.Primary.ID)
		if err == nil && certificate != nil {
			return fmt.Errorf("certificate (%s) still exists", rs.Primary.ID)
		}
	}

	return nil
}

// testAccCertificateSurvivesDestroy documents what Octopus does with a certificate
// whose data was replaced through this resource: deleting it restores the
// certificate that was displaced under the same id and removes the archived copy
// Octopus had kept, so the id is still there after the destroy. Measured on
// 2027.1.1061. The check then deletes the survivor so the run leaves nothing behind.
func testAccCertificateSurvivesDestroy(expectedCommonName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "octopusdeploy_certificate" {
				continue
			}

			certificate, err := octoClient.Certificates.GetByID(rs.Primary.ID)
			if err != nil {
				return fmt.Errorf("expected certificate (%s) to survive the destroy holding the certificate that was replaced, but it could not be read: %w", rs.Primary.ID, err)
			}
			if certificate.SubjectCommonName != expectedCommonName {
				return fmt.Errorf("expected the surviving certificate (%s) to hold the pre-replacement common name %s, but it holds %s", rs.Primary.ID, expectedCommonName, certificate.SubjectCommonName)
			}

			if err := octoClient.Certificates.DeleteByID(rs.Primary.ID); err != nil {
				return fmt.Errorf("cleaning up the certificate (%s) Octopus restored: %w", rs.Primary.ID, err)
			}
		}

		return nil
	}
}
