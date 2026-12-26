package octopusdeploy_framework

import (
	"context"
	stderrors "errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf16"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type azureSubscriptionAccountResource struct {
	*Config
}

func NewAzureSubscriptionAccountResource() resource.Resource {
	return &azureSubscriptionAccountResource{}
}

var (
	_ resource.ResourceWithImportState = &azureSubscriptionAccountResource{}
	_ resource.ResourceWithModifyPlan  = &azureSubscriptionAccountResource{}
)

func (r *azureSubscriptionAccountResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("azure_subscription_account")
}

func (r *azureSubscriptionAccountResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.AzureSubscriptionAccountSchema{}.GetResourceSchema()
}

func (r *azureSubscriptionAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ModifyPlan plans the limits and the certificate that Octopus is going to hold, and refuses
// or reports what Octopus only refuses during the apply, or stores without a word.
func (r *azureSubscriptionAccountResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var config, plan, state schemas.AzureSubscriptionAccountModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	exists := !req.State.Raw.IsNull()
	if exists {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	var held *accountLimits
	if exists {
		held = azureSubscriptionAccountLimits(state)
	}
	namesCertificate := plan.Certificate.IsUnknown() || plan.Certificate.ValueString() != ""

	if planAccountLimits(ctx, azureSubscriptionAccountKind, *azureSubscriptionAccountLimits(config), *azureSubscriptionAccountLimits(plan), held, resp) {
		if !namesCertificate {
			resp.Diagnostics.AddAttributeWarning(path.Root("space_id"), "The replacement gets another management certificate",
				fmt.Sprintf("Changing space_id replaces the %s %s. Octopus never returns a certificate, so the new account gets one that Octopus generates. Set certificate to use the certificate you uploaded.", azureSubscriptionAccountKind, state.ID.ValueString()))
		}
		return
	}

	switch {
	case !exists && !namesCertificate && !plan.Name.IsUnknown():
		if problem := generatedCertificateNameProblem(plan.Name.ValueString()); problem != "" {
			resp.Diagnostics.AddAttributeError(path.Root("name"), "Octopus cannot generate a certificate for this name",
				"Without a certificate, Octopus generates one and puts the name of the account into it. The name "+problem+". Use another name, or set certificate.")
		}
	case exists && plan.CertificateThumbprint.IsUnknown() && !config.CertificateThumbprint.IsUnknown() &&
		state.CertificateThumbprint.ValueString() != "" && (!namesCertificate || plan.Certificate.Equal(state.Certificate)):
		// The account keeps its certificate.
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("certificate_thumbprint"), state.CertificateThumbprint)...)
	}

	warnAboutOtherAzureSubscriptionCloud(plan, resp)
}

// azureSubscriptionAccountKind is how the messages name the account.
const azureSubscriptionAccountKind = schemas.AzureSubscriptionAccountDescription

func azureSubscriptionAccountLimits(model schemas.AzureSubscriptionAccountModel) *accountLimits {
	return &accountLimits{
		ID:           model.ID,
		SpaceID:      model.SpaceID,
		Environments: model.Environments,
		Tenants:      model.Tenants,
		TenantTags:   model.TenantTags,
		Mode:         model.TenantedDeploymentParticipation,
	}
}

// generatedCertificateNameProblem says why Octopus cannot generate a certificate for an
// account. It writes "cn=Octopus Deploy - <name>" without escaping the name, and .NET counts
// UTF-16 units against the limit of 64 for a common name.
func generatedCertificateNameProblem(name string) string {
	const longest = 64 - len("Octopus Deploy - ")
	name = strings.TrimSpace(name)
	if length := len(utf16.Encode([]rune(name))); length > longest {
		return fmt.Sprintf("can have at most %d characters, and has %d", longest, length)
	}
	if strings.ContainsAny(name, `,+"\\`) {
		return `must not contain a comma, a plus sign, a double quote or a backslash`
	}
	return ""
}

// The clouds of the endpoints that Octopus answers from /api/accounts/azureenvironments.
var azureCloudOfManagementHost = map[string]string{
	"management.core.windows.net":       "AzureCloud",
	"management.core.chinacloudapi.cn":  "AzureChinaCloud",
	"management.core.cloudapi.de":       "AzureGermanCloud",
	"management.core.usgovcloudapi.net": "AzureUSGovernment",
}

// warnAboutOtherAzureSubscriptionCloud reports an endpoint of another cloud than the account.
// Octopus stores any combination.
func warnAboutOtherAzureSubscriptionCloud(plan schemas.AzureSubscriptionAccountModel, resp *resource.ModifyPlanResponse) {
	cloud := plan.AzureEnvironment.ValueString()
	if cloud == "" {
		return
	}
	management := ""
	if address, err := url.Parse(plan.ManagementEndpoint.ValueString()); err == nil {
		management = strings.ToLower(address.Hostname())
	}
	for attribute, host := range map[string]string{
		"management_endpoint":     management,
		"storage_endpoint_suffix": "management." + strings.ToLower(plan.StorageEndpointSuffix.ValueString()),
	} {
		if other, known := azureCloudOfManagementHost[host]; known && other != cloud {
			resp.Diagnostics.AddAttributeWarning(path.Root(attribute), attribute+" belongs to another Azure cloud",
				fmt.Sprintf("The value belongs to %s, but azure_environment is %s. Set azure_environment, management_endpoint and storage_endpoint_suffix to the same cloud.", other, cloud))
		}
	}
}

func (r *azureSubscriptionAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.AzureSubscriptionAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating Azure subscription account", map[string]interface{}{
		"name": plan.Name.ValueString(),
	})

	account, err := mapAzureSubscriptionAccountStateToResource(plan)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Azure subscription account", err.Error())
		return
	}

	createdAccount, err := accounts.Add(r.Client, account)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Azure subscription account", err.Error())
		return
	}

	typedAccount, err := internal.AsAccount[*accounts.AzureSubscriptionAccount](createdAccount)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Azure subscription account", err.Error())
		return
	}

	state := mapAzureSubscriptionAccountResourceToState(typedAccount, plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	if err := checkCertificateThumbprint(plan.CertificateThumbprint, typedAccount.CertificateThumbprint); err != nil {
		resp.Diagnostics.AddError("The certificate has another thumbprint", err.Error())
	}
}

func (r *azureSubscriptionAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.AzureSubscriptionAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := accounts.GetByID(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "azureSubscriptionAccountResource"); err != nil {
			resp.Diagnostics.AddError("unable to load Azure subscription account", err.Error())
		}
		return
	}

	typedAccount, err := internal.AsAccount[*accounts.AzureSubscriptionAccount](account)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Azure subscription account", err.Error())
		return
	}

	newState := mapAzureSubscriptionAccountResourceToState(typedAccount, state)
	if state.Certificate.ValueString() != "" && state.CertificateThumbprint.ValueString() != "" && !sameThumbprint(state.CertificateThumbprint.ValueString(), typedAccount.CertificateThumbprint) {
		// Octopus holds another certificate than the one in the state. Forgetting it makes
		// the next plan write the configured one again.
		newState.Certificate = types.StringNull()
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *azureSubscriptionAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, config schemas.AzureSubscriptionAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := mapAzureSubscriptionAccountStateToResource(plan)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Azure subscription account", err.Error())
		return
	}

	// The update replaces the whole account. What the configuration leaves out is sent back
	// as Octopus holds it now, not as it was in the plan.
	answered, err := accounts.GetByID(r.Client, plan.SpaceID.ValueString(), plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error updating Azure subscription account", err.Error())
		return
	}
	current, err := internal.AsAccount[*accounts.AzureSubscriptionAccount](answered)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Azure subscription account", err.Error())
		return
	}
	limits := azureSubscriptionAccountLimits(config)
	if config.Environments.IsNull() {
		account.SetEnvironmentIDs(current.GetEnvironmentIDs())
	}
	limits.keepUnnamed(account, current)

	if plan.Certificate.ValueString() == "" {
		// Octopus generates a certificate for a write that does not say that there is one.
		account.CertificateBytes = &core.SensitiveValue{HasValue: true}
		if err := checkCertificateThumbprint(config.CertificateThumbprint, current.CertificateThumbprint); err != nil {
			resp.Diagnostics.AddError("The certificate has another thumbprint", err.Error())
			return
		}
	}

	updatedAccount, err := accounts.Update(r.Client, account)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Azure subscription account", err.Error())
		return
	}

	typedAccount, err := internal.AsAccount[*accounts.AzureSubscriptionAccount](updatedAccount)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Azure subscription account", err.Error())
		return
	}

	updated := mapAzureSubscriptionAccountResourceToState(typedAccount, plan)
	limits.answerPlanned(*azureSubscriptionAccountLimits(plan), &updated.Tenants, &updated.TenantTags, &updated.TenantedDeploymentParticipation)
	if config.Environments.IsNull() && !plan.Environments.IsUnknown() {
		updated.Environments = plan.Environments
	}
	if config.CertificateThumbprint.IsNull() && !plan.CertificateThumbprint.IsUnknown() {
		updated.CertificateThumbprint = plan.CertificateThumbprint
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, updated)...)
	if err := checkCertificateThumbprint(config.CertificateThumbprint, typedAccount.CertificateThumbprint); err != nil {
		resp.Diagnostics.AddError("The certificate has another thumbprint", err.Error())
	}
}

func (r *azureSubscriptionAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.AzureSubscriptionAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := accounts.DeleteByID(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting Azure subscription account", err.Error())
	}
}

// ImportState accepts the ID of an account in the provider's space, or <space-id>:<account-id>.
func (*azureSubscriptionAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFromTriggerSpace(ctx, req, resp, "id", "AccountId", "Accounts-1")
}

// sameThumbprint compares two thumbprints as people write them: openssl puts colons between
// the bytes, and Windows shows lower-case letters and spaces.
func sameThumbprint(one, other string) bool {
	plain := func(thumbprint string) string {
		return strings.NewReplacer(":", "", " ", "", "\t", "", "\r", "", "\n", "").Replace(thumbprint)
	}
	return strings.EqualFold(plain(one), plain(other))
}

func checkCertificateThumbprint(expected types.String, thumbprint string) error {
	if expected.IsNull() || expected.IsUnknown() || sameThumbprint(expected.ValueString(), thumbprint) {
		return nil
	}
	return stderrors.New("certificate_thumbprint does not match the certificate of the account, so another certificate is in use than expected. Octopus computes the thumbprint. Remove the attribute, or correct it or the certificate")
}

func mapAzureSubscriptionAccountStateToResource(model schemas.AzureSubscriptionAccountModel) (*accounts.AzureSubscriptionAccount, error) {
	subscriptionID, err := uuid.Parse(model.SubscriptionID.ValueString())
	if err != nil {
		return nil, err
	}

	account, err := accounts.NewAzureSubscriptionAccount(model.Name.ValueString(), subscriptionID)
	if err != nil {
		// the client answers a nil account for values it refuses, such as a blank name
		return nil, err
	}

	account.SetID(model.ID.ValueString())
	account.AzureEnvironment = model.AzureEnvironment.ValueString()
	if model.Certificate.ValueString() != "" {
		account.CertificateBytes = core.NewSensitiveValue(model.Certificate.ValueString())
	}
	// The thumbprint is not sent. Octopus stores any text for a certificate that it keeps.
	account.SetDescription(model.Description.ValueString())
	account.SetEnvironmentIDs(expandStringList(model.Environments))
	account.ManagementEndpoint = model.ManagementEndpoint.ValueString()
	account.SetSpaceID(model.SpaceID.ValueString())
	account.StorageEndpointSuffix = model.StorageEndpointSuffix.ValueString()
	account.SetTenantedDeploymentMode(core.TenantedDeploymentMode(model.TenantedDeploymentParticipation.ValueString()))
	account.SetTenantTags(expandStringList(model.TenantTags))
	account.SetTenantIDs(expandStringList(model.Tenants))

	if err := checkUntenantedAccount(account); err != nil {
		return nil, err
	}
	return account, nil
}

// mapAzureSubscriptionAccountResourceToState keeps the spelling of the model where Octopus
// holds the same value. It trims the texts, and keeps the limits as sets that ignore case.
func mapAzureSubscriptionAccountResourceToState(account *accounts.AzureSubscriptionAccount, model schemas.AzureSubscriptionAccountModel) schemas.AzureSubscriptionAccountModel {
	// Earlier versions stored "" for a missing environment, which cannot be configured.
	optional := func(value string) types.String {
		if value == "" {
			return types.StringNull()
		}
		return types.StringValue(value)
	}

	model.ID = types.StringValue(account.GetID())
	model.AzureEnvironment = optional(account.AzureEnvironment)
	if model.CertificateThumbprint.IsNull() || model.CertificateThumbprint.IsUnknown() || !sameThumbprint(model.CertificateThumbprint.ValueString(), account.CertificateThumbprint) {
		model.CertificateThumbprint = types.StringValue(account.CertificateThumbprint)
	}
	model.Description = keepUntrimmedValue(model.Description, account.GetDescription())
	model.Environments = keepEqualIDSet(emptyListForNull(model.Environments), account.GetEnvironmentIDs())
	model.ManagementEndpoint = optional(account.ManagementEndpoint)
	model.Name = keepUntrimmedValue(model.Name, account.GetName())
	model.SpaceID = keepIDCase(model.SpaceID, account.GetSpaceID())
	model.StorageEndpointSuffix = optional(account.StorageEndpointSuffix)
	model.SubscriptionID = types.StringValue(account.SubscriptionID.String())
	model.TenantedDeploymentParticipation = types.StringValue(string(account.GetTenantedDeploymentMode()))
	model.Tenants = keepEqualIDSet(emptyListForNull(model.Tenants), account.GetTenantIDs())
	model.TenantTags = keepEqualIDSet(emptyListForNull(model.TenantTags), account.GetTenantTags())

	// Octopus never returns the certificate, so the model keeps its own.

	return model
}
