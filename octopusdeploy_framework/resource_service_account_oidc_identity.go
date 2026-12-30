package octopusdeploy_framework

import (
	"context"
	"net/url"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/serviceaccounts"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.ResourceWithImportState = &ServiceAccountOIDCIdentity{}

type ServiceAccountOIDCIdentity struct {
	*Config
}

func NewServiceAccountOIDCIdentity() resource.Resource {
	return &ServiceAccountOIDCIdentity{}
}

func (s *ServiceAccountOIDCIdentity) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ServiceAccountOIDCIdentityResourceName)
}

func (s *ServiceAccountOIDCIdentity) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.ServiceAccountOIDCIdentitySchema{}.GetResourceSchema()
}

func (s *ServiceAccountOIDCIdentity) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	s.Config = ResourceConfiguration(req, resp)
}

// ImportState needs both IDs, because Octopus only answers an identity together with its service account.
func (s *ServiceAccountOIDCIdentity) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, err := util.SplitCompositeId(req.ID, "ServiceAccountID", "IdentityID")
	if err != nil {
		resp.Diagnostics.AddError("Incorrect import identifier", err.Error()+" (e.g. Users-21:ServiceAccountOidcIdentitys-5)")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("service_account_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func (s *ServiceAccountOIDCIdentity) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.OIDCServiceAccountSchemaModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	identityRequest, diags := mapServiceAccountOIDCModelToRequest(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if diags := s.checkClaimConditionsSupported(len(identityRequest.ClaimConditions) > 0); diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}
	identityCreateResponse, err := serviceaccounts.AddOIDCIdentity(s.Client, identityRequest)
	if err != nil {
		resp.Diagnostics.AddError("Error creating OIDC identity", err.Error())
		return
	}

	// Save the identity before reading it, so a failed read does not lose it.
	created := plan
	created.ID = types.StringValue(identityCreateResponse.ID)
	if created.ClaimConditions.IsUnknown() {
		created.ClaimConditions = types.ListValueMust(schemas.OIDCClaimConditionObjectType(), []attr.Value{})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &created)...)

	identityResponse, err := serviceaccounts.GetOIDCIdentityByID(s.Client, identityRequest.ServiceAccountID, identityCreateResponse.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading OIDC identity after creating it", err.Error())
		return
	}

	resp.Diagnostics.Append(updateServiceAccountOIDCModel(ctx, identityResponse, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (s *ServiceAccountOIDCIdentity) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.OIDCServiceAccountSchemaModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	identityResponse, err := serviceaccounts.GetOIDCIdentityByID(s.Client, state.ServiceAccountID.ValueString(), state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "service account OIDC identity"); err != nil {
			resp.Diagnostics.AddError("Error reading service account OIDC identity", err.Error())
		}
		return
	}

	// Only an import has no name yet. Take the ID as Octopus writes it, not as it was typed.
	if state.Name.IsNull() {
		state.ServiceAccountID = types.StringNull()
	}

	resp.Diagnostics.Append(updateServiceAccountOIDCModel(ctx, identityResponse, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (s *ServiceAccountOIDCIdentity) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.OIDCServiceAccountSchemaModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	identityRequest, diags := mapServiceAccountOIDCModelToRequest(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The plan copies claim conditions from state when the config leaves them out.
	// Send null instead so Octopus keeps the conditions it has now.
	var configClaimConditions types.List
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("claim_conditions"), &configClaimConditions)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plannedClaimConditions := plan.ClaimConditions
	if configClaimConditions.IsNull() {
		identityRequest.ClaimConditions = nil
	}

	if diags := s.checkClaimConditionsSupported(len(identityRequest.ClaimConditions) > 0); diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	err := serviceaccounts.UpdateOIDCIdentity(s.Client, identityRequest)
	if err != nil {
		resp.Diagnostics.AddError("Error updating service account OIDC identity", err.Error())
		return
	}
	identityResponse, err := serviceaccounts.GetOIDCIdentityByID(s.Client, identityRequest.ServiceAccountID, identityRequest.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading OIDC identity after updating it", err.Error())
		return
	}

	resp.Diagnostics.Append(updateServiceAccountOIDCModel(ctx, identityResponse, &plan)...)
	// Someone can change the conditions between the plan and the apply. Terraform refuses an answer that differs from the
	// plan, so leave the new conditions to the next refresh.
	if configClaimConditions.IsNull() && !plannedClaimConditions.IsUnknown() {
		plan.ClaimConditions = plannedClaimConditions
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// checkClaimConditionsSupported refuses claim conditions when the server cannot use them.
// Servers before 2026.4.9767 ignore them, and newer servers refuse them while the
// `oidc-claim-conditions` feature toggle is off.
func (s *ServiceAccountOIDCIdentity) checkClaimConditionsSupported(hasConditions bool) diag.Diagnostics {
	if !hasConditions {
		return nil
	}
	if !s.Config.IsVersionSameOrGreaterThan("2026.4.9767") {
		return diag.Diagnostics{diag.NewAttributeErrorDiagnostic(
			path.Root("claim_conditions"), "Octopus Server doesn't support claim conditions",
			"Claim conditions need Octopus Server 2026.4.9767 or later. Upgrade Octopus Server or remove claim_conditions from the configuration.")}
	}
	if !s.Config.FeatureToggleEnabled("oidc-claim-conditions") {
		return diag.Diagnostics{diag.NewAttributeErrorDiagnostic(
			path.Root("claim_conditions"), "Octopus Server doesn't support claim conditions",
			"Claim conditions need the `oidc-claim-conditions` feature toggle enabled on Octopus Server. Enable the toggle or remove claim_conditions from the configuration.")}
	}
	return nil
}

func (s *ServiceAccountOIDCIdentity) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.OIDCServiceAccountSchemaModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := serviceaccounts.DeleteOIDCIdentityByID(s.Client, state.ServiceAccountID.ValueString(), state.ID.ValueString())
	if err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting service account OIDC identity", err.Error())
		return
	}
}

func mapServiceAccountOIDCModelToRequest(ctx context.Context, model *schemas.OIDCServiceAccountSchemaModel) (*serviceaccounts.OIDCIdentity, diag.Diagnostics) {
	identity := serviceaccounts.NewOIDCIdentity(model.ServiceAccountID.ValueString(), model.Name.ValueString(), model.Issuer.ValueString(), model.Subject.ValueString())
	identity.ID = model.ID.ValueString()
	identity.Name = model.Name.ValueString()

	if !model.Audience.IsNull() {
		identity.Audience = model.Audience.ValueString()
	}

	conditions, diags := mapClaimConditionsToRequest(ctx, model.ClaimConditions)
	identity.ClaimConditions = conditions

	return identity, diags
}

// mapClaimConditionsToRequest returns nil when the list is null or unknown.
// Octopus keeps the existing conditions when the field is null. An empty list clears them.
func mapClaimConditionsToRequest(ctx context.Context, list types.List) ([]serviceaccounts.OIDCIdentityClaimCondition, diag.Diagnostics) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	var models []schemas.OIDCClaimConditionModel
	diags := list.ElementsAs(ctx, &models, false)
	if diags.HasError() {
		return nil, diags
	}

	result := make([]serviceaccounts.OIDCIdentityClaimCondition, 0, len(models))
	for _, model := range models {
		values := make([]string, 0, len(model.Values.Elements()))
		diags.Append(model.Values.ElementsAs(ctx, &values, false)...)
		result = append(result, serviceaccounts.OIDCIdentityClaimCondition{
			Claim:  model.Claim.ValueString(),
			Values: values,
		})
	}
	return result, diags
}

// mapClaimConditionsToState returns an empty list rather than null when the server has no conditions.
// A computed attribute must be known after apply.
func mapClaimConditionsToState(ctx context.Context, conditions []serviceaccounts.OIDCIdentityClaimCondition) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	models := make([]schemas.OIDCClaimConditionModel, 0, len(conditions))
	for _, condition := range conditions {
		values, valueDiags := types.ListValueFrom(ctx, types.StringType, condition.Values)
		diags.Append(valueDiags...)
		models = append(models, schemas.OIDCClaimConditionModel{
			Claim:  types.StringValue(condition.Claim),
			Values: values,
		})
	}
	list, listDiags := types.ListValueFrom(ctx, schemas.OIDCClaimConditionObjectType(), models)
	diags.Append(listDiags...)
	return list, diags
}

// updateServiceAccountOIDCModel keeps the value the model already has when it means the same as the one Octopus answers.
func updateServiceAccountOIDCModel(ctx context.Context, request *serviceaccounts.OIDCIdentity, model *schemas.OIDCServiceAccountSchemaModel) diag.Diagnostics {
	model.Name = types.StringValue(request.Name)
	model.Subject = types.StringValue(request.Subject)
	model.ID = types.StringValue(request.ID)
	model.ServiceAccountID = keepIDCase(model.ServiceAccountID, request.ServiceAccountID)

	if !isSameOIDCIssuer(model.Issuer.ValueString(), request.Issuer) {
		model.Issuer = types.StringValue(request.Issuer)
	}

	if request.Audience != "" {
		model.Audience = types.StringValue(request.Audience)
	} else if model.Audience.ValueString() != "" || model.Audience.IsUnknown() {
		model.Audience = types.StringNull()
	}

	conditions, diags := mapClaimConditionsToState(ctx, request.ClaimConditions)
	model.ClaimConditions = conditions
	return diags
}

// isSameOIDCIssuer reports whether both are the same issuer to Octopus, which rewrites the URL it is given: it lower-cases
// the scheme and the host, and drops the default port, a slash that is the whole path, dot segments and needless escapes.
func isSameOIDCIssuer(configured, answered string) bool {
	if configured == answered {
		return true
	}
	a, errA := normalizeOIDCIssuer(configured)
	b, errB := normalizeOIDCIssuer(answered)
	return errA == nil && errB == nil && a == b
}

func normalizeOIDCIssuer(issuer string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(issuer))
	if err != nil {
		return "", err
	}
	u = u.ResolveReference(&url.URL{Path: u.Path, RawPath: u.RawPath, RawQuery: u.RawQuery, Fragment: u.Fragment})
	host := strings.TrimSuffix(strings.ToLower(u.Host), ":443")

	// An escaped slash is part of a segment, so it must not become equal to a separator.
	escapedPath := strings.NewReplacer("%2F", "%252F", "%2f", "%252F").Replace(u.EscapedPath())
	decodedPath, err := url.PathUnescape(escapedPath)
	if err != nil {
		return "", err
	}
	if decodedPath == "/" && u.RawQuery == "" && u.Fragment == "" {
		decodedPath = ""
	}
	return strings.Join([]string{strings.ToLower(u.Scheme), u.User.String(), host, decodedPath, u.RawQuery, u.Fragment}, "\x00"), nil
}
