package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.ResourceWithImportState = &genericOidcAccountResource{}
	_ resource.ResourceWithModifyPlan  = &genericOidcAccountResource{}
)

type genericOidcAccountResource struct {
	*Config
}

func NewGenericOidcResource() resource.Resource {
	return &genericOidcAccountResource{}
}

func (r *genericOidcAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.GenericOidcAccountResourceName)
}

func (r *genericOidcAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.GenericOidcAccountSchema{}.GetResourceSchema()
}

func (r *genericOidcAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ModifyPlan plans the tenanted deployment mode Octopus will answer, refuses the
// combinations it refuses or rewrites, reports an account that loses its scope, and warns
// about a subject that can end up empty.
func (r *genericOidcAccountResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var config, plan schemas.GenericOidcAccountResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	exists := !req.State.Raw.IsNull()
	var held *accountLimits
	if exists {
		var state schemas.GenericOidcAccountResourceModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		held = genericOidcAccountLimits(state)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	planAccountLimits(ctx, schemas.GenericOidcAccountResourceDescription, *genericOidcAccountLimits(config), *genericOidcAccountLimits(plan), held, resp)
	warnAboutGenericOidcEmptySubject(config, resp)
}

func genericOidcAccountLimits(model schemas.GenericOidcAccountResourceModel) *accountLimits {
	return &accountLimits{
		ID:           model.ID,
		SpaceID:      model.SpaceID,
		Environments: model.Environments,
		Tenants:      model.Tenants,
		TenantTags:   model.TenantTags,
		Mode:         model.TenantedDeploymentParticipation,
	}
}

// warnAboutGenericOidcEmptySubject reports subject key lists whose valid keys can all be
// missing, so that the token Octopus mints has an empty subject.
func warnAboutGenericOidcEmptySubject(config schemas.GenericOidcAccountResourceModel, resp *resource.ModifyPlanResponse) {
	warn := func(attribute string, configured types.List, used []string, optional []string, when string) {
		valid := slices.DeleteFunc(slices.Clone(util.ExpandStringList(configured)), func(key string) bool { return !slices.Contains(used, key) })
		if len(valid) == 0 || slices.ContainsFunc(valid, func(key string) bool { return !slices.Contains(optional, key) }) {
			return
		}

		resp.Diagnostics.AddAttributeWarning(path.Root(attribute), "The subject of the token can be empty",
			fmt.Sprintf("%s only names %s, which Octopus leaves out %s. The token then has an empty subject. Add another key, such as space.", attribute, strings.Join(valid, " and "), when))
	}

	// The subject keys are the same for every OIDC account type, so this warns with the
	// lists the GCP account schema declares.
	warn("execution_subject_keys", config.ExecutionSubjectKeys, schemas.GcpOpenIDConnectExecutionSubjectKeys, []string{"tenant", "runbook"}, "for a deployment without a tenant")
	warn("health_subject_keys", config.HealthSubjectKeys, schemas.GcpOpenIDConnectHealthSubjectKeys, []string{"target"}, "when it health checks a target that uses the account")
}

func (r *genericOidcAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.GenericOidcAccountResourceDescription)

	var plan schemas.GenericOidcAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := createGenericOidcAccount(r.Client, resolveGenericOidcAccountSpaceID(r.Client, plan.SpaceID), expandGenericOidcAccount(plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create Generic OIDC account", err.Error())
		return
	}

	// The plan carries the spelling the configuration wrote, so flattening into it keeps a
	// padded text, another case of an ID and a repeated ID, which Octopus trims, resolves
	// without case and collapses.
	state := plan
	flattenGenericOidcAccount(account, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)

	// An account without environments is open rather than closed, so say so before the
	// account is used.
	if len(account.EnvironmentIDs) == 0 {
		resp.Diagnostics.AddWarning("The account can be used in every environment",
			fmt.Sprintf("The account %s has no environments. An account without environments is not disabled: deployments to every environment of the space can use it. Name environments to limit the account.", account.ID))
	}
}

func (r *genericOidcAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.GenericOidcAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := getGenericOidcAccount(r.Client, resolveGenericOidcAccountSpaceID(r.Client, state.SpaceID), state.GetID())
	if err != nil {
		// An account that no longer exists is removed from the state; every other failure
		// says nothing about the account, so the state is left alone.
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "genericOidcAccountResource"); err != nil {
			resp.Diagnostics.AddError("unable to load Generic OIDC account", err.Error())
		}
		return
	}

	if account.AccountType != schemas.GenericOidcAccountType {
		resp.Diagnostics.AddError("unable to load Generic OIDC account",
			fmt.Sprintf("account %s is a %s account, which this resource cannot manage", account.ID, account.AccountType))
		return
	}

	// Flattening into the state keeps the spelling the configuration wrote where Octopus
	// holds the same value, so a refresh does not turn a padded text or another case of an
	// ID into a change.
	flattenGenericOidcAccount(account, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *genericOidcAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.GenericOidcAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var config schemas.GenericOidcAccountResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := expandGenericOidcAccount(plan)

	// The write replaces the whole account, so the environments, the tenants, the tags and
	// the mode that the configuration leaves out are sent back as Octopus holds them now
	// rather than as the plan - which can be old - holds them.
	limits := genericOidcAccountLimits(config)
	if limits.Environments.IsNull() || limits.Tenants.IsNull() || limits.TenantTags.IsNull() || limits.Mode.IsNull() {
		current, err := getGenericOidcAccount(r.Client, resolveGenericOidcAccountSpaceID(r.Client, plan.SpaceID), plan.GetID())
		if err != nil {
			resp.Diagnostics.AddError("unable to update Generic OIDC account", err.Error())
			return
		}
		keepUnnamedGenericOidcAccount(request, current, *limits)
	}

	account, err := modifyGenericOidcAccount(r.Client, resolveGenericOidcAccountSpaceID(r.Client, plan.SpaceID), plan.GetID(), request)
	if err != nil {
		resp.Diagnostics.AddError("unable to update Generic OIDC account", err.Error())
		return
	}

	// The plan carries the spelling the configuration wrote, so flattening into it keeps
	// what Octopus trims, resolves without case and collapses; the tenants, the tags and
	// the mode that keepUnnamed has kept answer the plan, because Terraform only accepts
	// what was planned.
	state := plan
	flattenGenericOidcAccount(account, &state)
	limits.answerPlanned(*genericOidcAccountLimits(plan), &state.Tenants, &state.TenantTags, &state.TenantedDeploymentParticipation)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// keepUnnamedGenericOidcAccount replaces the environments, the tenants, the tenant tags and
// the mode that the configuration leaves out with what Octopus holds now. It is the
// accountLimits.keepUnnamed of the plain request type this resource sends; see
// account_guards.go.
func keepUnnamedGenericOidcAccount(request *genericOidcAccountRequest, current *genericOidcAccount, config accountLimits) {
	keepsMembers := func(members types.List) bool {
		return members.IsNull() && config.Mode.ValueString() != string(core.TenantedDeploymentModeUntenanted)
	}

	// Environments are independent of the tenanted mode, so they are kept whenever the
	// configuration leaves them out.
	if config.Environments.IsNull() {
		request.EnvironmentIDs = current.EnvironmentIDs
	}
	if keepsMembers(config.Tenants) {
		request.TenantIDs = current.TenantIDs
	}
	if keepsMembers(config.TenantTags) {
		request.TenantTags = current.TenantTags
	}
	if config.Mode.IsNull() {
		request.TenantedDeploymentParticipation = string(accountTenantedMode(core.TenantedDeploymentMode(current.TenantedDeploymentParticipation), len(request.TenantIDs)+len(request.TenantTags) > 0))
	}
}

func (r *genericOidcAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.GenericOidcAccountResourceDescription)

	var state schemas.GenericOidcAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// An account that is already gone is deleted from the state as well, so that a destroy
	// after an out-of-band delete succeeds.
	if err := deleteGenericOidcAccount(r.Client, resolveGenericOidcAccountSpaceID(r.Client, state.SpaceID), state.GetID()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete Generic OIDC account", err.Error())
	}
}

// ImportState accepts the ID of an account in the provider's space, or
// <space-id>:<account-id>. The read refuses an account of another type.
func (r *genericOidcAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFromTriggerSpace(ctx, req, resp, "id", "AccountId", "Accounts-1")
}

// genericOidcAccount is the GenericOidcAccountResource the account endpoints return. The
// go-octopusdeploy accounts type for this account models the deployment subject keys, the
// audience and the custom claims only, so the health check and the account test subject
// keys - which the write replaces like everything else - would be lost by every update the
// client sends. The document is decoded here instead, the way the GCP account decodes its
// own.
type genericOidcAccount struct {
	ID                              string            `json:"Id"`
	Name                            string            `json:"Name"`
	Description                     string            `json:"Description"`
	SpaceID                         string            `json:"SpaceId"`
	Slug                            string            `json:"Slug"`
	TenantedDeploymentParticipation string            `json:"TenantedDeploymentParticipation"`
	EnvironmentIDs                  []string          `json:"EnvironmentIds"`
	TenantIDs                       []string          `json:"TenantIds"`
	TenantTags                      []string          `json:"TenantTags"`
	AccountType                     string            `json:"AccountType"`
	Audience                        string            `json:"Audience"`
	ExecutionSubjectKeys            []string          `json:"DeploymentSubjectKeys"`
	HealthSubjectKeys               []string          `json:"HealthCheckSubjectKeys"`
	AccountTestSubjectKeys          []string          `json:"AccountTestSubjectKeys"`
	CustomClaims                    map[string]string `json:"CustomClaims"`
}

// genericOidcAccountRequest is the body the create and modify endpoints accept. The space,
// the slug and the last modified fields are worked out by Octopus from the URL and the
// stored document, so they are not sent.
type genericOidcAccountRequest struct {
	ID                              string            `json:"Id,omitempty"`
	Name                            string            `json:"Name"`
	AccountType                     string            `json:"AccountType"`
	Audience                        string            `json:"Audience"`
	ExecutionSubjectKeys            []string          `json:"DeploymentSubjectKeys"`
	HealthSubjectKeys               []string          `json:"HealthCheckSubjectKeys"`
	AccountTestSubjectKeys          []string          `json:"AccountTestSubjectKeys"`
	CustomClaims                    map[string]string `json:"CustomClaims"`
	Description                     string            `json:"Description"`
	EnvironmentIDs                  []string          `json:"EnvironmentIds"`
	TenantIDs                       []string          `json:"TenantIds"`
	TenantTags                      []string          `json:"TenantTags"`
	TenantedDeploymentParticipation string            `json:"TenantedDeploymentParticipation"`
}

// resolveGenericOidcAccountSpaceID falls back to the space the provider client is bound to,
// which Octopus resolves to the default space when the provider has no space configured.
func resolveGenericOidcAccountSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

// genericOidcAccountsPath builds the accounts path of a space. The space is escaped so that
// a space ID carrying a slash or a query cannot point the request at another route; no
// legitimate space ID or slug has a character it changes.
func genericOidcAccountsPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/accounts", url.PathEscape(spaceID))
}

func genericOidcAccountPath(spaceID string, accountID string) string {
	return fmt.Sprintf("%s/%s", genericOidcAccountsPath(spaceID), url.PathEscape(accountID))
}

func createGenericOidcAccount(client newclient.Client, spaceID string, request *genericOidcAccountRequest) (*genericOidcAccount, error) {
	return newclient.Post[genericOidcAccount](client.HttpSession(), genericOidcAccountsPath(spaceID), request)
}

func getGenericOidcAccount(client newclient.Client, spaceID string, accountID string) (*genericOidcAccount, error) {
	return newclient.Get[genericOidcAccount](client.HttpSession(), genericOidcAccountPath(spaceID, accountID))
}

func modifyGenericOidcAccount(client newclient.Client, spaceID string, accountID string, request *genericOidcAccountRequest) (*genericOidcAccount, error) {
	return newclient.Put[genericOidcAccount](client.HttpSession(), genericOidcAccountPath(spaceID, accountID), request)
}

func deleteGenericOidcAccount(client newclient.Client, spaceID string, accountID string) error {
	return newclient.Delete(client.HttpSession(), genericOidcAccountPath(spaceID, accountID))
}

func expandGenericOidcAccount(model schemas.GenericOidcAccountResourceModel) *genericOidcAccountRequest {
	request := &genericOidcAccountRequest{
		AccountType:                     schemas.GenericOidcAccountType,
		Name:                            model.Name.ValueString(),
		Audience:                        model.Audience.ValueString(),
		ExecutionSubjectKeys:            util.ExpandStringList(model.ExecutionSubjectKeys),
		HealthSubjectKeys:               util.ExpandStringList(model.HealthSubjectKeys),
		AccountTestSubjectKeys:          util.ExpandStringList(model.AccountTestSubjectKeys),
		CustomClaims:                    util.ConvertAttrStringMapToStringMap(model.CustomClaims.Elements()),
		Description:                     model.Description.ValueString(),
		EnvironmentIDs:                  util.ExpandStringList(model.Environments),
		TenantIDs:                       util.ExpandStringList(model.Tenants),
		TenantTags:                      util.ExpandStringList(model.TenantTags),
		TenantedDeploymentParticipation: model.TenantedDeploymentParticipation.ValueString(),
	}

	// The modify endpoint takes the identifier from the route, but the body is given one as
	// well so that a request cannot be pointed at another account.
	if model.ID.ValueString() != "" {
		request.ID = model.ID.ValueString()
	}

	return request
}

// flattenGenericOidcAccount keeps the spelling of the model where Octopus holds the same
// value: it trims the texts, answers the space in its own case, and keeps the scopes as
// sets that ignore case, so that repeated IDs and another case do not end the apply with an
// inconsistent result.
func flattenGenericOidcAccount(account *genericOidcAccount, model *schemas.GenericOidcAccountResourceModel) {
	model.ID = types.StringValue(account.ID)
	model.SpaceID = keepIDCase(model.SpaceID, account.SpaceID)
	model.Slug = types.StringValue(account.Slug)
	model.Name = keepUntrimmedValue(model.Name, account.Name)
	model.Description = keepUntrimmedValue(model.Description, account.Description)
	model.TenantedDeploymentParticipation = types.StringValue(account.TenantedDeploymentParticipation)

	model.Environments = keepEqualIDSet(model.Environments, account.EnvironmentIDs)
	model.Tenants = keepEqualIDSet(emptyListForNull(model.Tenants), account.TenantIDs)
	model.TenantTags = keepEqualIDSet(emptyListForNull(model.TenantTags), account.TenantTags)

	// The subject keys, the audience and the claims are not computed, and Octopus cannot
	// tell an omitted value from an empty one, so an empty answer keeps the shape the
	// author wrote.
	if len(account.ExecutionSubjectKeys) > 0 || !model.ExecutionSubjectKeys.IsNull() {
		model.ExecutionSubjectKeys = util.FlattenStringList(account.ExecutionSubjectKeys)
	}
	if len(account.HealthSubjectKeys) > 0 || !model.HealthSubjectKeys.IsNull() {
		model.HealthSubjectKeys = util.FlattenStringList(account.HealthSubjectKeys)
	}
	if len(account.AccountTestSubjectKeys) > 0 || !model.AccountTestSubjectKeys.IsNull() {
		model.AccountTestSubjectKeys = util.FlattenStringList(account.AccountTestSubjectKeys)
	}
	if account.Audience != "" || !model.Audience.IsNull() {
		model.Audience = keepUntrimmedValue(model.Audience, account.Audience)
	}

	if len(account.CustomClaims) > 0 {
		model.CustomClaims = types.MapValueMust(types.StringType, util.ConvertMapStringToMapAttrValue(account.CustomClaims))
	} else if !model.CustomClaims.IsNull() {
		model.CustomClaims = types.MapValueMust(types.StringType, map[string]attr.Value{})
	}
}
