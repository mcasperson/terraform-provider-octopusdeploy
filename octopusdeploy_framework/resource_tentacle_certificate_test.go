package octopusdeploy_framework

import (
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
	"software.sslmate.com/src/go-pkcs12"
)

// The certificate is used both as a server certificate (listening Tentacle)
// and as a client certificate (polling Tentacle), so both extended key
// usages must be present, the serial must be positive (RFC 5280), and the
// reported thumbprint must be the SHA1 of the DER certificate in the PFX.
func TestGenerateCertificate(t *testing.T) {
	t.Parallel()
	for i := 0; i < 10; i++ {
		base64Cert, thumbprint, err := generateCertificate("Octopus Tentacle")
		require.NoError(t, err)
		require.Len(t, thumbprint, 40)
		require.Equal(t, strings.ToUpper(thumbprint), thumbprint)

		raw, err := base64.StdEncoding.DecodeString(base64Cert)
		require.NoError(t, err)
		key, cert, err := pkcs12.Decode(raw, "")
		require.NoError(t, err)
		require.NotNil(t, key)
		require.Positive(t, cert.SerialNumber.Sign())
		require.Contains(t, cert.ExtKeyUsage, x509.ExtKeyUsageServerAuth)
		require.Contains(t, cert.ExtKeyUsage, x509.ExtKeyUsageClientAuth)
		require.False(t, cert.IsCA)
		rsaKey, ok := cert.PublicKey.(*rsa.PublicKey)
		require.True(t, ok)
		require.Equal(t, 2048, rsaKey.N.BitLen())

		sum := sha1.Sum(cert.Raw)
		require.Equal(t, strings.ToUpper(hex.EncodeToString(sum[:])), thumbprint)
	}
}

func TestAccOctopusDeployTentacleCertificate(t *testing.T) {
	t.Parallel()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `resource "octopusdeploy_tentacle_certificate" "test" {}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("octopusdeploy_tentacle_certificate.test", "id"),
					resource.TestCheckResourceAttrSet("octopusdeploy_tentacle_certificate.test", "base64"),
					resource.TestCheckResourceAttrSet("octopusdeploy_tentacle_certificate.test", "thumbprint"),
					resource.TestCheckResourceAttrWith("octopusdeploy_tentacle_certificate.test", "thumbprint", func(v string) error {
						require.Len(t, v, 40)
						return nil
					}),
				),
			},
			{
				// Refresh must keep the resource (Read writes state back)
				// and a dependency change must replace it.
				Config: `resource "octopusdeploy_tentacle_certificate" "test" {
					dependencies = { "trigger" = "one" }
				}`,
				Check: resource.TestCheckResourceAttrSet("octopusdeploy_tentacle_certificate.test", "thumbprint"),
			},
			{
				Config: `resource "octopusdeploy_tentacle_certificate" "test" {
					dependencies = { "trigger" = "two" }
				}`,
			},
		},
	})
}
