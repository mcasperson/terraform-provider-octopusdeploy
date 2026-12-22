package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type approvalRuleResource struct {
	*Config
}

var _ resource.Resource = &approvalRuleResource{}
var _ resource.ResourceWithImportState = &approvalRuleResource{}

func NewApprovalRuleResource() resource.Resource {
	return &approvalRuleResource{}
}

func (r *approvalRuleResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ApprovalRuleResourceName)
}

func (r *approvalRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.ApprovalRuleSchema{}.GetResourceSchema()
}

func (r *approvalRuleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *approvalRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *approvalRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.ApprovalRuleResourceDescription)

	var plan schemas.ApprovalRuleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, diags := expandApprovalRule(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateApprovalRuleScopes(request.ScopingStrategy, len(request.TagScopes), len(request.IdScopes)); err != nil {
		resp.Diagnostics.AddError("invalid approval rule scopes", err.Error())
		return
	}

	rule, err := createApprovalRule(r.Client, resolveApprovalRuleSpaceID(r.Client, plan.SpaceID), request)
	if err != nil {
		resp.Diagnostics.AddError("unable to create approval rule", err.Error())
		return
	}

	var state schemas.ApprovalRuleResourceModel
	flattenApprovalRule(rule, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *approvalRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.ApprovalRuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rule, err := getApprovalRule(r.Client, resolveApprovalRuleSpaceID(r.Client, state.SpaceID), state.GetID())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.ApprovalRuleResourceDescription); err != nil {
			resp.Diagnostics.AddError("unable to load approval rule", err.Error())
		}
		return
	}

	var refreshed schemas.ApprovalRuleResourceModel
	flattenApprovalRule(rule, &refreshed, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *approvalRuleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.ApprovalRuleResourceDescription)

	var plan schemas.ApprovalRuleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, diags := expandApprovalRule(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateApprovalRuleScopes(request.ScopingStrategy, len(request.TagScopes), len(request.IdScopes)); err != nil {
		resp.Diagnostics.AddError("invalid approval rule scopes", err.Error())
		return
	}

	rule, err := updateApprovalRule(r.Client, resolveApprovalRuleSpaceID(r.Client, plan.SpaceID), plan.GetID(), request)
	if err != nil {
		resp.Diagnostics.AddError("unable to update approval rule", err.Error())
		return
	}

	var state schemas.ApprovalRuleResourceModel
	flattenApprovalRule(rule, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *approvalRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.ApprovalRuleResourceDescription)

	var state schemas.ApprovalRuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Rules are deleted in parallel and can deadlock each other in Octopus's
	// relational approval rule tables.
	spaceID := resolveApprovalRuleSpaceID(r.Client, state.SpaceID)
	err := errors.RetryOnTransientFailure(ctx, "deleting approval rule "+state.GetID(), func() error {
		return deleteApprovalRule(r.Client, spaceID, state.GetID())
	})
	if err != nil {
		resp.Diagnostics.AddError("unable to delete approval rule", err.Error())
	}
}

// approvalRuleTagScope is one entry of the TagScopes property of an approval
// rule. The server assigns each scope an ID of its own, which is not modelled
// in the Terraform schema.
type approvalRuleTagScope struct {
	ProjectTags     []string `json:"ProjectTags"`
	EnvironmentTags []string `json:"EnvironmentTags"`
}

// approvalRuleIdScope is one entry of the IdScopes property of an approval rule.
type approvalRuleIdScope struct {
	ProjectID      string   `json:"ProjectId"`
	EnvironmentIDs []string `json:"EnvironmentIds"`
}

// approvalRule is the ApprovalRuleResource returned by the approval rule
// endpoints.
type approvalRule struct {
	ID                         string                 `json:"Id"`
	SpaceID                    string                 `json:"SpaceId"`
	Name                       string                 `json:"Name"`
	Description                string                 `json:"Description"`
	ScopingStrategy            string                 `json:"ScopingStrategy"`
	TenantApprovalStrategy     string                 `json:"TenantApprovalStrategy"`
	DeploymentApprovalStrategy string                 `json:"DeploymentApprovalStrategy"`
	TagScopes                  []approvalRuleTagScope `json:"TagScopes"`
	IdScopes                   []approvalRuleIdScope  `json:"IdScopes"`
	MinimumApproversRequired   int64                  `json:"MinimumApproversRequired"`
	AllowSelfApproval          bool                   `json:"AllowSelfApproval"`
	IsDisabled                 bool                   `json:"IsDisabled"`
	ApprovingUserIDs           []string               `json:"ApprovingUserIds"`
	ApprovingTeamIDs           []string               `json:"ApprovingTeamIds"`
}

// approvalRuleRequest is the body accepted by the create and modify endpoints.
// The space and the rule ID come from the URL, so neither is sent here. Unlike
// most Octopus commands, both endpoints reject an empty ScopingStrategy, so the
// field is always populated - see resolveApprovalRuleScopingStrategy.
type approvalRuleRequest struct {
	Name                       string                 `json:"Name"`
	Description                string                 `json:"Description"`
	ScopingStrategy            string                 `json:"ScopingStrategy"`
	TenantApprovalStrategy     string                 `json:"TenantApprovalStrategy"`
	DeploymentApprovalStrategy string                 `json:"DeploymentApprovalStrategy"`
	TagScopes                  []approvalRuleTagScope `json:"TagScopes"`
	IdScopes                   []approvalRuleIdScope  `json:"IdScopes"`
	MinimumApproversRequired   int64                  `json:"MinimumApproversRequired"`
	AllowSelfApproval          bool                   `json:"AllowSelfApproval"`
	IsDisabled                 bool                   `json:"IsDisabled"`
	ApprovingUserIDs           []string               `json:"ApprovingUserIds"`
	ApprovingTeamIDs           []string               `json:"ApprovingTeamIds"`
}

// resolveApprovalRuleSpaceID falls back to the space the provider client is
// bound to, which Octopus resolves to the default space when the provider has
// no space configured.
func resolveApprovalRuleSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

func approvalRulesPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/approvalrules", spaceID)
}

func approvalRulePath(spaceID string, id string) string {
	return fmt.Sprintf("%s/%s", approvalRulesPath(spaceID), id)
}

func createApprovalRule(client newclient.Client, spaceID string, request *approvalRuleRequest) (*approvalRule, error) {
	return newclient.Post[approvalRule](client.HttpSession(), approvalRulesPath(spaceID), request)
}

func getApprovalRule(client newclient.Client, spaceID string, id string) (*approvalRule, error) {
	return newclient.Get[approvalRule](client.HttpSession(), approvalRulePath(spaceID, id))
}

func updateApprovalRule(client newclient.Client, spaceID string, id string, request *approvalRuleRequest) (*approvalRule, error) {
	return newclient.Put[approvalRule](client.HttpSession(), approvalRulePath(spaceID, id), request)
}

func deleteApprovalRule(client newclient.Client, spaceID string, id string) error {
	return newclient.Delete(client.HttpSession(), approvalRulePath(spaceID, id))
}

// listApprovalRules reads the rules of a space. The collection endpoint accepts
// skip, take and partialName only - it has no ids filter and no exact name
// filter - so callers requesting anything else read every rule and filter it
// locally.
func listApprovalRules(client newclient.Client, spaceID string) ([]*approvalRule, error) {
	path := fmt.Sprintf("%s?skip=0&take=%d", approvalRulesPath(spaceID), math.MaxInt32)

	response, err := newclient.Get[resources.Resources[*approvalRule]](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.Items, nil
}

// resolveApprovalRuleScopingStrategy decides which value to send as the rule's
// ScopingStrategy. Octopus derives the strategy from whichever scope list is
// populated, so an unset attribute follows the populated list rather than a
// schema default; that keeps the stored strategy consistent with the scopes the
// configuration supplied.
func resolveApprovalRuleScopingStrategy(configured types.String, tagScopeCount int, idScopeCount int) string {
	if !configured.IsNull() && !configured.IsUnknown() {
		return configured.ValueString()
	}

	if idScopeCount > 0 {
		return schemas.ApprovalRuleScopingStrategyId
	}

	return schemas.ApprovalRuleScopingStrategyTag
}

// validateApprovalRuleScopes rejects the scope combinations that Octopus either
// refuses or resolves by silently discarding one of the scope lists, which
// Terraform would report as an inconsistent result rather than as an error the
// author can act on.
func validateApprovalRuleScopes(strategy string, tagScopeCount int, idScopeCount int) error {
	if tagScopeCount > 0 && idScopeCount > 0 {
		return fmt.Errorf("an approval rule can populate tag_scopes or id_scopes, but not both")
	}

	if tagScopeCount == 0 && idScopeCount == 0 {
		return nil
	}

	if strategy == schemas.ApprovalRuleScopingStrategyTag && tagScopeCount == 0 {
		return fmt.Errorf("a tag_scopes strategy requires at least one tag scope; scope the rule by id_scopes instead, or remove scoping_strategy to let Octopus derive it")
	}

	if strategy == schemas.ApprovalRuleScopingStrategyId && idScopeCount == 0 {
		return fmt.Errorf("an id_scopes strategy requires at least one id scope; scope the rule by tag_scopes instead, or remove scoping_strategy to let Octopus derive it")
	}

	return nil
}

// expandApprovalRuleStrings unwraps one of the collections the rule holds. An
// unset or still unknown collection expands to an empty slice rather than nil so
// the request body always carries an array the server can bind.
func expandApprovalRuleStrings(values types.Set) []string {
	if values.IsNull() || values.IsUnknown() {
		return []string{}
	}

	expanded := make([]string, 0, len(values.Elements()))
	for _, value := range values.Elements() {
		if str, ok := value.(types.String); ok {
			expanded = append(expanded, str.ValueString())
		}
	}

	return expanded
}

func expandApprovalRuleTagScopes(ctx context.Context, scopes types.Set, diags *diag.Diagnostics) []approvalRuleTagScope {
	if scopes.IsNull() || scopes.IsUnknown() {
		return []approvalRuleTagScope{}
	}

	var elements []schemas.ApprovalRuleTagScopeModel
	diags.Append(scopes.ElementsAs(ctx, &elements, false)...)
	if diags.HasError() {
		return nil
	}

	expanded := make([]approvalRuleTagScope, 0, len(elements))
	for _, element := range elements {
		expanded = append(expanded, approvalRuleTagScope{
			ProjectTags:     expandApprovalRuleStrings(element.ProjectTags),
			EnvironmentTags: expandApprovalRuleStrings(element.EnvironmentTags),
		})
	}

	return expanded
}

func expandApprovalRuleIdScopes(ctx context.Context, scopes types.Set, diags *diag.Diagnostics) []approvalRuleIdScope {
	if scopes.IsNull() || scopes.IsUnknown() {
		return []approvalRuleIdScope{}
	}

	var elements []schemas.ApprovalRuleIdScopeModel
	diags.Append(scopes.ElementsAs(ctx, &elements, false)...)
	if diags.HasError() {
		return nil
	}

	expanded := make([]approvalRuleIdScope, 0, len(elements))
	for _, element := range elements {
		expanded = append(expanded, approvalRuleIdScope{
			ProjectID:      element.ProjectID.ValueString(),
			EnvironmentIDs: expandApprovalRuleStrings(element.EnvironmentIDs),
		})
	}

	return expanded
}

func expandApprovalRule(ctx context.Context, model *schemas.ApprovalRuleResourceModel) (*approvalRuleRequest, diag.Diagnostics) {
	var diags diag.Diagnostics

	tagScopes := expandApprovalRuleTagScopes(ctx, model.TagScopes, &diags)
	if diags.HasError() {
		return nil, diags
	}

	idScopes := expandApprovalRuleIdScopes(ctx, model.IdScopes, &diags)
	if diags.HasError() {
		return nil, diags
	}

	request := &approvalRuleRequest{
		Name:                       model.Name.ValueString(),
		Description:                model.Description.ValueString(),
		ScopingStrategy:            resolveApprovalRuleScopingStrategy(model.ScopingStrategy, len(tagScopes), len(idScopes)),
		TenantApprovalStrategy:     model.TenantApprovalStrategy.ValueString(),
		DeploymentApprovalStrategy: model.DeploymentApprovalStrategy.ValueString(),
		TagScopes:                  tagScopes,
		IdScopes:                   idScopes,
		MinimumApproversRequired:   model.MinimumApproversRequired.ValueInt64(),
		AllowSelfApproval:          model.AllowSelfApproval.ValueBool(),
		IsDisabled:                 model.IsDisabled.ValueBool(),
		ApprovingUserIDs:           expandApprovalRuleStrings(model.ApprovingUserIDs),
		ApprovingTeamIDs:           expandApprovalRuleStrings(model.ApprovingTeamIDs),
	}

	return request, diags
}

// flattenApprovalRuleStrings answers one of the collections nested inside a
// scope. Those attributes are required, so a collection Octopus answered empty
// stays an empty set instead of becoming null.
func flattenApprovalRuleStrings(values []string) types.Set {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}

	return types.SetValueMust(types.StringType, elements)
}

func flattenApprovalRuleTagScopes(scopes []approvalRuleTagScope, diags *diag.Diagnostics) types.Set {
	elementType := types.ObjectType{AttrTypes: schemas.ApprovalRuleResourceTagScopeObjectType()}
	elements := make([]attr.Value, 0, len(scopes))

	for _, scope := range scopes {
		element, elementDiags := types.ObjectValue(schemas.ApprovalRuleResourceTagScopeObjectType(), map[string]attr.Value{
			"project_tags":     flattenApprovalRuleStrings(scope.ProjectTags),
			"environment_tags": flattenApprovalRuleStrings(scope.EnvironmentTags),
		})
		diags.Append(elementDiags...)
		if elementDiags.HasError() {
			return types.SetNull(elementType)
		}

		elements = append(elements, element)
	}

	set, setDiags := types.SetValue(elementType, elements)
	diags.Append(setDiags...)

	return set
}

// flattenApprovalRuleIdScopes builds the id_scopes set of the resource.
func flattenApprovalRuleIdScopes(scopes []approvalRuleIdScope, diags *diag.Diagnostics) types.Set {
	elementType := types.ObjectType{AttrTypes: schemas.ApprovalRuleResourceIdScopeObjectType()}
	elements := make([]attr.Value, 0, len(scopes))

	for _, scope := range scopes {
		element, elementDiags := types.ObjectValue(schemas.ApprovalRuleResourceIdScopeObjectType(), map[string]attr.Value{
			"project_id":      types.StringValue(scope.ProjectID),
			"environment_ids": flattenApprovalRuleStrings(scope.EnvironmentIDs),
		})
		diags.Append(elementDiags...)
		if elementDiags.HasError() {
			return types.SetNull(elementType)
		}

		elements = append(elements, element)
	}

	set, setDiags := types.SetValue(elementType, elements)
	diags.Append(setDiags...)

	return set
}

// flattenApprovalRuleTagScopesForDataSource builds the tag_scopes attribute of
// the data source. It stays a list: the data source has no configuration to
// disagree with and its output is read positionally, so the order Octopus
// answers has nothing to break.
func flattenApprovalRuleTagScopesForDataSource(scopes []approvalRuleTagScope, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: schemas.ApprovalRuleTagScopeObjectType()}
	elements := make([]attr.Value, 0, len(scopes))

	for _, scope := range scopes {
		element, elementDiags := types.ObjectValue(schemas.ApprovalRuleTagScopeObjectType(), map[string]attr.Value{
			"project_tags":     util.FlattenStringList(scope.ProjectTags),
			"environment_tags": util.FlattenStringList(scope.EnvironmentTags),
		})
		diags.Append(elementDiags...)
		if elementDiags.HasError() {
			return types.ListNull(elementType)
		}

		elements = append(elements, element)
	}

	list, listDiags := types.ListValue(elementType, elements)
	diags.Append(listDiags...)

	return list
}

// flattenApprovalRuleIdScopesForDataSource builds the id_scopes attribute of the
// data source, which stays a list for the same reason as the tag scopes.
func flattenApprovalRuleIdScopesForDataSource(scopes []approvalRuleIdScope, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: schemas.ApprovalRuleIdScopeObjectType()}
	elements := make([]attr.Value, 0, len(scopes))

	for _, scope := range scopes {
		element, elementDiags := types.ObjectValue(schemas.ApprovalRuleIdScopeObjectType(), map[string]attr.Value{
			"project_id":      types.StringValue(scope.ProjectID),
			"environment_ids": util.FlattenStringList(scope.EnvironmentIDs),
		})
		diags.Append(elementDiags...)
		if elementDiags.HasError() {
			return types.ListNull(elementType)
		}

		elements = append(elements, element)
	}

	list, listDiags := types.ListValue(elementType, elements)
	diags.Append(listDiags...)

	return list
}

// flattenApprovalRule copies a rule read from the API into a Terraform model.
// Every attribute is written back from the response so that the values Octopus
// derives - the scoping strategy and the canonical form of any tag - are the
// ones stored in state.
func flattenApprovalRule(rule *approvalRule, model *schemas.ApprovalRuleResourceModel, diags *diag.Diagnostics) {
	model.ID = types.StringValue(rule.ID)
	model.SpaceID = types.StringValue(rule.SpaceID)
	model.Name = types.StringValue(rule.Name)
	model.Description = types.StringValue(rule.Description)
	model.ScopingStrategy = types.StringValue(rule.ScopingStrategy)
	model.TenantApprovalStrategy = types.StringValue(rule.TenantApprovalStrategy)
	model.DeploymentApprovalStrategy = types.StringValue(rule.DeploymentApprovalStrategy)
	model.MinimumApproversRequired = types.Int64Value(rule.MinimumApproversRequired)
	model.AllowSelfApproval = types.BoolValue(rule.AllowSelfApproval)
	model.IsDisabled = types.BoolValue(rule.IsDisabled)

	model.ApprovingUserIDs = util.BuildStringSetOrEmpty(rule.ApprovingUserIDs)
	model.ApprovingTeamIDs = util.BuildStringSetOrEmpty(rule.ApprovingTeamIDs)

	model.TagScopes = flattenApprovalRuleTagScopes(rule.TagScopes, diags)
	model.IdScopes = flattenApprovalRuleIdScopes(rule.IdScopes, diags)
}

func flattenApprovalRuleForDataSource(rule *approvalRule) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

	tagScopes := flattenApprovalRuleTagScopesForDataSource(rule.TagScopes, &diags)
	if diags.HasError() {
		return nil, diags
	}

	idScopes := flattenApprovalRuleIdScopesForDataSource(rule.IdScopes, &diags)
	if diags.HasError() {
		return nil, diags
	}

	value, valueDiags := types.ObjectValue(schemas.ApprovalRuleObjectType(), map[string]attr.Value{
		"id":                           types.StringValue(rule.ID),
		"allow_self_approval":          types.BoolValue(rule.AllowSelfApproval),
		"approving_team_ids":           util.FlattenStringList(rule.ApprovingTeamIDs),
		"approving_user_ids":           util.FlattenStringList(rule.ApprovingUserIDs),
		"deployment_approval_strategy": types.StringValue(rule.DeploymentApprovalStrategy),
		"description":                  types.StringValue(rule.Description),
		"id_scopes":                    idScopes,
		"is_disabled":                  types.BoolValue(rule.IsDisabled),
		"minimum_approvers_required":   types.Int64Value(rule.MinimumApproversRequired),
		"name":                         types.StringValue(rule.Name),
		"scoping_strategy":             types.StringValue(rule.ScopingStrategy),
		"space_id":                     types.StringValue(rule.SpaceID),
		"tag_scopes":                   tagScopes,
		"tenant_approval_strategy":     types.StringValue(rule.TenantApprovalStrategy),
	})
	diags.Append(valueDiags...)

	return value, diags
}
