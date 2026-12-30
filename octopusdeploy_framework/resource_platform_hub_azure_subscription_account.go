package octopusdeploy_framework

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type platformHubAzureSubscriptionAccountResource struct {
	*Config
}

var _ resource.Resource = &platformHubAzureSubscriptionAccountResource{}
var _ resource.ResourceWithImportState = &platformHubAzureSubscriptionAccountResource{}
var _ resource.ResourceWithModifyPlan = &platformHubAzureSubscriptionAccountResource{}

func NewPlatformHubAzureSubscriptionAccountResource() resource.Resource {
	return &platformHubAzureSubscriptionAccountResource{}
}

func (r *platformHubAzureSubscriptionAccountResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubAzureSubscriptionAccountResourceName)
}

func (r *platformHubAzureSubscriptionAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubAzureSubscriptionAccountSchema{}.GetResourceSchema()
}

func (r *platformHubAzureSubscriptionAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ModifyPlan keeps the certificate thumbprint known while the certificate is
// unchanged. Octopus computes the thumbprint from the certificate, so it only
// changes when a different certificate is sent.
func (r *platformHubAzureSubscriptionAccountResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var plan, state schemas.PlatformHubAzureSubscriptionAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if plan.Certificate.IsUnknown() || !plan.Certificate.Equal(state.Certificate) {
		return
	}

	plan.CertificateThumbprint = state.CertificateThumbprint
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func (r *platformHubAzureSubscriptionAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.PlatformHubAzureSubscriptionAccountResourceDescription)

	var plan schemas.PlatformHubAzureSubscriptionAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := createPlatformHubAccount(r.Client, expandPlatformHubAzureSubscriptionAccount(plan, false))
	if err != nil {
		resp.Diagnostics.AddError("unable to create "+schemas.PlatformHubAzureSubscriptionAccountResourceDescription, err.Error())
		return
	}

	// The account exists in Octopus from here on, so it stays in the state even if the read
	// below fails; otherwise nothing would remove it and the next apply would fail because
	// the name is taken. Platform Hub accounts belong to no space.
	recordCreatedEntity(ctx, resp, id, "")

	account, err := getPlatformHubAccount[platformHubAzureSubscriptionAccount](r.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("unable to read "+schemas.PlatformHubAzureSubscriptionAccountResourceDescription+" after creating it", err.Error())
		return
	}

	if account.AccountType != schemas.PlatformHubAzureSubscriptionAccountType {
		resp.Diagnostics.AddError("unable to create "+schemas.PlatformHubAzureSubscriptionAccountResourceDescription,
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	flattenPlatformHubAzureSubscriptionAccount(account, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *platformHubAzureSubscriptionAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubAzureSubscriptionAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := getPlatformHubAccount[platformHubAzureSubscriptionAccount](r.Client, state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.PlatformHubAzureSubscriptionAccountResourceName); err != nil {
			resp.Diagnostics.AddError("unable to load "+schemas.PlatformHubAzureSubscriptionAccountResourceDescription, err.Error())
		}
		return
	}

	if account.AccountType != schemas.PlatformHubAzureSubscriptionAccountType {
		resp.Diagnostics.AddError("unable to load "+schemas.PlatformHubAzureSubscriptionAccountResourceDescription,
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	flattenPlatformHubAzureSubscriptionAccount(account, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *platformHubAzureSubscriptionAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.PlatformHubAzureSubscriptionAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.ID.ValueString()

	// The account is read before the write so the update refuses an id naming another kind
	// of Platform Hub account rather than overwriting it.
	existing, err := getPlatformHubAccount[platformHubAzureSubscriptionAccount](r.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("unable to update "+schemas.PlatformHubAzureSubscriptionAccountResourceDescription, err.Error())
		return
	}

	if existing.AccountType != schemas.PlatformHubAzureSubscriptionAccountType {
		resp.Diagnostics.AddError("unable to update "+schemas.PlatformHubAzureSubscriptionAccountResourceDescription,
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", id, existing.AccountType))
		return
	}

	if err := modifyPlatformHubAccount(r.Client, id, expandPlatformHubAzureSubscriptionAccount(plan, true)); err != nil {
		resp.Diagnostics.AddError("unable to update "+schemas.PlatformHubAzureSubscriptionAccountResourceDescription, err.Error())
		return
	}

	account, err := getPlatformHubAccount[platformHubAzureSubscriptionAccount](r.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("unable to read "+schemas.PlatformHubAzureSubscriptionAccountResourceDescription+" after updating it", err.Error())
		return
	}

	flattenPlatformHubAzureSubscriptionAccount(account, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *platformHubAzureSubscriptionAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.PlatformHubAzureSubscriptionAccountResourceDescription)

	var state schemas.PlatformHubAzureSubscriptionAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deletePlatformHubAccount(r.Client, state.ID.ValueString()); err != nil {
		// Already gone - for example deleted through the API between the refresh and
		// this delete - is a successful delete (measured on the local source build: the
		// endpoint answers a 404 for an account that does not exist).
		if errors.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("unable to delete "+schemas.PlatformHubAzureSubscriptionAccountResourceDescription, err.Error())
	}
}

// ImportState reads the account so that an account of another type - every
// Platform Hub account shares the same routes - is refused rather than read into
// attributes it does not fill. The certificate is never returned, so it stays
// null after an import.
func (r *platformHubAzureSubscriptionAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	account, err := getPlatformHubAccount[platformHubAzureSubscriptionAccount](r.Client, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("unable to import "+schemas.PlatformHubAzureSubscriptionAccountResourceDescription,
			fmt.Sprintf("unable to read the Platform Hub account '%s': %s", req.ID, err.Error()))
		return
	}

	if account.AccountType != schemas.PlatformHubAzureSubscriptionAccountType {
		// The shared type-mismatch wording: the cross-cutting
		// TestAccImportRefusesAnotherPlatformHubAccountType asserts the
		// "is a <type> account" phrase across every Platform Hub account resource.
		resp.Diagnostics.AddError("unable to import "+schemas.PlatformHubAzureSubscriptionAccountResourceDescription,
			fmt.Sprintf("Platform Hub account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	state := schemas.PlatformHubAzureSubscriptionAccountModel{Certificate: types.StringNull()}
	flattenPlatformHubAzureSubscriptionAccount(account, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// platformHubAzureSubscriptionAccount is the flattened document the Platform Hub
// account endpoints return for an AzureSubscriptionAccountResource. The
// certificate is answered as a sensitive value without its content, so it is not
// decoded.
type platformHubAzureSubscriptionAccount struct {
	ID                               string `json:"Id"`
	Name                             string `json:"Name"`
	Description                      string `json:"Description"`
	Slug                             string `json:"Slug"`
	AccountType                      string `json:"AccountType"`
	SubscriptionNumber               string `json:"SubscriptionNumber"`
	CertificateThumbprint            string `json:"CertificateThumbprint"`
	AzureEnvironment                 string `json:"AzureEnvironment"`
	ServiceManagementEndpointBaseUri string `json:"ServiceManagementEndpointBaseUri"`
	ServiceManagementEndpointSuffix  string `json:"ServiceManagementEndpointSuffix"`
}

// platformHubAzureSubscriptionAccountRequest is the body the create and modify
// endpoints accept. The thumbprint is not sent: Octopus computes it from the
// certificate, and a thumbprint sent without a certificate overwrites the stored
// one with whatever was sent.
type platformHubAzureSubscriptionAccountRequest struct {
	ID                               string               `json:"Id,omitempty"`
	Name                             string               `json:"Name"`
	Description                      string               `json:"Description"`
	Slug                             string               `json:"Slug,omitempty"`
	AccountType                      string               `json:"AccountType"`
	SubscriptionNumber               string               `json:"SubscriptionNumber"`
	CertificateBytes                 *core.SensitiveValue `json:"CertificateBytes,omitempty"`
	AzureEnvironment                 string               `json:"AzureEnvironment"`
	ServiceManagementEndpointBaseUri string               `json:"ServiceManagementEndpointBaseUri"`
	ServiceManagementEndpointSuffix  string               `json:"ServiceManagementEndpointSuffix"`
}

// expandPlatformHubAzureSubscriptionAccount builds the create or modify body.
//
// The certificate is always sent. Octopus cannot generate one for a Platform Hub
// account: CreatePlatformHubAccountCommandHandler maps the request before it calls
// AzureSubscriptionCertificateHelpers.PopulateCertificateIfNeeded, and the mapper
// dereferences the (null) existing account when CertificateBytes has no content,
// so the create fails with a NullReferenceException. The schema therefore
// requires the certificate. The thumbprint is never sent: a thumbprint without a
// certificate would overwrite the stored one.
func expandPlatformHubAzureSubscriptionAccount(model schemas.PlatformHubAzureSubscriptionAccountModel, modify bool) *platformHubAzureSubscriptionAccountRequest {
	request := &platformHubAzureSubscriptionAccountRequest{
		Name:                             model.Name.ValueString(),
		Description:                      model.Description.ValueString(),
		AccountType:                      schemas.PlatformHubAzureSubscriptionAccountType,
		SubscriptionNumber:               model.SubscriptionID.ValueString(),
		AzureEnvironment:                 model.AzureEnvironment.ValueString(),
		ServiceManagementEndpointBaseUri: model.ManagementEndpoint.ValueString(),
		ServiceManagementEndpointSuffix:  model.StorageEndpointSuffix.ValueString(),
	}

	if !model.Slug.IsNull() && !model.Slug.IsUnknown() {
		request.Slug = model.Slug.ValueString()
	}

	request.CertificateBytes = core.NewSensitiveValue(model.Certificate.ValueString())

	if modify {
		request.ID = model.ID.ValueString()
	}

	return request
}

// flattenPlatformHubAzureSubscriptionAccount copies an account into the model.
// The certificate is left as the model holds it, because Octopus never returns
// it.
func flattenPlatformHubAzureSubscriptionAccount(account *platformHubAzureSubscriptionAccount, model *schemas.PlatformHubAzureSubscriptionAccountModel) {
	model.ID = types.StringValue(account.ID)
	model.Name = types.StringValue(account.Name)
	model.Description = types.StringValue(account.Description)
	model.Slug = types.StringValue(account.Slug)
	model.SubscriptionID = types.StringValue(account.SubscriptionNumber)
	model.CertificateThumbprint = types.StringValue(account.CertificateThumbprint)
	model.AzureEnvironment = types.StringValue(account.AzureEnvironment)
	model.ManagementEndpoint = types.StringValue(account.ServiceManagementEndpointBaseUri)
	model.StorageEndpointSuffix = types.StringValue(account.ServiceManagementEndpointSuffix)
}

func listPlatformHubAzureSubscriptionAccounts(client newclient.Client) ([]*platformHubAzureSubscriptionAccount, error) {
	return listPlatformHubAccounts(client, schemas.PlatformHubAzureSubscriptionAccountType, func(a *platformHubAzureSubscriptionAccount) string { return a.AccountType })
}

func filterPlatformHubAzureSubscriptionAccounts(found []*platformHubAzureSubscriptionAccount, ids []string, name string, partialName string) []*platformHubAzureSubscriptionAccount {
	return filterPlatformHubAccounts(found,
		func(a *platformHubAzureSubscriptionAccount) string { return a.ID },
		func(a *platformHubAzureSubscriptionAccount) string { return a.Name },
		ids, name, partialName)
}

// flattenPlatformHubAzureSubscriptionAccountForDataSource reads an account into an
// element of the list the data source returns.
func flattenPlatformHubAzureSubscriptionAccountForDataSource(account *platformHubAzureSubscriptionAccount) (attr.Value, diag.Diagnostics) {
	return types.ObjectValue(schemas.PlatformHubAzureSubscriptionAccountObjectType(), map[string]attr.Value{
		"id":                      types.StringValue(account.ID),
		"name":                    types.StringValue(account.Name),
		"description":             types.StringValue(account.Description),
		"slug":                    types.StringValue(account.Slug),
		"subscription_id":         types.StringValue(account.SubscriptionNumber),
		"certificate_thumbprint":  types.StringValue(account.CertificateThumbprint),
		"azure_environment":       types.StringValue(account.AzureEnvironment),
		"management_endpoint":     types.StringValue(account.ServiceManagementEndpointBaseUri),
		"storage_endpoint_suffix": types.StringValue(account.ServiceManagementEndpointSuffix),
	})
}
