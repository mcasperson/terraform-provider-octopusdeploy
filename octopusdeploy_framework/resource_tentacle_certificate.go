package octopusdeploy_framework

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"software.sslmate.com/src/go-pkcs12"
	"strings"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type tentacleCertificateResource struct {
	*Config
}

func NewTentacleCertificateResource() resource.Resource {
	return &tentacleCertificateResource{}
}

func (t *tentacleCertificateResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("tentacle_certificate")
}

func (t *tentacleCertificateResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.GetTentacleCertificateSchema()
}

func (t *tentacleCertificateResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	t.Config = ResourceConfiguration(req, resp)
}

func (t *tentacleCertificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.TentacleCertificateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	certificate, thumbprint, err := generateCertificate("Octopus Tentacle")

	if err != nil {
		resp.Diagnostics.AddError("cannot generate tentacle", err.Error())
		return
	}

	plan.Base64 = types.StringValue(certificate)
	plan.Thumbprint = types.StringValue(thumbprint)
	generatedID, err := internal.GenerateRandomCryptoString(20)
	if err != nil {
		resp.Diagnostics.AddError("cannot generate tentacle certificate ID", err.Error())
		return
	}
	plan.ID = types.StringValue(generatedID)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

}

// Read preserves the state as-is: the certificate is generated locally and
// stored only in state, so there is nothing to re-fetch from Octopus. The
// state must still be written back, otherwise refresh drops the resource.
func (t *tentacleCertificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data schemas.TentacleCertificateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Delete has nothing to remove server-side: the certificate only exists in
// Terraform state. Terraform removes it from state once Delete returns.
func (t *tentacleCertificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
}

// Update is unreachable in practice (the only configurable attribute,
// dependencies, requires replacement), but must still write state if called:
// returning without setting state fails the apply as inconsistent.
func (r *tentacleCertificateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.TentacleCertificateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state schemas.TentacleCertificateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Keep the generated values from state; only dependencies can change.
	plan.ID = state.ID
	plan.Base64 = state.Base64
	plan.Thumbprint = state.Thumbprint
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func generateCertificate(fullName string) (string, string, error) {
	random := rand.Reader

	privateKey, err := rsa.GenerateKey(random, 2048)
	if err != nil {
		return "", "", err
	}

	serialNumber, err := internal.GenerateRandomSerialNumber()
	if err != nil {
		return "", "", err
	}
	template := x509.Certificate{
		SerialNumber: &serialNumber,
		Subject: pkix.Name{
			CommonName: fullName,
		},
		Issuer: pkix.Name{
			CommonName: fullName,
		},
		NotBefore: time.Now().AddDate(0, 0, -1),
		NotAfter:  time.Now().AddDate(100, 0, 0),
		KeyUsage:  x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		// The certificate is presented both ways: a listening Tentacle serves
		// it, and a polling Tentacle presents it as a client certificate.
		// ServerAuth alone leaves the client use unusable in strict TLS stacks.
		ExtKeyUsage: []x509.ExtKeyUsage{
			x509.ExtKeyUsageServerAuth,
			x509.ExtKeyUsageClientAuth,
		},
		IsCA:                  false,
		BasicConstraintsValid: true,
	}

	certBytes, err := x509.CreateCertificate(random, &template, &template, &privateKey.PublicKey, privateKey)
	if err != nil {
		return "", "", err
	}

	parsedCert, err := x509.ParseCertificate(certBytes)
	if err != nil {
		return "", "", err
	}
	pkcs12Bytes, err := pkcs12.Passwordless.Encode(privateKey, parsedCert, nil, "")
	if err != nil {
		return "", "", err
	}

	pkcs12Base64 := base64.StdEncoding.EncodeToString(pkcs12Bytes)

	thumbprint := sha1.Sum(certBytes)
	thumbprintStr := strings.ToUpper(hex.EncodeToString(thumbprint[:]))

	return pkcs12Base64, thumbprintStr, nil
}
