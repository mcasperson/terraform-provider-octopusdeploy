package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type platformHubCertificateResource struct {
	*Config
}

var _ resource.Resource = &platformHubCertificateResource{}
var _ resource.ResourceWithImportState = &platformHubCertificateResource{}

func NewPlatformHubCertificateResource() resource.Resource {
	return &platformHubCertificateResource{}
}

func (r *platformHubCertificateResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubCertificateResourceName)
}

func (r *platformHubCertificateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubCertificateSchema{}.GetResourceSchema()
}

func (r *platformHubCertificateResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState takes the ID Octopus gave the certificate. The imported state
// carries no certificate or password because Octopus never reports either, which
// is why the acceptance tests exclude them when they compare an import with the
// state a create produced.
func (r *platformHubCertificateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *platformHubCertificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.PlatformHubCertificateResourceDescription)

	var plan schemas.PlatformHubCertificateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	certificate, err := createPlatformHubCertificate(r.Client, platformHubCertificateCreateRequestFromPlan(plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create Platform Hub certificate", err.Error())
		return
	}

	state := schemas.PlatformHubCertificateResourceModel{
		CertificateData: plan.CertificateData,
		Password:        plan.Password,
	}
	flattenPlatformHubCertificate(certificate, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *platformHubCertificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubCertificateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	certificate, err := getPlatformHubCertificate(r.Client, state.GetID())
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load Platform Hub certificate", err.Error())
		return
	}

	// The certificate and its password are carried over from the state because
	// Octopus reports that a certificate has them without reporting what they are.
	refreshed := schemas.PlatformHubCertificateResourceModel{
		CertificateData: state.CertificateData,
		Password:        state.Password,
	}
	flattenPlatformHubCertificate(certificate, &refreshed)

	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *platformHubCertificateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.PlatformHubCertificateResourceDescription)

	var plan schemas.PlatformHubCertificateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	certificate, err := updatePlatformHubCertificate(r.Client, plan.GetID(), platformHubCertificateModifyRequestFromPlan(plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to update Platform Hub certificate", err.Error())
		return
	}

	state := schemas.PlatformHubCertificateResourceModel{
		CertificateData: plan.CertificateData,
		Password:        plan.Password,
	}
	flattenPlatformHubCertificate(certificate, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *platformHubCertificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.PlatformHubCertificateResourceDescription)

	var state schemas.PlatformHubCertificateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deletePlatformHubCertificate(r.Client, state.GetID()); err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			return
		}

		resp.Diagnostics.AddError("unable to delete Platform Hub certificate", err.Error())
	}
}

// platformHubCertificate is the PlatformHubCertificateResource the Platform Hub
// certificate endpoints answer with. Certificates are system wide, so unlike
// most Octopus documents one belongs to no space. The certificate and its
// password are left out because Octopus reports only whether a certificate has
// them, never what they are.
type platformHubCertificate struct {
	ID                       string   `json:"Id"`
	Name                     string   `json:"Name"`
	Slug                     string   `json:"Slug"`
	Notes                    string   `json:"Notes"`
	Archived                 string   `json:"Archived"`
	ReplacedBy               string   `json:"ReplacedBy"`
	CertificateDataFormat    string   `json:"CertificateDataFormat"`
	HasPrivateKey            bool     `json:"HasPrivateKey"`
	IsExpired                bool     `json:"IsExpired"`
	IssuerCommonName         string   `json:"IssuerCommonName"`
	IssuerDistinguishedName  string   `json:"IssuerDistinguishedName"`
	IssuerOrganization       string   `json:"IssuerOrganization"`
	NotAfter                 string   `json:"NotAfter"`
	NotBefore                string   `json:"NotBefore"`
	SelfSigned               bool     `json:"SelfSigned"`
	SerialNumber             string   `json:"SerialNumber"`
	SignatureAlgorithmName   string   `json:"SignatureAlgorithmName"`
	SubjectAlternativeNames  []string `json:"SubjectAlternativeNames"`
	SubjectCommonName        string   `json:"SubjectCommonName"`
	SubjectDistinguishedName string   `json:"SubjectDistinguishedName"`
	SubjectOrganization      string   `json:"SubjectOrganization"`
	Thumbprint               string   `json:"Thumbprint"`
	Version                  int64    `json:"Version"`
}

// platformHubSensitiveValue is how the Platform Hub endpoints take a value they
// never give back. HasValue is the action Octopus performs: it stores NewValue
// when HasValue is true and clears what it holds when HasValue is false, so a
// password is sent only when there is one to store.
type platformHubSensitiveValue struct {
	HasValue bool   `json:"HasValue"`
	NewValue string `json:"NewValue,omitempty"`
}

// platformHubCertificateCreateRequest is the body the create endpoint accepts.
// The slug is omitted when the configuration leaves it out so that Octopus
// derives it from the name, and an empty one would ask Octopus to derive a slug
// from nothing.
type platformHubCertificateCreateRequest struct {
	Name            string                     `json:"Name"`
	Slug            string                     `json:"Slug,omitempty"`
	Notes           string                     `json:"Notes"`
	CertificateData *platformHubSensitiveValue `json:"CertificateData"`
	Password        *platformHubSensitiveValue `json:"Password,omitempty"`
}

// platformHubCertificateModifyRequest is the body the modify endpoint accepts.
// It changes nothing but the name, the slug and the notes: replacing the
// certificate itself is a separate endpoint that answers with a new certificate
// which Octopus links to the one it replaces, so this resource replaces itself
// instead and leaves the old certificate to be deleted.
//
// The slug and the notes are pointers because Octopus reads a missing property
// as "leave this alone" and an empty one as "clear this", which is what a
// configuration that has stopped naming a slug or describing a certificate asks
// for.
type platformHubCertificateModifyRequest struct {
	ID    string  `json:"Id"`
	Name  string  `json:"Name"`
	Slug  *string `json:"Slug,omitempty"`
	Notes *string `json:"Notes,omitempty"`
}

func platformHubCertificatesPath() string {
	return "/api/platformhub/certificates"
}

// platformHubCertificatePath addresses one certificate. Octopus allocates both
// the ID and the thumbprint, and the read and delete endpoints accept either, so
// neither needs escaping.
func platformHubCertificatePath(id string) string {
	return fmt.Sprintf("%s/%s", platformHubCertificatesPath(), id)
}

func platformHubCertificateArchivePath(id string) string {
	return fmt.Sprintf("%s/archive", platformHubCertificatePath(id))
}

func createPlatformHubCertificate(client newclient.Client, request *platformHubCertificateCreateRequest) (*platformHubCertificate, error) {
	return newclient.Post[platformHubCertificate](client.HttpSession(), platformHubCertificatesPath(), request)
}

func getPlatformHubCertificate(client newclient.Client, id string) (*platformHubCertificate, error) {
	return newclient.Get[platformHubCertificate](client.HttpSession(), platformHubCertificatePath(id))
}

func updatePlatformHubCertificate(client newclient.Client, id string, request *platformHubCertificateModifyRequest) (*platformHubCertificate, error) {
	return newclient.Put[platformHubCertificate](client.HttpSession(), platformHubCertificatePath(id), request)
}

// archivePlatformHubCertificate archives a certificate, which is the step
// Octopus insists on before it will delete one. The endpoint answers with an
// empty resource, so the response is not read.
func archivePlatformHubCertificate(client newclient.Client, id string) error {
	_, err := newclient.Post[map[string]any](client.HttpSession(), platformHubCertificateArchivePath(id), map[string]any{})
	return err
}

func deletePlatformHubCertificateByID(client newclient.Client, id string) error {
	return newclient.Delete(client.HttpSession(), platformHubCertificatePath(id))
}

// platformHubCertificateCopies answers the archived copies Octopus made when a
// certificate was replaced through the replace endpoint: the ones whose
// ReplacedBy names the live certificate. The endpoint answers archived
// certificates only when the archived filter says so.
func platformHubCertificateCopies(client newclient.Client, id string) ([]*platformHubCertificate, error) {
	path := fmt.Sprintf("%s?skip=0&take=%d&archived=true", platformHubCertificatesPath(), math.MaxInt32)

	response, err := newclient.Get[resources.Resources[*platformHubCertificate]](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	var copies []*platformHubCertificate
	for _, certificate := range response.Items {
		if certificate.ReplacedBy == id || strings.HasPrefix(certificate.ID, id+"-r-") {
			copies = append(copies, certificate)
		}
	}

	return copies, nil
}

// deletePlatformHubCertificate removes a certificate and the archived copies it
// left behind. Octopus refuses to delete a Platform Hub certificate that has
// not been archived, so the certificate is read first and archived when it is
// not archived yet; a certificate Octopus no longer holds is not an error here
// because Terraform calls delete for a resource that another process has
// already removed.
//
// The copies are deleted first: while one exists, Octopus answers a delete of
// the live certificate by putting the replaced certificate back under the same
// ID, which would leave the resource orphaned in Octopus. A copy that is made
// between the two steps comes back, so the whole sequence is repeated.
func deletePlatformHubCertificate(client newclient.Client, id string) error {
	for attempt := 0; attempt < 3; attempt++ {
		certificate, err := getPlatformHubCertificate(client, id)
		if err != nil {
			if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
				return nil
			}

			return err
		}

		copies, err := platformHubCertificateCopies(client, id)
		if err != nil {
			return err
		}

		for _, replaced := range copies {
			if err := deletePlatformHubCertificateByID(client, replaced.ID); err != nil {
				if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
					continue
				}

				return err
			}
		}

		if certificate.Archived == "" {
			if err := archivePlatformHubCertificate(client, id); err != nil {
				return err
			}
		}

		if err := deletePlatformHubCertificateByID(client, id); err != nil {
			return err
		}

		if _, err := getPlatformHubCertificate(client, id); err != nil {
			if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
				return nil
			}

			return err
		}
	}

	return fmt.Errorf("Octopus still holds the certificate %s, because somebody replaces it at the same time", id)
}

func platformHubCertificateCreateRequestFromPlan(plan schemas.PlatformHubCertificateResourceModel) *platformHubCertificateCreateRequest {
	request := &platformHubCertificateCreateRequest{
		Name:            plan.Name.ValueString(),
		Slug:            plan.Slug.ValueString(),
		Notes:           plan.Notes.ValueString(),
		CertificateData: &platformHubSensitiveValue{HasValue: true, NewValue: plan.CertificateData.ValueString()},
	}

	if !plan.Password.IsNull() && !plan.Password.IsUnknown() && plan.Password.ValueString() != "" {
		request.Password = &platformHubSensitiveValue{HasValue: true, NewValue: plan.Password.ValueString()}
	}

	return request
}

// platformHubCertificateModifyRequestFromPlan describes the name, the slug and
// the notes the plan asks for. A slug that is still unknown - which happens only
// where Octopus has not derived one yet - is left out so that Octopus keeps the
// one the certificate already has, while notes are always sent because Octopus
// reads a missing notes property as "leave this alone" and an empty one as "clear
// this", which is what a configuration that has stopped describing the
// certificate asks for. An empty slug is left out for the same reason Octopus
// keeps an unknown one: ChangeSlug ignores an empty slug, so sending one would
// end the apply with an inconsistent result. The schema validator refuses an
// empty slug while planning; this is the belt to those braces.
func platformHubCertificateModifyRequestFromPlan(plan schemas.PlatformHubCertificateResourceModel) *platformHubCertificateModifyRequest {
	notes := plan.Notes.ValueString()
	request := &platformHubCertificateModifyRequest{
		ID:    plan.GetID(),
		Name:  plan.Name.ValueString(),
		Notes: &notes,
	}

	if !plan.Slug.IsNull() && !plan.Slug.IsUnknown() && plan.Slug.ValueString() != "" {
		slug := plan.Slug.ValueString()
		request.Slug = &slug
	}

	return request
}

// platformHubCertificateString reports an absent property as null. Octopus
// answers with null for the certificate properties it does not hold, and a
// configuration that leaves an attribute out holds null either way.
func platformHubCertificateString(value string) types.String {
	if value == "" {
		return types.StringNull()
	}

	return types.StringValue(value)
}

// platformHubCertificateTimeLayout is how Octopus writes these timestamps, which
// for UTC ends in "+00:00" rather than "Z".
const platformHubCertificateTimeLayout = "2006-01-02T15:04:05.000-07:00"

// platformHubCertificateTime answers a certificate timestamp in UTC. Octopus
// answers the same instant in UTC when a certificate is created, but in the
// server's own time zone when it is read back, so without this the value would
// change on the first refresh and an import would not match the state the
// create wrote. A value that does not parse is kept as Octopus sent it.
func platformHubCertificateTime(value string) types.String {
	if value == "" {
		return types.StringNull()
	}

	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return types.StringValue(value)
	}

	return types.StringValue(parsed.UTC().Format(platformHubCertificateTimeLayout))
}

// flattenPlatformHubCertificate copies a certificate read from the API into a
// Terraform model. The certificate and its password are left as the model has
// them because Octopus does not report them.
func flattenPlatformHubCertificate(certificate *platformHubCertificate, model *schemas.PlatformHubCertificateResourceModel) {
	model.ID = types.StringValue(certificate.ID)
	model.Name = types.StringValue(certificate.Name)
	model.Slug = platformHubCertificateString(certificate.Slug)
	model.Notes = platformHubCertificateString(certificate.Notes)
	model.Archived = platformHubCertificateTime(certificate.Archived)
	model.CertificateDataFormat = platformHubCertificateString(certificate.CertificateDataFormat)
	model.HasPrivateKey = types.BoolValue(certificate.HasPrivateKey)
	model.IsExpired = types.BoolValue(certificate.IsExpired)
	model.IssuerCommonName = platformHubCertificateString(certificate.IssuerCommonName)
	model.IssuerDistinguishedName = platformHubCertificateString(certificate.IssuerDistinguishedName)
	model.IssuerOrganization = platformHubCertificateString(certificate.IssuerOrganization)
	model.NotAfter = platformHubCertificateTime(certificate.NotAfter)
	model.NotBefore = platformHubCertificateTime(certificate.NotBefore)
	model.SelfSigned = types.BoolValue(certificate.SelfSigned)
	model.SerialNumber = platformHubCertificateString(certificate.SerialNumber)
	model.SignatureAlgorithmName = platformHubCertificateString(certificate.SignatureAlgorithmName)
	model.SubjectAlternativeNames = util.FlattenStringList(certificate.SubjectAlternativeNames)
	model.SubjectCommonName = platformHubCertificateString(certificate.SubjectCommonName)
	model.SubjectDistinguishedName = platformHubCertificateString(certificate.SubjectDistinguishedName)
	model.SubjectOrganization = platformHubCertificateString(certificate.SubjectOrganization)
	model.Thumbprint = platformHubCertificateString(certificate.Thumbprint)
	model.Version = types.Int64Value(certificate.Version)
}

func flattenPlatformHubCertificateForDataSource(certificate *platformHubCertificate) (attr.Value, diag.Diagnostics) {
	value, diags := types.ObjectValue(schemas.PlatformHubCertificateObjectType(), map[string]attr.Value{
		"archived":                   platformHubCertificateTime(certificate.Archived),
		"certificate_data_format":    platformHubCertificateString(certificate.CertificateDataFormat),
		"has_private_key":            types.BoolValue(certificate.HasPrivateKey),
		"id":                         types.StringValue(certificate.ID),
		"is_expired":                 types.BoolValue(certificate.IsExpired),
		"issuer_common_name":         platformHubCertificateString(certificate.IssuerCommonName),
		"issuer_distinguished_name":  platformHubCertificateString(certificate.IssuerDistinguishedName),
		"issuer_organization":        platformHubCertificateString(certificate.IssuerOrganization),
		"name":                       types.StringValue(certificate.Name),
		"not_after":                  platformHubCertificateTime(certificate.NotAfter),
		"not_before":                 platformHubCertificateTime(certificate.NotBefore),
		"notes":                      platformHubCertificateString(certificate.Notes),
		"self_signed":                types.BoolValue(certificate.SelfSigned),
		"serial_number":              platformHubCertificateString(certificate.SerialNumber),
		"signature_algorithm_name":   platformHubCertificateString(certificate.SignatureAlgorithmName),
		"slug":                       platformHubCertificateString(certificate.Slug),
		"subject_alternative_names":  util.FlattenStringList(certificate.SubjectAlternativeNames),
		"subject_common_name":        platformHubCertificateString(certificate.SubjectCommonName),
		"subject_distinguished_name": platformHubCertificateString(certificate.SubjectDistinguishedName),
		"subject_organization":       platformHubCertificateString(certificate.SubjectOrganization),
		"thumbprint":                 platformHubCertificateString(certificate.Thumbprint),
		"version":                    types.Int64Value(certificate.Version),
	})

	return value, diags
}
