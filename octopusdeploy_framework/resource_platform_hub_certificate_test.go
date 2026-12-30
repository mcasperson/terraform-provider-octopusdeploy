package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// A Platform Hub certificate is created from the certificate itself, so the
// acceptance tests supply the two forms Octopus accepts: the PEM text of a
// certificate, which carries no private key, and an encrypted PKCS#12, which
// needs its password. Both are self-signed test certificates with no use beyond
// these tests.
const testAccPlatformHubCertificatePem = `-----BEGIN CERTIFICATE-----
MIIDUTCCAjmgAwIBAgIUccbbHWFu0rdHP/GwInA3XuTu8hMwDQYJKoZIhvcNAQEL
BQAwODEfMB0GA1UEAwwWT2N0b3B1cyBMYWJzIFRlc3QgQ2VydDEVMBMGA1UECgwM
T2N0b3B1cyBMYWJzMB4XDTI2MTIyMTAzMTAwMloXDTM2MTIxODAzMTAwMlowODEf
MB0GA1UEAwwWT2N0b3B1cyBMYWJzIFRlc3QgQ2VydDEVMBMGA1UECgwMT2N0b3B1
cyBMYWJzMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA+sRtRiPyDl1o
h7u7tS3UeCPoy/6NUlBm/NfX8/fpUqzzOhLbPqa/srvC1rFt8XP8MVfveHVEtjVN
4sSUZGLcQNGK2xdUQfLxbk6sSrFi05lUOZvEmwITLVZCSxAyWWMFbDctb+hAYi8V
BJCeiy7WYJ+155KLIIZlNbWSupLZb8XenAq/MFnU7GbcTA6CeM5hIfX3VV0L7yXq
QQ0GyuOo+4RMJUafxWrcr3bwFyys560IsozD7H/gwdMow0l/wC2fDOhmSKNzfzeQ
H/+cmqTf/YhZ9Zo1wH0OxkZ0dz0VO7504A7OscSuskISxnooR+wZcokxfP8tU0Th
dORztgcnBwIDAQABo1MwUTAdBgNVHQ4EFgQUY+EzAV/Jl13LUZz3IdOa+q+U0PMw
HwYDVR0jBBgwFoAUY+EzAV/Jl13LUZz3IdOa+q+U0PMwDwYDVR0TAQH/BAUwAwEB
/zANBgkqhkiG9w0BAQsFAAOCAQEArLy6PH7NuNJhzu3YFZn0lMfRvrYIepyLcCyT
91Bj5UjF6hGsyraolfwfcb5D2G1BEhWI9kR2TTEKMZ6/s7xbCzbBCiVUfJ/bPp51
aEFu4DtDN0wz/2lXp1LgYbnNfwI5kn3kTIbA6E6pcO29CADrc9kGJGaP8JLpy1Ga
ivBWqtdfh1/Jb8c2vmTFTYR4jRL4oVuev/TRyDy3v4WHe0PaIeF2fBqNl7YyuJEB
KpJeco5XOUOhdjw6QRoii4rTY6ldvMcTLAgZpnZXdOiAafzBCQcqD9oJb+l7QBXk
Zscud39Bj7mAwtrn5Dya0haQK2bsAlG2ctvcNk5iH4lYrAFGMQ==
-----END CERTIFICATE-----`

const testAccPlatformHubCertificatePkcs12 = "MIIETAIBAzCCBAIGCSqGSIb3DQEHAaCCA/MEggPvMIID6zCCAqIGCSqGSIb3DQEHBqCCApMwggKPAgEAMIICiAYJKoZIhvcNAQcBMFcGCSqGSIb3DQEFDTBKMCkGCSqGSIb3DQEFDDAcBAjStYy5fu2aDQICCAAwDAYIKoZIhvcNAgkFADAdBglghkgBZQMEASoEEFCikYpT8fubwpwJ33BD8P6AggIgu/yMowkQQQ5XkJV6FZ+LnAv4kxbUdYWa9qhM3lHEM29q4C+CWhwYRN1R65FN0YSfClP3ZWCjWmS3wQR+N/yppjVKVVjqlYGVff/omNUiG1xeus9XB3JMIsDkTaGfxWkPJRY6PFHZmdLXSIksQuNU6DIu6cdKtPL+mHf/UirjscbPYDXyEfOjXjxZmT4kD1zFMnYABSRWuD8+MRvnbPu6tJfkE6GMmmPdNjkYSel5CSFu4VU3pyXawfsYmzLGUUq7GC0OyZwFSQJYCViv0V7+0SiADy0NMldeEBf/2Ox+riRqLLG4xcaT247k5Q2Tai7HRxzqZgvaUUlr+bxfCPgl8D0js6HzPomgWIC+Orxfthy9nc/cO6x+UxEbMBMGE9pfdu/VQ3OV88srXvpQTKw7Faw4Pd2IWY3FnqxoxetTGbFVRflv/LS7CWLphu+5//ctpU5cc6mSDhO5CIf49XwN6xyETgqEYuf2SrIHrLyEPat/HIaycVTS2u35ILIgu3vkHZ/YK3oEfD59QA4Qlm52gN7HZihDvBTztdSNaUjUJUvdnpTu6G8DvaMTkCQcoFUFigvd2Yo1vf/KPEnrONwCjWdlop6dCXJG+fz8ZqsJa8vsgQJrf/iv8xKDBYmaquyXiWR5qGjsm+HyutCth5WP8ehSDRa466J/MEKsc+TK1gy33HHg6qxvNIgxhg6UxGxZYi1ZY59SU7JjtW+Xjy+nLzCCAUEGCSqGSIb3DQEHAaCCATIEggEuMIIBKjCCASYGCyqGSIb3DQEMCgECoIHvMIHsMFcGCSqGSIb3DQEFDTBKMCkGCSqGSIb3DQEFDDAcBAhUh+WkujSVTQICCAAwDAYIKoZIhvcNAgkFADAdBglghkgBZQMEASoEEP88AfIdzO+HH4Wxl+wy1CoEgZBsf6HU8gjt9Zu9w3J27qZfoiyJ3duVoV7UrDPfDugyVAOtwZ6nYzPGTVJ6nev21+/Zh4FSrKN4p/4eP6ADmv/oAzO/Hzte7wcxrpk1ShyLvJeuKj9SPHhzFre8cw2xhuBI3blDroiS6YPAfBWb89pjLAsGYcLu0ESK68EZK13kd142aj4vqlJOpsT7z/TNkyMxJTAjBgkqhkiG9w0BCRUxFgQUFlg7v6WyXxEzpyjdbZDMdNXLUmUwQTAxMA0GCWCGSAFlAwQCAQUABCDj0C3sDk+flXxr1yb58zDuItawNcKaqmTrgPqgnIzDpQQIFRa9c4F3ZM8CAggA"

const testAccPlatformHubCertificatePkcs12Password = "octopus-test"

// The thumbprints Octopus reads from the two test certificates, which it uses to
// address them and reports on every read.
const (
	testAccPlatformHubCertificatePemThumbprint    = "A27634CC4DB84DAC6079857C7A21B8B59F3EA6FD"
	testAccPlatformHubCertificatePkcs12Thumbprint = "16583BBFA5B25F1133A728DD6D90CC74D5CB5265"
)

func TestAccPlatformHubCertificateBasic(t *testing.T) {
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_certificate." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubCertificateConfig(name, name, name+" notes", testAccPlatformHubCertificatePem, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubCertificateExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "notes", name+" notes"),
					resource.TestCheckResourceAttr(resourceName, "certificate_data_format", "Pem"),
					resource.TestCheckResourceAttr(resourceName, "subject_common_name", "Octopus Labs Test Cert"),
					resource.TestCheckResourceAttr(resourceName, "subject_organization", "Octopus Labs"),
					resource.TestCheckResourceAttr(resourceName, "issuer_common_name", "Octopus Labs Test Cert"),
					resource.TestCheckResourceAttr(resourceName, "self_signed", "true"),
					resource.TestCheckResourceAttr(resourceName, "has_private_key", "false"),
					resource.TestCheckResourceAttr(resourceName, "is_expired", "false"),
					resource.TestCheckResourceAttr(resourceName, "signature_algorithm_name", "SHA-256withRSA"),
					resource.TestCheckResourceAttr(resourceName, "version", "3"),
					resource.TestCheckResourceAttr(resourceName, "thumbprint", testAccPlatformHubCertificatePemThumbprint),
					resource.TestMatchResourceAttr(resourceName, "id", regexp.MustCompile(`^Certificates-\d+$`)),
					// Octopus derives the slug from the name when the
					// configuration leaves it out.
					resource.TestMatchResourceAttr(resourceName, "slug", regexp.MustCompile(`^[\w-]+$`)),
					// Nothing is reported for the subject alternative names of a
					// certificate that has none.
					resource.TestCheckResourceAttr(resourceName, "subject_alternative_names.#", "0"),
				),
			},
			{
				// Octopus never reports the certificate or its password, so
				// an import carries the values it was given, which are the
				// ones state already holds for them.
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"certificate_data", "password"},
			},
		},
	})
}

// An encrypted PKCS#12 is stored with its password, which is what lets Octopus
// report that the certificate carries its private key.
func TestAccPlatformHubCertificateEncryptedPkcs12(t *testing.T) {
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_certificate." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubCertificateConfig(name, name, "", testAccPlatformHubCertificatePkcs12, testAccPlatformHubCertificatePkcs12Password),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubCertificateExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "certificate_data_format", "Pkcs12"),
					resource.TestCheckResourceAttr(resourceName, "has_private_key", "true"),
					resource.TestCheckResourceAttr(resourceName, "subject_common_name", "Octopus Labs EC Cert"),
					resource.TestCheckResourceAttr(resourceName, "thumbprint", testAccPlatformHubCertificatePkcs12Thumbprint),
					resource.TestCheckNoResourceAttr(resourceName, "notes"),
				),
			},
		},
	})
}

// A slug the configuration names is used as given, and survives a rename, which
// is how a certificate keeps the address it is known by.
func TestAccPlatformHubCertificateSlug(t *testing.T) {
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	slug := "signing-" + strings.ToLower(name)
	resourceName := "octopusdeploy_platform_hub_certificate." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubCertificateSlugConfig(name, name, slug, testAccPlatformHubCertificatePem),
				Check:  resource.TestCheckResourceAttr(resourceName, "slug", slug),
			},
			{
				Config: testAccPlatformHubCertificateSlugConfig(name, name+" renewed", slug, testAccPlatformHubCertificatePem),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name+" renewed"),
					resource.TestCheckResourceAttr(resourceName, "slug", slug),
				),
			},
		},
	})
}

// Renaming a certificate and changing its notes are both modify operations, so
// the certificate Octopus holds keeps the ID it was given.
func TestAccPlatformHubCertificateUpdate(t *testing.T) {
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_certificate." + name

	var id string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubCertificateConfig(name, name, "the first description", testAccPlatformHubCertificatePem, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubCertificateExists(resourceName),
					testAccCapturePlatformHubCertificateID(resourceName, &id),
				),
			},
			{
				Config: testAccPlatformHubCertificateConfig(name, name+" renewed", "another description", testAccPlatformHubCertificatePem, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubCertificateIDUnchanged(resourceName, &id),
					resource.TestCheckResourceAttr(resourceName, "name", name+" renewed"),
					resource.TestCheckResourceAttr(resourceName, "notes", "another description"),
					resource.TestCheckResourceAttr(resourceName, "thumbprint", testAccPlatformHubCertificatePemThumbprint),
				),
			},
			{
				// Notes are cleared rather than left behind, because
				// Octopus reads empty notes as a request to clear them.
				Config: testAccPlatformHubCertificateConfig(name, name+" renewed", "", testAccPlatformHubCertificatePem, ""),
				Check:  resource.TestCheckNoResourceAttr(resourceName, "notes"),
			},
		},
	})
}

// Octopus replaces the material of a Platform Hub certificate by creating a
// second certificate and linking it to the first, so this resource replaces
// itself instead, which leaves the old certificate deleted rather than orphaned.
func TestAccPlatformHubCertificateCertificateDataReplaces(t *testing.T) {
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_certificate." + name

	var id string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubCertificateConfig(name, name, "", testAccPlatformHubCertificatePem, ""),
				Check:  testAccCapturePlatformHubCertificateID(resourceName, &id),
			},
			{
				Config: testAccPlatformHubCertificateConfig(name, name, "", testAccPlatformHubCertificatePkcs12, testAccPlatformHubCertificatePkcs12Password),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubCertificateIDChanged(resourceName, &id),
					resource.TestCheckResourceAttr(resourceName, "certificate_data_format", "Pkcs12"),
					resource.TestCheckResourceAttr(resourceName, "has_private_key", "true"),
					resource.TestCheckResourceAttr(resourceName, "thumbprint", testAccPlatformHubCertificatePkcs12Thumbprint),
				),
			},
		},
	})
}

func TestAccPlatformHubCertificateValidatesAttributes(t *testing.T) {
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccPlatformHubCertificateConfig(name, "", "", testAccPlatformHubCertificatePem, ""),
				ExpectError: regexp.MustCompile(`(?i)string\s+length\s+must\s+be\s+at\s+least`),
			},
			{
				Config:      testAccPlatformHubCertificateConfig(name, name, strings.Repeat("n", schemas.PlatformHubCertificateNotesMaxLength+1), testAccPlatformHubCertificatePem, ""),
				ExpectError: regexp.MustCompile(`(?i)string\s+length\s+must\s+be\s+at\s+most`),
			},
			{
				// Octopus reads the certificate it is given before it stores
				// anything, so text that is neither a certificate nor the
				// base64 of one is refused.
				Config:      testAccPlatformHubCertificateConfig(name, name, "", "this is not a certificate", ""),
				ExpectError: regexp.MustCompile(`(?i)unable\s+to\s+parse\s+certificate`),
			},
			{
				// An encrypted PKCS#12 cannot be read without its password,
				// so Octopus refuses it rather than storing the key it
				// cannot open.
				Config:      testAccPlatformHubCertificateConfig(name, name, "", testAccPlatformHubCertificatePkcs12, ""),
				ExpectError: regexp.MustCompile(`(?i)missing\s+password`),
			},
		},
	})
}

func TestPlatformHubCertificatePaths(t *testing.T) {
	require.Equal(t, "/api/platformhub/certificates", platformHubCertificatesPath())
	require.Equal(t, "/api/platformhub/certificates/Certificates-1", platformHubCertificatePath("Certificates-1"))
	require.Equal(t, "/api/platformhub/certificates/Certificates-1/archive", platformHubCertificateArchivePath("Certificates-1"))
}

func TestPlatformHubCertificateCreateRequestFromPlan(t *testing.T) {
	plan := schemas.PlatformHubCertificateResourceModel{
		Name:            types.StringValue("Signing certificate"),
		Notes:           types.StringNull(),
		CertificateData: types.StringValue("-----BEGIN CERTIFICATE-----"),
		Password:        types.StringNull(),
	}

	request := platformHubCertificateCreateRequestFromPlan(plan)
	require.Equal(t, "Signing certificate", request.Name)
	require.Empty(t, request.Slug)
	require.Empty(t, request.Notes)
	require.True(t, request.CertificateData.HasValue)
	require.Equal(t, "-----BEGIN CERTIFICATE-----", request.CertificateData.NewValue)
	// A certificate that is not protected has no password property at all,
	// which is how Octopus is told to leave the password of a certificate
	// alone rather than to clear one.
	require.Nil(t, request.Password)

	plan.Slug = types.StringValue("signing-certificate")
	plan.Password = types.StringValue("a password")
	request = platformHubCertificateCreateRequestFromPlan(plan)
	require.Equal(t, "signing-certificate", request.Slug)
	require.NotNil(t, request.Password)
	require.True(t, request.Password.HasValue)
	require.Equal(t, "a password", request.Password.NewValue)
}

func TestPlatformHubCertificateModifyRequestFromPlan(t *testing.T) {
	plan := schemas.PlatformHubCertificateResourceModel{
		Name:  types.StringValue("Signing certificate"),
		Slug:  types.StringValue("signing-certificate"),
		Notes: types.StringValue("renewed"),
	}
	plan.ID = types.StringValue("Certificates-1")

	request := platformHubCertificateModifyRequestFromPlan(plan)
	require.Equal(t, "Certificates-1", request.ID)
	require.Equal(t, "Signing certificate", request.Name)
	require.NotNil(t, request.Slug)
	require.Equal(t, "signing-certificate", *request.Slug)
	require.NotNil(t, request.Notes)
	require.Equal(t, "renewed", *request.Notes)

	// Notes that the configuration has stopped naming are sent empty, which
	// clears them, while a slug Octopus has not derived yet is left out so
	// that it keeps the one it has.
	plan.Notes = types.StringNull()
	plan.Slug = types.StringUnknown()
	request = platformHubCertificateModifyRequestFromPlan(plan)
	require.Nil(t, request.Slug)
	require.NotNil(t, request.Notes)
	require.Empty(t, *request.Notes)

	// An empty slug is left out too: ChangeSlug keeps the stored slug when it
	// is given an empty one, so sending it would end the apply with an
	// inconsistent result. The schema validator refuses an empty slug while
	// planning; this is the belt to those braces.
	plan.Slug = types.StringValue("")
	request = platformHubCertificateModifyRequestFromPlan(plan)
	require.Nil(t, request.Slug)
}

func TestFlattenPlatformHubCertificate(t *testing.T) {
	certificate := &platformHubCertificate{
		ID:                       "Certificates-1",
		Name:                     "Signing certificate",
		Slug:                     "signing-certificate",
		Notes:                    "used by the signing step",
		CertificateDataFormat:    "Pkcs12",
		HasPrivateKey:            true,
		IsExpired:                false,
		IssuerCommonName:         "Octopus Labs",
		IssuerDistinguishedName:  "CN=Octopus Labs",
		IssuerOrganization:       "Octopus Labs",
		NotAfter:                 "2036-12-18T03:10:02.000+00:00",
		NotBefore:                "2026-12-21T03:10:02.000+00:00",
		SelfSigned:               true,
		SerialNumber:             "1A3F1ECB804A",
		SignatureAlgorithmName:   "SHA-256withRSA",
		SubjectAlternativeNames:  []string{"signing.example.com"},
		SubjectCommonName:        "Signing",
		SubjectDistinguishedName: "CN=Signing",
		SubjectOrganization:      "Octopus Labs",
		Thumbprint:               "16583BBFA5B25F1133A728DD6D90CC74D5CB5265",
		Version:                  3,
	}

	model := schemas.PlatformHubCertificateResourceModel{
		// The certificate and its password are what the configuration
		// supplied, because Octopus reports neither.
		CertificateData: types.StringValue("MIIETAIBAzCCBAIGCSqGSIb3DQEHAaCCA/MEggPv"),
		Password:        types.StringValue("octopus-test"),
	}
	flattenPlatformHubCertificate(certificate, &model)

	require.Equal(t, "Certificates-1", model.ID.ValueString())
	require.Equal(t, "Signing certificate", model.Name.ValueString())
	require.Equal(t, "signing-certificate", model.Slug.ValueString())
	require.Equal(t, "used by the signing step", model.Notes.ValueString())
	require.Equal(t, "Pkcs12", model.CertificateDataFormat.ValueString())
	require.True(t, model.HasPrivateKey.ValueBool())
	require.False(t, model.IsExpired.ValueBool())
	require.Equal(t, "SHA-256withRSA", model.SignatureAlgorithmName.ValueString())
	require.Equal(t, "16583BBFA5B25F1133A728DD6D90CC74D5CB5265", model.Thumbprint.ValueString())
	require.Equal(t, int64(3), model.Version.ValueInt64())
	require.Equal(t, "MIIETAIBAzCCBAIGCSqGSIb3DQEHAaCCA/MEggPv", model.CertificateData.ValueString())
	require.Equal(t, "octopus-test", model.Password.ValueString())
	// A certificate that has not been archived reports no date, which is held
	// as null rather than as an empty string.
	require.True(t, model.Archived.IsNull())
	require.Len(t, model.SubjectAlternativeNames.Elements(), 1)
}

func TestFlattenPlatformHubCertificateForDataSource(t *testing.T) {
	value, diags := flattenPlatformHubCertificateForDataSource(&platformHubCertificate{
		ID:                    "Certificates-1",
		Name:                  "Signing certificate",
		Slug:                  "signing-certificate",
		CertificateDataFormat: "Pem",
		SubjectCommonName:     "Signing",
		Thumbprint:            "A27634CC4DB84DAC6079857C7A21B8B59F3EA6FD",
		Version:               3,
	})
	require.False(t, diags.HasError())

	object, ok := value.(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("Certificates-1"), object.Attributes()["id"])
	require.Equal(t, types.StringValue("Signing certificate"), object.Attributes()["name"])
	require.Equal(t, types.BoolValue(false), object.Attributes()["has_private_key"])
	require.Equal(t, types.Int64Value(3), object.Attributes()["version"])
	require.True(t, object.Attributes()["notes"].IsNull())
	require.True(t, object.Attributes()["archived"].IsNull())
}

func TestFilterPlatformHubCertificates(t *testing.T) {
	certificates := []*platformHubCertificate{
		{ID: "Certificates-1", Name: "Signing certificate"},
		{ID: "Certificates-2", Name: "signing certificate archive"},
		{ID: "Certificates-3", Name: "Renewal certificate"},
	}

	require.Len(t, filterPlatformHubCertificates(certificates, nil, "", ""), 3)

	// The name is an exact match, which is what the endpoint does not do: it
	// answers with every certificate whose name, subject or thumbprint
	// contains the value it is given.
	exact := filterPlatformHubCertificates(certificates, nil, "Signing certificate", "")
	require.Len(t, exact, 1)
	require.Equal(t, "Certificates-1", exact[0].ID)

	partial := filterPlatformHubCertificates(certificates, nil, "", "signing")
	require.Len(t, partial, 2)

	byID := filterPlatformHubCertificates(certificates, []string{"Certificates-2", "Certificates-99"}, "", "")
	require.Len(t, byID, 1)
	require.Equal(t, "Certificates-2", byID[0].ID)

	require.Empty(t, filterPlatformHubCertificates(certificates, nil, "missing", ""))
}

func TestPagePlatformHubCertificates(t *testing.T) {
	certificates := []*platformHubCertificate{
		{ID: "Certificates-1"},
		{ID: "Certificates-2"},
		{ID: "Certificates-3"},
	}

	require.Len(t, pagePlatformHubCertificates(certificates, 0, 0), 3)
	require.Len(t, pagePlatformHubCertificates(certificates, 1, 0), 2)
	require.Len(t, pagePlatformHubCertificates(certificates, 0, 2), 2)
	require.Len(t, pagePlatformHubCertificates(certificates, 2, 2), 1)
	require.Empty(t, pagePlatformHubCertificates(certificates, 5, 2))
}

func testAccCheckPlatformHubCertificateExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		certificate, err := getPlatformHubCertificate(octoClient, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving Platform Hub certificate: %s", err)
		}

		if certificate == nil {
			return fmt.Errorf("no Platform Hub certificate with the ID %s", rs.Primary.ID)
		}

		return nil
	}
}

func testAccCapturePlatformHubCertificateID(name string, id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		*id = rs.Primary.ID
		return nil
	}
}

func testAccCheckPlatformHubCertificateIDUnchanged(name string, id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID != *id {
			return fmt.Errorf("the Platform Hub certificate %s should have been modified rather than replaced", *id)
		}

		return nil
	}
}

func testAccCheckPlatformHubCertificateIDChanged(name string, id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == *id {
			return fmt.Errorf("the Platform Hub certificate %s should have been replaced", *id)
		}

		return nil
	}
}

// testAccPlatformHubCertificateConfig writes a certificate whose data is quoted,
// which is how the base64 of a PKCS#12 is written. The PEM text of a certificate
// spans several lines, and a quoted HCL string carries them as escapes, so both
// forms are written the same way here.
func testAccPlatformHubCertificateConfig(resourceID string, name string, notes string, certificateData string, password string) string {
	attributes := fmt.Sprintf(`
  name             = %q
  certificate_data = %q
`, name, certificateData)

	if notes != "" {
		attributes += fmt.Sprintf("  notes            = %q\n", notes)
	}

	if password != "" {
		attributes += fmt.Sprintf("  password         = %q\n", password)
	}

	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_certificate" "%s" {%s}
`, resourceID, attributes)
}

func testAccPlatformHubCertificateSlugConfig(resourceID string, name string, slug string, certificateData string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_certificate" "%s" {
  name             = %q
  slug             = %q
  certificate_data = %q
}
`, resourceID, name, slug, certificateData)
}
