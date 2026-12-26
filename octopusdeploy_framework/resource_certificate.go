package octopusdeploy_framework

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/certificates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type certificateResource struct {
	*Config
}

func NewCertificateResource() resource.Resource {
	return &certificateResource{}
}

var (
	_ resource.ResourceWithImportState = &certificateResource{}
	_ resource.ResourceWithModifyPlan  = &certificateResource{}
)

func (r *certificateResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("certificate")
}

func (r *certificateResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.CertificateSchema{}.GetResourceSchema()
}

func (r *certificateResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *certificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config schemas.CertificateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating certificate", map[string]interface{}{
		"name": plan.Name.ValueString(),
	})

	certificate := expandCertificate(plan)
	if err := checkUntenantedCertificate(certificate); err != nil {
		resp.Diagnostics.AddError("Error creating certificate", err.Error())
		return
	}
	createdCertificate, err := certificates.Add(r.Config.Client, certificate)
	if err != nil {
		resp.Diagnostics.AddError("Error creating certificate", err.Error())
		return
	}

	state := flattenCertificate(createdCertificate, plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(checkCertificateIdentity(config, state)...)
}

func (r *certificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.CertificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	certificate, err := certificates.GetByID(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "certificateResource"); err != nil {
			resp.Diagnostics.AddError("unable to load certificate", err.Error())
		}
		return
	}

	// Only an import has a state without a name.
	if state.Name.IsNull() && certificate.ReplacedBy != "" {
		resp.Diagnostics.AddError("The certificate is an archived copy",
			fmt.Sprintf("Octopus made %s when the certificate %s was replaced, and never changes the certificate of a copy. Import %[2]s instead.", certificate.GetID(), certificate.ReplacedBy))
		return
	}

	newState := flattenCertificate(certificate, state)
	if holdsAnotherCertificate(state, certificate) {
		// Forgetting the certificate makes the next plan write the configured one again.
		newState.CertificateData = types.StringNull()
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *certificateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config schemas.CertificateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The update replaces the limits. What the configuration leaves out is sent back as
	// Octopus holds it now, not as it was in the plan.
	spaceID, id := state.SpaceID.ValueString(), state.ID.ValueString()
	current, err := certificates.GetByID(r.Client, spaceID, id)
	if err != nil {
		resp.Diagnostics.AddError("Error updating certificate", err.Error())
		return
	}

	certificate := expandCertificate(plan)
	// This request ignores the certificate, so its private key is not sent.
	certificate.CertificateData, certificate.Password = nil, nil
	keepUnnamedCertificateLimits(config, certificate, current)
	if err := checkUntenantedCertificate(certificate); err != nil {
		resp.Diagnostics.AddError("Error updating certificate", err.Error())
		return
	}

	// The limits are written first, so that the copy Octopus makes of a replaced certificate
	// has the new ones. Otherwise an environment that is no longer used cannot be deleted.
	request := newclient.NewUpdateRequest(certificate)
	if !config.Notes.IsNull() && plan.Notes.ValueString() == "" {
		request.Clear("Notes")
	}
	updated, err := newclient.Update[certificates.CertificateResource](r.Client, certificatesTemplate, spaceID, id, request)
	if err != nil {
		resp.Diagnostics.AddError("Error updating certificate", err.Error())
		return
	}

	replaces := writesCertificateData(plan, state)
	if replaces {
		// If the replacement fails, the state says that Octopus holds the old certificate.
		partial := flattenCertificate(updated, plan)
		partial.CertificateData, partial.Password = state.CertificateData, state.Password
		resp.Diagnostics.Append(resp.State.Set(ctx, partial)...)

		if updated.Archived != "" {
			if err := unarchiveCertificate(r.Client, spaceID, id); err != nil {
				resp.Diagnostics.AddError("Error replacing certificate", fmt.Sprintf("The certificate %s is archived, and Octopus only replaces it when it is not. Unarchiving it failed: %s", id, err))
				return
			}
		}
		if err := replaceCertificate(r.Client, spaceID, id, plan); err != nil {
			resp.Diagnostics.AddError("Error replacing certificate", err.Error())
			return
		}
		// Octopus answers the certificate that was replaced.
		if updated, err = certificates.GetByID(r.Client, spaceID, id); err != nil {
			resp.Diagnostics.AddError("Error reading the replaced certificate", err.Error())
			return
		}
	} else if !plan.Password.Equal(state.Password) {
		resp.Diagnostics.AddWarning("The password was not sent to Octopus",
			"Octopus only takes a password together with a certificate, and Terraform has none for this resource, for example because of ignore_changes = [certificate_data] after an import.")
	}

	answer := flattenCertificate(updated, plan)
	answerPlannedCertificate(config, plan, &answer)
	resp.Diagnostics.Append(resp.State.Set(ctx, answer)...)
	resp.Diagnostics.Append(checkCertificateIdentity(config, answer)...)
	r.warnAboutCopiesInRemovedLimits(certificate, current, spaceID, id, &resp.Diagnostics)
}

func (r *certificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.CertificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deleteCertificateAndCopies(ctx, r.Client, state.SpaceID.ValueString(), state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting certificate", err.Error())
	}
}

// ImportState accepts the ID of a certificate in the provider's space, or <space-id>:<certificate-id>.
func (*certificateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFromTriggerSpace(ctx, req, resp, "id", "CertificateId", "Certificates-1")
}

// replaceableCertificateData puts the certificate data into the form Octopus's
// replace endpoint accepts. The create endpoint base64-encodes PEM text for the
// client (CertificateInputParser.GetCertificateData), the replace endpoint parses
// what it is given straight from base64, so a PEM bundle has to be encoded here or
// the replace fails with "Could not parse certificate data. Possible causes: ...
// Error: Unable to parse certificate '<name>' (id: <id>): The input is not a valid
// Base-64 string as it contains a non-base 64 character, more than two padding
// characters, or an illegal character among the padding characters."
func replaceableCertificateData(certificateData string) string {
	compact := strings.Join(strings.Fields(certificateData), "")
	if _, err := base64.StdEncoding.DecodeString(compact); err == nil {
		return compact
	}

	return base64.StdEncoding.EncodeToString([]byte(certificateData))
}

// expandCertificate leaves out what Octopus reads from the certificate itself.
func expandCertificate(model schemas.CertificateModel) *certificates.CertificateResource {
	certificate := certificates.NewCertificateResource(
		model.Name.ValueString(),
		core.NewSensitiveValue(model.CertificateData.ValueString()),
		core.NewSensitiveValue(model.Password.ValueString()),
	)

	certificate.SetID(model.ID.ValueString())

	certificate.EnvironmentIDs = expandStringSet(model.EnvironmentIDs)
	certificate.Notes = model.Notes.ValueString()
	certificate.SpaceID = model.SpaceID.ValueString()
	certificate.TenantedDeploymentMode = core.TenantedDeploymentMode(model.TenantedDeploymentMode.ValueString())
	certificate.TenantIDs = expandStringSet(model.TenantIDs)
	certificate.TenantTags = expandStringList(model.TenantTags)

	return certificate
}

// flattenCertificate keeps the spelling of the model where Octopus holds the same value.
func flattenCertificate(certificate *certificates.CertificateResource, model schemas.CertificateModel) schemas.CertificateModel {
	model.ID = types.StringValue(certificate.GetID())
	model.EnvironmentIDs = keepEqualIDs(model.EnvironmentIDs, certificate.EnvironmentIDs)
	model.Name = types.StringValue(certificate.Name)
	model.Notes = types.StringValue(certificate.Notes)
	model.SpaceID = keepIDCase(model.SpaceID, certificate.SpaceID)
	model.TenantedDeploymentMode = types.StringValue(string(certificate.TenantedDeploymentMode))
	model.TenantIDs = keepEqualIDs(model.TenantIDs, certificate.TenantIDs)
	model.TenantTags = keepEqualIDSet(model.TenantTags, certificate.TenantTags)

	model.Archived = certificateTime(certificate.Archived)
	model.ReplacedBy = types.StringValue(certificate.ReplacedBy)

	answered := schemas.CertificateModel{
		CertificateDataFormat:    types.StringValue(certificate.CertificateDataFormat),
		HasPrivateKey:            types.BoolValue(certificate.HasPrivateKey),
		IsExpired:                types.BoolValue(certificate.IsExpired),
		IssuerCommonName:         types.StringValue(certificate.IssuerCommonName),
		IssuerDistinguishedName:  types.StringValue(certificate.IssuerDistinguishedName),
		IssuerOrganization:       types.StringValue(certificate.IssuerOrganization),
		NotAfter:                 certificateTime(certificate.NotAfter),
		NotBefore:                certificateTime(certificate.NotBefore),
		SelfSigned:               types.BoolValue(certificate.SelfSigned),
		SerialNumber:             types.StringValue(certificate.SerialNumber),
		SignatureAlgorithmName:   types.StringValue(certificate.SignatureAlgorithmName),
		SubjectAlternativeNames:  flattenStringList(certificate.SubjectAlternativeNames, model.SubjectAlternativeNames),
		SubjectCommonName:        types.StringValue(certificate.SubjectCommonName),
		SubjectDistinguishedName: types.StringValue(certificate.SubjectDistinguishedName),
		SubjectOrganization:      types.StringValue(certificate.SubjectOrganization),
		Thumbprint:               types.StringValue(certificate.Thumbprint),
		Version:                  types.Int64Value(int64(certificate.Version)),
	}
	for _, field := range certificateIdentity {
		if !sameCertificateValue(field.name, field.get(&model), field.get(&answered)) {
			field.set(&model, field.get(&answered))
		}
	}

	// Octopus never returns the certificate and its password, so the model keeps its own.

	return model
}
